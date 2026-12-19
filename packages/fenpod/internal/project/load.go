package project

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod/internal/workloadhints"
)

const ConfigFile = "fenpod.toml"

var shareName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

var knownDeployKinds = map[string]struct{}{
	"dev-minimal":  {},
	"guest-recipe": {},
	"host-check":   {},
	"host-pytest":  {},
	"host-script":  {},
}

type DeployStep struct {
	Kind   string
	Recipe string
}

type Project struct {
	WorkspaceRoot             string
	HarnessRoot               string
	ShareHarness              string
	ShareWorkspace            string
	DeploySteps               []DeployStep
	WorkspaceID               string
	VMName                    string
	TOMLPath                  string
	StateFile                 string
	CatalogMergePaths         []string
	Dependencies              []Dependency
	NATForwards               []NatRule
	NetworkIncludeStandardNAT bool
}

func (p Project) DualRoot() bool {
	h, _ := filepath.Abs(p.HarnessRoot)
	w, _ := filepath.Abs(p.WorkspaceRoot)
	return h != w
}

type ValidationError struct {
	Msg string
}

func (e *ValidationError) Error() string { return e.Msg }

func failf(format string, args ...any) error {
	return &ValidationError{Msg: fmt.Sprintf(format, args...)}
}

func DiscoverConfig(start, name string) string {
	if name == "" {
		name = ConfigFile
	}
	info, err := os.Stat(start)
	cur := start
	if err == nil && !info.IsDir() {
		cur = filepath.Dir(start)
	}
	for {
		cand := filepath.Join(cur, name)
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return ""
		}
		cur = parent
	}
}

func LoadForCLI(path string) (Project, error) {
	p, err := filepath.Abs(path)
	if err != nil {
		return Project{}, err
	}
	st, err := os.Stat(p)
	if err != nil {
		return Project{}, failf("Not a directory or project config file: %s", p)
	}
	if !st.IsDir() {
		if filepath.Base(p) != ConfigFile {
			return Project{}, failf("Expected a directory or %s file path, got: %s", ConfigFile, p)
		}
		return Load(filepath.Dir(p), p)
	}
	if st, err := os.Stat(filepath.Join(p, ConfigFile)); err == nil && !st.IsDir() {
		return Load(p, "")
	}
	found := DiscoverConfig(p, ConfigFile)
	if found == "" {
		return Project{}, failf(
			"No %s under %s or its parents; pass the workspace root that contains %s or set FENPOD_PROJECT_DIR.",
			ConfigFile, p, ConfigFile,
		)
	}
	return Load(filepath.Dir(found), found)
}

func Load(workspaceRoot, tomlPath string) (Project, error) {
	ws, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return Project{}, err
	}
	info, err := os.Stat(ws)
	if err != nil || !info.IsDir() {
		return Project{}, failf("workspace root is not a directory: %s", ws)
	}
	tpath := tomlPath
	if tpath == "" {
		tpath = filepath.Join(ws, ConfigFile)
	}
	if st, err := os.Stat(tpath); err != nil || st.IsDir() {
		return Project{}, failf("missing project file (%s): %s", ConfigFile, ws)
	}
	raw, err := os.ReadFile(tpath)
	if err != nil {
		return Project{}, err
	}
	var data map[string]any
	if err := toml.Unmarshal(raw, &data); err != nil {
		return Project{}, failf("invalid TOML in %s: %v", tpath, err)
	}
	schema := data["fenpod_schema"]
	if schema == nil {
		schema = data["fenpod-schema"]
	}
	if asInt(schema) != 1 {
		return Project{}, failf("fenpod_schema must be 1")
	}
	harnessTbl := asTable(data["harness"])
	workspaceTbl := asTable(data["workspace"])
	sharesTbl := asTable(data["shares"])
	vmTbl := asTable(data["vm"])
	deployTbl := asTable(data["deploy"])
	stateTbl := asTable(data["state"])
	catalogTbl := asTable(data["catalog"])
	networkTbl := asTable(data["network"])

	wsRel := "."
	if v, ok := workspaceTbl["root"].(string); ok {
		wsRel = v
	}
	workspaceAbs, err := filepath.Abs(filepath.Join(ws, wsRel))
	if err != nil {
		return Project{}, err
	}
	if st, err := os.Stat(workspaceAbs); err != nil || !st.IsDir() {
		return Project{}, failf("[workspace].root resolves to missing dir: %s", workspaceAbs)
	}

	harnessAbs, err := resolveHarness(ws, harnessTbl)
	if err != nil {
		return Project{}, err
	}
	marker := filepath.Join(harnessAbs, paths.WindowsVMRelpath(), paths.ImageManifestJSONName)
	if _, err := os.Stat(marker); err != nil {
		return Project{}, failf("harness root missing image manifest (expected %s); check [harness].root", marker)
	}

	shH := "fenpod"
	shW := "project"
	if v, ok := sharesTbl["harness"].(string); ok && v != "" {
		shH = v
	}
	if v, ok := sharesTbl["workspace"].(string); ok && v != "" {
		shW = v
	}
	if !shareName.MatchString(shH) {
		return Project{}, failf("[shares].harness must match [A-Za-z0-9_-]{1,64}")
	}
	if !shareName.MatchString(shW) {
		return Project{}, failf("[shares].workspace must match [A-Za-z0-9_-]{1,64}")
	}
	dual := absEq(harnessAbs, workspaceAbs)
	dual = !dual
	if dual && shH == shW {
		return Project{}, failf("dual-share mode requires distinct [shares].harness and .workspace")
	}
	if !dual {
		shW = shH
	}

	var steps []DeployStep
	switch rawSteps := deployTbl["steps"].(type) {
	case []any:
		for i, item := range rawSteps {
			step, err := parseDeployStep(i, asTable(item))
			if err != nil {
				return Project{}, err
			}
			steps = append(steps, step)
		}
	case []map[string]any:
		for i, item := range rawSteps {
			step, err := parseDeployStep(i, item)
			if err != nil {
				return Project{}, err
			}
			steps = append(steps, step)
		}
	}

	stateFile := ""
	if raw, ok := stateTbl["file"].(string); ok && strings.TrimSpace(raw) != "" {
		sf := strings.TrimSpace(raw)
		if filepath.IsAbs(sf) {
			stateFile = sf
		} else {
			stateFile, _ = filepath.Abs(filepath.Join(workspaceAbs, sf))
		}
	}

	vmName, _ := vmTbl["name"].(string)
	vmName = strings.TrimSpace(vmName)

	wsID := ""
	if raw, ok := workspaceTbl["id"].(string); ok && strings.TrimSpace(raw) != "" {
		id, err := NormalizeWorkspaceID(raw)
		if err != nil {
			return Project{}, failf("[workspace].id: %s", err.Error())
		}
		wsID = id
	}

	ownMerge, err := catalogMergeFromTable(catalogTbl, workspaceAbs)
	if err != nil {
		return Project{}, err
	}
	deps, err := parseProjectDependencies(data, workspaceAbs)
	if err != nil {
		return Project{}, err
	}
	mergePaths, err := resolveCatalogMergePaths(workspaceAbs, tpath, ownMerge, deps)
	if err != nil {
		return Project{}, err
	}
	if err := workloadhints.LoadCatalogMergeFiles(mergePaths); err != nil {
		return Project{}, failf("%s", err.Error())
	}
	natForwards, includeStandard, err := parseNetworkForwards(networkTbl)
	if err != nil {
		return Project{}, err
	}

	return Project{
		WorkspaceRoot:             workspaceAbs,
		HarnessRoot:               harnessAbs,
		ShareHarness:              shH,
		ShareWorkspace:            shW,
		DeploySteps:               steps,
		WorkspaceID:               wsID,
		VMName:                    vmName,
		TOMLPath:                  tpath,
		StateFile:                 stateFile,
		CatalogMergePaths:         mergePaths,
		Dependencies:              deps,
		NATForwards:               natForwards,
		NetworkIncludeStandardNAT: includeStandard,
	}, nil
}

