package android

import (
	"reflect"
	"testing"
)

func TestParseDevices(t *testing.T) {
	out := `* daemon not running; starting now at tcp:5037
* daemon started successfully
List of devices attached
192.168.1.8:43965      device product:V2561i model:V2561 device:V2561 transport_id:1
R58M12345              unauthorized usb:1-2 transport_id:2
emulator-5554          offline transport_id:3

`
	got := ParseDevices(out)
	if len(got) != 3 {
		t.Fatalf("got %d devices, want 3", len(got))
	}
	if got[0].Serial != "192.168.1.8:43965" || got[0].State != "device" || got[0].Model != "V2561" || got[0].Transport != "wifi" {
		t.Fatalf("unexpected wifi device: %+v", got[0])
	}
	if got[1].Transport != "usb" || got[1].State != "unauthorized" {
		t.Fatalf("unexpected usb device: %+v", got[1])
	}
	if got[2].Serial != "emulator-5554" || got[2].State != "offline" {
		t.Fatalf("unexpected offline device: %+v", got[2])
	}
}

func TestParseMetaOutput(t *testing.T) {
	out := "Ali's Phone\nV2561\n17\n37\nvivo\n  level: 84\n  scale: 100\n"
	m := ParseMetaOutput(out)
	if m.name != "Ali's Phone" || m.model != "V2561" || m.osName != "17" || m.sdk != 37 || m.manufact != "vivo" || m.battery != 84 {
		t.Fatalf("unexpected meta: %+v", m)
	}
	m = ParseMetaOutput("null\nV2561\n17\n37\nvivo\n")
	if m.name != "" || m.battery != -1 {
		t.Fatalf("expected null name and unknown battery: %+v", m)
	}
}

func TestParsePackages(t *testing.T) {
	out := "Error: Shell does not have permission to access user 11\npackage:com.zeta\npackage:com.alpha\npackage:com.alpha\n"
	got := ParsePackages(out)
	want := []string{"com.alpha", "com.zeta"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestNormalizeSharedPath(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", "/sdcard", false},
		{"/sdcard", "/sdcard", false},
		{"/sdcard/Download/../DCIM/", "/sdcard/DCIM", false},
		{"/storage/emulated/0/Pictures/a.jpg", "/sdcard/Pictures/a.jpg", false},
		{"/sdcard/../etc/passwd", "/etc/passwd", true},
		{"/data/local/tmp/x", "/data/local/tmp/x", true},
		{"relative/path", "relative/path", true},
		{"/sdcard/a\nb", "/sdcard/a\nb", true},
	}
	for _, tc := range cases {
		got, err := NormalizeSharedPath(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("NormalizeSharedPath(%q) error = %v, wantErr %v", tc.in, err, tc.wantErr)
			continue
		}
		if !tc.wantErr && got != tc.want {
			t.Errorf("NormalizeSharedPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseLS(t *testing.T) {
	out := `total 12
drwxrws---  4 u0_a0 media_rw 3452 2026-12-25 09:23 Download
-rw-rw----  1 u0_a0 media_rw 21902 2026-12-30 20:42 my photo.jpg
-rw-rw----  1 u0_a0 media_rw 396 2026-11-19 10:05 .hidden
lrw-r--r--  1 root root 21 2009-01-01 05:30 link -> /storage/self/primary
`
	entries := ParseLS(out, "/sdcard")
	if len(entries) != 4 {
		t.Fatalf("got %d entries: %+v", len(entries), entries)
	}
	foundHidden := false
	for _, e := range entries {
		if e.Name == ".hidden" {
			foundHidden = true
		}
	}
	if !foundHidden {
		t.Fatalf("hidden entry should be listed: %+v", entries)
	}
	if entries[0].Name != "Download" || !entries[0].IsDir || entries[0].Path != "/sdcard/Download" {
		t.Fatalf("dir not sorted first: %+v", entries[0])
	}
	foundPhoto := false
	for _, e := range entries {
		if e.Name == "my photo.jpg" && e.Size == 21902 && !e.IsDir {
			foundPhoto = true
		}
		if e.Name == "link -> /storage/self/primary" {
			t.Fatalf("symlink target should be stripped: %+v", e)
		}
	}
	if !foundPhoto {
		t.Fatalf("missing photo entry: %+v", entries)
	}
}
