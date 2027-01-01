//go:build !windows

// Package winproc configures child processes so console tools launched by the
// windowless PhoneGlide daemon never flash or leave a console window behind.
package winproc

import "os/exec"

// Configure is a no-op on non-Windows hosts.
func Configure(cmd *exec.Cmd, newGroup bool) {
	_ = cmd
	_ = newGroup
}
