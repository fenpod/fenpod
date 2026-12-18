package project

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	stepHostScript = "host-script"
	stepHostPytest = "host-pytest"
)

// HostScriptSteps returns deploy steps with kind host-script and a non-empty recipe.
func HostScriptSteps(p Project) []DeployStep {
	var out []DeployStep
	for _, s := range p.DeploySteps {
		if s.Kind == stepHostScript && strings.TrimSpace(s.Recipe) != "" {
			out = append(out, s)
		}
	}
	return out
}

// ResolveHostScriptPath resolves recipe relative to workspace, then harness.
func ResolveHostScriptPath(p Project, recipe, harnessRoot string) (string, error) {
	raw := strings.TrimSpace(recipe)
	if raw == "" {
		return "", fmt.Errorf("empty host-script recipe")
	}
	if filepath.IsAbs(raw) {
		st, err := os.Stat(raw)
		if err != nil || st.IsDir() {
			return "", fmt.Errorf("host-script not found: %s", raw)
		}
		return filepath.Abs(raw)
	}
	candidate := filepath.Join(p.WorkspaceRoot, raw)
	if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
		return filepath.Abs(candidate)
	}
	alt := filepath.Join(harnessRoot, raw)
	if st, err := os.Stat(alt); err == nil && !st.IsDir() {
		return filepath.Abs(alt)
	}
	return "", fmt.Errorf("host-script not found for recipe=%q (workspace=%s)", recipe, p.WorkspaceRoot)
}

// RunHostScript executes one workspace host script (.sh via bash).
func RunHostScript(p Project, recipe, harnessRoot string, extraArgv []string) (int, error) {
	script, err := ResolveHostScriptPath(p, recipe, harnessRoot)
	if err != nil {
		return 1, err
	}
	env := os.Environ()
	env = setDefaultEnv(env, "FENPOD_PROJECT_DIR", p.WorkspaceRoot)
	env = setDefaultEnv(env, "FENPOD_HARNESS_ROOT", harnessRoot)

	var cmd *exec.Cmd
	if strings.EqualFold(filepath.Ext(script), ".sh") {
		cmd = exec.Command("bash", append([]string{script}, extraArgv...)...)
	} else if info, err := os.Stat(script); err == nil && info.Mode()&0o111 != 0 {
		cmd = exec.Command(script, extraArgv...)
	} else {
		cmd = exec.Command("bash", append([]string{script}, extraArgv...)...)
	}
	cmd.Dir = p.WorkspaceRoot
	cmd.Env = env
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	fmt.Fprintf(os.Stderr, "host-script → %s\n", strings.Join(cmd.Args, " "))
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), fmt.Errorf("host-script exit %d: %s", ee.ExitCode(), filepath.Base(script))
		}
		return 1, err
	}
	return 0, nil
}

// HostVerifySteps returns the host-side deploy steps project verify runs, in declared
// order: every host-check and host-pytest step, and every host-script step with a recipe.
func HostVerifySteps(p Project) []DeployStep {
	var out []DeployStep
	for _, s := range p.DeploySteps {
		switch s.Kind {
		case stepHostPytest, stepHostCheck:
			out = append(out, s)
		case stepHostScript:
			if strings.TrimSpace(s.Recipe) != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// ErrHostPytestRetired is returned for legacy host-pytest steps: the Python test
// runner was removed with the Python host.
var ErrHostPytestRetired = fmt.Errorf(`deploy step kind "host-pytest" is no longer supported (Python was removed); ` +
	`use kind = "host-check" (declarative HTTP/file checks) or "host-script"`)

// RunHostPytest reports that legacy host-pytest steps are retired.
func RunHostPytest(p Project, step DeployStep, harnessRoot string) (int, error) {
	return 1, ErrHostPytestRetired
}

// VerifyResult is the outcome of project verify.
type VerifyResult struct {
	OK             bool     `json:"ok"`
	Implementation string   `json:"implementation"`
	TOMLPath       string   `json:"toml_path"`
	StepsRun       int      `json:"steps_run"`
	Recipes        []string `json:"recipes,omitempty"`
	Message        string   `json:"message,omitempty"`
	ExitCode       int      `json:"exit_code"`
}

// RunVerify runs host-pytest and host-script deploy steps in declared order and
// stops on the first failure. extraArgv is passed to host scripts only.
func RunVerify(p Project, extraArgv []string) (VerifyResult, error) {
	res := VerifyResult{
		Implementation: "go",
		TOMLPath:       p.TOMLPath,
	}
	steps := HostVerifySteps(p)
	if len(steps) == 0 {
		res.ExitCode = 1
		res.Message = `No [[deploy.steps]] kind = "host-check", "host-pytest" or "host-script" — nothing to verify on the host.`
		return res, fmt.Errorf("%s", res.Message)
	}
	harness := p.HarnessRoot
	counts := map[string]int{}
	for _, step := range steps {
		label := step.Recipe
		if label == "" {
			label = "(default tests)"
		}
		res.Recipes = append(res.Recipes, step.Kind+":"+label)
		fmt.Fprintf(os.Stderr, "%s: %s\n", step.Kind, label)
		var rc int
		var err error
		switch step.Kind {
		case stepHostPytest:
			rc, err = RunHostPytest(p, step, harness)
		case stepHostCheck:
			rc, err = RunHostCheck(p, step)
		default:
			rc, err = RunHostScript(p, step.Recipe, harness, extraArgv)
		}
		res.StepsRun++
		if rc != 0 || err != nil {
			res.ExitCode = rc
			if res.ExitCode == 0 {
				res.ExitCode = 1
			}
			if err != nil {
				res.Message = err.Error()
				return res, err
			}
			res.Message = fmt.Sprintf("%s exit %d", step.Kind, rc)
			return res, fmt.Errorf("%s", res.Message)
		}
		counts[step.Kind]++
	}
	res.OK = true
	res.ExitCode = 0
	res.Message = fmt.Sprintf("%d host step(s) ok (host-check: %d, host-pytest: %d, host-script: %d)",
		res.StepsRun, counts[stepHostCheck], counts[stepHostPytest], counts[stepHostScript])
	return res, nil
}

func setDefaultEnv(env []string, key, value string) []string {
	prefix := key + "="
	for _, e := range env {
		if strings.HasPrefix(e, prefix) {
			return env
		}
	}
	return append(env, prefix+value)
}
