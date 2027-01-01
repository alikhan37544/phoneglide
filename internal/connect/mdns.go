package connect

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"
)

const mdnsQueryTimeout = 1500 * time.Millisecond

var (
	mdnsAddrV4 = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}
	mdnsAddrV6 = &net.UDPAddr{IP: net.ParseIP("ff02::fb"), Port: 5353}
)

var defaultMDNSServiceNames = []string{
	"_adb-tls-connect._tcp.local",
	"_adb-tls-pairing._tcp.local",
}

type mdnsPTR struct {
	instance    string
	serviceType string
}

type mdnsSRV struct {
	target string
	port   int
}

type mdnsAnswerSet struct {
	ptr map[string]mdnsPTR
	srv map[string]mdnsSRV
	ips map[string][]string
}

func newMDNSAnswerSet() *mdnsAnswerSet {
	return &mdnsAnswerSet{
		ptr: map[string]mdnsPTR{},
		srv: map[string]mdnsSRV{},
		ips: map[string][]string{},
	}
}

func mdnsKey(name string) string {
	key := strings.ToLower(strings.TrimSpace(name))
	key = strings.TrimSuffix(key, ".")
	key = strings.TrimSuffix(key, ".local")
	return key
}

func mdnsHostKey(name string) string {
	return mdnsKey(name)
}

func canonicalMDNSType(name string) string {
	trimmed := strings.TrimSuffix(strings.TrimSpace(name), ".")
	lower := strings.ToLower(trimmed)
	lower = strings.TrimSuffix(lower, ".local")
	return lower
}

func canonicalMDNSInstance(name string) string {
	trimmed := strings.TrimSuffix(strings.TrimSpace(name), ".")
	if strings.HasSuffix(strings.ToLower(trimmed), ".local") {
		trimmed = trimmed[:len(trimmed)-len(".local")]
	}
	return strings.TrimSpace(trimmed)
}

// QueryMDNS browses for Android wireless-debugging services directly over
// multicast DNS. It is used as a fallback when `adb mdns services` returns no
// usable services (common on Windows hosts with mDNS/firewall quirks).
func QueryMDNS(ctx context.Context) ([]MDNSService, error) {
	return QueryMDNSServices(ctx, defaultMDNSServiceNames...)
}

// QueryMDNSServices sends standard multicast-response (QM) and
// unicast-response (QU) mDNS queries for the requested service types and
// collects answers for a short window.
func QueryMDNSServices(ctx context.Context, serviceNames ...string) ([]MDNSService, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(serviceNames) == 0 {
		serviceNames = defaultMDNSServiceNames
	}
	timeout := mdnsQueryTimeout
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining < timeout {
			timeout = remaining
		}
	}
	if timeout <= 0 {
		return nil, errors.New("mDNS query deadline exceeded")
	}
	if ctx.Err() != nil {
		return []MDNSService{}, nil
	}

	queryQM := buildMDNSQueryQM(serviceNames)
	queryQU := buildMDNSQuery(serviceNames)
	queries := [][]byte{queryQM, queryQU}

	sockets, err := openMDNSConnections()
	if err != nil {
		return nil, err
	}
	defer func() {
		for _, s := range sockets {
			_ = s.conn.Close()
		}
	}()

	sendMDNSQueries(sockets, queries)

	answers := newMDNSAnswerSet()
	start := time.Now()
	deadline := start.Add(timeout)
	for _, s := range sockets {
		_ = s.conn.SetReadDeadline(deadline)
	}
	type packet struct {
		data []byte
	}
	ch := make(chan packet, 64)
	var readers int
	for _, s := range sockets {
		readers++
		go func(c net.PacketConn) {
			buf := make([]byte, 9000)
			for {
				n, _, readErr := c.ReadFrom(buf)
				if readErr != nil {
					return
				}
				if n <= 0 {
					continue
				}
				copyBuf := make([]byte, n)
				copy(copyBuf, buf[:n])
				select {
				case ch <- packet{data: copyBuf}:
				default:
					return
				}
			}
		}(s.conn)
	}
	if readers == 0 {
		return []MDNSService{}, nil
	}

	// Re-send once midway to cover UDP loss without delaying the caller much.
	resendDelay := timeout / 2
	if resendDelay <= 0 {
		resendDelay = timeout
	}
	resend := time.NewTimer(resendDelay)
	defer resend.Stop()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return collectMDNSServices(answers), nil
		case <-resend.C:
			sendMDNSQueries(sockets, queries)
		case <-timer.C:
			return collectMDNSServices(answers), nil
		case pkt := <-ch:
			parseMDNSMessage(pkt.data, answers)
			if hasUsableMDNSResponse(answers, serviceNames) {
				// Wait for a usable IPv4/IPv6 address before returning early
				// so callers do not get a PTR+SRV without an address and then
				// have to wait out the rest of the browse window.
				return collectMDNSServices(answers), nil
			}
		}
	}
}

