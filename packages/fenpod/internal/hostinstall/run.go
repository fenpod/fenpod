package hostinstall

import (
	"fmt"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/hostdetect"
	"github.com/fenpod/fenpod/packages/fenpod/internal/hostlegal"
)

// RunResult is legal → install → detect for one host tool.
type RunResult struct {
	OK             bool               `json:"ok"`
	Status         string             `json:"status"`
	Message        string             `json:"message"`
	Implementation string             `json:"implementation"`
	ToolID         string             `json:"tool_id"`
	Installed      bool               `json:"installed"`
	Version        string             `json:"version,omitempty"`
	Install        *Result            `json:"install,omitempty"`
	Detect         *hostdetect.Result `json:"detect,omitempty"`
	Extra          map[string]any     `json:"extra,omitempty"`
}

// RunOpts controls host install orchestration.
type RunOpts struct {
	DryRun           bool
	Yes              bool
	Force            bool
	AcceptLicenseIDs []string
	AcceptancesPath  string
	DetectOpts       hostdetect.Options
}

// Run resolves legal acceptance, installs via catalog provider, then re-detects.
func Run(cat map[string]any, tool catalog.ResolvedHostTool, opts RunOpts) (RunResult, error) {
	out := RunResult{
		Implementation: "go",
		ToolID:         tool.ToolID,
	}
	detBefore := hostdetect.Detect(tool.ToolID, tool.Detect, tool.MinVersion, opts.DetectOpts)
	if detBefore.Installed && !opts.Force {
		out.OK = true
		out.Status = "already_installed"
		out.Message = detBefore.Detail
		out.Installed = true
		out.Version = detBefore.Version
		out.Detect = &detBefore
		return out, nil
	}

	digest, err := hostlegal.CatalogManifestSHA256(cat)
	if err != nil {
		return out, fmt.Errorf("catalog digest: %w", err)
	}
	legal := hostlegal.NormalizeBlock(tool.Legal)
	if legal == nil {
		legal = hostlegal.ForHostEntry(map[string]any{"legal": tool.Legal}, tool.Install)
	}
	if err := hostlegal.EnsureAcceptance(tool.ToolID, legal, digest, hostlegal.EnsureOpts{
		Yes: opts.Yes, AcceptLicenseIDs: opts.AcceptLicenseIDs, Path: opts.AcceptancesPath,
	}); err != nil {
		out.OK = false
		out.Status = "license_required"
		out.Message = err.Error()
		out.Detect = &detBefore
		return out, err
	}

	inst, err := Install(tool, Options{DryRun: opts.DryRun})
	if err != nil {
		out.OK = false
		out.Status = "install_error"
		out.Message = err.Error()
		out.Detect = &detBefore
		return out, err
	}
	out.Install = &inst
	if !inst.OK {
		out.OK = false
		out.Status = inst.Status
		out.Message = inst.Message
		out.Detect = &detBefore
		if inst.NeedsUserAction {
			return out, nil
		}
		return out, fmt.Errorf("%s", inst.Message)
	}
	if opts.DryRun {
		out.OK = true
		out.Status = "planned"
		out.Message = inst.Message
		out.Detect = &detBefore
		return out, nil
	}

	detAfter := hostdetect.Detect(tool.ToolID, tool.Detect, tool.MinVersion, opts.DetectOpts)
	out.Detect = &detAfter
	out.Installed = detAfter.Installed
	out.Version = detAfter.Version
	if detAfter.Installed {
		out.OK = true
		out.Status = "installed"
		out.Message = detAfter.Detail
		return out, nil
	}
	out.OK = false
	out.Status = "not_detected"
	out.Message = fmt.Sprintf(
		"Install finished but %s not detected — complete any GUI installer, open a new terminal if needed, then: fenpod host status %s",
		tool.DisplayName, tool.ToolID,
	)
	return out, fmt.Errorf("%s", out.Message)
}
