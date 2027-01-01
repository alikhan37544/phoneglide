//go:build !windows

// Package winsec applies explicit Windows DACLs to PhoneGlide's config files.
// On non-Windows platforms SecurePath is a no-op; POSIX permissions are
// enforced with fileutil.Chmod (0700 directories, 0600 files).
package winsec

// SecurePath is a no-op outside Windows.
func SecurePath(string) error { return nil }
