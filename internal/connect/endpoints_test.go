package connect

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSavedEndpointsSaveLoadRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "config")
	path := filepath.Join(dir, "endpoints.json")
	s := SavedEndpoints{Path: path}

	in := []string{" 192.168.1.8:43965 ", "192.168.1.9:5555", "192.168.1.8:43965", "", "   "}
	if err := s.Save(in); err != nil {
		t.Fatalf("Save error: %v", err)
	}

	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0o700 {
		t.Fatalf("dir mode = %o want 700", perm)
	}
	fileInfo, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat file: %v", err)
	}
	if perm := fileInfo.Mode().Perm(); perm != 0o600 {
		t.Fatalf("file mode = %o want 600", perm)
	}

	got := s.Load()
	want := []string{"192.168.1.8:43965", "192.168.1.9:5555"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Load() = %#v want %#v", got, want)
	}

	// No temporary files should remain.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "endpoints.json" {
		t.Fatalf("unexpected files after save: %#v", entries)
	}
}

func TestSavedEndpointsSaveEmptyAndSecureExistingDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "existing")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "e.json")
	s := SavedEndpoints{Path: path}
	if err := s.Save(nil); err != nil {
		t.Fatalf("Save error: %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Fatalf("dir mode = %o want 700", perm)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) != "[]" {
		t.Fatalf("empty save content = %q", data)
	}
	if got := s.Load(); len(got) != 0 {
		t.Fatalf("expected empty load, got %#v", got)
	}
}

func TestSavedEndpointsSaveErrors(t *testing.T) {
	if err := (SavedEndpoints{Path: ""}).Save([]string{"a"}); err == nil {
		t.Fatal("expected error for empty path")
	}
}

func TestSavedEndpointsLoadMissingAndCorrupt(t *testing.T) {
	dir := t.TempDir()
	missing := SavedEndpoints{Path: filepath.Join(dir, "missing.json")}
	if got := missing.Load(); len(got) != 0 {
		t.Fatalf("missing Load = %#v", got)
	}
	if got := (SavedEndpoints{Path: ""}).Load(); len(got) != 0 {
		t.Fatalf("empty path Load = %#v", got)
	}

	corrupt := filepath.Join(dir, "corrupt.json")
	if err := os.WriteFile(corrupt, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := (SavedEndpoints{Path: corrupt}).Load(); len(got) != 0 {
		t.Fatalf("corrupt Load = %#v", got)
	}

	object := filepath.Join(dir, "object.json")
	if err := os.WriteFile(object, []byte(`{"a":"b"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := (SavedEndpoints{Path: object}).Load(); len(got) != 0 {
		t.Fatalf("object Load = %#v", got)
	}

	dirty := filepath.Join(dir, "dirty.json")
	if err := os.WriteFile(dirty, []byte(`[" a ", "a", "", "b", "b"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := (SavedEndpoints{Path: dirty}).Load()
	want := []string{"a", "b"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("dirty Load = %#v want %#v", got, want)
	}
}

func TestSavedEndpointsAddRemove(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "endpoints.json")
	s := SavedEndpoints{Path: path}

	if err := s.Add(" 192.168.1.8:43965 "); err != nil {
		t.Fatalf("Add error: %v", err)
	}
	if err := s.Add("192.168.1.8:43965"); err != nil {
		t.Fatalf("duplicate Add error: %v", err)
	}
	if err := s.Add("192.168.1.9:5555"); err != nil {
		t.Fatalf("Add 2 error: %v", err)
	}
	if got := s.Load(); !reflect.DeepEqual(got, []string{"192.168.1.8:43965", "192.168.1.9:5555"}) {
		t.Fatalf("after Add: %#v", got)
	}
	if err := s.Add("   "); err == nil {
		t.Fatal("expected error for empty endpoint")
	}

	if err := s.Remove("192.168.1.8:43965"); err != nil {
		t.Fatalf("Remove error: %v", err)
	}
	if got := s.Load(); !reflect.DeepEqual(got, []string{"192.168.1.9:5555"}) {
		t.Fatalf("after Remove: %#v", got)
	}
	if err := s.Remove("does-not-exist:5555"); err != nil {
		t.Fatalf("Remove missing error: %v", err)
	}
	if got := s.Load(); !reflect.DeepEqual(got, []string{"192.168.1.9:5555"}) {
		t.Fatalf("after Remove missing: %#v", got)
	}
	if err := s.Remove(""); err == nil {
		t.Fatal("expected error for empty endpoint")
	}
}
