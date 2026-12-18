package guest

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

const postScriptKey = "post_script"

var postScriptSafeRe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func HasPostScript(install map[string]any) bool {
	raw, ok := install[postScriptKey].(string)
	return ok && strings.TrimSpace(raw) != ""
}

func PostScriptArgv(install map[string]any) []string {
	raw, ok := install["post_argv"].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, x := range raw {
		out = append(out, fmt.Sprint(x))
	}
	return out
}

func ValidatePostScriptInstall(install map[string]any) []string {
	if !HasPostScript(install) {
		return nil
	}
	var errors []string
	raw, ok := install[postScriptKey].(string)
	if !ok || strings.TrimSpace(raw) == "" {
		errors = append(errors, "post_script must be a non-empty string path")
	}
	if argv, present := install["post_argv"]; present {
		if _, ok := argv.([]any); !ok {
			// also accept []string from typed maps
			if _, ok := argv.([]string); !ok {
				errors = append(errors, "post_argv must be an array of strings")
			}
		}
	}
	if copies, present := install["post_copy"]; present {
		if _, ok := copies.([]any); !ok {
			if _, ok := copies.([]string); !ok {
				errors = append(errors, "post_copy must be an array")
			}
		}
	}
	if root, present := install["post_script_root"]; present && root != nil {
		s, ok := root.(string)
		if !ok || (s != "harness" && s != "workspace") {
			errors = append(errors, "post_script_root must be harness or workspace")
		}
	}
	return errors
}

func SafePostScriptGuestName(packageID string) string {
	safe := strings.Trim(postScriptSafeRe.ReplaceAllString(packageID, "-"), "-")
	if safe == "" {
		safe = "pkg"
	}
	return "post-" + safe + ".ps1"
}

func ResolvePostScriptHostPath(proj *project.Project, install map[string]any, harnessRoot string) (string, error) {
	rel, ok := install[postScriptKey].(string)
	if !ok || strings.TrimSpace(rel) == "" {
		return "", fmt.Errorf("install missing %q", postScriptKey)
	}
	rootKind := "harness"
	if v, ok := install["post_script_root"].(string); ok && v != "" {
		rootKind = v
	} else if v, ok := install["script_root"].(string); ok && v != "" {
		rootKind = v
	}
	rootInstall := map[string]any{"script_root": rootKind}
	base, err := ResolveScriptRoot(proj, rootInstall, harnessRoot)
	if err != nil {
		return "", err
	}
	p := filepath.Join(base, filepath.FromSlash(strings.ReplaceAll(strings.TrimSpace(rel), `\`, "/")))
	return filepath.Abs(p)
}

func ParsePostScriptCopies(proj *project.Project, install map[string]any, harnessRoot string) ([][2]string, error) {
	raw, ok := install["post_copy"].([]any)
	if !ok {
		return nil, nil
	}
	rootKind := "harness"
	if v, ok := install["post_script_root"].(string); ok && v != "" {
		rootKind = v
	} else if v, ok := install["script_root"].(string); ok && v != "" {
		rootKind = v
	}
	pseudo := map[string]any{"script_root": rootKind, "copy": raw}
	return ParseGuestScriptCopies(proj, pseudo, harnessRoot)
}

// EnrichCatalogPlanPostScripts mutates plan steps: sets post_script_guest; returns host→guest copies.
func EnrichCatalogPlanPostScripts(plan map[string]any, proj *project.Project, harnessRoot string) ([][2]string, error) {
	steps, ok := plan["steps"].([]any)
	if !ok {
		// also accept []map[string]any from BuildGuestCatalogPlan
		typed, ok2 := plan["steps"].([]map[string]any)
		if !ok2 {
			return nil, nil
		}
		anySteps := make([]any, len(typed))
		for i, s := range typed {
			anySteps[i] = s
		}
		plan["steps"] = anySteps
		steps = anySteps
	}
	var copies [][2]string
	for _, stepAny := range steps {
		step, ok := stepAny.(map[string]any)
		if !ok {
			continue
		}
		install, ok := step["install"].(map[string]any)
		if !ok || !HasPostScript(install) {
			continue
		}
		pkgID := "step"
		if id, ok := step["package_id"].(string); ok && id != "" {
			pkgID = id
		}
		guestName := SafePostScriptGuestName(pkgID)
		hostScript, err := ResolvePostScriptHostPath(proj, install, harnessRoot)
		if err != nil {
			return nil, err
		}
		copies = append(copies, [2]string{hostScript, guestName})
		enriched := cloneMap(install)
		enriched["post_script_guest"] = GuestScriptPathInGuest(guestName)
		extra, err := ParsePostScriptCopies(proj, install, harnessRoot)
		if err != nil {
			return nil, err
		}
		for _, pair := range extra {
			copies = append(copies, [2]string{pair[0], strings.ReplaceAll(pair[1], `\`, "/")})
		}
		step["install"] = enriched
	}
	return copies, nil
}

func PostScriptCopyDestination() string {
	return GuestFenpodScriptsDir
}

func CopyPostScriptFilesToDir(copies [][2]string, destDir string) []string {
	var errors []string
	for _, pair := range copies {
		hostP, guestRel := pair[0], strings.ReplaceAll(pair[1], `\`, "/")
		dest := filepath.Join(destDir, filepath.FromSlash(guestRel))
		st, err := os.Stat(hostP)
		if err != nil || st.IsDir() {
			errors = append(errors, "post_script missing on host: "+hostP)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			errors = append(errors, err.Error())
			continue
		}
		if err := copyFile(hostP, dest); err != nil {
			errors = append(errors, err.Error())
		}
	}
	return errors
}

func CollectPostScriptCopiesFromPlans(plans []map[string]any, proj *project.Project, harnessRoot string) ([][2]string, error) {
	seen := map[string]bool{}
	var out [][2]string
	for _, plan := range plans {
		copies, err := EnrichCatalogPlanPostScripts(plan, proj, harnessRoot)
		if err != nil {
			return nil, err
		}
		for _, pair := range copies {
			if seen[pair[1]] {
				continue
			}
			seen[pair[1]] = true
			out = append(out, pair)
		}
	}
	return out, nil
}

func cloneMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
