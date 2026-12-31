package ios

import "testing"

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