// sendMDNSQueries writes each query packet to every socket with a fresh write
// deadline, so a mid-window resend is never dropped because the initial write
// deadline already expired.
func sendMDNSQueries(sockets []mdnsSocket, queries [][]byte) {
	for _, s := range sockets {
		for _, query := range queries {
			_ = s.conn.SetWriteDeadline(time.Now().Add(300 * time.Millisecond))
			_, _ = s.conn.WriteTo(query, s.target)
		}
	}
}

func hasMDNSResponse(set *mdnsAnswerSet, names []string) bool {
	if set == nil || len(set.ptr) == 0 {
		return false
	}
	wanted := wantedMDNSTypes(names)
	for key, p := range set.ptr {
		if len(wanted) > 0 && !wanted[canonicalMDNSType(p.serviceType)] {
			continue
		}
		if _, ok := set.srv[key]; ok {
			return true
		}
	}
	return false
}

// hasUsableMDNSResponse reports whether a matching PTR+SRV pair also has a
// usable (non-link-local, non-loopback) IPv4 or IPv6 address.
func hasUsableMDNSResponse(set *mdnsAnswerSet, names []string) bool {
	if set == nil || len(set.ptr) == 0 {
		return false
	}
	wanted := wantedMDNSTypes(names)
	for key, p := range set.ptr {
		if len(wanted) > 0 && !wanted[canonicalMDNSType(p.serviceType)] {
			continue
		}
		srv, ok := set.srv[key]
		if !ok {
			continue
		}
		for _, ip := range set.ips[mdnsHostKey(srv.target)] {
			if usableMDNSIP(ip) {
				return true
			}
		}
	}
	return false
}

func wantedMDNSTypes(names []string) map[string]bool {
	wanted := map[string]bool{}
	for _, name := range names {
		if canonical := canonicalMDNSType(name); canonical != "" {
			wanted[canonical] = true
		}
	}
	return wanted
}

func usableMDNSIP(value string) bool {
	ip := net.ParseIP(strings.TrimSpace(value))
	if ip == nil {
		return false
	}
	if ip.IsUnspecified() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
		return false
	}
	return true
}

type mdnsSocket struct {
	conn   net.PacketConn
	target *net.UDPAddr
}

// openMDNSSockets returns the underlying packet connections. It is kept for
// callers/tests that only need to verify socket setup and teardown.
func openMDNSSockets() ([]net.PacketConn, error) {
	sockets, err := openMDNSConnections()
	if err != nil {
		return nil, err
	}
	conns := make([]net.PacketConn, 0, len(sockets))
	for _, s := range sockets {
		conns = append(conns, s.conn)
	}
	return conns, nil
}

