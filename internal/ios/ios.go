// Package ios implements PhoneGlide's iOS driver. Discovery and metadata work
// on any iOS version through usbmuxd. Live mirroring/control targets iOS 27+
// CoreDevice services via pymobiledevice3; AirPlay via UxPlay is a passive
// fallback for older phones.
package ios

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alikhan37544/phoneglide/internal/model"
)

type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if ctx.Err() != nil {
		return out.Bytes(), ctx.Err()
	}
	return out.Bytes(), err
}

type cachedInfo struct {
	info    Info
	expires time.Time
}

type Info struct {
	UDID       string `json:"Identifier"`
	Name       string `json:"DeviceName"`
	Version    string `json:"ProductVersion"`
	Product    string `json:"ProductType"`
	Connection string `json:"ConnectionType"`
}

type Driver struct {
	IDeviceID   string
	IDeviceInfo string
	PyMobile    string
	UxPlay      string
	Runner      Runner

	mu    sync.Mutex
	cache map[string]cachedInfo
}

func New(ideviceID, ideviceInfo, pyMobile, uxplay string) *Driver {
	return &Driver{
		IDeviceID:   ideviceID,
		IDeviceInfo: ideviceInfo,
		PyMobile:    pyMobile,
		UxPlay:      uxplay,
		Runner:      ExecRunner{},
		cache:       map[string]cachedInfo{},
	}
}

func (d *Driver) run(ctx context.Context, bin string, args ...string) ([]byte, error) {
	if bin == "" {
		return nil, errors.New("tool not installed")
	}
	return d.Runner.Run(ctx, bin, args...)
}

func ParseVersion(v string) (int, int) {
	parts := strings.Split(strings.TrimSpace(v), ".")
	major, _ := strconv.Atoi(parts[0])
	minor := 0
	if len(parts) > 1 {
		minor, _ = strconv.Atoi(parts[1])
	}
	return major, minor
}

func SupportsCoreDeviceMirror(version string) bool {
	major, _ := ParseVersion(version)
	return major >= 27
}

func ParsePyMobileList(output string) []Info {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return nil
	}
	var infos []Info
	if err := json.Unmarshal([]byte(trimmed), &infos); err == nil {
		return infos
	}
	// Newer CLIs may wrap the list in an object.
	var wrapped struct {
		Devices []Info `json:"devices"`
		Result  []Info `json:"result"`
	}
	if err := json.Unmarshal([]byte(trimmed), &wrapped); err == nil {
		if len(wrapped.Devices) > 0 {
			return wrapped.Devices
		}
		return wrapped.Result
	}
	return nil
}

func (d *Driver) discoverPyMobile(ctx context.Context) ([]Info, error) {
	if d.PyMobile == "" {
		return nil, errors.New("pymobiledevice3 not installed")
	}
	out, err := d.run(ctx, d.PyMobile, "usbmux", "list")
	if err != nil {
		return nil, err
	}
	return ParsePyMobileList(string(out)), nil
}

func (d *Driver) discoverLibIMobile(ctx context.Context) ([]Info, error) {
	if d.IDeviceID == "" {
		return nil, errors.New("idevice_id not installed")
	}
	out, err := d.run(ctx, d.IDeviceID, "-l")
	if err != nil {
		return nil, err
	}
	var infos []Info
	seen := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		udid := strings.TrimSpace(line)
		if udid == "" || strings.HasPrefix(udid, "No device") || seen[udid] {
			continue
		}
		seen[udid] = true
		info := Info{UDID: udid, Connection: "USB"}
		if d.IDeviceInfo != "" {
			for _, kv := range [][2]string{{"DeviceName", "name"}, {"ProductVersion", "version"}, {"ProductType", "product"}} {
				if val, err := d.run(ctx, d.IDeviceInfo, "-u", udid, "-k", kv[0]); err == nil {
					v := strings.TrimSpace(string(val))
					switch kv[1] {
					case "name":
						info.Name = v
					case "version":
						info.Version = v
					case "product":
						info.Product = v
					}
				}
			}
		}
		infos = append(infos, info)
	}
	return infos, nil
}

