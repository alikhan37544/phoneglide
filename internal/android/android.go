// Package android implements the PhoneGlide Android driver on top of adb and scrcpy.
package android

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alikhan37544/phoneglide/internal/model"
	"github.com/alikhan37544/phoneglide/internal/winproc"
)

type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	winproc.Configure(cmd, false)
	var out limitedBuffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if ctx.Err() != nil {
		return out.Bytes(), ctx.Err()
	}
	return out.Bytes(), err
}

type limitedBuffer struct {
	bytes.Buffer
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	const max = 1 << 20
	original := len(p)
	if left := max - b.Len(); left > 0 {
		if len(p) > left {
			p = p[:left]
		}
		_, _ = b.Buffer.Write(p)
	}
	return original, nil
}

type cachedMeta struct {
	meta    deviceMeta
	expires time.Time
}

type deviceMeta struct {
	name     string
	model    string
	osName   string
	sdk      int
	battery  int
	manufact string
}

type Driver struct {
	adbPath    string
	scrcpyPath string
	Runner     Runner

	toolsMu sync.RWMutex

	mu    sync.Mutex
	cache map[string]cachedMeta

	labelsMu    sync.Mutex
	labels      map[string]labelCacheEntry
	labelJobs   map[string]bool
	labelRetry  map[string]time.Time
	labelSaveMu sync.Mutex

	orientationMu    sync.Mutex
	orientationCache map[string]cachedOrientation
}

func New(adb, scrcpy string) *Driver {
	d := &Driver{adbPath: adb, scrcpyPath: scrcpy, Runner: ExecRunner{}, cache: map[string]cachedMeta{}, labels: map[string]labelCacheEntry{}, labelJobs: map[string]bool{}, labelRetry: map[string]time.Time{}, orientationCache: map[string]cachedOrientation{}}
	d.loadLabelCache()
	return d
}

// UpdateTools refreshes resolved tool paths after runtime dependency
// installation without recreating the driver.
func (d *Driver) UpdateTools(adb, scrcpy string) {
	d.toolsMu.Lock()
	d.adbPath = adb
	d.scrcpyPath = scrcpy
	d.toolsMu.Unlock()
}

func (d *Driver) ADBPath() string {
	d.toolsMu.RLock()
	defer d.toolsMu.RUnlock()
	return d.adbPath
}

func (d *Driver) ScrcpyPath() string {
	d.toolsMu.RLock()
	defer d.toolsMu.RUnlock()
	return d.scrcpyPath
}

func (d *Driver) adb(ctx context.Context, args ...string) ([]byte, error) {
	adb := d.ADBPath()
	if adb == "" {
		return nil, errors.New("adb is not installed or not on PATH")
	}
	out, err := d.Runner.Run(ctx, adb, args...)
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return out, fmt.Errorf("adb %s: %s", strings.Join(args, " "), msg)
	}
	return out, nil
}

func (d *Driver) shell(ctx context.Context, serial, command string) ([]byte, error) {
	return d.adb(ctx, "-s", serial, "shell", command)
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// RawDevice is one parsed line of `adb devices -l`.
type RawDevice struct {
	Serial    string
	State     string
	Model     string
	Product   string
	Device    string
	Transport string
	Fields    map[string]string
}

func ParseDevices(output string) []RawDevice {
	devices := make([]RawDevice, 0)
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "* daemon") || strings.HasPrefix(line, "adb server") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		// "no permissions" appears as a multi-word state.
		if strings.HasPrefix(strings.Join(fields[1:], " "), "no permissions") {
			continue
		}
		raw := RawDevice{Serial: fields[0], State: fields[1], Fields: map[string]string{}}
		for _, field := range fields[2:] {
			if k, v, ok := strings.Cut(field, ":"); ok {
				raw.Fields[k] = v
				switch k {
				case "model":
					raw.Model = v
				case "product":
					raw.Product = v
				case "device":
					raw.Device = v
				}
			}
		}
		if strings.Contains(raw.Serial, ":") {
			raw.Transport = model.TransportWiFi
		} else {
			raw.Transport = model.TransportUSB
		}
		devices = append(devices, raw)
	}
	return devices
}

