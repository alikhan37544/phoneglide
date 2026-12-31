package connect

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestParseBTDevices(t *testing.T) {
	input := "\x1b[0;94mDevice AA:BB:CC:DD:EE:FF vivo X200T\x1b[0m\r\n" +
		"[NEW] Device 11:22:33:44:55:66 Pixel 9\n" +
		"[CHG] Device 11:22:33:44:55:66 RSSI: -50\n" +
		"Device AA:BB:CC:DD:EE:FF vivo X200T\n" +
		"Device 77:88:99:AA:BB:CC\n" +
		"Device 77:88:99:AA:BB:CC Named Later\n" +
		"Device not-a-mac Weird\n" +
		"garbage line\n"
	got := ParseBTDevices(input)
	want := []BTDevice{
		{Address: "AA:BB:CC:DD:EE:FF", Name: "vivo X200T"},
		{Address: "11:22:33:44:55:66", Name: "Pixel 9"},
		{Address: "77:88:99:AA:BB:CC", Name: "Named Later"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseBTDevices()\n got: %#v\nwant: %#v", got, want)
	}
}

func TestParseBTCtlShow(t *testing.T) {
	powered, addr, name := ParseBTCtlShow("\x1b[0;94mController F4:28:9D:62:BF:20 (public)\x1b[0m\n\tName: archlinux\n\tPowered: yes\n\tDiscoverable: no\n")
	if !powered || addr != "F4:28:9D:62:BF:20" || name != "archlinux" {
		t.Fatalf("got powered=%v addr=%q name=%q", powered, addr, name)
	}

	powered, addr, name = ParseBTCtlShow("Controller AA:BB:CC:DD:EE:FF (public)\n\tName: host:name\n\tPowered: no\n")
	if powered || addr != "AA:BB:CC:DD:EE:FF" || name != "host:name" {
		t.Fatalf("unpowered got powered=%v addr=%q name=%q", powered, addr, name)
	}

	powered, addr, name = ParseBTCtlShow("No default controller available\n")
	if powered || addr != "" || name != "" {
		t.Fatalf("empty got powered=%v addr=%q name=%q", powered, addr, name)
	}
}

func TestParseNMCLIActive(t *testing.T) {
	input := "phone-hotspot:bluetooth:bnep0:activated\n" +
		"Wired connection 1:802-3-ethernet:eth0:activated\n" +
		`my\:phone:bluetooth:bnep1:activated` + "\n" +
		"escaped\\\\name:bluetooth:bnep2:disconnected\n" +
		"malformed line\n"
	got := ParseNMCLIActive(input)
	want := []PANConnection{
		{Name: "phone-hotspot", Device: "bnep0", State: "activated"},
		{Name: "my:phone", Device: "bnep1", State: "activated"},
		{Name: `escaped\name`, Device: "bnep2", State: "disconnected"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseNMCLIActive()\n got: %#v\nwant: %#v", got, want)
	}
}

func TestParseDefaultGateway(t *testing.T) {
	if got := ParseDefaultGateway("default via 192.168.44.1 dev bnep0 proto dhcp metric 100\n"); got != "192.168.44.1" {
		t.Fatalf("got %q", got)
	}
	if got := ParseDefaultGateway("default via not-an-ip dev bnep0\ndefault via 10.0.0.1 dev wlan0\n"); got != "10.0.0.1" {
		t.Fatalf("got %q", got)
	}
	if got := ParseDefaultGateway("default dev bnep0 scope link\n"); got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
	if got := ParseDefaultGateway(""); got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
}

func TestValidMAC(t *testing.T) {
	valid := []string{"AA:BB:CC:DD:EE:FF", "aa:bb:cc:dd:ee:ff", "00:11:22:33:44:55"}
	for _, mac := range valid {
		if !ValidMAC(mac) {
			t.Errorf("ValidMAC(%q) = false, want true", mac)
		}
	}
	invalid := []string{
		"", "AA:BB:CC:DD:EE", "AA:BB:CC:DD:EE:FF:00", "AA-BB-CC-DD-EE-FF",
		"GG:BB:CC:DD:EE:FF", "AA:BB:CC:DD:EE:F", " AA:BB:CC:DD:EE:FF",
		"AA:BB:CC:DD:EE:FF;rm", "AA:BB:CC:DD:EE:FF\n", "AA:BB:CC:DD:EE:FG",
	}
	for _, mac := range invalid {
		if ValidMAC(mac) {
			t.Errorf("ValidMAC(%q) = true, want false", mac)
		}
	}
}

func TestBluetoothStatus(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		key := name + " " + strings.Join(args, " ")
		switch key {
		case "bluetoothctl show":
			return []byte("Controller F4:28:9D:62:BF:20 (public)\n\tName: archlinux\n\tPowered: yes\n"), nil
		case "bluetoothctl devices":
			return []byte("Device AA:BB:CC:DD:EE:FF vivo X200T\nDevice 11:22:33:44:55:66 Pixel 9\n"), nil
		case "bluetoothctl devices Paired":
			return []byte("Device AA:BB:CC:DD:EE:FF vivo X200T\n"), nil
		case "bluetoothctl devices Connected":
			return []byte("Device 11:22:33:44:55:66 Pixel 9\n"), nil
		case "bluetoothctl devices Trusted":
			return []byte("Device AA:BB:CC:DD:EE:FF vivo X200T\n"), nil
		case "nmcli -t -f NAME,TYPE,DEVICE,STATE connection show --active":
			return []byte("phone-hotspot:bluetooth:bnep0:activated\nWired:802-3-ethernet:eth0:activated\n"), nil
		default:
			t.Fatalf("unexpected command: %s", key)
			return nil, nil
		}
	}}
	b := Bluetooth{Runner: fr}
	st := b.Status(context.Background())
	if !st.Available || !st.Powered || st.Address != "F4:28:9D:62:BF:20" || st.Name != "archlinux" || st.Error != "" {
		t.Fatalf("unexpected status: %#v", st)
	}
	wantDevices := []BTDevice{
		{Address: "AA:BB:CC:DD:EE:FF", Name: "vivo X200T", Paired: true, Connected: false, Trusted: true},
		{Address: "11:22:33:44:55:66", Name: "Pixel 9", Paired: false, Connected: true, Trusted: false},
	}
	if !reflect.DeepEqual(st.Devices, wantDevices) {
		t.Fatalf("devices = %#v want %#v", st.Devices, wantDevices)
	}
	wantPAN := []PANConnection{{Name: "phone-hotspot", Device: "bnep0", State: "activated"}}
	if !reflect.DeepEqual(st.PAN, wantPAN) {
		t.Fatalf("pan = %#v want %#v", st.PAN, wantPAN)
	}
	for _, call := range fr.calls {
		if len(call.args) > 0 && call.args[0] == "info" {
			t.Fatalf("Status should not call bluetoothctl info: %#v", call)
		}
	}
}

