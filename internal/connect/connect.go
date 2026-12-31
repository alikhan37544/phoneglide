// Package connect implements host-side discovery and connection helpers for
// PhoneGlide: Android ADB wireless pairing/connecting (including mDNS
// discovery), persisted endpoint lists, and Linux Bluetooth/PAN helpers built
// on bluetoothctl and NetworkManager (nmcli).
//
// All external commands are executed with argument arrays (never through a
// shell), and user-supplied hosts, ports, pairing codes, and MAC addresses are
// validated before use.
package connect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// MDNSService is a service advertised over mDNS (for example by ADB wireless
// debugging).
type MDNSService struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Address string `json:"address"`
}

// Android wraps the adb binary used for wireless debugging.
type Android struct {
	ADB    string              // binary name/path; default "adb"
	Runner Runner              // command runner; default ExecRunner
	Sleep  func(time.Duration) // optional sleep hook for tests; default time.Sleep
}

func (a Android) adbBinary() string {
	if a.ADB != "" {
		return a.ADB
	}
	return "adb"
}

func (a Android) runner() Runner {
	if a.Runner != nil {
		return a.Runner
	}
	return ExecRunner{}
}

func (a Android) sleepFor(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	if a.Sleep != nil {
		a.Sleep(d)
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// mdns runs `adb mdns services` and parses the result.
func (a Android) mdns(ctx context.Context) ([]MDNSService, error) {
	out, err := a.runner().Run(ctx, a.adbBinary(), "mdns", "services")
	if err != nil {
		return nil, cmdError("adb mdns services", err, out)
	}
	return ParseDevicesMDNSOutput(string(out)), nil
}

// DiscoverMDNS lists services advertised through `adb mdns services`.
func (a Android) DiscoverMDNS(ctx context.Context) ([]MDNSService, error) {
	return a.mdns(ctx)
}

// ParseDevicesMDNSOutput parses the output of `adb mdns services`. Lines that
// are headers, daemon notices, or otherwise malformed are ignored.
func ParseDevicesMDNSOutput(output string) []MDNSService {
	var services []MDNSService
	seen := make(map[string]bool)
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		if strings.HasPrefix(fields[0], "*") || strings.EqualFold(fields[0], "list") {
			continue
		}
		name, typ, addr := fields[0], fields[1], fields[2]
		if !isMDNSServiceType(typ) {
			continue
		}
		host, port, err := net.SplitHostPort(addr)
		if err != nil || host == "" || validatePort(port) != nil {
			continue
		}
		key := name + "\x00" + typ + "\x00" + addr
		if seen[key] {
			continue
		}
		seen[key] = true
		services = append(services, MDNSService{Name: name, Type: typ, Address: addr})
	}
	return services
}

func isMDNSServiceType(t string) bool {
	if !strings.HasPrefix(t, "_") {
		return false
	}
	lower := strings.ToLower(strings.TrimSuffix(t, "."))
	return strings.HasSuffix(lower, "._tcp") || strings.HasSuffix(lower, "._udp")
}

func isConnectServiceType(t string) bool {
	return strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(t), "."), "_adb-tls-connect._tcp")
}

// Pair runs `adb pair host:port code` and returns adb's message. "Successfully
// paired" is accepted as success even if adb exits non-zero.
func (a Android) Pair(ctx context.Context, host, port, code string) (string, error) {
	if err := validateHost(host); err != nil {
		return "", err
	}
	if err := validatePort(port); err != nil {
		return "", fmt.Errorf("invalid pairing port: %w", err)
	}
	if err := validatePairingCode(code); err != nil {
		return "", err
	}
	target := net.JoinHostPort(unbracketHost(host), port)
	out, err := a.runner().Run(ctx, a.adbBinary(), "pair", target, code)
	msg := cleanMessage(out)
	lower := strings.ToLower(msg)
	success := strings.Contains(lower, "successfully paired")
	failure := containsAny(lower, "failed", "error", "unable", "wrong", "refused", "timeout", "timed out", "invalid")
	if err != nil {
		if success {
			return msg, nil
		}
		return "", cmdError("adb pair "+target, err, out)
	}
	if failure && !success {
		return "", fmt.Errorf("adb pair %s failed: %s", target, msg)
	}
	if msg == "" {
		msg = "Successfully paired to " + target
	}
	return msg, nil
}

