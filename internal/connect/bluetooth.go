package connect

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
)

// BTDevice describes a Bluetooth device known to BlueZ.
type BTDevice struct {
	Address   string `json:"address"`
	Name      string `json:"name"`
	Paired    bool   `json:"paired"`
	Connected bool   `json:"connected"`
	Trusted   bool   `json:"trusted"`
}

// PANConnection is an active NetworkManager Bluetooth PAN connection.
type PANConnection struct {
	Name   string `json:"name"`
	Device string `json:"device"`
	State  string `json:"state"`
}

// BTStatus is a snapshot of the host Bluetooth adapter and PAN connections.
type BTStatus struct {
	Available bool            `json:"available"`
	Powered   bool            `json:"powered"`
	Address   string          `json:"address"`
	Name      string          `json:"name"`
	Devices   []BTDevice      `json:"devices"`
	PAN       []PANConnection `json:"pan"`
	Error     string          `json:"error"`
}

// Bluetooth wraps host-side BlueZ and NetworkManager tools.
type Bluetooth struct {
	Bluetoothctl string // binary name/path; default "bluetoothctl"
	NMCLI        string // binary name/path; default "nmcli"
	Runner       Runner // command runner; default ExecRunner
}

func (b Bluetooth) btBinary() string {
	if b.Bluetoothctl != "" {
		return b.Bluetoothctl
	}
	return "bluetoothctl"
}

func (b Bluetooth) nmcliBinary() string {
	if b.NMCLI != "" {
		return b.NMCLI
	}
	return "nmcli"
}

func (b Bluetooth) runner() Runner {
	if b.Runner != nil {
		return b.Runner
	}
	return ExecRunner{}
}

// Status reports the adapter state, known devices, and active Bluetooth PAN
// connections. It avoids per-device `bluetoothctl info` calls, instead using
// `devices Paired|Connected|Trusted` filters when supported. Missing
// bluetoothctl or a powered-off adapter is reported with Available=false and a
// human-readable Error.
func (b Bluetooth) Status(ctx context.Context) BTStatus {
	var status BTStatus
	r := b.runner()

	showOut, err := r.Run(ctx, b.btBinary(), "show")
	if err != nil {
		status.Error = "bluetoothctl unavailable: " + err.Error()
		if msg := cleanMessage(showOut); msg != "" {
			status.Error += ": " + msg
		}
		return status
	}
	powered, address, name := ParseBTCtlShow(string(showOut))
	status.Powered = powered
	status.Address = address
	status.Name = name
	if !powered {
		status.Available = false
		if address == "" && name == "" {
			status.Error = "no Bluetooth controller available"
		} else {
			status.Error = "Bluetooth is powered off; turn it on with 'bluetoothctl power on'"
		}
		return status
	}
	status.Available = true

	devOut, devErr := r.Run(ctx, b.btBinary(), "devices")
	if devErr != nil {
		status.Error = "bluetoothctl devices: " + devErr.Error()
		if msg := cleanMessage(devOut); msg != "" {
			status.Error += ": " + msg
		}
	} else {
		devices := ParseBTDevices(string(devOut))
		if len(devices) > 0 {
			paired := b.addressSet(ctx, r, "Paired")
			connected := b.addressSet(ctx, r, "Connected")
			trusted := b.addressSet(ctx, r, "Trusted")
			for i := range devices {
				key := strings.ToUpper(devices[i].Address)
				devices[i].Paired = paired[key]
				devices[i].Connected = connected[key]
				devices[i].Trusted = trusted[key]
			}
		}
		status.Devices = devices
	}

	nmOut, nmErr := r.Run(ctx, b.nmcliBinary(), "-t", "-f", "NAME,TYPE,DEVICE,STATE", "connection", "show", "--active")
	if nmErr == nil {
		status.PAN = ParseNMCLIActive(string(nmOut))
	}
	return status
}

func (b Bluetooth) addressSet(ctx context.Context, r Runner, filter string) map[string]bool {
	out, err := r.Run(ctx, b.btBinary(), "devices", filter)
	if err != nil {
		return nil
	}
	set := make(map[string]bool)
	for _, line := range strings.Split(stripANSI(string(out)), "\n") {
		line = strings.ReplaceAll(line, "\r", " ")
		for _, tok := range strings.Fields(line) {
			tok = strings.Trim(tok, ",;()[]")
			if ValidMAC(tok) {
				set[strings.ToUpper(tok)] = true
			}
		}
	}
	return set
}

