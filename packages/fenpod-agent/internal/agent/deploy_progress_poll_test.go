package agent

import (
	"testing"
	"time"
)

func TestDeployProgressShouldClear(t *testing.T) {
	now := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)

	if deployProgressShouldClear(time.Time{}, now, true, false) {
		t.Fatal("zero failSince must not clear")
	}
	if deployProgressShouldClear(now.Add(-time.Hour), now, false, false) {
		t.Fatal("never-seen must not clear")
	}

	// In-progress: short outages keep the overlay.
	if deployProgressShouldClear(now.Add(-14*time.Second), now, true, false) {
		t.Fatal("14s in-progress outage must keep overlay")
	}
	if deployProgressShouldClear(now.Add(-44*time.Second), now, true, false) {
		t.Fatal("44s < 45s in-progress grace")
	}
	if !deployProgressShouldClear(now.Add(-45*time.Second), now, true, false) {
		t.Fatal("45s in-progress outage must clear stale overlay")
	}

	// Terminal: clear quickly once host is gone.
	if deployProgressShouldClear(now.Add(-3*time.Second), now, true, true) {
		t.Fatal("3s < 4s terminal grace")
	}
	if !deployProgressShouldClear(now.Add(-4*time.Second), now, true, true) {
		t.Fatal("4s terminal outage must clear complete overlay")
	}
}

func TestDeployProgressPollIntervalMatchesHost(t *testing.T) {
	if deployProgressPollInterval != 2*time.Second {
		t.Fatalf("poll=%s want 2s (host GuestPollInterval)", deployProgressPollInterval)
	}
	if deployProgressStaleTerminal >= deployProgressStaleInProgress {
		t.Fatal("terminal grace must be shorter than in-progress grace")
	}
}