var batteryRe = regexp.MustCompile(`(?m)^\s*level:\s*(\d+)`)

func ParseMetaOutput(output string) deviceMeta {
	lines := strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n")
	clean := make([]string, 0, len(lines))
	for _, line := range lines {
		clean = append(clean, strings.TrimSpace(line))
	}
	get := func(i int) string {
		if i < len(clean) {
			return clean[i]
		}
		return ""
	}
	meta := deviceMeta{
		name:    get(0),
		model:   get(1),
		osName:  get(2),
		battery: -1,
	}
	meta.manufact = get(4)
	meta.sdk, _ = strconv.Atoi(get(3))
	if m := batteryRe.FindStringSubmatch(output); len(m) == 2 {
		meta.battery, _ = strconv.Atoi(m[1])
	}
	if meta.name == "null" || strings.EqualFold(meta.name, "unknown") {
		meta.name = ""
	}
	return meta
}

func (d *Driver) meta(ctx context.Context, serial string) deviceMeta {
	d.mu.Lock()
	if cached, ok := d.cache[serial]; ok && time.Now().Before(cached.expires) && d.cache != nil {
		meta := cached.meta
		d.mu.Unlock()
		return meta
	}
	d.mu.Unlock()

	command := "settings get global device_name; getprop ro.product.model; getprop ro.build.version.release; " +
		"getprop ro.build.version.sdk; getprop ro.product.manufacturer; dumpsys battery | grep -m1 '  level:'"
	mctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	out, err := d.shell(mctx, serial, command)
	cancel()
	meta := ParseMetaOutput(string(out))
	if err != nil && len(bytes.TrimSpace(out)) == 0 {
		return meta
	}
	if meta.osName == "" {
		meta.osName = "Android"
	}
	d.mu.Lock()
	if d.cache == nil {
		d.cache = map[string]cachedMeta{}
	}
	d.cache[serial] = cachedMeta{meta: meta, expires: time.Now().Add(30 * time.Second)}
	d.mu.Unlock()
	return meta
}

func (d *Driver) Discover(ctx context.Context) ([]model.Device, error) {
	if d.ADBPath() == "" {
		return nil, errors.New("adb is not installed or not on PATH")
	}
	dctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	ctx = dctx
	out, err := d.adb(ctx, "devices", "-l")
	if err != nil {
		return nil, err
	}
	raws := ParseDevices(string(out))
	devices := make([]model.Device, 0, len(raws))
	for _, raw := range raws {
		state := model.StateOnline
		switch raw.State {
		case "device":
			state = model.StateOnline
		case "unauthorized":
			state = model.StateUnauthorized
		case "offline":
			state = model.StateOffline
		default:
			state = model.StatePairing
		}
		dev := model.Device{
			ID:        "android:" + raw.Serial,
			Driver:    model.DriverAndroid,
			Name:      raw.Model,
			Model:     raw.Model,
			OS:        "Android",
			Serial:    raw.Serial,
			Transport: raw.Transport,
			Address:   raw.Serial,
			State:     state,
			Battery:   -1,
		}
		if strings.Contains(raw.Serial, ":") {
			dev.Address = raw.Serial
		}
		if raw.Model == "" {
			dev.Name = raw.Serial
			dev.Model = raw.Device
		}
		online := state == model.StateOnline
		dev.Capabilities = model.Capabilities{
			Mirror:         online,
			Control:        online,
			Apps:           online,
			Files:          online,
			Wireless:       true,
			Bluetooth:      true,
			Screenshot:     online,
			MultiWindow:    true,
			VirtualDisplay: true,
			Audio:          true,
			Notes:          []string{"Requires USB debugging (or wireless debugging)"},
		}
		if !online {
			dev.Capabilities.Mirror = false
			dev.Capabilities.Control = false
			dev.Capabilities.Apps = false
			dev.Capabilities.Files = false
			dev.Capabilities.Screenshot = false
			dev.Capabilities.MultiWindow = false
			dev.Capabilities.VirtualDisplay = false
			dev.Capabilities.Audio = false
			if raw.State == "unauthorized" {
				dev.Name = "Unauthorized device"
				dev.Capabilities.Notes = []string{"Accept the USB debugging RSA prompt on the phone, then Refresh"}
			}
		} else {
			meta := d.meta(ctx, raw.Serial)
			if meta.name != "" {
				dev.Name = meta.name
			} else if meta.manufact != "" && meta.model != "" {
				dev.Name = meta.manufact + " " + meta.model
			}
			if meta.model != "" {
				dev.Model = meta.model
			}
			if meta.osName != "" {
				dev.OS = "Android " + meta.osName
			}
			dev.Battery = meta.battery
			if meta.sdk > 0 && meta.sdk < 29 {
				dev.Capabilities.MultiWindow = false
				dev.Capabilities.VirtualDisplay = false
				dev.Capabilities.Notes = append(dev.Capabilities.Notes, "Virtual displays need Android 10 (API 29)+")
			}
			if meta.sdk > 0 && meta.sdk < 30 {
				dev.Capabilities.Audio = false
			}
		}
		devices = append(devices, dev)
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].ID < devices[j].ID })
	return devices, nil
}

