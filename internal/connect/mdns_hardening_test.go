package connect

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func mdnsHeader(flags, qd, an, ns, ar uint16) []byte {
	b := make([]byte, 12)
	binary.BigEndian.PutUint16(b[2:4], flags)
	binary.BigEndian.PutUint16(b[4:6], qd)
	binary.BigEndian.PutUint16(b[6:8], an)
	binary.BigEndian.PutUint16(b[8:10], ns)
	binary.BigEndian.PutUint16(b[10:12], ar)
	return b
}

func appendMDNSRR(msg []byte, name string, rrType, class uint16, ttl uint32, rdata []byte) []byte {
	msg = appendTestName(msg, name)
	msg = binary.BigEndian.AppendUint16(msg, rrType)
	msg = binary.BigEndian.AppendUint16(msg, class)
	msg = binary.BigEndian.AppendUint32(msg, ttl)
	msg = binary.BigEndian.AppendUint16(msg, uint16(len(rdata)))
	return append(msg, rdata...)
}

func buildMDNSResponse(flags uint16) []byte {
	msg := mdnsHeader(flags, 0, 1, 1, 1)
	ptrTarget := appendTestName(nil, "adb-phone-abc._adb-tls-connect._tcp.local")
	msg = appendMDNSRR(msg, "_adb-tls-connect._tcp.local", 12, 1, 120, ptrTarget)

	var srv []byte
	srv = binary.BigEndian.AppendUint16(srv, 0)
	srv = binary.BigEndian.AppendUint16(srv, 0)
	srv = binary.BigEndian.AppendUint16(srv, 43965)
	srv = appendTestName(srv, "phone.local")
	msg = appendMDNSRR(msg, "adb-phone-abc._adb-tls-connect._tcp.local", 33, 1, 120, srv)

	msg = appendMDNSRR(msg, "phone.local", 1, 0x8001, 120, []byte{192, 168, 1, 8})
	return msg
}

func TestParseMDNSMessageMalformed(t *testing.T) {
	cases := map[string][]byte{
		"empty":     nil,
		"short":     make([]byte, 11),
		"truncated": func() []byte { b := mdnsHeader(0x8400, 0, 2, 0, 0); return append(b, 0x03, 'a') }(),
		"bad-pointer": func() []byte {
			b := mdnsHeader(0x8400, 0, 1, 0, 0)
			return append(b, 0xc0, 0xff)
		}(),
		"truncated-question": func() []byte {
			b := mdnsHeader(0x8400, 1, 0, 0, 0)
			return append(b, 0x05, 'a')
		}(),
		"rdata-overflow": func() []byte {
			b := mdnsHeader(0x8400, 0, 1, 0, 0)
			b = appendTestName(b, "phone.local")
			b = binary.BigEndian.AppendUint16(b, 1)
			b = binary.BigEndian.AppendUint16(b, 1)
			b = binary.BigEndian.AppendUint32(b, 60)
			b = binary.BigEndian.AppendUint16(b, 40)
			return append(b, 1, 2, 3)
		}(),
		"bad-a-length": func() []byte {
			b := mdnsHeader(0x8400, 0, 1, 0, 0)
			return appendMDNSRR(b, "phone.local", 1, 1, 60, []byte{1, 2, 3})
		}(),
		"bad-srv-length": func() []byte {
			b := mdnsHeader(0x8400, 0, 1, 0, 0)
			return appendMDNSRR(b, "adb-phone._adb-tls-connect._tcp.local", 33, 1, 60, []byte{0, 0, 0, 0, 1, 2})
		}(),
		"bad-aaaa-length": func() []byte {
			b := mdnsHeader(0x8400, 0, 1, 0, 0)
			return appendMDNSRR(b, "phone.local", 28, 1, 60, make([]byte, 15))
		}(),
		"ptr-bad-target": func() []byte {
			b := mdnsHeader(0x8400, 0, 1, 0, 0)
			return appendMDNSRR(b, "_adb-tls-connect._tcp.local", 12, 1, 60, []byte{0xc0, 0xff})
		}(),
	}
	for name, msg := range cases {
		t.Run(name, func(t *testing.T) {
			set := newMDNSAnswerSet()
			parseMDNSMessage(msg, set) // must not panic
			if len(set.ptr) != 0 || len(set.srv) != 0 || len(set.ips) != 0 {
				t.Fatalf("malformed packet populated answers: %#v", set)
			}
		})
	}
	parseMDNSMessage(buildMDNSResponse(0x8400), nil) // nil set must be ignored
}