func transportFromConnection(connection string) string {
	switch strings.ToLower(strings.TrimSpace(connection)) {
	case "usb":
		return model.TransportUSB
	case "network", "wifi", "wi-fi":
		return model.TransportWiFi
	default:
		return model.TransportUSB
	}
}

func (d *Driver) Discover(ctx context.Context) ([]model.Device, error) {
	infos, err := d.discoverPyMobile(ctx)
	if err != nil || len(infos) == 0 {
		if libInfos, libErr := d.discoverLibIMobile(ctx); libErr == nil && len(libInfos) > 0 {
			infos = libInfos
			err = nil
		}
	}
	if err != nil {
		return nil, err
	}
	devices := make([]model.Device, 0, len(infos))
	seen := map[string]bool{}
	for _, info := range infos {
		if info.UDID == "" || seen[info.UDID] {
			continue
		}
		seen[info.UDID] = true
		version := info.Version
		if version == "" {
			version = d.version(ctx, info.UDID)
		}
		name := info.Name
		if name == "" {
			name = "iPhone"
		}
		modelName := info.Product
		if modelName == "" {
			modelName = "iPhone"
		}
		transport := transportFromConnection(info.Connection)
		dev := model.Device{
			ID:        "ios:" + info.UDID,
			Driver:    model.DriverIOS,
			Name:      name,
			Model:     modelName,
			OS:        "iOS " + version,
			Serial:    info.UDID,
			Transport: transport,
			Address:   info.UDID,
			State:     model.StateOnline,
			Battery:   -1,
			Capabilities: model.Capabilities{
				Wireless:  true,
				Bluetooth: true, // host Bluetooth bootstrap; not used for iOS mirroring
				Notes:     []string{},
			},
		}
		major, _ := ParseVersion(version)
		if major >= 27 && d.PyMobile != "" {
			dev.Capabilities.Mirror = true
			dev.Capabilities.Control = true
			dev.Capabilities.Audio = true
			dev.Capabilities.Apps = true
			dev.Capabilities.Clipboard = true
			dev.Capabilities.Screenshot = true
			dev.Capabilities.Notes = append(dev.Capabilities.Notes,
				"iOS 27+ CoreDevice: requires Developer Mode and a mounted Developer Disk Image; USB is the reliable transport")
		} else if d.UxPlay != "" {
			dev.Capabilities.Notes = append(dev.Capabilities.Notes,
				"Live CoreDevice mirroring needs iOS 27+. AirPlay fallback is available via UxPlay (passive, no remote control)")
		} else {
			dev.Capabilities.Notes = append(dev.Capabilities.Notes,
				"Live CoreDevice mirroring needs iOS 27+ and pymobiledevice3; install uxplay for passive AirPlay mirroring on older iOS")
		}
		if dev.Capabilities.Mirror {
			dev.Capabilities.Notes = append(dev.Capabilities.Notes,
				"Apps launch on the iPhone's single display; iOS does not allow separate per-app virtual windows")
		}
		devices = append(devices, dev)
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].ID < devices[j].ID })
	return devices, nil
}