func (d *Driver) Detail(ctx context.Context, serial string) (map[string]string, error) {
	command := "getprop ro.product.model; getprop ro.product.manufacturer; getprop ro.build.version.release; " +
		"getprop ro.build.version.sdk; getprop ro.product.cpu.abi; getprop ro.serialno; getprop ro.build.display.id"
	out, err := d.shell(ctx, serial, command)
	lines := strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n")
	get := func(i int) string {
		if i < len(lines) {
			return strings.TrimSpace(lines[i])
		}
		return ""
	}
	detail := map[string]string{
		"manufacturer": get(1),
		"android":      get(2),
		"sdk":          get(3),
		"abi":          get(4),
		"hardware_id":  get(5),
		"build":        get(6),
	}
	if err != nil && len(bytes.TrimSpace(out)) == 0 {
		return nil, err
	}
	return detail, nil
}

func ParsePackages(output string) []string {
	seen := map[string]bool{}
	var packages []string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "package:") {
			continue
		}
		pkg := strings.TrimSpace(strings.TrimPrefix(line, "package:"))
		if pkg != "" && !seen[pkg] {
			seen[pkg] = true
			packages = append(packages, pkg)
		}
	}
	sort.Strings(packages)
	return packages
}

func (d *Driver) LaunchApp(ctx context.Context, serial, pkg string) (string, error) {
	if len(pkg) > 255 || !regexp.MustCompile(`^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)+$`).MatchString(pkg) {
		return "", errors.New("invalid Android package name")
	}
	out, err := d.shell(ctx, serial, "monkey -p "+shellQuote(pkg)+" -c android.intent.category.LAUNCHER 1")
	msg := strings.TrimSpace(string(out))
	if err != nil {
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("could not launch %s: %s", pkg, msg)
	}
	if strings.Contains(strings.ToLower(msg), "no activities found") {
		return "", fmt.Errorf("no launchable activity for %s", pkg)
	}
	return "launched " + pkg, nil
}

