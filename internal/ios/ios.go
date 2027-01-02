// Package ios implements PhoneGlide's iOS driver. Discovery and metadata work
// on any iOS version through usbmuxd. Live mirroring/control targets iOS 27+
// CoreDevice services via pymobiledevice3; AirPlay via UxPlay is a passive
// fallback for older phones.
package ios

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alikhan37544/phoneglide/internal/model"
	"github.com/alikhan37544/phoneglide/internal/winproc"
)

type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	winproc.Configure(cmd, false)
	cmd.Env = pyMobileEnv()
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if ctx.Err() != nil {
		return out.Bytes(), ctx.Err()
	}
	return out.Bytes(), err
}

// PyMobileEnv returns the environment needed by long-lived pymobiledevice3
// child processes (for example the iOS mirror server started by core), not
// only short-lived discovery commands.
func PyMobileEnv() []string { return pyMobileEnv() }

// pyMobileEnv supplies the environment pymobiledevice3 needs on hosts where
// the platform's usbmuxd socket is exposed under an alternate name, and prefers
// Apple's no-root native tunnel on macOS for automatically chosen tunnels.
// Explicit user environment overrides are always preserved.
func pyMobileEnv() []string {
	env := os.Environ()
	set := func(key, value string) {
		if value == "" {
			return
		}
		prefix := key + "="
		for i, entry := range env {
			if strings.HasPrefix(entry, prefix) {
				env[i] = prefix + value
				return
			}
		}
		env = append(env, prefix+value)
	}
	if os.Getenv("USBMUXD_SOCKET_ADDRESS") == "" && os.Getenv("PYMOBILEDEVICE3_USBMUX") == "" {
		if socket := altUsbmuxdSocket(); socket != "" {
			set("USBMUXD_SOCKET_ADDRESS", socket)
		}
	}
	if runtime.GOOS == "darwin" && os.Getenv("PYMOBILEDEVICE3_DEFAULT_FALLBACK") == "" {
		set("PYMOBILEDEVICE3_DEFAULT_FALLBACK", "native")
	}
	return env
}

// altUsbmuxdSocket finds an active usbmuxd UNIX socket when the conventional
// path is missing. macOS can expose the live listener under a suffixed name
// (for example /var/run/usbmuxd_disabled) while launchd continues to report the
// canonical listener path; connecting to the actual socket keeps USB device
// discovery working instead of dropping off the usbmuxd transport entirely.
func altUsbmuxdSocket() string {
	if runtime.GOOS == "windows" {
		return ""
	}
	for _, candidate := range []string{"/var/run/usbmuxd", "/run/usbmuxd"} {
		if info, err := os.Stat(candidate); err == nil && info.Mode()&os.ModeSocket != 0 {
			return ""
		}
	}
	for _, dir := range []string{"/var/run", "/run"} {
		matches, _ := filepath.Glob(filepath.Join(dir, "usbmuxd*"))
		sort.Strings(matches)
		for _, candidate := range matches {
			info, err := os.Stat(candidate)
			if err != nil || info.Mode()&os.ModeSocket == 0 {
				continue
			}
			return candidate
		}
	}
	return ""
}

type cachedInfo struct {
	info    Info
	expires time.Time
}

type Info struct {
	UDID       string `json:"Identifier"`
	Name       string `json:"DeviceName"`
	Version    string `json:"ProductVersion"`
	Product    string `json:"ProductType"`
	Connection string `json:"ConnectionType"`
}

type Driver struct {
	ideviceID   string
	ideviceInfo string
	pyMobile    string
	uxplay      string
	Runner      Runner

	toolsMu sync.RWMutex

	mu    sync.Mutex
	cache map[string]cachedInfo

	wirelessMu    sync.Mutex
	wirelessAt    time.Time
	wirelessCache []Info
	wirelessAddr  map[string]string
	wirelessMeta  map[string]Info
	usbIDs        map[string]bool
}

func New(ideviceID, ideviceInfo, pyMobile, uxplay string) *Driver {
	return &Driver{
		ideviceID:    ideviceID,
		ideviceInfo:  ideviceInfo,
		pyMobile:     pyMobile,
		uxplay:       uxplay,
		Runner:       ExecRunner{},
		cache:        map[string]cachedInfo{},
		wirelessAddr: map[string]string{},
		wirelessMeta: map[string]Info{},
		usbIDs:       map[string]bool{},
	}
}

// UpdateTools refreshes resolved tool paths after runtime dependency
// installation without recreating the driver.
func (d *Driver) UpdateTools(ideviceID, ideviceInfo, pyMobile, uxplay string) {
	d.toolsMu.Lock()
	d.ideviceID = ideviceID
	d.ideviceInfo = ideviceInfo
	d.pyMobile = pyMobile
	d.uxplay = uxplay
	d.toolsMu.Unlock()
}

func (d *Driver) toolPaths() (ideviceID, ideviceInfo, pyMobile, uxplay string) {
	d.toolsMu.RLock()
	defer d.toolsMu.RUnlock()
	return d.ideviceID, d.ideviceInfo, d.pyMobile, d.uxplay
}

func (d *Driver) run(ctx context.Context, bin string, args ...string) ([]byte, error) {
	if bin == "" {
		return nil, errors.New("tool not installed")
	}
	return d.Runner.Run(ctx, bin, args...)
}

func ParseVersion(v string) (int, int) {
	parts := strings.Split(strings.TrimSpace(v), ".")
	parseMajor := func(s string) int {
		i := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == 0 {
			return 0
		}
		n, _ := strconv.Atoi(s[:i])
		return n
	}
	major := parseMajor(parts[0])
	minor := 0
	if len(parts) > 1 {
		minor = parseMajor(parts[1])
	}
	return major, minor
}