// Scan runs `bluetoothctl --timeout <seconds> scan on` with seconds clamped to
// the range 3..20 and parses discovered devices from the output.
func (b Bluetooth) Scan(ctx context.Context, seconds int) ([]BTDevice, error) {
	if seconds < 3 {
		seconds = 3
	}
	if seconds > 20 {
		seconds = 20
	}
	out, err := b.runner().Run(ctx, b.btBinary(), "--timeout", strconv.Itoa(seconds), "scan", "on")
	msg := cleanMessage(out)
	lower := strings.ToLower(msg)
	if err != nil {
		return nil, cmdError(fmt.Sprintf("bluetoothctl scan (%ds)", seconds), err, out)
	}
	if containsAny(lower, "failed to start discovery", "no default controller") {
		return nil, fmt.Errorf("bluetoothctl scan failed: %s", msg)
	}
	return ParseBTDevices(string(out)), nil
}

// Pair pairs with and trusts a Bluetooth device. Devices that are already
// paired/trusted (AlreadyExists) are treated as success.
func (b Bluetooth) Pair(ctx context.Context, address string) error {
	addr := strings.TrimSpace(address)
	if !ValidMAC(addr) {
		return fmt.Errorf("invalid Bluetooth address %q: expected XX:XX:XX:XX:XX:XX", address)
	}
	r := b.runner()
	const hint = "ensure Bluetooth is on, the phone is in pairing mode, and confirm the pairing prompt on both devices"

	out, err := r.Run(ctx, b.btBinary(), "pair", addr)
	msg := cleanMessage(out)
	lower := strings.ToLower(msg)
	already := containsAny(lower, "alreadyexists", "already exists", "already paired", "alreadypaired")
	success := containsAny(lower, "pairing successful", "successfully paired", "paired successfully")
	failure := containsAny(lower, "failed", "not available", "not paired", "paired: no", "paired:no", "authentication", "rejected", "canceled", "cancelled", "timeout", "timed out")

	if err != nil && !already && !success {
		e := cmdError("bluetoothctl pair "+addr, err, out)
		return fmt.Errorf("%w (%s)", e, hint)
	}
	if !already && !success && failure {
		return fmt.Errorf("bluetoothctl pair %s failed: %s (%s)", addr, msg, hint)
	}

	tout, terr := r.Run(ctx, b.btBinary(), "trust", addr)
	tmsg := cleanMessage(tout)
	tlower := strings.ToLower(tmsg)
	trustAlready := containsAny(tlower, "alreadyexists", "already exists", "already trusted")
	trustFailed := containsAny(tlower, "failed", "not available", "not paired")
	if terr != nil && !trustAlready {
		if tmsg != "" {
			return fmt.Errorf("paired with %s, but trusting it failed: %w: %s", addr, terr, tmsg)
		}
		return fmt.Errorf("paired with %s, but trusting it failed: %w", addr, terr)
	}
	if terr == nil && trustFailed && !trustAlready {
		return fmt.Errorf("paired with %s, but trusting it failed: %s", addr, tmsg)
	}
	return nil
}

