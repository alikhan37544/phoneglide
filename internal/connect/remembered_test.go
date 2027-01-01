package connect

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/alikhan37544/phoneglide/internal/fileutil"
)

func TestSavedDevicesRoundTripUpsertRemove(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "remembered_devices.json")
	s := SavedDevices{Path: path}

	if err := s.Upsert(SavedDevice{
		Driver:  "android",
		ID:      "android:192.168.1.8",
		Name:    "Pixel",
		Host:    "192.168.1.8",
		Address: "192.168.1.8:43965",
	}); err != nil {
		t.Fatalf("Upsert error: %v", err)
	}
	if err := s.Upsert(SavedDevice{
		Driver: "ios",
		ID:     "ios:00008110-001A2C3E4D50001E",
		Name:   "iPhone",
		Serial: "00008110-001A2C3E4D50001E",
		Host:   "192.168.1.9",
	}); err != nil {
		t.Fatalf("Upsert iOS error: %v", err)
	}
	// Update the existing Android record by ID.
	if err := s.Upsert(SavedDevice{
		Driver:  "android",
		ID:      "android:192.168.1.8",
		Name:    "Pixel 9",
		Host:    "192.168.1.8",
		Address: "192.168.1.8:5555",
	}); err != nil {
		t.Fatalf("Upsert update error: %v", err)
	}
	got := s.Load()
	if len(got) != 2 {
		t.Fatalf("Load() = %#v", got)
	}
	if got[0].Name != "Pixel 9" || got[0].Address != "192.168.1.8:5555" {
		t.Fatalf("updated Android record = %#v", got[0])
	}
	if got[1].Driver != "ios" || got[1].Serial == "" || got[1].Host != "192.168.1.9" {
		t.Fatalf("iOS record = %#v", got[1])
	}

	removed, err := s.Remove("", "", "192.168.1.8")
	if err != nil || !removed {
		t.Fatalf("Remove by host removed=%v err=%v", removed, err)
	}
	got = s.Load()
	if len(got) != 1 || got[0].Driver != "ios" {
		t.Fatalf("after Remove = %#v", got)
	}
	removed, err = s.Remove("ios:00008110-001A2C3E4D50001E", "", "")
	if err != nil || !removed {
		t.Fatalf("Remove iOS removed=%v err=%v", removed, err)
	}
	if got := s.Load(); len(got) != 0 {
		t.Fatalf("after removing all = %#v", got)
	}
}

