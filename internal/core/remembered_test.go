package core

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/alikhan37544/phoneglide/internal/android"
	"github.com/alikhan37544/phoneglide/internal/connect"
	"github.com/alikhan37544/phoneglide/internal/ios"
	"github.com/alikhan37544/phoneglide/internal/settings"
)

func testCoreWithStores(t *testing.T, dir string, runner connect.Runner) *Core {
	t.Helper()
	if runner == nil {
		runner = &fakeConnectRunner{}
	}
	return &Core{
		android:     android.New("", ""),
		ios:         ios.New("", "", "", ""),
		androidConn: connect.Android{ADB: "adb", Runner: runner},
		saved:       connect.SavedEndpoints{Path: filepath.Join(dir, "endpoints.json")},
		remembered:  connect.SavedDevices{Path: filepath.Join(dir, "remembered_devices.json")},
		settings:    settings.NewStore(filepath.Join(dir, "settings.json")),
		sessions:    map[string]*sessionEntry{},
		launching:   map[string]bool{},
	}
}

func TestRememberedDevicesPersistAcrossReloadAndForget(t *testing.T) {
	dir := t.TempDir()
	c := testCoreWithStores(t, dir, nil)
	c.rememberAndroid("192.168.1.50:45678", "192.168.1.50", "Pixel")
	c.rememberIOS("00008110-001A2C3E4D50001E", "iPhone", "192.168.1.51:49152")

	reloaded := testCoreWithStores(t, dir, nil)
	list := reloaded.rememberedDevices()
	if len(list) != 2 {
		t.Fatalf("remembered after reload = %#v, want 2", list)
	}
	var androidRec, iosRec bool
	for _, rec := range list {
		if rec.ID == "android:192.168.1.50" && rec.Name == "Pixel" && rec.Address == "192.168.1.50:45678" {
			androidRec = true
		}
		if rec.ID == "ios:00008110-001A2C3E4D50001E" && rec.Name == "iPhone" {
			iosRec = true
		}
	}
	if !androidRec || !iosRec {
		t.Fatalf("unexpected remembered records: %#v", list)
	}

	// Forget the Android device and make sure it is gone from both stores.
	_ = reloaded.addSaved("192.168.1.50:45678")
	if err := reloaded.ForgetRemembered(context.Background(), "android:192.168.1.50", ""); err != nil {
		t.Fatalf("ForgetRemembered error: %v", err)
	}
	again := testCoreWithStores(t, dir, nil)
	list = again.rememberedDevices()
	if len(list) != 1 || list[0].Driver != "ios" {
		t.Fatalf("remembered after forget = %#v, want only iOS", list)
	}
	if got := again.savedList(); len(got) != 0 {
		t.Fatalf("legacy saved after forget = %#v, want empty", got)
	}
}

func TestReconnectSavedResolvesHostOnlyRememberedDeviceViaMDNS(t *testing.T) {
	dir := t.TempDir()
	c := testCoreWithStores(t, dir, &fakeConnectRunner{mdns: "List of discovered mdns services\nadb-phone-abc _adb-tls-connect._tcp 192.168.1.50:45678\n"})
	c.rememberAndroid("", "192.168.1.50", "Pixel")
	c.ReconnectSaved(context.Background())

	got := c.rememberedDevices()
	if len(got) != 1 || got[0].Address != "192.168.1.50:45678" {
		t.Fatalf("remembered after reconnect = %#v, want resolved address", got)
	}
	if saved := c.savedList(); len(saved) != 1 || saved[0] != "192.168.1.50:45678" {
		t.Fatalf("saved endpoints after reconnect = %#v", saved)
	}
}