func (d *Driver) Apps(ctx context.Context, serial string, all bool) ([]model.App, int, error) {
	args := "pm list packages -f"
	if !all {
		args += " -3"
	}
	out, err := d.shell(ctx, serial, args)
	// Some devices print a per-user warning before the package list; keep
	// whatever packages were returned.
	entries := ParsePackagePaths(string(out))
	if len(entries) == 0 && err != nil {
		return nil, 0, err
	}
	// Fallback for unusual adb builds that ignore -f.
	if len(entries) == 0 {
		args = "pm list packages"
		if !all {
			args += " -3"
		}
		out, err = d.shell(ctx, serial, args)
		if len(out) == 0 && err != nil {
			return nil, 0, err
		}
		for _, pkg := range ParsePackages(string(out)) {
			entries = append(entries, packagePath{Package: pkg})
		}
	}
	systemSet := map[string]bool{}
	if all {
		if sysOut, sysErr := d.shell(ctx, serial, "pm list packages -s"); sysErr == nil {
			for _, pkg := range ParsePackages(string(sysOut)) {
				systemSet[pkg] = true
			}
		}
	}
	labels, pending := d.resolveLabels(ctx, serial, entries)
	apps := make([]model.App, 0, len(entries))
	for _, entry := range entries {
		label := labels[entry.Package]
		if label == "" {
			label = entry.Package
		}
		apps = append(apps, model.App{Package: entry.Package, Label: label, System: systemSet[entry.Package]})
	}
	return apps, pending, nil
}

type packagePath struct {
	Path    string
	Package string
}

// ParsePackagePaths parses `pm list packages -f` output:
// "package:/data/app/.../base.apk=com.example.app".
func ParsePackagePaths(output string) []packagePath {
	seen := map[string]bool{}
	var out []packagePath
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if !strings.HasPrefix(line, "package:") {
			continue
		}
		rest := strings.TrimPrefix(line, "package:")
		pkg := rest
		path := ""
		if idx := strings.LastIndex(rest, "="); idx > 0 {
			path = strings.TrimSpace(rest[:idx])
			pkg = strings.TrimSpace(rest[idx+1:])
		}
		if pkg == "" || seen[pkg] {
			continue
		}
		seen[pkg] = true
		out = append(out, packagePath{Path: path, Package: pkg})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Package < out[j].Package })
	return out
}

// NormalizeSharedPath validates a path exposed through the file API. Only
// shared storage is accessible; arbitrary filesystem paths are refused.
func NormalizeSharedPath(raw string) (string, error) {
	if raw == "" {
		return "/sdcard", nil
	}
	if strings.ContainsAny(raw, "\x00\r\n") {
		return "", errors.New("invalid path")
	}
	for _, r := range raw {
		if r < 0x20 {
			return "", errors.New("invalid path")
		}
	}
	if !strings.HasPrefix(raw, "/") {
		return "", errors.New("path must be absolute and under /sdcard")
	}
	cleaned := path.Clean(raw)
	if cleaned == "/storage/emulated/0" {
		cleaned = "/sdcard"
	} else if strings.HasPrefix(cleaned, "/storage/emulated/0/") {
		cleaned = "/sdcard/" + strings.TrimPrefix(cleaned, "/storage/emulated/0/")
	}
	if cleaned != "/sdcard" && !strings.HasPrefix(cleaned, "/sdcard/") {
		return "", errors.New("only paths under /sdcard are supported")
	}
	return cleaned, nil
}

var lsLineRe = regexp.MustCompile(`^([dlcbps\-][rwxstST\-]{9}[.+@]?)\s+\d+\s+\S+\s+\S+\s+(\d+)\s+(\d{4}-\d{2}-\d{2})\s+(\d{2}:\d{2})(?::\d{2})?\s+(.*)$`)

