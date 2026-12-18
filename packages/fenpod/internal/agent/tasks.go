package agent

import (
	"strings"
	"time"
)

const (
	DefaultCatalogPlanLogPath = `C:\ProgramData\fenpod\logs\install-catalog-plan.log`
)

type CatalogPlanTaskOptions struct {
	LogPath         string
	ContinueOnError bool
	Timeout         time.Duration
	RunID           string
	ProgressDir     string
	Progress        map[string]any
}

func (c Client) RunCatalogPlanTask(plan map[string]any, opts CatalogPlanTaskOptions) TaskRunResult {
	logPath := opts.LogPath
	if logPath == "" {
		logPath = DefaultCatalogPlanLogPath
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 3600 * time.Second
	}
	payload := map[string]any{
		"plan":              plan,
		"log_path":          logPath,
		"continue_on_error": opts.ContinueOnError,
	}
	if opts.RunID != "" {
		payload["run_id"] = opts.RunID
	}
	if opts.ProgressDir != "" {
		payload["progress_dir"] = opts.ProgressDir
	}
	if opts.Progress != nil {
		payload["progress"] = opts.Progress
		if opts.RunID == "" {
			if rid, ok := opts.Progress["run_id"].(string); ok && rid != "" {
				payload["run_id"] = rid
			}
		}
		if opts.ProgressDir == "" {
			if pd, ok := opts.Progress["progress_dir"].(string); ok && pd != "" {
				payload["progress_dir"] = pd
			}
		}
	}
	return c.RunTask("fenpod.catalog-plan", payload, timeout)
}

type CatalogPackageTaskOptions struct {
	PackageID    string
	Provider     string
	Install      map[string]any
	ArtifactPath string
	LogPath      string
	Timeout      time.Duration
	Progress     map[string]any
}

func (c Client) RunCatalogPackageTask(opts CatalogPackageTaskOptions) TaskRunResult {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 3600 * time.Second
	}
	install := opts.Install
	if install == nil {
		install = map[string]any{}
	}
	payload := map[string]any{
		"package_id": opts.PackageID,
		"provider":   opts.Provider,
		"install":    install,
	}
	if opts.ArtifactPath != "" {
		payload["artifact_path"] = opts.ArtifactPath
	}
	if opts.LogPath != "" {
		payload["log_path"] = opts.LogPath
	}
	if opts.Progress != nil {
		payload["progress"] = opts.Progress
	}
	return c.RunTask("fenpod.catalog-package", payload, timeout)
}

// RunGuestProvisionCheckTask runs fenpod.guest-provision-check (VC++/catalog prereqs).
func (c Client) RunGuestProvisionCheckTask(timeout time.Duration) TaskRunResult {
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	return c.RunTask("fenpod.guest-provision-check", map[string]any{}, timeout)
}

// RunEnableRDPTask runs fenpod.enable-rdp on the guest.
func (c Client) RunEnableRDPTask(logPath string, timeout time.Duration) TaskRunResult {
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	payload := map[string]any{}
	if logPath != "" {
		payload["log_path"] = logPath
	}
	return c.RunTask("fenpod.enable-rdp", payload, timeout)
}

var serviceTaskTypes = map[string]string{
	"list":   "windows.service-list",
	"status": "windows.service-status",
	"start":  "windows.service-start",
	"stop":   "windows.service-stop",
}

// ServiceTaskOptions controls windows.service-* agent tasks.
type ServiceTaskOptions struct {
	Action         string
	Name           string
	Resilient      bool
	RetryDelayMs   int
	WaitRunningSec int
	Timeout        time.Duration
}

// RunServiceTask runs list/status/start/stop via the guest agent.
func (c Client) RunServiceTask(opts ServiceTaskOptions) TaskRunResult {
	taskType, ok := serviceTaskTypes[strings.ToLower(strings.TrimSpace(opts.Action))]
	if !ok {
		return TaskRunResult{OK: false, ExitCode: 2, Error: "unsupported service action: " + opts.Action}
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	payload := map[string]any{}
	if opts.Name != "" {
		payload["name"] = opts.Name
	}
	if strings.EqualFold(opts.Action, "start") && opts.Resilient {
		payload["resilient"] = true
		if opts.RetryDelayMs > 0 {
			payload["retry_delay_ms"] = opts.RetryDelayMs
		}
		if opts.WaitRunningSec > 0 {
			payload["wait_running_sec"] = opts.WaitRunningSec
		}
	}
	return c.RunTask(taskType, payload, timeout)
}

// ServiceInstallOptions registers a guest exe as a Windows service.
type ServiceInstallOptions struct {
	ExePath          string
	ExeArgs          []string
	WorkingDirectory string
	Timeout          time.Duration
}

func (c Client) RunServiceInstallTask(opts ServiceInstallOptions) TaskRunResult {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 600 * time.Second
	}
	payload := map[string]any{"exe_path": opts.ExePath}
	if len(opts.ExeArgs) > 0 {
		payload["exe_args"] = opts.ExeArgs
	}
	if opts.WorkingDirectory != "" {
		payload["working_directory"] = opts.WorkingDirectory
	}
	return c.RunTask("windows.service-install", payload, timeout)
}

// ServiceUninstallOptions removes a guest service registration.
type ServiceUninstallOptions struct {
	ExePath          string
	ServiceName      string
	ExeArgs          []string
	WorkingDirectory string
	RemoveSCM        bool
	Timeout          time.Duration
}

func (c Client) RunServiceUninstallTask(opts ServiceUninstallOptions) TaskRunResult {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 600 * time.Second
	}
	payload := map[string]any{}
	if opts.ExePath != "" {
		payload["exe_path"] = opts.ExePath
	}
	if opts.ServiceName != "" {
		payload["name"] = opts.ServiceName
	}
	if len(opts.ExeArgs) > 0 {
		payload["exe_args"] = opts.ExeArgs
	}
	if opts.WorkingDirectory != "" {
		payload["working_directory"] = opts.WorkingDirectory
	}
	if opts.RemoveSCM {
		payload["remove_scm"] = true
	}
	return c.RunTask("windows.service-uninstall", payload, timeout)
}
