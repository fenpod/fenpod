package catalog

import (
	"fmt"
	"strings"
	"unicode"
)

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
		"Windows sets it up shortly after the first sign-in; apply again in a few minutes", pkg, user, exe)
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
