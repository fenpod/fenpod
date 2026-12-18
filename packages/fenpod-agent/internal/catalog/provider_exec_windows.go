//go:build windows

package catalog

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/httputil"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/installerlog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/observability"
)

func commandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func runCmd(ctx context.Context, name string, args ...string) (int, error) {
	observability.Default().SetWaitingOn(name + " " + strings.Join(args, " "))
	defer observability.Default().ClearWaitingOn()
	watchCtx, stopWatch := context.WithCancel(ctx)
	defer stopWatch()
	installerlog.Watch(watchCtx)
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = installerlog.Stream(os.Stdout)
	cmd.Stderr = installerlog.Stream(os.Stderr)
	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), err
	}
	return 1, err
}

// runInstaller starts a vendor installer with an explicit command line (see
// installerCommandLine) instead of Go's argv escaping.
func runInstaller(ctx context.Context, exePath string, args ...string) (int, error) {
	line := installerCommandLine(exePath, args)
	observability.Default().SetWaitingOn(line)
	defer observability.Default().ClearWaitingOn()
	watchCtx, stopWatch := context.WithCancel(ctx)
	defer stopWatch()
	installerlog.Watch(watchCtx)
	cmd := exec.CommandContext(ctx, exePath)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}
	cmd.Stdout = installerlog.Stream(os.Stdout)
	cmd.Stderr = installerlog.Stream(os.Stderr)
	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), err
	}
	return 1, err
}

func downloadFile(ctx context.Context, url, dest string) error {
	return httputil.DownloadToFile(ctx, url, dest)
}

func findGlobFile(root, pattern string) (string, error) {
	if pattern == "" {
		pattern = "*.exe"
	}
	var found string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		matched, _ := filepath.Match(pattern, filepath.Base(path))
		if matched && found == "" {
			found = path
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if found == "" {
		return "", fmt.Errorf("no file matching %q inside archive", pattern)
	}
	return found, nil
}

func runCmdCombined(ctx context.Context, name string, args ...string) (int, string, error) {
	observability.Default().SetWaitingOn(name + " " + strings.Join(args, " "))
	defer observability.Default().ClearWaitingOn()
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	combined := strings.TrimSpace(string(out))
	if err == nil {
		return 0, combined, nil
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), combined, err
	}
	return 1, combined, err
}

func runPowerShellCapture(ctx context.Context, script string) (int, string, error) {
	return runCmdCombined(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
}

func logPowerShellOutput(log func(string), prefix, output string) {
	if log == nil || strings.TrimSpace(output) == "" {
		return
	}
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		log(prefix + line)
	}
}
