//go:build windows

package core

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"github.com/alikhan37544/phoneglide/internal/winproc"
)

func TestConfigureProcessGroupWindows(t *testing.T) {
	cmd := exec.Command("cmd", "/c", "exit 0")
	configureProcessGroup(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.HideWindow {
		t.Fatalf("process group did not hide window: %+v", cmd.SysProcAttr)
	}
	if cmd.SysProcAttr.CreationFlags&0x08000000 == 0 || cmd.SysProcAttr.CreationFlags&0x00000200 == 0 {
		t.Fatalf("process group flags missing: 0x%x", cmd.SysProcAttr.CreationFlags)
	}
	if cmd.Cancel == nil {
		t.Fatal("process group cancel hook missing")
	}
	if cmd.WaitDelay <= 0 || cmd.WaitDelay > 4*time.Second {
		t.Fatalf("WaitDelay = %v, want bounded positive delay", cmd.WaitDelay)
	}
}

func TestForceKillCommandHandlesNil(t *testing.T) {
	forceKillCommand(nil)
	forceKillCommand(exec.Command("cmd", "/c", "exit 0"))

	cmd := exec.CommandContext(context.Background(), "cmd", "/c", "exit 0")
	configureProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	winproc.KillTree(cmd)
	_ = cmd.Wait()
	forceKillCommand(cmd) // already waited: must be a safe no-op
}