func openMDNSConnections() ([]mdnsSocket, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var sockets []mdnsSocket
	seenLocal := map[string]bool{}

	for i := range ifaces {
		iface := ifaces[i]
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		hasV4, _ := interfaceMDNSFamilies(&iface)
		if !hasV4 {
			continue
		}
		key := strconv.Itoa(iface.Index)
		if seenLocal[key] {
			continue
		}
		seenLocal[key] = true
		conn := openMDNSMulticastSocket("udp4", &iface, mdnsAddrV4)
		if conn == nil {
			conn = openMDNSEphemeralSocket("udp4", &iface, mdnsAddrV4)
		}
		if conn != nil {
			sockets = append(sockets, mdnsSocket{conn: conn, target: mdnsAddrV4})
		}
	}

	if len(sockets) == 0 {
		// No per-interface IPv4 socket worked; still try to listen on 5353
		// with the OS default multicast interface, then fall back to an
		// ephemeral port so QU replies can be received.
		if conn := openMDNSMulticastSocket("udp4", nil, mdnsAddrV4); conn != nil {
			sockets = append(sockets, mdnsSocket{conn: conn, target: mdnsAddrV4})
		} else {
			conn, err := net.ListenPacket("udp4", "0.0.0.0:0")
			if err != nil {
				return nil, err
			}
			sockets = append(sockets, mdnsSocket{conn: conn, target: mdnsAddrV4})
		}
	}

	// Best-effort IPv6 mDNS sockets (ff02::fb) for interfaces that have an
	// IPv6 address. Failures here are ignored; IPv4 mDNS still works.
	for i := range ifaces {
		iface := ifaces[i]
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		_, hasV6 := interfaceMDNSFamilies(&iface)
		if !hasV6 {
			continue
		}
		conn := openMDNSMulticastSocket("udp6", &iface, mdnsAddrV6)
		if conn == nil {
			continue
		}
		target := &net.UDPAddr{
			IP:   mdnsAddrV6.IP,
			Port: mdnsAddrV6.Port,
			Zone: strconv.Itoa(iface.Index),
		}
		sockets = append(sockets, mdnsSocket{conn: conn, target: target})
	}
	return sockets, nil
}

func interfaceMDNSFamilies(iface *net.Interface) (hasV4, hasV6 bool) {
	if iface == nil {
		return false, false
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return false, false
	}
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP == nil || ipNet.IP.IsLoopback() || ipNet.IP.IsUnspecified() {
			continue
		}
		if ip4 := ipNet.IP.To4(); ip4 != nil {
			if !ip4.IsLinkLocalUnicast() {
				hasV4 = true
			}
			continue
		}
		if !ipNet.IP.IsLinkLocalMulticast() && !ipNet.IP.IsMulticast() {
			hasV6 = true
		}
	}
	return hasV4, hasV6
}

func openMDNSMulticastSocket(network string, iface *net.Interface, group *net.UDPAddr) net.PacketConn {
	gaddr := &net.UDPAddr{IP: group.IP, Port: group.Port}
	conn, err := net.ListenMulticastUDP(network, iface, gaddr)
	if err != nil {
		return nil
	}
	return conn
}

func openMDNSEphemeralSocket(network string, iface *net.Interface, group *net.UDPAddr) net.PacketConn {
	_ = group
	addr := &net.UDPAddr{IP: net.IPv4zero, Port: 0}
	if network == "udp6" {
		addr.IP = net.IPv6zero
	}
	conn, err := net.ListenUDP(network, addr)
	if err != nil {
		return nil
	}
	_ = iface
	return conn
}

// buildMDNSQuery builds a unicast-response (QU) query (class IN with the
// unicast-response bit set). Callers that want a standard multicast-response
// (QM) query use buildMDNSQueryQM; QueryMDNSServices sends both.
func buildMDNSQuery(names []string) []byte {
	return buildMDNSQueryClass(names, 0x8001)
}

// buildMDNSQueryQM builds a standard multicast-response (QM, class IN) query.
func buildMDNSQueryQM(names []string) []byte {
	return buildMDNSQueryClass(names, 0x0001)
}

// buildMDNSQueryQU is an alias for the QU query builder.
func buildMDNSQueryQU(names []string) []byte {
	return buildMDNSQuery(names)
}

func buildMDNSQueryClass(names []string, qclass uint16) []byte {
	buf := make([]byte, 12, 256)
	binary.BigEndian.PutUint16(buf[0:2], 0x0000) // transaction ID 0 for mDNS
	binary.BigEndian.PutUint16(buf[2:4], 0x0000) // standard query
	if len(names) > 0xffff {
		names = names[:0xffff]
	}
	binary.BigEndian.PutUint16(buf[4:6], uint16(len(names)))
	for _, name := range names {
		buf = appendMDNSName(buf, name)
		// Type PTR (12), class IN (optionally with the QU bit 0x8000).
		buf = binary.BigEndian.AppendUint16(buf, 12)
		buf = binary.BigEndian.AppendUint16(buf, qclass)
	}
	return buf
}

