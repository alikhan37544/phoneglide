// Package settings persists optional PhoneGlide feature switches.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Features controls which capabilities PhoneGlide advertises and starts.
// Everything defaults to enabled; users can turn individual features off.
type Features struct {
	Mirror         bool `json:"mirror"`
	Control        bool `json:"control"`
	MultiWindow    bool `json:"multi_window"`
	VirtualDisplay bool `json:"virtual_display"`
	Apps           bool `json:"apps"`
	Files          bool `json:"files"`
	Clipboard      bool `json:"clipboard"`
	Audio          bool `json:"audio"`
	Screenshots    bool `json:"screenshots"`
	Wireless       bool `json:"wireless"`
	Bluetooth      bool `json:"bluetooth"`
	IOSCoreDevice  bool `json:"ios_coredevice"`
	AirPlay        bool `json:"airplay"`
}

func DefaultFeatures() Features {
	return Features{
		Mirror: true, Control: true, MultiWindow: true, VirtualDisplay: true,
		Apps: true, Files: true, Clipboard: true, Audio: true, Screenshots: true,
		Wireless: true, Bluetooth: true, IOSCoreDevice: true, AirPlay: true,
	}
}

type Settings struct {
	Features Features `json:"features"`
	// IOSDecoder selects the iOS mirror pipeline: "native" (server-side
	// libav/VideoToolbox decode via serve-vnc, works in every browser),
	// "webcodecs" (pymobiledevice3 serve-web, needs browser HEVC WebCodecs),
	// or "auto" (webcodecs on macOS, native elsewhere).
	IOSDecoder string `json:"ios_decoder"`
	// MirrorQuality selects the mirroring quality/bandwidth profile:
	// "auto" (adaptive), "high_fps", "balanced", "sharp", or "data_saver".
	MirrorQuality string `json:"mirror_quality"`
}

func ValidIOSDecoder(value string) bool {
	return value == "native" || value == "webcodecs" || value == "auto"
}

func DefaultIOSDecoder() string { return "native" }

func ValidMirrorQuality(value string) bool {
	switch value {
	case "auto", "high_fps", "balanced", "sharp", "data_saver":
		return true
	}
	return false
}

func DefaultMirrorQuality() string { return "auto" }

var featureNames = map[string]func(*Features) *bool{
	"mirror":          func(f *Features) *bool { return &f.Mirror },
	"control":         func(f *Features) *bool { return &f.Control },
	"multi_window":    func(f *Features) *bool { return &f.MultiWindow },
	"virtual_display": func(f *Features) *bool { return &f.VirtualDisplay },
	"apps":            func(f *Features) *bool { return &f.Apps },
	"files":           func(f *Features) *bool { return &f.Files },
	"clipboard":       func(f *Features) *bool { return &f.Clipboard },
	"audio":           func(f *Features) *bool { return &f.Audio },
	"screenshots":     func(f *Features) *bool { return &f.Screenshots },
	"wireless":        func(f *Features) *bool { return &f.Wireless },
	"bluetooth":       func(f *Features) *bool { return &f.Bluetooth },
	"ios_coredevice":  func(f *Features) *bool { return &f.IOSCoreDevice },
	"airplay":         func(f *Features) *bool { return &f.AirPlay },
}

func FeatureNames() []string {
	names := make([]string, 0, len(featureNames))
	for name := range featureNames {
		names = append(names, name)
	}
	return names
}

type Store struct {
	path string
	mu   sync.Mutex
	cur  Settings
}

func NewStore(path string) *Store {
	s := &Store{path: path, cur: Settings{Features: DefaultFeatures(), IOSDecoder: DefaultIOSDecoder(), MirrorQuality: DefaultMirrorQuality()}}
	s.load()
	return s
}

