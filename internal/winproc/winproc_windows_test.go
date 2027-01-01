//go:build windows

package winproc

import (
	"context"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

func TestConfigureSetsWindowAndGroupFlags(t *testing.T) {
	Configure(nil, true) // must be a no-op

	cmd := exec.Command("cmd", "/c", "exit 0")
	Configure(cmd, true)
	if cmd.SysProcAttr == nil {
		t.Fatal("SysProcAttr was not created")
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatal("HideWindow should be set")
	}
	if cmd.SysProcAttr.CreationFlags&createNoWindow == 0 {
		t.Fatalf("CreationFlags = 0x%x, missing CREATE_NO_WINDOW", cmd.SysProcAttr.CreationFlags)
	}
	if cmd.SysProcAttr.CreationFlags&createNewProcessGroup == 0 {
		t.Fatalf("CreationFlags = 0x%x, missing CREATE_NEW_PROCESS_GROUP", cmd.SysProcAttr.CreationFlags)
	}
	if cmd.WaitDelay != 3*time.Second {
		t.Fatalf("WaitDelay = %v, want 3s", cmd.WaitDelay)
	}
	if cmd.Cancel == nil {
		t.Fatal("Cancel hook was not installed for newGroup")
	}

	// Existing flags and WaitDelay are preserved; newGroup=false leaves Cancel
	// untouched.
	cmd = exec.Command("cmd", "/c", "exit 0")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x4}
	cmd.WaitDelay = time.Second
	Configure(cmd, false)
	if cmd.SysProcAttr.CreationFlags&0x4 == 0 {
		t.Fatalf("existing CreationFlags were overwritten: 0x%x", cmd.SysProcAttr.CreationFlags)
	}
	if cmd.SysProcAttr.CreationFlags&createNoWindow == 0 || !cmd.SysProcAttr.HideWindow {
		t.Fatalf("missing hidden-window flags: %+v", cmd.SysProcAttr)
	}
	if cmd.SysProcAttr.CreationFlags&createNewProcessGroup != 0 {
		t.Fatal("newGroup=false must not add CREATE_NEW_PROCESS_GROUP")
	}
	if cmd.WaitDelay != time.Second {
		t.Fatalf("existing WaitDelay overwritten: %v", cmd.WaitDelay)
	}
	if cmd.Cancel != nil {
		t.Fatal("newGroup=false must not replace Cancel")
	}
}

func TestKillTreeHandlesNilAndExitedProcesses(t *testing.T) {
	KillTree(nil)
	KillTree(exec.Command("cmd", "/c", "exit 0"))

	cmd := exec.Command("cmd", "/c", "exit 0")
	if err := cmd.Run(); err != nil {
		t.Fatalf("helper command failed: %v", err)
	}
	KillTree(cmd) // already exited: must not panic or hang
}

func TestCancelKillsProcessTree(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, "cmd", "/c", "ping -n 30 127.0.0.1 >NUL")
	Configure(cmd, true)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper process: %v", err)
	}
	start := time.Now()
	cancel()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("canceled process tree did not terminate in time")
	}
	if elapsed := time.Since(start); elapsed > 7*time.Second {
		t.Fatalf("process tree cancellation took too long: %v", elapsed)
	}
}
