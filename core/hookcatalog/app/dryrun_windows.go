//go:build windows

package app

import (
	"os/exec"
	"time"
)

func configureDryRunCmd(cmd *exec.Cmd) {
	cmd.WaitDelay = 2 * time.Second
}
