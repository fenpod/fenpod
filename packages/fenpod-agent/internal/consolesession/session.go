// Package consolesession starts a process on the interactive console desktop
// while keeping the service's SYSTEM token. The caller still waits on the
// process and judges its exit code.
package consolesession

import (
	"errors"
	"fmt"
	"strings"
)

// ErrNoConsole means nobody is logged on at the console (session 0 or no session).
var ErrNoConsole = errors.New("no interactive console session")

// ErrLaunch means the console process could not be created. Callers fall back
// to a session-0 launch.
var ErrLaunch = errors.New("console launch failed")

// User is the account signed in at the console.
type User struct {
	Name       string // account name, without the domain
	Domain     string
	ProfileDir string // for example C:\Users\dev
}

func formatExit(code uint32) string {
	return fmt.Sprintf("exit status %d (0x%08X)", code, code)
}

func commandLine(exe string, args []string) string {
	parts := make([]string, 0, 1+len(args))
	parts = append(parts, quoteArg(exe))
	for _, arg := range args {
		parts = append(parts, quoteArg(arg))
	}
	return strings.Join(parts, " ")
}

func quoteArg(s string) string {
	if s == "" || strings.ContainsAny(s, " \t\"") {
		return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return s
}
