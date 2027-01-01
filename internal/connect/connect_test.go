package connect

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseDevicesMDNSOutput(t *testing.T) {
	input := `List of discovered mdns services
* daemon not running; starting now at tcp:5037
* daemon started successfully
adb-10BG1N0MEL0018S-yP91nI	_adb-tls-connect._tcp	192.168.1.8:43965
adb-10BG1N0MEL0018S-yP91nI _adb-tls-pairing._tcp 192.168.1.8:37123
noise line here
only-two _adb-tls-connect._tcp
bad-address _adb-tls-connect._tcp not-an-address
bad-port _adb-tls-connect._tcp 192.168.1.8:99999
not-mdns _http._tcp 192.168.1.9:80
dup _adb-tls-connect._tcp 192.168.1.8:43965
dup _adb-tls-connect._tcp 192.168.1.8:43965
ipv6 _adb-tls-connect._tcp [fe80::1]:5555
`
	got := ParseDevicesMDNSOutput(input)
	want := []MDNSService{
		{Name: "adb-10BG1N0MEL0018S-yP91nI", Type: "_adb-tls-connect._tcp", Address: "192.168.1.8:43965"},
		{Name: "adb-10BG1N0MEL0018S-yP91nI", Type: "_adb-tls-pairing._tcp", Address: "192.168.1.8:37123"},
		{Name: "not-mdns", Type: "_http._tcp", Address: "192.168.1.9:80"},
		{Name: "dup", Type: "_adb-tls-connect._tcp", Address: "192.168.1.8:43965"},
		{Name: "ipv6", Type: "_adb-tls-connect._tcp", Address: "[fe80::1]:5555"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseDevicesMDNSOutput()\n got: %#v\nwant: %#v", got, want)
	}
}

func TestParseDevicesMDNSOutputEmptyAndNoise(t *testing.T) {
	if got := ParseDevicesMDNSOutput(""); got != nil {
		t.Fatalf("want nil, got %#v", got)
	}
	if got := ParseDevicesMDNSOutput("List of discovered mdns services\n* daemon started successfully\n"); len(got) != 0 {
		t.Fatalf("want no services, got %#v", got)
	}
}

func TestDiscoverMDNS(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		if name != "adb-custom" {
			t.Fatalf("unexpected binary %q", name)
		}
		if !reflect.DeepEqual(args, []string{"mdns", "services"}) {
			t.Fatalf("unexpected args %#v", args)
		}
		return []byte("List of discovered mdns services\nadb-1\t_adb-tls-connect._tcp\t192.168.1.8:43965\n"), nil
	}}
	a := Android{ADB: "adb-custom", Runner: fr}
	got, err := a.DiscoverMDNS(context.Background())
	if err != nil {
		t.Fatalf("DiscoverMDNS error: %v", err)
	}
	want := []MDNSService{{Name: "adb-1", Type: "_adb-tls-connect._tcp", Address: "192.168.1.8:43965"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
}

func TestDiscoverMDNSDefaultBinaryAndFailure(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		if name != "adb" {
			t.Fatalf("expected default adb binary, got %q", name)
		}
		return []byte("daemon noise"), errors.New("exit status 1")
	}}
	a := Android{Runner: fr}
	if _, err := a.DiscoverMDNS(context.Background()); err == nil {
		t.Fatal("expected error")
	}
	if len(fr.calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(fr.calls))
	}
}

func TestAndroidPair(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		return []byte("Successfully paired to 192.168.1.8:37123 [guid=adb-xyz]\n"), nil
	}}
	a := Android{Runner: fr}
	msg, err := a.Pair(context.Background(), "192.168.1.8", "37123", "123456")
	if err != nil {
		t.Fatalf("Pair error: %v", err)
	}
	if msg != "Successfully paired to 192.168.1.8:37123 [guid=adb-xyz]" {
		t.Fatalf("unexpected message %q", msg)
	}
	wantArgs := []string{"pair", "192.168.1.8:37123", "123456"}
	if !reflect.DeepEqual(fr.lastArgs(), wantArgs) {
		t.Fatalf("args = %#v want %#v", fr.lastArgs(), wantArgs)
	}
}

func TestAndroidPairSuccessDespiteExitError(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		return []byte("Successfully paired"), errors.New("exit status 1")
	}}
	a := Android{Runner: fr}
	msg, err := a.Pair(context.Background(), "192.168.1.8", "37123", "123456")
	if err != nil {
		t.Fatalf("Pair error: %v", err)
	}
	if msg != "Successfully paired" {
		t.Fatalf("unexpected message %q", msg)
	}
}

