package deps

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyCompatibilityPatchesFixesVNCWindowsDup(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "uv-tools", "pymobiledevice3", "Lib", "site-packages", "pymobiledevice3", "remote", "core_device", "vnc_server.py")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	original := "def send():\n" + oldVNCSendSocket + "\n    pass\n"
	if err := os.WriteFile(file, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ApplyCompatibilityPatches(root); err != nil {
		t.Fatalf("ApplyCompatibilityPatches: %v", err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if strings.Contains(content, oldVNCSendSocket) && !strings.Contains(content, "base_sock.dup()") {
		t.Fatalf("patch was not applied:\n%s", content)
	}
	if !strings.Contains(content, "except OSError:") || !strings.Contains(content, "send_sock = base_sock.dup()") {
		t.Fatalf("unexpected patched content:\n%s", content)
	}
	// Applying again must be idempotent.
	if err := ApplyCompatibilityPatches(root); err != nil {
		t.Fatalf("second ApplyCompatibilityPatches: %v", err)
	}
	data2, _ := os.ReadFile(file)
	if string(data2) != content {
		t.Fatalf("patch changed content on second run")
	}
}
