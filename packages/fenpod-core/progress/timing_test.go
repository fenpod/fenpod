package progress

import (
	"testing"
	"time"
)

func TestSamplesKeepEveryRunUntilTheCap(t *testing.T) {
	var s Samples
	for i := 1; i <= 5; i++ {
		s.Add(time.Duration(i) * time.Second)
	}
	if len(s.MS) != 5 {
		t.Fatalf("len=%d, a real run was dropped", len(s.MS))
	}
	for i := 0; i < MaxTimingSamples; i++ {
		s.Add(time.Second)
	}
	if len(s.MS) != MaxTimingSamples {
		t.Fatalf("len=%d", len(s.MS))
	}
	s.Add(0)
	if len(s.MS) != MaxTimingSamples {
		t.Fatal("zero duration was stored")
	}
}

func TestMergeKeepsRunsOnce(t *testing.T) {
	at := time.Date(2026, 10, 18, 6, 0, 0, 0, time.UTC)
	var guest History
	guest.AddResult("package:git", 2*time.Minute, at, true)
	guest.AddResult("package:git", 30*time.Second, at.Add(time.Minute), false)
	var host History
	host.AddResult("package:vs", 40*time.Minute, at, true)
	host.Merge(guest)
	host.Merge(guest)
	git := host.Steps["package:git"]
	if len(git.MS) != 1 || len(git.FailedMS) != 1 {
		t.Fatalf("git success=%d failed=%d", len(git.MS), len(git.FailedMS))
	}
	if _, ok := host.Median("package:vs"); !ok {
		t.Fatal("host sample was lost")
	}
	med, ok := host.Median("package:git")
	if !ok || med != 2*time.Minute {
		t.Fatalf("median=%s ok=%v, failed run replaced the success", med, ok)
	}
}

func TestMedianIgnoresOutlier(t *testing.T) {
	var s Samples
	for _, d := range []time.Duration{10 * time.Minute, 11 * time.Minute, 9 * time.Minute, 80 * time.Minute} {
		s.Add(d)
	}
	med, ok := s.Median()
	if !ok || med != (10*time.Minute+11*time.Minute)/2 {
		t.Fatalf("median=%s", med)
	}
	avg, _ := s.Average()
	if avg < 20*time.Minute {
		t.Fatalf("mean=%s, expected the outlier to pull it", avg)
	}
}

func TestPackagePhasePercentReservesUnknown(t *testing.T) {
	var h History
	h.Add("package:git", 2*time.Minute)
	h.Add("package:vs", 10*time.Minute)
	pct, ok := PackagePhasePercent(h, []string{"package:git"}, "package:vs", 3*time.Minute, []string{"package:node"})
	if !ok {
		t.Fatal("expected a percent")
	}
	// git 2m done, vs 3m of 10m, node reserves the 6m mean of the known samples.
	// progressed 5m of 18m is 27%.
	if pct != 27 {
		t.Fatalf("pct=%d", pct)
	}
	over, ok := PackagePhasePercent(h, []string{"package:git"}, "package:vs", 30*time.Minute, nil)
	if !ok || over != 95 {
		t.Fatalf("overrun pct=%d ok=%v", over, ok)
	}
	if _, ok := PackagePhasePercent(History{}, nil, "package:vs", time.Minute, nil); ok {
		t.Fatal("no samples should not invent a percent")
	}
}

func TestPlanRemaining(t *testing.T) {
	var h History
	h.Add("package:vs", 10*time.Minute)
	h.Add("package:git", 2*time.Minute)
	rem, known := PlanRemaining(h, "package:vs", 3*time.Minute, []string{"package:git", "package:node"})
	if known != 2 {
		t.Fatalf("known=%d", known)
	}
	if rem != 9*time.Minute {
		t.Fatalf("rem=%s", rem)
	}
	over, known := PlanRemaining(h, "package:vs", 15*time.Minute, nil)
	if known != 1 || over != 0 {
		t.Fatalf("overrun rem=%s known=%d", over, known)
	}
	none, known := PlanRemaining(History{}, "package:vs", time.Minute, []string{"package:git"})
	if known != 0 || none != 0 {
		t.Fatalf("empty rem=%s known=%d", none, known)
	}
}
