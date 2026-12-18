package taskhistory

import (
	"strings"
	"testing"
	"time"
)

func TestLookupReturnsLatest(t *testing.T) {
	wd := t.TempDir()
	Record(wd, "fenpod.catalog-plan", "job-3", "running", 0, "")
	Record(wd, "fenpod.catalog-plan", "job-3", "failed", 1, "boom")
	got, ok := Lookup(wd, "job-3")
	if !ok || got.Status != "failed" || got.Error != "boom" {
		t.Fatalf("lookup=%+v ok=%v", got, ok)
	}
}

func TestLookupMissing(t *testing.T) {
	_, ok := Lookup(t.TempDir(), "job-99")
	if ok {
		t.Fatal("expected miss")
	}
}

func TestPersistFullJobRoundTrip(t *testing.T) {
	wd := t.TempDir()
	started := time.Date(2026, 6, 13, 10, 0, 0, 0, time.UTC)
	finished := started.Add(2 * time.Minute)
	Persist(wd, Snapshot{
		JobID: "job-7", TaskType: "fenpod.catalog-plan",
		Command: []string{"task:fenpod.catalog-plan"}, Status: "failed",
		ExitCode: 1, Error: "winget failed", StartedAt: started, FinishedAt: finished,
		Stdout: "step ok\n", Stderr: "stderr line",
	})
	got, ok := Lookup(wd, "job-7")
	if !ok {
		t.Fatal("expected hit")
	}
	if got.Status != "failed" || got.ExitCode != 1 || got.Stdout != "step ok\n" {
		t.Fatalf("lookup=%+v", got)
	}
	if got.StartedAt == "" || got.FinishedAt == "" {
		t.Fatalf("timestamps missing: %+v", got)
	}
}

func TestRecentUniqueDedupes(t *testing.T) {
	wd := t.TempDir()
	Record(wd, "fenpod.echo", "job-1", "running", 0, "")
	Record(wd, "fenpod.echo", "job-1", "complete", 0, "")
	Record(wd, "fenpod.echo", "job-2", "failed", 2, "nope")
	rows, err := RecentUnique(wd, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows=%d", len(rows))
	}
	if rows[0].JobID != "job-2" || rows[1].JobID != "job-1" || rows[1].Status != "complete" {
		t.Fatalf("rows=%+v", rows)
	}
}

func TestMaxJobSeq(t *testing.T) {
	wd := t.TempDir()
	Record(wd, "a", "job-12", "complete", 0, "")
	Record(wd, "b", "job-3", "complete", 0, "")
	if got := MaxJobSeq(wd); got != 12 {
		t.Fatalf("seq=%d", got)
	}
}

func TestEntryCommandPrefersCommandSlice(t *testing.T) {
	cmd := EntryCommand(Entry{Command: []string{"sh", "-c", "echo hi"}})
	if !strings.Contains(cmd, "echo hi") {
		t.Fatalf("cmd=%q", cmd)
	}
}

func TestPersistCapsLargeStreams(t *testing.T) {
	wd := t.TempDir()
	big := strings.Repeat("x", maxPersistStreamBytes+100)
	Persist(wd, Snapshot{JobID: "job-9", Status: "complete", Stdout: big})
	got, ok := Lookup(wd, "job-9")
	if !ok || len(got.Stdout) <= maxPersistStreamBytes {
		t.Fatalf("expected truncation, len=%d", len(got.Stdout))
	}
	if !strings.Contains(got.Stdout, "truncated") {
		t.Fatalf("stdout=%q", got.Stdout[:80])
	}
}

func TestIsInFlightStatus(t *testing.T) {
	for _, st := range []string{"running", "queued", "Running", " QUEUED "} {
		if !IsInFlightStatus(st) {
			t.Fatalf("expected in-flight for %q", st)
		}
	}
	for _, st := range []string{"complete", "failed", "cancelled", ""} {
		if IsInFlightStatus(st) {
			t.Fatalf("expected terminal for %q", st)
		}
	}
}

func TestCloseStaleRunning(t *testing.T) {
	wd := t.TempDir()
	Record(wd, "fenpod.guest-script", "job-186", "running", -1, "")
	if n := CloseStaleRunning(wd); n != 1 {
		t.Fatalf("closed=%d want 1", n)
	}
	got, ok := Lookup(wd, "job-186")
	if !ok {
		t.Fatal("expected hit")
	}
	if got.Status != "failed" || got.ExitCode != -1 || got.Error != StaleInFlightError {
		t.Fatalf("lookup=%+v", got)
	}
	if n := CloseStaleRunning(wd); n != 0 {
		t.Fatalf("second close=%d want 0", n)
	}
}
