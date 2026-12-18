package project

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

var workspaceIDRE = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,48}[a-z0-9])?$`)

type Dependency struct {
	Path        string
	WorkspaceID string
}

func NormalizeWorkspaceID(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	re := regexp.MustCompile(`[^a-z0-9]+`)
	s = strings.Trim(re.ReplaceAllString(s, "-"), "-")
	if s == "" || !workspaceIDRE.MatchString(s) {
		return "", failf("workspace id must be 1–50 chars, lowercase letters, digits, and hyphens (not leading/trailing hyphen)")
	}
	return s, nil
}

func parseProjectDependencies(data map[string]any, workspaceAbs string) ([]Dependency, error) {
	depsTbl := asTable(data["dependencies"])
	raw := depsTbl["projects"]
	if raw == nil {
		return nil, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, failf("[dependencies].projects must be an array")
	}
	var out []Dependency
	seen := map[string]struct{}{}
	for i, item := range list {
		depRoot, err := parseDepPath(item, workspaceAbs, i)
		if err != nil {
			return nil, err
		}
		tomlPath := filepath.Join(depRoot, ConfigFile)
		if st, err := os.Stat(tomlPath); err != nil || st.IsDir() {
			return nil, failf("[dependencies].projects[%d] %s is missing %s", i, depRoot, ConfigFile)
		}
		if _, ok := seen[depRoot]; ok {
			return nil, failf("duplicate [dependencies].projects entry: %s", depRoot)
		}
		seen[depRoot] = struct{}{}
		wsID := ""
		rawTOML, err := os.ReadFile(tomlPath)
		if err == nil {
			var depData map[string]any
			if err := toml.Unmarshal(rawTOML, &depData); err == nil {
				wsTbl := asTable(depData["workspace"])
				if id, ok := wsTbl["id"].(string); ok && strings.TrimSpace(id) != "" {
					wsID = strings.TrimSpace(id)
				}
			}
		}
		out = append(out, Dependency{Path: depRoot, WorkspaceID: wsID})
	}
	return out, nil
}

func parseDepPath(item any, workspaceAbs string, index int) (string, error) {
	field := fmt.Sprintf("[dependencies].projects[%d]", index)
	switch v := item.(type) {
	case string:
		raw := strings.TrimSpace(v)
		if raw == "" {
			return "", failf("%s entry must not be empty", field)
		}
		return absDep(raw, workspaceAbs)
	case map[string]any:
		pathRaw, _ := v["path"].(string)
		if strings.TrimSpace(pathRaw) == "" {
			return "", failf("%s table entry requires path", field)
		}
		return parseDepPath(pathRaw, workspaceAbs, index)
	default:
		return "", failf("%s entries must be strings or tables with path", field)
	}
}

func absDep(raw, workspaceAbs string) (string, error) {
	if filepath.IsAbs(raw) {
		return filepath.Abs(raw)
	}
	return filepath.Abs(filepath.Join(workspaceAbs, raw))
}

func catalogMergePathsFromTOMLFile(tomlPath, workspaceAbs string) ([]string, error) {
	raw, err := os.ReadFile(tomlPath)
	if err != nil {
		return nil, failf("invalid TOML in %s: %v", tomlPath, err)
	}
	var data map[string]any
	if err := toml.Unmarshal(raw, &data); err != nil {
		return nil, failf("invalid TOML in %s: %v", tomlPath, err)
	}
	return catalogMergeFromTable(asTable(data["catalog"]), workspaceAbs)
}

func resolveCatalogMergePaths(workspaceAbs, tomlPath string, own []string, deps []Dependency) ([]string, error) {
	visited := map[string]struct{}{}
	var ordered []string
	var walk func(depRoot string) error
	walk = func(depRoot string) error {
		resolved, err := filepath.Abs(depRoot)
		if err != nil {
			return err
		}
		if _, ok := visited[resolved]; ok {
			return failf("circular [dependencies].projects involving %s", resolved)
		}
		visited[resolved] = struct{}{}
		depTOML := filepath.Join(resolved, ConfigFile)
		if st, err := os.Stat(depTOML); err != nil || st.IsDir() {
			return failf("dependency project missing %s: %s", ConfigFile, resolved)
		}
		raw, err := os.ReadFile(depTOML)
		if err != nil {
			return err
		}
		var depData map[string]any
		if err := toml.Unmarshal(raw, &depData); err != nil {
			return failf("dependency root must be a table: %s", depTOML)
		}
		nested, err := parseProjectDependencies(depData, resolved)
		if err != nil {
			return err
		}
		for _, dep := range nested {
			if err := walk(dep.Path); err != nil {
				return err
			}
		}
		merges, err := catalogMergePathsFromTOMLFile(depTOML, resolved)
		if err != nil {
			return err
		}
		for _, p := range merges {
			if !containsPath(ordered, p) {
				ordered = append(ordered, p)
			}
		}
		return nil
	}
	for _, dep := range deps {
		if err := walk(dep.Path); err != nil {
			return nil, err
		}
	}
	for _, p := range own {
		if !containsPath(ordered, p) {
			ordered = append(ordered, p)
		}
	}
	wsAbs, _ := filepath.Abs(workspaceAbs)
	if _, ok := visited[wsAbs]; ok && len(deps) > 0 {
		return nil, failf("circular [dependencies].projects: project depends on itself")
	}
	return ordered, nil
}

func containsPath(list []string, p string) bool {
	for _, x := range list {
		if x == p {
			return true
		}
	}
	return false
}
