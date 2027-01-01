package connect

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"time"

	"github.com/alikhan37544/phoneglide/internal/fileutil"
)

func savedEndpointHost(ep string) string {
	ep = strings.TrimSpace(ep)
	if ep == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(ep); err == nil {
		return strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]"))
	}
	return strings.ToLower(strings.Trim(ep, "[]"))
}

// SavedDevice is a lightweight, non-secret record of a device the user paired
// or connected. It lets PhoneGlide remember both Android wireless endpoints
// and iPhone RemotePairing devices across restarts without storing pairing
// keys. Private pairing material remains in adb/usbmuxd/pymobiledevice3.
type SavedDevice struct {
	Driver   string    `json:"driver"` // android | ios
	ID       string    `json:"id"`
	Name     string    `json:"name,omitempty"`
	Serial   string    `json:"serial,omitempty"`
	Host     string    `json:"host,omitempty"`
	Address  string    `json:"address,omitempty"` // android host:port
	LastSeen time.Time `json:"last_seen,omitempty"`
}

// SavedDevices persists remembered devices as a JSON array at Path.
type SavedDevices struct {
	Path string
}

// Load returns remembered devices. A missing file yields an empty slice. A
// corrupt file is quarantined to *.corrupt-<timestamp> and the error is logged;
// callers that need the error should use LoadWithError.
func (s SavedDevices) Load() []SavedDevice {
	list, _ := s.LoadWithError()
	return list
}

// LoadWithError is like Load but reports unreadable or corrupt files. When a
// corrupt file is successfully quarantined, the returned error is a
// *fileutil.CorruptError (see fileutil.Recovered) and any complete device
// records salvaged from the file are returned alongside it.
func (s SavedDevices) LoadWithError() ([]SavedDevice, error) {
	if s.Path == "" {
		return nil, nil
	}
	data, found, rerr := fileutil.ReadFile(s.Path)
	if rerr != nil {
		err := fmt.Errorf("read remembered devices %s: %w", s.Path, rerr)
		log.Printf("phoneglide: %v", err)
		return nil, err
	}
	if !found {
		return nil, nil
	}
	list, perr := decodeSavedDevices(data)
	if perr != nil {
		err := fileutil.NewCorruptError(s.Path, fmt.Errorf("decode remembered devices: %w", perr))
		log.Printf("phoneglide: %v", err)
		return list, err
	}
	return list, nil
}

func decodeSavedDevices(data []byte) ([]SavedDevice, error) {
	var raw []SavedDevice
	parseErr := json.Unmarshal(data, &raw)
	if parseErr == nil {
		return cleanSavedDevices(raw), nil
	}
	var wrapped struct {
		Devices *[]SavedDevice `json:"devices"`
	}
	if err := json.Unmarshal(data, &wrapped); err == nil && wrapped.Devices != nil {
		return cleanSavedDevices(*wrapped.Devices), nil
	}
	return cleanSavedDevices(salvageSavedDevices(data)), parseErr
}

