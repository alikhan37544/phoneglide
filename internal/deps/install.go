package deps

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/alikhan37544/phoneglide/internal/winproc"
)

const (
	defaultScrcpyVersion = "v5.2"
	defaultUVVersion     = "0.14.0"
)

func humanBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB"}
	value := float64(n) / 1024
	i := 0
	for value >= 1024 && i < len(units)-1 {
		value /= 1024
		i++
	}
	if value >= 10 {
		return fmt.Sprintf("%.0f %s", value, units[i])
	}
	return fmt.Sprintf("%.1f %s", value, units[i])
}

func (m *Manager) downloadProgress(id string, start, end int, label string) func(int64, int64) {
	return func(done, total int64) {
		progress := start
		msg := label
		if total > 0 {
			frac := float64(done) / float64(total)
			if frac > 1 {
				frac = 1
			}
			if frac < 0 {
				frac = 0
			}
			progress = start + int(frac*float64(end-start))
			msg = fmt.Sprintf("%s · %s / %s", label, humanBytes(done), humanBytes(total))
		} else if done > 0 {
			msg = fmt.Sprintf("%s · %s", label, humanBytes(done))
		}
		code := StateDownload
		if id == DepPyMobile && start >= 40 {
			code = StateInstalling
		}
		m.update(id, code, progress, msg)
	}
}

func scrcpyAssetPattern() (prefix, suffix string, err error) {
	switch runtime.GOOS {
	case "windows":
		switch runtime.GOARCH {
		case "amd64":
			return "scrcpy-win64-", ".zip", nil
		case "arm64":
			return "scrcpy-winarm64-", ".zip", nil
		case "386":
			return "scrcpy-win32-", ".zip", nil
		}
	case "linux":
		if runtime.GOARCH == "amd64" {
			return "scrcpy-linux-x86_64-", ".tar.gz", nil
		}
	case "darwin":
		switch runtime.GOARCH {
		case "arm64":
			return "scrcpy-macos-aarch64-", ".tar.gz", nil
		case "amd64":
			return "scrcpy-macos-x86_64-", ".tar.gz", nil
		}
	}
	return "", "", fmt.Errorf("no official scrcpy build for %s/%s", runtime.GOOS, runtime.GOARCH)
}

func scrcpySource(ctx context.Context) (url, assetName, checksumURL string, err error) {
	prefix, suffix, err := scrcpyAssetPattern()
	if err != nil {
		return "", "", "", err
	}
	fallbackName := prefix + defaultScrcpyVersion + suffix
	fallbackBase := "https://github.com/Genymobile/scrcpy/releases/download/" + defaultScrcpyVersion + "/"
	// Pin the known-good release instead of following the mutable "latest"
	// release asset at install time.
	return fallbackBase + fallbackName, fallbackName, fallbackBase + "SHA256SUMS.txt", nil
}

func (m *Manager) installScrcpy(ctx context.Context) error {
	id := DepScrcpy
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return err
	}
	m.update(id, StateDownload, 2, "Finding the latest scrcpy release…")
	downloadURL, assetName, checksumURL, err := scrcpySource(ctx)
	if err != nil {
		return err
	}
	expected, err := expectedChecksum(ctx, checksumURL, assetName)
	if err != nil {
		return fmt.Errorf("fetch scrcpy checksum: %w", err)
	}

	tmpRoot := filepath.Join(m.dir, "tmp")
	if err := os.MkdirAll(tmpRoot, 0o700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(tmpRoot, "scrcpy-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	archivePath := filepath.Join(tmp, assetName)
	m.update(id, StateDownload, 3, "Downloading scrcpy…")
	if _, err := downloadFile(ctx, downloadURL, archivePath, m.downloadProgress(id, 3, 72, "Downloading scrcpy")); err != nil {
		return err
	}
	if expected != "" {
		m.update(id, StateVerify, 76, "Verifying scrcpy checksum…")
		if err := verifySHA256(archivePath, expected); err != nil {
			return err
		}
	}
	m.update(id, StateExtract, 80, "Extracting scrcpy…")
	extractDir := filepath.Join(tmp, "extract")
	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		return err
	}
	if strings.HasSuffix(assetName, ".zip") {
		err = extractZip(archivePath, extractDir)
	} else {
		err = extractTarGz(archivePath, extractDir)
	}
	if err != nil {
		return fmt.Errorf("extract scrcpy archive: %w", err)
	}
	binNames := []string{"scrcpy"}
	if runtime.GOOS == "windows" {
		binNames = []string{"scrcpy.exe"}
	}
	bin, err := findFile(extractDir, binNames...)
	if err != nil {
		return err
	}
	chmodExecutable(bin)
	appDir := filepath.Dir(bin)
	if err := replaceDir(appDir, filepath.Join(m.dir, "scrcpy")); err != nil {
		return err
	}
	m.update(id, StateInstalled, 100, "scrcpy installed")
	return nil
}