// ConnectPAN connects the host to a phone's Bluetooth PAN/tethering network
// and returns a candidate ADB endpoint ("gateway:port", default port 5555)
// plus a descriptive message. It does not run adb itself: the caller is
// expected to call adb connect (for example Android.Connect) with the returned
// address and verify the device.
//
// It first runs `bluetoothctl connect <mac>`, then looks for an active
// NetworkManager bluetooth connection and its IP4.GATEWAY, falling back to the
// default IPv4 route (`ip -4 route show default`) and preferring a Bluetooth
// interface such as bnep0.
func (b Bluetooth) ConnectPAN(ctx context.Context, address string, port int) (adbAddress string, message string, err error) {
	addr := strings.TrimSpace(address)
	if !ValidMAC(addr) {
		return "", "", fmt.Errorf("invalid Bluetooth address %q: expected XX:XX:XX:XX:XX:XX", address)
	}
	if port == 0 {
		port = 5555
	}
	if port < 1 || port > 65535 {
		return "", "", fmt.Errorf("invalid port %d: must be between 1 and 65535", port)
	}

	r := b.runner()
	out, err := r.Run(ctx, b.btBinary(), "connect", addr)
	msg := cleanMessage(out)
	lower := strings.ToLower(msg)
	already := containsAny(lower, "alreadyconnected", "already connected")
	success := containsAny(lower, "connection successful", "connected: yes", "connected to")
	failure := containsAny(lower, "failed", "not available", "not paired", "error", "refused")

	if err != nil && !already && !success {
		e := cmdError("bluetoothctl connect "+addr, err, out)
		return "", "", fmt.Errorf("%w (make sure the phone is paired and Bluetooth tethering is enabled)", e)
	}
	if !already && !success && failure {
		return "", "", fmt.Errorf("bluetoothctl connect %s failed: %s (make sure the phone is paired and Bluetooth tethering is enabled)", addr, msg)
	}

	var panDevice string
	nmOut, nmErr := r.Run(ctx, b.nmcliBinary(), "-t", "-f", "NAME,TYPE,DEVICE,STATE", "connection", "show", "--active")
	if nmErr == nil {
		for _, pan := range ParseNMCLIActive(string(nmOut)) {
			if pan.Device != "" {
				panDevice = pan.Device
				break
			}
		}
	}

	if panDevice != "" {
		gwOut, gwErr := r.Run(ctx, b.nmcliBinary(), "-g", "IP4.GATEWAY", "device", "show", panDevice)
		if gwErr == nil {
			if gw := parseGatewayOutput(string(gwOut)); gw != "" {
				return panResult(gw, port, panDevice)
			}
		}
	}

	ipOut, ipErr := r.Run(ctx, "ip", "-4", "route", "show", "default")
	if ipErr == nil {
		if gw, dev := chooseDefaultGateway(string(ipOut), panDevice); gw != "" {
			return panResult(gw, port, dev)
		}
	}

	return "", "", fmt.Errorf("Bluetooth PAN connected to %s, but no gateway/phone address was found; enable Bluetooth tethering on the phone and verify the PAN interface has an IPv4 address", addr)
}

func panResult(gateway string, port int, device string) (string, string, error) {
	addr := net.JoinHostPort(gateway, strconv.Itoa(port))
	if device != "" {
		return addr, fmt.Sprintf("Bluetooth PAN ready via %s (gateway %s); candidate ADB address %s", device, gateway, addr), nil
	}
	return addr, fmt.Sprintf("Bluetooth PAN ready (gateway %s); candidate ADB address %s", gateway, addr), nil
}

// ParseBTDevices parses `bluetoothctl devices` output and scan lines such as
// `[NEW] Device AA:BB:CC:DD:EE:FF Name`. Duplicate MACs are merged.
func ParseBTDevices(output string) []BTDevice {
	var devices []BTDevice
	index := make(map[string]int)
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(stripANSI(raw), "\r"))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if strings.HasPrefix(line, "[NEW]") {
				line = strings.TrimSpace(strings.TrimPrefix(line, "[NEW]"))
			} else {
				continue
			}
		}
		if !strings.HasPrefix(line, "Device ") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, "Device "))
		if rest == "" {
			continue
		}
		mac := rest
		name := ""
		if i := strings.IndexAny(rest, " \t"); i >= 0 {
			mac = rest[:i]
			name = strings.TrimSpace(rest[i+1:])
		}
		if !ValidMAC(mac) {
			continue
		}
		key := strings.ToUpper(mac)
		if j, ok := index[key]; ok {
			if devices[j].Name == "" && name != "" {
				devices[j].Name = name
			}
			continue
		}
		index[key] = len(devices)
		devices = append(devices, BTDevice{Address: mac, Name: name})
	}
	return devices
}

// ParseBTCtlShow parses `bluetoothctl show` output.
func ParseBTCtlShow(output string) (powered bool, address, name string) {
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(stripANSI(raw), "\r"))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "Controller ") {
			fields := strings.Fields(line)
			if len(fields) >= 2 && address == "" && ValidMAC(fields[1]) {
				address = fields[1]
			}
			continue
		}
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:idx]))
		val := strings.TrimSpace(line[idx+1:])
		switch key {
		case "powered":
			powered = strings.EqualFold(val, "yes") || strings.EqualFold(val, "true") || val == "1"
		case "name":
			if name == "" {
				name = val
			}
		case "address":
			if address == "" && ValidMAC(val) {
				address = val
			}
		}
	}
	return powered, address, name
}

