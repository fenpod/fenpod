// Package tray is the per-user system tray companion of the fenpod-agent service: it
// shows what the agent is doing (icon, tooltip, notifications) inside the desktop
// session, where the service itself cannot display anything. It only reads the agent's
// local status endpoint.
package tray

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Status is the subset of the agent's /local/status the tray displays.
type Status struct {
	Version       string `json:"version"`
	Build         string `json:"build"`
	SetupPhase    string `json:"setupPhase"`
	Hint          string `json:"hint"`
	Ready         bool   `json:"ready"`
	RebootPending bool   `json:"rebootPending"`
	UptimeSeconds int    `json:"uptimeSeconds"`
	HostBase      string `json:"hostBase"`
	Quiescence    struct {
		WindowsSetupComplete bool     `json:"windowsSetupComplete"`
		Quiet                bool     `json:"quiet"`
		QuietForSeconds      int      `json:"quietForSeconds"`
		CPUBusyPercent       int      `json:"cpuBusyPercent"`
		Busy                 []string `json:"busy"`
	} `json:"quiescence"`
	Activity struct {
		Activity struct {
			Active             bool   `json:"active"`
			Summary            string `json:"summary"`
			Detail             string `json:"detail"`
			WaitingOn          string `json:"waitingOn"`
			LogTail            string `json:"logTail"`
			ElapsedSec         int    `json:"elapsedSec"`
			StepRemainingSec   int    `json:"stepRemainingSec"`
			StepRemainingKnown bool   `json:"stepRemainingKnown"`
			StepUsualSec       int    `json:"stepUsualSec"`
			RemainingSec       int    `json:"remainingSec"`
			RemainingKnown     bool   `json:"remainingKnown"`
			TaskType           string `json:"taskType"`
			StartedAt          string `json:"startedAt"`
			Progress           *struct {
				OverallPct     int    `json:"overallPercent"`
				TaskPct        int    `json:"taskPercent"`
				ElapsedSeconds int    `json:"elapsedSeconds"`
				ETASeconds     int    `json:"etaSeconds"`
				Phase          string `json:"phase"`
				PhaseIndex     int    `json:"phaseIndex"`
				PhaseCount     int    `json:"phaseCount"`
				TaskLabel      string `json:"taskLabel"`
				Message        string `json:"message"`
				Operation      string `json:"operation"`
				TaskStatus     string `json:"taskStatus"`
			} `json:"progress"`
			Step string `json:"step"`
		} `json:"activity"`
		RunningJobs []struct {
			ID        string `json:"id"`
			TaskType  string `json:"taskType"`
			Command   string `json:"command"`
			StartedAt string `json:"startedAt"`
		} `json:"runningJobs"`
	} `json:"activity"`
}

// fetchTimeout must stay above a busy guest's /local/status latency. During MSI /
// winget / VS installs the agent process is CPU-starved; a short timeout flaps
// "stopped responding" even though the HTTP server is multi-goroutine and fine.
const fetchTimeout = 10 * time.Second

// Fetch reads the agent's local status.
func Fetch(url string) (Status, error) {
	var st Status
	client := &http.Client{Timeout: fetchTimeout}
	resp, err := client.Get(url)
	if err != nil {
		return st, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return st, fmt.Errorf("agent status: HTTP %d", resp.StatusCode)
	}
	return st, json.NewDecoder(resp.Body).Decode(&st)
}

// Level drives the icon and the notification style.
type Level int

const (
	LevelIdle    Level = iota // agent up, nothing running
	LevelBusy                 // a task is running
	LevelWarn                 // reboot pending, setup not finished
	LevelOffline              // agent not reachable
)

// ProgressView is the structured deploy overlay painted by the tray popup.
type ProgressView struct {
	Title      string // what the deploy does: "Windows setup" or "Software install"
	OverallPct int
	TaskPct    int
	Phase      string
	PhaseIndex int
	PhaseCount int
	TaskLabel  string
	TaskHint   string
	Waiting    bool
	Present    bool
}

// View is what the tray renders for one status sample.
type View struct {
	Level           Level
	Task            string       // what is running now ("" when idle)
	Headline        string       // one line for the tooltip
	Details         []string     // plain lines under the visual blocks
	Progress        ProgressView // dual bars + phase stepper when Present
	Warns           []string     // short chip labels
	LogTail         string       // installer line for the log inset
	DeploySucceeded bool         // terminal deploy ok this sample (for celebrate toast)
}

