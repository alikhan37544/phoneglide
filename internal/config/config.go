// Package config resolves per-user PhoneGlide paths and the local API token.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alikhan37544/phoneglide/internal/fileutil"
	"github.com/alikhan37544/phoneglide/internal/winsec"
)

type Config struct {
	Dir        string
	Token      string
	Endpoints  string // saved Android wireless endpoints (JSON)
	Remembered string // remembered paired devices for all drivers (JSON)
	Settings   string // optional feature toggles (JSON)
}

func Dir() (string, error) {
	dir, err := fileutil.ConfigDirPath()
	if err != nil {
		return "", err
	}
	if err := ensureDir(dir); err != nil {
		return "", err
	}
	if removed, err := fileutil.SweepStaleTemps(dir, fileutil.StaleTempAge); err != nil {
		log.Printf("phoneglide: cannot sweep stale config temp files in %s: %v", dir, err)
	} else if len(removed) > 0 {
		log.Printf("phoneglide: removed %d stale config temp file(s) from %s", len(removed), dir)
	}
	return dir, nil
}

func ensureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// Chmod is best-effort on Windows (where explicit DACLs are used instead)
	// and enforced on POSIX platforms.
	if err := fileutil.Chmod(dir, 0o700); err != nil {
		return err
	}
	if err := winsec.SecurePath(dir); err != nil {
		log.Printf("phoneglide: cannot apply explicit DACL to config directory %s: %v", dir, err)
	}
	return nil
}

func Load() (*Config, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	cfg := &Config{
		Dir:        dir,
		Endpoints:  filepath.Join(dir, "adb_endpoints.json"),
		Remembered: filepath.Join(dir, "remembered_devices.json"),
		Settings:   filepath.Join(dir, "settings.json"),
	}
	token := strings.TrimSpace(os.Getenv("PHONEGLIDE_TOKEN"))
	if token == "" {
		token, err = loadOrCreateToken(filepath.Join(dir, "token"))
		if err != nil {
			return nil, err
		}
	} else if len(token) < 16 {
		return nil, errors.New("PHONEGLIDE_TOKEN must be at least 16 characters")
	}
	cfg.Token = token
	return cfg, nil
}

const (
	minTokenLen      = 16
	tokenReadTries   = 20
	tokenReadBackoff = 10 * time.Millisecond
)

func validToken(data []byte) (string, bool) {
	token := strings.TrimSpace(string(data))
	if len(token) < minTokenLen {
		return "", false
	}
	return token, true
}

func secureTokenFile(path string) {
	if info, err := os.Stat(path); err == nil && info.Mode().Perm() != 0o600 {
		if err := fileutil.Chmod(path, 0o600); err != nil {
			log.Printf("phoneglide: cannot restrict permissions on %s: %v", path, err)
		}
	}
	if err := winsec.SecurePath(path); err != nil {
		log.Printf("phoneglide: cannot apply explicit DACL to token file %s: %v", path, err)
	}
}

type tokenReadState int

const (
	tokenValid tokenReadState = iota
	tokenMissing
	tokenInvalid
)

// waitForToken waits briefly for a concurrently-created token file to become
// readable and long enough. It distinguishes a missing file (the creator
// failed and removed it), a valid token, and a file that stayed invalid.
func waitForToken(path string) (string, tokenReadState, error) {
	var lastErr error
	for i := 0; i < tokenReadTries; i++ {
		data, err := os.ReadFile(path)
		if err == nil {
			if token, ok := validToken(data); ok {
				return token, tokenValid, nil
			}
		} else if os.IsNotExist(err) {
			return "", tokenMissing, err
		} else {
			lastErr = err
		}
		time.Sleep(tokenReadBackoff)
	}
	if lastErr != nil {
		return "", tokenInvalid, lastErr
	}
	return "", tokenInvalid, nil
}

func loadOrCreateToken(path string) (string, error) {
	if data, err := os.ReadFile(path); err == nil {
		if token, ok := validToken(data); ok {
			secureTokenFile(path)
			return token, nil
		}
		// The file exists but is short: another process may have just won the
		// O_EXCL create race and not finished writing yet.
		token, state, rerr := waitForToken(path)
		switch state {
		case tokenValid:
			secureTokenFile(path)
			return token, nil
		case tokenMissing:
			// Creator failed and removed the file; fall through to creation.
		case tokenInvalid:
			if rerr != nil {
				return "", fmt.Errorf("cannot read API token: %w", rerr)
			}
			return "", errors.New("API token file is corrupt or truncated; remove it and restart PhoneGlide")
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("cannot read API token: %w", err)
	}

	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", errors.New("cannot generate API token")
	}
	token := hex.EncodeToString(buf)
	for attempt := 0; attempt < 5; attempt++ {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			if _, werr := f.WriteString(token + "\n"); werr != nil {
				_ = f.Close()
				_ = os.Remove(path)
				return "", errors.New("cannot write API token")
			}
			if serr := f.Sync(); serr != nil {
				_ = f.Close()
				_ = os.Remove(path)
				return "", errors.New("cannot write API token")
			}
			if cerr := f.Close(); cerr != nil {
				_ = os.Remove(path)
				return "", errors.New("cannot write API token")
			}
			secureTokenFile(path)
			return token, nil
		}
		if !os.IsExist(err) {
			return "", fmt.Errorf("cannot create API token: %w", err)
		}
		// Another process won the exclusive create; wait for its token.
		existing, state, rerr := waitForToken(path)
		switch state {
		case tokenValid:
			secureTokenFile(path)
			return existing, nil
		case tokenMissing:
			continue
		case tokenInvalid:
			if rerr != nil {
				return "", fmt.Errorf("cannot read API token: %w", rerr)
			}
			return "", errors.New("API token file is corrupt or truncated; remove it and restart PhoneGlide")
		}
	}
	return "", errors.New("cannot create API token")
}
