package quickstart

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/fenpod/fenpod/packages/fenpod/internal/hostcheck"
	"github.com/fenpod/fenpod/packages/fenpod/internal/imagedl"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

// Goal selects which catalog stack to scaffold.
type Goal string

const (
	GoalDevMinimal      Goal = "dev-minimal"
	GoalExampleWorkload Goal = "example-workload"
	GoalStateOnly       Goal = "state-only"
)

// Options drives a non-interactive (or lightly prompted) quickstart scaffold.
type Options struct {
	Workspace     string
	Goal          Goal
	DisplayName   string
	WorkspaceID   string
	Yes           bool
	Force         bool
	NewProject    bool
	SkipHostTools bool
	SkipVM        bool // always true for VM create; kept for flag parity
	RunUp         bool // refused — use project up explicitly
	Interactive   bool // prompt when stdin is a TTY and !Yes
}

// Result is the JSON/text payload for CLI.
type Result struct {
	OK             bool             `json:"ok"`
	Implementation string           `json:"implementation"`
	Goal           string           `json:"goal"`
	Workspace      string           `json:"workspace"`
	HarnessRoot    string           `json:"harness_root"`
	WorkspaceID    string           `json:"workspace_id"`
	DisplayName    string           `json:"display_name"`
	TOMLPath       string           `json:"toml_path,omitempty"`
	StatePath      string           `json:"state_path,omitempty"`
	WroteTOML      bool             `json:"wrote_toml"`
	WroteState     bool             `json:"wrote_state"`
	Host           hostcheck.Report `json:"host"`
	NextSteps      []string         `json:"next_steps"`
	Message        string           `json:"message"`
	Steps          []Step           `json:"steps"`
}

// Step is one wizard phase outcome.
type Step struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

func ParseGoal(raw string) (Goal, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "dev", "dev-minimal", "app-testing":
		return GoalDevMinimal, nil
	case "example-workload", "example", "catalog", "workload":
		return GoalExampleWorkload, nil
	case "state-only", "state":
		return GoalStateOnly, nil
	default:
		return "", fmt.Errorf("unknown quickstart goal %q (use dev-minimal|example-workload|state-only)", raw)
	}
}

func isTerminal() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func promptLine(r *bufio.Reader, label, def string) string {
	if def != "" {
		fmt.Printf("%s [%s]: ", label, def)
	} else {
		fmt.Printf("%s: ", label)
	}
	line, err := r.ReadString('\n')
	if err != nil {
		return def
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return def
	}
	return line
}

func NormalizeSlug(raw string) (string, error) {
	return project.NormalizeWorkspaceID(raw)
}

func defaultNameFromWorkspace(ws string) string {
	base := filepath.Base(ws)
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "My Windows dev VM"
	}
	return base
}

func harnessRootForTOML(workspace, harnessRoot string) string {
	ws, err1 := filepath.Abs(workspace)
	hr, err2 := filepath.Abs(harnessRoot)
	if err1 != nil || err2 != nil {
		return harnessRoot
	}
	// Relative [harness].root only when workspace lives inside the checkout.
	relFromHarness, err := filepath.Rel(hr, ws)
	if err != nil || strings.HasPrefix(relFromHarness, "..") {
		return hr
	}
	rel, err := filepath.Rel(ws, hr)
	if err != nil {
		return hr
	}
	return filepath.ToSlash(rel)
}

func allocateProjectDir(harnessRoot, preferred string) (string, error) {
	slug, err := NormalizeSlug(preferred)
	if err != nil {
		slug = "fenpod-dev"
	}
	base := filepath.Join(harnessRoot, "projects")
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	cand := filepath.Join(base, slug)
	if _, err := os.Stat(cand); os.IsNotExist(err) {
		return cand, nil
	}
	for n := 2; n < 1000; n++ {
		alt := filepath.Join(base, fmt.Sprintf("%s-%d", slug, n))
		if _, err := os.Stat(alt); os.IsNotExist(err) {
			return alt, nil
		}
	}
	return "", fmt.Errorf("no free project directory under %s for %q", base, slug)
}

func deployKind(goal Goal) string {
	return "dev-minimal"
}

