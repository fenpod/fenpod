package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/consolesession"
)

// perUserWaitBudget is how long a per-user install waits for the console user
// and for that user's winget. After a reboot the agent answers before autologon
// has signed the user in, and App Installer can take a while to register.
const perUserWaitBudget = 3 * time.Minute

// perUserWaitDeps are the probes of waitPerUserWinget (swapped in tests).
type perUserWaitDeps struct {
	currentUser func() (consolesession.User, error)
	aliasExists func(path string) bool
	sleep       func(context.Context, time.Duration) error
	now         func() time.Time
	budget      time.Duration
	interval    time.Duration
	// noConsole, when set, remembers a recent "nobody signed in" failure so the
	// next per-user packages of the same plan check once instead of waiting again.
	noConsole *noConsoleMemo
}

// noConsoleMemoWindow is how long a "nobody signed in" failure skips later waits.
const noConsoleMemoWindow = 10 * time.Minute

// noConsoleMemo holds the time of the last "nobody signed in" failure.
type noConsoleMemo struct {
	mu     sync.Mutex
	failed time.Time
}

// perUserNoConsole is shared by the per-user installs of the running agent.
var perUserNoConsole = &noConsoleMemo{}

func (m *noConsoleMemo) recent(now time.Time) bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return !m.failed.IsZero() && now.Sub(m.failed) < noConsoleMemoWindow
}

func (m *noConsoleMemo) set(t time.Time) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.failed = t
	m.mu.Unlock()
}

// waitPerUserWinget waits until a user is signed in at the console and that
// user's winget alias exists. It returns the user and the winget path, or the
// error to report once the budget is spent.
func waitPerUserWinget(ctx context.Context, pkg string, d perUserWaitDeps) (consolesession.User, string, error) {
	budget := d.budget
	if d.noConsole.recent(d.now()) {
		budget = 0 // nobody signed in a moment ago: check once, do not wait again
	}
	deadline := d.now().Add(budget)
	for {
		user, err := d.currentUser()
		exe := ""
		if err == nil {
			exe = userWingetPath(user.ProfileDir)
			d.noConsole.set(time.Time{})
			if d.aliasExists(exe) {
				return user, exe, nil
			}
		} else if !errors.Is(err, consolesession.ErrNoConsole) {
			return user, "", fmt.Errorf("%s only has a per-user installer, and the signed-in user could not be determined: %w", pkg, err)
		}
		if !d.now().Before(deadline) {
			if err != nil {
				d.noConsole.set(d.now())
				return user, "", errors.New(perUserNoConsoleMessage(pkg))
			}
			return user, "", errors.New(perUserNoWingetMessage(pkg, user.Name, exe))
		}
		if serr := d.sleep(ctx, d.interval); serr != nil {
			return user, "", serr
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// perUserLogLines is how many lines of the user's winget output go to the install log.
const perUserLogLines = 25

// userWingetPath is the winget command of one user. Windows registers App Installer
// per user and exposes it under the profile; the service account's copy cannot be
// started by another account.
func userWingetPath(profileDir string) string {
	return strings.TrimRight(profileDir, `\/`) + `\AppData\Local\Microsoft\WindowsApps\winget.exe`
}

func perUserNoConsoleMessage(pkg string) string {
	return fmt.Sprintf("%s only has a per-user installer, and nobody is signed in to the guest desktop. "+
		"Sign in to Windows (Fenpod VMs sign in automatically after setup), then apply again", pkg)
}

func perUserNoWingetMessage(pkg, user, exe string) string {
	return fmt.Sprintf("%s only has a per-user installer, and winget is not available to the signed-in user %s yet (%s is missing). "+
		"Windows sets it up at sign-in: when App Installer was just installed, sign out and back in (or restart the VM), then apply again", pkg, user, exe)
}

// safeFileToken keeps letters, digits, dot, dash and underscore of a package id.
func safeFileToken(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "package"
	}
	return b.String()
}

// wingetOutputLines returns the last max meaningful lines of winget output written
// to a file: progress bars, spinners and blank lines are dropped, repeated lines
// collapsed.
func wingetOutputLines(raw string, max int) []string {
	raw = strings.TrimPrefix(raw, "\ufeff")
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	var lines []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Map(func(r rune) rune {
			if r == '\t' {
				return ' '
			}
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, line))
		if line == "" || isWingetProgressNoise(line) {
			continue
		}
		if n := len(lines); n > 0 && lines[n-1] == line {
			continue
		}
		lines = append(lines, line)
	}
	if max > 0 && len(lines) > max {
		lines = lines[len(lines)-max:]
	}
	return lines
}

// isWingetProgressNoise reports spinner frames and progress bars.
func isWingetProgressNoise(line string) bool {
	if strings.ContainsAny(line, "\u2588\u2592\u2591") {
		return true
	}
	return strings.Trim(line, `-\|/ `) == ""
}
