// Package tools resolves external binaries and reports host capabilities.
package tools

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/alikhan37544/phoneglide/internal/model"
)

// Resolve returns the configured binary if it is a runnable file, otherwise
// searches PATH. Missing overrides resolve to "" so callers never report a
// nonexistent tool as installed.
func Resolve(envName, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(envName)); value != "" {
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
	if resolved, err := exec.LookPath(fallback); err == nil {
		return resolved
	}
	return ""
}

func isExecutable(info os.FileInfo) bool {
	if info == nil || info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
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

func scrcpyVersion(bin string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(strings.Split(string(out), "\n")[0])
	return line
}
