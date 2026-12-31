package config

import (
	"os"
	"path/filepath"
	"testing"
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
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("token mode = %v, want 0600", info.Mode().Perm())
	}
	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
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