func TestBluetoothStatusMissingTool(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		return nil, errors.New(`exec: "bluetoothctl": executable file not found in $PATH`)
	}}
	st := (Bluetooth{Runner: fr}).Status(context.Background())
	if st.Available || st.Powered {
		t.Fatalf("expected unavailable: %#v", st)
	}
	if st.Error == "" {
		t.Fatal("expected Error to be set")
	}
	if len(fr.calls) != 1 {
		t.Fatalf("expected early return after show failure, calls=%d", len(fr.calls))
	}
}

func TestBluetoothStatusUnpowered(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		if name == "bluetoothctl" && reflect.DeepEqual(args, []string{"show"}) {
			return []byte("Controller F4:28:9D:62:BF:20 (public)\n\tName: archlinux\n\tPowered: no\n"), nil
		}
		t.Fatalf("unexpected command %s %v", name, args)
		return nil, nil
	}}
	st := (Bluetooth{Runner: fr}).Status(context.Background())
	if st.Available || st.Powered {
		t.Fatalf("expected unavailable/unpowered: %#v", st)
	}
	if st.Error == "" {
		t.Fatal("expected Error to be set")
	}
	if len(fr.calls) != 1 {
		t.Fatalf("expected early return for unpowered adapter, calls=%d", len(fr.calls))
	}
}

func TestBluetoothStatusDevicesErrorAndOptionalTools(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		key := name + " " + strings.Join(args, " ")
		switch key {
		case "bluetoothctl show":
			return []byte("Controller F4:28:9D:62:BF:20 (public)\n\tName: archlinux\n\tPowered: yes\n"), nil
		case "bluetoothctl devices":
			return []byte("boom"), errors.New("devices failed")
		case "nmcli -t -f NAME,TYPE,DEVICE,STATE connection show --active":
			return nil, errors.New("nmcli missing")
		}
		return nil, errors.New("unexpected")
	}}
	st := (Bluetooth{Runner: fr}).Status(context.Background())
	if !st.Available || !st.Powered {
		t.Fatalf("expected available+powered: %#v", st)
	}
	if st.Error == "" || !strings.Contains(st.Error, "devices failed") {
		t.Fatalf("expected devices error, got %q", st.Error)
	}
	if len(st.PAN) != 0 {
		t.Fatalf("expected no PAN, got %#v", st.PAN)
	}
}

