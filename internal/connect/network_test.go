package connect

import (
	"context"
	"testing"
	"time"
)

func TestParseLinuxDefaultRoute(t *testing.T) {
	route := "Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n" +
		"wlo1\t00000000\t0101A8C0\t0003\t0\t0\t600\t00000000\t0\t0\t0\n" +
		"wlo1\t0001A8C0\t00000000\t0001\t0\t0\t600\t00FFFFFF\t0\t0\t0\n"
	gw, iface := ParseLinuxDefaultRoute(route)
	if gw != "192.168.1.1" || iface != "wlo1" {
		t.Fatalf("got %q %q", gw, iface)
	}
}

func TestParseRouteGetDefault(t *testing.T) {
	out := "   route to: default\ndestination: default\n       mask: default\n    gateway: 172.20.10.1\n  interface: en0\n"
	gw, iface := ParseRouteGetDefault(out)
	if gw != "172.20.10.1" || iface != "en0" {
		t.Fatalf("got %q %q", gw, iface)
	}
}

func TestHotspotLabelAndTetherInterface(t *testing.T) {
	if c, ok := hotspotLabel("192.168.43.1"); !ok || c.Kind != "android_hotspot" {
		t.Fatalf("unexpected label: %+v %v", c, ok)
	}
	if !tetherInterface("bnep0") || !tetherInterface("usb0") || tetherInterface("wlo1") {
		t.Fatal("tether interface detection mismatch")
	}
}

func TestTetherInterfaceWindowsNames(t *testing.T) {
	yes := []string{
		"Remote NDIS based Internet Sharing Device",
		"USB Ethernet/RNDIS Gadget",
		"Bluetooth Device (Personal Area Network)",
		"Local Area Connection* 12",
		"Microsoft Wi-Fi Direct Virtual Adapter",
		"Android USB Tethering",
	}
	for _, name := range yes {
		if !tetherInterface(name) {
			t.Errorf("tetherInterface(%q) = false, want true", name)
		}
	}
	no := []string{"Wi-Fi", "Ethernet", "vEthernet (WSL)", "Loopback Pseudo-Interface 1", ""}
	for _, name := range no {
		if tetherInterface(name) {
			t.Errorf("tetherInterface(%q) = true, want false", name)
		}
	}
}

func TestSelectWindowsDefaultRoute(t *testing.T) {
	rows := []winRouteRow{
		{Gateway: "192.168.1.1", PrefixLength: 0, Metric: 25, InterfaceIndex: 5, InterfaceName: "Wi-Fi"},
		{Gateway: "192.168.43.1", PrefixLength: 0, Metric: 10, InterfaceIndex: 12, InterfaceName: "Remote NDIS based Internet Sharing Device"},
		{Gateway: "10.0.0.1", PrefixLength: 0, Metric: 1, InterfaceIndex: 7, InterfaceName: "Loopback", Loopback: true},
		{Gateway: "192.168.50.1", PrefixLength: 24, Metric: 1, InterfaceIndex: 2, InterfaceName: "Ethernet"},
		{Gateway: "not-an-ip", PrefixLength: 0, Metric: 1, InterfaceIndex: 3, InterfaceName: "Bad"},
	}
	gw, iface := selectWindowsDefaultRoute(rows)
	if gw != "192.168.43.1" || iface != "Remote NDIS based Internet Sharing Device" {
		t.Fatalf("selectWindowsDefaultRoute() = %q %q", gw, iface)
	}

	// Equal metrics are broken deterministically by interface index/name.
	tie := []winRouteRow{
		{Gateway: "192.168.2.1", PrefixLength: 0, Metric: 5, InterfaceIndex: 9, InterfaceName: "Ethernet"},
		{Gateway: "192.168.1.1", PrefixLength: 0, Metric: 5, InterfaceIndex: 4, InterfaceName: "Wi-Fi"},
		{Gateway: "192.168.3.1", PrefixLength: 0, Metric: 5, InterfaceIndex: 9, InterfaceName: "Ethernet 2"},
	}
	gw, iface = selectWindowsDefaultRoute(tie)
	if gw != "192.168.1.1" || iface != "Wi-Fi" {
		t.Fatalf("tie selectWindowsDefaultRoute() = %q %q", gw, iface)
	}

	// An on-link default route still exposes the interface for tether
	// detection, with an empty gateway.
	onLink := []winRouteRow{
		{Gateway: "0.0.0.0", PrefixLength: 0, Metric: 10, InterfaceIndex: 3, InterfaceName: "Remote NDIS based Internet Sharing Device"},
	}
	gw, iface = selectWindowsDefaultRoute(onLink)
	if gw != "" || iface != "Remote NDIS based Internet Sharing Device" {
		t.Fatalf("on-link selectWindowsDefaultRoute() = %q %q", gw, iface)
	}
}

func TestDetectNetworkNilContext(t *testing.T) {
	info := DetectNetwork(nil)
	if info.HotspotCandidates == nil {
		t.Fatal("HotspotCandidates should be non-nil")
	}
}

func TestDefaultGatewayCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	gw, iface := defaultGateway(ctx)
	if gw != "" || iface != "" {
		t.Fatalf("canceled defaultGateway() = %q %q", gw, iface)
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("canceled defaultGateway took %v", elapsed)
	}
}
