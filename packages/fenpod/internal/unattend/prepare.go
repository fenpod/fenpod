package unattend

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// PrepareOptions controls inject → render → WinPE patch pipeline.
type PrepareOptions struct {
	TemplatePath string // empty → resolve bundled
	OutputPath   string // required
	Params       RenderParams
	SkipHooks    bool // when input is already injected
	SkipWinPE    bool
	EFISizeMB    int
}

// PrepareForQEMUInstall writes a fully rendered Autounattend for repack/create-vm.
func PrepareForQEMUInstall(opts PrepareOptions) (string, error) {
	if opts.OutputPath == "" {
		return "", fmt.Errorf("output path required")
	}
	if opts.EFISizeMB == 0 {
		opts.EFISizeMB = 260
	}
	params := mergeParams(opts.Params)

	src := opts.TemplatePath
	if src == "" {
		var err error
		src, err = ResolveTemplate()
		if err != nil {
			return "", err
		}
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	raw := string(b)

	if !opts.SkipHooks && (HasPlaceholders(raw) || !strings.Contains(raw, "ChildCompletion")) {
		injected, err := InjectSpecializeHooks(raw)
		if err != nil {
			return "", fmt.Errorf("inject specialize hooks: %w", err)
		}
		raw = injected
	}

	if HasPlaceholders(raw) {
		rendered, err := RenderText(raw, params)
		if err != nil {
			return "", err
		}
		raw = rendered
	}

	if !opts.SkipWinPE {
		patched, err := InjectQEMUWinPEVirtioDriverPaths(raw, params.OSArch)
		if err != nil {
			return "", err
		}
		raw = PatchQEMUUEFIPartitionSize(patched, opts.EFISizeMB)
	}

	if err := ValidateXML(raw, ProfileQEMUInstall, opts.OutputPath); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(opts.OutputPath), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(opts.OutputPath, []byte(raw), 0o644); err != nil {
		return "", err
	}
	return opts.OutputPath, nil
}

func mergeParams(p RenderParams) RenderParams {
	d := DefaultRenderParams()
	if p.ImageIndex > 0 {
		d.ImageIndex = p.ImageIndex
	}
	if p.VMUser != "" {
		d.VMUser = p.VMUser
	}
	if p.VMPassword != "" {
		d.VMPassword = p.VMPassword
	}
	if p.VMHostname != "" {
		d.VMHostname = p.VMHostname
	}
	if p.OSArch != "" {
		d.OSArch = p.OSArch
	}
	if p.Locale != "" {
		d.Locale = p.Locale
	}
	if p.Language != "" {
		d.Language = p.Language
	}
	if p.TimeZone != "" {
		d.TimeZone = p.TimeZone
	}
	if p.UserFullName != "" {
		d.UserFullName = p.UserFullName
	}
	if p.ProductKey != "" {
		d.ProductKey = p.ProductKey
	}
	// FirmwareUEFI defaults true; only false if explicitly set via zero-value is ambiguous —
	// keep default true always for QEMU virt (Python always True).
	d.FirmwareUEFI = true
	return d
}