func TestAndroidPairFailureOutput(t *testing.T) {
	for _, tc := range []struct {
		name string
		out  string
		err  error
	}{
		{name: "nonzero exit", out: "Failed: Wrong password or pairing session was canceled.", err: errors.New("exit status 1")},
		{name: "failure text zero exit", out: "Failed: Wrong password", err: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
				return []byte(tc.out), tc.err
			}}
			a := Android{Runner: fr}
			msg, err := a.Pair(context.Background(), "192.168.1.8", "37123", "123456")
			if err == nil {
				t.Fatal("expected error")
			}
			if msg != "" {
				t.Fatalf("expected empty message, got %q", msg)
			}
			if !strings.Contains(err.Error(), "Failed") {
				t.Fatalf("error should include output, got %v", err)
			}
		})
	}
}

func TestAndroidPairIPv6Host(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		return []byte("Successfully paired"), nil
	}}
	a := Android{Runner: fr}
	if _, err := a.Pair(context.Background(), "fe80::1", "37123", "123456"); err != nil {
		t.Fatalf("Pair error: %v", err)
	}
	wantArgs := []string{"pair", "[fe80::1]:37123", "123456"}
	if !reflect.DeepEqual(fr.lastArgs(), wantArgs) {
		t.Fatalf("args = %#v want %#v", fr.lastArgs(), wantArgs)
	}
}

func TestAndroidPairValidation(t *testing.T) {
	cases := []struct {
		host, port, code string
	}{
		{"", "37123", "123456"},
		{"-evil", "37123", "123456"},
		{"192.168.1.8;rm", "37123", "123456"},
		{"192.168.1.8 ", "37123", "123456"},
		{"192.168.1.8", "", "123456"},
		{"192.168.1.8", "0", "123456"},
		{"192.168.1.8", "65536", "123456"},
		{"192.168.1.8", "-1", "123456"},
		{"192.168.1.8", "abc", "123456"},
		{"192.168.1.8", "37123", ""},
		{"192.168.1.8", "37123", "12345"},
		{"192.168.1.8", "37123", "1234567"},
		{"192.168.1.8", "37123", "12345a"},
		{"192.168.1.8", "37123", "123 56"},
	}
	for _, tc := range cases {
		fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
			t.Fatal("runner should not be called for invalid input")
			return nil, nil
		}}
		a := Android{Runner: fr}
		if _, err := a.Pair(context.Background(), tc.host, tc.port, tc.code); err == nil {
			t.Errorf("Pair(%q,%q,%q) expected error", tc.host, tc.port, tc.code)
		}
		if len(fr.calls) != 0 {
			t.Errorf("Pair(%q,%q,%q) called runner", tc.host, tc.port, tc.code)
		}
	}
}

func TestAndroidConnect(t *testing.T) {
	tests := []struct {
		name    string
		out     string
		runErr  error
		wantErr bool
	}{
		{name: "connected", out: "connected to 192.168.1.8:43965\n"},
		{name: "already connected", out: "already connected to 192.168.1.8:43965"},
		{name: "failed nil error", out: "failed to connect to 192.168.1.8:43965", wantErr: true},
		{name: "cannot nil error", out: "cannot connect to 192.168.1.8:43965: Connection refused", wantErr: true},
		{name: "empty nil error", out: "", wantErr: true},
		{name: "exit error", out: "failed to connect", runErr: errors.New("exit status 1"), wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
				return []byte(tc.out), tc.runErr
			}}
			a := Android{Runner: fr}
			msg, err := a.Connect(context.Background(), "192.168.1.8:43965")
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got message %q", msg)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			wantMsg := strings.TrimSpace(tc.out)
			if msg != wantMsg {
				t.Fatalf("message = %q want %q", msg, wantMsg)
			}
			wantArgs := []string{"connect", "192.168.1.8:43965"}
			if !reflect.DeepEqual(fr.lastArgs(), wantArgs) {
				t.Fatalf("args = %#v want %#v", fr.lastArgs(), wantArgs)
			}
		})
	}
}