func catalogMergeFromTable(catalogTbl map[string]any, workspaceAbs string) ([]string, error) {
	raw := catalogTbl["merge"]
	if raw == nil {
		return nil, nil
	}
	var items []string
	switch v := raw.(type) {
	case string:
		if strings.TrimSpace(v) != "" {
			items = []string{v}
		}
	case []any:
		for _, item := range v {
			s, ok := item.(string)
			if !ok || strings.TrimSpace(s) == "" {
				continue
			}
			items = append(items, s)
		}
	default:
		return nil, failf("[catalog].merge must be a string or array of strings")
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		p := strings.TrimSpace(item)
		if !filepath.IsAbs(p) {
			abs, err := filepath.Abs(filepath.Join(workspaceAbs, p))
			if err != nil {
				return nil, err
			}
			p = abs
		}
		out = append(out, p)
	}
	return out, nil
}

func parseDeployStep(i int, m map[string]any) (DeployStep, error) {
	kind, _ := m["kind"].(string)
	if kind == "" {
		return DeployStep{}, failf("deploy.steps[%d].kind required", i)
	}
	if _, ok := knownDeployKinds[kind]; !ok {
		return DeployStep{}, failf("unknown deploy.steps[%d].kind %q", i, kind)
	}
	recipe, _ := m["recipe"].(string)
	if (kind == "guest-recipe" || kind == "host-script") && recipe == "" {
		return DeployStep{}, failf("deploy.steps[%d].recipe required for %s", i, kind)
	}
	return DeployStep{Kind: kind, Recipe: recipe}, nil
}

func resolveHarness(ws string, harnessTbl map[string]any) (string, error) {
	if envH := strings.TrimSpace(env.Get("ROOT")); envH != "" {
		return filepath.Abs(envH)
	}
	if fromEnv := paths.HarnessRootFromEnv(); fromEnv != "" {
		return fromEnv, nil
	}
	if root, ok := harnessTbl["root"].(string); ok && strings.TrimSpace(root) != "" {
		raw := strings.TrimSpace(root)
		if filepath.IsAbs(raw) {
			return filepath.Abs(raw)
		}
		return filepath.Abs(filepath.Join(ws, raw))
	}
	if found := paths.FindHarnessRootNear(ws); found != "" {
		return found, nil
	}
	return "", failf(
		"could not find harness (image-manifest.json); set [harness].root in fenpod.toml or FENPOD_HARNESS_ROOT",
	)
}

func asTable(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func asInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

func absEq(a, b string) bool {
	aa, _ := filepath.Abs(a)
	bb, _ := filepath.Abs(b)
	return aa == bb
}
