package watchsetup

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/handoff"
)

func TestSnapshotAwaiting(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "disk.qcow2"), make([]byte, 1024), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "install-boot.log"), []byte("line1\nboot ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	act := Snapshot(Options{VMDir: dir, ProbeGuest: false})
	if act.Handoff != "awaiting" {
		t.Fatalf("%+v", act)
	}
	if act.LogTail != "boot ok" {
		t.Fatalf("%q", act.LogTail)
	}
	if act.FormatLine() == "" {
		t.Fatal("empty line")
	}
}

func TestWatchMaxIterations(t *testing.T) {
	dir := t.TempDir()
	res := Watch(Options{VMDir: dir, Interval: time.Millisecond, MaxIterations: 2, ProbeGuest: false})
	if !res.OK || res.Iterations != 2 {
		t.Fatalf("%+v", res)
	}
}

func TestSnapshotHandoffComplete(t *testing.T) {
	dir := t.TempDir()
	prog := handoff.HandoffProgressDir(dir)
	if err := os.MkdirAll(prog, 0o755); err != nil {
		t.Fatal(err)
	}
	path := handoff.GuestHandoffJSONLPath(dir)
	line := `{"schema":1,"event":"handoff-safe","setupPhase":"ready","hint":"ok","ts":"2026-01-01T00:00:00Z"}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	act := Snapshot(Options{VMDir: dir, ProbeGuest: false})
	if act.Handoff != "complete" {
		t.Fatalf("%+v", act)
	}
	if act.GuestPush == "" {
		t.Fatalf("expected guest-push: %+v", act)
	}
}

func TestSnapshotCompleteFromEjectMarker(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".fenpod-install-media-ejected"), []byte("reason=test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	act := Snapshot(Options{VMDir: dir, ProbeGuest: false})
	if act.Handoff != "complete" {
		t.Fatalf("%+v", act)
	}
}