func TestBluetoothStatusOlderFiltersUnsupported(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		switch {
		case name == "bluetoothctl" && reflect.DeepEqual(args, []string{"show"}):
			return []byte("Controller F4:28:9D:62:BF:20 (public)\n\tName: archlinux\n\tPowered: yes\n"), nil
		case name == "bluetoothctl" && reflect.DeepEqual(args, []string{"devices"}):
			return []byte("Device AA:BB:CC:DD:EE:FF vivo\n"), nil
		case name == "bluetoothctl":
			return []byte("Invalid command"), errors.New("exit status 1")
		default:
			return nil, errors.New("nmcli missing")
		}
	}}
	st := (Bluetooth{Runner: fr}).Status(context.Background())
	if len(st.Devices) != 1 || st.Devices[0].Address != "AA:BB:CC:DD:EE:FF" {
		t.Fatalf("unexpected devices: %#v", st.Devices)
	}
	if st.Devices[0].Paired || st.Devices[0].Connected || st.Devices[0].Trusted {
		t.Fatalf("expected flags false when filters unsupported: %#v", st.Devices[0])
	}
	if st.Error != "" {
		t.Fatalf("filter failures should be ignored, got %q", st.Error)
	}
}

func TestBluetoothScan(t *testing.T) {
	for _, tc := range []struct {
		in   int
		want string
	}{
		{in: 1, want: "3"},
		{in: 0, want: "3"},
		{in: 8, want: "8"},
		{in: 50, want: "20"},
	} {
		fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
			wantArgs := []string{"--timeout", tc.want, "scan", "on"}
			if !reflect.DeepEqual(args, wantArgs) {
				t.Fatalf("args = %#v want %#v", args, wantArgs)
			}
			return []byte("\x1b[0;94mDiscovery started\x1b[0m\n[NEW] Device AA:BB:CC:DD:EE:FF vivo X200T\n"), nil
		}}
		got, err := (Bluetooth{Runner: fr}).Scan(context.Background(), tc.in)
		if err != nil {
			t.Fatalf("Scan(%d) error: %v", tc.in, err)
		}
		want := []BTDevice{{Address: "AA:BB:CC:DD:EE:FF", Name: "vivo X200T"}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Scan(%d) = %#v want %#v", tc.in, got, want)
		}
	}
}

func TestBluetoothScanFailure(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		return []byte("Failed to start discovery"), nil
	}}
	if _, err := (Bluetooth{Runner: fr}).Scan(context.Background(), 5); err == nil {
		t.Fatal("expected discovery failure error")
	}

	fr = &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		return []byte("not found"), errors.New("exit status 1")
	}}
	if _, err := (Bluetooth{Runner: fr}).Scan(context.Background(), 5); err == nil {
		t.Fatal("expected command error")
	}
}

func TestBluetoothPair(t *testing.T) {
	const mac = "AA:BB:CC:DD:EE:FF"
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		if name != "bluetoothctl" {
			t.Fatalf("unexpected binary %q", name)
		}
		switch args[0] {
		case "pair":
			if args[1] != mac {
				t.Fatalf("pair address = %q", args[1])
			}
			return []byte("Attempting to pair with AA:BB:CC:DD:EE:FF\nPairing successful\n"), nil
		case "trust":
			if args[1] != mac {
				t.Fatalf("trust address = %q", args[1])
			}
			return []byte("Changing AA:BB:CC:DD:EE:FF trust succeeded"), nil
		default:
			t.Fatalf("unexpected args %#v", args)
		}
		return nil, nil
	}}
	if err := (Bluetooth{Runner: fr}).Pair(context.Background(), mac); err != nil {
		t.Fatalf("Pair error: %v", err)
	}
	if len(fr.calls) != 2 || fr.calls[0].args[0] != "pair" || fr.calls[1].args[0] != "trust" {
		t.Fatalf("unexpected calls: %#v", fr.calls)
	}
}

func TestBluetoothPairAlreadyExists(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		if args[0] == "pair" {
			return []byte("Failed to pair: org.bluez.Error.AlreadyExists"), errors.New("exit status 1")
		}
		return []byte("Changing trust succeeded"), nil
	}}
	if err := (Bluetooth{Runner: fr}).Pair(context.Background(), "AA:BB:CC:DD:EE:FF"); err != nil {
		t.Fatalf("Pair should accept AlreadyExists, got %v", err)
	}
}

