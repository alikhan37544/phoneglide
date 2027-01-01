// Package fileutil provides crash-safe JSON/file persistence helpers:
// atomic replacement with bounded Windows retry, stale temp cleanup, corrupt
// file quarantine and user path expansion.
package fileutil

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	renameAttempts  = 8
	renameRetryBase = 10 * time.Millisecond
	renameRetryMax  = 250 * time.Millisecond
)

// WriteAtomic writes data to path via a temporary file in the same directory,
// syncs it, and atomically replaces path. On Windows, renames that collide with
// a transient sharing violation are retried with bounded backoff.
func WriteAtomic(path string, data []byte, perm os.FileMode) error {
	if path == "" {
		return errors.New("fileutil: empty path")
	}
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("create directory: %w", err)
		}
		if err := Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("secure directory: %w", err)
		}
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := Chmod(tmpName, perm); err != nil {
		cleanup()
		return fmt.Errorf("secure temp file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := renameWithRetry(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("replace %s: %w", filepath.Base(path), err)
	}
	// Best effort: the temp file was already created with the requested mode.
	_ = Chmod(path, perm)
	return nil
}

func renameWithRetry(from, to string) error {
	return retryRename(from, to, os.Rename, renameAttempts, renameRetryBase)
}

// retryRename runs rename up to attempts times, retrying only transient
// platform errors (Windows sharing/access violations) with exponential backoff
// capped at renameRetryMax.
func retryRename(from, to string, rename func(string, string) error, attempts int, base time.Duration) error {
	if attempts < 1 {
		attempts = 1
	}
	if base <= 0 {
		base = time.Millisecond
	}
	delay := base
	var err error
	for i := 0; i < attempts; i++ {
		err = rename(from, to)
		if err == nil {
			return nil
		}
		if !isRetryableRenameError(err) || i == attempts-1 {
			return err
		}
		time.Sleep(delay)
		delay *= 2
		if delay > renameRetryMax {
			delay = renameRetryMax
		}
	}
	return err
}

// ReadFile reads path and distinguishes a missing file from an unreadable one.
// found is false only when the file does not exist. An unreadable file returns
// found=true with a non-nil error.
func ReadFile(path string) (data []byte, found bool, err error) {
	data, err = os.ReadFile(path)
	if err == nil {
		return data, true, nil
	}
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	return nil, true, err
}
