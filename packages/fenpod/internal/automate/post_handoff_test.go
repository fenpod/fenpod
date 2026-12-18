package automate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
)

func TestWarnPostHandoffBootstrap(t *testing.T) {
	dir := t.TempDir()
	var logs []string
	warnPostHandoffBootstrap(dir, func(format string, args ...any) {
		logs = append(logs, format)
	}, nil)
	if len(logs) != 0 {
		t.Fatal("no handoff yet")
	}

	if err := os.WriteFile(qemu.InstallMediaEjectedMarkerPath(dir), []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-10 * time.Minute)
	if err := os.Chtimes(qemu.InstallMediaEjectedMarkerPath(dir), old, old); err != nil {
		t.Fatal(err)
	}
	var shot string
	warnPostHandoffBootstrap(dir, func(format string, args ...any) {
		logs = append(logs, format)
	}, func(vmDir, label string, logFn func(string, ...any)) {
		shot = label
	})
	if len(logs) != 1 || !strings.Contains(logs[0], "post-handoff") {
		t.Fatalf("%v", logs)
	}
	if shot != "post-handoff-1" {
		t.Fatalf("shot=%q", shot)
	}
	if _, err := os.Stat(filepath.Join(dir, postHandoffAttemptsMarker)); err != nil {
		t.Fatal(err)
	}

	logs = nil
	warnPostHandoffBootstrap(dir, func(format string, args ...any) {
		logs = append(logs, format)
	}, nil)
	if len(logs) != 0 {
		t.Fatalf("cooldown should suppress: %v", logs)
	}
}
