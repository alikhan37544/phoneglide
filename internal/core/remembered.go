package core

import (
	"context"
	"errors"
	"net"
	"sort"
	"strings"
	"time"

	"github.com/alikhan37544/phoneglide/internal/connect"
	"github.com/alikhan37544/phoneglide/internal/model"
)

func endpointHost(address string) string {
	address = strings.TrimSpace(address)
	if address == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(address); err == nil {
		return strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]"))
	}
	return strings.ToLower(strings.Trim(strings.TrimSpace(address), "[]"))
}

func androidRememberedID(host string) string {
	return "android:" + strings.ToLower(strings.TrimSpace(host))
}

func iosRememberedID(serial string) string {
	serial = strings.TrimSpace(serial)
	return "ios:" + serial
}

func normalizeRememberedDevice(dev connect.SavedDevice) (connect.SavedDevice, error) {
	dev.Driver = strings.ToLower(strings.TrimSpace(dev.Driver))
	if dev.Driver == "" {
		switch {
		case strings.HasPrefix(dev.ID, "ios:"):
			dev.Driver = model.DriverIOS
		case strings.HasPrefix(dev.ID, "ios|"):
			dev.ID = "ios:" + strings.TrimPrefix(dev.ID, "ios|")
			dev.Driver = model.DriverIOS
		case strings.HasPrefix(dev.ID, "android:"):
			dev.Driver = model.DriverAndroid
		}
	}
	if dev.Host == "" && dev.Address != "" {
		dev.Host = endpointHost(dev.Address)
	}
	if dev.Serial == "" {
		if strings.HasPrefix(dev.ID, "ios:") {
			dev.Serial = strings.TrimPrefix(dev.ID, "ios:")
		}
	}
	if dev.ID == "" {
		switch dev.Driver {
		case model.DriverIOS:
			if dev.Serial != "" {
				dev.ID = iosRememberedID(dev.Serial)
			}
		case model.DriverAndroid:
			host := strings.ToLower(strings.TrimSpace(dev.Host))
			if host == "" {
				host = endpointHost(dev.Address)
			}
			if host != "" {
				dev.ID = androidRememberedID(host)
			}
		}
	}
	if dev.ID == "" {
		return dev, errors.New("remembered device needs an id")
	}
	if dev.Driver == model.DriverAndroid && dev.Host == "" && dev.Address != "" {
		dev.Host = endpointHost(dev.Address)
	}
	return dev, nil
}

// rememberDevice upserts a remembered device record. It is safe to call when
// the remembered-device path is not configured (for example in focused tests).
func (c *Core) rememberDevice(dev connect.SavedDevice) error {
	c.rememberedMu.Lock()
	defer c.rememberedMu.Unlock()
	if c.remembered.Path == "" {
		return nil
	}
	normalized, err := normalizeRememberedDevice(dev)
	if err != nil {
		return err
	}
	if normalized.LastSeen.IsZero() {
		normalized.LastSeen = time.Now().UTC()
	}
	return c.remembered.Upsert(normalized)
}

func (c *Core) rememberAndroid(address, host, name string) {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		host = endpointHost(address)
	}
	if host == "" && address == "" {
		return
	}
	_ = c.rememberDevice(connect.SavedDevice{
		Driver:  model.DriverAndroid,
		ID:      androidRememberedID(host),
		Name:    name,
		Host:    host,
		Address: strings.TrimSpace(address),
	})
}

func (c *Core) rememberIOS(serial, name, address string) {
	serial = strings.TrimSpace(serial)
	if serial == "" {
		return
	}
	_ = c.rememberDevice(connect.SavedDevice{
		Driver:  model.DriverIOS,
		ID:      iosRememberedID(serial),
		Serial:  serial,
		Name:    strings.TrimSpace(name),
		Host:    endpointHost(address),
		Address: strings.TrimSpace(address),
	})
}

func (c *Core) rememberedDevices() []connect.SavedDevice {
	var list []connect.SavedDevice
	if c.remembered.Path != "" {
		c.rememberedMu.Lock()
		list = c.remembered.Load()
		c.rememberedMu.Unlock()
	}
	legacy := c.savedList()
	if len(legacy) > 0 {
		seenAddress := map[string]bool{}
		seenID := map[string]bool{}
		for _, rec := range list {
			if rec.Address != "" {
				seenAddress[rec.Address] = true
			}
			seenID[rec.ID] = true
		}
		for _, ep := range legacy {
			host := endpointHost(ep)
			if host == "" {
				continue
			}
			id := androidRememberedID(host)
			if seenAddress[ep] {
				continue
			}
			if seenID[id] {
				// Fill a missing address on a remembered record from the
				// legacy endpoint list without duplicating the device.
				for i := range list {
					if list[i].ID == id && list[i].Address == "" {
						list[i].Address = ep
						break
					}
				}
				continue
			}
			seenID[id] = true
			seenAddress[ep] = true
			list = append(list, connect.SavedDevice{
				Driver:  model.DriverAndroid,
				ID:      id,
				Host:    host,
				Address: ep,
			})
		}
	}
	list, _, _ = dedupeRememberedRecords(list)
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Driver != list[j].Driver {
			return list[i].Driver < list[j].Driver
		}
		if list[i].Name != list[j].Name {
			return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
		}
		return list[i].ID < list[j].ID
	})
	return list
}

