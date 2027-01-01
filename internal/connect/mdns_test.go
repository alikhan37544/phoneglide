package connect

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"reflect"
	"testing"
	"time"
)

func appendTestName(buf []byte, name string) []byte {
	return appendMDNSName(buf, name)
}

func TestParseMDNSMessageAdvertisesConnectService(t *testing.T) {
	msg := make([]byte, 12)
	binary.BigEndian.PutUint16(msg[2:4], 0x8400) // QR=1 response, AA
	binary.BigEndian.PutUint16(msg[4:6], 0)      // questions
	binary.BigEndian.PutUint16(msg[6:8], 1)      // answer: PTR
	binary.BigEndian.PutUint16(msg[8:10], 1)     // authority: SRV
	binary.BigEndian.PutUint16(msg[10:12], 1)    // additional: A

	// PTR _adb-tls-connect._tcp.local -> adb-phone-abc._adb-tls-connect._tcp.local
	msg = appendTestName(msg, "_adb-tls-connect._tcp.local")
	msg = binary.BigEndian.AppendUint16(msg, 12)
	msg = binary.BigEndian.AppendUint16(msg, 1)
	msg = binary.BigEndian.AppendUint32(msg, 120)
	rdata := appendTestName(nil, "adb-phone-abc._adb-tls-connect._tcp.local")
	msg = binary.BigEndian.AppendUint16(msg, uint16(len(rdata)))
	msg = append(msg, rdata...)

	// SRV instance -> phone.local:43965
	msg = appendTestName(msg, "adb-phone-abc._adb-tls-connect._tcp.local")
	msg = binary.BigEndian.AppendUint16(msg, 33)
	msg = binary.BigEndian.AppendUint16(msg, 1)
	msg = binary.BigEndian.AppendUint32(msg, 120)
	rdata = nil
	rdata = binary.BigEndian.AppendUint16(rdata, 0)
	rdata = binary.BigEndian.AppendUint16(rdata, 0)
	rdata = binary.BigEndian.AppendUint16(rdata, 43965)
	rdata = appendTestName(rdata, "phone.local")
	msg = binary.BigEndian.AppendUint16(msg, uint16(len(rdata)))
	msg = append(msg, rdata...)

	// A phone.local -> 192.168.1.8
	msg = appendTestName(msg, "phone.local")
	msg = binary.BigEndian.AppendUint16(msg, 1)
	msg = binary.BigEndian.AppendUint16(msg, 1)
	msg = binary.BigEndian.AppendUint32(msg, 120)
	msg = binary.BigEndian.AppendUint16(msg, 4)
	msg = append(msg, 192, 168, 1, 8)

	set := newMDNSAnswerSet()
	parseMDNSMessage(msg, set)
	got := collectMDNSServices(set)
	want := []MDNSService{{Name: "adb-phone-abc", Type: "_adb-tls-connect._tcp", Address: net.JoinHostPort("192.168.1.8", "43965")}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("collectMDNSServices() = %#v, want %#v", got, want)
	}
}

func TestMDNSNameCompressionParsing(t *testing.T) {
	// Header + single name "phone.local" at offset 12; then a compressed name
	// pointer to it.
	msg := make([]byte, 12)
	nameStart := len(msg)
	msg = appendTestName(msg, "phone.local")
	compressed := []byte{0xc0, byte(nameStart)}
	got, next, ok := parseMDNSName(append(msg, compressed...), len(msg))
	if !ok || got != "phone.local" || next != len(msg)+2 {
		t.Fatalf("parseMDNSName compressed = %q next=%d ok=%v", got, next, ok)
	}
}

