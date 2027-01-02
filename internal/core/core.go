// Package core orchestrates discovery, sessions, files, and connections.
package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alikhan37544/phoneglide/internal/android"
	"github.com/alikhan37544/phoneglide/internal/config"
	"github.com/alikhan37544/phoneglide/internal/connect"
	"github.com/alikhan37544/phoneglide/internal/deps"
	"github.com/alikhan37544/phoneglide/internal/ios"
	"github.com/alikhan37544/phoneglide/internal/model"
	"github.com/alikhan37544/phoneglide/internal/settings"
	"github.com/alikhan37544/phoneglide/internal/tools"
)

const Version = "1.2.0"

type Core struct {
	cfg         *config.Config
	android     *android.Driver
	ios         *ios.Driver
	runner      android.Runner
	androidConn connect.Android
	saved       connect.SavedEndpoints
	remembered  connect.SavedDevices
	bluetooth   connect.Bluetooth
	settings    *settings.Store
	deps        *deps.Manager

	mu              sync.Mutex
	devices         []model.Device
	androidDevices  []model.Device
	iosDevices      []model.Device
	lastDiscover    time.Time
	mdnsError       string
	toolsCache      model.Tools
	toolsAt         time.Time
	toolsDepsGen    uint64
	driversToolsGen uint64
	sessions        map[string]*sessionEntry
	launching       map[string]bool
	closed          bool
	discoverMu      sync.Mutex

	reconnectMu  sync.Mutex
	savedMu      sync.Mutex
	rememberedMu sync.Mutex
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
		androidConn: connect.Android{ADB: adb, Runner: runner, NativeMDNS: connect.QueryMDNS},
		saved:       connect.SavedEndpoints{Path: cfg.Endpoints},
		remembered:  connect.SavedDevices{Path: cfg.Remembered},
		bluetooth: connect.Bluetooth{
			Bluetoothctl: tools.BluetoothCtl(),
			NMCLI:        tools.Nmcli(),
			Runner:       runner,
		},
		settings:  settings.NewStore(cfg.Settings),
		sessions:  map[string]*sessionEntry{},
		launching: map[string]bool{},
	}
	managedToolsDir := ""
	if cfg.Dir != "" {
		managedToolsDir = filepath.Join(cfg.Dir, "tools")
	}
	if override := strings.TrimSpace(os.Getenv("PHONEGLIDE_TOOLS_DIR")); override != "" {
		managedToolsDir = override
	} else if managedToolsDir == "" {
		managedToolsDir = tools.ManagedDir()
	}
	c.deps = deps.NewManager(managedToolsDir)
	_ = deps.ApplyCompatibilityPatches(managedToolsDir)
	return c
}

func (c *Core) androidConnect() connect.Android {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.androidConn
}

// syncToolPaths refreshes the drivers' resolved tool paths after the
// dependency installer completes (for example when adb/scrcpy/pymobiledevice3
// are installed while the daemon is already running).
func (c *Core) syncToolPaths() {
	c.mu.Lock()
	gen := uint64(0)
	if c.deps != nil {
		gen = c.deps.Generation()
	}
	if c.driversToolsGen == gen {
		c.mu.Unlock()
		return
	}
	adb := tools.ADB()
	scrcpy := tools.Scrcpy()
	c.android.UpdateTools(adb, scrcpy)
	c.ios.UpdateTools(tools.IDeviceID(), tools.IDeviceInfo(), tools.PyMobile(), tools.UxPlay())
	c.androidConn.ADB = adb
	c.driversToolsGen = gen
	c.mu.Unlock()
}

func (c *Core) dependencyManager() *deps.Manager {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.deps == nil {
		dir := ""
		if c.cfg != nil && c.cfg.Dir != "" {
			dir = filepath.Join(c.cfg.Dir, "tools")
		}
		c.deps = deps.NewManager(dir)
	}
	return c.deps
}

// AutoInstallDependencies starts background provisioning of missing host
// dependencies using the supplied lifetime context (normally the daemon's).
func (c *Core) AutoInstallDependencies(ctx context.Context) {
	c.dependencyManager().Start(ctx, false)
}

// StartDependencyInstall triggers a retry pass for missing/failed dependencies
// and returns false if a pass is already running.
func (c *Core) StartDependencyInstall() bool {
	return c.dependencyManager().Start(context.Background(), true)
}

