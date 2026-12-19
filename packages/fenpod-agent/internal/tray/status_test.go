package tray

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func status(t *testing.T, raw string) Status {
	t.Helper()
	var st Status
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		t.Fatal(err)
	}
	return st
}

const idleJSON = `{"version":"0.1.0","build":"0.1.0 (abc @ now)","setupPhase":"ready","ready":true,"uptimeSeconds":3725,
 "quiescence":{"windowsSetupComplete":true,"quiet":true,"quietForSeconds":90},"hostBase":"http://10.0.2.2:18765"}`

const busyJSON = `{"version":"0.1.0","setupPhase":"ready","ready":true,"uptimeSeconds":40,
 "quiescence":{"windowsSetupComplete":true,"quiet":false,"busy":["windows servicing (TiWorker) (tiworker.exe)","cpu busy 80%"]},
 "activity":{"activity":{"active":true,"summary":"fenpod.toolchain-install visual-studio","detail":"step 8/30","waitingOn":"vs_setup.exe --quiet"}}}`

const deployJSON = `{"version":"0.1.0","setupPhase":"ready","ready":true,"uptimeSeconds":40,
 "quiescence":{"windowsSetupComplete":true,"quiet":false,"busy":["cpu"]},
 "activity":{"activity":{"active":true,"summary":"task:fenpod.catalog-plan","detail":"enable-iis",
  "waitingOn":"reboot","progress":{"overallPercent":42,"taskPercent":67,"phase":"guest-packages",
  "phaseIndex":4,"phaseCount":6,"taskLabel":"enable-iis","taskStatus":"waiting",
  "message":"waiting for reboot","operation":"from-scratch"}}}}`

func TestSummarizeDeployComplete(t *testing.T) {
	raw := `{"version":"0.1.0","setupPhase":"ready","ready":true,"uptimeSeconds":40,
 "quiescence":{"windowsSetupComplete":true,"quiet":true},
 "activity":{"activity":{"active":true,"kind":"deploy","summary":"verify",
  "progress":{"overallPercent":100,"taskPercent":100,"phase":"verify",
  "phaseIndex":2,"phaseCount":3,"taskLabel":"verify","taskStatus":"ok",
  "message":"project up complete","operation":"apply-guest","etaSeconds":999}}}}`
	v := Summarize(status(t, raw), nil)
	if v.Level != LevelIdle {
		t.Fatalf("level=%v want idle", v.Level)
	}
	if !v.DeploySucceeded {
		t.Fatal("DeploySucceeded should be set on terminal ok")
	}
	if !strings.Contains(v.Headline, "project up complete") {
		t.Fatalf("headline=%q", v.Headline)
	}
	if v.Progress.Present {
		t.Fatalf("complete deploy should not keep busy progress bars: %+v", v.Progress)
	}
	joined := strings.Join(v.Details, "\n")
	if strings.Contains(joined, "deploy about") {
		t.Fatalf("ETA should be omitted when taskStatus=ok:\n%s", joined)
	}
}

func TestSummarizeDeployFailed(t *testing.T) {
	raw := `{"version":"0.1.0","setupPhase":"ready","ready":true,"uptimeSeconds":40,
 "quiescence":{"windowsSetupComplete":true},
 "activity":{"activity":{"active":true,"kind":"deploy","summary":"guest-packages",
  "progress":{"overallPercent":72,"taskPercent":10,"phase":"guest-packages",
  "phaseIndex":1,"phaseCount":3,"taskLabel":"demoapp-build","taskStatus":"error",
  "message":"MSBuild failed for WebApp","operation":"apply-guest"}}}}`
	v := Summarize(status(t, raw), nil)
	if v.Level != LevelWarn {
		t.Fatalf("level=%v want warn", v.Level)
	}
	if !strings.Contains(v.Headline, "MSBuild failed") {
		t.Fatalf("headline=%q", v.Headline)
	}
	if v.Progress.Present {
		t.Fatalf("failed deploy should not keep busy bars: %+v", v.Progress)
	}
}