func TestSavedDevicesCleanDuplicatesAndCorruptFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "remembered.json")
	if got := (SavedDevices{Path: path}).Load(); len(got) != 0 {
		t.Fatalf("missing file Load = %#v", got)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := (SavedDevices{Path: path}).Load(); len(got) != 0 {
		t.Fatalf("corrupt file Load = %#v", got)
	}
	if q, _ := filepath.Glob(path + ".corrupt-*"); len(q) != 1 {
		t.Fatalf("corrupt remembered file should be quarantined: %#v", q)
	}
	dirty := `[
		{"driver":"android","id":"android:10.0.0.5","address":"10.0.0.5:4000"},
		{"driver":"android","id":"android:10.0.0.5","name":"Phone","address":"10.0.0.5:4001"},
		{"driver":"","id":"ios:abc","name":"iPhone"}
	]`
	if err := os.WriteFile(path, []byte(dirty), 0o600); err != nil {
		t.Fatal(err)
	}
	got := (SavedDevices{Path: path}).Load()
	want := []SavedDevice{
		{Driver: "android", ID: "android:10.0.0.5", Name: "Phone", Host: "10.0.0.5", Address: "10.0.0.5:4001"},
		{Driver: "ios", ID: "ios:abc", Name: "iPhone"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Load dirty = %#v, want %#v", got, want)
	}
}

func TestSavedDevicesCorruptSalvagedAndQuarantined(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "remembered.json")
	original := `[{"driver":"android","id":"android:10.0.0.5","name":"Phone","host":"10.0.0.5","address":"10.0.0.5:5555"},{"driver":"android","id":"android:10.0.0.6","name":"Broken"`
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	s := SavedDevices{Path: path}
	got, err := s.LoadWithError()
	if err == nil || !fileutil.Recovered(err) {
		t.Fatalf("expected recovered corrupt error, got %v", err)
	}
	if len(got) != 1 || got[0].ID != "android:10.0.0.5" || got[0].Name != "Phone" {
		t.Fatalf("salvaged devices = %#v", got)
	}
	matches, _ := filepath.Glob(path + ".corrupt-*")
	if len(matches) != 1 {
		t.Fatalf("expected one quarantine file, got %#v", matches)
	}
	if data, err := os.ReadFile(matches[0]); err != nil || string(data) != original {
		t.Fatalf("quarantined content = %q err=%v", data, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("corrupt original should be moved: %v", err)
	}
}

func TestSavedDevicesUnreadableRefusesOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "remembered.json")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	s := SavedDevices{Path: path}
	if _, err := s.LoadWithError(); err == nil {
		t.Fatal("expected error for unreadable remembered path")
	}
	if err := s.Upsert(SavedDevice{Driver: "android", ID: "android:10.0.0.5", Host: "10.0.0.5"}); err == nil {
		t.Fatal("Upsert must refuse to overwrite an unreadable file")
	}
	if _, err := s.Remove("", "", "10.0.0.5"); err == nil {
		t.Fatal("Remove must refuse to overwrite an unreadable file")
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		t.Fatalf("unreadable path should be preserved: info=%v err=%v", info, err)
	}
}

func TestSavedDevicesRemoveMatchingScope(t *testing.T) {
	path := filepath.Join(t.TempDir(), "remembered.json")
	s := SavedDevices{Path: path}
	base := []SavedDevice{
		{Driver: "android", ID: "android:10.0.0.1", Name: "Android A", Host: "10.0.0.1", Address: "10.0.0.1:5555"},
		{Driver: "ios", ID: "ios:apple-1", Name: "iPhone", Serial: "apple-1", Host: "10.0.0.9", Address: "10.0.0.9:1234"},
		{Driver: "android", ID: "android:10.0.0.2", Name: "Android B", Host: "10.0.0.2", Address: "10.0.0.2:5555"},
	}
	ids := func(list []SavedDevice) map[string]bool {
		out := map[string]bool{}
		for _, d := range list {
			out[d.ID] = true
		}
		return out
	}

	// With an exact ID supplied, host/address fallback must not remove other
	// records that happen to share the address/host arguments.
	if err := s.Save(base); err != nil {
		t.Fatal(err)
	}
	removed, err := s.Remove("ios:apple-1", "10.0.0.1:5555", "10.0.0.1")
	if err != nil || !removed {
		t.Fatalf("Remove exact iOS id removed=%v err=%v", removed, err)
	}
	got := ids(s.Load())
	if got["ios:apple-1"] || !got["android:10.0.0.1"] || !got["android:10.0.0.2"] {
		t.Fatalf("unexpected records after exact ID removal: %#v", got)
	}

	// Without an ID, host/address fallback applies only to Android records.
	if err := s.Save(base); err != nil {
		t.Fatal(err)
	}
	if removed, err := s.Remove("", "", "10.0.0.9"); err != nil || removed {
		t.Fatalf("iOS host fallback must not remove iOS record: removed=%v err=%v", removed, err)
	}
	if removed, err := s.Remove("", "10.0.0.9:1234", "10.0.0.9"); err != nil || removed {
		t.Fatalf("iOS address fallback must not remove iOS record: removed=%v err=%v", removed, err)
	}
	if removed, err := s.Remove("", "10.0.0.2:5555", "10.0.0.2"); err != nil || !removed {
		t.Fatalf("Android address fallback removed=%v err=%v", removed, err)
	}
	got = ids(s.Load())
	if !got["ios:apple-1"] || !got["android:10.0.0.1"] || got["android:10.0.0.2"] {
		t.Fatalf("unexpected records after Android address removal: %#v", got)
	}
	if removed, err := s.Remove("", "", "10.0.0.1"); err != nil || !removed {
		t.Fatalf("Android host fallback removed=%v err=%v", removed, err)
	}
	got = ids(s.Load())
	if !got["ios:apple-1"] || len(got) != 1 {
		t.Fatalf("unexpected records after Android host removal: %#v", got)
	}
}

