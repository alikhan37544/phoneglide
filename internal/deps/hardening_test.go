package deps

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSafeExtractPathRejectsUnsafeNames(t *testing.T) {
	dest := t.TempDir()
	allowed := []string{"", ".", "pkg/scrcpy.exe", "pkg/my tools/file name.txt", "./pkg/a.txt"}
	for _, name := range allowed {
		if _, err := safeExtractPath(dest, name); err != nil {
			t.Errorf("safeExtractPath(%q) unexpected error: %v", name, err)
		}
	}

	unsafe := []string{
		"../escape.txt",
		"pkg/../../escape.txt",
		"/etc/passwd",
		`\windows\system32\evil.dll`,
		"//server/share/file",
		"pkg/file.",
		"pkg/file ",
		"pkg/file:stream",
		"pkg/bad\x00name",
		"pkg/bad\x01name",
		"pkg/CON",
		"pkg/PRN.txt",
		"pkg/AUX",
		"pkg/NUL",
		"pkg/COM1",
		"pkg/LPT9.log",
	}
	for _, name := range unsafe {
		if _, err := safeExtractPath(dest, name); err == nil {
			t.Errorf("safeExtractPath(%q) should fail", name)
		}
	}
}

func TestSafeExtractPathReservedDeviceNamesWithMultipleDots(t *testing.T) {
	dest := t.TempDir()
	// Windows reserves the device base name even when extra extension-like
	// components follow it (NUL.tar.gz still opens the NUL device).
	for _, name := range []string{"pkg/NUL.tar.gz", "pkg/CON.backup.zip", "pkg/COM1.a.b"} {
		if _, err := safeExtractPath(dest, name); err == nil {
			t.Errorf("safeExtractPath(%q) should reject a reserved Windows device name", name)
		}
	}
}

func TestExtractZipSkipsSymlinksAndRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "a.zip")
	f, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	ok, err := zw.Create("pkg/ok.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ok.Write([]byte("ok")); err != nil {
		t.Fatal(err)
	}
	hdr := &zip.FileHeader{Name: "pkg/link"}
	hdr.SetMode(os.ModeSymlink | 0o777)
	link, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := link.Write([]byte("../outside")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(dir, "out")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := extractZip(archivePath, dest); err != nil {
		t.Fatalf("extractZip: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(dest, "pkg", "ok.txt")); err != nil || string(data) != "ok" {
		t.Fatalf("regular file not extracted: %q, %v", data, err)
	}
	if _, err := os.Lstat(filepath.Join(dest, "pkg", "link")); !os.IsNotExist(err) {
		t.Fatalf("symlink entry should have been skipped, lstat err=%v", err)
	}

	for _, badName := range []string{"../escape.txt", `..\escape.txt`, "pkg/../../escape.txt"} {
		badPath := filepath.Join(dir, strings.ReplaceAll(badName, "/", "_")+".zip")
		bf, err := os.Create(badPath)
		if err != nil {
			t.Fatal(err)
		}
		bw := zip.NewWriter(bf)
		w, err := bw.Create(badName)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte("nope"))
		_ = bw.Close()
		_ = bf.Close()
		if err := extractZip(badPath, dest); err == nil {
			t.Errorf("extractZip accepted traversal entry %q", badName)
		}
	}
}

