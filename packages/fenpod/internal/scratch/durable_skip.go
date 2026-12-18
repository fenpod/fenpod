package scratch

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/workloadhints"
)

const durableSkipVersion = 2

// Packages that must re-run every apply (health / mutable guest state) are
// registered by workload packs with workloadhints.RegisterAlwaysRun.

func DurableSkipPath(proj *project.Project) string {
	if proj == nil {
		return ""
	}
	return filepath.Join(proj.WorkspaceRoot, ".fenpod", "guest-apply-durable-ok.json")
}

// ApplySkipCompleted is true when FENPOD_APPLY_SKIP_COMPLETED is unset/true (default on).
// Set FENPOD_APPLY_SKIP_COMPLETED=0 to force every guest package every run.
func ApplySkipCompleted() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_APPLY_SKIP_COMPLETED")))
	if v == "" {
		return true
	}
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func PackageAlwaysRuns(packageID string) bool {
	id := strings.TrimSpace(packageID)
	if workloadhints.AlwaysRun(id) {
		return true
	}
	if strings.HasSuffix(id, "-smoke") || strings.HasSuffix(id, "-smoke-guest") {
		return true
	}
	return false
}

type durableSkipDoc struct {
	Version         int                       `json:"version"`
	GuestGen        string                    `json:"guestGen,omitempty"`
	GuestDeployedAt string                    `json:"guestDeployedAt,omitempty"`
	OK              map[string]durableSkipRow `json:"ok"`
}

type durableSkipRow struct {
	At       string `json:"at"`
	Provider string `json:"provider,omitempty"`
}

func loadDurableSkip(proj *project.Project) durableSkipDoc {
	doc := durableSkipDoc{Version: durableSkipVersion, OK: map[string]durableSkipRow{}}
	path := DurableSkipPath(proj)
	if path == "" {
		return doc
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return doc
	}
	_ = json.Unmarshal(raw, &doc)
	if doc.OK == nil {
		doc.OK = map[string]durableSkipRow{}
	}
	return doc
}

func saveDurableSkip(proj *project.Project, doc durableSkipDoc) {
	path := DurableSkipPath(proj)
	if path == "" {
		return
	}
	doc.Version = durableSkipVersion
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, append(raw, '\n'), 0o644)
}

// RecordDurablePackageOK marks a package as successfully applied for future skips.
func RecordDurablePackageOK(proj *project.Project, packageID, provider string) {
	if proj == nil || PackageAlwaysRuns(packageID) || !ApplySkipCompleted() {
		return
	}
	if env.GuestCheckpointDisable() || DurableRecordingBlocked() {
		return
	}
	doc := loadDurableSkip(proj)
	doc.OK[strings.TrimSpace(packageID)] = durableSkipRow{
		At:       time.Now().UTC().Format(time.RFC3339Nano),
		Provider: provider,
	}
	saveDurableSkip(proj, doc)
}

// ClearDurablePackageOK removes a package from the skip set (e.g. after failure of a dependent).
func ClearDurablePackageOK(proj *project.Project, packageID string) {
	if proj == nil {
		return
	}
	doc := loadDurableSkip(proj)
	delete(doc.OK, strings.TrimSpace(packageID))
	saveDurableSkip(proj, doc)
}

// ClearDurableSkipAll wipes cross-run skip state (required for --from-scratch).
func ClearDurableSkipAll(proj *project.Project) {
	path := DurableSkipPath(proj)
	if path == "" {
		return
	}
	_ = os.Remove(path)
}

// ClearFromScratchApplyState drops host-side apply skip markers so a new guest
// cannot inherit durable-ok / in-run checkpoint from a previous reincarnation.
// Call on every --from-scratch path, including when the VM is already absent.
func ClearFromScratchApplyState(proj *project.Project) {
	if proj == nil {
		return
	}
	ClearDurableSkipAll(proj)
	if path := CheckpointPath(proj); path != "" {
		_ = os.Remove(path)
	}
}

// FilterPackagesSkipCompleted drops packages that succeeded on a prior apply.
// Smoke / deploy / login / sync always remain.
func FilterPackagesSkipCompleted(proj *project.Project, packageIDs []string) (remaining, skipped []string) {
	if !ApplySkipCompleted() || proj == nil || env.GuestCheckpointDisable() {
		return packageIDs, nil
	}
	doc := loadDurableSkip(proj)
	for _, id := range packageIDs {
		if PackageAlwaysRuns(id) || doc.OK[id].At == "" {
			remaining = append(remaining, id)
		} else {
			skipped = append(skipped, id)
		}
	}
	return remaining, skipped
}

// SyncDurableGuestIdentity binds durable-ok to the live guest reincarnation.
// Mismatch (or legacy unbound OK rows) clears skips so a wiped guest cannot
// inherit toolchain skips from a prior disk.
// Returns a human-readable note when skips were cleared (empty if unchanged).
func SyncDurableGuestIdentity(proj *project.Project, guestGen, guestDeployedAt string) string {
	if proj == nil {
		return ""
	}
	guestGen = strings.TrimSpace(guestGen)
	guestDeployedAt = strings.TrimSpace(guestDeployedAt)
	if guestGen == "" && guestDeployedAt == "" {
		return ""
	}
	doc := loadDurableSkip(proj)
	cleared := false
	reason := ""

	if guestGen != "" {
		prevGen := doc.GuestGen
		switch {
		case prevGen == "":
			if len(doc.OK) > 0 {
				doc.OK = map[string]durableSkipRow{}
				cleared = true
				reason = "legacy durable-ok had no guestGen"
			}
			doc.GuestGen = guestGen
		case prevGen != guestGen:
			doc.OK = map[string]durableSkipRow{}
			doc.GuestGen = guestGen
			doc.GuestDeployedAt = ""
			cleared = true
			reason = fmt.Sprintf("guestGen changed (%s → %s)", shortID(prevGen), shortID(guestGen))
		}
	}

	if guestDeployedAt != "" {
		prevDeploy := doc.GuestDeployedAt
		switch {
		case prevDeploy == "":
			doc.GuestDeployedAt = guestDeployedAt
		case prevDeploy != guestDeployedAt:
			doc.OK = map[string]durableSkipRow{}
			doc.GuestDeployedAt = guestDeployedAt
			if guestGen != "" {
				doc.GuestGen = guestGen
			}
			cleared = true
			if reason == "" {
				reason = "guest deploy.deployed_at changed (guest reincarnation)"
			}
		}
	}

	saveDurableSkip(proj, doc)
	if !cleared {
		return ""
	}
	if reason == "" {
		reason = "guest identity mismatch"
	}
	msg := "Cleared durable package skips: " + reason
	fmt.Fprintln(os.Stderr, msg)
	return msg
}

func shortID(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= 12 {
		return s
	}
	return s[:8] + "…"
}
