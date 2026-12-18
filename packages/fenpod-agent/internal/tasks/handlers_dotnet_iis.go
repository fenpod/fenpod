package tasks

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/dotnetbuild"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/iissite"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
)

type dotnetPublishPayload struct {
	Project         string   `json:"project"`
	OutputDir       string   `json:"output_dir"`
	Runtime         string   `json:"runtime,omitempty"`
	Configuration   string   `json:"configuration,omitempty"`
	ExtraArgs       []string `json:"extra_args,omitempty"`
	SourceStampPath string   `json:"source_stamp_path,omitempty"`
	StampPath       string   `json:"stamp_path,omitempty"`
	ExpectFile      string   `json:"expect_file,omitempty"`
	Force           bool     `json:"force,omitempty"`
}

// handleDotnetPublish runs `dotnet publish` for a project in the guest workspace.
func handleDotnetPublish(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req dotnetPublishPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	if strings.TrimSpace(req.Project) == "" || strings.TrimSpace(req.OutputDir) == "" {
		return SyncFail(400, "project and output_dir required"), nil
	}
	resolved := map[string]string{"project": req.Project, "output_dir": req.OutputDir}
	optional := map[string]string{"source_stamp_path": req.SourceStampPath, "stamp_path": req.StampPath}
	for key, value := range optional {
		if strings.TrimSpace(value) != "" {
			resolved[key] = value
		}
	}
	for key, value := range resolved {
		p, err := resolveTaskPath(ctx, value)
		if err != nil {
			return SyncFail(400, key+": "+err.Error()), nil
		}
		resolved[key] = p
	}
	logDir, err := resolveTaskPath(ctx, "logs")
	if err != nil {
		return SyncFail(500, err.Error()), nil
	}
	name := strings.TrimSuffix(filepath.Base(resolved["project"]), filepath.Ext(resolved["project"]))
	result, err := dotnetbuild.Publish(ctx.Ctx, dotnetbuild.Request{
		Project:         resolved["project"],
		OutputDir:       resolved["output_dir"],
		Runtime:         req.Runtime,
		Configuration:   req.Configuration,
		ExtraArgs:       req.ExtraArgs,
		SourceStampPath: resolved["source_stamp_path"],
		StampPath:       resolved["stamp_path"],
		ExpectFile:      req.ExpectFile,
		LogPath:         filepath.Join(logDir, "dotnet-publish-"+name+".log"),
		Force:           req.Force,
	})
	if err != nil {
		return SyncFail(1, err.Error()), nil
	}
	return SyncOK(result), nil
}

// execRunner runs deployment tools and captures their combined output.
type execRunner struct{}

func (execRunner) Run(name string, args ...string) (int, string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), string(out), nil
		}
		return 1, string(out), err
	}
	return 0, string(out), nil
}

// handleIISSite deploys a published tree as an IIS site (app pool, site, ACLs, firewall).
func handleIISSite(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var spec iissite.Spec
	if err := decodePayload(payload, &spec); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	if err := spec.Validate(); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	if runtime.GOOS != "windows" {
		return SyncFail(501, "windows.iis-site requires a Windows guest"), nil
	}
	// Site content may live under the IIS roots as well as the usual agent roots.
	scope := pathScope(ctx)
	siteScope := fsutil.PathScope{
		Workdir:    scope.Workdir,
		ExtraRoots: append(append([]string{}, scope.ExtraRoots...), paths.IISSitesRoot, paths.IISInetpubRoot),
	}
	physical, err := siteScope.Resolve(spec.PhysicalPath)
	if err != nil {
		return SyncFail(400, "physical_path: "+err.Error()), nil
	}
	spec.PhysicalPath = physical
	if strings.TrimSpace(spec.SourceDir) != "" {
		if spec.SourceDir, err = resolveTaskPath(ctx, spec.SourceDir); err != nil {
			return SyncFail(400, "source_dir: "+err.Error()), nil
		}
	}
	system32 := filepath.Join(os.Getenv("WINDIR"), "System32")
	tools := iissite.Tools{
		AppCmd:   filepath.Join(system32, "inetsrv", "appcmd.exe"),
		Icacls:   filepath.Join(system32, "icacls.exe"),
		Netsh:    filepath.Join(system32, "netsh.exe"),
		Taskkill: filepath.Join(system32, "taskkill.exe"),
	}
	if _, err := os.Stat(tools.AppCmd); err != nil {
		return SyncFail(1, "IIS is not enabled (appcmd.exe not found); run the optional-features step first"), nil
	}
	result, err := iissite.Apply(spec, tools, execRunner{})
	if err != nil {
		return SyncFail(1, err.Error()), nil
	}
	return SyncOK(result), nil
}