func ParseLS(output, base string) []model.FileEntry {
	entries := make([]model.FileEntry, 0)
	for _, line := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "total ") {
			continue
		}
		m := lsLineRe.FindStringSubmatch(strings.TrimLeft(line, " "))
		if m == nil {
			continue
		}
		name := m[5]
		if name == "." || name == ".." || name == "" {
			continue
		}
		// Drop a trailing symlink target only for symlink entries; regular files
		// may legitimately contain " -> " in their name.
		if strings.HasPrefix(m[1], "l") {
			if idx := strings.Index(name, " -> "); idx > 0 {
				name = name[:idx]
			}
		}
		size, _ := strconv.ParseInt(m[2], 10, 64)
		entries = append(entries, model.FileEntry{
			Name:     name,
			Path:     path.Join(base, name),
			IsDir:    strings.HasPrefix(m[1], "d"),
			Size:     size,
			Modified: m[3] + " " + m[4],
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	return entries
}

func (d *Driver) ListFiles(ctx context.Context, serial, dir string) ([]model.FileEntry, error) {
	cleaned, err := NormalizeSharedPath(dir)
	if err != nil {
		return nil, err
	}
	command := "ls -la " + shellQuote(strings.TrimSuffix(cleaned, "/")+"/")
	out, err := d.shell(ctx, serial, command)
	if err != nil && len(bytes.TrimSpace(out)) == 0 {
		return nil, err
	}
	// ls errors often appear on stdout with a non-zero status; surface them.
	if err != nil {
		return nil, err
	}
	return ParseLS(string(out), cleaned), nil
}

func (d *Driver) CreateDir(ctx context.Context, serial, dir string) error {
	cleaned, err := NormalizeSharedPath(dir)
	if err != nil {
		return err
	}
	_, err = d.shell(ctx, serial, "mkdir -p "+shellQuote(cleaned))
	return err
}

func (d *Driver) DeletePath(ctx context.Context, serial, target string) error {
	cleaned, err := NormalizeSharedPath(target)
	if err != nil {
		return err
	}
	if cleaned == "/sdcard" {
		return errors.New("refusing to delete /sdcard")
	}
	_, err = d.shell(ctx, serial, "rm -rf "+shellQuote(cleaned))
	return err
}

func (d *Driver) Pull(ctx context.Context, serial, remote string, w interface{ Write([]byte) (int, error) }) error {
	cleaned, err := NormalizeSharedPath(remote)
	if err != nil {
		return err
	}
	adb := d.ADBPath()
	if adb == "" {
		return errors.New("adb is not installed or not on PATH")
	}
	// Verify the remote file exists first; `adb exec-out cat` exits 0 and
	// streams shell error text as file bytes when the path is missing.
	if out, err := d.shell(ctx, serial, "test -f "+shellQuote(cleaned)); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = "file not found or not readable"
		}
		return fmt.Errorf("adb pull: %s", msg)
	}
	// Quote the remote path: adb exec-out forwards the command to the device
	// shell, so unquoted spaces or shell metacharacters would break or inject.
	cmd := exec.CommandContext(ctx, adb, "-s", serial, "exec-out", "cat "+shellQuote(cleaned))
	cmd.WaitDelay = 3 * time.Second
	winproc.Configure(cmd, true)
	cmd.Stdout = w
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("adb pull: %s", msg)
	}
	return nil
}

func (d *Driver) Push(ctx context.Context, serial string, data io.Reader, dir, name string) (string, int64, error) {
	cleanedDir, err := NormalizeSharedPath(dir)
	if err != nil {
		return "", 0, err
	}
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00\r\n") || len([]byte(name)) > 255 {
		return "", 0, errors.New("invalid file name")
	}
	for _, r := range name {
		if r < 0x20 {
			return "", 0, errors.New("invalid file name")
		}
	}
	adb := d.ADBPath()
	if adb == "" {
		return "", 0, errors.New("adb is not installed or not on PATH")
	}
	tmp, err := os.CreateTemp("", "phoneglide-push-*")
	if err != nil {
		return "", 0, errors.New("cannot stage upload")
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	written, copyErr := io.Copy(tmp, &contextReader{ctx: ctx, r: data})
	if copyErr != nil {
		_ = tmp.Close()
		return "", 0, fmt.Errorf("cannot stage upload: %w", copyErr)
	}
	if err := tmp.Close(); err != nil {
		return "", 0, fmt.Errorf("cannot stage upload: %w", err)
	}
	remote := path.Join(cleanedDir, name)
	cmd := exec.CommandContext(ctx, adb, "-s", serial, "push", tmpName, remote)
	cmd.WaitDelay = 3 * time.Second
	winproc.Configure(cmd, true)
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return "", 0, fmt.Errorf("adb push: %s", msg)
	}
	return remote, written, nil
}

