//go:build !windows

package fileutil

func isRetryableRenameError(error) bool { return false }