// DependenciesStatus reports the live dependency installer state.
func (c *Core) DependenciesStatus() model.Dependencies {
	return c.dependencyManager().Snapshot(c.toolStatus(false))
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
	c.syncToolPaths()
	c.discoverMu.Lock()
	defer c.discoverMu.Unlock()
	c.mu.Lock()
	if !force && time.Since(c.lastDiscover) < 3*time.Second {
		out := append([]model.Device(nil), c.devices...)
		c.mu.Unlock()
		return out
	}
	c.mu.Unlock()

	type result struct {
		devices []model.Device
		err     error
	}
	androidCh := make(chan result, 1)
	iosCh := make(chan result, 1)
	go func() {
		d, err := c.android.Discover(ctx)
		androidCh <- result{d, err}
	}()
	go func() {
		d, err := c.ios.Discover(ctx)
		iosCh <- result{d, err}
	}()
	androidRes := <-androidCh
	iosRes := <-iosCh
	if ctx.Err() != nil {
		c.mu.Lock()
		out := append([]model.Device(nil), c.devices...)
		c.mu.Unlock()
		return out
	}
	anySuccess := androidRes.err == nil || iosRes.err == nil
	if !anySuccess {
		c.mu.Lock()
		out := append([]model.Device(nil), c.devices...)
		c.mu.Unlock()
		return out
	}
	c.mu.Lock()
	if androidRes.err == nil {
		c.androidDevices = androidRes.devices
	}
	if iosRes.err == nil {
		c.iosDevices = iosRes.devices
	}
	devices := append(append([]model.Device(nil), c.androidDevices...), c.iosDevices...)
	if devices == nil {
		devices = []model.Device{}
	}
	for i := range devices {
		c.applyFeatureToggles(&devices[i])
	}
	// Prefer the USB entry when the same phone is also reachable over Wi-Fi,
	// but only if the USB entry is actually online (a stale/offline/unauthorized
	// USB row must not hide a working wireless connection).
	usbKeys := map[string]bool{}
	for _, d := range devices {
		if d.Transport == model.TransportUSB && d.State == model.StateOnline {
			key := d.Driver + "|" + strings.ToLower(d.Name)
			if d.Driver == model.DriverIOS {
				key = "ios|" + d.Serial
			}
			usbKeys[key] = true
		}
	}
	if len(usbKeys) > 0 {
		filtered := devices[:0]
		for _, d := range devices {
			if d.Transport == model.TransportWiFi {
				key := d.Driver + "|" + strings.ToLower(d.Name)
				if d.Driver == model.DriverIOS {
					key = "ios|" + d.Serial
				}
				if usbKeys[key] {
					continue
				}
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
	c.devices = append([]model.Device(nil), devices...)
	c.lastDiscover = time.Now()
	c.mu.Unlock()
	c.refreshRememberedObserved(devices)
	return append([]model.Device(nil), devices...)
}

func (c *Core) toolStatus(refresh bool) model.Tools {
	c.syncToolPaths()
	c.mu.Lock()
	depsGen := uint64(0)
	if c.deps != nil {
		depsGen = c.deps.Generation()
	}
	if !refresh && !c.toolsAt.IsZero() && time.Since(c.toolsAt) < 30*time.Second && c.toolsDepsGen == depsGen {
		t := c.toolsCache
		c.mu.Unlock()
		return t
	}
	c.mu.Unlock()
	t := tools.Status()
	c.mu.Lock()
	c.toolsCache = t
	c.toolsAt = time.Now()
	c.toolsDepsGen = depsGen
	c.mu.Unlock()
	return t
}

func (c *Core) State(ctx context.Context, force bool) model.State {
	devices := c.Devices(ctx, force)
	t := c.toolStatus(force)
	remembered := c.rememberedDevices()
	mdns := c.mdnsServices(ctx)
	c.mu.Lock()
	mdnsErr := c.mdnsError
	c.mu.Unlock()
	return model.State{
		Devices:  devices,
		Sessions: c.ListSessions(),
		Platform: t.Platform,
		Version:  Version,
		Tools:    t,
		Discovery: model.Discovery{
			MDNS:      mdns,
			MDNSError: mdnsErr,
		},
		SavedEndpoints: c.savedEndpointsState(remembered),
		Remembered:     rememberedToState(remembered),
		Dependencies:   c.dependencyManager().Snapshot(t),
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

func (c *Core) Apps(ctx context.Context, id string, all bool) ([]model.App, int, error) {
	if err := requireFeature(c.features().Apps, "App drawer"); err != nil {
		return nil, 0, err
	}
	dev, err := c.deviceByID(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	if dev.State != model.StateOnline {
		return nil, 0, fmt.Errorf("device is %s; accept the debugging/trust prompt on the phone", dev.State)
	}
	if dev.Driver == model.DriverIOS {
		if !c.features().IOSCoreDevice {
			return nil, 0, errors.New("iOS CoreDevice features are disabled in Settings → Features")
		}
		apps, err := c.ios.Apps(ctx, dev.Serial)
		if err != nil {
			return nil, 0, err
		}
		if !all {
			filtered := make([]model.App, 0, len(apps))
			for _, app := range apps {
				if !app.System {
					filtered = append(filtered, app)
				}
			}
			if len(filtered) > 0 {
				return filtered, 0, nil
			}
		}
		return apps, 0, nil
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
	c.syncToolPaths()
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
	msg, err := c.androidConnect().Connect(ctx, addr)
	if err != nil {
		return "", err
	}
	_ = c.addSaved(addr)
	c.rememberAndroid(addr, "", "")
	c.Devices(ctx, true)
	return msg, nil
}

func (c *Core) Disconnect(ctx context.Context, deviceID string) error {
	dev, err := c.deviceByID(ctx, deviceID)
	if err != nil {
		return err
	}
	if dev.Driver == model.DriverAndroid && dev.Transport == model.TransportWiFi {
		if err := c.androidConnect().Disconnect(ctx, dev.Address); err != nil {
			return err
		}
		_ = c.removeSaved(dev.Address)
		host := endpointHost(dev.Address)
		if c.remembered.Path != "" {
			c.rememberedMu.Lock()
			_, _ = c.remembered.Remove("", dev.Address, host)
			c.rememberedMu.Unlock()
		}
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
	c.syncToolPaths()
	if c.android.ADBPath() == "" {
		return "", "", errors.New("adb is not installed or not on PATH")
	}
	pairCtx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	paired, connected, err := c.androidConnect().PairAndConnect(pairCtx, host, port, code, 8*time.Second)
	if paired != "" {
		// Persist the paired phone even if mDNS/connect could not find its
		// wireless-debugging port yet. ReconnectSaved resolves the port from
		// the host later, and the user can also enter it via Direct connect.
		if connected != "" {
			_ = c.addSaved(connected)
			c.rememberAndroid(connected, host, "")
			c.Devices(ctx, true)
			for _, d := range c.Devices(ctx, false) {
				if d.Driver == model.DriverAndroid && (d.Address == connected || d.Serial == connected) {
					c.rememberAndroid(connected, host, d.Name)
					break
				}
			}
		} else {
			c.rememberAndroid("", host, "")
		}
	}
	if err != nil {
		return paired, connected, err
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

type reconnectTarget struct {
	host      string
	endpoints []string
	legacy    []string
	record    *connect.SavedDevice
}

func (t *reconnectTarget) addEndpoint(ep string) bool {
	ep = strings.TrimSpace(ep)
	if ep == "" {
		return false
	}
	for _, existing := range t.endpoints {
		if existing == ep {
			return false
		}
	}
	t.endpoints = append(t.endpoints, ep)
	return true
}

// ReconnectSaved tries remembered Android wireless endpoints that are not
// currently online. If a phone's saved wireless-debugging port changed after a
// reboot, it also resolves the saved host through current mDNS connect
// services and updates the remembered endpoint. Safe to call periodically;
// concurrent callers skip instead of queueing so Refresh stays responsive.
func (c *Core) ReconnectSaved(ctx context.Context) {
	if !c.features().Wireless {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if !c.reconnectMu.TryLock() {
		return
	}
	defer c.reconnectMu.Unlock()

	online := map[string]bool{}
	for _, d := range c.Devices(ctx, false) {
		if d.Driver == model.DriverAndroid && d.Transport == model.TransportWiFi {
			if canonical, err := validateAddress(d.Address); err == nil {
				online[canonical] = true
			}
			if canonical, err := validateAddress(d.Serial); err == nil {
				online[canonical] = true
			}
		}
	}
	saved := c.savedList()
	remembered := c.rememberedDevices()
	if len(saved) == 0 && len(remembered) == 0 {
		return
	}

	targetsByHost := map[string]*reconnectTarget{}
	targetFor := func(host string) *reconnectTarget {
		host = strings.ToLower(strings.TrimSpace(host))
		if t, ok := targetsByHost[host]; ok {
			return t
		}
		t := &reconnectTarget{host: host}
		targetsByHost[host] = t
		return t
	}
	for _, raw := range saved {
		ep, err := validateAddress(raw)
		if err != nil {
			continue
		}
		host := savedEndpointHost(ep)
		if host == "" {
			continue
		}
		t := targetFor(host)
		t.legacy = append(t.legacy, ep)
		if !online[ep] {
			t.addEndpoint(ep)
		}
	}
	for i := range remembered {
		rec := remembered[i]
		if rec.Driver != model.DriverAndroid {
			continue
		}
		host := strings.ToLower(strings.TrimSpace(rec.Host))
		if host == "" {
			host = endpointHost(rec.Address)
		}
		if host == "" {
			continue
		}
		t := targetFor(host)
		recCopy := rec
		t.record = &recCopy
		if rec.Address != "" {
			if ep, err := validateAddress(rec.Address); err == nil && !online[ep] {
				t.addEndpoint(ep)
			}
		}
	}

	var targets []*reconnectTarget
	needReconnect := false
	for _, t := range targetsByHost {
		if len(t.endpoints) == 0 && t.record == nil {
			continue
		}
		// If a remembered record's address is already online, nothing to do.
		if t.record != nil && t.record.Address != "" && online[t.record.Address] {
			continue
		}
		if len(t.endpoints) > 0 || t.record != nil {
			needReconnect = true
		}
		targets = append(targets, t)
	}
	if !needReconnect {
		return
	}

	// Cache mDNS connect services so a stale save/host-only record can be
	// resolved to the phone's current wireless-debugging port on same host.
	mdnsByHost := map[string][]string{}
	mdnsCtx, mdnsCancel := context.WithTimeout(ctx, 1800*time.Millisecond)
	if svcs, err := c.androidConnect().DiscoverMDNSFallback(mdnsCtx); err == nil {
		for _, svc := range svcs {
			if !strings.Contains(strings.ToLower(svc.Type), "_adb-tls-connect") {
				continue
			}
			host := strings.ToLower(savedEndpointHost(svc.Address))
			if host == "" {
				continue
			}
			mdnsByHost[host] = append(mdnsByHost[host], svc.Address)
		}
	}
	mdnsCancel()

	type attemptResult struct {
		target   *reconnectTarget
		endpoint string
		ok       bool
	}
	results := make([]attemptResult, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		go func(i int, t *reconnectTarget) {
			defer wg.Done()
			try := func(addr string) bool {
				if addr == "" {
					return false
				}
				if online[addr] {
					results[i] = attemptResult{target: t, endpoint: addr, ok: true}
					return true
				}
				attemptCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
				_, err := c.androidConnect().Connect(attemptCtx, addr)
				cancel()
				return err == nil
			}
			for _, ep := range t.endpoints {
				if try(ep) {
					results[i] = attemptResult{target: t, endpoint: ep, ok: true}
					return
				}
			}
			for _, candidate := range mdnsByHost[t.host] {
				canonical, err := validateAddress(candidate)
				if err != nil {
					continue
				}
				if try(canonical) {
					results[i] = attemptResult{target: t, endpoint: canonical, ok: true}
					return
				}
			}
		}(i, t)
	}
	wg.Wait()

	changed := false
	for _, res := range results {
		if !res.ok || res.endpoint == "" {
			continue
		}
		t := res.target
		for _, old := range t.legacy {
			if old != res.endpoint {
				_ = c.removeSaved(old)
			}
		}
		if t.record != nil && t.record.Address != "" && t.record.Address != res.endpoint {
			_ = c.removeSaved(t.record.Address)
		}
		_ = c.addSaved(res.endpoint)
		host := t.host
		if host == "" {
			host = endpointHost(res.endpoint)
		}
		name := ""
		if t.record != nil {
			name = t.record.Name
		}
		c.rememberAndroid(res.endpoint, host, name)
		changed = true
	}
	if changed {
		c.Devices(ctx, true)
	}
}