func appendMDNSName(buf []byte, name string) []byte {
	name = strings.TrimSuffix(strings.TrimSpace(name), ".")
	if name == "" {
		return append(buf, 0)
	}
	for _, label := range strings.Split(name, ".") {
		if len(label) > 63 {
			label = label[:63]
		}
		buf = append(buf, byte(len(label)))
		buf = append(buf, label...)
	}
	return append(buf, 0)
}

func parseMDNSMessage(data []byte, set *mdnsAnswerSet) {
	if set == nil || len(data) < 12 {
		return
	}
	flags := binary.BigEndian.Uint16(data[2:4])
	if flags&0x8000 == 0 {
		// QR=0 is a query, not a response; never learn answers from it.
		return
	}
	qd := int(binary.BigEndian.Uint16(data[4:6]))
	an := int(binary.BigEndian.Uint16(data[6:8]))
	ns := int(binary.BigEndian.Uint16(data[8:10]))
	ar := int(binary.BigEndian.Uint16(data[10:12]))
	if qd > (len(data)-12)/5 {
		return
	}
	total := an + ns + ar
	if total > (len(data)-12)/11 {
		return
	}
	off := 12
	for i := 0; i < qd; i++ {
		_, next, ok := parseMDNSName(data, off)
		if !ok || next+4 > len(data) {
			return
		}
		off = next + 4
	}
	for i := 0; i < total; i++ {
		name, next, ok := parseMDNSName(data, off)
		if !ok || next+10 > len(data) {
			return
		}
		rrType := binary.BigEndian.Uint16(data[next : next+2])
		rawClass := binary.BigEndian.Uint16(data[next+2 : next+4])
		class := rawClass & 0x7fff
		rdlen := int(binary.BigEndian.Uint16(data[next+8 : next+10]))
		rdata := next + 10
		if rdlen < 0 || rdlen > len(data)-rdata {
			return
		}
		rdataEnd := rdata + rdlen
		off = rdataEnd
		if class != 1 {
			// Only Internet-class records are valid in mDNS answers.
			continue
		}
		switch rrType {
		case 12: // PTR
			target, targetNext, targetOK := parseMDNSName(data, rdata)
			if !targetOK || targetNext > rdataEnd {
				continue
			}
			fullInstance := canonicalMDNSInstance(target)
			if fullInstance == "" {
				continue
			}
			serviceType := canonicalMDNSType(name)
			if !isMDNSServiceType(serviceType) {
				continue
			}
			displayName := fullInstance
			suffix := "." + serviceType
			if len(displayName) > len(suffix) && strings.EqualFold(displayName[len(displayName)-len(suffix):], suffix) {
				displayName = displayName[:len(displayName)-len(suffix)]
			}
			displayName = strings.TrimSpace(displayName)
			if displayName == "" {
				continue
			}
			set.ptr[mdnsKey(target)] = mdnsPTR{instance: displayName, serviceType: serviceType}
		case 33: // SRV
			if rdlen < 7 {
				continue
			}
			port := int(binary.BigEndian.Uint16(data[rdata+4 : rdata+6]))
			target, targetNext, targetOK := parseMDNSName(data, rdata+6)
			if !targetOK || targetNext > rdataEnd || port < 1 || port > 65535 {
				continue
			}
			targetHost := canonicalMDNSInstance(target)
			if targetHost == "" {
				continue
			}
			set.srv[mdnsKey(name)] = mdnsSRV{target: targetHost, port: port}
		case 1: // A
			if rdlen != 4 {
				continue
			}
			ip := net.IPv4(data[rdata], data[rdata+1], data[rdata+2], data[rdata+3])
			if ip.IsUnspecified() || ip.IsLinkLocalUnicast() {
				continue
			}
			key := mdnsHostKey(name)
			set.ips[key] = appendUniqueString(set.ips[key], ip.String())
		case 28: // AAAA
			if rdlen != 16 {
				continue
			}
			ip := net.IP(append([]byte(nil), data[rdata:rdataEnd]...))
			if ip.IsUnspecified() || ip.IsLinkLocalUnicast() {
				// Link-local IPv6 needs a scope zone to be usable; the
				// responder's interface zone is not known here, so skip it.
				continue
			}
			key := mdnsHostKey(name)
			set.ips[key] = appendUniqueString(set.ips[key], ip.String())
		}
	}
}

