package fileutil

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ResolveUserPath expands a leading "~" using the current user's home
// directory and returns an absolute, cleaned path.
func ResolveUserPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", errors.New("path is empty")
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "", errors.New("cannot determine user home directory")
		}
		if p == "~" {
			p = home
		} else {
			p = filepath.Join(home, p[2:])
		}
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

// ConfigDirPath resolves the per-user PhoneGlide config directory, honoring
// PHONEGLIDE_CONFIG_DIR (~ expansion, absolute/clean). It does not create the
// directory.
func ConfigDirPath() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("PHONEGLIDE_CONFIG_DIR")); dir != "" {
		return ResolveUserPath(dir)
	}
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return "", errors.New("cannot determine user config directory")
		}
		base = filepath.Join(home, ".config")
	}
	return ResolveUserPath(filepath.Join(base, "phoneglide"))
}