func writeFenpodTOML(workspace, harnessRoot, workspaceID string, goal Goal) error {
	rel := harnessRootForTOML(workspace, harnessRoot)
	body := fmt.Sprintf(`fenpod_schema = 1

[harness]
root = %q

[workspace]
root = "."
id = %q

[shares]
harness = "fenpod"
workspace = "project"

[state]
file = "state/target.yaml"

[deploy]
[[deploy.steps]]
kind = %q
`, rel, workspaceID, deployKind(goal))
	return os.WriteFile(filepath.Join(workspace, project.ConfigFile), []byte(body), 0o644)
}

func goalInstallRefs(goal Goal) []string {
	switch goal {
	case GoalDevMinimal:
		return []string{"bundle:windows-app-testing", "powershell-7:latest", "windows-terminal:latest"}
	case GoalExampleWorkload:
		return []string{"bundle:vc-ace-prerequisites"}
	default:
		return nil
	}
}

func buildStateDoc(opts Options, goal Goal) map[string]any {
	ostype := "Windows11_64"
	if imagedl.HostArch() == "arm64" {
		ostype = "Windows11_ARM64"
	}
	tags := []any{"dev"}
	resource := "medium"
	if goal == GoalExampleWorkload {
		tags = []any{"catalog"}
		resource = "large"
	}
	doc := map[string]any{
		"schema_version": "1.0",
		"metadata": map[string]any{
			"name": opts.DisplayName,
			"id":   opts.WorkspaceID,
			"tags": tags,
		},
		"runtime": map[string]any{
			"hypervisor":       "qemu",
			"resource_profile": resource,
		},
		"host": map[string]any{
			"tools": []any{"qemu"},
		},
		"windows": map[string]any{
			"ostype": ostype,
			"install": map[string]any{
				"source":     "iso",
				"image":      "win11pro",
				"unattended": true,
			},
		},
		"install": []any{},
		"phases":  []any{},
	}
	if refs := goalInstallRefs(goal); len(refs) > 0 {
		inst := make([]any, len(refs))
		for i, r := range refs {
			inst[i] = r
		}
		doc["install"] = inst
	}
	if goal == GoalExampleWorkload {
		doc["dependencies"] = []any{
			"vc-redist-x86:latest",
			"vc-redist-x64:latest",
			"ace-32:latest",
		}
	}
	return doc
}

