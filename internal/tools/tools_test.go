package tools

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestResolveRejectsMissingOverride(t *testing.T) {
	t.Setenv("PHONEGLIDE_TEST_BIN", "/definitely/not/a/real/binary")
	if got := Resolve("PHONEGLIDE_TEST_BIN", "true"); got != "" {
		t.Fatalf("Resolve with missing override = %q, want empty", got)
	}
	if _, ok := Look("PHONEGLIDE_TEST_BIN", "true"); ok {
		t.Fatal("Look should report missing override as unavailable")
	}
}

func TestLookRequiresExecutableFile(t *testing.T) {
	dir := t.TempDir()
	name := "tool"
	if runtime.GOOS == "windows" {
		name = "tool.exe"
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PHONEGLIDE_TEST_BIN", path)
	if runtime.GOOS != "windows" {
		if _, ok := Look("PHONEGLIDE_TEST_BIN", "true"); ok {
			t.Fatal("non-executable file must not be reported as available")
		}
		if err := os.Chmod(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got, ok := Look("PHONEGLIDE_TEST_BIN", "true"); !ok || got != path {
		t.Fatalf("executable override Look = %q, %v", got, ok)
	}
}
