// Package protocol is the shared host↔guest wire-version registry.
//
// Bump rules:
//   - Integer fields: +1 on breaking wire changes; additive JSON fields keep the same int.
//   - MinAgentVersion: raise when the host requires an agent that speaks a newer protocol set.
//   - HTTPAPI tracks the /vN URL prefix (currently /v1).
//
// Missing "protocols" on /v1/info is treated as Current() (pre-registry agents = set 1).
package protocol

import (
	"fmt"
	"strconv"
	"strings"
)

// HTTPAPI is the agent REST URL major version (/v1/…).
const HTTPAPI = 1

// Document / event schema majors (keep in sync with progress/handoff/catalog packages).
const (
	Progress    = 1
	Handoff     = 1
	CatalogPlan = 1
	Transfer    = 1
	TaskPolicy  = 1
)

// MinAgentVersion is the lowest agent semver the host will automate against.
// Pre-registry agents at this version are accepted with implicit Current() protocols.
const MinAgentVersion = "0.1.0"

// Versions is the protocol set advertised by the agent and required by the host.
type Versions struct {
	HTTP        int `json:"http"`
	Progress    int `json:"progress"`
	Handoff     int `json:"handoff"`
	CatalogPlan int `json:"catalog_plan"`
	Transfer    int `json:"transfer"`
	TaskPolicy  int `json:"task_policy"`
}

// Current returns the protocol set this fenpod-core revision speaks.
func Current() Versions {
	return Versions{
		HTTP:        HTTPAPI,
		Progress:    Progress,
		Handoff:     Handoff,
		CatalogPlan: CatalogPlan,
		Transfer:    Transfer,
		TaskPolicy:  TaskPolicy,
	}
}

// Map returns a JSON-object form for /v1/info and /v1/health.
func (v Versions) Map() map[string]int {
	return map[string]int{
		"http":         v.HTTP,
		"progress":     v.Progress,
		"handoff":      v.Handoff,
		"catalog_plan": v.CatalogPlan,
		"transfer":     v.Transfer,
		"task_policy":  v.TaskPolicy,
	}
}

// ParseVersions reads a protocols object from /v1/info (map[string]any).
// ok=false when the field is absent or empty (caller should use Current() for legacy agents).
func ParseVersions(raw any) (Versions, bool) {
	m, ok := raw.(map[string]any)
	if !ok || len(m) == 0 {
		return Versions{}, false
	}
	v := Versions{
		HTTP:        intFrom(m, "http"),
		Progress:    intFrom(m, "progress"),
		Handoff:     intFrom(m, "handoff"),
		CatalogPlan: intFrom(m, "catalog_plan"),
		Transfer:    intFrom(m, "transfer"),
		TaskPolicy:  intFrom(m, "task_policy"),
	}
	// At least one known key must be present.
	if v.HTTP == 0 && v.Progress == 0 && v.Handoff == 0 &&
		v.CatalogPlan == 0 && v.Transfer == 0 && v.TaskPolicy == 0 {
		return Versions{}, false
	}
	return v, true
}

func intFrom(m map[string]any, key string) int {
	x, ok := m[key]
	if !ok || x == nil {
		return 0
	}
	switch t := x.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case int64:
		return int(t)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(t))
		return n
	default:
		return 0
	}
}

// Check reports whether agentVersion + agentProtocols satisfy the host Current() set
// and MinAgentVersion. Legacy agents (no protocols object) are treated as Current().
func Check(agentVersion string, agentProtocols any) error {
	return CheckAgainst(agentVersion, agentProtocols, Current(), MinAgentVersion)
}

// CheckAgainst is Check with an explicit required protocol set and minimum agent version (tests / future pins).
func CheckAgainst(agentVersion string, agentProtocols any, want Versions, minAgent string) error {
	if err := RequireAgentVersion(agentVersion, minAgent); err != nil {
		return err
	}
	got, ok := ParseVersions(agentProtocols)
	if !ok {
		// Pre-registry agent: same wire set as Current() at the time it shipped.
		return nil
	}
	var mismatches []string
	check := func(name string, have, need int) {
		if have == 0 {
			// Omitted key: treat as host requirement (additive advertisement).
			have = need
		}
		if have < need {
			mismatches = append(mismatches, fmt.Sprintf("%s have=%d need>=%d", name, have, need))
		}
	}
	check("http", got.HTTP, want.HTTP)
	check("progress", got.Progress, want.Progress)
	check("handoff", got.Handoff, want.Handoff)
	check("catalog_plan", got.CatalogPlan, want.CatalogPlan)
	check("transfer", got.Transfer, want.Transfer)
	check("task_policy", got.TaskPolicy, want.TaskPolicy)
	if len(mismatches) == 0 {
		return nil
	}
	return fmt.Errorf(
		"guest agent protocol incompatible (agent %s): %s — rebuild/replace fenpod-agent (host needs %v)",
		strings.TrimSpace(agentVersion), strings.Join(mismatches, "; "), want.Map(),
	)
}

// RequireAgentVersion ensures agentSemver >= minSemver (major.minor.patch, pre-release ignored).
func RequireAgentVersion(agentSemver, minSemver string) error {
	agentSemver = strings.TrimSpace(agentSemver)
	minSemver = strings.TrimSpace(minSemver)
	if agentSemver == "" {
		return fmt.Errorf("guest agent version missing from /v1/info — cannot verify MinAgentVersion %s", minSemver)
	}
	if CompareSemver(agentSemver, minSemver) < 0 {
		return fmt.Errorf(
			"guest agent version %s below minimum %s — upgrade fenpod-agent (rebuild provisioning ISO or agent-upgrade)",
			agentSemver, minSemver,
		)
	}
	return nil
}

// CompareSemver returns -1 if a<b, 0 if a==b, 1 if a>b.
// Only the leading major.minor.patch digits are compared; suffixes after '-' or '+' are ignored.
func CompareSemver(a, b string) int {
	ap := semverTriple(a)
	bp := semverTriple(b)
	for i := 0; i < 3; i++ {
		if ap[i] < bp[i] {
			return -1
		}
		if ap[i] > bp[i] {
			return 1
		}
	}
	return 0
}

func semverTriple(s string) [3]int {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		n, _ := strconv.Atoi(parts[i])
		out[i] = n
	}
	return out
}
