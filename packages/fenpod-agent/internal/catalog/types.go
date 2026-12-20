package catalog

import (
	"time"

	corecatalog "github.com/fenpod/fenpod/packages/fenpod-core/catalog"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
)

// Plan and Step live in fenpod-core (shared host/guest catalog plan v1).
type Plan = corecatalog.Plan
type Step = corecatalog.Step

// InstallSpec is the decoded install hashtable for a step.
type InstallSpec map[string]any

// PackageStepPayload is the fenpod.catalog-package task body.
type PackageStepPayload struct {
	Provider     string      `json:"provider"`
	PackageID    string      `json:"package_id"`
	Install      InstallSpec `json:"install"`
	ArtifactPath string      `json:"artifact_path,omitempty"`
	Progress     ProgressEnv `json:"progress,omitempty"`
	LogPath      string      `json:"log_path,omitempty"`
}

// PlanPayload is the fenpod.catalog-plan task body.
type PlanPayload struct {
	Plan            Plan   `json:"plan"`
	ProgressDir     string `json:"progress_dir,omitempty"`
	RunID           string `json:"run_id,omitempty"`
	LogPath         string `json:"log_path,omitempty"`
	ContinueOnError bool   `json:"continue_on_error,omitempty"`
}

// ProgressEnv mirrors FENPOD_PROGRESS_* fields for reporter wiring.
type ProgressEnv struct {
	RunID       string `json:"run_id"`
	ProgressDir string `json:"progress_dir"`
	Step        int    `json:"step"`
	Total       int    `json:"total"`
	PackageID   string `json:"package_id,omitempty"`
	Provider    string `json:"provider,omitempty"`
	Phase       string `json:"phase,omitempty"`
}

// StepResult is returned by RunProviderStep.
type StepResult struct {
	Status          string `json:"status"`
	ExitCode        int    `json:"exitCode"`
	RebootRequested bool   `json:"rebootRequested,omitempty"`
}

// PlanRunResult summarizes RunPlan output.
type PlanRunResult struct {
	StepsRun        int    `json:"stepsRun"`
	Failures        int    `json:"failures"`
	RebootRequested bool   `json:"rebootRequested"`
	ExitCode        int    `json:"exitCode"`
	Message         string `json:"message,omitempty"`
}

// RunState tracks mutable state for a single plan or provider run.
type RunState struct {
	RebootRequested bool
	// wingetInstalled is what winget reported as installed when the run's first
	// winget step asked (lower-cased ids); wingetInstalledAsked says it was asked.
	wingetInstalled      map[string]bool
	wingetInstalledAsked bool
	// networkWaited is the time spent waiting for the internet so far.
	networkWaited time.Duration
}

// ProviderContext carries runtime dependencies for provider steps.
type ProviderContext struct {
	LogPath          string
	OnProgress       func(status, message string)
	State            *RunState
	Paths            fsutil.PathScope
	ArtifactHTTPBase string
}
