// Package core orchestrates discovery, sessions, files, and connections.
package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alikhan37544/phoneglide/internal/android"
	"github.com/alikhan37544/phoneglide/internal/config"
	"github.com/alikhan37544/phoneglide/internal/connect"
	"github.com/alikhan37544/phoneglide/internal/ios"
	"github.com/alikhan37544/phoneglide/internal/model"
	"github.com/alikhan37544/phoneglide/internal/settings"
	"github.com/alikhan37544/phoneglide/internal/tools"
)

const Version = "1.1.1"

type Core struct {
	cfg         *config.Config
	android     *android.Driver
	ios         *ios.Driver
	runner      android.Runner
	androidConn connect.Android
	saved       connect.SavedEndpoints
	bluetooth   connect.Bluetooth
	settings    *settings.Store

	mu           sync.Mutex
	devices      []model.Device
	lastDiscover time.Time
	mdnsError    string
	toolsCache   model.Tools
	toolsAt      time.Time
	sessions     map[string]*sessionEntry
	launching    map[string]bool
	closed       bool

	reconnectMu sync.Mutex
	savedMu     sync.Mutex
}

func New(cfg *config.Config) *Core {
	adb := tools.ADB()
	scrcpy := tools.Scrcpy()
	runner := connect.ExecRunner{}
	c := &Core{
		cfg:         cfg,
		android:     android.New(adb, scrcpy),
		ios:         ios.New(tools.IDeviceID(), tools.IDeviceInfo(), tools.PyMobile(), tools.UxPlay()),
		runner:      android.ExecRunner{},
		androidConn: connect.Android{ADB: adb, Runner: runner},
		saved:       connect.SavedEndpoints{Path: cfg.Endpoints},
		bluetooth: connect.Bluetooth{
			Bluetoothctl: tools.BluetoothCtl(),
			NMCLI:        tools.Nmcli(),
			Runner:       runner,
		},
		settings:  settings.NewStore(cfg.Settings),
		sessions:  map[string]*sessionEntry{},
		launching: map[string]bool{},
	}
	return c
}

func (c *Core) Config() *config.Config { return c.cfg }

func (c *Core) Settings() settings.Settings { return c.settings.Get() }

func (c *Core) UpdateSettings(updates map[string]bool) (settings.Settings, error) {
	return c.UpdateSettingsOptions(updates, nil)
}

func (c *Core) UpdateSettingsOptions(updates map[string]bool, iosDecoder *string) (settings.Settings, error) {
	return c.UpdateSettingsAll(updates, iosDecoder, nil)
}

func (c *Core) UpdateSettingsAll(updates map[string]bool, iosDecoder, mirrorQuality *string) (settings.Settings, error) {
	previousQuality := c.settings.Get().MirrorQuality
	updated, err := c.settings.UpdateAll(updates, iosDecoder, mirrorQuality)
	if err != nil {
		return updated, err
	}
	c.mu.Lock()
	c.lastDiscover = time.Time{}
	c.mu.Unlock()
	if updated.MirrorQuality != previousQuality {
		c.restartAndroidSessionsForQuality(updated.MirrorQuality)
	}
	return updated, nil
}

func (c *Core) savedList() []string {
	c.savedMu.Lock()
	defer c.savedMu.Unlock()
	return c.saved.Load()
}

func (c *Core) addSaved(endpoint string) error {
	c.savedMu.Lock()
	defer c.savedMu.Unlock()
	return c.saved.Add(endpoint)
}

func (c *Core) removeSaved(endpoint string) error {
	c.savedMu.Lock()
	defer c.savedMu.Unlock()
	return c.saved.Remove(endpoint)
}

func (c *Core) features() settings.Features { return c.settings.Get().Features }