func SupportsCoreDeviceMirror(version string) bool {
	major, _ := ParseVersion(version)
	return major >= 27
}

func ParsePyMobileList(output string) []Info {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return nil
	}
	var infos []Info
	if err := json.Unmarshal([]byte(trimmed), &infos); err == nil {
		return infos
	}
	// Newer CLIs may wrap the list in an object.
	var wrapped struct {
		Devices []Info `json:"devices"`
		Result  []Info `json:"result"`
	}
	if err := json.Unmarshal([]byte(trimmed), &wrapped); err == nil {
		if len(wrapped.Devices) > 0 {
			return wrapped.Devices
		}
		return wrapped.Result
	}
	return nil
}

func (d *Driver) discoverPyMobile(ctx context.Context) ([]Info, error) {
	ideviceID, _, pyMobile, _ := d.toolPaths()
	if pyMobile == "" {
		return nil, errors.New("pymobiledevice3 not installed")
	}
	// pymobiledevice3 has a multi-second Python startup cost. Check the fast
	// libimobiledevice probe first when available; if usbmuxd has no USB
	// devices (or is not running), the usbmux list would be empty anyway.
	if ideviceID != "" {
		out, err := d.run(ctx, ideviceID, "-l")
		text := strings.TrimSpace(string(out))
		lower := strings.ToLower(text + " " + errString(err))
		if strings.Contains(lower, "unable to retrieve device list") || strings.Contains(lower, "no device found") {
			return nil, nil
		}
		if err == nil && text == "" {
			return nil, nil
		}
	}
	out, err := d.run(ctx, pyMobile, "usbmux", "list")
	if err != nil {
		return nil, err
	}
	return ParsePyMobileList(string(out)), nil
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// hasRemotePairRecords reports whether this host has any paired
// RemotePairing (Wi-Fi) iPhone records. Without one, `remote browse` can
// never yield a usable wireless device and its Python startup cost would
// otherwise block every discovery cycle.
func hasRemotePairRecords() bool {
	entries, err := os.ReadDir(pyMobileHome())
	if err != nil {
		return false
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && strings.HasPrefix(name, "remote_") && strings.HasSuffix(name, ".plist") {
			return true
		}
	}
	return false
}

// WirelessInfo is one device advertising Apple's RemotePairing service over
// Bonjour or reported by macOS's native remotepairingd browse.
type WirelessInfo struct {
	Identifier string `json:"identifier"`
	Address    string `json:"address,omitempty"`
	Port       int    `json:"port,omitempty"`
	Name       string `json:"name,omitempty"`
	Model      string `json:"model,omitempty"`
	Version    string `json:"version,omitempty"`
}

func decodeWirelessEntries(raw any) []WirelessInfo {
	var entries []map[string]any
	switch v := raw.(type) {
	case []any:
		for _, item := range v {
			if m, ok := item.(map[string]any); ok {
				entries = append(entries, m)
			}
		}
	case map[string]any:
		for _, key := range []string{"wifi", "devices", "result", "results"} {
			if arr, ok := v[key].([]any); ok {
				for _, item := range arr {
					if m, ok := item.(map[string]any); ok {
						entries = append(entries, m)
					}
				}
			}
		}
		if len(entries) == 0 {
			entries = append(entries, v)
		}
	}
	str := func(m map[string]any, keys ...string) string {
		for _, k := range keys {
			for mk, mv := range m {
				if strings.EqualFold(mk, k) {
					if s, ok := mv.(string); ok && s != "" {
						return s
					}
				}
			}
		}
		return ""
	}
	num := func(m map[string]any, key string) int {
		for mk, mv := range m {
			if !strings.EqualFold(mk, key) {
				continue
			}
			switch n := mv.(type) {
			case float64:
				return int(n)
			case string:
				v, _ := strconv.Atoi(n)
				return v
			}
		}
		return 0
	}
	var out []WirelessInfo
	for _, m := range entries {
		// Some native remoted responses nest the device under deviceInfo.
		if nested, ok := m["deviceInfo"].(map[string]any); ok {
			for k, v := range m {
				if _, exists := nested[k]; !exists {
					nested[k] = v
				}
			}
			m = nested
		}
		id := str(m, "identifier", "Identifier", "udid", "UDID", "UniqueDeviceID")
		addr := str(m, "address", "Address", "host", "Host")
		port := num(m, "port")
		if port == 0 {
			port = num(m, "Port")
		}
		if id == "" {
			continue
		}
		if addr == "" {
			// Native remotepairingd browse entries identify the device by UDID
			// and carry metadata inline instead of a Bonjour host:port.
			if port == 0 {
				port = 49152
			}
		}
		name := str(m, "name", "Name", "DeviceName")
		model := str(m, "model", "Model", "ProductType")
		version := str(m, "version", "Version", "ProductVersion", "OSVersion", "osVersion")
		kvs := map[string]string{}
		for key, value := range m {
			if strings.EqualFold(key, "deviceKVSData") {
				kvs = decodeDeviceKVS(value)
				break
			}
		}
		if name == "" {
			name = kvs["DeviceName"]
		}
		if model == "" {
			model = kvs["ProductType"]
			if model == "" {
				model = kvs["HardwareModel"]
			}
		}
		if version == "" {
			version = kvs["ProductVersion"]
		}
		out = append(out, WirelessInfo{
			Identifier: id,
			Address:    addr,
			Port:       port,
			Name:       name,
			Model:      model,
			Version:    version,
		})
	}
	return out
}

// ParseRemoteBrowse extracts paired Wi-Fi devices from `pymobiledevice3 remote
// browse` JSON output. It accepts both the Bonjour object shape and the
// native macOS remoted array shape. The CLI may list the same identifier on
// several addresses; prefer a routable IPv4 address over link-local/IPv6.
func ParseRemoteBrowse(output string) []WirelessInfo {
	var raw any
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &raw); err != nil {
		return nil
	}
	entries := decodeWirelessEntries(raw)
	rank := func(addr string) int {
		host := addr
		if h, _, err := net.SplitHostPort(addr); err == nil {
			host = h
		}
		host = strings.Trim(host, "[]")
		if i := strings.Index(host, "%"); i >= 0 {
			return 0
		}
		ip := net.ParseIP(host)
		if ip == nil {
			return 2
		}
		if ip4 := ip.To4(); ip4 != nil {
			if ip4.IsLinkLocalUnicast() {
				return 2
			}
			return 4
		}
		if ip.IsLinkLocalUnicast() {
			return 0
		}
		return 1
	}
	best := map[string]WirelessInfo{}
	order := []string{}
	for _, w := range entries {
		if w.Identifier == "" {
			continue
		}
		if w.Port <= 0 || w.Port > 65535 {
			w.Port = 49152
		}
		cur, ok := best[w.Identifier]
		if !ok {
			order = append(order, w.Identifier)
			best[w.Identifier] = w
			continue
		}
		if rank(w.Address) > rank(cur.Address) {
			best[w.Identifier] = w
		} else if rank(w.Address) == rank(cur.Address) {
			if cur.Address == "" && w.Address != "" {
				cur.Address = w.Address
			}
			if cur.Name == "" {
				cur.Name = w.Name
			}
			if cur.Model == "" {
				cur.Model = w.Model
			}
			if cur.Version == "" {
				cur.Version = w.Version
			}
			best[w.Identifier] = cur
		}
	}
	out := make([]WirelessInfo, 0, len(order))
	for _, id := range order {
		out = append(out, best[id])
	}
	return out
}

