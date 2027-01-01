package connect

import (
	"context"
	"encoding/binary"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/alikhan37544/phoneglide/internal/winproc"
)

// HotspotCandidate is a likely phone address to try when the computer is on a
// phone hotspot, USB tether, or Wi-Fi Direct group.
type HotspotCandidate struct {
	Address string `json:"address"`
	Label   string `json:"label"`
	Kind    string `json:"kind"`
}

// NetworkInfo describes the host's current network context for connecting a
// phone over Wi-Fi, a phone hotspot, USB tethering, or Bluetooth PAN.
type NetworkInfo struct {
	Local             []string           `json:"local"`
	Gateway           string             `json:"gateway,omitempty"`
	Interface         string             `json:"interface,omitempty"`
	Tethering         bool               `json:"tethering"`
	HotspotCandidates []HotspotCandidate `json:"hotspot_candidates"`
}

var commonHotspots = []HotspotCandidate{
	{Address: "192.168.43.1", Label: "Android hotspot", Kind: "android_hotspot"},
	{Address: "192.168.42.129", Label: "Android USB tethering", Kind: "usb_tether"},
	{Address: "172.20.10.1", Label: "iPhone hotspot", Kind: "iphone_hotspot"},
	{Address: "192.168.137.1", Label: "Windows mobile hotspot", Kind: "windows_hotspot"},
}

func hotspotLabel(ip string) (HotspotCandidate, bool) {
	for _, c := range commonHotspots {
		if c.Address == ip {
			return c, true
		}
	}
	return HotspotCandidate{}, false
}

// ParseLinuxDefaultRoute extracts the default gateway IPv4 and interface from
// /proc/net/route contents.
func ParseLinuxDefaultRoute(contents string) (gateway, iface string) {
	for _, line := range strings.Split(contents, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[1] != "00000000" {
			continue
		}
		raw, err := strconv.ParseUint(fields[2], 16, 32)
		if err != nil || raw == 0 {
			continue
		}
		// /proc/net/route stores the address in host (little-endian) byte order.
		buf := make([]byte, 4)
		binary.LittleEndian.PutUint32(buf, uint32(raw))
		return net.IPv4(buf[0], buf[1], buf[2], buf[3]).String(), fields[0]
	}
	return "", ""
}

// ParseRouteGetDefault extracts gateway and interface from `route -n get default`.
func ParseRouteGetDefault(output string) (gateway, iface string) {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.SplitN(strings.TrimSpace(line), ":", 2)
		if len(fields) != 2 {
			continue
		}
		key := strings.TrimSpace(fields[0])
		val := strings.TrimSpace(fields[1])
		switch key {
		case "gateway":
			gateway = val
		case "interface":
			iface = val
		}
	}
	return gateway, iface
}

// winRouteRow is a platform-independent view of an IPv4 route table row used
// to pick the default route on Windows. It is kept separate from the syscall
// structs so the selection logic can be unit-tested on every platform.
type winRouteRow struct {
	Gateway        string
	PrefixLength   uint8
	Metric         uint32
	InterfaceIndex uint32
	InterfaceName  string
	Loopback       bool
}