func TestSummarizeDeployProgress(t *testing.T) {
	v := Summarize(status(t, deployJSON), nil)
	if v.Level != LevelBusy {
		t.Fatalf("level=%v", v.Level)
	}
	if !strings.Contains(v.Headline, "42%") || !strings.Contains(v.Headline, "67%") {
		t.Fatalf("headline=%q", v.Headline)
	}
	if !strings.Contains(v.Headline, "enable-iis") {
		t.Fatalf("headline missing task label: %q", v.Headline)
	}
	if !v.Progress.Present || v.Progress.OverallPct != 42 || v.Progress.TaskPct != 67 {
		t.Fatalf("progress: %+v", v.Progress)
	}
	if v.Progress.Phase != "project scripts" || v.Progress.PhaseIndex != 4 || v.Progress.PhaseCount != 6 {
		t.Fatalf("phase: %+v", v.Progress)
	}
	if !v.Progress.Waiting || !strings.Contains(v.Progress.TaskHint, "Waiting: reboot") {
		t.Fatalf("waiting hint: %+v", v.Progress)
	}
	joined := strings.Join(v.Details, "\n")
	if strings.Contains(joined, "[####") || strings.Contains(joined, "Overall [") {
		t.Fatalf("ASCII bars still in details:\n%s", joined)
	}
	if IconForView(v) != IconWaiting {
		t.Fatalf("icon=%v", IconForView(v))
	}
}

func TestSummarizeLogTail(t *testing.T) {
	raw := `{"version":"0.1.0","setupPhase":"ready","ready":true,"uptimeSeconds":40,
 "quiescence":{"windowsSetupComplete":true},
 "activity":{"activity":{"active":true,"summary":"fenpod.toolchain-install visual-studio","detail":"step 8/30",
  "waitingOn":"vs_setup.exe --passive","logTail":"Installing Microsoft.VisualStudio.Workload.ManagedDesktop"}}}`
	v := Summarize(status(t, raw), nil)
	if v.LogTail != "Installing Microsoft.VisualStudio.Workload.ManagedDesktop" {
		t.Fatalf("logTail=%q", v.LogTail)
	}
	joined := strings.Join(v.Details, "\n")
	if strings.Contains(joined, "Log: Installing") {
		t.Fatalf("log should not duplicate into details:\n%s", joined)
	}
	if !strings.Contains(joined, "Waiting on: vs_setup.exe --passive") {
		t.Fatalf("waiting line lost:\n%s", joined)
	}
	shown := capDetails(v.Details)
	if len(shown) > panelDetailLines {
		t.Fatalf("capped %d", len(shown))
	}
}

func TestPanelPinsWhileBusy(t *testing.T) {
	var p Panel
	var show bool
	p, show = p.Step(LevelBusy, "vs")
	if !show || !p.Shown {
		t.Fatalf("pin: %+v show=%v", p, show)
	}
	p, show = p.Step(LevelBusy, "vs")
	if !show {
		t.Fatal("panel closed on the next poll")
	}
	p = p.Toggle(LevelBusy, "vs")
	if p.Shown || p.DismissedTask != "vs" {
		t.Fatalf("dismiss: %+v", p)
	}
	p, show = p.Step(LevelBusy, "vs")
	if show || p.Shown {
		t.Fatal("dismissed task reopened")
	}
	p, show = p.Step(LevelBusy, "git")
	if !show || p.DismissedTask != "" {
		t.Fatalf("new task: %+v show=%v", p, show)
	}
	p, show = p.Step(LevelIdle, "")
	if show || p.Shown || p.UserOpened {
		t.Fatalf("idle after auto-pin: %+v show=%v", p, show)
	}
}