func (c *Core) savedEndpointsState(list []connect.SavedDevice) []string {
	endpoints := c.savedList()
	seen := map[string]bool{}
	for _, ep := range endpoints {
		seen[ep] = true
	}
	for _, rec := range list {
		if rec.Driver != model.DriverAndroid || rec.Address == "" || seen[rec.Address] {
			continue
		}
		seen[rec.Address] = true
		endpoints = append(endpoints, rec.Address)
	}
	sort.Strings(endpoints)
	return endpoints
}

func rememberedToState(list []connect.SavedDevice) []model.RememberedDevice {
	out := make([]model.RememberedDevice, 0, len(list))
	for _, rec := range list {
		lastSeen := ""
		if !rec.LastSeen.IsZero() {
			lastSeen = rec.LastSeen.UTC().Format(time.RFC3339)
		}
		out = append(out, model.RememberedDevice{
			Driver:   rec.Driver,
			ID:       rec.ID,
			Name:     rec.Name,
			Serial:   rec.Serial,
			Host:     rec.Host,
			Address:  rec.Address,
			LastSeen: lastSeen,
		})
	}
	return out
}

// ForgetRemembered removes a remembered device (and its legacy saved wireless
// endpoint). If the device is currently connected over Android wireless ADB,
// it is disconnected first so it is not immediately rediscovered.
func (c *Core) ForgetRemembered(ctx context.Context, id, address string) error {
	id = strings.TrimSpace(id)
	address = strings.TrimSpace(address)
	if id == "" && address == "" {
		return errors.New("id or address is required")
	}
	host := endpointHost(address)
	var target *connect.SavedDevice
	for _, rec := range c.rememberedDevices() {
		match := false
		if id != "" && rec.ID == id {
			match = true
		}
		if !match && address != "" && (rec.Address == address || rec.Serial == address) {
			match = true
		}
		if !match && host != "" && strings.EqualFold(rec.Host, host) {
			match = true
		}
		if match {
			copyRec := rec
			target = &copyRec
			break
		}
	}
	if target != nil {
		if id == "" {
			id = target.ID
		}
		if host == "" {
			host = target.Host
		}
		if address == "" {
			address = target.Address
		}
		if host == "" && address != "" {
			host = endpointHost(address)
		}
	}
	if target != nil && target.Driver == model.DriverAndroid {
		disconnectAddr := address
		if disconnectAddr == "" {
			for _, d := range c.Devices(ctx, false) {
				if d.Driver != model.DriverAndroid || d.Transport != model.TransportWiFi {
					continue
				}
				if host != "" && endpointHost(d.Address) == host {
					disconnectAddr = d.Address
					break
				}
			}
		}
		if disconnectAddr != "" {
			dctx, cancel := context.WithTimeout(ctx, 3*time.Second)
			_ = c.androidConnect().Disconnect(dctx, disconnectAddr)
			cancel()
		}
	}
	if c.remembered.Path != "" {
		c.rememberedMu.Lock()
		_, _ = c.remembered.Remove(id, address, host)
		c.rememberedMu.Unlock()
	}
	if target == nil || target.Driver == model.DriverAndroid {
		legacy := c.savedList()
		for _, ep := range legacy {
			if ep == address || (host != "" && endpointHost(ep) == host) {
				_ = c.removeSaved(ep)
			}
		}
	}
	return nil
}

func rememberedHost(rec connect.SavedDevice) string {
	host := strings.ToLower(strings.TrimSpace(rec.Host))
	if host == "" {
		host = endpointHost(rec.Address)
	}
	return host
}

func betterRememberedRecord(a, b connect.SavedDevice) bool {
	if (a.Address != "") != (b.Address != "") {
		return a.Address != ""
	}
	if !a.LastSeen.Equal(b.LastSeen) {
		return a.LastSeen.After(b.LastSeen)
	}
	if (a.Name != "") != (b.Name != "") {
		return a.Name != ""
	}
	return false
}

// dedupeRememberedRecords collapses duplicate Android records for the same
// phone (for example after its Wi-Fi IP changed) keeping the freshest record.
// It reports the hosts that were dropped so stale legacy endpoints can be
// cleaned up alongside the remembered store.
func dedupeRememberedRecords(list []connect.SavedDevice) ([]connect.SavedDevice, map[string]bool, bool) {
	if len(list) < 2 {
		return list, nil, false
	}
	kept := make([]connect.SavedDevice, 0, len(list))
	staleHosts := map[string]bool{}
	changed := false
	for _, rec := range list {
		dup := -1
		for i := range kept {
			if kept[i].Driver != rec.Driver {
				continue
			}
			if kept[i].ID == rec.ID {
				dup = i
				break
			}
			if rec.Driver == model.DriverIOS {
				if rec.Serial != "" && kept[i].Serial == rec.Serial {
					dup = i
					break
				}
				continue
			}
			if rememberedHost(kept[i]) != "" && rememberedHost(kept[i]) == rememberedHost(rec) {
				dup = i
				break
			}
			ni := strings.ToLower(strings.TrimSpace(kept[i].Name))
			nr := strings.ToLower(strings.TrimSpace(rec.Name))
			if ni != "" && ni == nr {
				dup = i
				break
			}
		}
		if dup < 0 {
			kept = append(kept, rec)
			continue
		}
		changed = true
		if betterRememberedRecord(rec, kept[dup]) {
			if h := rememberedHost(kept[dup]); h != "" {
				staleHosts[h] = true
			}
			kept[dup] = rec
		} else if h := rememberedHost(rec); h != "" {
			staleHosts[h] = true
		}
	}
	return kept, staleHosts, changed
}