// selectWindowsDefaultRoute chooses the lowest-metric IPv4 default route.
// Routes with a concrete next hop are preferred over on-link defaults whose
// next hop is 0.0.0.0; ties are broken deterministically by interface index and
// name. An on-link default route still yields its interface name with an empty
// gateway so callers can detect tethering adapters.
func selectWindowsDefaultRoute(rows []winRouteRow) (gateway, iface string) {
	best := -1
	bestOnLink := false
	for i, row := range rows {
		if row.Loopback || row.PrefixLength != 0 {
			continue
		}
		raw := strings.TrimSpace(row.Gateway)
		ip := net.ParseIP(raw)
		ip4 := ip.To4()
		if ip == nil || ip4 == nil || ip4.IsLoopback() || ip4.IsMulticast() {
			continue
		}
		onLink := ip4.IsUnspecified()
		if best == -1 {
			best, bestOnLink = i, onLink
			continue
		}
		cur := rows[best]
		if bestOnLink != onLink {
			if !onLink {
				best, bestOnLink = i, onLink
			}
			continue
		}
		if row.Metric != cur.Metric {
			if row.Metric < cur.Metric {
				best, bestOnLink = i, onLink
			}
			continue
		}
		if row.InterfaceIndex != cur.InterfaceIndex {
			if row.InterfaceIndex < cur.InterfaceIndex {
				best, bestOnLink = i, onLink
			}
			continue
		}
		if row.InterfaceName < cur.InterfaceName {
			best, bestOnLink = i, onLink
		}
	}
	if best == -1 {
		return "", ""
	}
	row := rows[best]
	ip4 := net.ParseIP(strings.TrimSpace(row.Gateway)).To4()
	if ip4 == nil || ip4.IsUnspecified() {
		return "", row.InterfaceName
	}
	return ip4.String(), row.InterfaceName
}

func defaultGateway(ctx context.Context) (gateway, iface string) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return "", ""
	}
	switch runtime.GOOS {
	case "windows":
		return windowsDefaultRoute()
	case "linux":
		if data, err := os.ReadFile("/proc/net/route"); err == nil {
			if gw, dev := ParseLinuxDefaultRoute(string(data)); gw != "" {
				return gw, dev
			}
		}
	case "darwin", "freebsd", "openbsd", "netbsd":
		cctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		defer cancel()
		cmd := exec.CommandContext(cctx, "route", "-n", "get", "default")
		winproc.Configure(cmd, false)
		if out, err := cmd.Output(); err == nil {
			return ParseRouteGetDefault(string(out))
		}
	}
	return "", ""
}

func localIPv4s() []string {
	var out []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			out = append(out, ip4.String())
		}
	}
	return out
}

func tetherInterface(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return false
	}
	for _, prefix := range []string{"usb", "rndis", "bnep", "pan", "bridge"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	// Windows reports adapters by friendly name rather than Unix-style device
	// names. Cover USB/Bluetooth tethering and Wi-Fi Direct / mobile hotspot
	// virtual adapters ("Local Area Connection* N", "Remote NDIS based
	// Internet Sharing Device", "Bluetooth Device (Personal Area Network)").
	for _, token := range []string{
		"tether",
		"rndis",
		"remote ndis",
		"internet sharing",
		"usb",
		"bluetooth",
		"personal area",
		"wi-fi direct",
		"wifi direct",
		"hotspot",
		"android",
		"iphone",
		"mobile",
		"local area connection*",
	} {
		if strings.Contains(name, token) {
			return true
		}
	}
	return false
}

// DetectNetwork inspects the host network without changing any routes or
// interfaces. It never scans the network; it only reports the default gateway
// and well-known phone hotspot/tethering addresses.
func DetectNetwork(ctx context.Context) NetworkInfo {
	if ctx == nil {
		ctx = context.Background()
	}
	info := NetworkInfo{Local: localIPv4s(), HotspotCandidates: []HotspotCandidate{}}
	gw, iface := defaultGateway(ctx)
	if net.ParseIP(gw) == nil {
		gw = ""
	}
	info.Gateway, info.Interface = gw, iface
	info.Tethering = tetherInterface(iface)
	seen := map[string]bool{}
	add := func(c HotspotCandidate) {
		if c.Address == "" || seen[c.Address] {
			return
		}
		seen[c.Address] = true
		info.HotspotCandidates = append(info.HotspotCandidates, c)
	}
	if gw != "" {
		if known, ok := hotspotLabel(gw); ok {
			add(known)
			if known.Kind == "android_hotspot" || known.Kind == "iphone_hotspot" || known.Kind == "usb_tether" {
				info.Tethering = true
			}
		} else if ip := net.ParseIP(gw); ip != nil && ip.IsPrivate() {
			add(HotspotCandidate{Address: gw, Label: "Current network gateway", Kind: "gateway"})
		}
	}
	for _, c := range commonHotspots {
		add(c)
	}
	return info
}