func (s *Store) load() {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	loaded := Settings{Features: DefaultFeatures(), IOSDecoder: DefaultIOSDecoder(), MirrorQuality: DefaultMirrorQuality()}
	if err := json.Unmarshal(data, &loaded); err != nil {
		return
	}
	// Preserve defaults for fields missing from a hand-edited file: unmarshal
	// into the defaults first, then merge only keys that were present.
	var raw struct {
		Features      map[string]json.RawMessage `json:"features"`
		IOSDecoder    *string                    `json:"ios_decoder"`
		MirrorQuality *string                    `json:"mirror_quality"`
	}
	if err := json.Unmarshal(data, &raw); err == nil {
		features := DefaultFeatures()
		if raw.Features != nil {
			for name, value := range raw.Features {
				fn, ok := featureNames[strings.ToLower(name)]
				if !ok {
					continue
				}
				var b bool
				if err := json.Unmarshal(value, &b); err == nil {
					*fn(&features) = b
				}
			}
		}
		loaded.Features = features
		if raw.IOSDecoder != nil && ValidIOSDecoder(strings.ToLower(strings.TrimSpace(*raw.IOSDecoder))) {
			loaded.IOSDecoder = strings.ToLower(strings.TrimSpace(*raw.IOSDecoder))
		} else {
			loaded.IOSDecoder = DefaultIOSDecoder()
		}
		if raw.MirrorQuality != nil && ValidMirrorQuality(strings.ToLower(strings.TrimSpace(*raw.MirrorQuality))) {
			loaded.MirrorQuality = strings.ToLower(strings.TrimSpace(*raw.MirrorQuality))
		} else {
			loaded.MirrorQuality = DefaultMirrorQuality()
		}
	}
	s.cur = loaded
}

func (s *Store) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cur
}

// Update applies a partial feature map. Unknown names are rejected so typos
// do not silently do nothing.
func (s *Store) Update(updates map[string]bool) (Settings, error) {
	return s.UpdateOptions(updates, nil)
}

// UpdateOptions applies feature changes and an optional iOS decoder selection.
func (s *Store) UpdateOptions(updates map[string]bool, iosDecoder *string) (Settings, error) {
	return s.UpdateAll(updates, iosDecoder, nil)
}

// UpdateAll applies feature changes plus optional decoder and mirror-quality
// selections. Nil pointers leave the corresponding setting unchanged.
func (s *Store) UpdateAll(updates map[string]bool, iosDecoder, mirrorQuality *string) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.cur
	for name, value := range updates {
		fn, ok := featureNames[strings.ToLower(strings.TrimSpace(name))]
		if !ok {
			return s.cur, fmt.Errorf("unknown feature %q", name)
		}
		*fn(&next.Features) = value
	}
	if iosDecoder != nil {
		value := strings.ToLower(strings.TrimSpace(*iosDecoder))
		if !ValidIOSDecoder(value) {
			return s.cur, fmt.Errorf("invalid ios_decoder %q (expected native, webcodecs, or auto)", *iosDecoder)
		}
		next.IOSDecoder = value
	}
	if mirrorQuality != nil {
		value := strings.ToLower(strings.TrimSpace(*mirrorQuality))
		if !ValidMirrorQuality(value) {
			return s.cur, fmt.Errorf("invalid mirror_quality %q (expected auto, high_fps, balanced, sharp, or data_saver)", *mirrorQuality)
		}
		next.MirrorQuality = value
	}
	if err := s.saveLocked(next); err != nil {
		return s.cur, err
	}
	s.cur = next
	return s.cur, nil
}

func (s *Store) saveLocked(value Settings) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return errors.New("cannot encode settings")
	}
	dir := filepath.Dir(s.path)
	tmp, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return errors.New("cannot write settings")
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = tmp.Close(); _ = os.Remove(tmpName) }
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return errors.New("cannot secure settings")
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		cleanup()
		return errors.New("cannot write settings")
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return errors.New("cannot write settings")
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return errors.New("cannot write settings")
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		_ = os.Remove(tmpName)
		return errors.New("cannot save settings")
	}
	_ = os.Chmod(s.path, 0o600)
	return nil
}
