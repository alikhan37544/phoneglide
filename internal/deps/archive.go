package deps

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	maxArchiveFiles = 20000
	maxArchiveBytes = int64(2) << 30
)

func safeExtractPath(dest, name string) (string, error) {
	reserved := map[string]bool{"con": true, "prn": true, "aux": true, "nul": true}
	for i := 1; i <= 9; i++ {
		reserved[fmt.Sprintf("com%d", i)] = true
		reserved[fmt.Sprintf("lpt%d", i)] = true
	}
	raw := strings.ReplaceAll(name, "\\", "/")
	rawPath := filepath.FromSlash(raw)
	if strings.HasPrefix(raw, "/") || filepath.IsAbs(rawPath) || filepath.VolumeName(rawPath) != "" {
		return "", fmt.Errorf("archive entry has unsafe path %q", name)
	}
	for _, part := range strings.Split(raw, "/") {
		if part == "" || part == "." {
			continue
		}
		if part == ".." || strings.HasSuffix(part, " ") || strings.HasSuffix(part, ".") ||
			strings.ContainsAny(part, ":\x00") || strings.ContainsAny(part, "\x01\x02\x03\x04\x05\x06\x07\x08\x0b\x0c\x0e\x0f") {
			return "", fmt.Errorf("archive entry has unsafe path %q", name)
		}
		base := strings.ToLower(strings.SplitN(part, ".", 2)[0])
		if reserved[base] {
			return "", fmt.Errorf("archive entry has reserved device name: %q", name)
		}
	}
	cleaned := filepath.Clean(filepath.FromSlash(raw))
	if cleaned == "." || cleaned == "" {
		return dest, nil
	}
	if filepath.IsAbs(cleaned) || filepath.VolumeName(cleaned) != "" || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("archive entry has unsafe path %q", name)
	}
	target := filepath.Join(dest, cleaned)
	rel, err := filepath.Rel(dest, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("archive entry escapes destination: %q", name)
	}
	return target, nil
}

func extractZip(archivePath, dest string) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer zr.Close()
	if len(zr.File) > maxArchiveFiles {
		return errors.New("archive contains too many files")
	}
	var total int64
	for _, f := range zr.File {
		target, err := safeExtractPath(dest, f.Name)
		if err != nil {
			return err
		}
		mode := f.Mode()
		if mode&os.ModeSymlink != 0 {
			// Archive symlinks are not needed for the bundled tools and can be
			// a path-escape vector; skip them.
			continue
		}
		if f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/") {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		perm := mode.Perm()
		if perm == 0 {
			perm = 0o644
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
		if err != nil {
			_ = rc.Close()
			return err
		}
		written, copyErr := copyWithLimit(out, rc, &total)
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if written != int64(f.UncompressedSize64) {
			// Sizes may be omitted in unusual zips; the byte limit already
			// protects extraction, so do not fail on a mismatch.
			_ = written
		}
		_ = os.Chmod(target, perm)
	}
	return nil
}

func extractTarGz(archivePath, dest string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var total int64
	files := 0
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		files++
		if files > maxArchiveFiles {
			return errors.New("archive contains too many files")
		}
		target, err := safeExtractPath(dest, hdr.Name)
		if err != nil {
			return err
		}
		mode := hdr.FileInfo().Mode()
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			perm := mode.Perm()
			if perm == 0 {
				perm = 0o644
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
			if err != nil {
				return err
			}
			_, copyErr := copyWithLimit(out, tr, &total)
			closeErr := out.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
			_ = os.Chmod(target, perm)
		case tar.TypeSymlink, tar.TypeLink:
			return fmt.Errorf("archive links are not supported for security reasons: %q", hdr.Name)
		}
	}
	return nil
}

func copyWithLimit(dst io.Writer, src io.Reader, total *int64) (int64, error) {
	buf := make([]byte, 64*1024)
	var written int64
	for {
		n, rerr := src.Read(buf)
		if n > 0 {
			*total += int64(n)
			if *total > maxArchiveBytes {
				return written, errors.New("archive exceeds size limit")
			}
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return written, werr
			}
			written += int64(n)
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				return written, nil
			}
			return written, rerr
		}
	}
}

func findFile(root string, names ...string) (string, error) {
	var found string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		base := d.Name()
		for _, want := range names {
			if strings.EqualFold(base, want) {
				found = path
				return fs.SkipAll
			}
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.SkipAll) {
		return "", err
	}
	if found == "" {
		return "", fmt.Errorf("archive did not contain %s", strings.Join(names, " or "))
	}
	return found, nil
}

func renameWithRetry(src, dst string) error {
	var err error
	for i := 0; i < 8; i++ {
		if err = os.Rename(src, dst); err == nil {
			return nil
		}
		time.Sleep(time.Duration(75*(i+1)) * time.Millisecond)
	}
	return err
}

func replaceDir(src, dst string) error {
	if info, err := os.Stat(src); err != nil || !info.IsDir() {
		return fmt.Errorf("source directory %s is missing", src)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	backup := dst + ".old"
	_ = os.RemoveAll(backup)
	hadOld := false
	if _, err := os.Stat(dst); err == nil {
		if err := renameWithRetry(dst, backup); err != nil {
			return fmt.Errorf("replace %s: %w", filepath.Base(dst), err)
		}
		hadOld = true
	}
	if err := renameWithRetry(src, dst); err != nil {
		if hadOld {
			_ = renameWithRetry(backup, dst)
		}
		return fmt.Errorf("install %s: %w", filepath.Base(dst), err)
	}
	if hadOld {
		_ = os.RemoveAll(backup)
	}
	return nil
}

func replaceFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	backup := dst + ".old"
	_ = os.Remove(backup)
	hadOld := false
	if _, err := os.Stat(dst); err == nil {
		if err := renameWithRetry(dst, backup); err != nil {
			return fmt.Errorf("replace %s: %w", filepath.Base(dst), err)
		}
		hadOld = true
	}
	if err := renameWithRetry(src, dst); err != nil {
		if hadOld {
			_ = renameWithRetry(backup, dst)
		}
		return fmt.Errorf("install %s: %w", filepath.Base(dst), err)
	}
	if hadOld {
		_ = os.Remove(backup)
	}
	return nil
}

func chmodExecutable(path string) {
	if runtime.GOOS == "windows" {
		return
	}
	_ = os.Chmod(path, 0o755)
}
