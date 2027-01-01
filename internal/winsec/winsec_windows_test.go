//go:build windows

package winsec

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSecurePathDirAndFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cfg")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := SecurePath(dir); err != nil {
		t.Fatalf("SecurePath(dir): %v", err)
	}
	file := filepath.Join(dir, "token")
	if err := os.WriteFile(file, []byte("0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SecurePath(file); err != nil {
		t.Fatalf("SecurePath(file): %v", err)
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "0123456789abcdef" {
		t.Fatalf("owner should still read token: %q err=%v", data, err)
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatalf("owner should still write token: %v", err)
	}
	_ = f.Close()
	// New files inside the secured directory should still be creatable.
	child := filepath.Join(dir, "child.json")
	if err := os.WriteFile(child, []byte("{}"), 0o600); err != nil {
		t.Fatalf("create child: %v", err)
	}
}
