package ios

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeRunner struct {
	calls []string
	run   func(name string, args ...string) ([]byte, error)
}

func (f *fakeRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	if f.run != nil {
		return f.run(name, args...)
	}
	return nil, nil
}

func TestDiscoverPyMobileSkipsSlowProbeWithoutUSBDevices(t *testing.T) {
	r := &fakeRunner{run: func(name string, args ...string) ([]byte, error) {
		if strings.HasSuffix(name, "idevice_id") {
			return []byte("ERROR: Unable to retrieve device list!\n"), errors.New("exit status 255")
		}
		t.Fatalf("unexpected slow probe: %s %v", name, args)
		return nil, nil
	}}
	d := New("idevice_id", "", "pymobiledevice3", "")
	d.Runner = r
	infos, err := d.discoverPyMobile(context.Background())
	if err != nil || len(infos) != 0 {
		t.Fatalf("discoverPyMobile = %v, %v; want empty nil", infos, err)
	}
	if len(r.calls) != 1 {
		t.Fatalf("calls = %v, want only fast probe", r.calls)
	}
}

func TestParseVersionSupport(t *testing.T) {
	cases := []struct {
		v     string
		major int
		mir   bool
	}{
		{"27.3.1", 27, true},
		{"27", 27, true},
		{"28.0", 28, true},
		{"18.7", 18, false},
		{"26.9", 26, false},
		{"", 0, false},
	}
	for _, tc := range cases {
		major, _ := ParseVersion(tc.v)
		if major != tc.major {
			t.Errorf("ParseVersion(%q) = %d, want %d", tc.v, major, tc.major)
		}
		if SupportsCoreDeviceMirror(tc.v) != tc.mir {
			t.Errorf("SupportsCoreDeviceMirror(%q) != %v", tc.v, tc.mir)
		}
	}
}

func TestParsePyMobileList(t *testing.T) {
	out := `[{"BuildVersion":"24C101","ConnectionType":"USB","DeviceClass":"iPhone","DeviceName":"Ali's iPhone","Identifier":"00008101-001325282E50001E","ProductType":"iPhone13,1","ProductVersion":"27.3.1","UniqueDeviceID":"00008101-001325282E50001E"}]`
	infos := ParsePyMobileList(out)
	if len(infos) != 1 {
		t.Fatalf("got %d infos", len(infos))
	}
	got := infos[0]
	if got.UDID != "00008101-001325282E50001E" || got.Name != "Ali's iPhone" || got.Version != "27.3.1" || got.Product != "iPhone13,1" || got.Connection != "USB" {
		t.Fatalf("unexpected info: %+v", got)
	}
	if len(ParsePyMobileList("not json")) != 0 {
		t.Fatal("expected nil for invalid JSON")
	}
	if wrapped := ParsePyMobileList(`{"devices":[{"Identifier":"x"}]}`); len(wrapped) != 1 || wrapped[0].UDID != "x" {
		t.Fatalf("unexpected wrapped parse: %+v", wrapped)
	}
}

func TestParseAppsJSON(t *testing.T) {
	out := `[
		{"bundleIdentifier":"com.apple.Preferences","displayName":"Settings","applicationType":"System"},
		{"bundleIdentifier":{"_0":"com.example.app"},"displayName":"Example","applicationType":"User"},
		{"bundleIdentifier":"com.example.app","displayName":"Duplicate"},
		{"CFBundleIdentifier":"com.example.other","CFBundleDisplayName":"Other"}
	]`
	apps := ParseAppsJSON(out)
	if len(apps) != 3 {
		t.Fatalf("got %d apps: %+v", len(apps), apps)
	}
	if apps[0].Package != "com.example.app" || apps[0].Label != "Example" || apps[0].System {
		t.Fatalf("user app should sort first: %+v", apps[0])
	}
	foundSettings := false
	for _, app := range apps {
		if app.Package == "com.apple.Preferences" && app.Label == "Settings" && app.System {
			foundSettings = true
		}
	}
	if !foundSettings {
		t.Fatalf("missing system app: %+v", apps)
	}
	ndjson := "{\"bundleIdentifier\":\"com.a.b\",\"name\":\"B\"}\n{\"bundleIdentifier\":\"com.c.d\",\"name\":\"D\"}\n"
	if got := ParseAppsJSON(ndjson); len(got) != 2 {
		t.Fatalf("ndjson parse got %+v", got)
	}
}