// CurrentTask names the running work, preferring the tracker's description.
func (s Status) CurrentTask() string {
	a := s.Activity.Activity
	if a.Active {
		for _, v := range []string{a.Summary, a.TaskType, a.WaitingOn} {
			// The tracker labels task activity "task:<type>"; the prefix is noise here.
			if v = strings.TrimPrefix(strings.TrimSpace(v), "task:"); v != "" {
				// The detail names what the task works on (a script, a recipe).
				d := strings.TrimPrefix(strings.TrimSpace(a.Detail), "task:")
				if d != "" && d != v && d != strings.TrimSpace(a.TaskType) {
					return v + " - " + truncate(d, 80)
				}
				return v
			}
		}
		return "working"
	}
	if len(s.Activity.RunningJobs) > 0 {
		j := s.Activity.RunningJobs[0]
		if t := strings.TrimSpace(j.TaskType); t != "" {
			return t
		}
		return "job " + j.ID
	}
	return ""
}

// Summarize turns a status sample (or a fetch error) into a View.
func Summarize(st Status, fetchErr error) View {
	if fetchErr != nil {
		return View{
			Level:    LevelOffline,
			Headline: "Fenpod agent: not responding",
			Details:  []string{"The fenpod-agent service is not answering on this machine.", fetchErr.Error()},
		}
	}
	v := View{Task: st.CurrentTask()}
	prog := st.Activity.Activity.Progress
	deployDone := prog != nil && prog.TaskStatus == "ok" && prog.OverallPct >= 100
	deployFailed := prog != nil && prog.TaskStatus == "error"
	deployTerminal := deployDone || deployFailed
	switch {
	case deployTerminal && v.Task != "" && strings.TrimSpace(st.Activity.Activity.TaskType) != "":
		// The ok/error frame belongs to an earlier deploy (e.g. a guest apply
		// started after project up finished): show the task that runs now.
		v.Level = LevelBusy
		v.Headline = "Fenpod agent: " + taskWords(v.Task)
	case deployDone:
		v.Level = LevelIdle
		v.DeploySucceeded = true
		v.Headline = "Fenpod: deploy complete"
		if msg := strings.TrimSpace(prog.Message); msg != "" {
			v.Headline = "Fenpod: " + truncate(msg, 48)
		}
	case deployFailed:
		v.Level = LevelWarn
		v.Headline = "Fenpod: deploy failed"
		if msg := strings.TrimSpace(prog.Message); msg != "" {
			v.Headline = "Fenpod: " + truncate(msg, 48)
		}
	case prog != nil && (prog.OverallPct > 0 || prog.TaskPct > 0 || prog.Phase != ""):
		v.Level = LevelBusy
		label := firstNonEmpty(prog.TaskLabel, prog.Phase, v.Task)
		v.Headline = fmt.Sprintf("Fenpod: %d%%", prog.OverallPct)
		if label != "" {
			v.Headline += fmt.Sprintf(" · %s %d%%", truncate(label, 40), prog.TaskPct)
		} else if prog.TaskPct > 0 {
			v.Headline += fmt.Sprintf(" · %d%%", prog.TaskPct)
		}
		if v.Task == "" {
			v.Task = firstNonEmpty(prog.TaskLabel, prog.Phase, "deploy")
		}
	case v.Task != "":
		v.Level = LevelBusy
		v.Headline = "Fenpod agent: " + taskWords(v.Task)
	case st.RebootPending:
		v.Level = LevelWarn
		v.Headline = "Fenpod agent: reboot pending"
	case !st.Ready:
		v.Level = LevelWarn
		v.Headline = "Fenpod agent: setup in progress (" + st.SetupPhase + ")"
	default:
		v.Level = LevelIdle
		v.Headline = "Fenpod agent: ready"
	}

	// Busy dual-bars only while a deploy is actively running/waiting — not after
	// a terminal ok/error frame (those use headline + idle/warn level above).
	if prog != nil && (prog.OverallPct > 0 || prog.TaskPct > 0 || prog.Phase != "") && !deployTerminal {
		pv := ProgressView{
			Present:    true,
			Title:      deployTitle(prog.Operation, prog.Phase),
			OverallPct: clampPct(prog.OverallPct),
			TaskPct:    clampPct(prog.TaskPct),
			Phase:      phaseLabel(prog.Phase),
			PhaseIndex: prog.PhaseIndex,
			PhaseCount: prog.PhaseCount,
			TaskLabel:  phaseLabel(firstNonEmpty(prog.TaskLabel, "task")),
			Waiting:    prog.TaskStatus == "waiting",
		}
		if pv.Waiting {
			wait := firstNonEmpty(st.Activity.Activity.WaitingOn, prog.Message, "wait")
			pv.TaskHint = "Waiting: " + truncate(shortCommand(wait), 60)
		} else if prog.Message != "" {
			pv.TaskHint = prog.Message
		}
		v.Progress = pv
	}

	if st.RebootPending {
		v.Warns = append(v.Warns, "Reboot pending")
	}
	if !st.Quiescence.WindowsSetupComplete {
		v.Warns = append(v.Warns, "Setup incomplete")
	}
	if tail := strings.TrimSpace(st.Activity.Activity.LogTail); tail != "" {
		v.LogTail = truncate(tail, 160)
	}

	v.Details = append(v.Details, "Agent "+firstNonEmpty(st.Build, st.Version)+" - up "+formatDuration(st.UptimeSeconds))
	if line := timingLine(st); line != "" {
		v.Details = append(v.Details, line)
	}
	if !v.Progress.Present {
		if v.Task != "" {
			v.Details = append(v.Details, "Running: "+taskWords(v.Task))
			// The step is deliberately not part of Task: it changes often and must not look
			// like one task ending and another starting.
			if step := strings.TrimSpace(st.Activity.Activity.Step); step != "" {
				v.Details = append(v.Details, "Step: "+truncate(step, 120))
				v.Headline = truncate(v.Headline+" ("+step+")", 120)
			}
			if w := strings.TrimSpace(st.Activity.Activity.WaitingOn); w != "" && w != v.Task {
				v.Details = append(v.Details, "Waiting on: "+truncate(w, 120))
			}
		} else {
			v.Details = append(v.Details, "No task running")
		}
	}
	if n := len(st.Activity.RunningJobs); n > 1 {
		v.Details = append(v.Details, fmt.Sprintf("%d jobs running", n))
	}
	if st.Quiescence.Quiet {
		v.Details = append(v.Details, "Windows is idle (for "+formatDuration(st.Quiescence.QuietForSeconds)+")")
	} else if len(st.Quiescence.Busy) > 0 {
		v.Details = append(v.Details, "Windows is busy: "+truncate(strings.Join(st.Quiescence.Busy, "; "), 160))
	}
	if st.HostBase != "" {
		v.Details = append(v.Details, "Host: "+st.HostBase)
	}
	return v
}

