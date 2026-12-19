//go:build !windows

package proctree

import (
	"errors"
	"os"
)

// Kill ends pid. Off Windows (tests, cross-builds) there is no tree to walk.
func Kill(pid int) error {
	if pid <= 0 {
		return nil
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return nil
	}
	if err := proc.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	return nil
}