func writeStateYAML(path string, doc map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := yaml.Marshal(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

// Run scaffolds fenpod.toml + state/target.yaml and reports host readiness.
// Never creates or starts a VM (use fenpod project up / automate explicitly).
func Run(opts Options) (Result, error) {
	if opts.RunUp {
		return Result{}, fmt.Errorf("quickstart --run-up is not supported in Go (scaffold only); use: fenpod project up")
	}
	goal := opts.Goal
	if goal == "" {
		goal = GoalDevMinimal
	}

	harnessRoot, err := paths.ResolveHarnessRoot(opts.Workspace)
	if err != nil {
		harnessRoot, err = paths.ResolveHarnessRoot("")
		if err != nil {
			return Result{}, err
		}
	}

	ws := opts.Workspace
	if ws == "" {
		ws = "."
	}
	ws, err = filepath.Abs(ws)
	if err != nil {
		return Result{}, err
	}

	interactive := opts.Interactive && !opts.Yes && isTerminal()
	reader := bufio.NewReader(os.Stdin)

	if opts.NewProject {
		name := opts.WorkspaceID
		if name == "" {
			name = opts.DisplayName
		}
		if name == "" {
			name = "fenpod-dev"
		}
		if interactive && opts.WorkspaceID == "" {
			name = promptLine(reader, "New project folder name (under projects/)", name)
		}
		allocated, err := allocateProjectDir(harnessRoot, name)
		if err != nil {
			return Result{}, err
		}
		ws = allocated
	}

	if interactive {
		if opts.Goal == "" {
			fmt.Println("Goals: 1=dev-minimal (Win11 app testing)  2=example-workload  3=state-only")
			choice := promptLine(reader, "Goal", "1")
			switch choice {
			case "2", "example-workload", "example":
				goal = GoalExampleWorkload
			case "3", "state-only", "state":
				goal = GoalStateOnly
			default:
				goal = GoalDevMinimal
			}
		}
	}

	if opts.DisplayName == "" {
		opts.DisplayName = defaultNameFromWorkspace(ws)
	}
	if interactive && !opts.Yes {
		opts.DisplayName = promptLine(reader, "Project display name", opts.DisplayName)
	}
	if opts.WorkspaceID == "" {
		id, err := NormalizeSlug(defaultNameFromWorkspace(ws))
		if err != nil {
			id = "my-project"
		}
		opts.WorkspaceID = id
	}
	if interactive && !opts.Yes {
		opts.WorkspaceID = promptLine(reader, "Workspace id (VM slug)", opts.WorkspaceID)
	}
	slug, err := NormalizeSlug(opts.WorkspaceID)
	if err != nil {
		return Result{}, fmt.Errorf("workspace id: %w", err)
	}
	opts.WorkspaceID = slug

	if err := os.MkdirAll(ws, 0o755); err != nil {
		return Result{}, err
	}

	res := Result{
		OK: true, Implementation: "go", Goal: string(goal),
		Workspace: ws, HarnessRoot: harnessRoot,
		WorkspaceID: opts.WorkspaceID, DisplayName: opts.DisplayName,
	}

	host := hostcheck.Run(hostcheck.Options{SkipQEMU: opts.SkipHostTools || goal == GoalStateOnly})
	res.Host = host
	res.Steps = append(res.Steps, Step{
		ID: "setup-host", Status: map[bool]string{true: "ok", false: "failed"}[host.OK],
		Detail: "fenpod setup-host",
	})

	tomlPath := filepath.Join(ws, project.ConfigFile)
	res.TOMLPath = tomlPath
	wroteTOML := false
	if _, err := os.Stat(tomlPath); err == nil && !opts.Force {
		res.Steps = append(res.Steps, Step{ID: "fenpod.toml", Status: "kept", Detail: tomlPath})
	} else {
		if err := writeFenpodTOML(ws, harnessRoot, opts.WorkspaceID, goal); err != nil {
			return res, err
		}
		wroteTOML = true
		res.Steps = append(res.Steps, Step{ID: "fenpod.toml", Status: "wrote", Detail: tomlPath})
	}
	res.WroteTOML = wroteTOML

	statePath := filepath.Join(ws, "state", "target.yaml")
	// Prefer [state].file from existing toml when kept.
	if !wroteTOML {
		if proj, err := project.LoadForCLI(ws); err == nil && proj.StateFile != "" {
			if filepath.IsAbs(proj.StateFile) {
				statePath = proj.StateFile
			} else {
				statePath = filepath.Join(ws, proj.StateFile)
			}
		}
	}
	res.StatePath = statePath
	wroteState := false
	if _, err := os.Stat(statePath); err == nil && !opts.Force {
		res.Steps = append(res.Steps, Step{ID: "state", Status: "kept", Detail: statePath})
	} else {
		doc := buildStateDoc(opts, goal)
		if err := writeStateYAML(statePath, doc); err != nil {
			return res, err
		}
		wroteState = true
		res.Steps = append(res.Steps, Step{ID: "state", Status: "wrote", Detail: statePath})
	}
	res.WroteState = wroteState

	res.Steps = append(res.Steps, Step{
		ID: "vm", Status: "deferred",
		Detail: "scaffold only — fenpod project up / automate to create VM",
	})

	res.NextSteps = []string{
		"cd " + ws,
		"fenpod image recommend",
		"fenpod image download <recommended-id>",
		"fenpod project up --skip-create   # or create-vm then automate",
		"fenpod resume",
	}
	if runtime.GOOS == "darwin" && !host.OK {
		res.NextSteps = append([]string{"fenpod setup-host --install"}, res.NextSteps...)
	}
	res.Message = fmt.Sprintf(
		"scaffolded %s (goal=%s); VM create deferred",
		ws, goal,
	)
	if !host.OK && goal != GoalStateOnly {
		res.Message += " — host check incomplete (install QEMU before project up)"
	}
	return res, nil
}