// ParseRemotePairingHosts extracts and ranks the host:port endpoints printed
// by `pymobiledevice3 bonjour remotepairing`. Routable IPv4 addresses are
// preferred over global IPv6 and link-local addresses.
func ParseRemotePairingHosts(output string) []string {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return nil
	}
	var entries []struct {
		Hostname string `json:"hostname"`
		Port     int    `json:"port"`
	}
	if err := json.Unmarshal([]byte(trimmed), &entries); err != nil {
		return nil
	}
	type candidate struct {
		addr string
		rank int
	}
	seen := map[string]bool{}
	candidates := make([]candidate, 0, len(entries))
	for _, entry := range entries {
		host := strings.TrimSpace(entry.Hostname)
		if host == "" {
			continue
		}
		port := entry.Port
		if port <= 0 || port > 65535 {
			port = 49152
		}
		addr := net.JoinHostPort(host, strconv.Itoa(port))
		if seen[addr] {
			continue
		}
		seen[addr] = true
		rank := 0
		checkHost := host
		if zone := strings.Index(checkHost, "%"); zone >= 0 {
			if strings.HasPrefix(checkHost[zone+1:], "lo") {
				continue
			}
			checkHost = checkHost[:zone]
		}
		if ip := net.ParseIP(strings.Trim(checkHost, "[]")); ip != nil {
			if ip.IsLoopback() || ip.IsUnspecified() {
				continue
			}
			if ip4 := ip.To4(); ip4 != nil {
				switch {
				case ip4.IsLinkLocalUnicast():
					rank = 1
				case ip4.IsPrivate():
					rank = 5
				default:
					rank = 4
				}
			} else if ip.IsLinkLocalUnicast() {
				rank = 2
			} else {
				rank = 3
			}
		} else {
			rank = 4
		}
		candidates = append(candidates, candidate{addr: addr, rank: rank})
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].rank > candidates[j].rank })
	out := make([]string, 0, len(candidates))
	for _, item := range candidates {
		out = append(out, item.addr)
	}
	return out
}

func hasRemotePairRecordFile(identifier string) bool {
	if identifier == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(pyMobileHome(), "remote_"+identifier+".plist"))
	return err == nil
}

func applyLockdownMeta(raw map[string]any, info *Info) {
	if raw == nil {
		return
	}
	if info.Name == "" {
		if v, _ := raw["DeviceName"].(string); v != "" {
			info.Name = v
		}
	}
	if info.Version == "" {
		if v, _ := raw["ProductVersion"].(string); v != "" {
			info.Version = v
		}
	}
	if info.Product == "" {
		if v, _ := raw["ProductType"].(string); v != "" {
			info.Product = v
		}
	}
}