func (d *Driver) version(ctx context.Context, udid string) string {
	if d.IDeviceInfo == "" {
		return ""
	}
	out, err := d.run(ctx, d.IDeviceInfo, "-u", udid, "-k", "ProductVersion")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (d *Driver) Detail(ctx context.Context, udid string) (map[string]string, error) {
	detail := map[string]string{}
	if d.IDeviceInfo != "" {
		keys := []string{"DeviceName", "ProductType", "ProductVersion", "BuildVersion", "SerialNumber", "UniqueDeviceID", "BatteryCurrentCapacity", "WiFiAddress"}
		for _, key := range keys {
			out, err := d.run(ctx, d.IDeviceInfo, "-u", udid, "-k", key)
			if err != nil {
				continue
			}
			if v := strings.TrimSpace(string(out)); v != "" {
				detail[key] = v
			}
		}
	}
	if len(detail) == 0 && d.PyMobile != "" {
		infos, err := d.discoverPyMobile(ctx)
		if err == nil {
			for _, info := range infos {
				if info.UDID == udid {
					detail["DeviceName"] = info.Name
					detail["ProductType"] = info.Product
					detail["ProductVersion"] = info.Version
					detail["ConnectionType"] = info.Connection
				}
			}
		}
	}
	if len(detail) == 0 {
		return nil, fmt.Errorf("no details available for iOS device %s", udid)
	}
	return detail, nil
}

func (d *Driver) MirrorCommand(udid string, port int, noAudio bool) (string, []string, error) {
	if d.PyMobile == "" {
		return "", nil, errors.New("pymobiledevice3 is not installed; install it to mirror iOS 27+ devices")
	}
	if port <= 0 {
		return "", nil, errors.New("invalid viewer port")
	}
	args := []string{"developer", "core-device", "display", "serve-web", "--udid", udid, "--bind", "127.0.0.1", "--http-port", strconv.Itoa(port)}
	if noAudio {
		args = append(args, "--no-audio")
	}
	return d.PyMobile, args, nil
}

// NativeMirrorCommand starts pymobiledevice3's RFB server, which decodes the
// CoreDevice HEVC stream on the host (VideoToolbox on macOS, libav elsewhere)
// and serves Raw BGRA frames. PhoneGlide's built-in viewer consumes this, so
// browsers never need HEVC WebCodecs support.
func (d *Driver) NativeMirrorCommand(udid string, port int) (string, []string, error) {
	if d.PyMobile == "" {
		return "", nil, errors.New("pymobiledevice3 is not installed; install it for iOS 27+ CoreDevice features")
	}
	if port <= 0 {
		return "", nil, errors.New("invalid viewer port")
	}
	args := []string{
		"developer", "core-device", "display", "serve-vnc",
		"--udid", udid,
		"--bind", "127.0.0.1",
		"--port", strconv.Itoa(port),
		"--decoder", "auto",
	}
	return d.PyMobile, args, nil
}

func (d *Driver) AirPlayCommand(title string) (string, []string, error) {
	if d.UxPlay == "" {
		return "", nil, errors.New("uxplay is not installed; install UxPlay for AirPlay mirroring on older iPhones")
	}
	if title == "" {
		title = "PhoneGlide"
	}
	return d.UxPlay, []string{"-n", title, "-vsync", "no"}, nil
}

// ---- iOS 27+ CoreDevice features ----

func (d *Driver) coreDevice(ctx context.Context, udid string, args ...string) ([]byte, error) {
	if d.PyMobile == "" {
		return nil, errors.New("pymobiledevice3 is not installed; install it for iOS 27+ CoreDevice features")
	}
	full := append([]string{"developer", "core-device"}, args...)
	full = append(full, "--udid", udid)
	return d.run(ctx, d.PyMobile, full...)
}

func stringValue(v any) string {
	switch value := v.(type) {
	case string:
		return value
	case map[string]any:
		for _, k := range []string{"_0", "string", "value"} {
			if s, ok := value[k].(string); ok {
				return s
			}
		}
	}
	return ""
}

func firstString(m map[string]any, keys ...string) string {
	for _, key := range keys {
		if v, ok := m[key]; ok {
			if s := stringValue(v); s != "" {
				return s
			}
		}
	}
	return ""
}

// ParseAppsJSON extracts bundle IDs and display names from CoreDevice list-apps
// output. The exact schema is private and varies between iOS/Xcode builds, so
// several common key spellings are accepted.
func ParseAppsJSON(output string) []model.App {
	trimmed := strings.TrimSpace(output)
	var raw []map[string]any
	if err := json.Unmarshal([]byte(trimmed), &raw); err != nil {
		// Some versions print one JSON object per line.
		for _, line := range strings.Split(trimmed, "\n") {
			var item map[string]any
			if json.Unmarshal([]byte(strings.TrimSpace(line)), &item) == nil && item != nil {
				raw = append(raw, item)
			}
		}
	}
	seen := map[string]bool{}
	apps := make([]model.App, 0, len(raw))
	for _, item := range raw {
		bundle := firstString(item, "bundleIdentifier", "bundleIdentifierString", "BundleIdentifier", "CFBundleIdentifier", "identifier", "id")
		if bundle == "" || seen[bundle] {
			continue
		}
		seen[bundle] = true
		label := firstString(item, "displayName", "localizedName", "name", "CFBundleDisplayName", "bundleDisplayName", "applicationName")
		if label == "" {
			label = bundle
		}
		system := false
		if t := firstString(item, "applicationType", "type", "bundleType"); t != "" {
			system = !strings.EqualFold(t, "User") && !strings.EqualFold(t, "user")
		}
		if v, ok := item["isSystem"].(bool); ok {
			system = v
		}
		apps = append(apps, model.App{Package: bundle, Label: label, System: system})
	}
	// Prefer launchable user apps first, then sort by label.
	sort.SliceStable(apps, func(i, j int) bool {
		if apps[i].System != apps[j].System {
			return !apps[i].System
		}
		return strings.ToLower(apps[i].Label) < strings.ToLower(apps[j].Label)
	})
	return apps
}

func (d *Driver) Apps(ctx context.Context, udid string) ([]model.App, error) {
	out, err := d.coreDevice(ctx, udid, "list-apps")
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("iOS CoreDevice app listing failed (needs Developer Mode + mounted Developer Disk Image): %s", msg)
	}
	return ParseAppsJSON(string(out)), nil
}

var bundleRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

func (d *Driver) LaunchApp(ctx context.Context, udid, bundle string) (string, error) {
	if len(bundle) > 255 || !bundleRe.MatchString(bundle) {
		return "", errors.New("invalid iOS bundle identifier")
	}
	out, err := d.coreDevice(ctx, udid, "launch-application", bundle)
	msg := strings.TrimSpace(string(out))
	if err != nil {
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("iOS app launch failed: %s", msg)
	}
	return msg, nil
}

func (d *Driver) ClipboardGet(ctx context.Context, udid string) (string, error) {
	out, err := d.coreDevice(ctx, udid, "paste")
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("iOS clipboard read failed: %s", msg)
	}
	return string(out), nil
}

func (d *Driver) ClipboardSet(ctx context.Context, udid, text string) error {
	if d.PyMobile == "" {
		return errors.New("pymobiledevice3 is not installed; install it for iOS 27+ CoreDevice features")
	}
	cmd := exec.CommandContext(ctx, d.PyMobile, "developer", "core-device", "copy", "--udid", udid)
	cmd.Stdin = strings.NewReader(text)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("iOS clipboard write failed: %s", msg)
	}
	return nil
}

// Orientation returns the primary display's current orientation label
// ("rot0", "rot90", "rot180", "rot270") from CoreDevice display info.
func (d *Driver) Orientation(ctx context.Context, udid string) (string, error) {
	out, err := d.coreDevice(ctx, udid, "get-display-info")
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("iOS display info failed: %s", msg)
	}
	var parsed struct {
		Displays []map[string]any `json:"displays"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return "", fmt.Errorf("invalid iOS display info: %w", err)
	}
	choose := func(match func(map[string]any) bool) map[string]any {
		for _, d := range parsed.Displays {
			if match(d) {
				return d
			}
		}
		return nil
	}
	disp := choose(func(m map[string]any) bool { v, _ := m["current"].(bool); return v })
	if disp == nil {
		disp = choose(func(m map[string]any) bool { v, _ := m["primary"].(bool); return v })
	}
	if disp == nil && len(parsed.Displays) > 0 {
		disp = parsed.Displays[0]
	}
	if disp == nil {
		return "rot0", nil
	}
	orient, _ := disp["currentOrientation"].(string)
	switch orient {
	case "rot0", "rot90", "rot180", "rot270":
		return orient, nil
	default:
		return "rot0", nil
	}
}

func (d *Driver) Screenshot(ctx context.Context, udid string) ([]byte, error) {
	if d.PyMobile == "" {
		return nil, errors.New("pymobiledevice3 is not installed; install it for iOS 27+ CoreDevice features")
	}
	tmp, err := os.CreateTemp("", "phoneglide-ios-shot-*.png")
	if err != nil {
		return nil, errors.New("cannot stage iOS screenshot")
	}
	name := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(name)
	args := []string{"developer", "core-device", "screen-capture", "screenshot", name, "--udid", udid}
	out, err := d.run(ctx, d.PyMobile, args...)
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("iOS screenshot failed: %s", msg)
	}
	data, err := os.ReadFile(name)
	if err != nil || len(data) == 0 {
		return nil, errors.New("iOS screenshot produced no image")
	}
	return data, nil
}
