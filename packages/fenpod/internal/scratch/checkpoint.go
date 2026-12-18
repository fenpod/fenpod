package scratch

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

const (
	runContextVersion = 1
	checkpointVersion = 1
	envApplyRunID     = "FENPOD_APPLY_RUN_ID"
)

func NewRunID() string {
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func EnvRunID() string {
	return strings.TrimSpace(os.Getenv(envApplyRunID))
}

func RunContextPath(proj *project.Project) string {
	if proj == nil {
		return ""
	}
	return filepath.Join(proj.WorkspaceRoot, ".fenpod", "apply-run-context.json")
}

func LoadRunContext(proj *project.Project) map[string]any {
	path := RunContextPath(proj)
	if path == "" {
		return map[string]any{}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return map[string]any{}
	}
	var data map[string]any
	if json.Unmarshal(raw, &data) != nil || data == nil {
		return map[string]any{}
	}
	return data
}

func ResolveApplyRunID(proj *project.Project, forceNew bool) string {
	if !forceNew {
		if envID := EnvRunID(); envID != "" {
			return envID
		}
		if rid, _ := LoadRunContext(proj)["run_id"].(string); strings.TrimSpace(rid) != "" {
			return strings.TrimSpace(rid)
		}
	}
	return NewRunID()
}

func TouchApplyRunPhase(proj *project.Project, runID, phase, detail string) {
	path := RunContextPath(proj)
	if path == "" {
		return
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	ctx := LoadRunContext(proj)
	if rid, _ := ctx["run_id"].(string); rid != runID {
		ctx = map[string]any{
			"version":    runContextVersion,
			"run_id":     runID,
			"started_at": now,
			"phases":     []any{},
		}
	}
	phases, _ := ctx["phases"].([]any)
	phases = append(phases, map[string]any{"phase": phase, "at": now, "detail": detail})
	if len(phases) > 50 {
		phases = phases[len(phases)-50:]
	}
	ctx["phases"] = phases
	ctx["updated_at"] = now
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	raw, err := json.MarshalIndent(ctx, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, append(raw, '\n'), 0o644)
}

func CheckpointDisabled() bool {
	return env.GuestCheckpointDisable()
}

func CheckpointPath(proj *project.Project) string {
	if proj == nil {
		return ""
	}
	return filepath.Join(proj.WorkspaceRoot, ".fenpod", "guest-apply-checkpoint.json")
}

func LoadCheckpoint(proj *project.Project) map[string]any {
	path := CheckpointPath(proj)
	if path == "" {
		return map[string]any{}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return map[string]any{}
	}
	var data map[string]any
	if json.Unmarshal(raw, &data) != nil || data == nil {
		return map[string]any{}
	}
	return data
}

func StartGuestApplyRun(proj *project.Project, runID string) {
	if CheckpointDisabled() || proj == nil {
		return
	}
	path := CheckpointPath(proj)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	doc := map[string]any{
		"version":    checkpointVersion,
		"run_id":     runID,
		"started_at": now,
		"completed":  []any{},
		"last_error": nil,
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	raw, _ := json.MarshalIndent(doc, "", "  ")
	_ = os.WriteFile(path, append(raw, '\n'), 0o644)
}

func RecordGuestPackageCheckpoint(proj *project.Project, runID, packageID, provider, status, message string) {
	if CheckpointDisabled() || proj == nil {
		return
	}
	path := CheckpointPath(proj)
	doc := LoadCheckpoint(proj)
	if rid, _ := doc["run_id"].(string); rid != runID {
		StartGuestApplyRun(proj, runID)
		doc = LoadCheckpoint(proj)
	}
	completed, _ := doc["completed"].([]any)
	msg := message
	if len(msg) > 500 {
		msg = msg[:500]
	}
	completed = append(completed, map[string]any{
		"package_id": packageID,
		"provider":   provider,
		"status":     status,
		"message":    msg,
		"at":         time.Now().UTC().Format(time.RFC3339Nano),
	})
	if len(completed) > 200 {
		completed = completed[len(completed)-200:]
	}
	doc["completed"] = completed
	if status != "ok" {
		doc["last_error"] = map[string]any{"package_id": packageID, "message": msg}
	}
	raw, _ := json.MarshalIndent(doc, "", "  ")
	_ = os.WriteFile(path, append(raw, '\n'), 0o644)
}

func completedIDs(checkpoint map[string]any) map[string]bool {
	out := map[string]bool{}
	completed, _ := checkpoint["completed"].([]any)
	for _, row := range completed {
		m, ok := row.(map[string]any)
		if !ok || m["status"] != "ok" {
			continue
		}
		pid, _ := m["package_id"].(string)
		pid = strings.TrimSpace(pid)
		if pid != "" {
			out[pid] = true
		}
	}
	return out
}

// FilterPackageIDsForResume returns remaining package IDs and skipped IDs.
// Smoke / login / deploy / sync packages always remain (PackageAlwaysRuns).
func FilterPackageIDsForResume(proj *project.Project, packageIDs []string, resume bool) (remaining, skipped []string) {
	if !resume || CheckpointDisabled() || proj == nil {
		return packageIDs, nil
	}
	done := completedIDs(LoadCheckpoint(proj))
	if len(done) == 0 {
		return packageIDs, nil
	}
	for _, id := range packageIDs {
		if done[id] && !PackageAlwaysRuns(id) {
			skipped = append(skipped, id)
		} else {
			remaining = append(remaining, id)
		}
	}
	return remaining, skipped
}
