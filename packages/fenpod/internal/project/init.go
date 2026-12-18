package project

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

const InitTemplateDevMinimal = "dev-minimal"

// InitOptions scaffolds a starter fenpod.toml.
type InitOptions struct {
	Workspace string
	Template  string
	Force     bool
}

// InitResult is the outcome of project Init.
type InitResult struct {
	OK             bool     `json:"ok"`
	Implementation string   `json:"implementation"`
	TOMLPath       string   `json:"toml_path"`
	Template       string   `json:"template"`
	NextSteps      []string `json:"next_steps"`
}

// Init writes a starter fenpod.toml (Python project init parity).
func Init(opts InitOptions) (InitResult, error) {
	ws := opts.Workspace
	if ws == "" {
		ws = "."
	}
	abs, err := filepath.Abs(ws)
	if err != nil {
		return InitResult{}, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return InitResult{}, err
	}
	dest := filepath.Join(abs, ConfigFile)
	if st, err := os.Stat(dest); err == nil && !st.IsDir() && !opts.Force {
		return InitResult{}, fmt.Errorf("already exists: %s (pass --force to overwrite)", dest)
	}
	tmpl := strings.ToLower(strings.TrimSpace(opts.Template))
	if tmpl == "" {
		tmpl = InitTemplateDevMinimal
	}
	if tmpl != InitTemplateDevMinimal {
		return InitResult{}, fmt.Errorf("unknown template %q (want %s)", opts.Template, InitTemplateDevMinimal)
	}
	harnessRel := "../.."
	if hr, err := paths.ResolveHarnessRoot(abs); err == nil {
		if rel, err := filepath.Rel(abs, hr); err == nil && rel != "" {
			harnessRel = filepath.ToSlash(rel)
		}
	}
	body := fmt.Sprintf(`fenpod_schema = 1

[harness]
root = %q

[workspace]
root = "."

[shares]
harness = "fenpod"
workspace = "project"

[state]
file = "state/target.yaml"

[deploy]
[[deploy.steps]]
kind = "dev-minimal"
`, harnessRel)
	if err := os.WriteFile(dest, []byte(body), 0o644); err != nil {
		return InitResult{}, err
	}
	return InitResult{
		OK: true, Implementation: "go", TOMLPath: dest, Template: tmpl,
		NextSteps: []string{
			"fenpod project validate",
			"fenpod state init",
			"fenpod quickstart",
		},
	}, nil
}