func TestPanelKeepsUserOpenedIdle(t *testing.T) {
	var p Panel
	p = p.Toggle(LevelIdle, "")
	if !p.Shown || !p.UserOpened {
		t.Fatalf("open: %+v", p)
	}
	p, show := p.Step(LevelIdle, "")
	if !show {
		t.Fatal("user-opened panel closed while idle")
	}
	p, show = p.Step(LevelBusy, "vs")
	if !show {
		t.Fatal("busy hid a user-opened panel")
	}
	p, show = p.Step(LevelIdle, "")
	if !show || !p.UserOpened {
		t.Fatalf("after task: %+v show=%v", p, show)
	}
	p = p.Toggle(LevelIdle, "")
	if p.Shown || p.UserOpened {
		t.Fatalf("dismiss idle: %+v", p)
	}
	p, show = p.Step(LevelIdle, "")
	if show {
		t.Fatal("dismissed idle panel reopened")
	}
}

func TestTimingLine(t *testing.T) {
	raw := `{"activity":{"activity":{"active":true,"summary":"vs","elapsedSec":90,"remainingSec":600,"remainingKnown":true}}}`
	joined := strings.Join(Summarize(status(t, raw), nil).Details, "\n")
	if !strings.Contains(joined, "Elapsed 1m 30s") || !strings.Contains(joined, "plan about 10m 00s left") {
		t.Fatalf("timing line missing:\n%s", joined)
	}
}

func TestSummarizeIdleBusyOffline(t *testing.T) {
	idle := Summarize(status(t, idleJSON), nil)
	if idle.Level != LevelIdle || idle.Headline != "Fenpod agent: ready" || idle.Task != "" {
		t.Fatalf("idle view: %+v", idle)
	}
	joined := strings.Join(idle.Details, "\n")
	for _, want := range []string{"up 1h 02m", "No task running", "Windows is idle (for 1m 30s)", "Host: http://10.0.2.2:18765"} {
		if !strings.Contains(joined, want) {
			t.Errorf("idle details missing %q:\n%s", want, joined)
		}
	}

	busy := Summarize(status(t, busyJSON), nil)
	if busy.Level != LevelBusy || busy.Task != "fenpod.toolchain-install visual-studio - step 8/30" {
		t.Fatalf("busy view: %+v", busy)
	}
	joined = strings.Join(busy.Details, "\n")
	for _, want := range []string{"Running: toolchain install visual-studio - step 8/30", "Waiting on: vs_setup.exe --quiet", "Windows is busy: windows servicing"} {
		if !strings.Contains(joined, want) {
			t.Errorf("busy details missing %q:\n%s", want, joined)
		}
	}

	off := Summarize(Status{}, errors.New("connection refused"))
	if off.Level != LevelOffline || !strings.Contains(off.Headline, "not responding") {
		t.Fatalf("offline view: %+v", off)
	}
}

func TestSummarizeWarnStates(t *testing.T) {
	reboot := Summarize(status(t, `{"ready":true,"rebootPending":true,"quiescence":{"windowsSetupComplete":true}}`), nil)
	if reboot.Level != LevelWarn || !strings.Contains(reboot.Headline, "reboot pending") {
		t.Fatalf("reboot view: %+v", reboot)
	}
	if len(reboot.Warns) != 1 || reboot.Warns[0] != "Reboot pending" {
		t.Fatalf("reboot warns: %v", reboot.Warns)
	}
	setup := Summarize(status(t, `{"ready":false,"setupPhase":"installing","quiescence":{}}`), nil)
	if setup.Level != LevelWarn || !strings.Contains(setup.Headline, "setup in progress (installing)") {
		t.Fatalf("setup view: %+v", setup)
	}
	if len(setup.Warns) != 1 || setup.Warns[0] != "Setup incomplete" {
		t.Fatalf("setup warns: %v", setup.Warns)
	}
}

