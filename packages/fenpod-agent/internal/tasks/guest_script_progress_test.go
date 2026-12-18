package tasks

import (
	"bytes"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/observability"
)

func TestLineTeeSplitsLinesAcrossWrites(t *testing.T) {
	var out bytes.Buffer
	var lines []string
	tee := &lineTee{w: &out, onLine: func(l string) { lines = append(lines, l) }}
	for _, chunk := range []string{"first li", "ne\r\nsecond\nthi", "rd (no newline yet)"} {
		if _, err := tee.Write([]byte(chunk)); err != nil {
			t.Fatal(err)
		}
	}
	if len(lines) != 2 || lines[0] != "first line" || lines[1] != "second" {
		t.Fatalf("lines = %q", lines)
	}
	if got := out.String(); got != "first line\r\nsecond\nthird (no newline yet)" {
		t.Fatalf("output must pass through untouched, got %q", got)
	}
}

func TestGuestScriptProgressSetsActivityStep(t *testing.T) {
	end := observability.Default().BeginTask("fenpod.guest-script")
	defer end()
	onLine := guestScriptProgress(nil, nil)

	onLine("ordinary output")
	if step := observability.Default().Current().Step; step != "" {
		t.Fatalf("ordinary output must not set a step, got %q", step)
	}
	onLine(`::progress percent=40 message="Copy WebApp publish tree to IIS"`)
	if step := observability.Default().Current().Step; step != "Copy WebApp publish tree to IIS" {
		t.Fatalf("step = %q", step)
	}
	end()
	if observability.Default().Current().Step != "" {
		t.Fatal("step must not outlive the activity")
	}
}