// timingLine prefers the guest's learned step remainder, then the host phase ETA.
func timingLine(st Status) string {
	a := st.Activity.Activity
	elapsed := a.ElapsedSec
	if elapsed == 0 && a.Progress != nil {
		elapsed = a.Progress.ElapsedSeconds
	}
	var parts []string
	if elapsed > 0 {
		parts = append(parts, "Elapsed "+formatDuration(elapsed))
	}
	if a.StepRemainingKnown && a.StepRemainingSec == 0 && a.StepUsualSec > 0 {
		parts = append(parts, "this step is past its usual "+formatDuration(a.StepUsualSec))
	} else if a.StepRemainingKnown {
		parts = append(parts, "this step about "+formatDuration(a.StepRemainingSec)+" left")
	}
	if a.RemainingKnown && (!a.StepRemainingKnown || absInt(a.RemainingSec-a.StepRemainingSec) >= 30) {
		parts = append(parts, "plan about "+formatDuration(a.RemainingSec)+" left")
	}
	if a.Progress != nil && a.Progress.ETASeconds > 0 && a.Progress.TaskStatus != "ok" {
		parts = append(parts, "deploy about "+formatDuration(a.Progress.ETASeconds)+" left")
	}
	return strings.Join(parts, " · ")
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// panelDetailLines caps the details popup so it stays clear of an installer window.
const panelDetailLines = 6

// capDetails keeps the first lines, which include the task and the log timing.
func capDetails(lines []string) []string {
	if len(lines) <= panelDetailLines {
		return lines
	}
	return lines[:panelDetailLines]
}

// Panel remembers whether the details popup is pinned, dismissed, or user-opened.
type Panel struct {
	Shown         bool
	UserOpened    bool
	DismissedTask string
}

// Step updates the panel for one status sample. show is true when the live
// panel should be up: while a task is busy, unless the user dismissed that
// task, and after the task ends only if the user opened the panel while idle.
func (p Panel) Step(level Level, task string) (Panel, bool) {
	if level == LevelBusy {
		if task != "" && task == p.DismissedTask {
			p.Shown = false
			return p, false
		}
		p.DismissedTask = ""
		p.Shown = true
		return p, true
	}
	p.DismissedTask = ""
	if p.UserOpened && p.Shown {
		return p, true
	}
	p.UserOpened = false
	p.Shown = false
	return p, false
}

// Toggle is a click on the icon or the Show details menu. Dismissing a busy
// task sticks until the task changes. Opening while idle stays open afterwards.
func (p Panel) Toggle(level Level, task string) Panel {
	if p.Shown {
		p.Shown = false
		p.UserOpened = false
		if level == LevelBusy {
			p.DismissedTask = task
		} else {
			p.DismissedTask = ""
		}
		return p
	}
	p.Shown = true
	p.DismissedTask = ""
	p.UserOpened = level != LevelBusy
	return p
}

// Note is one notification to show.
type Note struct {
	Title     string
	Body      string
	Level     Level
	Celebrate bool // animated checkbox + paper confetti instead of a plain toast
}

// announceAfter is how long a task must have been running before it is announced.
// Provisioning runs many sub-second tasks (probes, small file writes); announcing each
// would bury the desktop in notifications. The tooltip still shows them all.
const announceAfter = 6 * time.Second

// offlineNotifyAfter is how many consecutive failed polls before we toast
// "stopped responding". One slow sample during package install is normal; a
// sustained outage is not. At pollMillis=2s this is ~6s of failures.
const offlineNotifyAfter = 3

// Tracker turns consecutive views into notifications.
type Tracker struct {
	prev             View
	hadPrev          bool
	taskSince        time.Time
	announced        string // task whose start was notified and whose end is still owed
	offlineStreak    int
	announcedOffline bool
}

// Last returns the most recent view.
func (t *Tracker) Last() View { return t.prev }

// Update records a sample and lists what is worth a notification. The first sample
// never notifies (no storm at logon).
func (t *Tracker) Update(cur View, now time.Time) []Note {
	prev, hadPrev := t.prev, t.hadPrev
	t.prev, t.hadPrev = cur, true
	if !hadPrev {
		t.taskSince = now
		return nil
	}
	var notes []Note
	if cur.Level == LevelOffline {
		t.offlineStreak++
		if !t.announcedOffline && t.offlineStreak >= offlineNotifyAfter {
			notes = append(notes, Note{Title: "Fenpod agent stopped responding", Body: "The service may be restarting or upgrading.", Level: LevelOffline})
			t.announcedOffline = true
		}
		t.announced = "" // its outcome is unknown; do not claim it finished
		return notes
	}
	if t.announcedOffline {
		notes = append(notes, Note{Title: "Fenpod agent is back", Body: cur.Headline, Level: cur.Level})
		t.announcedOffline = false
	}
	t.offlineStreak = 0
	// Celebrate wins over a generic "Finished" toast for the same transition.
	if cur.DeploySucceeded && !prev.DeploySucceeded {
		body := strings.TrimSpace(strings.TrimPrefix(cur.Headline, "Fenpod: "))
		if body == "" {
			body = "Project deploy finished."
		}
		notes = append(notes, Note{Title: "Deploy complete", Body: body, Level: LevelIdle, Celebrate: true})
		t.announced = ""
	}
	if cur.Task != prev.Task {
		if t.announced != "" {
			notes = append(notes, Note{Title: "Finished", Body: taskWords(t.announced), Level: LevelIdle})
			t.announced = ""
		}
		t.taskSince = now
	}
	if cur.Task != "" && t.announced != cur.Task && now.Sub(t.taskSince) >= announceAfter {
		notes = append(notes, Note{Title: "Started", Body: taskWords(cur.Task), Level: LevelBusy})
		t.announced = cur.Task
	}
	if cur.Level == LevelWarn && prev.Level != LevelWarn && prev.Level != LevelOffline && cur.Task == "" {
		notes = append(notes, Note{Title: "Fenpod agent", Body: strings.TrimPrefix(cur.Headline, "Fenpod agent: "), Level: LevelWarn})
	}
	return notes
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func truncate(s string, max int) string {
	if max < 4 || len(s) <= max {
		return s
	}
	cut := max - 3
	for cut > 0 && (s[cut]&0xC0) == 0x80 {
		cut--
	}
	return s[:cut] + "..."
}

func formatDuration(seconds int) string {
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}
	if seconds < 3600 {
		return fmt.Sprintf("%dm %02ds", seconds/60, seconds%60)
	}
	return fmt.Sprintf("%dh %02dm", seconds/3600, (seconds%3600)/60)
}

// deployTitle names what the deploy is doing now for the popup heading. A
// from-scratch run installs Windows first and software afterwards; anything
// else installs software in an existing guest.
func deployTitle(operation, phase string) string {
	if strings.TrimSpace(operation) != "from-scratch" {
		return "Software install"
	}
	switch strings.TrimSpace(phase) {
	case "catalog-plan", "guest-packages":
		return "Software install"
	case "verify":
		return "Final checks"
	}
	return "Windows setup"
}

// phaseLabels are the words shown for the host's phase ids.
var phaseLabels = map[string]string{
	"create-vm":         "create the VM",
	"wait-guest":        "Windows Setup",
	"post-setup-reboot": "first restart",
	"catalog-plan":      "software packages",
	"guest-packages":    "project scripts",
	"verify":            "checks",
}

// phaseLabel turns a phase id into words; anything else is shown as it is.
func phaseLabel(id string) string {
	if label, ok := phaseLabels[strings.TrimSpace(id)]; ok {
		return label
	}
	return id
}

// shortCommand drops the folder of the program a command line starts with:
// the popup has room for "winget.exe install --id Git.Git", not for the path
// in front of it. Text that does not start with a program path is unchanged.
func shortCommand(s string) string {
	s = strings.TrimSpace(s)
	rest := s
	quoted := strings.HasPrefix(rest, `"`)
	if quoted {
		rest = rest[1:]
	}
	if !startsWithPath(rest) {
		return s
	}
	// The program ends at the closing quote or, unquoted, at the first ".exe" followed
	// by a space or the end (an unquoted path may contain spaces: C:\Program Files).
	var program, args string
	if quoted {
		i := strings.Index(rest, `"`)
		if i < 0 {
			return s
		}
		program, args = rest[:i], rest[i+1:]
	} else {
		end := exeEnd(rest)
		if end < 0 {
			return s
		}
		program, args = rest[:end], rest[end:]
	}
	if !strings.HasSuffix(strings.ToLower(program), ".exe") {
		return s
	}
	if i := strings.LastIndexAny(program, `\/`); i >= 0 {
		program = program[i+1:]
	}
	return strings.TrimSpace(program + " " + strings.TrimSpace(args))
}

// exeEnd returns the index just after the first ".exe" that ends a word, or -1.
func exeEnd(s string) int {
	lower := strings.ToLower(s)
	for from := 0; ; {
		i := strings.Index(lower[from:], ".exe")
		if i < 0 {
			return -1
		}
		end := from + i + len(".exe")
		if end == len(s) || s[end] == ' ' {
			return end
		}
		from = end
	}
}

// startsWithPath reports whether s starts with an absolute path: a drive letter
// (C:\), a UNC path (\\) or a slash.
func startsWithPath(s string) bool {
	if len(s) >= 3 && s[1] == ':' && (s[2] == '\\' || s[2] == '/') {
		c := s[0] | 0x20
		return c >= 'a' && c <= 'z'
	}
	return strings.HasPrefix(s, `\\`) || strings.HasPrefix(s, "/")
}

// taskNames are the words shown for the agent's task types.
var taskNames = map[string]string{
	"fenpod.catalog-plan":            "software install",
	"fenpod.catalog-package":         "package install",
	"fenpod.guest-script":            "project script",
	"fenpod.guest-url-catalog":       "file downloads",
	"fenpod.toolchain-install":       "toolchain install",
	"fenpod.install-virtio-drivers":  "driver install",
	"fenpod.optional-features-apply": "Windows features",
	"fenpod.agent-upgrade":           "agent upgrade",
	"fenpod.repo-sync":               "repository sync",
	"fenpod.software-inventory":      "software inventory",
	"fenpod.enable-rdp":              "Remote Desktop setup",
}

// taskWords replaces the task type a task description starts with by words and
// keeps what follows it (a label, a step). Unknown types are shown as they are.
func taskWords(task string) string {
	task = strings.TrimSpace(task)
	id, rest, _ := strings.Cut(task, " ")
	name, ok := taskNames[id]
	if !ok {
		return task
	}
	if rest = strings.TrimSpace(rest); rest != "" {
		return name + " " + rest
	}
	return name
}
