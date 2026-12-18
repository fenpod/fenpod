package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

const ProbeTask = "fenpod.probe-plan"

var scriptProbePlans = map[string]string{
	"Check-GuestProvision.ps1":        "provision-bootstrap.yaml",
	"Get-GuestInstallState.ps1":       "install-state.yaml",
	"Test-FenpodGuestHostChannel.ps1": "channel-probe.yaml",
}

// BuiltinProbesDir is packages/windows-vm/probes under harness root.
func BuiltinProbesDir(harnessRoot string) string {
	return filepath.Join(harnessRoot, paths.WindowsVMRelpath(), "probes")
}

// ResolveProbePlanPath finds a probe plan by filename or PS1 script mapping.
func ResolveProbePlanPath(planName, harnessRoot, workspaceRoot string) (string, error) {
	normalized := strings.TrimSpace(strings.ReplaceAll(planName, `\`, "/"))
	if strings.HasSuffix(strings.ToLower(normalized), ".ps1") {
		mapped, ok := scriptProbePlans[filepath.Base(normalized)]
		if !ok {
			return "", fmt.Errorf("no probe plan mapped for script: %s", planName)
		}
		normalized = mapped
	}
	if !strings.HasSuffix(normalized, ".yaml") && !strings.HasSuffix(normalized, ".yml") {
		normalized += ".yaml"
	}
	var candidates []string
	if workspaceRoot != "" {
		candidates = append(candidates, filepath.Join(workspaceRoot, "probes", normalized))
	}
	if harnessRoot == "" {
		if r, err := paths.ResolveHarnessRoot(""); err == nil {
			harnessRoot = r
		}
	}
	if harnessRoot != "" {
		candidates = append(candidates, filepath.Join(BuiltinProbesDir(harnessRoot), normalized))
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return filepath.Abs(c)
		}
	}
	return "", fmt.Errorf("probe plan not found: %s (tried %v)", planName, candidates)
}

// LoadProbePlan loads a YAML probe plan document.
func LoadProbePlan(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("probe plan %s: %w", path, err)
	}
	if _, ok := doc["components"].(map[string]any); !ok {
		// yaml may decode as map[string]interface{} nested
		if comps, ok := doc["components"]; ok {
			if _, ok := comps.(map[string]any); !ok {
				return nil, fmt.Errorf("probe plan missing components: %s", path)
			}
		} else {
			return nil, fmt.Errorf("probe plan missing components: %s", path)
		}
	}
	return doc, nil
}

// FilterProbePlan keeps only named components (case-insensitive).
func FilterProbePlan(plan map[string]any, components []string) map[string]any {
	if len(components) == 0 {
		return plan
	}
	allow := map[string]struct{}{}
	for _, c := range components {
		c = strings.ToLower(strings.TrimSpace(c))
		if c != "" {
			allow[c] = struct{}{}
		}
	}
	if len(allow) == 0 {
		return plan
	}
	comps, _ := plan["components"].(map[string]any)
	filtered := map[string]any{}
	for name, v := range comps {
		if _, ok := allow[strings.ToLower(name)]; ok {
			filtered[name] = v
		}
	}
	out := map[string]any{}
	for k, v := range plan {
		out[k] = v
	}
	out["components"] = filtered
	return out
}

// RunProbePlanTask runs fenpod.probe-plan with an inline plan document.
func (c Client) RunProbePlanTask(plan map[string]any, timeout time.Duration) TaskRunResult {
	if timeout <= 0 {
		timeout = 180 * time.Second
	}
	return c.RunTask(ProbeTask, map[string]any{"plan": plan}, timeout)
}

// RunInstallStateCheck loads install-state.yaml and runs probe-plan.
func (c Client) RunInstallStateCheck(harnessRoot, workspaceRoot string, components []string, timeout time.Duration) (TaskRunResult, error) {
	path, err := ResolveProbePlanPath("install-state.yaml", harnessRoot, workspaceRoot)
	if err != nil {
		return TaskRunResult{}, err
	}
	plan, err := LoadProbePlan(path)
	if err != nil {
		return TaskRunResult{}, err
	}
	plan = FilterProbePlan(plan, components)
	return c.RunProbePlanTask(plan, timeout), nil
}

// RunChannelProbe loads channel-probe.yaml and runs probe-plan.
func (c Client) RunChannelProbe(harnessRoot, workspaceRoot string, timeout time.Duration) (TaskRunResult, error) {
	path, err := ResolveProbePlanPath("channel-probe.yaml", harnessRoot, workspaceRoot)
	if err != nil {
		return TaskRunResult{}, err
	}
	plan, err := LoadProbePlan(path)
	if err != nil {
		return TaskRunResult{}, err
	}
	return c.RunProbePlanTask(plan, timeout), nil
}

// GuestScriptTaskOptions configures fenpod.guest-script.
type GuestScriptTaskOptions struct {
	ScriptPath string
	Argv       []string
	Env        map[string]string
	Timeout    time.Duration
	OnTick     func(elapsed time.Duration, status string)
	TickEvery  time.Duration
}

// RunGuestScriptTask runs fenpod.guest-script on a guest path.
func (c Client) RunGuestScriptTask(scriptPath string, argv []string, timeout time.Duration) TaskRunResult {
	return c.RunGuestScriptTaskOpts(GuestScriptTaskOptions{
		ScriptPath: scriptPath, Argv: argv, Timeout: timeout,
	})
}

// RunGuestScriptTaskOpts runs fenpod.guest-script with optional env assignments.
func (c Client) RunGuestScriptTaskOpts(opts GuestScriptTaskOptions) TaskRunResult {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 600 * time.Second
	}
	payload := map[string]any{"script_path": opts.ScriptPath}
	if len(opts.Argv) > 0 {
		payload["argv"] = opts.Argv
	}
	if len(opts.Env) > 0 {
		payload["env"] = opts.Env
	}
	return c.RunTaskOpts("fenpod.guest-script", payload, RunTaskOptions{
		Timeout: timeout, OnTick: opts.OnTick, TickEvery: opts.TickEvery,
	})
}

// GuestURLCatalogTaskOptions configures fenpod.guest-url-catalog.
type GuestURLCatalogTaskOptions struct {
	ManifestPath string
	StagingDir   string
	LogPath      string
	Progress     map[string]any
	Timeout      time.Duration
	OnTick       func(elapsed time.Duration, status string)
	TickEvery    time.Duration
}

// RunGuestURLCatalogTask runs fenpod.guest-url-catalog on a guest manifest path.
func (c Client) RunGuestURLCatalogTask(opts GuestURLCatalogTaskOptions) TaskRunResult {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 3600 * time.Second
	}
	payload := map[string]any{"manifest_path": opts.ManifestPath}
	if strings.TrimSpace(opts.StagingDir) != "" {
		payload["staging_dir"] = opts.StagingDir
	}
	if strings.TrimSpace(opts.LogPath) != "" {
		payload["log_path"] = opts.LogPath
	}
	if len(opts.Progress) > 0 {
		payload["progress"] = opts.Progress
	}
	return c.RunTaskOpts("fenpod.guest-url-catalog", payload, RunTaskOptions{
		Timeout: timeout, OnTick: opts.OnTick, TickEvery: opts.TickEvery,
	})
}
