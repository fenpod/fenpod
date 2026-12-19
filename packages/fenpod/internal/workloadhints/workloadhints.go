// Package workloadhints holds per-package apply hints. A project declares them in
// the "hints" section of its catalog merge file (see Section); the apply step
// consults them instead of hard-coding any project's package IDs.
package workloadhints

import (
	"strings"
	"sync"
)

var (
	mu             sync.RWMutex
	overlapWithVS  = map[string]bool{}
	visualStudio   = map[string]bool{"visual-studio": true}
	alwaysRun      = map[string]bool{}
	liveLogTails   = map[string][]string{}
	diagnosticLogs []string
	repoZipHints   = map[string]string{}
)

func norm(id string) string { return strings.ToLower(strings.TrimSpace(id)) }

// RegisterOverlapSafeWithVisualStudio marks package IDs that may run while Visual Studio installs.
func RegisterOverlapSafeWithVisualStudio(ids ...string) {
	mu.Lock()
	defer mu.Unlock()
	for _, id := range ids {
		overlapWithVS[norm(id)] = true
	}
}

// OverlapSafeWithVisualStudio reports whether id was registered as VS-overlap safe.
func OverlapSafeWithVisualStudio(id string) bool {
	mu.RLock()
	defer mu.RUnlock()
	return overlapWithVS[norm(id)]
}

// RegisterVisualStudioPackage marks package IDs that install Visual Studio.
func RegisterVisualStudioPackage(ids ...string) {
	mu.Lock()
	defer mu.Unlock()
	for _, id := range ids {
		visualStudio[norm(id)] = true
	}
}

// IsVisualStudioPackage reports whether id was registered as a Visual Studio install.
func IsVisualStudioPackage(id string) bool {
	mu.RLock()
	defer mu.RUnlock()
	return visualStudio[norm(id)]
}

// RegisterAlwaysRun marks package IDs that re-run on every apply (never durable-skipped).
func RegisterAlwaysRun(ids ...string) {
	mu.Lock()
	defer mu.Unlock()
	for _, id := range ids {
		alwaysRun[strings.TrimSpace(id)] = true
	}
}

// AlwaysRun reports whether id was registered with RegisterAlwaysRun.
func AlwaysRun(id string) bool {
	mu.RLock()
	defer mu.RUnlock()
	return alwaysRun[strings.TrimSpace(id)]
}

// RegisterLiveLogTails sets guest log paths tailed while package id runs.
func RegisterLiveLogTails(id string, guestPaths ...string) {
	mu.Lock()
	defer mu.Unlock()
	liveLogTails[strings.TrimSpace(id)] = append([]string(nil), guestPaths...)
}

// LiveLogTails returns the guest log paths registered for package id.
func LiveLogTails(id string) []string {
	mu.RLock()
	defer mu.RUnlock()
	return append([]string(nil), liveLogTails[strings.TrimSpace(id)]...)
}

// RegisterDiagnosticLogs adds guest log file names (under the Fenpod log root) to "logs --all".
func RegisterDiagnosticLogs(names ...string) {
	mu.Lock()
	defer mu.Unlock()
	for _, name := range names {
		known := false
		for _, have := range diagnosticLogs {
			if have == name {
				known = true
				break
			}
		}
		if !known && strings.TrimSpace(name) != "" {
			diagnosticLogs = append(diagnosticLogs, name)
		}
	}
}

// DiagnosticLogs returns the registered extra log file names.
func DiagnosticLogs() []string {
	mu.RLock()
	defer mu.RUnlock()
	return append([]string(nil), diagnosticLogs...)
}

// RegisterRepoZipHint sets the remediation hint shown when a host repo zip is missing.
func RegisterRepoZipHint(zipBase, hint string) {
	mu.Lock()
	defer mu.Unlock()
	repoZipHints[zipBase] = hint
}

// RepoZipHint returns the hint registered for zipBase, if any.
func RepoZipHint(zipBase string) (string, bool) {
	mu.RLock()
	defer mu.RUnlock()
	h, ok := repoZipHints[zipBase]
	return h, ok
}
