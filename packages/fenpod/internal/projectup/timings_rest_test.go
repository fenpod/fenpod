package projectup

import (
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/timing"
)

func TestWithUntimedRestMakesThePhasesAddUpToTheWholeRun(t *testing.T) {
	phases := []timing.Phase{{Name: "Wait for Windows to be ready", Seconds: 25}, {Name: "Install software", Seconds: 22}}

	got := withUntimedRest(phases, 53500*time.Millisecond)
	if len(got) != 3 || got[2].Name != "Everything else" || got[2].Seconds != 6.5 {
		t.Fatalf("got %+v", got)
	}
	if timing.Total(got) != 53500*time.Millisecond {
		t.Fatalf("total %s", timing.Total(got))
	}

	// Under a second is not worth a line, and a run without phases stays empty.
	if got := withUntimedRest(phases, 47900*time.Millisecond); len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if got := withUntimedRest(nil, time.Minute); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}
