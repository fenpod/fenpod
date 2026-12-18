package catalog

import (
	"fmt"
	"regexp"
	"strings"
)

var postScriptProviders = map[string]bool{
	"winget":            true,
	"choco_bootstrap":   true,
	"choco":             true,
	"scoop_bootstrap":   true,
	"scoop":             true,
	"exe":               true,
	"msi":               true,
	"zip":               true,
	"portable_zip":      true,
	"guest_url_catalog": true,
}

var safePostScriptNamePattern = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func postScriptProvider(provider string) bool {
	return postScriptProviders[strings.TrimSpace(provider)]
}

func installSpecString(install InstallSpec, key string) string {
	if install == nil {
		return ""
	}
	v, ok := install[key].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(v)
}

func hasPostScript(install InstallSpec) bool {
	if installSpecString(install, "post_script_guest") != "" {
		return true
	}
	return installSpecString(install, "post_script") != ""
}

func safePostScriptGuestName(packageID string) string {
	safe := safePostScriptNamePattern.ReplaceAllString(packageID, "-")
	safe = strings.Trim(safe, "-")
	if safe == "" {
		safe = "pkg"
	}
	return "post-" + safe + ".ps1"
}

func validatePostScriptInstall(install InstallSpec) error {
	if !hasPostScript(install) {
		return nil
	}
	if installSpecString(install, "post_script_guest") == "" && installSpecString(install, "post_script") == "" {
		return fmt.Errorf("post_script must be a non-empty string path")
	}
	if argv := install["post_argv"]; argv != nil {
		if _, ok := argv.([]any); !ok {
			if _, ok2 := argv.([]string); !ok2 {
				return fmt.Errorf("post_argv must be an array of strings")
			}
		}
	}
	if copies := install["post_copy"]; copies != nil {
		if _, ok := copies.([]any); !ok {
			return fmt.Errorf("post_copy must be an array")
		}
	}
	root := installSpecString(install, "post_script_root")
	if root != "" && root != "harness" && root != "workspace" {
		return fmt.Errorf("post_script_root must be harness or workspace")
	}
	return nil
}

func parsePostCopyGuestPaths(install InstallSpec) []string {
	raw, ok := install["post_copy"].([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, item := range raw {
		if rel := postCopyGuestRel(item); rel != "" {
			out = append(out, rel)
		}
	}
	return out
}

func postCopyGuestRel(item any) string {
	switch t := item.(type) {
	case map[string]any:
		if g, ok := t["to"].(string); ok && strings.TrimSpace(g) != "" {
			return strings.ReplaceAll(strings.TrimSpace(g), "\\", "/")
		}
		if g, ok := t["guest"].(string); ok && strings.TrimSpace(g) != "" {
			return strings.ReplaceAll(strings.TrimSpace(g), "\\", "/")
		}
	case []any:
		if len(t) >= 2 {
			if g, ok := t[1].(string); ok {
				return strings.ReplaceAll(strings.TrimSpace(g), "\\", "/")
			}
		}
	}
	return ""
}
