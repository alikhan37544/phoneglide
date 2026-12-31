package connect

import "testing"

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