// ParseNMCLIActive parses `nmcli -t -f NAME,TYPE,DEVICE,STATE connection show
// --active` output and returns active Bluetooth PAN connections. Escaped
// colons in fields are handled.
func ParseNMCLIActive(output string) []PANConnection {
	var out []PANConnection
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" {
			continue
		}
		fields := splitNMCLIFields(line)
		if len(fields) < 4 {
			continue
		}
		name := fields[0]
		typ := strings.TrimSpace(fields[1])
		device := fields[2]
		state := fields[3]
		if !strings.EqualFold(typ, "bluetooth") {
			continue
		}
		out = append(out, PANConnection{Name: name, Device: device, State: state})
	}
	return out
}

// splitNMCLIFields splits terse nmcli output on unescaped colons and unescapes
// `\:` and `\\`.
func splitNMCLIFields(line string) []string {
	var fields []string
	var cur strings.Builder
	escaped := false
	for _, r := range line {
		if escaped {
			cur.WriteRune(r)
			escaped = false
			continue
		}
		switch r {
		case '\\':
			escaped = true
		case ':':
			fields = append(fields, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	if escaped {
		cur.WriteRune('\\')
	}
	fields = append(fields, cur.String())
	return fields
}

// ParseDefaultGateway extracts the gateway IP from `ip -4 route show default`
// output, returning the first default route with a valid `via` address.
func ParseDefaultGateway(output string) string {
	routes := parseDefaultRoutes(output)
	if len(routes) == 0 {
		return ""
	}
	return routes[0].gateway
}

type defaultRoute struct {
	gateway string
	device  string
}

func parseDefaultRoutes(output string) []defaultRoute {
	var routes []defaultRoute
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "default" {
			continue
		}
		var gw, dev string
		for i := 0; i+1 < len(fields); i++ {
			switch fields[i] {
			case "via":
				if gw == "" && net.ParseIP(fields[i+1]) != nil {
					gw = fields[i+1]
				}
			case "dev":
				if dev == "" {
					dev = fields[i+1]
				}
			}
		}
		if gw != "" {
			routes = append(routes, defaultRoute{gateway: gw, device: dev})
		}
	}
	return routes
}

func isBluetoothInterface(dev string) bool {
	dev = strings.ToLower(dev)
	return strings.HasPrefix(dev, "bnep") || strings.HasPrefix(dev, "bt") || strings.HasPrefix(dev, "pan")
}

func chooseDefaultGateway(output, preferDevice string) (gateway, device string) {
	routes := parseDefaultRoutes(output)
	for _, route := range routes {
		if preferDevice != "" && route.device == preferDevice {
			return route.gateway, route.device
		}
	}
	for _, route := range routes {
		if isBluetoothInterface(route.device) {
			return route.gateway, route.device
		}
	}
	if len(routes) > 0 {
		return routes[0].gateway, routes[0].device
	}
	return "", ""
}

func parseGatewayOutput(output string) string {
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" {
			continue
		}
		if idx := strings.Index(line, ":"); idx > 0 {
			prefix := line[:idx]
			if strings.Contains(strings.ToUpper(prefix), "GATEWAY") || strings.Contains(strings.ToUpper(prefix), "IP4") {
				line = strings.TrimSpace(line[idx+1:])
			}
		}
		line = strings.ReplaceAll(line, `\:`, ":")
		if net.ParseIP(line) != nil {
			return line
		}
	}
	return ""
}

// ValidMAC reports whether s is a colon-separated 48-bit MAC address
// (XX:XX:XX:XX:XX:XX). Hex digits may be upper or lower case.
func ValidMAC(s string) bool {
	if len(s) != 17 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 2, 5, 8, 11, 14:
			if c != ':' {
				return false
			}
		default:
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
				return false
			}
		}
	}
	return true
}

// stripANSI removes ANSI escape sequences (for example color codes emitted by
// bluetoothctl).
func stripANSI(s string) string {
	if !strings.Contains(s, "\x1b") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			i += 2
			for i < len(s) && !(s[i] >= '@' && s[i] <= '~') {
				i++
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
