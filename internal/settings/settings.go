// Package settings persists optional PhoneGlide feature switches.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"

	"github.com/alikhan37544/phoneglide/internal/fileutil"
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

func defaultSettings() Settings {
	return Settings{Features: DefaultFeatures(), IOSDecoder: DefaultIOSDecoder(), MirrorQuality: DefaultMirrorQuality()}
}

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

	loadErr error
	blocked bool
}

func NewStore(path string) *Store {
	s := &Store{path: path, cur: defaultSettings()}
	s.load()
	return s
}

// LoadError returns the error encountered while loading the settings file, if
// any. A successful quarantine still reports an error here even though fresh
// settings may subsequently be saved.
func (s *Store) LoadError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadErr
}

// Err is an alias for LoadError.
func (s *Store) Err() error { return s.LoadError() }

func (s *Store) load() {
	defaults := defaultSettings()
	s.cur = defaults
	data, found, err := fileutil.ReadFile(s.path)
	if err != nil {
		loadErr := fmt.Errorf("read settings %s: %w", s.path, err)
		log.Printf("phoneglide: %v", loadErr)
		s.loadErr = loadErr
		// Unreadable file: do not treat as empty and do not overwrite it.
		s.blocked = true
		return
	}
	if !found {
		return
	}
	loaded, parseErr := decodeSettings(data)
	if parseErr != nil {
		loadErr := fileutil.NewCorruptError(s.path, fmt.Errorf("decode settings: %w", parseErr))
		log.Printf("phoneglide: %v", loadErr)
		s.loadErr = loadErr
		if !fileutil.Recovered(loadErr) {
			s.blocked = true
		}
		// Keep defaults; the corrupt original is preserved (quarantined) or
		// left untouched and updates are refused.
		return
	}
	s.cur = loaded
}

// decodeSettings parses a settings object leniently: syntax errors (including
// truncated files) are returned as errors, while individual fields with
// unexpected types are ignored so good fields are preserved and missing or
// bad fields keep their defaults.
func decodeSettings(data []byte) (Settings, error) {
	out := defaultSettings()
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return out, errors.New("empty settings file")
	}
	if trimmed[0] != '{' {
		return out, errors.New("expected JSON object")
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return out, err
	}
	if featRaw, ok := raw["features"]; ok {
		var featMap map[string]json.RawMessage
		if err := json.Unmarshal(featRaw, &featMap); err == nil {
			for name, value := range featMap {
				fn, ok := featureNames[strings.ToLower(name)]
				if !ok {
					continue
				}
				var b bool
				if err := json.Unmarshal(value, &b); err == nil {
					*fn(&out.Features) = b
				}
			}
		}
	}
	if rawVal, ok := raw["ios_decoder"]; ok {
		var value string
		if err := json.Unmarshal(rawVal, &value); err == nil {
			value = strings.ToLower(strings.TrimSpace(value))
			if ValidIOSDecoder(value) {
				out.IOSDecoder = value
			}
		}
	}
	if rawVal, ok := raw["mirror_quality"]; ok {
		var value string
		if err := json.Unmarshal(rawVal, &value); err == nil {
			value = strings.ToLower(strings.TrimSpace(value))
			if ValidMirrorQuality(value) {
				out.MirrorQuality = value
			}
		}
	}
	return out, nil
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
	if s.blocked {
		if s.loadErr != nil {
			return s.cur, fmt.Errorf("settings unavailable: %w", s.loadErr)
		}
		return s.cur, errors.New("settings file is unreadable; refusing to overwrite")
	}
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
	data = append(data, '\n')
	if existing, found, err := fileutil.ReadFile(s.path); err != nil {
		return fmt.Errorf("cannot overwrite unreadable settings %s: %w", s.path, err)
	} else if found {
		if _, perr := decodeSettings(existing); perr != nil {
			cerr := fileutil.NewCorruptError(s.path, fmt.Errorf("decode settings: %w", perr))
			log.Printf("phoneglide: %v", cerr)
			if !fileutil.Recovered(cerr) {
				return cerr
			}
		}
	}
	if err := fileutil.WriteAtomic(s.path, data, 0o600); err != nil {
		return fmt.Errorf("cannot save settings: %w", err)
	}
	return nil
}