func (d *Driver) Screenshot(ctx context.Context, serial string) ([]byte, error) {
	adb := d.ADBPath()
	if adb == "" {
		return nil, errors.New("adb is not installed or not on PATH")
	}
	cmd := exec.CommandContext(ctx, adb, "-s", serial, "exec-out", "screencap", "-p")
	cmd.WaitDelay = 3 * time.Second
	winproc.Configure(cmd, true)
	var stdout cappedBuffer
	stderr := &bytes.Buffer{}
	cmd.Stdout, cmd.Stderr = &stdout, stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("screencap: %s", msg)
	}
	if stdout.truncated {
		return nil, errors.New("screenshot exceeds 64 MiB limit")
	}
	return stdout.Bytes(), nil
}

type cappedBuffer struct {
	bytes.Buffer
	max       int
	truncated bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if b.max == 0 {
		b.max = 64 << 20
	}
	orig := len(p)
	if b.Len()+len(p) > b.max {
		left := b.max - b.Len()
		if left > 0 {
			_, _ = b.Buffer.Write(p[:left])
		}
		b.truncated = true
		return orig, nil
	}
	_, _ = b.Buffer.Write(p)
	return orig, nil
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *contextReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

var ipv4Re = regexp.MustCompile(`\b(\d{1,3}(?:\.\d{1,3}){3})\b`)

// WirelessAddress finds the phone's IPv4 address on the local Wi-Fi network.
func (d *Driver) WirelessAddress(ctx context.Context, serial string) (string, error) {
	// `ip route get` reports the source address used for external traffic,
	// which is the Wi-Fi (or hotspot client) address in normal setups.
	if out, err := d.shell(ctx, serial, "ip route get 8.8.8.8 2>/dev/null"); err == nil {
		text := string(out)
		if idx := strings.Index(text, " src "); idx >= 0 {
			rest := text[idx+5:]
			if m := ipv4Re.FindString(rest); m != "" && !strings.HasPrefix(m, "127.") {
				return m, nil
			}
		}
	}
	for _, iface := range []string{"wlan0", "swlan0", "ap0", "eth0"} {
		if out, err := d.shell(ctx, serial, "ip -f inet addr show "+iface+" 2>/dev/null"); err == nil {
			if m := ipv4Re.FindString(string(out)); m != "" && !strings.HasPrefix(m, "127.") {
				return m, nil
			}
		}
	}
	return "", errors.New("could not determine the phone's Wi-Fi IP address; connect the phone to Wi-Fi (or the same hotspot) and retry")
}

// EnableTCPIP switches adbd on the phone to listen on a TCP port. It must be
// called over a USB connection.
func (d *Driver) EnableTCPIP(ctx context.Context, serial string, port int) (string, error) {
	if port < 1 || port > 65535 {
		return "", errors.New("invalid TCP port")
	}
	out, err := d.adb(ctx, "-s", serial, "tcpip", strconv.Itoa(port))
	msg := strings.TrimSpace(string(out))
	if err != nil {
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("adb tcpip %d failed: %s", port, msg)
	}
	if msg == "" {
		msg = fmt.Sprintf("adbd restarted in TCP mode on port %d", port)
	}
	return msg, nil
}

func (d *Driver) Connect(ctx context.Context, address string) (string, error) {
	out, err := d.adb(ctx, "connect", address)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (d *Driver) Disconnect(ctx context.Context, address string) error {
	_, err := d.adb(ctx, "disconnect", address)
	return err
}
