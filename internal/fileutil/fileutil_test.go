package fileutil

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWriteAtomicWritesAndCleansTemp(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested")
	path := filepath.Join(dir, "store.json")
	if err := WriteAtomic(path, []byte("hello\n"), 0o600); err != nil {
		t.Fatalf("WriteAtomic: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "hello\n" {
		t.Fatalf("content = %q err = %v", data, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "store.json" {
		t.Fatalf("unexpected files after WriteAtomic: %#v", entries)
	}
}

func TestSweepStaleTemps(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-25 * time.Hour)
	stale := filepath.Join(dir, ".endpoints-old.tmp")
	recent := filepath.Join(dir, ".settings-recent.tmp")
	visible := filepath.Join(dir, "visible.tmp")
	for _, p := range []string{stale, recent, visible} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(visible, old, old); err != nil {
		t.Fatal(err)
	}
	removed, err := SweepStaleTemps(dir, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0] != filepath.Base(stale) {
		t.Fatalf("removed = %#v", removed)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale temp was not removed: %v", err)
	}
	if _, err := os.Stat(recent); err != nil {
		t.Fatalf("recent temp should be kept: %v", err)
	}
	if _, err := os.Stat(visible); err != nil {
		t.Fatalf("non-hidden temp should be kept: %v", err)
	}
}

func TestQuarantinePreservesAndAvoidsCollision(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	original := []byte("{broken")
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	q1, err := Quarantine(path, now)
	if err != nil {
		t.Fatal(err)
	}
	want1 := path + ".corrupt-20260102T030405Z"
	if q1 != want1 {
		t.Fatalf("quarantine path = %q want %q", q1, want1)
	}
	if data, err := os.ReadFile(q1); err != nil || string(data) != string(original) {
		t.Fatalf("quarantined content = %q err=%v", data, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("original should be moved: %v", err)
	}
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	q2, err := Quarantine(path, now)
	if err != nil {
		t.Fatal(err)
	}
	if q2 != want1+"-1" {
		t.Fatalf("collision quarantine path = %q want %q", q2, want1+"-1")
	}
}

func TestResolveUserPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	got, err := ResolveUserPath("~/sub/../cfg")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, "cfg")
	if got != want {
		t.Fatalf("ResolveUserPath = %q want %q", got, want)
	}
	rel, err := ResolveUserPath(filepath.Join(".", "relative", "..", "dir"))
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(rel) || strings.Contains(rel, "..") {
		t.Fatalf("expected absolute clean path, got %q", rel)
	}
	if _, err := ResolveUserPath("   "); err == nil {
		t.Fatal("expected error for empty path")
	}
}

func TestRetryRenameStopsOnNonRetryableError(t *testing.T) {
	calls := 0
	boom := errors.New("boom")
	err := retryRename("a", "b", func(string, string) error {
		calls++
		return boom
	}, 4, time.Millisecond)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v want boom", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d want 1", calls)
	}
}
