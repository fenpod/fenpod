package hostinstall

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
)

// Result is the outcome of a host install provider step.
type Result struct {
	OK              bool   `json:"ok"`
	Status          string `json:"status"`
	Message         string `json:"message"`
	NeedsUserAction bool   `json:"needs_user_action,omitempty"`
	Command         string `json:"command,omitempty"`
}

// RunCmdFn is injectable for tests (argv → combined output, exit error).
var RunCmdFn = func(argv []string) (string, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	return "", err
}

// LookPathFn is injectable for brew detection.
var LookPathFn = exec.LookPath

// Options controls install execution.
type Options struct {
	DryRun bool
}

func strOf(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	s, _ := m[key].(string)
	return strings.TrimSpace(s)
}

// Install runs the catalog install provider for a resolved host tool.
func Install(tool catalog.ResolvedHostTool, opts Options) (Result, error) {
	provider := strings.TrimSpace(tool.Provider)
	if provider == "" {
		provider = "documented"
	}
	install := tool.Install
	if p := strOf(install, "provider"); p != "" {
		provider = p
	}

	switch provider {
	case "brew", "brew_formula":
		formula := strOf(install, "formula")
		if formula == "" {
			formula = strOf(install, "package")
		}
		if formula == "" {
			return Result{}, fmt.Errorf("%s: brew provider missing formula", tool.ToolID)
		}
		return runBrew([]string{"brew", "install", formula}, opts)
	case "brew_cask":
		cask := strOf(install, "cask")
		if cask == "" {
			return Result{}, fmt.Errorf("%s: brew_cask missing cask name", tool.ToolID)
		}
		return runBrew([]string{"brew", "install", "--cask", cask}, opts)
	case "documented":
		url := strOf(install, "install_url")
		if url == "" {
			url = strOf(install, "fallback_url")
		}
		parts := []string{fmt.Sprintf("Manual install required for %s.", tool.DisplayName)}
		if url != "" {
			parts = append(parts, "See: "+url)
		}
		notes := strOf(install, "notes")
		if notes == "" && tool.Legal != nil {
			notes = strOf(tool.Legal, "install_notes")
		}
		if notes != "" {
			parts = append(parts, notes)
		}
		return Result{
			OK: false, Status: "manual_required", NeedsUserAction: true,
			Message: strings.Join(parts, " "),
		}, nil
	default:
		return Result{}, fmt.Errorf("%s: unsupported host provider %q", tool.ToolID, provider)
	}
}

func runBrew(argv []string, opts Options) (Result, error) {
	if _, err := LookPathFn("brew"); err != nil {
		return Result{
			OK: false, Status: "brew_missing",
			Message: "Homebrew not found on PATH — install from https://brew.sh or use manual install URL",
			Command: strings.Join(argv, " "),
		}, nil
	}
	cmdline := strings.Join(argv, " ")
	if opts.DryRun {
		return Result{OK: true, Status: "planned", Message: cmdline, Command: cmdline}, nil
	}
	_, err := RunCmdFn(argv)
	if err != nil {
		return Result{
			OK: false, Status: "brew_failed",
			Message: fmt.Sprintf("brew exit: %v", err),
			Command: cmdline,
		}, nil
	}
	return Result{OK: true, Status: "ok", Message: cmdline, Command: cmdline}, nil
}

// InstallFormulas installs one or more Homebrew formulas (setup-host --install).
func InstallFormulas(formulas []string, opts Options) (Result, error) {
	clean := make([]string, 0, len(formulas))
	for _, f := range formulas {
		f = strings.TrimSpace(f)
		if f != "" {
			clean = append(clean, f)
		}
	}
	if len(clean) == 0 {
		return Result{OK: true, Status: "noop", Message: "no formulas requested"}, nil
	}
	argv := append([]string{"brew", "install"}, clean...)
	return runBrew(argv, opts)
}
