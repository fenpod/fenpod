//go:build !windows

package consolesession

import "context"

// Available is false off Windows: there is no guest console to draw on.
func Available() bool { return false }

// Run reports that no console session exists.
func Run(context.Context, string, []string) (int, error) {
	return 1, ErrNoConsole
}
