// Package tools resolves external binaries and reports host capabilities.
package tools

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/alikhan37544/phoneglide/internal/model"
	"github.com/alikhan37544/phoneglide/internal/winproc"
)

// ManagedDir is the per-user directory where PhoneGlide installs its own
// dependency binaries when tools are missing. Defaults to
// <config dir>/tools so no administrator rights are required.
func ManagedDir() string {
	if value := strings.TrimSpace(os.Getenv("PHONEGLIDE_TOOLS_DIR")); value != "" {
		return value
	}
	if cfg := strings.TrimSpace(os.Getenv("PHONEGLIDE_CONFIG_DIR")); cfg != "" {
		return filepath.Join(cfg, "tools")
	}
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		if home, homeErr := os.UserHomeDir(); homeErr == nil {
			base = filepath.Join(home, ".config")
		} else {
			return ""
		}
	}
	return filepath.Join(base, "phoneglide", "tools")
}

func managedCandidates(fallback string) []string {
	dir := ManagedDir()
	if dir == "" {
		return nil
	}
	base := strings.ToLower(filepath.Base(fallback))
	base = strings.TrimSuffix(base, ".exe")
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	switch base {
	case "adb":
		return []string{
			filepath.Join(dir, "platform-tools", "adb"+ext),
			filepath.Join(dir, "scrcpy", "adb"+ext),
			filepath.Join(dir, "bin", "adb"+ext),
		}
	case "scrcpy":
		return []string{
			filepath.Join(dir, "scrcpy", "scrcpy"+ext),
			filepath.Join(dir, "bin", "scrcpy"+ext),
		}
	case "pymobiledevice3":
		return []string{
			filepath.Join(dir, "bin", "pymobiledevice3"+ext),
			filepath.Join(dir, "uv-bin", "pymobiledevice3"+ext),
		}
	}
	return nil
}

func firstManaged(fallback string) string {
	for _, candidate := range managedCandidates(fallback) {
		if info, err := os.Stat(candidate); err == nil && isExecutable(info) {
			if abs, absErr := filepath.Abs(candidate); absErr == nil {
				return abs
			}
			return candidate
		}
	}
	return ""
}

// Resolve returns the configured binary if it is a runnable file, otherwise
// an auto-installed managed binary, PATH, or common Windows install locations.
// Missing overrides resolve to "" so callers never report a nonexistent tool
// as installed.
func Resolve(envName, fallback string) string {
	if value := cleanOverride(os.Getenv(envName)); value != "" {
		if resolved, err := exec.LookPath(value); err == nil {
			return resolved
		}
		if info, err := os.Stat(value); err == nil && isExecutable(info) {
			if abs, absErr := filepath.Abs(value); absErr == nil {
				return abs
			}
			return value
		}
		return ""
	}
	if resolved := firstManaged(fallback); resolved != "" {
		return resolved
	}
	if resolved, err := exec.LookPath(fallback); err == nil {
		return resolved
	}
	if runtime.GOOS == "windows" {
		if resolved := windowsFallback(fallback); resolved != "" {
			return resolved
		}
	}
	return ""
}

