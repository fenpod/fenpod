package provision

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

var LookPath = exec.LookPath

type CommandResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

var RunCommand = func(name string, args ...string) (CommandResult, error) {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	res := CommandResult{Stdout: string(out)}
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			res.ExitCode = ee.ExitCode()
			res.Stderr = string(ee.Stderr)
			if res.Stderr == "" {
				res.Stderr = string(out)
			}
			return res, fmt.Errorf("%s failed (exit %d): %s", name, res.ExitCode, strings.TrimSpace(res.Stderr))
		}
		return res, fmt.Errorf("%s failed: %w", name, err)
	}
	return res, nil
}

func DefaultProvisioningISOPath(vmDir string) string {
	return filepath.Join(vmDir, "cache", env.ProvisioningISOFilename())
}

func removeExistingISO(outputISO string) error {
	st, err := os.Stat(outputISO)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if st.IsDir() {
		return fmt.Errorf("output ISO path is a directory: %s", outputISO)
	}
	return os.Remove(outputISO)
}

func MkisoArgv(staging, outputISO, volume string) ([]string, error) {
	if volume == "" {
		volume = env.ProvisioningISOVolumeLabel()
	}
	if runtime.GOOS == "darwin" {
		return []string{
			"hdiutil", "makehybrid",
			"-default-volume-name", volume,
			"-iso", "-joliet",
			"-o", outputISO,
			staging,
		}, nil
	}
	if path, err := LookPath("xorriso"); err == nil {
		return []string{
			path, "-as", "mkisofs",
			"-l", "-J", "-r",
			"-V", volume,
			"-o", outputISO,
			staging,
		}, nil
	}
	for _, cand := range []string{"mkisofs", "genisoimage"} {
		if path, err := LookPath(cand); err == nil {
			return []string{
				path, "-l", "-J", "-r",
				"-V", volume,
				"-o", outputISO,
				staging,
			}, nil
		}
	}
	return nil, fmt.Errorf("No ISO builder found (need macOS hdiutil, xorriso, or mkisofs/genisoimage).")
}

func RunMkiso(staging, outputISO string) error {
	if err := paths.MkdirAll(filepath.Dir(outputISO), 0o755); err != nil {
		return err
	}
	if err := removeExistingISO(outputISO); err != nil {
		return err
	}
	argv, err := MkisoArgv(staging, outputISO, env.ProvisioningISOVolumeLabel())
	if err != nil {
		return err
	}
	_, err = RunCommand(argv[0], argv[1:]...)
	return err
}