func (c *Core) applyFeatureToggles(d *model.Device) {
	f := c.settings.Get().Features
	if !f.Mirror {
		d.Capabilities.Mirror = false
	}
	if !f.Control {
		d.Capabilities.Control = false
	}
	if !f.MultiWindow {
		d.Capabilities.MultiWindow = false
	}
	if !f.VirtualDisplay {
		d.Capabilities.VirtualDisplay = false
	}
	if !f.Apps {
		d.Capabilities.Apps = false
	}
	if !f.Files {
		d.Capabilities.Files = false
	}
	if !f.Clipboard {
		d.Capabilities.Clipboard = false
	}
	if !f.Audio {
		d.Capabilities.Audio = false
	}
	if !f.Screenshots {
		d.Capabilities.Screenshot = false
	}
	if !f.Wireless {
		d.Capabilities.Wireless = false
	}
	if !f.Bluetooth {
		d.Capabilities.Bluetooth = false
	}
	if d.Driver == model.DriverIOS {
		if !f.AirPlay {
			d.Capabilities.AirPlay = false
		}
		if !f.IOSCoreDevice {
			d.Capabilities.CoreDevice = false
			d.Capabilities.Control = false
			d.Capabilities.Audio = false
			d.Capabilities.Apps = false
			d.Capabilities.Clipboard = false
			d.Capabilities.Screenshot = false
			d.Capabilities.Notes = append(d.Capabilities.Notes, "iOS CoreDevice features are disabled in Settings → Features")
		}
		d.Capabilities.Mirror = f.Mirror &&
			((d.Capabilities.CoreDevice && f.IOSCoreDevice) || (d.Capabilities.AirPlay && f.AirPlay))
	}
}

func requireFeature(enabled bool, name string) error {
	if !enabled {
		return fmt.Errorf("%s is disabled in Settings → Features", name)
	}
	return nil
}

func (c *Core) deviceByID(ctx context.Context, id string) (model.Device, error) {
	devices := c.Devices(ctx, false)
	for _, d := range devices {
		if d.ID == id {
			return d, nil
		}
	}
	devices = c.Devices(ctx, true)
	for _, d := range devices {
		if d.ID == id {
			return d, nil
		}
	}
	return model.Device{}, fmt.Errorf("device %q not found", id)
}

// Devices returns the discovered devices. A short freshness cache avoids
// hammering adb/usbmuxd when the UI polls every two seconds.
func (c *Core) Devices(ctx context.Context, force bool) []model.Device {
	c.mu.Lock()
	if !force && time.Since(c.lastDiscover) < 3*time.Second {
		out := append([]model.Device(nil), c.devices...)
		c.mu.Unlock()
		return out
	}
	c.mu.Unlock()

	type result struct {
		devices []model.Device
	}
	androidCh := make(chan result, 1)
	iosCh := make(chan result, 1)
	go func() {
		d, _ := c.android.Discover(ctx)
		androidCh <- result{d}
	}()
	go func() {
		d, _ := c.ios.Discover(ctx)
		iosCh <- result{d}
	}()
	androidRes := <-androidCh
	iosRes := <-iosCh
	devices := append(androidRes.devices, iosRes.devices...)
	if devices == nil {
		devices = []model.Device{}
	}
	for i := range devices {
		c.applyFeatureToggles(&devices[i])
	}
	// Prefer the USB entry when the same phone is also reachable over Wi-Fi.
	// Unplugging the cable then seamlessly reveals the wireless entry.
	usbKeys := map[string]bool{}
	for _, d := range devices {
		if d.Transport == model.TransportUSB {
			usbKeys[d.Driver+"|"+strings.ToLower(d.Name)] = true
		}
	}
	if len(usbKeys) > 0 {
		filtered := devices[:0]
		for _, d := range devices {
			if d.Transport == model.TransportWiFi && usbKeys[d.Driver+"|"+strings.ToLower(d.Name)] {
				continue
			}
			filtered = append(filtered, d)
		}
		devices = filtered
	}
	sort.Slice(devices, func(i, j int) bool {
		if devices[i].Driver != devices[j].Driver {
			return devices[i].Driver < devices[j].Driver
		}
		return devices[i].Name < devices[j].Name
	})
	c.mu.Lock()
	c.devices = devices
	c.lastDiscover = time.Now()
	c.mu.Unlock()
	return append([]model.Device(nil), devices...)
}

func (c *Core) toolStatus(refresh bool) model.Tools {
	c.mu.Lock()
	if !refresh && !c.toolsAt.IsZero() && time.Since(c.toolsAt) < 30*time.Second {
		t := c.toolsCache
		c.mu.Unlock()
		return t
	}
	c.mu.Unlock()
	t := tools.Status()
	c.mu.Lock()
	c.toolsCache = t
	c.toolsAt = time.Now()
	c.mu.Unlock()
	return t
}

