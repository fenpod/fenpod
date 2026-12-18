package catalog

import (
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/proctree"
)

// outputWaitDelay is how long a finished (or killed) installer may keep its output
// pipes open before the step stops waiting for them.
const outputWaitDelay = 15 * time.Second

// killTreeOnCancel makes a cancelled or timed-out step end the whole installer
// tree, not only the process the agent started: a package manager starts the vendor
// setup as a child. It also stops Wait from blocking forever on output pipes that a
// detached child (an app the installer launched) still holds after the installer exited.
func killTreeOnCancel(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		if err := proctree.Kill(cmd.Process.Pid); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
	cmd.WaitDelay = outputWaitDelay
}

// exitFromRun turns the error of cmd.Run into an exit code. An installer that exited
// while something it started still holds its output pipe (exec.ErrWaitDelay) is judged
// by its own exit code.
func exitFromRun(cmd *exec.Cmd, err error) (int, error) {
	if err == nil {
		return 0, nil
	}
	if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState != nil {
		code := cmd.ProcessState.ExitCode()
		if code == 0 {
			return 0, nil
		}
		return code, fmt.Errorf("exit status %d", code)
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), err
	}
	return 1, err
}