func TestParseMDNSMessageRejectsQueryAndInvalidRecords(t *testing.T) {
	// A valid response packet with QR cleared must not be parsed as answers.
	msg := make([]byte, 12)
	binary.BigEndian.PutUint16(msg[2:4], 0x0000) // QR=0 query
	binary.BigEndian.PutUint16(msg[6:8], 1)      // one answer record
	msg = appendTestName(msg, "_adb-tls-connect._tcp.local")
	msg = binary.BigEndian.AppendUint16(msg, 12)
	msg = binary.BigEndian.AppendUint16(msg, 1)
	msg = binary.BigEndian.AppendUint32(msg, 120)
	rdata := appendTestName(nil, "adb-phone-abc._adb-tls-connect._tcp.local")
	msg = binary.BigEndian.AppendUint16(msg, uint16(len(rdata)))
	msg = append(msg, rdata...)
	set := newMDNSAnswerSet()
	parseMDNSMessage(msg, set)
	if len(set.ptr) != 0 || len(set.srv) != 0 || len(set.ips) != 0 {
		t.Fatalf("parser learned answers from a query packet: %#v", set)
	}

	// Only Internet-class records are accepted.
	classMsg := make([]byte, 12)
	binary.BigEndian.PutUint16(classMsg[2:4], 0x8400)
	binary.BigEndian.PutUint16(classMsg[6:8], 1)
	classMsg = appendTestName(classMsg, "_adb-tls-connect._tcp.local")
	classMsg = binary.BigEndian.AppendUint16(classMsg, 12)
	classMsg = binary.BigEndian.AppendUint16(classMsg, 3) // CHAOS, not IN
	classMsg = binary.BigEndian.AppendUint32(classMsg, 120)
	classMsg = binary.BigEndian.AppendUint16(classMsg, uint16(len(rdata)))
	classMsg = append(classMsg, rdata...)
	set = newMDNSAnswerSet()
	parseMDNSMessage(classMsg, set)
	if len(set.ptr) != 0 {
		t.Fatalf("parser accepted non-IN record: %#v", set.ptr)
	}
}

func TestParseMDNSMessageMalformedPackets(t *testing.T) {
	header := func(an uint16) []byte {
		h := make([]byte, 12)
		binary.BigEndian.PutUint16(h[2:4], 0x8400)
		binary.BigEndian.PutUint16(h[6:8], an)
		return h
	}
	rrFixed := func(name []byte, rrType, class uint16, rdlen uint16) []byte {
		buf := append([]byte(nil), name...)
		buf = binary.BigEndian.AppendUint16(buf, rrType)
		buf = binary.BigEndian.AppendUint16(buf, class)
		buf = binary.BigEndian.AppendUint32(buf, 120)
		buf = binary.BigEndian.AppendUint16(buf, rdlen)
		return buf
	}

	loopMsg := header(1)
	loopMsg = append(loopMsg, 0xc0, 0x0c) // self-referential compression pointer
	loopMsg = append(loopMsg, rrFixed(nil, 12, 1, 0)...)
	// rrFixed(nil,...) starts with type bytes; pointer is already the name.
	if len(loopMsg) < 24 {
		t.Fatalf("bad test packet length %d", len(loopMsg))
	}

	badLabel := header(1)
	badLabel = append(badLabel, 0x40, 0x00) // reserved label type
	badLabel = append(badLabel, rrFixed(nil, 12, 1, 0)...)

	rdlenOverflow := header(1)
	rdlenOverflow = append(rdlenOverflow, 0) // root name
	rdlenOverflow = append(rdlenOverflow, rrFixed(nil, 1, 1, 0xffff)...)

	questionTruncated := header(0)
	binary.BigEndian.PutUint16(questionTruncated[4:6], 1)
	questionTruncated = append(questionTruncated, 1, 'a')

	shortA := header(1)
	shortA = append(shortA, 0) // root name
	shortA = append(shortA, rrFixed(nil, 1, 1, 3)...)
	shortA = append(shortA, 192, 168, 1)

	cases := map[string][]byte{
		"nil":                 nil,
		"short header":        {0, 0, 0x84, 0},
		"zeroed packet":       make([]byte, 12),
		"huge counts":         func() []byte { h := header(100); return h }(),
		"question truncated":  questionTruncated,
		"compression loop":    loopMsg,
		"bad label bits":      badLabel,
		"rdlen overflow":      rdlenOverflow,
		"short A rdata":       shortA,
		"answer missing data": header(1),
	}
	for name, packet := range cases {
		t.Run(name, func(t *testing.T) {
			set := newMDNSAnswerSet()
			parseMDNSMessage(packet, set)
			if len(set.ptr) != 0 || len(set.srv) != 0 || len(set.ips) != 0 {
				t.Fatalf("malformed packet produced answers: %#v", set)
			}
		})
	}
}

func TestParseMDNSNameCompressionLoopsAndBounds(t *testing.T) {
	cases := []struct {
		name string
		data []byte
	}{
		{"self pointer", []byte{0xc0, 0x00}},
		{"pointer out of range", []byte{0xc0, 0xff}},
		{"truncated label", []byte{5, 'a'}},
		{"reserved label bits", []byte{0x80, 0x00}},
		{"truncated pointer", []byte{0xc0}},
	}
	for _, tc := range cases {
		if _, _, ok := parseMDNSName(tc.data, 0); ok {
			t.Fatalf("%s: parseMDNSName unexpectedly succeeded", tc.name)
		}
	}
	// A two-pointer cycle must also be rejected.
	cycle := []byte{0xc0, 0x02, 0xc0, 0x00}
	if _, _, ok := parseMDNSName(cycle, 0); ok {
		t.Fatal("pointer cycle unexpectedly succeeded")
	}
}

