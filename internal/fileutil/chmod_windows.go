//go:build windows

package fileutil

import "os"

// Chmod is best-effort on Windows: os.Chmod only toggles the read-only bit and
// can fail on some filesystems. Permission hardening on Windows is handled by
// winsec's explicit DACL helper, so chmod errors are non-fatal.
func Chmod(path string, mode os.FileMode) error {
	_ = os.Chmod(path, mode)
	return nil
}
