//go:build windows

package core

import (
	"os/exec"
	"time"

	"github.com/alikhan37544/phoneglide/internal/winproc"
)

func configureProcessGroup(cmd *exec.Cmd) {
	winproc.Configure(cmd, true)
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = 2 * time.Second
	}
}

func forceKillCommand(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	winproc.KillTree(cmd)
}