// resolveRemotePairingEndpoint maps a native macOS browse entry (which has a
// UDID but no network address) to the phone's RemotePairing host:port using
// Bonjour without requiring root. Calling with each candidate also validates
// the endpoint and returns lockdown metadata for the device.
func (d *Driver) resolveRemotePairingEndpoint(ctx context.Context, pyMobile, udid string) (string, map[string]any) {
	if pyMobile == "" || udid == "" || !hasRemotePairRecordFile(udid) {
		return "", nil
	}
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", nil
			case <-time.After(250 * time.Millisecond):
			}
		}
		bctx, bcancel := context.WithTimeout(ctx, 7*time.Second)
		out, err := d.run(bctx, pyMobile, "bonjour", "remotepairing", "--timeout", "2")
		bcancel()
		if err != nil {
			continue
		}
		addrs := ParseRemotePairingHosts(string(out))
		if len(addrs) == 0 {
			continue
		}
		preferred4 := make([]string, 0, len(addrs))
		routable := make([]string, 0, len(addrs))
		for _, addr := range addrs {
			host, _, splitErr := net.SplitHostPort(addr)
			if splitErr != nil {
				continue
			}
			ip := net.ParseIP(strings.Trim(host, "[]"))
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
				// Link-local addresses on macOS are the USB NCM link, not Wi-Fi;
				// using one would make the device disappear when the cable is
				// unplugged.
				continue
			}
			routable = append(routable, addr)
			if ip.To4() != nil {
				preferred4 = append(preferred4, addr)
			}
		}
		if len(preferred4) == 1 {
			// Exactly one routable IPv4 endpoint is advertised, which is the
			// common single-iPhone case. Use it directly to avoid an extra slow
			// Python startup for a validation round-trip.
			return preferred4[0], nil
		}
		for _, addr := range routable {
			mctx, mcancel := context.WithTimeout(ctx, 6*time.Second)
			metaOut, metaErr := d.run(mctx, pyMobile, "lockdown", "info", "--remotepairing-host", addr, "--udid", udid)
			mcancel()
			if metaErr != nil {
				continue
			}
			var raw map[string]any
			if json.Unmarshal(metaOut, &raw) != nil {
				raw = nil
			}
			return addr, raw
		}
	}
	return "", nil
}

func pyMobileHome() string {
	home, _ := os.UserHomeDir()
	legacy := filepath.Join(home, ".pymobiledevice3")
	if st, err := os.Stat(legacy); err == nil && st.IsDir() {
		return legacy
	}
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" && filepath.IsAbs(xdg) {
		return filepath.Join(xdg, "pymobiledevice3")
	}
	switch runtime.GOOS {
	case "darwin":
		// Older pymobiledevice3 releases stored records under Application
		// Support; current releases follow XDG (~/.local/share). Read the
		// legacy location when it exists, otherwise use the XDG path.
		appSupport := filepath.Join(home, "Library", "Application Support", "pymobiledevice3")
		if st, err := os.Stat(appSupport); err == nil && st.IsDir() {
			return appSupport
		}
		return filepath.Join(home, ".local", "share", "pymobiledevice3")
	case "windows":
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			return filepath.Join(local, "pymobiledevice3")
		}
		return filepath.Join(home, "AppData", "Local", "pymobiledevice3")
	default:
		return filepath.Join(home, ".local", "share", "pymobiledevice3")
	}
}

func parsePlistStrings(data []byte) map[string]string {
	out := map[string]string{}
	dec := xml.NewDecoder(bytes.NewReader(data))
	lastKey := ""
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "key":
			var key string
			if dec.DecodeElement(&key, &start) == nil {
				lastKey = strings.TrimSpace(key)
			}
		case "string":
			var val string
			if dec.DecodeElement(&val, &start) == nil && lastKey != "" {
				out[lastKey] = val
				lastKey = ""
			}
		}
	}
	return out
}

func readPairRecord(identifier string) map[string]string {
	path := filepath.Join(pyMobileHome(), "remote_"+identifier+".plist")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return parsePlistStrings(data)
}

// WirelessInfos returns paired iPhones currently reachable over RemotePairing
// (Wi-Fi/hotspot), bypassing USB/wireless de-duplication.
func (d *Driver) WirelessInfos(ctx context.Context) []Info {
	return d.discoverWireless(ctx)
}

// WirelessInfosFresh bypasses the short-lived Bonjour discovery cache. It is
// used after enabling Wi-Fi/RemotePairing so reconnect polling sees new
// devices immediately.
func (d *Driver) WirelessInfosFresh(ctx context.Context) []Info {
	d.wirelessMu.Lock()
	d.wirelessAt = time.Time{}
	d.wirelessMu.Unlock()
	return d.discoverWireless(ctx)
}

func (d *Driver) cachedWirelessMeta(id string) (Info, bool) {
	d.wirelessMu.Lock()
	defer d.wirelessMu.Unlock()
	info, ok := d.wirelessMeta[id]
	return info, ok
}

func (d *Driver) storeWirelessMeta(id string, info Info) {
	d.wirelessMu.Lock()
	defer d.wirelessMu.Unlock()
	if d.wirelessMeta == nil {
		d.wirelessMeta = map[string]Info{}
	}
	d.wirelessMeta[id] = info
}