func TestBluetoothPairAlreadyPairedText(t *testing.T) {
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		if args[0] == "pair" {
			return []byte("Device AA:BB:CC:DD:EE:FF already paired"), nil
		}
		return []byte("trust ok"), nil
	}}
	if err := (Bluetooth{Runner: fr}).Pair(context.Background(), "AA:BB:CC:DD:EE:FF"); err != nil {
		t.Fatalf("Pair should accept already paired, got %v", err)
	}
}

func TestBluetoothPairFailures(t *testing.T) {
	t.Run("output failure zero exit", func(t *testing.T) {
		var calls int
		fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
			calls++
			return []byte("Failed to pair: org.bluez.Error.AuthenticationFailed"), nil
		}}
		err := (Bluetooth{Runner: fr}).Pair(context.Background(), "AA:BB:CC:DD:EE:FF")
		if err == nil {
			t.Fatal("expected error")
		}
		if !strings.Contains(strings.ToLower(err.Error()), "pairing mode") {
			t.Fatalf("expected helpful error text, got %v", err)
		}
		if calls != 1 {
			t.Fatalf("trust should not run after pair failure, calls=%d", calls)
		}
	})
	t.Run("command error", func(t *testing.T) {
		fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
			return []byte("Device AA:BB:CC:DD:EE:FF not available"), errors.New("exit status 1")
		}}
		if err := (Bluetooth{Runner: fr}).Pair(context.Background(), "AA:BB:CC:DD:EE:FF"); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("trust failure", func(t *testing.T) {
		fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
			if args[0] == "pair" {
				return []byte("Pairing successful"), nil
			}
			return []byte("Failed to set trusted"), errors.New("exit status 1")
		}}
		err := (Bluetooth{Runner: fr}).Pair(context.Background(), "AA:BB:CC:DD:EE:FF")
		if err == nil || !strings.Contains(err.Error(), "trusting") {
			t.Fatalf("expected trust error, got %v", err)
		}
	})
	t.Run("invalid address", func(t *testing.T) {
		fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
			t.Fatal("runner should not be called")
			return nil, nil
		}}
		if err := (Bluetooth{Runner: fr}).Pair(context.Background(), "not-a-mac"); err == nil {
			t.Fatal("expected validation error")
		}
	})
}

func TestBluetoothConnectPANViaNMCli(t *testing.T) {
	const mac = "AA:BB:CC:DD:EE:FF"
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		key := name + " " + strings.Join(args, " ")
		switch key {
		case "bluetoothctl connect " + mac:
			return []byte("Connection successful"), nil
		case "nmcli -t -f NAME,TYPE,DEVICE,STATE connection show --active":
			return []byte("phone-hotspot:bluetooth:bnep0:activated\n"), nil
		case "nmcli -g IP4.GATEWAY device show bnep0":
			return []byte("192.168.44.1\n"), nil
		default:
			t.Fatalf("unexpected command: %s", key)
			return nil, nil
		}
	}}
	addr, msg, err := (Bluetooth{Runner: fr}).ConnectPAN(context.Background(), mac, 0)
	if err != nil {
		t.Fatalf("ConnectPAN error: %v", err)
	}
	if addr != "192.168.44.1:5555" {
		t.Fatalf("addr = %q", addr)
	}
	if !strings.Contains(msg, "bnep0") || !strings.Contains(msg, addr) {
		t.Fatalf("unexpected message %q", msg)
	}
	for _, call := range fr.calls {
		if call.name == "adb" {
			t.Fatal("ConnectPAN must not call adb")
		}
	}
}

func TestBluetoothConnectPANViaIPRoute(t *testing.T) {
	const mac = "AA:BB:CC:DD:EE:FF"
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		key := name + " " + strings.Join(args, " ")
		switch key {
		case "bluetoothctl connect " + mac:
			return []byte("Connection successful"), nil
		case "nmcli -t -f NAME,TYPE,DEVICE,STATE connection show --active":
			return nil, errors.New("nmcli unavailable")
		case "ip -4 route show default":
			return []byte("default via 10.0.0.1 dev wlan0 metric 600\n" +
				"default via 192.168.44.1 dev bnep0 proto dhcp metric 100\n"), nil
		default:
			t.Fatalf("unexpected command: %s", key)
			return nil, nil
		}
	}}
	addr, msg, err := (Bluetooth{Runner: fr}).ConnectPAN(context.Background(), mac, 5556)
	if err != nil {
		t.Fatalf("ConnectPAN error: %v", err)
	}
	if addr != "192.168.44.1:5556" {
		t.Fatalf("addr = %q", addr)
	}
	if !strings.Contains(msg, "192.168.44.1:5556") {
		t.Fatalf("unexpected message %q", msg)
	}
}

