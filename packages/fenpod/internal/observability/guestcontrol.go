package observability

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

const guestLogMaxBody = 64 * 1024

// ResolveGuestControlLogPath returns the NDJSON guestcontrol audit log path.
// Honors FENPOD_GUEST_LOG_DISABLE and FENPOD_GUEST_LOG (Python tui parity).
func ResolveGuestControlLogPath(harnessRoot string) string {
	skip := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_GUEST_LOG_DISABLE")))
	if skip == "1" || skip == "true" || skip == "yes" || skip == "on" {
		return ""
	}
	if explicit := strings.TrimSpace(os.Getenv("FENPOD_GUEST_LOG")); explicit != "" {
		abs, err := filepath.Abs(explicit)
		if err == nil {
			return abs
		}
		return explicit
	}
	if harnessRoot == "" {
		return ""
	}
	return filepath.Join(paths.FenpodHostCacheDirFrom(harnessRoot), "guest-control.log")
}

// ResolveGuestRunsLogPath returns the append-only guest-runs journal (ndjsonl).
func ResolveGuestRunsLogPath(harnessRoot string) string {
	base := ResolveGuestControlLogPath(harnessRoot)
	if base == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(base), "guest-runs.ndjsonl")
}

func snippet(text string, limit int) string {
	s := strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if s == "" {
		return ""
	}
	one := strings.Join(strings.Fields(s), " ")
	if limit <= 0 {
		limit = 160
	}
	if utf8.RuneCountInString(one) <= limit {
		return one
	}
	runes := []rune(one)
	return string(runes[:limit-1]) + "…"
}

func truncateBody(s string) string {
	if len(s) <= guestLogMaxBody {
		return s
	}
	return s[:guestLogMaxBody]
}

// GuestControlRun is one guest exec / catalog apply audit row.
type GuestControlRun struct {
	Title      string
	ReturnCode int
	Stdout     string
	Stderr     string
	Context    string // catalog | provisioning | generic
	VMName     string
	Project    *project.Project
}

// RecordGuestControlRun appends guest-control.log + guest-runs.ndjsonl (best-effort).
func RecordGuestControlRun(harnessRoot string, run GuestControlRun) {
	path := ResolveGuestControlLogPath(harnessRoot)
	if path != "" {
		rec := map[string]any{
			"ts":         time.Now().UTC().Format(time.RFC3339Nano),
			"kind":       "guestcontrol",
			"title":      run.Title,
			"returncode": run.ReturnCode,
			"stdout":     truncateBody(run.Stdout),
			"stderr":     truncateBody(run.Stderr),
		}
		_ = appendJSONLine(path, rec)
	}
	runsPath := ResolveGuestRunsLogPath(harnessRoot)
	if runsPath != "" {
		ctx := run.Context
		if ctx == "" {
			ctx = "generic"
		}
		row := map[string]any{
			"ts":          time.Now().UTC().Format("2006-01-02T15:04:05Z"),
			"kind":        "guest_run",
			"title":       run.Title,
			"returncode":  run.ReturnCode,
			"context":     ctx,
			"stdout_snip": snippet(run.Stdout, 160),
			"stderr_snip": snippet(run.Stderr, 160),
		}
		if run.VMName != "" {
			row["vm_name"] = run.VMName
		}
		if run.Project != nil {
			row["project"] = run.Project.WorkspaceRoot
		}
		_ = appendJSONLine(runsPath, row)
	}
	snip := snippet(run.Stderr, 160)
	if snip == "" {
		snip = snippet(run.Stdout, 160)
	}
	msg := run.Title + " · exit " + strconv.Itoa(run.ReturnCode)
	if snip != "" {
		msg += " · " + snip
	}
	AppendUILog(harnessRoot, msg)
}

func appendJSONLine(path string, row map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(row)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(append(raw, '\n'))
	_ = f.Close()
	return err
}