func appendUniqueString(list []string, value string) []string {
	for _, existing := range list {
		if existing == value {
			return list
		}
	}
	return append(list, value)
}

func parseMDNSName(data []byte, start int) (string, int, bool) {
	if start < 0 || start >= len(data) {
		return "", start, false
	}
	var labels []string
	visited := make(map[int]struct{}, 8)
	off := start
	next := -1
	jumps := 0
	nameLen := 0
	for {
		if off < 0 || off >= len(data) {
			return "", start, false
		}
		if _, seen := visited[off]; seen {
			return "", start, false
		}
		visited[off] = struct{}{}
		length := int(data[off])
		if length == 0 {
			if next == -1 {
				next = off + 1
			}
			break
		}
		switch length & 0xc0 {
		case 0x00:
			off++
			if off+length > len(data) {
				return "", start, false
			}
			nameLen += length + 1
			if nameLen > 255 {
				return "", start, false
			}
			labels = append(labels, string(data[off:off+length]))
			off += length
			if len(labels) > 64 {
				return "", start, false
			}
		case 0xc0:
			if off+1 >= len(data) {
				return "", start, false
			}
			pointer := ((length & 0x3f) << 8) | int(data[off+1])
			if pointer < 0 || pointer >= len(data) {
				return "", start, false
			}
			if next == -1 {
				next = off + 2
			}
			off = pointer
			jumps++
			if jumps > 64 {
				return "", start, false
			}
		default:
			// Reserved label type (0x40 / 0x80).
			return "", start, false
		}
	}
	if next == -1 {
		next = off
	}
	return strings.Join(labels, "."), next, true
}

func collectMDNSServices(set *mdnsAnswerSet) []MDNSService {
	if set == nil {
		return nil
	}
	services := make([]MDNSService, 0, len(set.ptr))
	seen := map[string]bool{}
	for key, ptr := range set.ptr {
		srv, ok := set.srv[key]
		if !ok {
			continue
		}
		ips := set.ips[mdnsHostKey(srv.target)]
		if len(ips) == 0 {
			continue
		}
		for _, ip := range ips {
			if !usableMDNSIP(ip) {
				continue
			}
			address := net.JoinHostPort(ip, strconv.Itoa(srv.port))
			dedupe := ptr.serviceType + "\x00" + ptr.instance + "\x00" + address
			if seen[dedupe] {
				continue
			}
			seen[dedupe] = true
			displayName := ptr.instance
			if idx := strings.Index(displayName, "._"); idx > 0 {
				displayName = displayName[:idx]
			}
			services = append(services, MDNSService{
				Name:    displayName,
				Type:    ptr.serviceType,
				Address: address,
			})
		}
	}
	sort.Slice(services, func(i, j int) bool {
		if services[i].Type != services[j].Type {
			return services[i].Type < services[j].Type
		}
		if services[i].Name != services[j].Name {
			return services[i].Name < services[j].Name
		}
		return services[i].Address < services[j].Address
	})
	return services
}

func mergeMDNSServices(lists ...[]MDNSService) []MDNSService {
	var out []MDNSService
	seen := map[string]bool{}
	for _, list := range lists {
		for _, svc := range list {
			svc.Name = strings.TrimSpace(svc.Name)
			svc.Address = strings.TrimSpace(svc.Address)
			svc.Type = canonicalMDNSType(svc.Type)
			key := strings.ToLower(svc.Name) + "\x00" + svc.Type + "\x00" + svc.Address
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, svc)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Address < out[j].Address
	})
	return out
}

func hasConnectService(services []MDNSService) bool {
	for _, svc := range services {
		if isConnectServiceType(svc.Type) {
			return true
		}
	}
	return false
}