func (c *Core) State(ctx context.Context, force bool) model.State {
	devices := c.Devices(ctx, force)
	t := c.toolStatus(force)
	return model.State{
		Devices:  devices,
		Sessions: c.ListSessions(),
		Platform: t.Platform,
		Version:  Version,
		Tools:    t,
		Discovery: model.Discovery{
			MDNS:      c.mdnsServices(ctx),
			MDNSError: c.mdnsError,
		},
		SavedEndpoints: c.savedList(),
	}
}

func (c *Core) Detail(ctx context.Context, id string) (model.DeviceDetail, error) {
	dev, err := c.deviceByID(ctx, id)
	if err != nil {
		return model.DeviceDetail{}, err
	}
	var detail map[string]string
	if dev.Driver == model.DriverAndroid {
		detail, err = c.android.Detail(ctx, dev.Serial)
	} else {
		detail, err = c.ios.Detail(ctx, dev.Serial)
	}
	if err != nil {
		return model.DeviceDetail{Device: dev}, err
	}
	return model.DeviceDetail{Device: dev, Detail: detail}, nil
}

func (c *Core) Apps(ctx context.Context, id string, all bool) ([]model.App, error) {
	if err := requireFeature(c.features().Apps, "App drawer"); err != nil {
		return nil, err
	}
	dev, err := c.deviceByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if dev.State != model.StateOnline {
		return nil, fmt.Errorf("device is %s; accept the debugging/trust prompt on the phone", dev.State)
	}
	if dev.Driver == model.DriverIOS {
		if !c.features().IOSCoreDevice {
			return nil, errors.New("iOS CoreDevice features are disabled in Settings → Features")
		}
		apps, err := c.ios.Apps(ctx, dev.Serial)
		if err != nil {
			return nil, err
		}
		if !all {
			filtered := make([]model.App, 0, len(apps))
			for _, app := range apps {
				if !app.System {
					filtered = append(filtered, app)
				}
			}
			if len(filtered) > 0 {
				return filtered, nil
			}
		}
		return apps, nil
	}
	return c.android.Apps(ctx, dev.Serial, all)
}

// LaunchApp brings an app to the foreground on the phone itself. Android uses
// a launcher intent; iOS uses CoreDevice's launch-application. For desktop app
// windows use StartSession with kind "app" instead.
func (c *Core) LaunchApp(ctx context.Context, id, pkg string) (string, error) {
	if err := requireFeature(c.features().Apps, "App launching"); err != nil {
		return "", err
	}
	dev, err := c.deviceByID(ctx, id)
	if err != nil {
		return "", err
	}
	if dev.State != model.StateOnline {
		return "", fmt.Errorf("device is %s", dev.State)
	}
	if dev.Driver == model.DriverAndroid {
		return c.android.LaunchApp(ctx, dev.Serial, pkg)
	}
	if !c.features().IOSCoreDevice {
		return "", errors.New("iOS CoreDevice features are disabled in Settings → Features")
	}
	return c.ios.LaunchApp(ctx, dev.Serial, pkg)
}

// Orientation returns the primary display orientation label for a device.
func (c *Core) Orientation(ctx context.Context, id string) (string, error) {
	dev, err := c.deviceByID(ctx, id)
	if err != nil {
		return "", err
	}
	if dev.Driver == model.DriverIOS {
		if !c.features().IOSCoreDevice {
			return "", errors.New("iOS CoreDevice features are disabled in Settings → Features")
		}
		return c.ios.Orientation(ctx, dev.Serial)
	}
	return "rot0", nil
}

func (c *Core) ClipboardGet(ctx context.Context, id string) (string, error) {
	if err := requireFeature(c.features().Clipboard, "Clipboard sync"); err != nil {
		return "", err
	}
	dev, err := c.deviceByID(ctx, id)
	if err != nil {
		return "", err
	}
	if dev.Driver == model.DriverIOS {
		if !c.features().IOSCoreDevice {
			return "", errors.New("iOS CoreDevice features are disabled in Settings → Features")
		}
		return c.ios.ClipboardGet(ctx, dev.Serial)
	}
	return "", errors.New("Android clipboard sync is not available over ADB without a companion helper; use scrcpy's mirror window shortcuts or wait for the companion app")
}

