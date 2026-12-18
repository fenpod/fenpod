package legacymigrate

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestRunMovesOnce(t *testing.T) {
	home := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(home, ".winbox", "cache"), 0o755))
	must(t, os.MkdirAll(filepath.Join(home, ".config", "winbox"), 0o755))
	must(t, os.WriteFile(filepath.Join(home, ".config", "winbox", "license.json"), []byte("{}"), 0o600))
	var out bytes.Buffer
	Run(home, "", &out)
	if !exists(filepath.Join(home, ".fenpod", "cache")) || exists(filepath.Join(home, ".winbox")) {
		t.Fatal("~/.winbox not moved")
	}
	if !exists(filepath.Join(home, ".config", "fenpod", "license.json")) {
		t.Fatal("~/.config/winbox not moved")
	}
	if n := strings.Count(out.String(), "\n"); n != 2 {
		t.Fatalf("want 2 lines, got %q", out.String())
	}
	out.Reset()
	Run(home, "", &out)
	if out.Len() != 0 {
		t.Fatalf("second run printed %q", out.String())
	}
}

func TestRunNeverOverwrites(t *testing.T) {
	home := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(home, ".winbox"), 0o755))
	must(t, os.MkdirAll(filepath.Join(home, ".fenpod"), 0o755))
	var out bytes.Buffer
	Run(home, "", &out)
	if !exists(filepath.Join(home, ".winbox")) || out.Len() != 0 {
		t.Fatal("existing ~/.fenpod must win and ~/.winbox stay")
	}
}

func TestRunSkipsWhileVMRuns(t *testing.T) {
	home := t.TempDir()
	vm := filepath.Join(home, ".winbox", "qemu", "vm1")
	must(t, os.MkdirAll(vm, 0o755))
	must(t, os.WriteFile(filepath.Join(vm, "qemu.pid"), []byte(itoa(os.Getpid())), 0o644))
	var out bytes.Buffer
	Run(home, "", &out)
	if !exists(filepath.Join(home, ".winbox")) || !strings.Contains(out.String(), "running") {
		t.Fatalf("must not move while running: %q", out.String())
	}
}

func itoa(i int) string { return strconv.Itoa(i) }

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