func (d *Driver) discoverWireless(ctx context.Context) []Info {
	_, _, pyMobile, _ := d.toolPaths()
	if pyMobile == "" {
		return nil
	}
	// On macOS the native remotepairingd browse works without root and can
	// discover a phone reachable over USB/NCM or the local network even when
	// no pymobiledevice3 RemotePairing record exists yet. The record check is
	// only a fast-path skip for the Bonjour browse on other platforms.
	if runtime.GOOS != "darwin" && !hasRemotePairRecords() {
		d.wirelessMu.Lock()
		d.wirelessAt = time.Now()
		d.wirelessCache = nil
		d.wirelessAddr = map[string]string{}
		d.wirelessMu.Unlock()
		return nil
	}
	d.wirelessMu.Lock()
	if time.Since(d.wirelessAt) < 8*time.Second {
		out := append([]Info(nil), d.wirelessCache...)
		d.wirelessMu.Unlock()
		return out
	}
	d.wirelessMu.Unlock()

	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	args := []string{"remote", "browse", "--timeout", "1.2"}
	if runtime.GOOS != "darwin" {
		// On macOS with pymobiledevice3 11.85+, the native remotepairingd browse
		// works without root and is the default. Forcing --no-native makes the
		// CLI suspend Apple's remoted daemon, which fails with an access-denied
		// error in a normal user session.
		args = append(args, "--no-native")
	}
	out, err := d.run(cctx, pyMobile, args...)
	if err != nil && runtime.GOOS == "darwin" {
		out, err = d.run(cctx, pyMobile, "remote", "browse", "--timeout", "1.2", "--no-native")
	}
	cancel()
	if err != nil {
		// Transient Bonjour/CLI failure: keep the last known wireless devices
		// and retry sooner instead of dropping the phone for a full TTL.
		d.wirelessMu.Lock()
		d.wirelessAt = time.Now().Add(-5 * time.Second)
		old := append([]Info(nil), d.wirelessCache...)
		d.wirelessMu.Unlock()
		return old
	}
	infos := []Info{}
	addrs := map[string]string{}
	{
		for _, w := range ParseRemoteBrowse(string(out)) {
			addr := ""
			if w.Address != "" {
				addr = net.JoinHostPort(w.Address, strconv.Itoa(w.Port))
			}
			var resolvedMeta map[string]any
			if addr == "" && runtime.GOOS == "darwin" {
				// Native remotepairingd only reports the UDID. For an iPhone
				// paired for Wi-Fi RemotePairing, resolve its host:port over
				// Bonjour so it remains usable after the USB cable is removed.
				if prev := d.wirelessEndpoint(w.Identifier); prev != "" {
					addr = prev
				} else if resolved, raw := d.resolveRemotePairingEndpoint(ctx, pyMobile, w.Identifier); resolved != "" {
					addr = resolved
					resolvedMeta = raw
				}
			}
			if addr != "" {
				addrs[w.Identifier] = addr
			}
			info, ok := d.cachedWirelessMeta(w.Identifier)
			if !ok {
				info = Info{UDID: w.Identifier, Name: w.Name, Product: w.Model, Version: w.Version}
				applyLockdownMeta(resolvedMeta, &info)
				resolvedMeta = nil
				if addr != "" && (info.Name == "" || info.Version == "" || info.Product == "") {
					mctx, mcancel := context.WithTimeout(ctx, 4*time.Second)
					if metaOut, metaErr := d.run(mctx, pyMobile, "lockdown", "info", "--remotepairing-host", addr, "--udid", w.Identifier); metaErr == nil {
						var raw map[string]any
						if json.Unmarshal(metaOut, &raw) == nil {
							applyLockdownMeta(raw, &info)
						}
					}
					mcancel()
				}
				if info.Name == "" || info.Version == "" {
					record := readPairRecord(w.Identifier)
					if info.Name == "" {
						info.Name = record["peer_name"]
					}
					if info.Product == "" {
						info.Product = record["peer_model"]
					}
				}
				if info.Name != "" || info.Version != "" || info.Product != "" {
					d.storeWirelessMeta(w.Identifier, info)
				}
			} else {
				// Refresh mutable metadata (e.g. after an iOS update or rename)
				// while keeping previously resolved RemotePairing identity intact.
				if info.Name == "" {
					info.Name = w.Name
				}
				if info.Product == "" {
					info.Product = w.Model
				}
				if info.Version == "" {
					info.Version = w.Version
				}
			}
			if info.Name == "" {
				info.Name = "iPhone"
			}
			if info.Product == "" {
				info.Product = "iPhone"
			}
			info.Connection = "Network"
			infos = append(infos, info)
		}
	}
	d.wirelessMu.Lock()
	d.wirelessAt = time.Now()
	d.wirelessCache = infos
	d.wirelessAddr = addrs
	d.wirelessMu.Unlock()
	return append([]Info(nil), infos...)
}

func (d *Driver) wirelessEndpoint(udid string) string {
	d.wirelessMu.Lock()
	defer d.wirelessMu.Unlock()
	return d.wirelessAddr[udid]
}

// WirelessEndpoint returns the last known RemotePairing host:port for a UDID.
func (d *Driver) WirelessEndpoint(udid string) string {
	return d.wirelessEndpoint(udid)
}

// deviceArgs returns the pymobiledevice3 device-selection flags for a USB
// device or a RemotePairing (Wi-Fi) device.
func (d *Driver) deviceArgs(udid string) []string {
	d.wirelessMu.Lock()
	usb := d.usbIDs[udid]
	addr := d.wirelessAddr[udid]
	d.wirelessMu.Unlock()
	if !usb && addr != "" {
		return []string{"--remotepairing-host", addr, "--udid", udid}
	}
	return []string{"--udid", udid}
}

func (d *Driver) discoverLibIMobile(ctx context.Context) ([]Info, error) {
	ideviceID, ideviceInfo, _, _ := d.toolPaths()
	if ideviceID == "" {
		return nil, errors.New("idevice_id not installed")
	}
	out, err := d.run(ctx, ideviceID, "-l")
	if err != nil {
		return nil, err
	}
	var infos []Info
	seen := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		udid := strings.TrimSpace(line)
		if udid == "" || strings.HasPrefix(udid, "No device") || seen[udid] {
			continue
		}
		seen[udid] = true
		info := Info{UDID: udid, Connection: "USB"}
		if ideviceInfo != "" {
			for _, kv := range [][2]string{{"DeviceName", "name"}, {"ProductVersion", "version"}, {"ProductType", "product"}} {
				if val, err := d.run(ctx, ideviceInfo, "-u", udid, "-k", kv[0]); err == nil {
					v := strings.TrimSpace(string(val))
					switch kv[1] {
					case "name":
						info.Name = v
					case "version":
						info.Version = v
					case "product":
						info.Product = v
					}
				}
			}
		}
		infos = append(infos, info)
	}
	return infos, nil
}

