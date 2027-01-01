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
	"log"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/alikhan37544/phoneglide/internal/fileutil"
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
	// NativeMDNS is an optional direct mDNS browser used when `adb mdns
	// services` yields no usable connect service (for example on Windows hosts
	// where ADB's mDNS listener is blocked). Nil disables the fallback.
	NativeMDNS func(context.Context) ([]MDNSService, error)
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

// DiscoverMDNSFallback returns ADB-discovered mDNS services, augmented by a
// direct multicast DNS query when ADB reports no connect service (or errors).
func (a Android) DiscoverMDNSFallback(ctx context.Context) ([]MDNSService, error) {
	services, err := a.mdns(ctx)
	if err == nil && hasConnectService(services) {
		return services, nil
	}
	if a.NativeMDNS == nil {
		return services, err
	}
	native, nerr := a.NativeMDNS(ctx)
	if len(native) > 0 {
		return mergeMDNSServices(services, native), nil
	}
	if err != nil {
		if nerr != nil {
			return services, err
		}
		return services, err
	}
	return services, nil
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
		remaining := time.Until(deadline)
		if remaining <= 0 {
			break
		}
		discoverTimeout := 2 * time.Second
		if remaining < discoverTimeout {
			discoverTimeout = remaining
		}
		discCtx, discCancel := context.WithTimeout(ctx, discoverTimeout)
		services, discoverErr := a.DiscoverMDNSFallback(discCtx)
		discCancel()
		if discoverErr == nil {
			if svc, ok := selectConnectService(services, host); ok {
				connCtx, connCancel := context.WithTimeout(ctx, 4*time.Second)
				_, connectErr := a.Connect(connCtx, svc.Address)
				connCancel()
				if connectErr != nil {
					return pairedMsg, "", fmt.Errorf("paired, but connecting to %s failed: %w", svc.Address, connectErr)
				}
				return pairedMsg, svc.Address, nil
			}
		} else if ctx.Err() != nil {
			return pairedMsg, "", ctx.Err()
		}
		if ctx.Err() != nil {
			return pairedMsg, "", ctx.Err()
		}

		remaining = time.Until(deadline)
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
	return MDNSService{}, false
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
// duplicates. A missing file yields an empty slice. A corrupt file is
// quarantined to *.corrupt-<timestamp> and the error is logged; callers that
// need the error should use LoadWithError.
func (s SavedEndpoints) Load() []string {
	list, _ := s.LoadWithError()
	return list
}

// LoadWithError is like Load but reports unreadable or corrupt files. When a
// corrupt file is successfully quarantined, the returned error is a
// *fileutil.CorruptError (see fileutil.Recovered) and any complete entries
// salvaged from the file are returned alongside it.
func (s SavedEndpoints) LoadWithError() ([]string, error) {
	if s.Path == "" {
		return nil, nil
	}
	data, found, rerr := fileutil.ReadFile(s.Path)
	if rerr != nil {
		err := fmt.Errorf("read saved endpoints %s: %w", s.Path, rerr)
		log.Printf("phoneglide: %v", err)
		return nil, err
	}
	if !found {
		return nil, nil
	}
	list, perr := decodeEndpoints(data)
	if perr != nil {
		err := fileutil.NewCorruptError(s.Path, fmt.Errorf("decode saved endpoints: %w", perr))
		log.Printf("phoneglide: %v", err)
		return list, err
	}
	return list, nil
}

func decodeEndpoints(data []byte) ([]string, error) {
	var raw []string
	if err := json.Unmarshal(data, &raw); err != nil {
		return salvageEndpoints(data), err
	}
	return cleanEndpointList(raw), nil
}

// salvageEndpoints recovers complete string elements from a truncated JSON
// array so partial data is not lost when the file is quarantined.
func salvageEndpoints(data []byte) []string {
	dec := json.NewDecoder(strings.NewReader(string(data)))
	tok, err := dec.Token()
	if err != nil {
		return nil
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '[' {
		return nil
	}
	var out []string
	for dec.More() {
		var ep string
		if err := dec.Decode(&ep); err != nil {
			break
		}
		out = append(out, ep)
	}
	return cleanEndpointList(out)
}

// loadForUpdate loads the list for a read-modify-write operation. A corrupt
// file that was successfully quarantined may be replaced with a fresh list; an
// unreadable file or a corrupt file that could not be quarantined must not be
// overwritten.
func (s SavedEndpoints) loadForUpdate() ([]string, error) {
	list, err := s.LoadWithError()
	if err != nil && !fileutil.Recovered(err) {
		return nil, err
	}
	return list, nil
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
	if err := s.preserveBeforeOverwrite(); err != nil {
		return err
	}
	if err := fileutil.WriteAtomic(s.Path, data, 0o600); err != nil {
		return fmt.Errorf("save endpoints: %w", err)
	}
	return nil
}

// preserveBeforeOverwrite ensures a direct Save cannot silently overwrite an
// unreadable file or a corrupt file that has not yet been quarantined.
func (s SavedEndpoints) preserveBeforeOverwrite() error {
	existing, found, err := fileutil.ReadFile(s.Path)
	if err != nil {
		return fmt.Errorf("refuse to overwrite unreadable endpoints %s: %w", s.Path, err)
	}
	if !found {
		return nil
	}
	if _, perr := decodeEndpoints(existing); perr != nil {
		cerr := fileutil.NewCorruptError(s.Path, fmt.Errorf("decode saved endpoints: %w", perr))
		log.Printf("phoneglide: %v", cerr)
		if !fileutil.Recovered(cerr) {
			return cerr
		}
	}
	return nil
}

// Add appends ep to the saved endpoint list if it is not already present.
func (s SavedEndpoints) Add(ep string) error {
	ep = strings.TrimSpace(ep)
	if ep == "" {
		return errors.New("endpoint is empty")
	}
	list, err := s.loadForUpdate()
	if err != nil {
		return err
	}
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
	list, err := s.loadForUpdate()
	if err != nil {
		return err
	}
	out := make([]string, 0, len(list))
	removed := false
	for _, existing := range list {
		if existing == ep {
			removed = true
			continue
		}
		out = append(out, existing)
	}
	if !removed {
		return nil
	}
	return s.Save(out)
}