func TestTrackerNotifications(t *testing.T) {
	idle := Summarize(status(t, idleJSON), nil)
	busy := Summarize(status(t, busyJSON), nil)
	off := Summarize(Status{}, errors.New("refused"))
	t0 := time.Unix(1000, 0)
	at := func(sec int) time.Time { return t0.Add(time.Duration(sec) * time.Second) }

	var tr Tracker
	if notes := tr.Update(busy, at(0)); notes != nil {
		t.Fatalf("first sample must not notify: %+v", notes)
	}
	// A task already running at logon is announced once it has been seen long enough.
	if notes := tr.Update(busy, at(2)); len(notes) != 0 {
		t.Fatalf("too early: %+v", notes)
	}
	started := tr.Update(busy, at(6))
	if len(started) != 1 || started[0].Title != "Started" || started[0].Body != taskWords(busy.Task) {
		t.Fatalf("start: %+v", started)
	}
	if notes := tr.Update(busy, at(8)); len(notes) != 0 {
		t.Fatalf("announce once: %+v", notes)
	}
	finished := tr.Update(idle, at(10))
	if len(finished) != 1 || finished[0].Title != "Finished" || finished[0].Body != taskWords(busy.Task) {
		t.Fatalf("finish: %+v", finished)
	}
	if notes := tr.Update(idle, at(12)); len(notes) != 0 {
		t.Fatalf("no change must not notify: %+v", notes)
	}

	// Short tasks come and go silently.
	quick := busy
	quick.Task = "fenpod.probe-plan"
	if notes := append(tr.Update(quick, at(14)), tr.Update(idle, at(16))...); len(notes) != 0 {
		t.Fatalf("short task must stay silent: %+v", notes)
	}

	// One long task replaced by another: both ends are reported, the new one after its delay.
	tr.Update(busy, at(20))
	tr.Update(busy, at(26))
	other := busy
	other.Task = "dotnet.publish"
	swapped := tr.Update(other, at(28))
	if len(swapped) != 1 || swapped[0].Title != "Finished" {
		t.Fatalf("swap: %+v", swapped)
	}
	if notes := tr.Update(other, at(34)); len(notes) != 1 || notes[0].Body != "dotnet.publish" {
		t.Fatalf("second start: %+v", notes)
	}

	// Brief offline blips (common while MSI/winget peg the CPU) stay silent.
	if notes := tr.Update(off, at(36)); len(notes) != 0 {
		t.Fatalf("single offline poll must stay silent: %+v", notes)
	}
	if notes := tr.Update(off, at(38)); len(notes) != 0 {
		t.Fatalf("second offline poll must stay silent: %+v", notes)
	}
	if notes := tr.Update(off, at(40)); len(notes) != 1 || notes[0].Level != LevelOffline {
		t.Fatalf("sustained offline: %+v", notes)
	}
	if notes := tr.Update(other, at(42)); len(notes) != 1 || !strings.Contains(notes[0].Title, "back") {
		t.Fatalf("coming back: %+v", notes)
	}
	if tr.Last().Task != "dotnet.publish" {
		t.Fatalf("last view: %+v", tr.Last())
	}
}

func TestTrackerIgnoresTransientOffline(t *testing.T) {
	idle := Summarize(status(t, idleJSON), nil)
	off := Summarize(Status{}, errors.New("timeout"))
	t0 := time.Unix(2000, 0)
	var tr Tracker
	tr.Update(idle, t0)
	if notes := tr.Update(off, t0.Add(time.Second)); len(notes) != 0 {
		t.Fatalf("transient offline: %+v", notes)
	}
	if notes := tr.Update(idle, t0.Add(2*time.Second)); len(notes) != 0 {
		t.Fatalf("recovery without announced offline: %+v", notes)
	}
}

func TestCurrentTaskDropsTrackerPrefix(t *testing.T) {
	st := status(t, `{"activity":{"activity":{"active":true,"summary":"task:fenpod.probe-plan"}}}`)
	if got := st.CurrentTask(); got != "fenpod.probe-plan" {
		t.Fatalf("task = %q", got)
	}
	// A detail that only repeats the type adds nothing; a real subject is appended.
	st = status(t, `{"activity":{"activity":{"active":true,"summary":"task:fenpod.guest-script","detail":"fenpod.guest-script"}}}`)
	if got := st.CurrentTask(); got != "fenpod.guest-script" {
		t.Fatalf("task = %q", got)
	}
	st = status(t, `{"activity":{"activity":{"active":true,"summary":"task:fenpod.guest-script","detail":"Build.ps1"}}}`)
	if got := st.CurrentTask(); got != "fenpod.guest-script - Build.ps1" {
		t.Fatalf("task = %q", got)
	}
}