// windowsFallback checks common per-user and system install locations that
// Windows package managers/installers use without always updating PATH.
func windowsFallback(fallback string) string {
	base := strings.ToLower(filepath.Base(fallback))
	base = strings.TrimSuffix(base, ".exe")
	if base == "" {
		return ""
	}
	local := os.Getenv("LOCALAPPDATA")
	roaming := os.Getenv("APPDATA")
	profile := os.Getenv("USERPROFILE")
	programFiles := os.Getenv("ProgramFiles")
	programFilesX86 := os.Getenv("ProgramFiles(x86)")
	var candidates []string
	add := func(parts ...string) {
		candidates = append(candidates, filepath.Join(parts...))
	}
	exe := base + ".exe"
	if local != "" {
		add(local, "Microsoft", "WinGet", "Links", exe)
		add(local, "Programs", base, exe)
	}
	if profile != "" {
		add(profile, "scoop", "shims", exe)
		add(profile, ".local", "bin", exe)
	}
	if programFiles != "" {
		add(programFiles, base, exe)
		add(programFiles, "WinGet", "Links", exe)
	}
	if programFilesX86 != "" {
		add(programFilesX86, base, exe)
	}
	if choco := os.Getenv("ChocolateyInstall"); choco != "" {
		add(choco, "bin", exe)
	} else {
		add(`C:\ProgramData\chocolatey`, "bin", exe)
	}
	if scoop := os.Getenv("SCOOP"); scoop != "" {
		add(scoop, "shims", exe)
	}
	if scoopGlobal := os.Getenv("SCOOP_GLOBAL"); scoopGlobal != "" {
		add(scoopGlobal, "shims", exe)
	}
	switch base {
	case "adb":
		if local != "" {
			add(local, "Android", "Sdk", "platform-tools", exe)
		}
		for _, env := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT"} {
			if root := os.Getenv(env); root != "" {
				add(root, "platform-tools", exe)
			}
		}
		if programFiles != "" {
			add(programFiles, "platform-tools", exe)
		}
		if programFilesX86 != "" {
			add(programFilesX86, "platform-tools", exe)
		}
	case "scrcpy":
		if local != "" {
			add(local, "Microsoft", "WinGet", "Packages", "Genymobile.scrcpy", exe)
		}
	case "pymobiledevice3":
		if roaming != "" {
			if matches, _ := filepath.Glob(filepath.Join(roaming, "Python", "Python*", "Scripts", exe)); len(matches) > 0 {
				candidates = append(candidates, matches...)
			}
		}
		if local != "" {
			if matches, _ := filepath.Glob(filepath.Join(local, "Programs", "Python", "Python*", "Scripts", exe)); len(matches) > 0 {
				candidates = append(candidates, matches...)
			}
		}
	}
	// WinGet extracts portable packages into versioned folders.
	for _, root := range []string{
		filepath.Join(local, "Microsoft", "WinGet", "Packages"),
	} {
		if local == "" {
			continue
		}
		patterns := []string{}
		switch base {
		case "adb":
			patterns = append(patterns, filepath.Join(root, "Google.PlatformTools_*", "platform-tools", exe))
		case "scrcpy":
			patterns = append(patterns, filepath.Join(root, "Genymobile.scrcpy_*", "*", exe))
		}
		for _, pattern := range patterns {
			if matches, _ := filepath.Glob(pattern); len(matches) > 0 {
				candidates = append(candidates, matches...)
			}
		}
	}
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if info, err := os.Stat(candidate); err == nil && isExecutable(info) {
			if abs, absErr := filepath.Abs(candidate); absErr == nil {
				return abs
			}
			return candidate
		}
	}
	return ""
}

func cleanOverride(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
		value = strings.TrimSpace(value[1 : len(value)-1])
	}
	if value == "" {
		return ""
	}
	if strings.ContainsAny(value, "\r\n") {
		return ""
	}
	return filepath.Clean(value)
}

func isExecutable(info os.FileInfo) bool {
	if info == nil || info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		// Reject zero-byte files and Windows Store AppExecLink stubs.
		if info.Size() == 0 {
			return false
		}
		switch strings.ToLower(filepath.Ext(info.Name())) {
		case ".exe", ".com", ".bat", ".cmd":
			return true
		default:
			return false
		}
	}
	return info.Mode().Perm()&0o111 != 0
}

func Look(envName, fallback string) (string, bool) {
	path := Resolve(envName, fallback)
	if path == "" {
		return "", false
	}
	if info, err := os.Stat(path); err == nil && isExecutable(info) {
		return path, true
	}
	return path, false
}

