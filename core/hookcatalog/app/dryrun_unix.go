//go:build !windows

package app

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

// runDryRunCmd executes cmd in its own process group and unconditionally kills
// the entire process group when execution finishes or context expires, preventing
// detached background child processes from outliving the dry-run slot.
func runDryRunCmd(ctx context.Context, cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = 2 * time.Second
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	pgid := cmd.Process.Pid
	defer func() {
		if pgid > 0 {
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
		}
	}()
	_ = ctx
	return cmd.Wait()
}
