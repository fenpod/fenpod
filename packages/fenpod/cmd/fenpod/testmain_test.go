package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestMain gives the CLI binaries built by these tests an empty HOME, so the
// one-time legacy directory migration never sees the developer's real home.
// Go's caches are pinned first so builds keep using them.
func TestMain(m *testing.M) {
	for _, k := range []string{"GOCACHE", "GOMODCACHE", "GOPATH"} {
		if os.Getenv(k) == "" {
			if out, err := exec.Command("go", "env", k).Output(); err == nil {
				_ = os.Setenv(k, strings.TrimSpace(string(out)))
			}
		}
	}
	home, err := os.MkdirTemp("", "fenpod-cli-home-")
	if err == nil {
		_ = os.Setenv("HOME", home)
		_ = os.Unsetenv("XDG_CONFIG_HOME")
	}
	code := m.Run()
	if err == nil {
		_ = os.RemoveAll(home)
	}
	os.Exit(code)
}
