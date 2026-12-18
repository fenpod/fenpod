package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/progress"
)

const (
	StepPending   = "pending"
	StepRunning   = "running"
	StepSucceeded = "succeeded"
	StepFailed    = "failed"
	StepSkipped   = "skipped"
)

type StepView struct {
	Index     int    `json:"index"`
	PackageID string `json:"packageId"`
	Provider  string `json:"provider"`
	WingetID  string `json:"wingetId,omitempty"`
	Status    string `json:"status"`
	Message   string `json:"message,omitempty"`
}

type PlanView struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Path    string     `json:"path"`
	Role    string     `json:"role,omitempty"`
	Exists  bool       `json:"exists"`
	LogPath string     `json:"logPath,omitempty"`
	Outcome string     `json:"outcome,omitempty"`
	Steps   []StepView `json:"steps"`
}

type ViewSnapshot struct {
	Plans []PlanView `json:"plans"`
}

type planCandidate struct {
	id, name, path, logPath string
}

type progressUpdate struct {
	status  string
	message string
}

var (
	progressStartingRe  = regexp.MustCompile(`(?i)^starting (\S+) \(`)
	progressFinishedRe  = regexp.MustCompile(`(?i)^(\S+) finished \((ok|skipped)\)`)
	progressWingetErrRe = regexp.MustCompile(`(?i)^winget exit \d+ for ([^:]+):`)
)

// BuildViewSnapshot builds catalog plans and per-step install status for UI/API.
func BuildViewSnapshot(workdir string) ViewSnapshot {
	candidates := []planCandidate{
		{id: "guest-apply", name: "Guest apply", path: filepath.Join(paths.LegacyFenpodRoot, "catalog-plan.json"), logPath: filepath.Join(paths.LegacyFenpodRoot, "logs", "install-catalog-plan.log")},
		{id: "initial", name: "SetupComplete initial", path: filepath.Join(paths.ProvisioningRoot, "catalog", "catalog-plan-initial.json"), logPath: paths.LegacyCatalogInitialLog},
		{id: "additional", name: "Additional (ISO)", path: filepath.Join(paths.ProvisioningRoot, "catalog", "catalog-plan-additional.json"), logPath: filepath.Join(paths.LegacyFenpodRoot, "logs", "install-catalog-plan.log")},
	}
	progressByPkg, progressByWinget := progressStepUpdates(workdir)
	out := make([]PlanView, 0, len(candidates))
	for _, c := range candidates {
		pv := planViewFromCandidate(c, progressByPkg, progressByWinget)
		if !pv.Exists && c.id == "guest-apply" {
			if synth := synthesizePlanFromLog(c, progressByPkg, progressByWinget); synth != nil {
				out = append(out, *synth)
				continue
			}
		}
		if !pv.Exists {
			continue
		}
		out = append(out, pv)
	}
	return ViewSnapshot{Plans: out}
}

func planViewFromCandidate(c planCandidate, progressByPkg map[string]progressUpdate, progressByWinget map[string]progressUpdate) PlanView {
	pv := PlanView{ID: c.id, Name: c.name, Path: c.path, LogPath: c.logPath}
	if _, err := os.Stat(c.path); err != nil {
		return pv
	}
	pv.Exists = true
	plan, err := LoadPlanFile(c.path)
	if err != nil {
		return pv
	}
	pv.Role = plan.Role
	logStatus := LogStepStatuses(c.logPath)
	if c.logPath != "" {
		pv.Outcome = PlanLogOutcomeFromFile(c.logPath).Status
	}
	pv.Steps = make([]StepView, 0, len(plan.Steps))
	for idx, step := range plan.Steps {
		wingetID := installWingetID(step.Install)
		sv := StepView{
			Index: idx + 1, PackageID: step.PackageID, Provider: step.Provider, WingetID: wingetID,
			Status: StepPending,
		}
		if st, ok := logStatus[step.PackageID]; ok {
			sv.Status = logStatusToStep(st)
			sv.Message = "install log"
		}
		if upd, ok := progressByPkg[step.PackageID]; ok {
			mergeStepUpdate(&sv, upd)
		}
		for _, upd := range progressByPkg {
			if upd.message != "" && strings.Contains(strings.ToLower(upd.message), strings.ToLower(step.PackageID)) {
				mergeStepUpdate(&sv, upd)
			}
		}
		if wingetID != "" {
			if upd, ok := progressByWinget[strings.ToLower(wingetID)]; ok {
				mergeStepUpdate(&sv, upd)
			}
		}
		pv.Steps = append(pv.Steps, sv)
	}
	return pv
}