func TestParseMDNSMessageWithCompressionAndHasResponse(t *testing.T) {
	msg := make([]byte, 12)
	binary.BigEndian.PutUint16(msg[2:4], 0x8400)
	binary.BigEndian.PutUint16(msg[6:8], 3) // PTR, SRV, A

	// PTR record with an uncompressed owner and instance.
	serviceName := "_adb-tls-connect._tcp.local"
	instanceName := "adb-comp._adb-tls-connect._tcp.local"
	msg = appendTestName(msg, serviceName)
	msg = binary.BigEndian.AppendUint16(msg, 12)
	msg = binary.BigEndian.AppendUint16(msg, 1)
	msg = binary.BigEndian.AppendUint32(msg, 120)
	instanceRdata := appendTestName(nil, instanceName)
	instanceOffset := len(msg) + 2
	msg = binary.BigEndian.AppendUint16(msg, uint16(len(instanceRdata)))
	msg = append(msg, instanceRdata...)

	// SRV owner compressed to the instance name.
	msg = append(msg, 0xc0|byte((instanceOffset>>8)&0x3f), byte(instanceOffset&0xff))
	msg = binary.BigEndian.AppendUint16(msg, 33)
	msg = binary.BigEndian.AppendUint16(msg, 1)
	msg = binary.BigEndian.AppendUint32(msg, 120)
	srvRdata := make([]byte, 6)
	binary.BigEndian.PutUint16(srvRdata[4:6], 43965)
	srvPrefixLen := len(srvRdata)
	targetOffset := len(msg) + 2 + srvPrefixLen
	srvRdata = appendTestName(srvRdata, "phone.local")
	msg = binary.BigEndian.AppendUint16(msg, uint16(len(srvRdata)))
	msg = append(msg, srvRdata...)

	// A owner compressed to the SRV target name.
	msg = append(msg, 0xc0|byte((targetOffset>>8)&0x3f), byte(targetOffset&0xff))
	msg = binary.BigEndian.AppendUint16(msg, 1)
	msg = binary.BigEndian.AppendUint16(msg, 1)
	msg = binary.BigEndian.AppendUint32(msg, 120)
	msg = binary.BigEndian.AppendUint16(msg, 4)
	msg = append(msg, 192, 168, 1, 42)

	set := newMDNSAnswerSet()
	parseMDNSMessage(msg, set)
	got := collectMDNSServices(set)
	want := []MDNSService{{
		Name:    "adb-comp",
		Type:    "_adb-tls-connect._tcp",
		Address: "192.168.1.42:43965",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("collectMDNSServices() = %#v, want %#v", got, want)
	}
	if !hasMDNSResponse(set, defaultMDNSServiceNames) {
		t.Fatal("hasMDNSResponse() = false, want true")
	}
}

func TestHasMDNSResponseRequiresUsableAddressAndMatchingSRVKey(t *testing.T) {
	set := newMDNSAnswerSet()
	key := mdnsKey("adb-phone._adb-tls-connect._tcp.local")
	set.ptr[key] = mdnsPTR{instance: "adb-phone", serviceType: "_adb-tls-connect._tcp"}
	set.srv[key] = mdnsSRV{target: "phone.local", port: 43965}
	if !hasMDNSResponse(set, defaultMDNSServiceNames) {
		t.Fatal("matching PTR+SRV should satisfy hasMDNSResponse")
	}
	if hasUsableMDNSResponse(set, defaultMDNSServiceNames) {
		t.Fatal("response without address should not be usable")
	}
	set.ips["phone"] = []string{"fe80::1"}
	if hasUsableMDNSResponse(set, defaultMDNSServiceNames) {
		t.Fatal("link-local IPv6 address should not be usable")
	}
	set.ips["phone"] = appendUniqueString(set.ips["phone"], "169.254.10.20")
	if hasUsableMDNSResponse(set, defaultMDNSServiceNames) {
		t.Fatal("link-local IPv4 address should not be usable")
	}
	set.ips["phone"] = appendUniqueString(set.ips["phone"], "192.168.1.8")
	if !hasUsableMDNSResponse(set, defaultMDNSServiceNames) {
		t.Fatal("usable address should satisfy hasUsableMDNSResponse")
	}
	if hasUsableMDNSResponse(set, []string{"_adb-tls-pairing._tcp.local"}) {
		t.Fatal("unrequested service type should not satisfy hasUsableMDNSResponse")
	}
}

func TestBuildMDNSQueryQMAndQU(t *testing.T) {
	names := []string{"_adb-tls-connect._tcp.local", "_adb-tls-pairing._tcp.local"}
	qm := buildMDNSQueryQM(names)
	qu := buildMDNSQueryQU(names)
	if !reflect.DeepEqual(qu, buildMDNSQuery(names)) {
		t.Fatal("buildMDNSQuery should remain the QU query builder")
	}
	for label, pkt := range map[string][]byte{"QM": qm, "QU": qu} {
		if len(pkt) < 12 {
			t.Fatalf("%s query too short", label)
		}
		if flags := binary.BigEndian.Uint16(pkt[2:4]); flags != 0 {
			t.Fatalf("%s flags = 0x%04x, want 0", label, flags)
		}
		if qd := binary.BigEndian.Uint16(pkt[4:6]); qd != uint16(len(names)) {
			t.Fatalf("%s qdcount = %d, want %d", label, qd, len(names))
		}
	}
	checkClass := func(pkt []byte, want uint16) {
		_, next, ok := parseMDNSName(pkt, 12)
		if !ok || next+4 > len(pkt) {
			t.Fatal("could not parse query name")
		}
		if got := binary.BigEndian.Uint16(pkt[next : next+2]); got != 12 {
			t.Fatalf("qtype = %d, want PTR", got)
		}
		if got := binary.BigEndian.Uint16(pkt[next+2 : next+4]); got != want {
			t.Fatalf("qclass = 0x%04x, want 0x%04x", got, want)
		}
	}
	checkClass(qm, 0x0001)
	checkClass(qu, 0x8001)
}

type fakeMDNSPacketConn struct {
	writes         int
	deadline       time.Time
	writeDeadlines []time.Time
}

func (f *fakeMDNSPacketConn) ReadFrom([]byte) (int, net.Addr, error) {
	return 0, nil, errors.New("not implemented")
}

func (f *fakeMDNSPacketConn) WriteTo(p []byte, _ net.Addr) (int, error) {
	if !f.deadline.IsZero() && time.Now().After(f.deadline) {
		return 0, errors.New("i/o timeout")
	}
	f.writes++
	return len(p), nil
}

func (f *fakeMDNSPacketConn) Close() error                    { return nil }
func (f *fakeMDNSPacketConn) LocalAddr() net.Addr             { return &net.UDPAddr{} }
func (f *fakeMDNSPacketConn) SetDeadline(time.Time) error     { return nil }
func (f *fakeMDNSPacketConn) SetReadDeadline(time.Time) error { return nil }
func (f *fakeMDNSPacketConn) SetWriteDeadline(t time.Time) error {
	f.deadline = t
	f.writeDeadlines = append(f.writeDeadlines, t)
	return nil
}

func TestSendMDNSQueriesSetsFreshWriteDeadline(t *testing.T) {
	fake := &fakeMDNSPacketConn{}
	_ = fake.SetWriteDeadline(time.Now().Add(-time.Hour)) // stale deadline
	queries := [][]byte{{1}, {2}}
	sockets := []mdnsSocket{{conn: fake, target: mdnsAddrV4}}
	sendMDNSQueries(sockets, queries)
	if fake.writes != 2 {
		t.Fatalf("writes = %d, want 2", fake.writes)
	}
	if len(fake.writeDeadlines) != 3 { // initial + one per query
		t.Fatalf("write deadline calls = %d, want 3", len(fake.writeDeadlines))
	}
	start := time.Now()
	for _, d := range fake.writeDeadlines[1:] {
		if d.Before(start) {
			t.Fatalf("write deadline %v is not fresh (now %v)", d, start)
		}
	}
	// A resend also refreshes the deadline.
	_ = fake.SetWriteDeadline(time.Now().Add(-time.Hour))
	sendMDNSQueries(sockets, queries)
	if fake.writes != 4 {
		t.Fatalf("writes after resend = %d, want 4", fake.writes)
	}
}

func TestQueryMDNSServicesReturnsPromptlyWhenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	got, err := QueryMDNSServices(ctx, "_adb-tls-connect._tcp.local")
	if err != nil {
		t.Fatalf("QueryMDNSServices canceled error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got services from canceled query: %#v", got)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("canceled query took %v", elapsed)
	}
}