func platformToolsURL() (string, error) {
	switch runtime.GOOS {
	case "windows":
		return "https://dl.google.com/android/repository/platform-tools-latest-windows.zip", nil
	case "linux":
		return "https://dl.google.com/android/repository/platform-tools-latest-linux.zip", nil
	case "darwin":
		return "https://dl.google.com/android/repository/platform-tools-latest-darwin.zip", nil
	default:
		return "", fmt.Errorf("no platform-tools build for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
}

func (m *Manager) installPlatformTools(ctx context.Context) error {
	id := DepADB
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return err
	}
	url, err := platformToolsURL()
	if err != nil {
		return err
	}
	tmpRoot := filepath.Join(m.dir, "tmp")
	if err := os.MkdirAll(tmpRoot, 0o700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(tmpRoot, "platform-tools-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	archivePath := filepath.Join(tmp, "platform-tools.zip")
	m.update(id, StateDownload, 3, "Downloading Android platform-tools…")
	if _, err := downloadFile(ctx, url, archivePath, m.downloadProgress(id, 3, 72, "Downloading ADB")); err != nil {
		return err
	}
	m.update(id, StateExtract, 80, "Extracting Android platform-tools…")
	extractDir := filepath.Join(tmp, "extract")
	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		return err
	}
	if err := extractZip(archivePath, extractDir); err != nil {
		return fmt.Errorf("extract platform-tools: %w", err)
	}
	adbNames := []string{"adb"}
	if runtime.GOOS == "windows" {
		adbNames = []string{"adb.exe"}
	}
	adb, err := findFile(extractDir, adbNames...)
	if err != nil {
		return err
	}
	chmodExecutable(adb)
	if err := replaceDir(filepath.Dir(adb), filepath.Join(m.dir, "platform-tools")); err != nil {
		return err
	}
	m.update(id, StateInstalled, 100, "ADB installed")
	return nil
}

func uvAssetName() (string, error) {
	switch runtime.GOOS {
	case "windows":
		switch runtime.GOARCH {
		case "amd64":
			return "uv-x86_64-pc-windows-msvc.zip", nil
		case "arm64":
			return "uv-aarch64-pc-windows-msvc.zip", nil
		case "386":
			return "uv-i686-pc-windows-msvc.zip", nil
		}
	case "linux":
		switch runtime.GOARCH {
		case "amd64":
			return "uv-x86_64-unknown-linux-gnu.tar.gz", nil
		case "arm64":
			return "uv-aarch64-unknown-linux-gnu.tar.gz", nil
		}
	case "darwin":
		switch runtime.GOARCH {
		case "amd64":
			return "uv-x86_64-apple-darwin.tar.gz", nil
		case "arm64":
			return "uv-aarch64-apple-darwin.tar.gz", nil
		}
	}
	return "", fmt.Errorf("no uv build for %s/%s", runtime.GOOS, runtime.GOARCH)
}

func uvBinaryName() string {
	if runtime.GOOS == "windows" {
		return "uv.exe"
	}
	return "uv"
}

func (m *Manager) ensureUV(ctx context.Context) (string, error) {
	managedUV := filepath.Join(m.dir, "uv", uvBinaryName())
	if info, err := os.Stat(managedUV); err == nil && !info.IsDir() {
		return managedUV, nil
	}
	assetName, err := uvAssetName()
	if err != nil {
		return "", err
	}
	fallbackBase := "https://github.com/astral-sh/uv/releases/download/" + defaultUVVersion + "/"
	downloadURL := fallbackBase + assetName
	checksumURL := downloadURL + ".sha256"
	expected, err := expectedChecksum(ctx, checksumURL, assetName)
	if err != nil {
		return "", fmt.Errorf("fetch uv checksum: %w", err)
	}
	if expected == "" {
		return "", fmt.Errorf("uv checksum missing for %s", assetName)
	}
	tmpRoot := filepath.Join(m.dir, "tmp")
	if err := os.MkdirAll(tmpRoot, 0o700); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(tmpRoot, "uv-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	archivePath := filepath.Join(tmp, assetName)
	m.update(DepPyMobile, StateDownload, 5, "Downloading uv helper…")
	if _, err := downloadFile(ctx, downloadURL, archivePath, m.downloadProgress(DepPyMobile, 5, 32, "Downloading uv")); err != nil {
		return "", err
	}
	if expected != "" {
		m.update(DepPyMobile, StateVerify, 35, "Verifying uv checksum…")
		if err := verifySHA256(archivePath, expected); err != nil {
			return "", err
		}
	}
	extractDir := filepath.Join(tmp, "extract")
	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		return "", err
	}
	if strings.HasSuffix(assetName, ".zip") {
		err = extractZip(archivePath, extractDir)
	} else {
		err = extractTarGz(archivePath, extractDir)
	}
	if err != nil {
		return "", fmt.Errorf("extract uv: %w", err)
	}
	uvPath, err := findFile(extractDir, uvBinaryName())
	if err != nil {
		return "", err
	}
	chmodExecutable(uvPath)
	if err := replaceFile(uvPath, managedUV); err != nil {
		return "", err
	}
	return managedUV, nil
}

type limitedOutput struct {
	buf []byte
	max int
}

func (l *limitedOutput) Write(p []byte) (int, error) {
	original := len(p)
	if l.max <= 0 {
		return original, nil
	}
	if len(p) >= l.max {
		l.buf = append(l.buf[:0], p[len(p)-l.max:]...)
		return original, nil
	}
	if len(l.buf)+len(p) > l.max {
		excess := len(l.buf) + len(p) - l.max
		copy(l.buf, l.buf[excess:])
		l.buf = l.buf[:len(l.buf)-excess]
	}
	l.buf = append(l.buf, p...)
	return original, nil
}

func tailText(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return "…" + string(r[len(r)-max:])
}

func (m *Manager) installPyMobile(ctx context.Context) error {
	id := DepPyMobile
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return err
	}
	uv, err := m.ensureUV(ctx)
	if err != nil {
		return err
	}
	binDir := filepath.Join(m.dir, "bin")
	toolDir := filepath.Join(m.dir, "uv-tools")
	pythonDir := filepath.Join(m.dir, "uv-python")
	cacheDir := filepath.Join(m.dir, "uv-cache")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return err
	}
	m.update(id, StateInstalling, 42, "Installing pymobiledevice3 (downloads Python + packages)…")
	runCtx, cancel := context.WithTimeout(ctx, 8*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(runCtx, uv, "tool", "install", "--force", "--python", "3.12", "pymobiledevice3==11.85.1")
	env := make([]string, 0, len(os.Environ())+12)
	for _, kv := range os.Environ() {
		upper := strings.ToUpper(kv)
		if strings.HasPrefix(upper, "UV_") || strings.HasPrefix(upper, "PIP_") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"UV_TOOL_DIR="+toolDir,
		"UV_TOOL_BIN_DIR="+binDir,
		"UV_PYTHON_INSTALL_DIR="+pythonDir,
		"UV_CACHE_DIR="+cacheDir,
		"UV_PYTHON_PREFERENCE=only-managed",
		"UV_NO_CONFIG=1",
		"UV_NATIVE_TLS=1",
		"UV_NO_PROGRESS=1",
		"NO_COLOR=1",
	)
	cmd.Env = env
	winproc.Configure(cmd, true)
	out := &limitedOutput{max: 64 * 1024}
	cmd.Stdout, cmd.Stderr = out, out
	runErr := cmd.Run()
	_ = os.RemoveAll(cacheDir)
	if runErr != nil {
		msg := tailText(string(out.buf), 600)
		if msg == "" {
			msg = runErr.Error()
		}
		return fmt.Errorf("uv tool install pymobiledevice3 failed: %s", msg)
	}
	binName := "pymobiledevice3"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	installed := filepath.Join(binDir, binName)
	if info, err := os.Stat(installed); err != nil || info.IsDir() {
		return fmt.Errorf("pymobiledevice3 was installed but %s was not created", installed)
	}
	chmodExecutable(installed)
	if err := ApplyCompatibilityPatches(m.dir); err != nil {
		return err
	}
	m.update(id, StateInstalled, 100, "pymobiledevice3 installed")
	return nil
}