func mergeStepUpdate(sv *StepView, upd progressUpdate) {
	if stepRank(upd.status) >= stepRank(sv.Status) {
		sv.Status = upd.status
		if upd.message != "" {
			sv.Message = upd.message
		}
	}
}

func progressStepUpdates(workdir string) (map[string]progressUpdate, map[string]progressUpdate) {
	evs, err := progress.ReadRecentFromWorkdir(workdir, 500)
	if err != nil || len(evs) == 0 {
		return nil, nil
	}
	byPkg := map[string]progressUpdate{}
	byWinget := map[string]progressUpdate{}
	lastStarted := ""
	for _, ev := range evs {
		if ev.Phase != "" && ev.Phase != "guest-catalog-plan" && ev.Phase != "guest-catalog" {
			continue
		}
		st := progressToStep(string(ev.Status))
		msg := ev.Message
		if ev.PackageID != "" {
			recordProgress(byPkg, ev.PackageID, st, msg)
		}
		if m := progressStartingRe.FindStringSubmatch(msg); len(m) == 2 {
			lastStarted = m[1]
			recordProgress(byPkg, m[1], StepRunning, msg)
		}
		if m := progressFinishedRe.FindStringSubmatch(msg); len(m) == 3 {
			fin := StepSucceeded
			if m[2] == "skipped" {
				fin = StepSkipped
			}
			recordProgress(byPkg, m[1], fin, msg)
		}
		if m := progressWingetErrRe.FindStringSubmatch(msg); len(m) == 2 {
			recordProgress(byWinget, strings.ToLower(strings.TrimSpace(m[1])), StepFailed, msg)
		}
		if st == StepFailed && msg != "" && lastStarted != "" {
			recordProgress(byPkg, lastStarted, st, msg)
		}
	}
	return byPkg, byWinget
}

func recordProgress(dst map[string]progressUpdate, key, status, msg string) {
	if key == "" {
		return
	}
	cur := dst[key]
	if stepRank(status) >= stepRank(cur.status) {
		dst[key] = progressUpdate{status: status, message: msg}
	}
}

func progressToStep(st string) string {
	switch progress.Status(st) {
	case progress.StatusRunning:
		return StepRunning
	case progress.StatusOK:
		return StepSucceeded
	case progress.StatusError:
		return StepFailed
	case progress.StatusSkipped:
		return StepSkipped
	default:
		return StepPending
	}
}

func logStatusToStep(st string) string {
	switch st {
	case "installed":
		return StepSucceeded
	case "failed":
		return StepFailed
	case "skipped":
		return StepSkipped
	default:
		return StepPending
	}
}

func stepRank(st string) int {
	switch st {
	case StepPending:
		return 0
	case StepRunning:
		return 1
	case StepSkipped:
		return 2
	case StepSucceeded:
		return 3
	case StepFailed:
		return 4
	default:
		return 0
	}
}

func installWingetID(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var spec map[string]any
	if json.Unmarshal(raw, &spec) != nil {
		return ""
	}
	if id, ok := spec["winget_id"].(string); ok {
		return id
	}
	return ""
}

func synthesizePlanFromLog(c planCandidate, progressByPkg map[string]progressUpdate, progressByWinget map[string]progressUpdate) *PlanView {
	entries := LogStepEntries(c.logPath)
	if len(entries) == 0 {
		return nil
	}
	pv := PlanView{ID: c.id, Name: c.name, Path: c.path, LogPath: c.logPath, Exists: true, Outcome: PlanLogOutcomeFromFile(c.logPath).Status}
	pv.Steps = make([]StepView, 0, len(entries))
	for idx, e := range entries {
		sv := StepView{Index: idx + 1, PackageID: e.PackageID, Provider: e.Provider, Status: logStatusToStep(e.Status)}
		if e.Status == "pending" {
			sv.Status = StepPending
		}
		if sv.Status == StepPending {
			sv.Message = "install log (no outcome yet)"
		} else {
			sv.Message = "install log"
		}
		if upd, ok := progressByPkg[e.PackageID]; ok {
			mergeStepUpdate(&sv, upd)
		}
		for _, upd := range progressByPkg {
			if upd.message != "" && strings.Contains(strings.ToLower(upd.message), strings.ToLower(e.PackageID)) {
				mergeStepUpdate(&sv, upd)
			}
		}
		pv.Steps = append(pv.Steps, sv)
	}
	return &pv
}