func (c *Core) ClipboardSet(ctx context.Context, id, text string) error {
	if err := requireFeature(c.features().Clipboard, "Clipboard sync"); err != nil {
		return err
	}
	if len(text) > 256*1024 {
		return errors.New("clipboard text is too large")
	}
	dev, err := c.deviceByID(ctx, id)
	if err != nil {
		return err
	}
	if dev.Driver == model.DriverIOS {
		if !c.features().IOSCoreDevice {
			return errors.New("iOS CoreDevice features are disabled in Settings → Features")
		}
		return c.ios.ClipboardSet(ctx, dev.Serial, text)
	}
	return errors.New("Android clipboard sync is not available over ADB without a companion helper; use scrcpy's mirror window shortcuts or wait for the companion app")
}

func (c *Core) ListFiles(ctx context.Context, id, dir string) (string, []model.FileEntry, error) {
	if err := requireFeature(c.features().Files, "File browsing"); err != nil {
		return "", nil, err
	}
	dev, err := c.deviceByID(ctx, id)
	if err != nil {
		return "", nil, err
	}
	if dev.Driver != model.DriverAndroid {
		return "", nil, errors.New("file browsing is currently available for Android only")
	}
	cleaned, err := android.NormalizeSharedPath(dir)
	if err != nil {
		return "", nil, err
	}
	entries, err := c.android.ListFiles(ctx, dev.Serial, cleaned)
	return cleaned, entries, err
}

func (c *Core) PushFile(ctx context.Context, id, dir, name string, data io.Reader) (string, int64, error) {
	if err := requireFeature(c.features().Files, "File uploads"); err != nil {
		return "", 0, err
	}
	dev, err := c.deviceByID(ctx, id)
	if err != nil {
		return "", 0, err
	}
	if dev.Driver != model.DriverAndroid {
		return "", 0, errors.New("file upload is currently available for Android only")
	}
	return c.android.Push(ctx, dev.Serial, data, dir, name)
}

func (c *Core) PullFile(ctx context.Context, id, remote string, w interface{ Write([]byte) (int, error) }) error {
	if err := requireFeature(c.features().Files, "File downloads"); err != nil {
		return err
	}
	dev, err := c.deviceByID(ctx, id)
	if err != nil {
		return err
	}
	if dev.Driver != model.DriverAndroid {
		return errors.New("file download is currently available for Android only")
	}
	return c.android.Pull(ctx, dev.Serial, remote, w)
}

func (c *Core) DeletePath(ctx context.Context, id, target string) error {
	if err := requireFeature(c.features().Files, "File deletion"); err != nil {
		return err
	}
	dev, err := c.deviceByID(ctx, id)
	if err != nil {
		return err
	}
	if dev.Driver != model.DriverAndroid {
		return errors.New("file deletion is currently available for Android only")
	}
	return c.android.DeletePath(ctx, dev.Serial, target)
}

func (c *Core) Screenshot(ctx context.Context, id string) ([]byte, error) {
	if err := requireFeature(c.features().Screenshots, "Screenshots"); err != nil {
		return nil, err
	}
	dev, err := c.deviceByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if dev.Driver == model.DriverIOS {
		if !c.features().IOSCoreDevice {
			return nil, errors.New("iOS CoreDevice features are disabled in Settings → Features")
		}
		return c.ios.Screenshot(ctx, dev.Serial)
	}
	return c.android.Screenshot(ctx, dev.Serial)
}

var validPackage = regexp.MustCompile(`^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)+$`)

func ValidPackage(pkg string) bool { return len(pkg) <= 255 && validPackage.MatchString(pkg) }

func validateHostPort(host, port string) error {
	if host == "" || strings.HasPrefix(host, "-") || strings.ContainsAny(host, " \t\r\n/\\@") {
		return errors.New("invalid host")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return errors.New("invalid port")
	}
	return nil
}

func validateAddress(address string) (string, error) {
	address = strings.TrimSpace(address)
	if address == "" || strings.HasPrefix(address, "-") || strings.ContainsAny(address, " \t\r\n/\\") {
		return "", errors.New("invalid address")
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		// Bare host: default adb TCP port.
		host = address
		port = "5555"
	}
	if err := validateHostPort(host, port); err != nil {
		return "", err
	}
	return net.JoinHostPort(host, port), nil
}