func makeTarGz(t *testing.T, headers []*tar.Header, bodies [][]byte) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for i, h := range headers {
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if i < len(bodies) && len(bodies[i]) > 0 {
			if _, err := tw.Write(bodies[i]); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "a.tar.gz")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExtractTarGzRejectsLinksAndTraversal(t *testing.T) {
	dest := t.TempDir()
	symlink := makeTarGz(t,
		[]*tar.Header{{Name: "pkg/link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd", Mode: 0o777}},
		nil)
	if err := extractTarGz(symlink, dest); err == nil {
		t.Fatal("extractTarGz accepted a symlink")
	}
	hardlink := makeTarGz(t,
		[]*tar.Header{{Name: "pkg/hard", Typeflag: tar.TypeLink, Linkname: "pkg/other", Mode: 0o644}},
		nil)
	if err := extractTarGz(hardlink, dest); err == nil {
		t.Fatal("extractTarGz accepted a hardlink")
	}
	traversal := makeTarGz(t,
		[]*tar.Header{{Name: "../escape.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 4}},
		[][]byte{[]byte("nope")})
	if err := extractTarGz(traversal, dest); err == nil {
		t.Fatal("extractTarGz accepted a traversal entry")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dest), "escape.txt")); !os.IsNotExist(err) {
		t.Fatalf("traversal file escaped destination: %v", err)
	}
	badGzip := filepath.Join(t.TempDir(), "bad.tar.gz")
	if err := os.WriteFile(badGzip, []byte("not gzip"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := extractTarGz(badGzip, dest); err == nil {
		t.Fatal("extractTarGz accepted invalid gzip data")
	}
}

func TestReplaceDirAndFileWithBackup(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	dst := filepath.Join(root, "dst")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "new.txt"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "old.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A stale backup from a crashed previous install must be removed.
	if err := os.WriteFile(dst+".old", []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := replaceDir(src, dst); err != nil {
		t.Fatalf("replaceDir: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(dst, "new.txt")); err != nil || string(data) != "new" {
		t.Fatalf("new dir content = %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(dst, "old.txt")); !os.IsNotExist(err) {
		t.Fatalf("old file survived replacement: %v", err)
	}
	if _, err := os.Stat(dst + ".old"); !os.IsNotExist(err) {
		t.Fatalf("backup directory was not cleaned up: %v", err)
	}

	// Missing source must not damage the installed destination.
	if err := replaceDir(filepath.Join(root, "missing"), dst); err == nil {
		t.Fatal("replaceDir accepted a missing source")
	}
	if data, err := os.ReadFile(filepath.Join(dst, "new.txt")); err != nil || string(data) != "new" {
		t.Fatalf("destination changed after failed replaceDir: %q, %v", data, err)
	}

	// File replacement uses the same backup/rollback path.
	newFile := filepath.Join(root, "uv.new")
	oldFile := filepath.Join(root, "uv")
	if err := os.WriteFile(newFile, []byte("2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldFile, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := replaceFile(newFile, oldFile); err != nil {
		t.Fatalf("replaceFile: %v", err)
	}
	if data, err := os.ReadFile(oldFile); err != nil || string(data) != "2" {
		t.Fatalf("replaced file = %q, %v", data, err)
	}
	if _, err := os.Stat(oldFile + ".old"); !os.IsNotExist(err) {
		t.Fatalf("file backup was not removed: %v", err)
	}
	if err := replaceFile(filepath.Join(root, "missing-file"), oldFile); err == nil {
		t.Fatal("replaceFile accepted a missing source")
	}
	if data, err := os.ReadFile(oldFile); err != nil || string(data) != "2" {
		t.Fatalf("file changed after failed replace: %q, %v", data, err)
	}

	// Missing destinations are created without leaving a backup behind.
	if err := os.WriteFile(newFile, []byte("fresh"), 0o644); err != nil {
		t.Fatal(err)
	}
	fresh := filepath.Join(root, "nested", "fresh.bin")
	if err := replaceFile(newFile, fresh); err != nil {
		t.Fatalf("replaceFile new destination: %v", err)
	}
	if data, err := os.ReadFile(fresh); err != nil || string(data) != "fresh" {
		t.Fatalf("fresh file = %q, %v", data, err)
	}
	if _, err := os.Stat(fresh + ".old"); !os.IsNotExist(err) {
		t.Fatalf("unexpected backup for new file: %v", err)
	}
}

func TestExpectedChecksumFailsClosed(t *testing.T) {
	hash := sha256.Sum256([]byte("hello"))
	hashHex := hex.EncodeToString(hash[:])

	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/404":
			http.NotFound(w, r)
		case "/empty":
			_, _ = w.Write([]byte("no checksums here\n"))
		case "/wrong":
			_, _ = fmt.Fprintf(w, "%s  other.zip\n", hashHex)
		case "/ok":
			_, _ = fmt.Fprintf(w, "%s  asset.zip\n", strings.ToUpper(hashHex))
		case "/star":
			_, _ = fmt.Fprintf(w, "%s *asset.zip\n", hashHex)
		case "/single":
			_, _ = fmt.Fprintf(w, "%s\n", hashHex)
		case "/error":
			http.Error(w, "boom", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	origTransport := http.DefaultTransport
	http.DefaultTransport = ts.Client().Transport
	t.Cleanup(func() {
		http.DefaultTransport = origTransport
		ts.Close()
	})
	base := "https://" + ts.Listener.Addr().String()
	ctx := context.Background()

	_, err := expectedChecksum(ctx, base+"/404", "asset.zip")
	if err == nil {
		t.Fatal("expectedChecksum accepted a 404 checksum response")
	}
	if !errors.Is(err, errHTTPNotFound) {
		t.Fatalf("404 checksum error should wrap errHTTPNotFound: %v", err)
	}
	if _, err := expectedChecksum(ctx, base+"/empty", "asset.zip"); err == nil {
		t.Fatal("expectedChecksum accepted a checksum file without an entry")
	}
	if _, err := expectedChecksum(ctx, base+"/wrong", "asset.zip"); err == nil {
		t.Fatal("expectedChecksum accepted an entry for a different file")
	}
	got, err := expectedChecksum(ctx, base+"/ok", "asset.zip")
	if err != nil || got != hashHex {
		t.Fatalf("expectedChecksum /ok = %q, %v", got, err)
	}
	got, err = expectedChecksum(ctx, base+"/star", "asset.zip")
	if err != nil || got != hashHex {
		t.Fatalf("expectedChecksum /star = %q, %v", got, err)
	}
	got, err = expectedChecksum(ctx, base+"/single", "anything.zip")
	if err != nil || got != hashHex {
		t.Fatalf("expectedChecksum /single = %q, %v", got, err)
	}
	if _, err := expectedChecksum(ctx, base+"/error", "asset.zip"); err == nil {
		t.Fatal("expectedChecksum accepted an HTTP 500 response")
	}
	if _, err := expectedChecksum(ctx, "http://example.com/SHA256SUMS", "asset.zip"); err == nil {
		t.Fatal("expectedChecksum accepted a non-HTTPS URL")
	}
	if _, err := expectedChecksum(ctx, "   ", "asset.zip"); err == nil {
		t.Fatal("expectedChecksum accepted an empty URL")
	}

	if _, err := fetchText(ctx, base+"/404", 1024); !errors.Is(err, errHTTPNotFound) {
		t.Fatalf("fetchText 404 error = %v, want errHTTPNotFound", err)
	}

	// verifySHA256 must reject missing and mismatched expectations.
	file := filepath.Join(t.TempDir(), "asset.zip")
	if err := os.WriteFile(file, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifySHA256(file, ""); err == nil {
		t.Fatal("verifySHA256 accepted an empty expected checksum")
	}
	if err := verifySHA256(file, strings.Repeat("0", 64)); err == nil {
		t.Fatal("verifySHA256 accepted a mismatched checksum")
	}
	if err := verifySHA256(file, strings.ToUpper(hashHex)); err != nil {
		t.Fatalf("verifySHA256 rejected a matching uppercase checksum: %v", err)
	}

	// Downloads refuse plain HTTP before touching the destination.
	dest := filepath.Join(t.TempDir(), "download.bin")
	if _, err := downloadFile(ctx, "http://example.com/x", dest, nil); err == nil {
		t.Fatal("downloadFile accepted a non-HTTPS URL")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("failed download left destination behind: %v", err)
	}
}
