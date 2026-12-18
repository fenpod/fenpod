package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/automate"
	"github.com/fenpod/fenpod/packages/fenpod/internal/observability"
)

func TestRenderStepsPlain(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	got := RenderSteps("automate", []automate.Step{
		{ID: "create-vm", Label: "Create VM", Status: automate.StepOK, Message: "already running"},
		{ID: "wait-guest", Label: "Wait guest", Status: automate.StepFailed, Message: "not ready"},
	})
	if strings.Contains(got, "\x1b[") {
		t.Fatalf("ANSI leaked under NO_COLOR: %q", got)
	}
	if !strings.Contains(got, "[ok]") || !strings.Contains(got, "[FAIL]") {
		t.Fatalf("%s", got)
	}
}

func TestRenderFailureIncludesUI(t *testing.T) {
	got := RenderFailure(observability.FailureReport{
		Headline:             "2 guest install(s) failed",
		Errors:               []string{"git: winget missing"},
		IncludeGuestLogHints: true,
	})
	if !strings.Contains(got, "/ui/login") || !strings.Contains(got, "git: winget missing") {
		t.Fatalf("%s", got)
	}
}

func TestDashboardQuit(t *testing.T) {
	m := Dashboard{Title: "automate", Steps: []automate.Step{{ID: "prerequisites", Status: automate.StepOK}}}
	d := m.Update(KeyMsg{Rune: 'q'})
	if !d.Quitting {
		t.Fatalf("%+v", d)
	}
	view := d.View()
	if !strings.Contains(view, "prerequisites") {
		t.Fatalf("%s", view)
	}
}

func TestTailProgressJSONL(t *testing.T) {
	p := filepath.Join(t.TempDir(), "guest-to-host.jsonl")
	body := `{"schema":1,"seq":1,"run_id":"r1","status":"running","package_id":"git","message":"start"}
{"schema":1,"seq":2,"run_id":"r1","status":"ok","package_id":"git","message":"done"}
`
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	evs, err := TailProgressJSONL(p, 10)
	if err != nil || len(evs) != 2 {
		t.Fatalf("%v %v", evs, err)
	}
	got := RenderProgressTail(evs)
	if !strings.Contains(got, "ok  git") {
		t.Fatalf("%s", got)
	}
}
