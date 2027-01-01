//go:build windows

package connect

import (
	"encoding/binary"
	"net"
	"strconv"
	"syscall"
	"unsafe"
)

const (
	afInet  = 2
	afInet6 = 23
	noError = 0
)

var (
	modIphlpapi            = syscall.NewLazyDLL("iphlpapi.dll")
	procGetBestRoute2      = modIphlpapi.NewProc("GetBestRoute2")
	procGetIpForwardTable2 = modIphlpapi.NewProc("GetIpForwardTable2")
	procFreeMibTable       = modIphlpapi.NewProc("FreeMibTable")
)

// sockaddrInet mirrors the Windows SOCKADDR_INET union (the larger
// SOCKADDR_IN6 member defines the 28-byte size and 4-byte alignment).
type sockaddrInet [28]byte

type ipAddressPrefix struct {
	Prefix       sockaddrInet
	PrefixLength uint8
	_            [3]byte
}

// mibIPForwardRow2 mirrors MIB_IPFORWARD_ROW2 from netioapi.h. The explicit
// padding keeps the Go layout identical to the Windows SDK layout on both
// 32-bit and 64-bit targets (104 bytes).
type mibIPForwardRow2 struct {
	InterfaceLuid     uint64
	InterfaceIndex    uint32
	DestinationPrefix ipAddressPrefix
	NextHop           sockaddrInet
	SitePrefixLength  uint8
	_                 [3]byte
	ValidLifetime     uint32
	PreferredLifetime uint32
	Metric            uint32
	Protocol          uint32
	Loopback          uint8
	AutoconfigureAddr uint8
	Publish           uint8
	Immortal          uint8
	Age               uint32
	Origin            uint32
}

func (s sockaddrInet) family() uint16 {
	return binary.LittleEndian.Uint16(s[0:2])
}

func (s sockaddrInet) ip() net.IP {
	switch s.family() {
	case afInet:
		ip := make(net.IP, 4)
		copy(ip, s[4:8])
		return ip
	case afInet6:
		ip := make(net.IP, 16)
		copy(ip, s[8:24])
		return ip
	}
	return nil
}

func rowToWinRouteRow(row *mibIPForwardRow2) (winRouteRow, bool) {
	if row == nil || row.DestinationPrefix.Prefix.family() != afInet {
		return winRouteRow{}, false
	}
	var gateway string
	if ip4 := row.NextHop.ip().To4(); ip4 != nil {
		gateway = ip4.String()
	} else {
		// Some point-to-point/tether adapters use an on-link default route
		// with a zero next hop. Keep the row so its interface is reported.
		gateway = "0.0.0.0"
	}
	name := ""
	if row.InterfaceIndex != 0 {
		if iface, err := net.InterfaceByIndex(int(row.InterfaceIndex)); err == nil {
			name = iface.Name
		} else {
			name = strconv.FormatUint(uint64(row.InterfaceIndex), 10)
		}
	}
	return winRouteRow{
		Gateway:        gateway,
		PrefixLength:   row.DestinationPrefix.PrefixLength,
		Metric:         row.Metric,
		InterfaceIndex: row.InterfaceIndex,
		InterfaceName:  name,
		Loopback:       row.Loopback != 0,
	}, true
}

func getBestRouteWindows() (gateway, iface string, ok bool) {
	proc := procGetBestRoute2
	if err := proc.Find(); err != nil {
		return "", "", false
	}
	var destination sockaddrInet
	binary.LittleEndian.PutUint16(destination[0:2], afInet)
	var best mibIPForwardRow2
	var source sockaddrInet
	r1, _, _ := proc.Call(
		0, // InterfaceLuid (optional)
		0, // InterfaceIndex (0 = any)
		0, // SourceAddress (optional)
		uintptr(unsafe.Pointer(&destination)),
		0, // AddressSortOptions
		uintptr(unsafe.Pointer(&best)),
		uintptr(unsafe.Pointer(&source)),
	)
	if r1 != noError {
		return "", "", false
	}
	row, valid := rowToWinRouteRow(&best)
	if !valid {
		return "", "", false
	}
	if ip4 := net.ParseIP(row.Gateway).To4(); ip4 != nil && !ip4.IsUnspecified() {
		return ip4.String(), row.InterfaceName, true
	}
	return "", row.InterfaceName, true
}

func getForwardTableWindows() ([]winRouteRow, bool) {
	proc := procGetIpForwardTable2
	if err := proc.Find(); err != nil {
		return nil, false
	}
	var table unsafe.Pointer
	r1, _, _ := proc.Call(
		uintptr(afInet),
		uintptr(unsafe.Pointer(&table)),
	)
	if r1 != noError || table == nil {
		return nil, false
	}
	free := procFreeMibTable
	if err := free.Find(); err == nil {
		defer free.Call(uintptr(table))
	}
	numEntries := *(*uint32)(table)
	if numEntries == 0 {
		return nil, true
	}
	if numEntries > 1<<20 {
		return nil, false
	}
	// MIB_IPFORWARD_TABLE2 has 4 bytes of padding after NumEntries so that the
	// embedded MIB_IPFORWARD_ROW2 array starts 8-byte aligned.
	const tableHeaderSize = 8
	rowSize := unsafe.Sizeof(mibIPForwardRow2{})
	if rowSize != 104 {
		return nil, false
	}
	rowsPtr := unsafe.Slice((*mibIPForwardRow2)(unsafe.Add(table, tableHeaderSize)), int(numEntries))
	rows := make([]winRouteRow, 0, int(numEntries))
	for i := range rowsPtr {
		if row, ok := rowToWinRouteRow(&rowsPtr[i]); ok {
			rows = append(rows, row)
		}
	}
	return rows, true
}

func windowsDefaultRoute() (gateway, iface string) {
	if gw, name, ok := getBestRouteWindows(); ok && (gw != "" || name != "") {
		if gw != "" {
			return gw, name
		}
		gateway, iface = gw, name
	}
	if rows, ok := getForwardTableWindows(); ok {
		if gw, name := selectWindowsDefaultRoute(rows); gw != "" || name != "" {
			return gw, name
		}
	}
	return gateway, iface
}