func TestAndroidConnectValidation(t *testing.T) {
	bad := []string{
		"", "-evil:5555", "192.168.1.8", "192.168.1.8:0", "192.168.1.8:65536",
		"192.168.1.8:abc", "192.168.1.8:5555;rm", "bad host:5555", "host:5555 extra",
	}
	for _, addr := range bad {
		fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
			t.Fatal("runner should not be called for invalid address")
			return nil, nil
		}}
		a := Android{Runner: fr}
		if _, err := a.Connect(context.Background(), addr); err == nil {
			t.Errorf("Connect(%q) expected error", addr)
		}
		if len(fr.calls) != 0 {
			t.Errorf("Connect(%q) called runner", addr)
		}
	}
	// IPv6 should be accepted.
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		return []byte("connected to [fe80::1]:5555"), nil
	}}
	a := Android{Runner: fr}
	if _, err := a.Connect(context.Background(), "[fe80::1]:5555"); err != nil {
		t.Fatalf("IPv6 connect error: %v", err)
	}
}

func TestAndroidDisconnect(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		return []byte("disconnected 192.168.1.8:43965"), nil
	}}
	a := Android{Runner: fr}
	if err := a.Disconnect(context.Background(), "192.168.1.8:43965"); err != nil {
		t.Fatalf("Disconnect error: %v", err)
	}
	wantArgs := []string{"disconnect", "192.168.1.8:43965"}
	if !reflect.DeepEqual(fr.lastArgs(), wantArgs) {
		t.Fatalf("args = %#v want %#v", fr.lastArgs(), wantArgs)
	}

	// Command error.
	fr = &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		return []byte("error: no such device"), errors.New("exit status 1")
	}}
	if err := (Android{Runner: fr}).Disconnect(context.Background(), "192.168.1.8:43965"); err == nil {
		t.Fatal("expected error")
	}

	// Failure text with zero exit.
	fr = &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		return []byte("error: no such device"), nil
	}}
	if err := (Android{Runner: fr}).Disconnect(context.Background(), "192.168.1.8:43965"); err == nil {
		t.Fatal("expected error for failure output")
	}

	// Validation.
	fr = &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		t.Fatal("runner should not be called")
		return nil, nil
	}}
	if err := (Android{Runner: fr}).Disconnect(context.Background(), "-bad:5555"); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestPairAndConnectSuccessMatchesHost(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		if len(args) == 0 {
			return nil, fmt.Errorf("no args")
		}
		switch args[0] {
		case "pair":
			return []byte("Successfully paired to 192.168.1.8:37123"), nil
		case "mdns":
			return []byte("List of discovered mdns services\n" +
				"other\t_adb-tls-connect._tcp\t192.168.1.99:5555\n" +
				"match\t_adb-tls-connect._tcp\t192.168.1.8:43965\n"), nil
		case "connect":
			if args[1] != "192.168.1.8:43965" {
				return []byte("failed to connect"), fmt.Errorf("wrong address")
			}
			return []byte("connected to 192.168.1.8:43965"), nil
		}
		return nil, fmt.Errorf("unexpected args %v", args)
	}}
	a := Android{Runner: fr, Sleep: func(time.Duration) {}}
	paired, connected, err := a.PairAndConnect(context.Background(), "192.168.1.8", "37123", "123456", time.Second)
	if err != nil {
		t.Fatalf("PairAndConnect error: %v", err)
	}
	if paired != "Successfully paired to 192.168.1.8:37123" {
		t.Fatalf("paired = %q", paired)
	}
	if connected != "192.168.1.8:43965" {
		t.Fatalf("connected = %q", connected)
	}
}

func TestPairAndConnectPollsUntilMatchingHost(t *testing.T) {
	var mdnsCalls int
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		switch args[0] {
		case "pair":
			return []byte("Successfully paired"), nil
		case "mdns":
			mdnsCalls++
			if mdnsCalls == 1 {
				return []byte("List of discovered mdns services\n" +
					"other\t_adb-tls-connect._tcp\t192.168.1.30:5555\n"), nil
			}
			return []byte("List of discovered mdns services\n" +
				"other\t_adb-tls-connect._tcp\t192.168.1.30:5555\n" +
				"phone\t_adb-tls-connect._tcp\t192.168.1.8:43965\n"), nil
		case "connect":
			return []byte("connected to " + args[1]), nil
		}
		return nil, fmt.Errorf("unexpected")
	}}
	a := Android{Runner: fr, Sleep: func(time.Duration) {}}
	paired, connected, err := a.PairAndConnect(context.Background(), "192.168.1.8", "37123", "123456", time.Second)
	if err != nil {
		t.Fatalf("PairAndConnect error: %v", err)
	}
	if paired != "Successfully paired" || connected != "192.168.1.8:43965" {
		t.Fatalf("paired=%q connected=%q", paired, connected)
	}
	if mdnsCalls < 2 {
		t.Fatalf("expected polling, mdns calls=%d", mdnsCalls)
	}
}

