// Package config resolves per-user PhoneGlide paths and the local API token.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Dir       string
	Token     string
	Endpoints string // saved Android wireless endpoints (JSON)
	Settings  string // optional feature toggles (JSON)
}

func Dir() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("PHONEGLIDE_CONFIG_DIR")); dir != "" {
		return dir, ensureDir(dir)
	}
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return "", errors.New("cannot determine user config directory")
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "phoneglide"), ensureDir(filepath.Join(base, "phoneglide"))
}

func ensureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.Chmod(dir, 0o700)
}

func Load() (*Config, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	cfg := &Config{
		Dir:       dir,
		Endpoints: filepath.Join(dir, "adb_endpoints.json"),
		Settings:  filepath.Join(dir, "settings.json"),
	}
	token := strings.TrimSpace(os.Getenv("PHONEGLIDE_TOKEN"))
	if token == "" {
		token, err = loadOrCreateToken(filepath.Join(dir, "token"))
		if err != nil {
			return nil, err
		}
	}
	cfg.Token = token
	return cfg, nil
}

func loadOrCreateToken(path string) (string, error) {
	if data, err := os.ReadFile(path); err == nil {
		token := strings.TrimSpace(string(data))
		if len(token) >= 16 {
			return token, nil
		}
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", errors.New("cannot generate API token")
	}
	token := hex.EncodeToString(buf)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(token+"\n"), 0o600); err != nil {
		return "", errors.New("cannot write API token")
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", errors.New("cannot install API token")
	}
	_ = os.Chmod(path, 0o600)
	return token, nil
}
