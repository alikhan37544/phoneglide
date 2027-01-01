package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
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
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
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

func TestCorruptSettingsQuarantinedAndPreserved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	original := []byte(`{"features":{"control":false}`)
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewStore(path)
	if s.LoadError() == nil {
		t.Fatal("expected load error for corrupt settings")
	}
	got := s.Get()
	if !got.Features.Mirror || !got.Features.Control {
		t.Fatalf("corrupt settings should fall back to defaults: %+v", got.Features)
	}
	matches, err := filepath.Glob(path + ".corrupt-*")
	if err != nil || len(matches) != 1 {
		t.Fatalf("quarantine files = %#v err=%v", matches, err)
	}
	data, err := os.ReadFile(matches[0])
	if err != nil || string(data) != string(original) {
		t.Fatalf("quarantined content = %q err=%v", data, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("corrupt file should have been moved to quarantine: %v", err)
	}
	// After successful quarantine a fresh settings file can be saved while the
	// corrupt original remains preserved.
	if _, err := s.Update(map[string]bool{"control": false}); err != nil {
		t.Fatalf("Update after quarantine: %v", err)
	}
	if reloaded := NewStore(path).Get().Features; reloaded.Control {
		t.Fatal("fresh settings were not persisted")
	}
	if _, err := os.Stat(matches[0]); err != nil {
		t.Fatalf("quarantine copy disappeared: %v", err)
	}
}

func TestInvalidFieldTypesKeepGoodFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	raw := `{"features":{"control":false,"mirror":"yes"},"ios_decoder":"webcodecs","mirror_quality":42}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewStore(path)
	if s.LoadError() != nil {
		t.Fatalf("valid JSON with bad field types should not be treated as corrupt: %v", s.LoadError())
	}
	got := s.Get()
	if got.Features.Control {
		t.Fatal("control should be false from file")
	}
	if !got.Features.Mirror {
		t.Fatal("badly typed mirror should keep its default")
	}
	if got.IOSDecoder != "webcodecs" {
		t.Fatalf("ios_decoder = %q want webcodecs", got.IOSDecoder)
	}
	if got.MirrorQuality != "auto" {
		t.Fatalf("mirror_quality = %q want default auto", got.MirrorQuality)
	}
}

func TestUnreadableSettingsRefusesOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	s := NewStore(path)
	if s.LoadError() == nil {
		t.Fatal("expected load error for unreadable settings path")
	}
	if _, err := s.Update(map[string]bool{"control": false}); err == nil {
		t.Fatal("expected Update to refuse overwriting unreadable settings")
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		t.Fatalf("unreadable path should be preserved: info=%v err=%v", info, err)
	}
}

func TestMissingSettingsHasNoError(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "missing-settings.json"))
	if s.LoadError() != nil {
		t.Fatalf("missing settings should not report an error: %v", s.LoadError())
	}
	if !strings.Contains(strings.ToLower(s.Get().IOSDecoder), "native") {
		t.Fatalf("default decoder = %q", s.Get().IOSDecoder)
	}
}