func TestMergeMDNSServicesCanonicalAndDeterministic(t *testing.T) {
	a := []MDNSService{
		{Name: "adb-b", Type: "_ADB-TLS-CONNECT._TCP.local.", Address: "192.168.1.8:43965"},
		{Name: "adb-a", Type: "_adb-tls-connect._tcp", Address: "192.168.1.9:5555"},
	}
	b := []MDNSService{
		{Name: " adb-b ", Type: "_adb-tls-connect._tcp", Address: "192.168.1.8:43965"},
	}
	want := []MDNSService{
		{Name: "adb-a", Type: "_adb-tls-connect._tcp", Address: "192.168.1.9:5555"},
		{Name: "adb-b", Type: "_adb-tls-connect._tcp", Address: "192.168.1.8:43965"},
	}
	if got := mergeMDNSServices(a, b); !reflect.DeepEqual(got, want) {
		t.Fatalf("mergeMDNSServices(a,b) = %#v, want %#v", got, want)
	}
	if got := mergeMDNSServices(b, a); !reflect.DeepEqual(got, want) {
		t.Fatalf("mergeMDNSServices(b,a) = %#v, want %#v", got, want)
	}
}

func TestCollectMDNSServicesSkipsLinkLocalAndSorts(t *testing.T) {
	set := newMDNSAnswerSet()
	add := func(instance, host string, ips ...string) {
		key := mdnsKey(instance)
		set.ptr[key] = mdnsPTR{instance: instance, serviceType: "_adb-tls-connect._tcp"}
		set.srv[key] = mdnsSRV{target: host, port: 43965}
		set.ips[mdnsHostKey(host)] = ips
	}
	add("adb-z._adb-tls-connect._tcp.local", "phone-z.local", "fe80::1", "192.168.1.9")
	add("adb-a._adb-tls-connect._tcp.local", "phone-a.local", "192.168.1.8")
	got := collectMDNSServices(set)
	want := []MDNSService{
		{Name: "adb-a", Type: "_adb-tls-connect._tcp", Address: "192.168.1.8:43965"},
		{Name: "adb-z", Type: "_adb-tls-connect._tcp", Address: "192.168.1.9:43965"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("collectMDNSServices() = %#v, want %#v", got, want)
	}
}

func TestDiscoverMDNSFallbackUsesNativeQuery(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		return []byte("List of discovered mdns services\n"), nil
	}}
	nativeCalls := 0
	a := Android{
		ADB:    "adb",
		Runner: fr,
		NativeMDNS: func(ctx context.Context) ([]MDNSService, error) {
			nativeCalls++
			return []MDNSService{{Name: "adb-phone", Type: "_adb-tls-connect._tcp", Address: "192.168.1.8:43965"}}, nil
		},
	}
	got, err := a.DiscoverMDNSFallback(context.Background())
	if err != nil {
		t.Fatalf("DiscoverMDNSFallback error: %v", err)
	}
	if nativeCalls != 1 {
		t.Fatalf("native mDNS calls = %d, want 1", nativeCalls)
	}
	if !hasConnectService(got) || len(got) != 1 || got[0].Address != "192.168.1.8:43965" {
		t.Fatalf("unexpected services %#v", got)
	}
}

func TestPairAndConnectUsesNativeMDNSFallback(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		switch args[0] {
		case "pair":
			return []byte("Successfully paired"), nil
		case "mdns":
			return nil, errors.New("mdns unavailable")
		case "connect":
			if args[1] != "192.168.1.8:43965" {
				return []byte("wrong address"), errors.New("bad")
			}
			return []byte("connected to 192.168.1.8:43965"), nil
		}
		return nil, errors.New("unexpected")
	}}
	a := Android{
		ADB:    "adb",
		Runner: fr,
		Sleep:  func(time.Duration) {},
		NativeMDNS: func(ctx context.Context) ([]MDNSService, error) {
			return []MDNSService{{Name: "adb-phone", Type: "_adb-tls-connect._tcp", Address: "192.168.1.8:43965"}}, nil
		},
	}
	paired, connected, err := a.PairAndConnect(context.Background(), "192.168.1.8", "37123", "123456", 500*time.Millisecond)
	if err != nil {
		t.Fatalf("PairAndConnect error: %v", err)
	}
	if paired != "Successfully paired" || connected != "192.168.1.8:43965" {
		t.Fatalf("paired=%q connected=%q", paired, connected)
	}
}