func ADB() string          { return Resolve("PHONEGLIDE_ADB", "adb") }
func Scrcpy() string       { return Resolve("PHONEGLIDE_SCRCPY", "scrcpy") }
func PyMobile() string     { return Resolve("PHONEGLIDE_PYMOBILEDEVICE3", "pymobiledevice3") }
func UxPlay() string       { return Resolve("PHONEGLIDE_UXPLAY", "uxplay") }
func BluetoothCtl() string { return Resolve("PHONEGLIDE_BLUETOOTHCTL", "bluetoothctl") }
func Nmcli() string        { return Resolve("PHONEGLIDE_NMCLI", "nmcli") }
func IDeviceID() string    { return Resolve("PHONEGLIDE_DEVICE_ID", "idevice_id") }
func IDeviceInfo() string  { return Resolve("PHONEGLIDE_IDEVICEINFO", "ideviceinfo") }
func IFuse() string        { return Resolve("PHONEGLIDE_IFUSE", "ifuse") }

func Status() model.Tools {
	t := model.Tools{Platform: runtime.GOOS}
	_, t.ADB = Look("PHONEGLIDE_ADB", "adb")
	_, t.Scrcpy = Look("PHONEGLIDE_SCRCPY", "scrcpy")
	_, t.PyMobile = Look("PHONEGLIDE_PYMOBILEDEVICE3", "pymobiledevice3")
	_, t.UxPlay = Look("PHONEGLIDE_UXPLAY", "uxplay")
	_, t.BluetoothCtl = Look("PHONEGLIDE_BLUETOOTHCTL", "bluetoothctl")
	_, t.NMCLI = Look("PHONEGLIDE_NMCLI", "nmcli")
	_, t.DeviceID = Look("PHONEGLIDE_DEVICE_ID", "idevice_id")
	_, t.DeviceInfo = Look("PHONEGLIDE_IDEVICEINFO", "ideviceinfo")
	_, t.QREncode = Look("", "qrencode")
	_, t.IFuse = Look("PHONEGLIDE_IFUSE", "ifuse")
	if nearbyUsbmuxd(t) {
		t.Usbmuxd = true
	}
	if t.Scrcpy {
		t.ScrcpyVersion = scrcpyVersion(Scrcpy())
	}
	return t
}

func nearbyUsbmuxd(t model.Tools) bool {
	// usbmuxd is a daemon, not usually on PATH. Treat the libimobiledevice
	// tools or the pymobiledevice3 CLI as evidence that the stack is present.
	if t.DeviceID || t.DeviceInfo || t.PyMobile {
		return true
	}
	for _, candidate := range []string{"/var/run/usbmuxd", "/run/usbmuxd"} {
		if _, err := os.Stat(candidate); err == nil {
			return true
		}
	}
	return false
}

var (
	scrcpyVersionMu    sync.Mutex
	scrcpyVersionCache = map[string]scrcpyVersionEntry{}
)

type scrcpyVersionEntry struct {
	version string
	size    int64
	modTime time.Time
	checked time.Time
}

func scrcpyVersion(bin string) string {
	if bin == "" {
		return ""
	}
	info, statErr := os.Stat(bin)
	scrcpyVersionMu.Lock()
	if cached, ok := scrcpyVersionCache[bin]; ok && statErr == nil && cached.size == info.Size() && cached.modTime.Equal(info.ModTime()) && time.Since(cached.checked) < 5*time.Minute {
		scrcpyVersionMu.Unlock()
		return cached.version
	}
	scrcpyVersionMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--version")
	winproc.Configure(cmd, true)
	out, err := cmd.Output()
	version := ""
	if err == nil {
		version = strings.TrimSpace(strings.Split(string(out), "\n")[0])
	}
	if statErr == nil {
		scrcpyVersionMu.Lock()
		scrcpyVersionCache[bin] = scrcpyVersionEntry{version: version, size: info.Size(), modTime: info.ModTime(), checked: time.Now()}
		scrcpyVersionMu.Unlock()
	}
	return version
}