func TestSummarizeShowsStepWithoutChangingTask(t *testing.T) {
	raw := `{"ready":true,"quiescence":{"windowsSetupComplete":true},"activity":{"activity":{"active":true,
	  "summary":"task:fenpod.guest-script","detail":"deploy.ps1","step":"Copy WebApp publish tree"}}}`
	v := Summarize(status(t, raw), nil)
	if v.Task != "fenpod.guest-script - deploy.ps1" {
		t.Fatalf("task = %q", v.Task)
	}
	if !strings.Contains(strings.Join(v.Details, "\n"), "Step: Copy WebApp publish tree") ||
		!strings.Contains(v.Headline, "(Copy WebApp publish tree)") {
		t.Fatalf("view = %+v", v)
	}
}

func TestFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(busyJSON))
	}))
	defer srv.Close()
	st, err := Fetch(srv.URL)
	if err != nil || st.CurrentTask() != "fenpod.toolchain-install visual-studio - step 8/30" {
		t.Fatalf("fetch: %+v err=%v", st, err)
	}
	srv.Close()
	if _, err := Fetch(srv.URL); err == nil {
		t.Fatal("expected an error from a stopped agent")
	}
}

func TestTrackerCelebratesDeploySuccess(t *testing.T) {
	busy := Summarize(status(t, deployJSON), nil)
	doneRaw := `{"version":"0.1.0","setupPhase":"ready","ready":true,"uptimeSeconds":40,
 "quiescence":{"windowsSetupComplete":true,"quiet":true},
 "activity":{"activity":{"active":true,"summary":"verify",
  "progress":{"overallPercent":100,"taskPercent":100,"phase":"verify",
  "phaseIndex":2,"phaseCount":3,"taskLabel":"verify","taskStatus":"ok",
  "message":"project up complete"}}}}`
	done := Summarize(status(t, doneRaw), nil)
	if !done.DeploySucceeded {
		t.Fatal("DeploySucceeded should be set")
	}
	var tr Tracker
	tr.Update(busy, time.Unix(0, 0))
	notes := tr.Update(done, time.Unix(10, 0))
	if len(notes) != 1 || !notes[0].Celebrate {
		t.Fatalf("notes=%+v", notes)
	}
	if notes[0].Title != "Deploy complete" {
		t.Fatalf("title=%q", notes[0].Title)
	}
	if !strings.Contains(notes[0].Body, "project up complete") {
		t.Fatalf("body=%q", notes[0].Body)
	}
	// Holding the ok frame must not re-fire.
	if again := tr.Update(done, time.Unix(12, 0)); len(again) != 0 {
		t.Fatalf("repeat celebrate: %+v", again)
	}
}

func TestIconPlateMatchesStateAccent(t *testing.T) {
	if stateAccent(IconBusy).colorRef() != 0x00EB6325 {
		t.Fatal("incorrect COLORREF byte order")
	}
	for _, kind := range []IconKind{IconBusy, IconWaiting, IconWarn, IconOffline, IconIdle} {
		if iconPlate(kind) != stateAccent(kind).bgra() {
			t.Fatal("icon and state palette mismatch")
		}
	}
}