// Connect runs `adb connect host:port`. It accepts output containing
// "connected to" or "already connected" and rejects "failed"/"cannot" and
// similar errors.
func (a Android) Connect(ctx context.Context, address string) (string, error) {
	if _, _, err := validateAddress(address); err != nil {
		return "", err
	}
	out, err := a.runner().Run(ctx, a.adbBinary(), "connect", address)
	msg := cleanMessage(out)
	lower := strings.ToLower(msg)
	ok := strings.Contains(lower, "connected to") || strings.Contains(lower, "already connected")
	bad := containsAny(lower, "failed", "cannot", "unable", "refused", "error")
	if ok && !bad {
		return msg, nil
	}
	if err != nil {
		return "", cmdError("adb connect "+address, err, out)
	}
	if bad || !ok {
		if msg == "" {
			return "", fmt.Errorf("adb connect %s failed", address)
		}
		return "", fmt.Errorf("adb connect %s failed: %s", address, msg)
	}
	return msg, nil
}

// Disconnect runs `adb disconnect address`.
func (a Android) Disconnect(ctx context.Context, address string) error {
	if _, _, err := validateAddress(address); err != nil {
		return err
	}
	out, err := a.runner().Run(ctx, a.adbBinary(), "disconnect", address)
	if err != nil {
		return cmdError("adb disconnect "+address, err, out)
	}
	msg := cleanMessage(out)
	lower := strings.ToLower(msg)
	if containsAny(lower, "failed", "cannot", "error", "no such") {
		return fmt.Errorf("adb disconnect %s failed: %s", address, msg)
	}
	return nil
}

// PairAndConnect pairs with host:port using code, then polls mDNS for up to
// wait (default 8s) for an _adb-tls-connect._tcp service advertised by the same
// host (or, if none matches, the freshest advertised connect service), and
// connects to it.
//
// If pairing fails, it returns an error. If pairing succeeds but no connect
// service is advertised before the deadline, it returns pairedMsg, an empty
// connectedAddress, and an error explaining how to retry after enabling
// Wireless debugging. If the connect attempt itself fails, pairedMsg and an
// error wrapping the connect failure are returned.
func (a Android) PairAndConnect(ctx context.Context, host, port, code string, wait time.Duration) (pairedMsg, connectedAddress string, err error) {
	pairedMsg, err = a.Pair(ctx, host, port, code)
	if err != nil {
		return "", "", err
	}
	if wait <= 0 {
		wait = 8 * time.Second
	}
	deadline := time.Now().Add(wait)
	const pollInterval = 300 * time.Millisecond

	for {
		if err := ctx.Err(); err != nil {
			return pairedMsg, "", err
		}
		services, discoverErr := a.DiscoverMDNS(ctx)
		if discoverErr == nil {
			if svc, ok := selectConnectService(services, host); ok {
				if _, connectErr := a.Connect(ctx, svc.Address); connectErr != nil {
					return pairedMsg, "", fmt.Errorf("paired, but connecting to %s failed: %w", svc.Address, connectErr)
				}
				return pairedMsg, svc.Address, nil
			}
		} else if ctx.Err() != nil {
			return pairedMsg, "", ctx.Err()
		}

		remaining := time.Until(deadline)
		if remaining <= 0 {
			break
		}
		if remaining > pollInterval {
			remaining = pollInterval
		}
		if err := a.sleepFor(ctx, remaining); err != nil {
			return pairedMsg, "", err
		}
	}
	return pairedMsg, "", errors.New("paired, but no wireless-debugging connect service was advertised; enable Wireless debugging and try Refresh")
}

// selectConnectService prefers an _adb-tls-connect._tcp service whose host
// matches the paired host. Otherwise it returns the last advertised connect
// service, treating the most recently listed entry as the freshest.
func selectConnectService(services []MDNSService, host string) (MDNSService, bool) {
	var candidates []MDNSService
	for _, svc := range services {
		if isConnectServiceType(svc.Type) {
			candidates = append(candidates, svc)
		}
	}
	if len(candidates) == 0 {
		return MDNSService{}, false
	}
	want := normalizeHost(host)
	for _, svc := range candidates {
		svcHost, _, err := net.SplitHostPort(svc.Address)
		if err == nil && normalizeHost(svcHost) == want {
			return svc, true
		}
	}
	return candidates[len(candidates)-1], true
}

// WirelessEndpoints returns the addresses of all _adb-tls-connect._tcp
// services discovered via mDNS.
func (a Android) WirelessEndpoints(ctx context.Context) ([]string, error) {
	services, err := a.DiscoverMDNS(ctx)
	if err != nil {
		return nil, err
	}
	var endpoints []string
	for _, svc := range services {
		if isConnectServiceType(svc.Type) {
			endpoints = append(endpoints, svc.Address)
		}
	}
	return endpoints, nil
}

func normalizeHost(host string) string {
	host = strings.TrimSpace(host)
	host = strings.TrimPrefix(host, "[")
	host = strings.TrimSuffix(host, "]")
	return strings.ToLower(host)
}

func unbracketHost(host string) string {
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		return host[1 : len(host)-1]
	}
	return host
}

