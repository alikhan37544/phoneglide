package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLoadCreatesPrivateToken(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "config")
	t.Setenv("PHONEGLIDE_CONFIG_DIR", dir)
	t.Setenv("PHONEGLIDE_TOKEN", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Token) < 32 {
		t.Fatalf("token too short: %q", cfg.Token)
	}
	info, err := os.Stat(filepath.Join(dir, "token"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("token mode = %v, want 0600", info.Mode().Perm())
	}
	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("config dir mode = %v, want 0700", dirInfo.Mode().Perm())
	}
	cfg2, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg2.Token != cfg.Token {
		t.Fatal("token was not reused")
	}
	if cfg.Endpoints != filepath.Join(dir, "adb_endpoints.json") {
		t.Fatalf("unexpected endpoints path %q", cfg.Endpoints)
	}
	if cfg.Remembered != filepath.Join(dir, "remembered_devices.json") {
		t.Fatalf("unexpected remembered path %q", cfg.Remembered)
	}
}

func TestTokenEnvOverride(t *testing.T) {
	t.Setenv("PHONEGLIDE_CONFIG_DIR", t.TempDir())
	t.Setenv("PHONEGLIDE_TOKEN", "fixed-test-token")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Token != "fixed-test-token" {
		t.Fatalf("token = %q", cfg.Token)
	}
}

func TestConfigDirExpandsTildeAndCleansPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PHONEGLIDE_CONFIG_DIR", "~/phoneglide-test/../phoneglide-test/")
	t.Setenv("PHONEGLIDE_TOKEN", "fixed-test-token-1234")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, "phoneglide-test")
	if cfg.Dir != want {
		t.Fatalf("cfg.Dir = %q want %q", cfg.Dir, want)
	}
	if !filepath.IsAbs(cfg.Dir) {
		t.Fatalf("config dir should be absolute: %q", cfg.Dir)
	}
	if _, err := os.Stat(cfg.Dir); err != nil {
		t.Fatalf("config dir was not created: %v", err)
	}
}

func TestLoadSweepsStaleTempFilesAtStartup(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, ".endpoints-old.tmp")
	recent := filepath.Join(dir, ".settings-recent.tmp")
	for _, p := range []string{stale, recent} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PHONEGLIDE_CONFIG_DIR", dir)
	t.Setenv("PHONEGLIDE_TOKEN", "fixed-test-token-1234")
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale temp should be swept: %v", err)
	}
	if _, err := os.Stat(recent); err != nil {
		t.Fatalf("recent temp should be kept: %v", err)
	}
}

func TestCorruptTokenIsPreservedAndReported(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "token")
	if err := os.WriteFile(path, []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PHONEGLIDE_CONFIG_DIR", dir)
	t.Setenv("PHONEGLIDE_TOKEN", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for corrupt/truncated token")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("corrupt token file should be preserved: %v", err)
	}
	if string(data) != "short" {
		t.Fatalf("token content changed to %q", data)
	}
}

func TestTokenExclusiveConcurrentCreation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "token")
	const n = 8
	var wg sync.WaitGroup
	tokens := make([]string, n)
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			tokens[i], errs[i] = loadOrCreateToken(path)
		}(i)
	}
	wg.Wait()
	for i := 0; i < n; i++ {
		if errs[i] != nil {
			t.Fatalf("goroutine %d error: %v", i, errs[i])
		}
		if tokens[i] != tokens[0] {
			t.Fatalf("token mismatch: %q vs %q", tokens[i], tokens[0])
		}
	}
	if len(tokens[0]) < 32 {
		t.Fatalf("token too short: %q", tokens[0])
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) != tokens[0] {
		t.Fatalf("file token = %q want %q", strings.TrimSpace(string(data)), tokens[0])
	}
}