func TestPairAndConnectNoService(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		switch args[0] {
		case "pair":
			return []byte("Successfully paired"), nil
		case "mdns":
			return []byte("List of discovered mdns services\n"), nil
		}
		return nil, fmt.Errorf("unexpected")
	}}
	a := Android{Runner: fr}
	paired, connected, err := a.PairAndConnect(context.Background(), "192.168.1.8", "37123", "123456", 20*time.Millisecond)
	if err == nil {
		t.Fatal("expected error when no connect service advertised")
	}
	wantErr := "paired, but no wireless-debugging connect service was advertised; enable Wireless debugging and try Refresh"
	if err.Error() != wantErr {
		t.Fatalf("error = %q want %q", err.Error(), wantErr)
	}
	if paired != "Successfully paired" || connected != "" {
		t.Fatalf("paired=%q connected=%q", paired, connected)
	}
}

func TestPairAndConnectPairFailure(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		if args[0] == "pair" {
			return []byte("Failed: wrong code"), errors.New("exit status 1")
		}
		return nil, fmt.Errorf("unexpected call %v", args)
	}}
	a := Android{Runner: fr}
	paired, connected, err := a.PairAndConnect(context.Background(), "192.168.1.8", "37123", "123456", time.Second)
	if err == nil {
		t.Fatal("expected error")
	}
	if paired != "" || connected != "" {
		t.Fatalf("expected empty results, got %q %q", paired, connected)
	}
	if len(fr.calls) != 1 {
		t.Fatalf("should not poll after pair failure, calls=%d", len(fr.calls))
	}
}

func TestPairAndConnectConnectFailure(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		switch args[0] {
		case "pair":
			return []byte("Successfully paired"), nil
		case "mdns":
			return []byte("svc\t_adb-tls-connect._tcp\t192.168.1.8:43965\n"), nil
		case "connect":
			return []byte("failed to connect"), nil
		}
		return nil, fmt.Errorf("unexpected")
	}}
	a := Android{Runner: fr, Sleep: func(time.Duration) {}}
	paired, connected, err := a.PairAndConnect(context.Background(), "192.168.1.8", "37123", "123456", time.Second)
	if err == nil {
		t.Fatal("expected error")
	}
	if paired != "Successfully paired" || connected != "" {
		t.Fatalf("paired=%q connected=%q", paired, connected)
	}
	if !strings.Contains(err.Error(), "paired, but connecting to 192.168.1.8:43965 failed") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPairAndConnectMDNSErrorThenTimeout(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		switch args[0] {
		case "pair":
			return []byte("Successfully paired"), nil
		case "mdns":
			return []byte("daemon error"), errors.New("mdns failed")
		}
		return nil, fmt.Errorf("unexpected")
	}}
	a := Android{Runner: fr, Sleep: func(time.Duration) {}}
	paired, connected, err := a.PairAndConnect(context.Background(), "192.168.1.8", "37123", "123456", 5*time.Millisecond)
	if err == nil {
		t.Fatal("expected error")
	}
	if paired != "Successfully paired" || connected != "" {
		t.Fatalf("paired=%q connected=%q", paired, connected)
	}
}

func TestPairAndConnectContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		if args[0] == "pair" {
			cancel()
			return []byte("Successfully paired"), nil
		}
		return nil, fmt.Errorf("unexpected")
	}}
	a := Android{Runner: fr}
	paired, connected, err := a.PairAndConnect(ctx, "192.168.1.8", "37123", "123456", time.Second)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if paired != "Successfully paired" || connected != "" {
		t.Fatalf("paired=%q connected=%q", paired, connected)
	}
}

func TestWirelessEndpoints(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		return []byte("List of discovered mdns services\n" +
			"a\t_adb-tls-pairing._tcp\t192.168.1.8:37123\n" +
			"b\t_adb-tls-connect._tcp\t192.168.1.8:43965\n" +
			"c\t_adb-tls-connect._tcp\t192.168.1.9:5555\n"), nil
	}}
	a := Android{Runner: fr}
	got, err := a.WirelessEndpoints(context.Background())
	if err != nil {
		t.Fatalf("WirelessEndpoints error: %v", err)
	}
	want := []string{"192.168.1.8:43965", "192.168.1.9:5555"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}

	fr = &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		return nil, errors.New("adb missing")
	}}
	if _, err := (Android{Runner: fr}).WirelessEndpoints(context.Background()); err == nil {
		t.Fatal("expected error")
	}
}