func (c *Core) Connect(ctx context.Context, driver, address string) (string, error) {
	if err := requireFeature(c.features().Wireless, "Wireless connections"); err != nil {
		return "", err
	}
	if driver != "" && driver != model.DriverAndroid {
		return "", errors.New("direct connect is only used for Android wireless debugging; iOS devices are discovered via usbmuxd over USB or Wi-Fi")
	}
	addr, err := validateAddress(address)
	if err != nil {
		return "", err
	}
	msg, err := c.androidConn.Connect(ctx, addr)
	if err != nil {
		return "", err
	}
	_ = c.addSaved(addr)
	c.Devices(ctx, true)
	return msg, nil
}

func (c *Core) Disconnect(ctx context.Context, deviceID string) error {
	dev, err := c.deviceByID(ctx, deviceID)
	if err != nil {
		return err
	}
	if dev.Driver == model.DriverAndroid && dev.Transport == model.TransportWiFi {
		if err := c.androidConn.Disconnect(ctx, dev.Address); err != nil {
			return err
		}
		_ = c.removeSaved(dev.Address)
		c.Devices(ctx, true)
		return nil
	}
	return errors.New("only wireless Android connections can be disconnected; unplug USB or use the phone's Developer options")
}

func (c *Core) PairWireless(ctx context.Context, host, port, code string) (string, string, error) {
	if err := requireFeature(c.features().Wireless, "Wireless pairing"); err != nil {
		return "", "", err
	}
	if err := validateHostPort(host, port); err != nil {
		return "", "", err
	}
	code = strings.TrimSpace(code)
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		return "", "", errors.New("pairing code must be six digits")
	}
	if c.android.ADB == "" {
		return "", "", errors.New("adb is not installed or not on PATH")
	}
	paired, connected, err := c.androidConn.PairAndConnect(ctx, host, port, code, 8*time.Second)
	if err != nil {
		return paired, connected, err
	}
	if connected != "" {
		_ = c.addSaved(connected)
		c.Devices(ctx, true)
	}
	return paired, connected, nil
}

// ---- saved endpoints ----

func savedEndpointHost(ep string) string {
	host, _, err := net.SplitHostPort(ep)
	if err != nil {
		host = ep
	}
	return strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]"))
}

// ReconnectSaved tries remembered Android wireless endpoints that are not
// currently online. If a phone's saved wireless-debugging port changed after a
// reboot, it also resolves the saved host through current mDNS connect
// services and updates the remembered endpoint. Safe to call periodically.
func (c *Core) ReconnectSaved(ctx context.Context) {
	if !c.features().Wireless {
		return
	}
	c.reconnectMu.Lock()
	defer c.reconnectMu.Unlock()

	online := map[string]bool{}
	for _, d := range c.Devices(ctx, false) {
		if d.Driver == model.DriverAndroid && d.Transport == model.TransportWiFi {
			if canonical, err := validateAddress(d.Address); err == nil {
				online[canonical] = true
			}
		}
	}
	saved := c.savedList()
	if len(saved) == 0 {
		return
	}

	// Cache mDNS connect services so a stale saved port can be refreshed to
	// the phone's current wireless-debugging port on the same host.
	mdnsByHost := map[string][]string{}
	if svcs, err := c.androidConn.DiscoverMDNS(ctx); err == nil {
		for _, svc := range svcs {
			if !strings.Contains(strings.ToLower(svc.Type), "_adb-tls-connect") {
				continue
			}
			host := savedEndpointHost(svc.Address)
			if host == "" {
				continue
			}
			mdnsByHost[host] = append(mdnsByHost[host], svc.Address)
		}
	}

	changed := false
	for _, raw := range saved {
		ep, err := validateAddress(raw)
		if err != nil {
			continue
		}
		if online[ep] {
			continue
		}
		epCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		_, connErr := c.androidConn.Connect(epCtx, ep)
		cancel()
		if connErr == nil {
			online[ep] = true
			changed = true
			continue
		}
		host := savedEndpointHost(ep)
		for _, candidate := range mdnsByHost[host] {
			canonical, verr := validateAddress(candidate)
			if verr != nil || canonical == ep {
				continue
			}
			candCtx, candCancel := context.WithTimeout(ctx, 4*time.Second)
			_, candErr := c.androidConn.Connect(candCtx, canonical)
			candCancel()
			if candErr != nil {
				continue
			}
			_ = c.removeSaved(ep)
			_ = c.addSaved(canonical)
			online[canonical] = true
			changed = true
			break
		}
	}
	if changed {
		c.Devices(ctx, true)
	}
}
