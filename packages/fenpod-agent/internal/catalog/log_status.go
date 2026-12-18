package catalog

import (
	"os"
	"regexp"
	"strings"
)

var (
	stepHeaderRe = regexp.MustCompile(`=== step \d+/\d+ (\S+) \((\w+)\)`)
	errorStepRe  = regexp.MustCompile(`^ERROR ([^\s:]+)`)
	skipStepRe   = regexp.MustCompile(`^skip (\S+)`)
)

// LogStepStatus maps package_id to coarse status from a catalog plan install log.
// Values: installed, failed, skipped.
func LogStepStatuses(logPath string) map[string]string {
	b, err := os.ReadFile(logPath)
	if err != nil {
		return nil
	}
	result := map[string]string{}
	current := ""
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if m := stepHeaderRe.FindStringSubmatch(line); len(m) >= 2 {
			current = m[1]
			continue
		}
		if current == "" {
			continue
		}
		if skipStepRe.MatchString(line) || strings.Contains(line, current+" finished (skipped)") {
			result[current] = "skipped"
			continue
		}
		if m := errorStepRe.FindStringSubmatch(line); len(m) >= 2 && m[1] == current {
			result[current] = "failed"
			continue
		}
		if strings.Contains(line, current+" finished (ok)") || strings.Contains(line, "winget ok: "+current) {
			result[current] = "installed"
		}
	}
	return result
}

// LogStepEntry is one step line from a catalog install log.
type LogStepEntry struct {
	PackageID string
	Provider  string
	Status    string
}

// LogStepEntries returns ordered steps parsed from a catalog plan install log.
func LogStepEntries(logPath string) []LogStepEntry {
	statuses := LogStepStatuses(logPath)
	b, err := os.ReadFile(logPath)
	if err != nil {
		return nil
	}
	var out []LogStepEntry
	seen := map[string]bool{}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if m := stepHeaderRe.FindStringSubmatch(line); len(m) == 3 {
			pkg := m[1]
			if seen[pkg] {
				continue
			}
			seen[pkg] = true
			st := statuses[pkg]
			if st == "" {
				st = "pending"
			}
			out = append(out, LogStepEntry{PackageID: pkg, Provider: m[2], Status: st})
		}
	}
	return out
}