func transportFromConnection(connection string) string {
	switch strings.ToLower(strings.TrimSpace(connection)) {
	case "usb":
		return model.TransportUSB
	case "network", "wifi", "wi-fi":
		return model.TransportWiFi
	default:
		return model.TransportUSB
	}
}

func (d *Driver) Discover(ctx context.Context) ([]model.Device, error) {
	_, _, pyMobile, uxplay := d.toolPaths()
	dctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	ctx = dctx
	infos, err := d.discoverPyMobile(ctx)
	if err != nil || len(infos) == 0 {
		if libInfos, libErr := d.discoverLibIMobile(ctx); libErr == nil && len(libInfos) > 0 {
			infos = libInfos
			err = nil
		}
	}
	usbSet := map[string]bool{}
	usbNames := map[string]bool{}
	for _, info := range infos {
		if transportFromConnection(info.Connection) != model.TransportUSB {
			continue
		}
		if info.UDID != "" {
			usbSet[info.UDID] = true
		}
		if name := strings.ToLower(strings.TrimSpace(info.Name)); name != "" {
			usbNames[name] = true
		}
	}
	d.wirelessMu.Lock()
	d.usbIDs = usbSet
	d.wirelessMu.Unlock()
	wireless := d.discoverWireless(ctx)
	if err != nil && len(wireless) == 0 {
		return nil, err
	}
	// Prefer the USB entry when the same phone is reachable both ways.
	infos = append(infos, wireless...)
	devices := make([]model.Device, 0, len(infos))
	seen := map[string]bool{}
	for _, info := range infos {
		if info.UDID == "" || seen[info.UDID] {
			continue
		}
		seen[info.UDID] = true
		transport := transportFromConnection(info.Connection)
		name := info.Name
		if name == "" {
			name = "iPhone"
		}
		if transport == model.TransportWiFi && usbNames[strings.ToLower(strings.TrimSpace(name))] {
			continue
		}
		version := info.Version
		if version == "" && transport != model.TransportWiFi {
			version = d.version(ctx, info.UDID)
		}
		modelName := info.Product
		if modelName == "" {
			modelName = "iPhone"
		}
		osName := "iOS"
		if version != "" {
			osName = "iOS " + version
		}
		major, _ := ParseVersion(version)
		address := info.UDID
		if transport == model.TransportWiFi {
			if ep := d.wirelessEndpoint(info.UDID); ep != "" {
				address = ep
			}
		}
		dev := model.Device{
			ID:        "ios:" + info.UDID,
			Driver:    model.DriverIOS,
			Name:      name,
			Model:     modelName,
			OS:        osName,
			Serial:    info.UDID,
			Transport: transport,
			Address:   address,
			State:     model.StateOnline,
			Battery:   -1,
			Capabilities: model.Capabilities{
				Wireless:  true,
				Bluetooth: true, // host Bluetooth bootstrap; not used for iOS mirroring
				Notes:     []string{},
			},
		}
		if major >= 27 && pyMobile != "" {
			dev.Capabilities.Mirror = true
			dev.Capabilities.CoreDevice = true
			dev.Capabilities.Control = true
			dev.Capabilities.Audio = true
			dev.Capabilities.Apps = true
			dev.Capabilities.Clipboard = true
			dev.Capabilities.Screenshot = true
			if uxplay != "" {
				dev.Capabilities.AirPlay = true
			}
			note := "iOS 27+ CoreDevice: requires Developer Mode and a mounted Developer Disk Image"
			if transport == model.TransportWiFi {
				note = "Wireless CoreDevice over RemotePairing (Wi-Fi/hotspot). Keep the phone and computer on the same network; USB stays the fastest transport."
			}
			dev.Capabilities.Notes = append(dev.Capabilities.Notes, note)
		} else if uxplay != "" {
			dev.Capabilities.Mirror = true
			dev.Capabilities.AirPlay = true
			dev.Capabilities.Notes = append(dev.Capabilities.Notes,
				"View-only AirPlay fallback via UxPlay (passive; no remote control) is available")
		} else {
			dev.Capabilities.Notes = append(dev.Capabilities.Notes,
				"Live CoreDevice mirroring needs iOS 27+ and pymobiledevice3; install uxplay for passive AirPlay mirroring on older iOS")
		}
		if dev.Capabilities.Mirror {
			dev.Capabilities.Notes = append(dev.Capabilities.Notes,
				"Apps launch on the iPhone's single display; iOS does not allow separate per-app virtual windows")
		}
		devices = append(devices, dev)
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].ID < devices[j].ID })
	return devices, nil
}

