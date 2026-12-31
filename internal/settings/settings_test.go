package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultsAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := NewStore(path)
	got := s.Get().Features
	if !got.Mirror || !got.Control || !got.MultiWindow || !got.IOSCoreDevice || !got.AirPlay {
		t.Fatalf("expected all features enabled by default: %+v", got)
	}
	next, err := s.Update(map[string]bool{"control": false, "multi_window": false, "ios_coredevice": false})
	if err != nil {
		t.Fatal(err)
	}
	if next.Features.Control || next.Features.MultiWindow || next.Features.IOSCoreDevice {
		t.Fatalf("updates not applied: %+v", next.Features)
	}
	if !next.Features.Mirror {
		t.Fatal("unrelated feature was changed")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("settings file mode = %v, want 0600", info.Mode().Perm())
	}
	reloaded := NewStore(path).Get().Features
	if reloaded.Control || reloaded.MultiWindow || reloaded.IOSCoreDevice || !reloaded.Mirror {
		t.Fatalf("reload mismatch: %+v", reloaded)
	}
}

func TestUnknownFeatureRejected(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "settings.json"))
	if _, err := s.Update(map[string]bool{"not_a_feature": true}); err == nil {
		t.Fatal("expected error for unknown feature")
	}
	if !s.Get().Features.Mirror {
		t.Fatal("state should be unchanged on error")
	}
}

func TestPartialFilePreservesDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"features":{"control":false}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := NewStore(path).Get().Features
	if got.Control {
		t.Fatal("control should be false from file")
	}
	if !got.Mirror || !got.Files || !got.AirPlay {
		t.Fatalf("missing keys should keep defaults: %+v", got)
	}
}