func TestSavedDevicesDuplicateMergeUsesFreshestLastSeen(t *testing.T) {
	older := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	orderings := []string{
		`[
			{"driver":"android","id":"android:10.0.0.5","name":"Old","host":"10.0.0.5","address":"10.0.0.5:4000","serial":"old","last_seen":"2026-01-01T00:00:00Z"},
			{"driver":"android","id":"android:10.0.0.5","name":"New","host":"10.0.0.5","last_seen":"2026-02-01T00:00:00Z"}
		]`,
		`[
			{"driver":"android","id":"android:10.0.0.5","name":"New","host":"10.0.0.5","last_seen":"2026-02-01T00:00:00Z"},
			{"driver":"android","id":"android:10.0.0.5","name":"Old","host":"10.0.0.5","address":"10.0.0.5:4000","serial":"old","last_seen":"2026-01-01T00:00:00Z"}
		]`,
	}
	for i, raw := range orderings {
		path := filepath.Join(t.TempDir(), "remembered.json")
		if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		got := (SavedDevices{Path: path}).Load()
		if len(got) != 1 {
			t.Fatalf("ordering %d: got %#v", i, got)
		}
		rec := got[0]
		if rec.Name != "New" {
			t.Fatalf("ordering %d: Name = %q want New (freshest)", i, rec.Name)
		}
		if !rec.LastSeen.Equal(newer) {
			t.Fatalf("ordering %d: LastSeen = %v want %v", i, rec.LastSeen, newer)
		}
		if rec.Address != "10.0.0.5:4000" || rec.Serial != "old" {
			t.Fatalf("ordering %d: older record should fill missing fields: %#v", i, rec)
		}
	}
	_ = older
}

func TestSavedDevicesUpsertRefreshesAndRespectsFreshest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "remembered.json")
	s := SavedDevices{Path: path}
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := s.Upsert(SavedDevice{Driver: "android", ID: "android:1.2.3.4", Name: "Fresh", Host: "1.2.3.4", Address: "1.2.3.4:5555", LastSeen: t0}); err != nil {
		t.Fatal(err)
	}
	// An older explicit observation must not overwrite fresher fields or move
	// LastSeen backwards.
	if err := s.Upsert(SavedDevice{Driver: "android", ID: "android:1.2.3.4", Name: "Old", Host: "1.2.3.4", LastSeen: t0.Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	got := s.Load()
	if len(got) != 1 || got[0].Name != "Fresh" || !got[0].LastSeen.Equal(t0) {
		t.Fatalf("older upsert changed fresher record: %#v", got)
	}
	// An observation without LastSeen refreshes it to now.
	before := time.Now().UTC().Add(-time.Second)
	if err := s.Upsert(SavedDevice{Driver: "android", ID: "android:1.2.3.4", Name: "Observed", Host: "1.2.3.4"}); err != nil {
		t.Fatal(err)
	}
	got = s.Load()
	if len(got) != 1 || got[0].Name != "Observed" || got[0].LastSeen.Before(before) {
		t.Fatalf("observation did not refresh LastSeen: %#v", got)
	}
	// New records without LastSeen also get a timestamp.
	if err := s.Upsert(SavedDevice{Driver: "ios", ID: "ios:new", Name: "New Phone"}); err != nil {
		t.Fatal(err)
	}
	got = s.Load()
	if len(got) != 2 || got[1].LastSeen.IsZero() {
		t.Fatalf("new upsert missing LastSeen: %#v", got)
	}
}
