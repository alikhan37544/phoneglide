package deps

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alikhan37544/phoneglide/internal/model"
)

func TestChecksumParsing(t *testing.T) {
	sums := "abc  not-this.zip\r\n" + strings.Repeat("a", 64) + "  scrcpy-win64-v5.2.zip\r\n"
	got := checksumFor(sums, "scrcpy-win64-v5.2.zip")
	if got != strings.Repeat("a", 64) {
		t.Fatalf("checksumFor = %q", got)
	}
	if got := checksumFor(strings.Repeat("b", 64)+"\n", "anything"); got != strings.Repeat("b", 64) {
		t.Fatalf("single checksum = %q", got)
	}
	if got := checksumFor("not a checksum", "x"); got != "" {
		t.Fatalf("invalid checksum = %q", got)
	}
}

func TestExtractZipAndTarGzSafely(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "a.zip")
	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	w, err := zw.Create("pkg/scrcpy.exe")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("binary"))
	_ = zw.Close()
	_ = zf.Close()
	dest := filepath.Join(dir, "out")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := extractZip(zipPath, dest); err != nil {
		t.Fatalf("extractZip: %v", err)
	}
	found, err := findFile(dest, "scrcpy.exe")
	if err != nil || !strings.HasSuffix(filepath.ToSlash(found), "pkg/scrcpy.exe") {
		t.Fatalf("findFile = %q, %v", found, err)
	}

	// Traversal entries must be rejected.
	badPath := filepath.Join(dir, "bad.zip")
	bf, _ := os.Create(badPath)
	bw := zip.NewWriter(bf)
	w, _ = bw.Create("../escape.txt")
	_, _ = w.Write([]byte("nope"))
	_ = bw.Close()
	_ = bf.Close()
	if err := extractZip(badPath, dest); err == nil {
		t.Fatal("expected traversal zip to fail")
	}

	var tarBuf bytes.Buffer
	gz := gzip.NewWriter(&tarBuf)
	tw := tar.NewWriter(gz)
	body := []byte("binary")
	_ = tw.WriteHeader(&tar.Header{Name: "pkg/scrcpy", Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(body)
	_ = tw.Close()
	_ = gz.Close()
	tarPath := filepath.Join(dir, "a.tar.gz")
	if err := os.WriteFile(tarPath, tarBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	tarDest := filepath.Join(dir, "tarout")
	if err := os.MkdirAll(tarDest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := extractTarGz(tarPath, tarDest); err != nil {
		t.Fatalf("extractTarGz: %v", err)
	}
	if _, err := findFile(tarDest, "scrcpy"); err != nil {
		t.Fatalf("tar findFile: %v", err)
	}
}

func TestManagerSnapshotReportsMissingAndProgress(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("PHONEGLIDE_CONFIG_DIR", cfgDir)
	t.Setenv("PATH", t.TempDir())
	m := NewManager(filepath.Join(cfgDir, "tools"))
	snap := m.Snapshot(model.Tools{Platform: "windows"})
	if snap.Ready || len(snap.Items) != 3 {
		t.Fatalf("initial snapshot = %#v", snap)
	}
	for _, item := range snap.Items {
		if item.Installed || item.State != StateMissing {
			t.Fatalf("expected missing item, got %#v", item)
		}
	}

	m.update(DepScrcpy, StateDownload, 42, "Downloading scrcpy")
	m.mu.Lock()
	m.running = true
	m.mu.Unlock()
	snap = m.Snapshot(model.Tools{Platform: "windows"})
	if !snap.Installing || snap.Ready {
		t.Fatalf("expected installing and not ready: %#v", snap)
	}
	var scrcpy model.Dependency
	for _, item := range snap.Items {
		if item.ID == DepScrcpy {
			scrcpy = item
		}
	}
	if scrcpy.State != StateDownload || scrcpy.Progress != 42 || scrcpy.Message != "Downloading scrcpy" {
		t.Fatalf("scrcpy progress = %#v", scrcpy)
	}
}
