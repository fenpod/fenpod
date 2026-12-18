//go:build windows

package tasks

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/platform"
)

func platformRunGuestScript(
	ctx *Context,
	scriptPath string,
	argv []string,
	env map[string]string,
) (int, string, string, error) {
	args := append([]string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", scriptPath}, argv...)
	cmd := exec.CommandContext(ctx.Ctx, "powershell.exe", args...)
	cmd.Env = platform.MergeMachinePathIntoEnviron(os.Environ())
	for k, v := range env {
		if strings.TrimSpace(k) == "" {
			continue
		}
		cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", k, v))
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &lineTee{w: &stdout, onLine: guestScriptProgress(ctx, env)}
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = 1
		}
	}
	if code != 0 {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" && err != nil {
			msg = err.Error()
		}
		return code, stdout.String(), stderr.String(), fmt.Errorf("%s", msg)
	}
	return 0, stdout.String(), stderr.String(), nil
}
