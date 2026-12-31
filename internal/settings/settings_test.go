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
	if s.Get().IOSDecoder != "native" {
		t.Fatalf("default ios decoder = %q, want native", s.Get().IOSDecoder)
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

func TestIOSDecoderPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := NewStore(path)
	decoder := "webcodecs"
	next, err := s.UpdateOptions(map[string]bool{"mirror": true}, &decoder)
	if err != nil {
		t.Fatal(err)
	}
	if next.IOSDecoder != "webcodecs" {
		t.Fatalf("decoder = %q, want webcodecs", next.IOSDecoder)
	}
	if reloaded := NewStore(path).Get().IOSDecoder; reloaded != "webcodecs" {
		t.Fatalf("reloaded decoder = %q, want webcodecs", reloaded)
	}
	bad := "hardware-magic"
	if _, err := s.UpdateOptions(nil, &bad); err == nil {
		t.Fatal("expected invalid decoder error")
	}
	if s.Get().IOSDecoder != "webcodecs" {
		t.Fatal("invalid update should not change state")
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

func TestMirrorQualityPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := NewStore(path)
	if s.Get().MirrorQuality != "auto" {
		t.Fatalf("default mirror quality = %q, want auto", s.Get().MirrorQuality)
	}
	q := "data_saver"
	next, err := s.UpdateAll(nil, nil, &q)
	if err != nil {
		t.Fatal(err)
	}
	if next.MirrorQuality != "data_saver" {
		t.Fatalf("mirror quality = %q", next.MirrorQuality)
	}
	if reloaded := NewStore(path).Get().MirrorQuality; reloaded != "data_saver" {
		t.Fatalf("reloaded mirror quality = %q", reloaded)
	}
	bad := "potato"
	if _, err := s.UpdateAll(nil, nil, &bad); err == nil {
		t.Fatal("expected invalid mirror quality error")
	}
	if s.Get().MirrorQuality != "data_saver" {
		t.Fatal("invalid update must not change state")
	}
}
