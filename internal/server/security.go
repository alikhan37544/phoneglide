package server

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Host and Origin validation live here so HTTP requests, unauthenticated
// bootstrap/health probes, and WebSocket upgrades all apply the same policy.
//
// The daemon binds to loopback by default. Validating the Host header blocks
// DNS-rebinding attacks where a malicious page resolves its own domain to
// 127.0.0.1 and then talks to the local API. Loopback Host values (127.0.0.1,
// ::1, localhost) and explicitly configured hosts are allowed. Remote binding
// (--allow-remote) sets SetAllowRemote(true), which accepts any Host because
// the operator explicitly opted into network exposure.

// normalizeAuthority parses an HTTP Host/Origin authority and returns a
// canonical host (lowercase, trailing dot removed, IP canonicalized) and an
// optional canonical port. It rejects paths, userinfo, control characters,
// unbracketed IPv6, and invalid ports.
func normalizeAuthority(raw string) (host, port string, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, " \t\r\n/@\\?#") {
		return "", "", false
	}
	var hostPart, portPart string
	if strings.HasPrefix(raw, "[") {
		end := strings.IndexByte(raw, ']')
		if end <= 1 {
			return "", "", false
		}
		hostPart = raw[1:end]
		rest := raw[end+1:]
		if rest != "" {
			if !strings.HasPrefix(rest, ":") {
				return "", "", false
			}
			portPart = rest[1:]
		}
		if net.ParseIP(hostPart) == nil {
			return "", "", false
		}
	} else {
		if strings.Count(raw, ":") > 1 {
			// Unbracketed IPv6 is not valid in an HTTP Host/Origin authority.
			return "", "", false
		}
		if idx := strings.LastIndexByte(raw, ':'); idx >= 0 {
			hostPart = raw[:idx]
			portPart = raw[idx+1:]
		} else {
			hostPart = raw
		}
	}
	hostPart = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(hostPart)), ".")
	if hostPart == "" {
		return "", "", false
	}
	if ip := net.ParseIP(hostPart); ip != nil {
		hostPart = ip.String()
	} else {
		for _, r := range hostPart {
			if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '.' || r == '_') {
				return "", "", false
			}
		}
	}
	if portPart != "" {
		n, err := strconv.Atoi(portPart)
		if err != nil || n < 1 || n > 65535 || strings.HasPrefix(portPart, "+") {
			return "", "", false
		}
		portPart = strconv.Itoa(n)
	} else if strings.HasSuffix(raw, ":") {
		return "", "", false
	}
	return hostPart, portPart, true
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}

func (s *Server) hostAllowed(rawHost string) bool {
	host, _, ok := normalizeAuthority(rawHost)
	if !ok {
		return false
	}
	s.hostMu.RLock()
	allowRemote := s.allowRemote
	_, configured := s.allowedHosts[host]
	s.hostMu.RUnlock()
	if allowRemote || configured || isLoopbackHost(host) {
		return true
	}
	return false
}

// SetAllowRemote controls whether non-loopback Host headers are accepted. It
// should be enabled only when the daemon was deliberately bound to a
// non-loopback interface (phoneglide serve --allow-remote).
func (s *Server) SetAllowRemote(allow bool) {
	s.hostMu.Lock()
	s.allowRemote = allow
	s.hostMu.Unlock()
}

// SetAllowedHosts replaces the explicit host allowlist (hostnames/IPs without
// ports). Loopback names remain allowed regardless.
func (s *Server) SetAllowedHosts(hosts ...string) {
	next := make(map[string]struct{})
	for _, raw := range hosts {
		if host, _, ok := normalizeAuthority(raw); ok {
			next[host] = struct{}{}
		}
	}
	s.hostMu.Lock()
	s.allowedHosts = next
	s.hostMu.Unlock()
}

// AddAllowedHost adds one explicitly configured host (for example the hostname
// shown in the listen address).
func (s *Server) AddAllowedHost(raw string) {
	if host, _, ok := normalizeAuthority(raw); ok {
		s.hostMu.Lock()
		if s.allowedHosts == nil {
			s.allowedHosts = make(map[string]struct{})
		}
		s.allowedHosts[host] = struct{}{}
		s.hostMu.Unlock()
	}
}

// SetConfiguredHost is an alias for AddAllowedHost kept for callers that wire
// the server's configured listen hostname.
func (s *Server) SetConfiguredHost(host string) { s.AddAllowedHost(host) }

func envTruthy(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// loadHostPolicyFromEnv allows the daemon launcher or tests to configure the
// host policy without changing the New signature.
func (s *Server) loadHostPolicyFromEnv() {
	if envTruthy(os.Getenv("PHONEGLIDE_ALLOW_REMOTE")) {
		s.SetAllowRemote(true)
	}
	if raw := strings.TrimSpace(os.Getenv("PHONEGLIDE_ALLOWED_HOSTS")); raw != "" {
		for _, item := range strings.Split(raw, ",") {
			s.AddAllowedHost(item)
		}
	}
}

func defaultPort(scheme string) string {
	if strings.EqualFold(scheme, "https") {
		return "443"
	}
	return "80"
}

// validateOrigin checks the Origin header against the request Host. When
// require is true (bootstrap), a missing Origin is rejected as well. Origin is
// never inferred from Referer; a missing Origin is allowed for header-token
// requests so CLI/native clients keep working.
func (s *Server) validateOrigin(r *http.Request, require bool) error {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		if require {
			return errors.New("origin header is required")
		}
		return nil
	}
	if strings.EqualFold(origin, "null") {
		return errors.New("cross-origin request rejected")
	}
	u, err := url.Parse(origin)
	if err != nil {
		return errors.New("cross-origin request rejected")
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("cross-origin request rejected")
	}
	originHost, originPort, ok := normalizeAuthority(u.Host)
	if !ok {
		return errors.New("cross-origin request rejected")
	}
	requestHost, requestPort, ok := normalizeAuthority(r.Host)
	if !ok {
		return errors.New("cross-origin request rejected")
	}
	if originPort == "" {
		originPort = defaultPort(scheme)
	}
	if requestPort == "" {
		requestPort = defaultPort(scheme)
	}
	if originHost != requestHost || originPort != requestPort {
		return errors.New("cross-origin request rejected")
	}
	return nil
}
