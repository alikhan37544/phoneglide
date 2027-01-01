//go:build !windows

package fileutil

import "os"

// Chmod applies POSIX permissions and returns any error.
func Chmod(path string, mode os.FileMode) error {
	return os.Chmod(path, mode)
}