func TestTransportFromConnection(t *testing.T) {
	for in, want := range map[string]string{"USB": "usb", "Network": "wifi", "wifi": "wifi", "": "usb", "other": "usb"} {
		if got := transportFromConnection(in); got != want {
			t.Errorf("transportFromConnection(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseRemoteBrowse(t *testing.T) {
	out := `{"usb":[],"wifi":[{"address":"fe80::421:4e:bddb:3b6e%wlo1","port":49152,"identifier":"B7C9EB80-6FE7-4FF9-89AB-5154E2E4B1DA"},{"address":"192.168.1.34","port":49152,"identifier":"B7C9EB80-6FE7-4FF9-89AB-5154E2E4B1DA"}]}`
	got := ParseRemoteBrowse(out)
	if len(got) != 1 || got[0].Identifier != "B7C9EB80-6FE7-4FF9-89AB-5154E2E4B1DA" || got[0].Port != 49152 || got[0].Address != "192.168.1.34" {
		t.Fatalf("unexpected browse parse: %+v", got)
	}
	if got := ParseRemoteBrowse("not json"); got != nil {
		t.Fatalf("expected nil for invalid JSON: %+v", got)
	}
}

func TestParsePlistStrings(t *testing.T) {
	data := []byte(`<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>peer_name</key><string>Ali’s iPhone</string><key>peer_model</key><string>iPhone13,1</string></dict></plist>`)
	got := parsePlistStrings(data)
	if got["peer_name"] != "Ali’s iPhone" || got["peer_model"] != "iPhone13,1" {
		t.Fatalf("unexpected plist parse: %+v", got)
	}
}

func TestWirelessDeviceArgs(t *testing.T) {
	d := New("", "", "/bin/true", "")
	if got := d.deviceArgs("usb-udid"); len(got) != 2 || got[0] != "--udid" {
		t.Fatalf("usb args = %v", got)
	}
	d.wirelessAddr["rp-id"] = "192.168.1.34:49152"
	got := d.deviceArgs("rp-id")
	want := []string{"--remotepairing-host", "192.168.1.34:49152", "--udid", "rp-id"}
	if len(got) != len(want) {
		t.Fatalf("wireless args = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("wireless args = %v, want %v", got, want)
		}
	}
}

func TestParseRemoteBrowseNativeDevices(t *testing.T) {
	kvs := "62706c6973743030d10102544e554c4cd4030405060708090a5a4465766963654e616d655b50726f64756374547970655e50726f6475637456657273696f6e5e556e6971756544657669636549446c0041006c0069201900730020006900500068006f006e00655a6950686f6e6531332c315632372e332e315f101930303030383130312d30303133323532383245353030303145080b101924303f4e6772790000000000000101000000000000000b00000000000000000000000000000095"
	out := `[{"authState":{"rawCase":"unauthenticated"},"connectionState":{"rawCase":"available","value":true},"deviceKVSData":{"$hex":"` + kvs + `"},"endpoint":"<endpoint>","model":"iPhone13,1","name":"Ali’s iPhone","udid":"00008101-001325282E50001E"}]`
	got := ParseRemoteBrowse(out)
	if len(got) != 1 {
		t.Fatalf("got %d native entries", len(got))
	}
	w := got[0]
	if w.Identifier != "00008101-001325282E50001E" || w.Name != "Ali’s iPhone" || w.Model != "iPhone13,1" || w.Version != "27.3.1" {
		t.Fatalf("unexpected native entry: %+v", w)
	}
	if w.Address != "" {
		t.Fatalf("native entry should not invent an address: %+v", w)
	}
}

func TestParseRemotePairingHosts(t *testing.T) {
	out := `[{"hostname":"fe80::1%lo0","port":49152},{"hostname":"fe80::70bc:ebff:fe81:35a8%anri0","port":49152},{"hostname":"2401:db00::1","port":49152},{"hostname":"192.168.1.14","port":49152}]`
	got := ParseRemotePairingHosts(out)
	if len(got) != 3 {
		t.Fatalf("got %v", got)
	}
	if got[0] != "192.168.1.14:49152" || got[1] != "[2401:db00::1]:49152" {
		t.Fatalf("unexpected ranking: %v", got)
	}
	if ParseRemotePairingHosts("not json") != nil {
		t.Fatal("expected nil for invalid JSON")
	}
}

func TestParseRemoteBrowseNativeArrayAndVersionSuffix(t *testing.T) {
	out := `[{"identifier":"RP-1","address":"192.168.1.34","port":49152,"deviceInfo":{"DeviceName":"iPhone"}}]`
	got := ParseRemoteBrowse(out)
	if len(got) != 1 || got[0].Identifier != "RP-1" || got[0].Address != "192.168.1.34" || got[0].Port != 49152 {
		t.Fatalf("native browse parse = %+v", got)
	}
	if major, _ := ParseVersion("27+"); major != 27 {
		t.Fatalf("ParseVersion(27+) = %d, want 27", major)
	}
}
