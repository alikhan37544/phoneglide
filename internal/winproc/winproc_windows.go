//go:build windows

// Package winproc configures child processes so console tools launched by the
// windowless PhoneGlide daemon never flash or leave a console window behind.
package winproc

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

const (
	createNoWindow        = 0x0800_0000
	createNewProcessGroup = 0x0000_0200
)

// Configure hides the child's console window and makes cancellation terminate
// the whole descendant tree. When newGroup is true the child also gets its own
// process group and a custom Cancel that invokes taskkill /T /F.
func Configure(cmd *exec.Cmd, newGroup bool) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = 3 * time.Second
	}
	if newGroup {
		cmd.SysProcAttr.CreationFlags |= createNewProcessGroup
		cmd.Cancel = func() error {
			KillTree(cmd)
			return nil
		}
	}
}

// KillTree force-terminates the process and all of its descendants using the
// system taskkill binary (absolute path, no PATH lookup) and a bounded timeout.
func KillTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	pid := cmd.Process.Pid
	if pid <= 0 {
		return
	}
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	taskkill := filepath.Join(root, "System32", "taskkill.exe")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	kill := exec.CommandContext(ctx, taskkill, "/PID", strconv.Itoa(pid), "/T", "/F")
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	_ = kill.Run()
	_ = cmd.Process.Kill()
}