func (d *Driver) version(ctx context.Context, udid string) string {
	_, ideviceInfo, _, _ := d.toolPaths()
	if ideviceInfo == "" {
		return ""
	}
	vctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := d.run(vctx, ideviceInfo, "-u", udid, "-k", "ProductVersion")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (d *Driver) Detail(ctx context.Context, udid string) (map[string]string, error) {
	_, ideviceInfo, pyMobile, _ := d.toolPaths()
	detail := map[string]string{}
	if ideviceInfo != "" {
		keys := []string{"DeviceName", "ProductType", "ProductVersion", "BuildVersion", "SerialNumber", "UniqueDeviceID", "BatteryCurrentCapacity", "WiFiAddress"}
		for _, key := range keys {
			out, err := d.run(ctx, ideviceInfo, "-u", udid, "-k", key)
			if err != nil {
				continue
			}
			if v := strings.TrimSpace(string(out)); v != "" {
				detail[key] = v
			}
		}
	}
	if len(detail) == 0 && pyMobile != "" {
		infos, err := d.discoverPyMobile(ctx)
		if err == nil {
			for _, info := range infos {
				if info.UDID == udid {
					detail["DeviceName"] = info.Name
					detail["ProductType"] = info.Product
					detail["ProductVersion"] = info.Version
					detail["ConnectionType"] = info.Connection
				}
			}
		}
	}
	if len(detail) == 0 {
		if addr := d.wirelessEndpoint(udid); addr != "" {
			d.wirelessMu.Lock()
			for _, info := range d.wirelessCache {
				if info.UDID == udid {
					detail["DeviceName"] = info.Name
					detail["ProductType"] = info.Product
					detail["ProductVersion"] = info.Version
					detail["ConnectionType"] = "Wi-Fi"
					detail["RemotePairing"] = addr
					break
				}
			}
			d.wirelessMu.Unlock()
		}
	}
	if len(detail) == 0 {
		return nil, fmt.Errorf("no details available for iOS device %s", udid)
	}
	return detail, nil
}

// EnableWireless enables Wi-Fi connections and performs promptless
// RemotePairing setup over an existing trusted USB connection. It must be
// called with the USB UDID while the iPhone is connected by cable.
func (d *Driver) EnableWireless(ctx context.Context, udid string) (string, error) {
	_, _, pyMobile, _ := d.toolPaths()
	if pyMobile == "" {
		return "", errors.New("pymobiledevice3 is not installed")
	}
	var msgs []string
	if out, err := d.run(ctx, pyMobile, "lockdown", "wifi-connections", "on", "--udid", udid); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("could not enable Wi-Fi connections: %s", msg)
	} else {
		msgs = append(msgs, "Wi-Fi connections enabled")
	}
	if out, err := d.run(ctx, pyMobile, "lockdown", "remotepairing", "--pair", "--udid", udid); err != nil {
		// Already-paired devices may exit non-zero after reporting completion.
		msg := strings.TrimSpace(string(out))
		lower := strings.ToLower(msg)
		if !strings.Contains(lower, "already paired") && !strings.Contains(lower, "remote pairing completed") && !strings.Contains(lower, "remote pairing already") {
			if msg == "" {
				msg = err.Error()
			}
			return "", fmt.Errorf("could not pair RemotePairing: %s", msg)
		}
		msgs = append(msgs, "RemotePairing already paired")
	} else {
		msgs = append(msgs, "RemotePairing paired")
	}
	d.wirelessMu.Lock()
	d.wirelessAt = time.Time{}
	d.wirelessCache = nil
	d.wirelessAddr = map[string]string{}
	d.wirelessMu.Unlock()
	return strings.Join(msgs, "; "), nil
}

func (d *Driver) MirrorCommand(udid string, port int, noAudio bool) (string, []string, error) {
	_, _, pyMobile, _ := d.toolPaths()
	if pyMobile == "" {
		return "", nil, errors.New("pymobiledevice3 is not installed; install it to mirror iOS 27+ devices")
	}
	if port <= 0 {
		return "", nil, errors.New("invalid viewer port")
	}
	args := []string{"developer", "core-device", "display", "serve-web", "--bind", "127.0.0.1", "--http-port", strconv.Itoa(port)}
	if noAudio {
		args = append(args, "--no-audio")
	}
	args = append(args, d.deviceArgs(udid)...)
	return pyMobile, args, nil
}

// NativeMirrorCommand starts pymobiledevice3's RFB server, which decodes the
// CoreDevice HEVC stream on the host (VideoToolbox on macOS, libav elsewhere)
// and serves Raw BGRA frames. PhoneGlide's built-in viewer consumes this, so
// browsers never need HEVC WebCodecs support.
func (d *Driver) NativeMirrorCommand(udid string, port int) (string, []string, error) {
	_, _, pyMobile, _ := d.toolPaths()
	if pyMobile == "" {
		return "", nil, errors.New("pymobiledevice3 is not installed; install it for iOS 27+ CoreDevice features")
	}
	if port <= 0 {
		return "", nil, errors.New("invalid viewer port")
	}
	args := []string{
		"developer", "core-device", "display", "serve-vnc",
		"--bind", "127.0.0.1",
		"--port", strconv.Itoa(port),
		"--decoder", "auto",
	}
	args = append(args, d.deviceArgs(udid)...)
	return pyMobile, args, nil
}

func (d *Driver) AirPlayCommand(title string) (string, []string, error) {
	_, _, _, uxplay := d.toolPaths()
	if uxplay == "" {
		return "", nil, errors.New("uxplay is not installed; install UxPlay for AirPlay mirroring on older iPhones")
	}
	if title == "" {
		title = "PhoneGlide"
	}
	return uxplay, []string{"-n", title, "-vsync", "no"}, nil
}

// ---- iOS 27+ CoreDevice features ----

func (d *Driver) coreDevice(ctx context.Context, udid string, args ...string) ([]byte, error) {
	_, _, pyMobile, _ := d.toolPaths()
	if pyMobile == "" {
		return nil, errors.New("pymobiledevice3 is not installed; install it for iOS 27+ CoreDevice features")
	}
	full := append([]string{"developer", "core-device"}, args...)
	full = append(full, d.deviceArgs(udid)...)
	return d.run(ctx, pyMobile, full...)
}

func stringValue(v any) string {
	switch value := v.(type) {
	case string:
		return value
	case map[string]any:
		for _, k := range []string{"_0", "string", "value"} {
			if s, ok := value[k].(string); ok {
				return s
			}
		}
	}
	return ""
}

func firstString(m map[string]any, keys ...string) string {
	for _, key := range keys {
		if v, ok := m[key]; ok {
			if s := stringValue(v); s != "" {
				return s
			}
		}
	}
	return ""
}

