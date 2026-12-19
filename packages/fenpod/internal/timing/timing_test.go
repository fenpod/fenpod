package timing

import (
	"strings"
	"testing"
	"time"
)

func TestRecorderAndFormat(t *testing.T) {
	now := time.Unix(1000, 0)
	r := StartAt(func() time.Time { return now })
	step := func(d time.Duration, name string) {
		now = now.Add(d)
		r.Mark(name)
	}
	step(5*time.Second, "Prepare install media")
	step(300*time.Millisecond, "Create VM")
	step(482*time.Second, "Windows Setup")
	step(3723*time.Second, "Install software")
	got := Format("Where the time went", r.Phases())
	want := strings.Join([]string{
		"Where the time went (total 1h10m10s):",
		"  Prepare install media  5s",
		"  Windows Setup          8m02s",
		"  Install software       1h02m03s",
	}, "\n")
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if n := len(r.Phases()); n != 4 {
		t.Fatalf("short phases stay in the data: got %d", n)
	}
}

func TestNilRecorderAndEmpty(t *testing.T) {
	var r *Recorder
	r.Mark("x")
	if r.Phases() != nil || Format("t", nil) != "" || Format("t", []Phase{{Name: "a", Seconds: 0.2}}) != "" {
		t.Fatal("nothing to report must print nothing")
	}
}
