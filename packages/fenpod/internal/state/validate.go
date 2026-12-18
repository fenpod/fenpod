package state

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"

	_ "embed"
)

//go:embed schema/state-v1.schema.json
var embeddedSchema []byte

const schemaResource = "https://fenpod.local/schema/state-v1.json"

func DefaultSchemaPath() (string, error) {
	root, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "packages", "fenpod", "share", "schema", "state-v1.schema.json"), nil
}

func LoadDocument(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(path))
	var doc any
	switch ext {
	case ".yaml", ".yml":
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return nil, err
		}
		doc = stringifyYAMLKeys(doc)
	case ".json":
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("Unsupported state file extension (use .json, .yaml, .yml): %s", path)
	}
	m, ok := doc.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("State document must parse to a JSON object at the root")
	}
	return m, nil
}

func stringifyYAMLKeys(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[k] = stringifyYAMLKeys(val)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[fmt.Sprint(k)] = stringifyYAMLKeys(val)
		}
		return out
	case []any:
		for i, item := range t {
			t[i] = stringifyYAMLKeys(item)
		}
		return t
	default:
		return v
	}
}

func compiledSchema() (*jsonschema.Schema, error) {
	compiler := jsonschema.NewCompiler()
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(embeddedSchema))
	if err != nil {
		return nil, err
	}
	if err := compiler.AddResource(schemaResource, inst); err != nil {
		return nil, err
	}
	return compiler.Compile(schemaResource)
}

func ValidateDocument(path string) (bool, string) {
	sch, err := compiledSchema()
	if err != nil {
		return false, err.Error()
	}
	doc, err := LoadDocument(path)
	if err != nil {
		return false, err.Error()
	}
	if err := sch.Validate(doc); err != nil {
		return false, "Schema validation failed: " + err.Error()
	}
	return true, "OK"
}

func BuildConvergencePreview(doc map[string]any) map[string]any {
	raw, ok := doc["phases"].([]any)
	if !ok {
		return map[string]any{
			"version":  1,
			"executor": "not_implemented",
			"phases":   []any{},
			"note":     "phases missing or not a list",
		}
	}
	phasesOut := []any{}
	for _, item := range raw {
		p, ok := item.(map[string]any)
		if !ok {
			continue
		}
		pid := p["id"]
		if pid == nil {
			continue
		}
		var stList []any
		if steps, ok := p["steps"].([]any); ok {
			stList = steps
		}
		if len(stList) == 0 {
			phasesOut = append(phasesOut, map[string]any{
				"id":     fmt.Sprint(pid),
				"status": "noop",
				"detail": "no_steps_in_phase",
				"steps":  []any{},
			})
			continue
		}
		stepRows := []any{}
		for i, st := range stList {
			m, ok := st.(map[string]any)
			if !ok {
				stepRows = append(stepRows, map[string]any{
					"index":  i,
					"status": "invalid",
					"detail": "step_not_object",
				})
				continue
			}
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			stepRows = append(stepRows, map[string]any{
				"index":  i,
				"status": "pending_unsupported",
				"kind":   m["kind"],
				"keys":   sortedStrings(keys),
			})
		}
		phasesOut = append(phasesOut, map[string]any{
			"id":     fmt.Sprint(pid),
			"status": "pending",
			"steps":  stepRows,
		})
	}
	return map[string]any{
		"version":  1,
		"executor": "not_implemented",
		"phases":   phasesOut,
	}
}

type PlanOptions struct {
	ResolveCatalog bool
	ExtraMerge     []string
	ProbeRuntime   bool
}

func PlanStub(path string, resolveCatalog bool) (bool, string, map[string]any) {
	return Plan(path, PlanOptions{ResolveCatalog: resolveCatalog})
}

func PlanStubWithMerge(path string, resolveCatalog bool, extraMerge []string) (bool, string, map[string]any) {
	return Plan(path, PlanOptions{ResolveCatalog: resolveCatalog, ExtraMerge: extraMerge})
}

func CatalogMergePathsFromDoc(doc map[string]any, statePath string) []string {
	catalogRef, ok := doc["catalog"].(map[string]any)
	if !ok {
		return nil
	}
	merge := catalogRef["merge"]
	if merge == nil {
		return nil
	}
	var rawList []any
	switch v := merge.(type) {
	case []any:
		rawList = v
	default:
		rawList = []any{v}
	}
	base := filepath.Dir(statePath)
	var out []string
	for _, item := range rawList {
		s, ok := item.(string)
		if !ok || strings.TrimSpace(s) == "" {
			continue
		}
		p := strings.TrimSpace(s)
		if !filepath.IsAbs(p) {
			abs, err := filepath.Abs(filepath.Join(base, p))
			if err != nil {
				continue
			}
			p = abs
		}
		out = append(out, p)
	}
	return out
}

func Plan(path string, opts PlanOptions) (bool, string, map[string]any) {
	ok, msg := ValidateDocument(path)
	if !ok {
		return false, msg, map[string]any{}
	}
	doc, err := LoadDocument(path)
	if err != nil {
		return false, err.Error(), map[string]any{}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	phaseIDs := []any{}
	if phases, ok := doc["phases"].([]any); ok {
		for _, p := range phases {
			if m, ok := p.(map[string]any); ok {
				if id := m["id"]; id != nil {
					phaseIDs = append(phaseIDs, id)
				}
			}
		}
	}
	plan := map[string]any{
		"source":   abs,
		"metadata": doc["metadata"],
		"note": "Provisioning split: exe/msi/zip on ISO at SetupComplete; " +
			"WinGet/choco/scoop via fenpod project state apply --guest. " +
			"Run fenpod project state apply (host) then --guest when the VM is up.",
		"phases":              phaseIDs,
		"convergence_preview": BuildConvergencePreview(doc),
	}
	if opts.ResolveCatalog {
		cat, err := loadMergedCatalog(path, doc, opts.ExtraMerge)
		if err != nil {
			plan["catalog_resolution"] = map[string]any{"error": err.Error()}
		} else {
			platform := catalog.HostPlatformFromRaw(runtime.GOOS, runtime.GOARCH)
			plan["catalog_resolution"] = catalog.ResolveStateCatalog(doc, cat, platform)
		}
	}
	if opts.ProbeRuntime {
		plan["runtime_probe"] = BuildRuntimePlanAttachment(doc)
	}
	return true, "OK", plan
}

func loadMergedCatalog(statePath string, doc map[string]any, extraMerge []string) (map[string]any, error) {
	root, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return nil, err
	}
	pathsToMerge := append([]string{}, extraMerge...)
	pathsToMerge = append(pathsToMerge, CatalogMergePathsFromDoc(doc, statePath)...)
	return catalog.LoadMergedCatalog(catalog.LoadMergedOptions{
		Repo:         root,
		ExtraPaths:   pathsToMerge,
		PreferRemote: true,
	})
}

func sortedStrings(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}