func validateHost(host string) error {
	if host == "" {
		return errors.New("host is required")
	}
	if strings.HasPrefix(host, "-") {
		return fmt.Errorf("invalid host %q: must not start with '-'", host)
	}
	if len(host) > 253 {
		return fmt.Errorf("invalid host %q: too long", host)
	}
	for _, r := range host {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '.', r == '-', r == '_', r == ':', r == '[', r == ']', r == '%':
		default:
			return fmt.Errorf("invalid host %q: contains disallowed character %q", host, r)
		}
	}
	return nil
}

func validatePort(port string) error {
	if port == "" {
		return errors.New("port is required")
	}
	if len(port) > 5 {
		return fmt.Errorf("invalid port %q", port)
	}
	for _, r := range port {
		if r < '0' || r > '9' {
			return fmt.Errorf("invalid port %q: must be numeric", port)
		}
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("invalid port %q: must be between 1 and 65535", port)
	}
	return nil
}

func validatePairingCode(code string) error {
	if len(code) != 6 {
		return fmt.Errorf("invalid pairing code %q: expected 6 digits", code)
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return fmt.Errorf("invalid pairing code %q: must be numeric", code)
		}
	}
	return nil
}

// validateAddress validates a host:port address and returns its components.
func validateAddress(address string) (host, port string, err error) {
	if address == "" {
		return "", "", errors.New("address is required")
	}
	if strings.HasPrefix(address, "-") {
		return "", "", fmt.Errorf("invalid address %q: must not start with '-'", address)
	}
	host, port, err = net.SplitHostPort(address)
	if err != nil {
		return "", "", fmt.Errorf("invalid address %q: expected host:port: %w", address, err)
	}
	if err := validateHost(host); err != nil {
		return "", "", err
	}
	if err := validatePort(port); err != nil {
		return "", "", err
	}
	return host, port, nil
}

func cleanMessage(out []byte) string {
	msg := strings.ReplaceAll(string(out), "\r", "")
	return strings.TrimSpace(msg)
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func cmdError(prefix string, err error, out []byte) error {
	msg := cleanMessage(out)
	if msg != "" {
		return fmt.Errorf("%s: %w: %s", prefix, err, msg)
	}
	return fmt.Errorf("%s: %w", prefix, err)
}

// SavedEndpoints persists known wireless ADB endpoints as a JSON list at Path.
type SavedEndpoints struct {
	Path string
}

// Load returns the saved endpoints, trimming whitespace, dropping empties and
// duplicates. Missing or corrupt files yield an empty slice.
func (s SavedEndpoints) Load() []string {
	if s.Path == "" {
		return nil
	}
	data, err := os.ReadFile(s.Path)
	if err != nil {
		return nil
	}
	var raw []string
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	return cleanEndpointList(raw)
}

func cleanEndpointList(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, ep := range in {
		ep = strings.TrimSpace(ep)
		if ep == "" || seen[ep] {
			continue
		}
		seen[ep] = true
		out = append(out, ep)
	}
	return out
}

// Save atomically writes endpoints as a JSON list with deduplication and
// trimming. The parent directory is created with mode 0700 and the file is
// written with mode 0600.
func (s SavedEndpoints) Save(endpoints []string) error {
	if s.Path == "" {
		return errors.New("saved endpoints path is empty")
	}
	cleaned := cleanEndpointList(endpoints)
	if cleaned == nil {
		cleaned = []string{}
	}
	data, err := json.Marshal(cleaned)
	if err != nil {
		return fmt.Errorf("encode endpoints: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(s.Path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("create endpoints directory: %w", err)
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("secure endpoints directory: %w", err)
		}
	}

	tmp, err := os.CreateTemp(dir, ".endpoints-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp endpoints file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("secure temp endpoints file: %w", err)
	}
	if _, err := io.Copy(tmp, strings.NewReader(string(data))); err != nil {
		cleanup()
		return fmt.Errorf("write endpoints: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync endpoints: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("close endpoints: %w", err)
	}
	if err := os.Rename(tmpName, s.Path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("replace endpoints file: %w", err)
	}
	return nil
}

// Add appends ep to the saved endpoint list if it is not already present.
func (s SavedEndpoints) Add(ep string) error {
	ep = strings.TrimSpace(ep)
	if ep == "" {
		return errors.New("endpoint is empty")
	}
	list := s.Load()
	for _, existing := range list {
		if existing == ep {
			return nil
		}
	}
	list = append(list, ep)
	return s.Save(list)
}

// Remove deletes ep from the saved endpoint list.
func (s SavedEndpoints) Remove(ep string) error {
	ep = strings.TrimSpace(ep)
	if ep == "" {
		return errors.New("endpoint is empty")
	}
	list := s.Load()
	out := make([]string, 0, len(list))
	for _, existing := range list {
		if existing == ep {
			continue
		}
		out = append(out, existing)
	}
	return s.Save(out)
}
