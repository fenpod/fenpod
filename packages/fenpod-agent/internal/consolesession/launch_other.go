//go:build !windows

package consolesession

import "context"

// Available is false off Windows: there is no guest console to draw on.
func Available() bool { return false }

// Run reports that no console session exists.
func Run(context.Context, string, []string) (int, error) {
	return 1, ErrNoConsole
}

// CurrentUser reports that nobody is signed in: there is no console off Windows.
func CurrentUser() (User, error) { return User{}, ErrNoConsole }

// RunAsUser reports that no console session exists.
func RunAsUser(context.Context, string, []string, string) (int, error) {
	return 1, ErrNoConsole
}

// AsUser reports that no console session exists.
func AsUser(func() error) error { return ErrNoConsole }