// ParseAppsJSON extracts bundle IDs and display names from CoreDevice list-apps
// output. The exact schema is private and varies between iOS/Xcode builds, so
// several common key spellings are accepted.
func ParseAppsJSON(output string) []model.App {
	trimmed := strings.TrimSpace(output)
	var raw []map[string]any
	if err := json.Unmarshal([]byte(trimmed), &raw); err != nil {
		// Some versions print one JSON object per line.
		for _, line := range strings.Split(trimmed, "\n") {
			var item map[string]any
			if json.Unmarshal([]byte(strings.TrimSpace(line)), &item) == nil && item != nil {
				raw = append(raw, item)
			}
		}
	}
	seen := map[string]bool{}
	apps := make([]model.App, 0, len(raw))
	for _, item := range raw {
		bundle := firstString(item, "bundleIdentifier", "bundleIdentifierString", "BundleIdentifier", "CFBundleIdentifier", "identifier", "id")
		if bundle == "" || seen[bundle] {
			continue
		}
		seen[bundle] = true
		label := firstString(item, "displayName", "localizedName", "name", "CFBundleDisplayName", "bundleDisplayName", "applicationName")
		if label == "" {
			label = bundle
		}
		system := false
		if t := firstString(item, "applicationType", "type", "bundleType"); t != "" {
			system = !strings.EqualFold(t, "User") && !strings.EqualFold(t, "user")
		}
		if v, ok := item["isSystem"].(bool); ok {
			system = v
		}
		apps = append(apps, model.App{Package: bundle, Label: label, System: system})
	}
	// Prefer launchable user apps first, then sort by label.
	sort.SliceStable(apps, func(i, j int) bool {
		if apps[i].System != apps[j].System {
			return !apps[i].System
		}
		return strings.ToLower(apps[i].Label) < strings.ToLower(apps[j].Label)
	})
	return apps
}

func (d *Driver) Apps(ctx context.Context, udid string) ([]model.App, error) {
	out, err := d.coreDevice(ctx, udid, "list-apps")
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("iOS CoreDevice app listing failed (needs Developer Mode + mounted Developer Disk Image): %s", msg)
	}
	return ParseAppsJSON(string(out)), nil
}

var bundleRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

func (d *Driver) LaunchApp(ctx context.Context, udid, bundle string) (string, error) {
	if len(bundle) > 255 || !bundleRe.MatchString(bundle) {
		return "", errors.New("invalid iOS bundle identifier")
	}
	out, err := d.coreDevice(ctx, udid, "launch-application", bundle)
	msg := strings.TrimSpace(string(out))
	if err != nil {
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("iOS app launch failed: %s", msg)
	}
	return msg, nil
}

func (d *Driver) ClipboardGet(ctx context.Context, udid string) (string, error) {
	out, err := d.coreDevice(ctx, udid, "paste")
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("iOS clipboard read failed: %s", msg)
	}
	return string(out), nil
}

func (d *Driver) ClipboardSet(ctx context.Context, udid, text string) error {
	_, _, pyMobile, _ := d.toolPaths()
	if pyMobile == "" {
		return errors.New("pymobiledevice3 is not installed; install it for iOS 27+ CoreDevice features")
	}
	args := append([]string{"developer", "core-device", "copy"}, d.deviceArgs(udid)...)
	cmd := exec.CommandContext(ctx, pyMobile, args...)
	winproc.Configure(cmd, false)
	cmd.Env = pyMobileEnv()
	cmd.Stdin = strings.NewReader(text)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("iOS clipboard write failed: %s", msg)
	}
	return nil
}

// Orientation returns the primary display's current orientation label
// ("rot0", "rot90", "rot180", "rot270") from CoreDevice display info.
func (d *Driver) Orientation(ctx context.Context, udid string) (string, error) {
	out, err := d.coreDevice(ctx, udid, "get-display-info")
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("iOS display info failed: %s", msg)
	}
	var parsed struct {
		Displays []map[string]any `json:"displays"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return "", fmt.Errorf("invalid iOS display info: %w", err)
	}
	choose := func(match func(map[string]any) bool) map[string]any {
		for _, d := range parsed.Displays {
			if match(d) {
				return d
			}
		}
		return nil
	}
	disp := choose(func(m map[string]any) bool { v, _ := m["current"].(bool); return v })
	if disp == nil {
		disp = choose(func(m map[string]any) bool { v, _ := m["primary"].(bool); return v })
	}
	if disp == nil && len(parsed.Displays) > 0 {
		disp = parsed.Displays[0]
	}
	if disp == nil {
		return "rot0", nil
	}
	orient, _ := disp["currentOrientation"].(string)
	switch orient {
	case "rot0", "rot90", "rot180", "rot270":
		return orient, nil
	default:
		return "rot0", nil
	}
}

func (d *Driver) Screenshot(ctx context.Context, udid string) ([]byte, error) {
	_, _, pyMobile, _ := d.toolPaths()
	if pyMobile == "" {
		return nil, errors.New("pymobiledevice3 is not installed; install it for iOS 27+ CoreDevice features")
	}
	tmp, err := os.CreateTemp("", "phoneglide-ios-shot-*.png")
	if err != nil {
		return nil, errors.New("cannot stage iOS screenshot")
	}
	name := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(name)
	args := append([]string{"developer", "core-device", "screen-capture", "screenshot", name}, d.deviceArgs(udid)...)
	out, err := d.run(ctx, pyMobile, args...)
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("iOS screenshot failed: %s", msg)
	}
	data, err := os.ReadFile(name)
	if err != nil || len(data) == 0 {
		return nil, errors.New("iOS screenshot produced no image")
	}
	return data, nil
}
