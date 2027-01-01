//go:build windows

package fileutil

import (
	"errors"
	"syscall"
)

const (
	errorAccessDenied     syscall.Errno = 5
	errorSharingViolation syscall.Errno = 32
	errorLockViolation    syscall.Errno = 33
)

func isRetryableRenameError(err error) bool {
	return errors.Is(err, errorSharingViolation) ||
		errors.Is(err, errorAccessDenied) ||
		errors.Is(err, errorLockViolation)
}
