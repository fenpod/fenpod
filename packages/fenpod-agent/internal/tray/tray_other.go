//go:build !windows

package tray

import "errors"

// Options configure the tray.
type Options struct {
	StatusURL string
	UIURL     string
	LogsDir   string
	WatchPath string
}

// Run is only available on Windows.
func Run(Options) error { return errors.New("the tray is only available on Windows") }

// EnsureRunningInActiveSession is only available on Windows.
func EnsureRunningInActiveSession(agentExe, port string) (bool, error) { return false, nil }