// refreshRememberedObserved keeps remembered records' names/addresses fresh
// and records newly discovered Android wireless devices. It only writes the
// store when a record actually changed, collapsing duplicate records when a
// phone's IP address changes.
func (c *Core) refreshRememberedObserved(devices []model.Device) {
	if c.remembered.Path == "" {
		return
	}
	c.rememberedMu.Lock()
	defer c.rememberedMu.Unlock()
	list := c.remembered.Load()
	changed := false
	staleHosts := map[string]bool{}
	find := func(id, host, serial, name string) int {
		for i := range list {
			if id != "" && list[i].ID == id {
				return i
			}
			if serial != "" && list[i].Serial == serial {
				return i
			}
			if host != "" && list[i].Driver == model.DriverAndroid && strings.EqualFold(list[i].Host, host) {
				return i
			}
		}
		if name != "" {
			for i := range list {
				if list[i].Driver == model.DriverAndroid && strings.EqualFold(strings.TrimSpace(list[i].Name), strings.TrimSpace(name)) {
					return i
				}
			}
		}
		return -1
	}
	for _, dev := range devices {
		if dev.Driver == model.DriverAndroid && dev.Transport == model.TransportWiFi && dev.State == model.StateOnline {
			host := endpointHost(dev.Address)
			if host == "" {
				host = endpointHost(dev.Serial)
			}
			if host == "" {
				continue
			}
			id := androidRememberedID(host)
			idx := find(id, host, "", "")
			if idx < 0 && strings.TrimSpace(dev.Name) != "" {
				idx = find("", "", "", dev.Name)
			}
			if idx < 0 {
				list = append(list, connect.SavedDevice{
					Driver:   model.DriverAndroid,
					ID:       id,
					Name:     dev.Name,
					Host:     host,
					Address:  dev.Address,
					Serial:   dev.Serial,
					LastSeen: time.Now().UTC(),
				})
				changed = true
				continue
			}
			rec := &list[idx]
			oldHost := rememberedHost(*rec)
			if oldHost != "" && oldHost != host {
				staleHosts[oldHost] = true
			}
			devChanged := false
			if rec.ID != id {
				rec.ID = id
				devChanged = true
			}
			if rec.Name != dev.Name && dev.Name != "" {
				rec.Name = dev.Name
				devChanged = true
			}
			if dev.Address != "" && rec.Address != dev.Address {
				rec.Address = dev.Address
				devChanged = true
			}
			if host != "" && rec.Host != host {
				rec.Host = host
				devChanged = true
			}
			if dev.Serial != "" && rec.Serial != dev.Serial {
				rec.Serial = dev.Serial
				devChanged = true
			}
			if devChanged {
				rec.LastSeen = time.Now().UTC()
				changed = true
			}
		} else if dev.Driver == model.DriverIOS && dev.Transport == model.TransportWiFi {
			serial := strings.TrimSpace(dev.Serial)
			if serial == "" {
				continue
			}
			id := iosRememberedID(serial)
			idx := find(id, "", serial, "")
			if idx < 0 {
				continue
			}
			rec := &list[idx]
			if rec.Name != dev.Name && dev.Name != "" {
				rec.Name = dev.Name
				changed = true
			}
			if dev.Address != "" && rec.Address != dev.Address {
				rec.Address = dev.Address
				rec.Host = endpointHost(dev.Address)
				changed = true
			}
		}
	}
	var deduped []connect.SavedDevice
	var moreStale map[string]bool
	var dedupedChanged bool
	deduped, moreStale, dedupedChanged = dedupeRememberedRecords(list)
	if dedupedChanged {
		list = deduped
		changed = true
	}
	for h := range moreStale {
		staleHosts[h] = true
	}
	keptHosts := map[string]bool{}
	for _, rec := range list {
		if rec.Driver == model.DriverAndroid {
			if h := rememberedHost(rec); h != "" {
				keptHosts[h] = true
			}
		}
	}
	for host := range staleHosts {
		if host == "" || keptHosts[host] {
			continue
		}
		for _, ep := range c.savedList() {
			if endpointHost(ep) == host {
				_ = c.removeSaved(ep)
				changed = true
			}
		}
	}
	if changed {
		_ = c.remembered.Save(list)
	}
}
