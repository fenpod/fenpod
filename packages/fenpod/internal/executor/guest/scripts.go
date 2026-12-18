package guest

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

const (
	GuestFenpodRoot       = `C:\ProgramData\fenpod`
	GuestFenpodScriptsDir = GuestFenpodRoot + `\scripts`
)

func GuestScriptPathInGuest(scriptFilename string) string {
	return GuestFenpodScriptsDir + `\` + scriptFilename
}

// GuestDeliverPath resolves a catalog copy "to" path on the guest.
// Paths under lib/ land at C:\ProgramData\fenpod\lib\… (Python guest_deliver_target_base);
// everything else is under scripts\.
func GuestDeliverPath(guestRel string) string {
	rel := strings.TrimSpace(strings.ReplaceAll(guestRel, `\`, "/"))
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" {
		return GuestFenpodScriptsDir
	}
	winRel := strings.ReplaceAll(rel, `/`, `\`)
	if strings.HasPrefix(strings.ToLower(rel), "lib/") {
		return GuestFenpodRoot + `\` + winRel
	}
	return GuestFenpodScriptsDir + `\` + winRel
}

func ResolveScriptRoot(proj *project.Project, install map[string]any, harnessRoot string) (string, error) {
	kind := "harness"
	if v, ok := install["script_root"].(string); ok && strings.TrimSpace(v) != "" {
		kind = strings.ToLower(strings.TrimSpace(v))
	}
	switch kind {
	case "workspace":
		if proj == nil {
			return "", fmt.Errorf("guest_script script_root=workspace requires a FenpodProject")
		}
		return filepath.Abs(proj.WorkspaceRoot)
	default:
		if proj != nil {
			return filepath.Abs(proj.HarnessRoot)
		}
		if harnessRoot == "" {
			return "", fmt.Errorf("harness_root required when project is nil")
		}
		return filepath.Abs(harnessRoot)
	}
}

// ParseGuestScriptCopies returns (host_path, guest_rel) pairs.
// guest_rel is slash-normalized; resolve the absolute guest path with GuestDeliverPath.
func ParseGuestScriptCopies(proj *project.Project, install map[string]any, harnessRoot string) ([][2]string, error) {
	raw, ok := install["copy"].([]any)
	if !ok {
		return nil, nil
	}
	base, err := ResolveScriptRoot(proj, install, harnessRoot)
	if err != nil {
		return nil, err
	}
	var out [][2]string
	for _, item := range raw {
		var hostRel, guestRel string
		switch v := item.(type) {
		case map[string]any:
			hostRel = stringAny(v["from"])
			if hostRel == "" {
				hostRel = stringAny(v["host"])
			}
			guestRel = stringAny(v["to"])
			if guestRel == "" {
				guestRel = stringAny(v["guest"])
			}
		case []any:
			if len(v) >= 2 {
				hostRel = stringAny(v[0])
				guestRel = stringAny(v[1])
			}
		default:
			continue
		}
		if hostRel == "" || guestRel == "" {
			continue
		}
		hostP := hostRel
		if !filepath.IsAbs(hostRel) {
			hostP = filepath.Join(base, filepath.FromSlash(strings.ReplaceAll(hostRel, `\`, "/")))
			abs, err := filepath.Abs(hostP)
			if err == nil {
				hostP = abs
			}
		}
		out = append(out, [2]string{hostP, strings.ReplaceAll(guestRel, `\`, "/")})
	}
	return out, nil
}

func stringAny(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

// ResolveGuestScriptHostPath resolves install.script under script_root.
func ResolveGuestScriptHostPath(proj *project.Project, install map[string]any, harnessRoot string) (string, error) {
	rel := stringAny(install["script"])
	if strings.TrimSpace(rel) == "" {
		return "", fmt.Errorf("guest_script install missing 'script' path")
	}
	base, err := ResolveScriptRoot(proj, install, harnessRoot)
	if err != nil {
		return "", err
	}
	p := filepath.Join(base, filepath.FromSlash(strings.ReplaceAll(strings.TrimSpace(rel), `\`, "/")))
	return filepath.Abs(p)
}

// GuestScriptArgv returns install.argv as strings.
func GuestScriptArgv(install map[string]any) []string {
	raw, ok := install["argv"].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, x := range raw {
		out = append(out, fmt.Sprint(x))
	}
	return out
}

// GuestScriptProviders are applied outside fenpod.catalog-plan (Python _GUEST_SCRIPT_PROVIDERS).
var GuestScriptProviders = map[string]bool{
	"guest_script": true, "guest_url_catalog": true,
	"agent_task": true, "agent_upgrade": true,
}

func FilterGuestScriptPackages(packages []catalog.ResolvedPackage) []catalog.ResolvedPackage {
	var out []catalog.ResolvedPackage
	for _, p := range packages {
		if GuestScriptProviders[p.Provider] {
			out = append(out, p)
		}
	}
	return out
}

// FilterGuestScriptPackagesByID keeps only the given package IDs (order preserved).
// When ids is empty, packages is returned unchanged.
func FilterGuestScriptPackagesByID(packages []catalog.ResolvedPackage, ids []string) []catalog.ResolvedPackage {
	if len(ids) == 0 {
		return packages
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var out []catalog.ResolvedPackage
	for _, p := range packages {
		if want[p.PackageID] {
			out = append(out, p)
		}
	}
	return out
}
