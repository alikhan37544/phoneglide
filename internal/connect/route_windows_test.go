//go:build windows

package connect

import (
	"encoding/binary"
	"net"
	"testing"
	"unsafe"
)

func TestWindowsRouteStructLayout(t *testing.T) {
	var row mibIPForwardRow2
	if got := unsafe.Sizeof(row); got != 104 {
		t.Fatalf("sizeof(mibIPForwardRow2) = %d, want 104", got)
	}
	if got := unsafe.Offsetof(row.NextHop); got != 44 {
		t.Fatalf("offsetof(NextHop) = %d, want 44", got)
	}
	if got := unsafe.Offsetof(row.Metric); got != 84 {
		t.Fatalf("offsetof(Metric) = %d, want 84", got)
	}
	if got := unsafe.Offsetof(row.Origin); got != 100 {
		t.Fatalf("offsetof(Origin) = %d, want 100", got)
	}
}

func TestWindowsSockaddrInetDecode(t *testing.T) {
	var v4 sockaddrInet
	binary.LittleEndian.PutUint16(v4[0:2], afInet)
	copy(v4[4:8], []byte{192, 168, 43, 1})
	if got := v4.ip().String(); got != "192.168.43.1" {
		t.Fatalf("v4 decode = %q", got)
	}

	var v6 sockaddrInet
	binary.LittleEndian.PutUint16(v6[0:2], afInet6)
	copy(v6[8:24], net.ParseIP("fd00::1").To16())
	if got := v6.ip().String(); got != "fd00::1" {
		t.Fatalf("v6 decode = %q", got)
	}

	var zero sockaddrInet
	if zero.ip() != nil {
		t.Fatalf("zero sockaddr decode = %v, want nil", zero.ip())
	}
}

func TestWindowsRowToWinRouteRow(t *testing.T) {
	var row mibIPForwardRow2
	binary.LittleEndian.PutUint16(row.DestinationPrefix.Prefix[0:2], afInet)
	row.DestinationPrefix.PrefixLength = 0
	binary.LittleEndian.PutUint16(row.NextHop[0:2], afInet)
	copy(row.NextHop[4:8], []byte{192, 168, 43, 1})
	row.Metric = 25
	row.InterfaceIndex = 0
	got, ok := rowToWinRouteRow(&row)
	if !ok {
		t.Fatal("rowToWinRouteRow rejected IPv4 row")
	}
	if got.Gateway != "192.168.43.1" || got.PrefixLength != 0 || got.Metric != 25 {
		t.Fatalf("rowToWinRouteRow = %#v", got)
	}

	var v6row mibIPForwardRow2
	binary.LittleEndian.PutUint16(v6row.DestinationPrefix.Prefix[0:2], afInet6)
	if _, ok := rowToWinRouteRow(&v6row); ok {
		t.Fatal("rowToWinRouteRow accepted IPv6 row")
	}
}

func TestWindowsDefaultRouteCallable(t *testing.T) {
	// Exercise GetBestRoute2/GetIpForwardTable2 without assuming the host has
	// a default route (CI sandboxes may not).
	gw, iface := windowsDefaultRoute()
	if gw != "" && net.ParseIP(gw) == nil {
		t.Fatalf("windowsDefaultRoute() returned invalid gateway %q (iface %q)", gw, iface)
	}
}