// A guest apply started after project up finished: the stale "complete" frame
// must not hide the task that is running now.
func TestSummarizeStaleDeployFrameWithRunningTask(t *testing.T) {
	raw := `{"version":"0.1.0","setupPhase":"ready","ready":true,"uptimeSeconds":40,
 "quiescence":{"windowsSetupComplete":true,"quiet":true},
 "activity":{"activity":{"active":true,"taskType":"fenpod.catalog-plan",
  "progress":{"overallPercent":100,"taskPercent":100,"taskStatus":"ok",
  "message":"VM ready (guest apply not requested)"}}}}`
	v := Summarize(status(t, raw), nil)
	if v.Level != LevelBusy {
		t.Fatalf("level=%v want busy", v.Level)
	}
	if strings.Contains(v.Headline, "not requested") || !strings.Contains(v.Headline, "software install") {
		t.Fatalf("headline=%q", v.Headline)
	}
}

func TestDeployTitle(t *testing.T) {
	if deployTitle("from-scratch", "wait-guest") != "Windows setup" || deployTitle("apply-guest", "") != "Software install" || deployTitle("", "") != "Software install" {
		t.Fatal("deployTitle")
	}
}

func TestDeployTitleFollowsThePhaseOfAFromScratchRun(t *testing.T) {
	for phase, want := range map[string]string{
		"create-vm":         "Windows setup",
		"wait-guest":        "Windows setup",
		"post-setup-reboot": "Windows setup",
		"catalog-plan":      "Software install",
		"guest-packages":    "Software install",
		"verify":            "Final checks",
		"":                  "Windows setup",
	} {
		if got := deployTitle("from-scratch", phase); got != want {
			t.Errorf("from-scratch, phase %q: %q, want %q", phase, got, want)
		}
	}
	if got := deployTitle("apply-guest", "wait-guest"); got != "Software install" {
		t.Errorf("apply-guest: %q", got)
	}
}

func TestPhaseLabel(t *testing.T) {
	if phaseLabel("catalog-plan") != "software packages" || phaseLabel("wait-guest") != "Windows Setup" {
		t.Fatal("known phase ids are shown in words")
	}
	// A task label that is not a phase id (a package name) is shown as it is.
	if phaseLabel("git") != "git" || phaseLabel("") != "" {
		t.Fatal("other labels are unchanged")
	}
}

func TestShortCommand(t *testing.T) {
	cases := map[string]string{
		`C:\Program Files\WindowsApps\Microsoft.DesktopAppInstaller_1.26.509.0_x64__8wekyb3d8bbwe\winget.exe install --id Git.Git --silent`: "winget.exe install --id Git.Git --silent",
		`"C:\Program Files\Git\bin\git.exe" --version`: "git.exe --version",
		`C:\Windows\System32\msiexec.exe`:              "msiexec.exe",
		"winget.exe install --id Git.Git":              "winget.exe install --id Git.Git",
		"catalog step powershell-7 (winget)":           "catalog step powershell-7 (winget)",
		"":                                             "",
		`\\server\share\setup.exe /S`:                  "setup.exe /S",
		"/opt/tool/run.exe --x":                        "run.exe --x",
		"Downloading https://aka.ms/vs/17/release/vs_BuildTools.exe (35%)": "Downloading https://aka.ms/vs/17/release/vs_BuildTools.exe (35%)",
		`cmd /c C:\Temp\setup.exe /S`:                                      `cmd /c C:\Temp\setup.exe /S`,
		`C:\Program Files\Tool\tool.exe`:                                   "tool.exe",
		`C:\Tools\app.exe.config is missing`:                               `C:\Tools\app.exe.config is missing`,
		`"C:\Program Files\Git\bin\git.exe`:                                `"C:\Program Files\Git\bin\git.exe`,
	}
	for in, want := range cases {
		if got := shortCommand(in); got != want {
			t.Errorf("shortCommand(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTaskWords(t *testing.T) {
	cases := map[string]string{
		"fenpod.catalog-plan":                                "software install",
		"fenpod.toolchain-install visual-studio - step 8/30": "toolchain install visual-studio - step 8/30",
		"fenpod.something-new":                               "fenpod.something-new",
		"deploy":                                             "deploy",
		"":                                                   "",
	}
	for in, want := range cases {
		if got := taskWords(in); got != want {
			t.Errorf("taskWords(%q) = %q, want %q", in, got, want)
		}
	}
}
