package guestrecipe

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

var recipeFiles = map[string]string{
	"dotnet": "Install-DotNetDevTools.ps1",
	"rust":   "Install-RustMsvcDevTools.ps1",
}

// KnownRecipes returns sorted recipe keys.
func KnownRecipes() []string {
	return []string{"dotnet", "rust"}
}

// HostScriptPath resolves windows-vm/recipes/<file>.
func HostScriptPath(harnessRoot, recipe string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(recipe))
	fname, ok := recipeFiles[key]
	if !ok {
		return "", fmt.Errorf("unknown recipe %q (expected: %s)", recipe, strings.Join(KnownRecipes(), ", "))
	}
	path := filepath.Join(harnessRoot, paths.WindowsVMRelpath(), "recipes", fname)
	if st, err := os.Stat(path); err != nil || st.IsDir() {
		return "", fmt.Errorf("missing recipe script: %s", path)
	}
	return path, nil
}

// Result is the outcome of running a guest recipe.
type Result struct {
	OK             bool   `json:"ok"`
	Implementation string `json:"implementation"`
	Recipe         string `json:"recipe"`
	HostScript     string `json:"host_script"`
	GuestScript    string `json:"guest_script"`
	ExitCode       int    `json:"exit_code"`
	Error          string `json:"error,omitempty"`
	Stdout         string `json:"stdout,omitempty"`
	Stderr         string `json:"stderr,omitempty"`
}

// Run uploads the recipe script and executes it via fenpod.guest-script.
func Run(c agent.Client, harnessRoot, recipe string, timeout time.Duration) (Result, error) {
	host, err := HostScriptPath(harnessRoot, recipe)
	if err != nil {
		return Result{}, err
	}
	raw, err := os.ReadFile(host)
	if err != nil {
		return Result{}, err
	}
	guestPath := `C:\ProgramData\fenpod\scripts\` + filepath.Base(host)
	if err := c.WriteFileWithTimeout(guestPath, raw, 60*time.Second); err != nil {
		return Result{OK: false, Implementation: "go", Recipe: recipe, HostScript: host, Error: err.Error()}, err
	}
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	run := c.RunGuestScriptTask(guestPath, nil, timeout)
	res := Result{
		OK: run.OK, Implementation: "go", Recipe: strings.ToLower(recipe),
		HostScript: host, GuestScript: guestPath, ExitCode: run.ExitCode,
		Error: run.Error, Stdout: run.Stdout, Stderr: run.Stderr,
	}
	if !run.OK {
		return res, fmt.Errorf("guest-recipe %s failed: %s", recipe, run.Error)
	}
	return res, nil
}