func TestParseMDNSNameRejectsCompressionLoopsAndBadPointers(t *testing.T) {
	cases := map[string][]byte{
		"self-pointer":         {0xc0, 0x00},
		"two-node-loop":        {0xc0, 0x02, 0xc0, 0x00},
		"pointer-out-of-range": {0xc0, 0xff},
		"reserved-label-bits":  {0x40, 'a', 0},
		"reserved-label-high":  {0x80, 'a', 0},
		"truncated-label":      {5, 'a', 'b'},
		"truncated-pointer":    {0xc0},
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if got, _, ok := parseMDNSName(data, 0); ok {
				t.Fatalf("parseMDNSName(%v) = %q, true; want failure", data, got)
			}
		})
	}
	if _, _, ok := parseMDNSName([]byte{0}, -1); ok {
		t.Fatal("negative start offset should fail")
	}
	if _, _, ok := parseMDNSName([]byte{0}, 1); ok {
		t.Fatal("out-of-range start offset should fail")
	}
	if got, _, ok := parseMDNSName([]byte{0}, 0); !ok || got != "" {
		t.Fatalf("root name = %q, %v", got, ok)
	}

	// Valid pointer target.
	base := appendTestName(nil, "phone.local")
	withPtr := append(append([]byte(nil), base...), 0xc0, 0x00)
	if got, next, ok := parseMDNSName(withPtr, len(base)); !ok || got != "phone.local" || next != len(base)+2 {
		t.Fatalf("valid pointer = %q next=%d ok=%v", got, next, ok)
	}

	// More than 64 labels must be rejected instead of allocating unbounded
	// label slices.
	var many []byte
	for i := 0; i < 66; i++ {
		many = append(many, 1, 'a')
	}
	many = append(many, 0)
	if _, _, ok := parseMDNSName(many, 0); ok {
		t.Fatal("name with more than 64 labels should fail")
	}
}

func TestParseMDNSIgnoresQR0QueryWithRecords(t *testing.T) {
	// A query packet (QR=0) carrying known-answer records must not be learned
	// as if it were a response; otherwise any host could inject bogus services
	// by broadcasting a query.
	queryLike := buildMDNSResponse(0x0000)
	set := newMDNSAnswerSet()
	parseMDNSMessage(queryLike, set)
	if len(set.ptr) != 0 || len(set.srv) != 0 || len(set.ips) != 0 {
		t.Fatalf("QR=0 packet populated answers: %#v", set)
	}
	if hasMDNSResponse(set, defaultMDNSServiceNames) {
		t.Fatal("QR=0 packet should not satisfy hasMDNSResponse")
	}
	// A true response (QR=1) with the same records is accepted.
	response := buildMDNSResponse(0x8400)
	set = newMDNSAnswerSet()
	parseMDNSMessage(response, set)
	if !hasMDNSResponse(set, defaultMDNSServiceNames) {
		t.Fatalf("QR=1 response was not parsed: %#v", set)
	}
}

func TestMDNSQueryIsQR0AndNotParsedAsAnswers(t *testing.T) {
	q := buildMDNSQuery([]string{"_adb-tls-connect._tcp.local"})
	if len(q) < 12 {
		t.Fatalf("query too short: %d", len(q))
	}
	if flags := binary.BigEndian.Uint16(q[2:4]); flags&0x8000 != 0 {
		t.Fatalf("query flags = 0x%04x, QR bit must be 0", flags)
	}
	if qd := binary.BigEndian.Uint16(q[4:6]); qd != 1 {
		t.Fatalf("question count = %d, want 1", qd)
	}
	if an := binary.BigEndian.Uint16(q[6:8]); an != 0 {
		t.Fatalf("answer count = %d, want 0", an)
	}
	name, next, ok := parseMDNSName(q, 12)
	if !ok || name != "_adb-tls-connect._tcp.local" {
		t.Fatalf("query name = %q ok=%v", name, ok)
	}
	if next+4 > len(q) {
		t.Fatal("query missing qtype/qclass")
	}
	if qtype := binary.BigEndian.Uint16(q[next : next+2]); qtype != 12 {
		t.Fatalf("qtype = %d, want PTR(12)", qtype)
	}
	if qclass := binary.BigEndian.Uint16(q[next+2 : next+4]); qclass != 0x8001 {
		t.Fatalf("qclass = 0x%04x, want QU unicast bit set (0x8001)", qclass)
	}
	set := newMDNSAnswerSet()
	parseMDNSMessage(q, set)
	if len(set.ptr) != 0 || len(set.srv) != 0 || len(set.ips) != 0 {
		t.Fatalf("query packet populated answers: %#v", set)
	}
}

