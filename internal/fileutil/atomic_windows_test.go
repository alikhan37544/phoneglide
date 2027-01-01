//go:build windows

package fileutil

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestRetryRenameRetriesSharingViolation(t *testing.T) {
	calls := 0
	err := retryRename("a", "b", func(from, to string) error {
		calls++
		if calls < 3 {
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: errorSharingViolation}
		}
		return nil
	}, 5, time.Millisecond)
	if err != nil {
		t.Fatalf("retryRename: %v", err)
	}
	if calls != 3 {
		t.Fatalf("calls = %d want 3", calls)
	}
}

func TestRetryRenameExhaustsAndReturnsError(t *testing.T) {
	calls := 0
	err := retryRename("a", "b", func(from, to string) error {
		calls++
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: errorSharingViolation}
	}, 3, time.Millisecond)
	if !errors.Is(err, errorSharingViolation) {
		t.Fatalf("err = %v want sharing violation", err)
	}
	if calls != 3 {
		t.Fatalf("calls = %d want 3", calls)
	}
}

func TestWriteAtomicRetriesWhileTargetHeldOpen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	ptr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(ptr, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Skipf("cannot open target exclusively: %v", err)
	}
	go func() {
		time.Sleep(120 * time.Millisecond)
		_ = syscall.CloseHandle(h)
	}()
	if err := WriteAtomic(path, []byte("new"), 0o600); err != nil {
		t.Fatalf("WriteAtomic should retry the sharing violation: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new" {
		t.Fatalf("content = %q want new", data)
	}
}
