// Package dotnetbuild runs `dotnet publish` for a project in the guest workspace, with a
// source stamp so an unchanged tree is not rebuilt.
package dotnetbuild

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Request describes one publish.
type Request struct {
	Project         string   // .csproj / .sln path
	OutputDir       string   // --output
	Runtime         string   // --runtime (e.g. win-x64); optional
	Configuration   string   // --configuration; default Release
	ExtraArgs       []string // additional switches (must start with - or /)
	SourceStampPath string   // file whose content identifies the source (repo-sync stamp); optional
	StampPath       string   // records the source stamp of the last successful publish
	ExpectFile      string   // file relative to OutputDir that must exist after publish
	LogPath         string   // full dotnet output
	Force           bool
	DotnetExe       string // override for tests; default: PATH, then %ProgramFiles%\dotnet
}

// Result reports what happened.
type Result struct {
	Status    string `json:"status"` // "built" or "up-to-date"
	OutputDir string `json:"output_dir"`
	Source    string `json:"source,omitempty"`
	LogPath   string `json:"log_path,omitempty"`
}

// Publish builds the project unless the previous publish is still current.
func Publish(ctx context.Context, req Request) (Result, error) {
	res := Result{OutputDir: req.OutputDir, LogPath: req.LogPath}
	if strings.TrimSpace(req.Project) == "" || strings.TrimSpace(req.OutputDir) == "" {
		return res, fmt.Errorf("project and output_dir required")
	}
	if _, err := os.Stat(req.Project); err != nil {
		return res, fmt.Errorf("project not found: %s", req.Project)
	}
	for _, a := range req.ExtraArgs {
		if !strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "/") {
			return res, fmt.Errorf("extra arg %q must be a switch (start with - or /)", a)
		}
	}
	source := readTrimmed(req.SourceStampPath)
	res.Source = source
	if !req.Force && source != "" && source == readTrimmed(req.StampPath) && expectPresent(req) {
		res.Status = "up-to-date"
		return res, nil
	}

	dotnet := req.DotnetExe
	if dotnet == "" {
		dotnet = findDotnet()
	}
	if dotnet == "" {
		return res, fmt.Errorf("dotnet not found (install the .NET SDK: toolchain recipe dotnet-sdk-9)")
	}
	if err := os.RemoveAll(req.OutputDir); err != nil {
		return res, fmt.Errorf("clear output dir: %w", err)
	}
	configuration := req.Configuration
	if configuration == "" {
		configuration = "Release"
	}
	args := []string{"publish", req.Project, "--nologo", "--verbosity", "minimal", "--output", req.OutputDir, "--configuration", configuration}
	if req.Runtime != "" {
		args = append(args, "--runtime", req.Runtime)
	}
	args = append(args, req.ExtraArgs...)

	cmd := exec.CommandContext(ctx, dotnet, args...)
	cmd.Dir = filepath.Dir(req.Project)
	cmd.Env = append(os.Environ(), "DOTNET_CLI_TELEMETRY_OPTOUT=1", "DOTNET_NOLOGO=1")
	out, runErr := cmd.CombinedOutput()
	if req.LogPath != "" {
		_ = os.MkdirAll(filepath.Dir(req.LogPath), 0o755)
		_ = os.WriteFile(req.LogPath, out, 0o644)
	}
	if runErr != nil {
		return res, fmt.Errorf("dotnet publish failed: %v\n%s", runErr, tail(string(out), 40))
	}
	if !expectPresent(req) {
		return res, fmt.Errorf("dotnet publish succeeded but %s is missing in %s", req.ExpectFile, req.OutputDir)
	}
	if req.StampPath != "" {
		if err := os.MkdirAll(filepath.Dir(req.StampPath), 0o755); err != nil {
			return res, err
		}
		if err := os.WriteFile(req.StampPath, []byte(source+"\n"), 0o644); err != nil {
			return res, err
		}
	}
	res.Status = "built"
	return res, nil
}

func expectPresent(req Request) bool {
	if req.ExpectFile == "" {
		info, err := os.Stat(req.OutputDir)
		return err == nil && info.IsDir()
	}
	rel := filepath.FromSlash(strings.ReplaceAll(req.ExpectFile, `\`, "/"))
	info, err := os.Stat(filepath.Join(req.OutputDir, rel))
	return err == nil && !info.IsDir()
}

func readTrimmed(path string) string {
	if path == "" {
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func findDotnet() string {
	if p, err := exec.LookPath("dotnet"); err == nil {
		return p
	}
	if runtime.GOOS == "windows" {
		candidate := filepath.Join(os.Getenv("ProgramFiles"), "dotnet", "dotnet.exe")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\r\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