func TestParseMDNSResponseCacheFlushAndCollection(t *testing.T) {
	set := newMDNSAnswerSet()
	parseMDNSMessage(buildMDNSResponse(0x8400), set)
	got := collectMDNSServices(set)
	if len(got) != 1 || got[0].Name != "adb-phone-abc" || got[0].Type != "_adb-tls-connect._tcp" || got[0].Address != "192.168.1.8:43965" {
		t.Fatalf("collectMDNSServices() = %#v", got)
	}
	if !hasMDNSResponse(set, defaultMDNSServiceNames) {
		t.Fatal("complete response should satisfy hasMDNSResponse")
	}
	if hasMDNSResponse(set, []string{"_adb-tls-pairing._tcp.local"}) {
		t.Fatal("response for connect service must not satisfy pairing query")
	}
}

func TestHasMDNSResponse(t *testing.T) {
	set := newMDNSAnswerSet()
	if hasMDNSResponse(set, defaultMDNSServiceNames) {
		t.Fatal("empty set should not be a response")
	}
	key := mdnsKey("adb-phone._adb-tls-connect._tcp.local")
	set.ptr[key] = mdnsPTR{instance: "adb-phone", serviceType: "_adb-tls-connect._tcp"}
	if hasMDNSResponse(set, defaultMDNSServiceNames) {
		t.Fatal("PTR without matching SRV should not be a complete response")
	}
	set.srv["different-instance"] = mdnsSRV{target: "phone", port: 5555}
	if hasMDNSResponse(set, defaultMDNSServiceNames) {
		t.Fatal("unrelated SRV should not satisfy PTR")
	}
	set.srv[key] = mdnsSRV{target: "phone", port: 43965}
	if !hasMDNSResponse(set, defaultMDNSServiceNames) {
		t.Fatal("PTR + matching SRV should satisfy hasMDNSResponse")
	}
	if hasMDNSResponse(set, []string{"_adb-tls-pairing._tcp.local"}) {
		t.Fatal("unwanted service type should not match")
	}
	// Service names are canonicalized (case, trailing dot, .local suffix).
	if !hasMDNSResponse(set, []string{"_ADB-TLS-CONNECT._TCP.LOCAL."}) {
		t.Fatal("case/trailing-dot service type should match after canonicalization")
	}
	// With no requested names any PTR+SRV pair counts.
	if !hasMDNSResponse(set, nil) {
		t.Fatal("nil wanted names should accept any PTR+SRV pair")
	}
}

func TestMDNSMergeAndUnique(t *testing.T) {
	merged := mergeMDNSServices(
		[]MDNSService{{Name: "Phone", Type: "_adb-tls-connect._tcp.local", Address: "192.168.1.8:43965"}},
		[]MDNSService{{Name: "phone", Type: "_adb-tls-connect._tcp", Address: "192.168.1.8:43965"}},
		[]MDNSService{{Name: "phone", Type: "_adb-tls-connect._tcp", Address: "192.168.1.9:43965"}},
	)
	if len(merged) != 2 {
		t.Fatalf("mergeMDNSServices = %#v", merged)
	}
	if !hasConnectService(merged) {
		t.Fatal("merged connect services should be detected")
	}
	if hasConnectService([]MDNSService{{Name: "x", Type: "_adb-tls-pairing._tcp", Address: "1.2.3.4:1"}}) {
		t.Fatal("pairing-only services must not count as connect services")
	}
	ips := appendUniqueString(nil, "192.168.1.8")
	ips = appendUniqueString(ips, "192.168.1.8")
	ips = appendUniqueString(ips, "192.168.1.9")
	if len(ips) != 2 || !bytes.Equal([]byte(ips[0]), []byte("192.168.1.8")) {
		t.Fatalf("appendUniqueString = %v", ips)
	}
}