// salvageSavedDevices recovers complete records from a truncated JSON array so
// good records survive alongside the quarantined original.
func salvageSavedDevices(data []byte) []SavedDevice {
	dec := json.NewDecoder(strings.NewReader(string(data)))
	tok, err := dec.Token()
	if err != nil {
		return nil
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '[' {
		return nil
	}
	var out []SavedDevice
	for dec.More() {
		var dev SavedDevice
		if err := dec.Decode(&dev); err != nil {
			break
		}
		out = append(out, dev)
	}
	return out
}

func cleanSavedDevices(in []SavedDevice) []SavedDevice {
	if len(in) == 0 {
		return nil
	}
	out := make([]SavedDevice, 0, len(in))
	seen := map[string]int{}
	for _, dev := range in {
		dev.Driver = strings.ToLower(strings.TrimSpace(dev.Driver))
		dev.ID = strings.TrimSpace(dev.ID)
		dev.Name = strings.TrimSpace(dev.Name)
		dev.Serial = strings.TrimSpace(dev.Serial)
		dev.Host = strings.TrimSpace(dev.Host)
		dev.Address = strings.TrimSpace(dev.Address)
		if dev.Driver == "" && strings.HasPrefix(dev.ID, "ios:") {
			dev.Driver = "ios"
		}
		if dev.Driver == "" && strings.HasPrefix(dev.ID, "android:") {
			dev.Driver = "android"
		}
		if dev.Host == "" && dev.Address != "" {
			dev.Host = savedEndpointHost(dev.Address)
		}
		if dev.ID == "" {
			switch dev.Driver {
			case "ios":
				if dev.Serial != "" {
					dev.ID = "ios:" + dev.Serial
				}
			case "android":
				if dev.Host != "" {
					dev.ID = "android:" + strings.ToLower(dev.Host)
				} else if dev.Address != "" {
					dev.ID = "android:" + strings.ToLower(savedEndpointHost(dev.Address))
				}
			}
		}
		if dev.ID == "" {
			continue
		}
		if idx, ok := seen[dev.ID]; ok {
			out[idx] = mergeSavedDevice(out[idx], dev)
			continue
		}
		seen[dev.ID] = len(out)
		out = append(out, dev)
	}
	return out
}

// mergeSavedDevice combines duplicate records for the same ID. The freshest
// LastSeen wins for non-empty fields; older records only fill missing fields.
// Equal timestamps (including zero) let the later record win.
func mergeSavedDevice(existing, incoming SavedDevice) SavedDevice {
	incomingWins := !incoming.LastSeen.Before(existing.LastSeen)
	if incomingWins {
		return mergeNonEmpty(incoming, existing)
	}
	return mergeNonEmpty(existing, incoming)
}

func mergeNonEmpty(base, fallback SavedDevice) SavedDevice {
	if base.Driver == "" {
		base.Driver = fallback.Driver
	}
	if base.ID == "" {
		base.ID = fallback.ID
	}
	if base.Name == "" {
		base.Name = fallback.Name
	}
	if base.Serial == "" {
		base.Serial = fallback.Serial
	}
	if base.Host == "" {
		base.Host = fallback.Host
	}
	if base.Address == "" {
		base.Address = fallback.Address
	}
	if base.LastSeen.Before(fallback.LastSeen) {
		base.LastSeen = fallback.LastSeen
	}
	return base
}

// loadForUpdate loads records for a read-modify-write. A corrupt file that was
// successfully quarantined may be replaced with a fresh list; an unreadable
// file or a corrupt file that could not be quarantined must not be overwritten.
func (s SavedDevices) loadForUpdate() ([]SavedDevice, error) {
	list, err := s.LoadWithError()
	if err != nil && !fileutil.Recovered(err) {
		return nil, err
	}
	return list, nil
}

// Save atomically writes the remembered device list with 0600 permissions.
func (s SavedDevices) Save(devices []SavedDevice) error {
	if s.Path == "" {
		return errors.New("saved devices path is empty")
	}
	cleaned := cleanSavedDevices(devices)
	if cleaned == nil {
		cleaned = []SavedDevice{}
	}
	data, err := json.MarshalIndent(cleaned, "", "  ")
	if err != nil {
		return fmt.Errorf("encode saved devices: %w", err)
	}
	data = append(data, '\n')
	if err := s.preserveBeforeOverwrite(); err != nil {
		return err
	}
	if err := fileutil.WriteAtomic(s.Path, data, 0o600); err != nil {
		return fmt.Errorf("save remembered devices: %w", err)
	}
	return nil
}

// preserveBeforeOverwrite ensures a direct Save cannot silently overwrite an
// unreadable file or a corrupt file that has not yet been quarantined.
func (s SavedDevices) preserveBeforeOverwrite() error {
	existing, found, err := fileutil.ReadFile(s.Path)
	if err != nil {
		return fmt.Errorf("refuse to overwrite unreadable remembered devices %s: %w", s.Path, err)
	}
	if !found {
		return nil
	}
	if _, perr := decodeSavedDevices(existing); perr != nil {
		cerr := fileutil.NewCorruptError(s.Path, fmt.Errorf("decode remembered devices: %w", perr))
		log.Printf("phoneglide: %v", cerr)
		if !fileutil.Recovered(cerr) {
			return cerr
		}
	}
	return nil
}

// Upsert adds or updates one remembered device. An observation without an
// explicit LastSeen refreshes it to now. Duplicate records keep the freshest
// LastSeen's fields. Unchanged records do not trigger a disk write.
func (s SavedDevices) Upsert(dev SavedDevice) error {
	if s.Path == "" {
		return nil
	}
	cleaned := cleanSavedDevices([]SavedDevice{dev})
	if len(cleaned) == 0 {
		return errors.New("saved device needs a driver/id")
	}
	dev = cleaned[0]
	if dev.LastSeen.IsZero() {
		dev.LastSeen = time.Now().UTC()
	}
	list, err := s.loadForUpdate()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID != dev.ID {
			continue
		}
		merged := mergeSavedDevice(list[i], dev)
		if merged == list[i] {
			return nil
		}
		list[i] = merged
		return s.Save(list)
	}
	list = append(list, dev)
	return s.Save(list)
}

// Remove deletes a remembered device. When id is supplied, only an exact ID
// match is removed. Without an id, host/address fallback matching is limited
// to Android records so iOS devices are never removed by a shared address.
// It returns whether any record was removed.
func (s SavedDevices) Remove(id, address, host string) (bool, error) {
	if s.Path == "" {
		return false, nil
	}
	id = strings.TrimSpace(id)
	address = strings.TrimSpace(address)
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" && address != "" {
		host = strings.ToLower(savedEndpointHost(address))
	}
	list, err := s.loadForUpdate()
	if err != nil {
		return false, err
	}
	out := make([]SavedDevice, 0, len(list))
	removed := false
	for _, dev := range list {
		match := false
		if id != "" {
			match = dev.ID == id
		} else if dev.Driver == "android" {
			if address != "" && (dev.Address == address || dev.Serial == address) {
				match = true
			}
			if !match && host != "" && strings.EqualFold(dev.Host, host) {
				match = true
			}
		}
		if match {
			removed = true
			continue
		}
		out = append(out, dev)
	}
	if !removed {
		return false, nil
	}
	if err := s.Save(out); err != nil {
		return false, err
	}
	return true, nil
}