func TestBluetoothConnectPANPreferPANDeviceRoute(t *testing.T) {
	const mac = "AA:BB:CC:DD:EE:FF"
	fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
		key := name + " " + strings.Join(args, " ")
		switch key {
		case "bluetoothctl connect " + mac:
			return []byte("Connection successful"), nil
		case "nmcli -t -f NAME,TYPE,DEVICE,STATE connection show --active":
			return []byte("phone:bluetooth:bnep1:activated\n"), nil
		case "nmcli -g IP4.GATEWAY device show bnep1":
			return []byte("--\n"), nil
		case "ip -4 route show default":
			return []byte("default via 192.168.44.1 dev bnep0 proto dhcp\n" +
				"default via 192.168.55.1 dev bnep1 proto dhcp\n"), nil
		default:
			t.Fatalf("unexpected command: %s", key)
			return nil, nil
		}
	}}
	addr, _, err := (Bluetooth{Runner: fr}).ConnectPAN(context.Background(), mac, 0)
	if err != nil {
		t.Fatalf("ConnectPAN error: %v", err)
	}
	if addr != "192.168.55.1:5555" {
		t.Fatalf("addr = %q", addr)
	}
}

func TestBluetoothConnectPANFailures(t *testing.T) {
	const mac = "AA:BB:CC:DD:EE:FF"
	t.Run("invalid MAC and port", func(t *testing.T) {
		fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
			t.Fatal("runner should not be called")
			return nil, nil
		}}
		b := Bluetooth{Runner: fr}
		if _, _, err := b.ConnectPAN(context.Background(), "bad", 5555); err == nil {
			t.Fatal("expected invalid MAC error")
		}
		if _, _, err := b.ConnectPAN(context.Background(), mac, 70000); err == nil {
			t.Fatal("expected invalid port error")
		}
		if _, _, err := b.ConnectPAN(context.Background(), mac, -1); err == nil {
			t.Fatal("expected invalid port error")
		}
	})
	t.Run("connect command error", func(t *testing.T) {
		var calls int
		fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
			calls++
			return []byte("Device not available"), errors.New("exit status 1")
		}}
		addr, msg, err := (Bluetooth{Runner: fr}).ConnectPAN(context.Background(), mac, 5555)
		if err == nil || addr != "" || msg != "" {
			t.Fatalf("got addr=%q msg=%q err=%v", addr, msg, err)
		}
		if calls != 1 {
			t.Fatalf("should not inspect PAN after connect failure, calls=%d", calls)
		}
	})
	t.Run("connect output failure zero exit", func(t *testing.T) {
		fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
			return []byte("Failed to connect: org.bluez.Error.Failed"), nil
		}}
		if _, _, err := (Bluetooth{Runner: fr}).ConnectPAN(context.Background(), mac, 5555); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("no gateway", func(t *testing.T) {
		fr := &fakeRunner{run: func(name string, args []string) ([]byte, error) {
			key := name + " " + strings.Join(args, " ")
			switch key {
			case "bluetoothctl connect " + mac:
				return []byte("Connection successful"), nil
			case "nmcli -t -f NAME,TYPE,DEVICE,STATE connection show --active":
				return nil, nil
			case "ip -4 route show default":
				return []byte(""), nil
			}
			return nil, errors.New("unexpected")
		}}
		addr, msg, err := (Bluetooth{Runner: fr}).ConnectPAN(context.Background(), mac, 5555)
		if err == nil || addr != "" || msg != "" {
			t.Fatalf("got addr=%q msg=%q err=%v", addr, msg, err)
		}
		if !strings.Contains(err.Error(), "no gateway") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestParseGatewayOutput(t *testing.T) {
	if got := parseGatewayOutput("192.168.44.1\n"); got != "192.168.44.1" {
		t.Fatalf("got %q", got)
	}
	if got := parseGatewayOutput("IP4.GATEWAY:192.168.44.1\n"); got != "192.168.44.1" {
		t.Fatalf("got %q", got)
	}
	if got := parseGatewayOutput("--\n"); got != "" {
		t.Fatalf("got %q", got)
	}
	if got := parseGatewayOutput("not-an-ip\n"); got != "" {
		t.Fatalf("got %q", got)
	}
}
