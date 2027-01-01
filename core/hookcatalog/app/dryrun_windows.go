//go:build windows

package app

import (
	"context"
	"os/exec"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// runDryRunCmd executes cmd inside a Windows Job Object configured with
// JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE so both timeouts and normal completion
// terminate the full descendant process subtree.
func runDryRunCmd(ctx context.Context, cmd *exec.Cmd) error {
	cmd.WaitDelay = 2 * time.Second
	job, jobErr := windows.CreateJobObject(nil, nil)
	if jobErr == nil {
		info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
			BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
				LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
			},
		}
		_, _ = windows.SetInformationJobObject(
			job,
			windows.JobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&info)),
			uint32(unsafe.Sizeof(info)),
		)
		defer windows.CloseHandle(job)
	}

	if err := cmd.Start(); err != nil {
		return err
	}
	if jobErr == nil && cmd.Process != nil {
		if procHandle, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid)); err == nil {
			_ = windows.AssignProcessToJobObject(job, procHandle)
			_ = windows.CloseHandle(procHandle)
		}
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		if jobErr == nil {
			_ = windows.TerminateJobObject(job, 1)
		}
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		err := <-done
		if err != nil {
			return err
		}
		return ctx.Err()
	}
}
