package automate

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/imagedl"
	"github.com/fenpod/fenpod/packages/fenpod/internal/installiso"
	"github.com/fenpod/fenpod/packages/fenpod/internal/prefetch"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/repack"
	"github.com/fenpod/fenpod/packages/fenpod/internal/scratch"
	"github.com/fenpod/fenpod/packages/fenpod/internal/state"
)

func destroyAuthorized(opts *Options) bool {
	if opts != nil && opts.ConfirmDestroy {
		return true
	}
	return env.AllowDestroy()
}

func destroyForFromScratch(opts *Options, res *Result) error {
	if opts == nil || !opts.FromScratch {
		return nil
	}
	if !destroyAuthorized(opts) {
		return fmt.Errorf(
			"--from-scratch requires --confirm or FENPOD_ALLOW_DESTROY=1 (or FENPOD_E2E_ALLOW_DESTROY=1); "+
				"refuses to wipe ~/.fenpod/qemu/%s/",
			opts.VMName,
		)
	}
	// Always drop host durable/checkpoint first — even when the VM is already
	// absent. Skipping this left guest-apply-durable-ok.json from a prior guest
	// reincarnation and caused toolchain packages (e.g. net48-devpack) to be
	// skipped on a fresh disk (MSB3644).
	clearFromScratchHostApplyState(opts)

	vmDir, st, err := opts.Inspect(opts.VMName)
	if err != nil {
		return err
	}
	if st == qemu.VMAbsent {
		res.Warnings = append(res.Warnings, fmt.Sprintf("--from-scratch: VM %q already absent", opts.VMName))
		return nil
	}
	destroyFn := opts.DestroyVM
	if destroyFn == nil {
		destroyFn = qemu.DestroyVM
	}
	// The install ISO is prepared before this step and recorded in the VM's folder.
	// Without that record no saved install can be reused or kept.
	record, recordErr := repack.ReadVMInstallRecord(vmDir)
	destroyed, err := destroyFn(opts.VMName, true)
	if err != nil {
		return fmt.Errorf("from-scratch destroy: %w", err)
	}
	if recordErr == nil {
		if err := repack.WriteVMInstallRecord(vmDir, record); err != nil {
			return fmt.Errorf("from-scratch: keep the install record: %w", err)
		}
	}
	res.Warnings = append(res.Warnings, destroyed.Message)
	res.VMDir = vmDir
	return nil
}

func clearFromScratchHostApplyState(opts *Options) {
	if opts == nil || opts.ProjectDir == "" {
		return
	}
	p, err := project.LoadForCLI(opts.ProjectDir)
	if err != nil {
		return
	}
	scratch.ClearFromScratchApplyState(&p)
}

func ensureCreateSpecISO(opts *Options) (string, error) {
	spec := &opts.CreateSpec
	if spec.VMName == "" {
		spec.VMName = opts.VMName
	}
	if spec.RepoRoot == "" {
		spec.RepoRoot = opts.HarnessRoot
	}
	if strings.TrimSpace(spec.WindowsISO) != "" {
		if err := installiso.PrepareForCreate(installiso.PrepareOptions{Spec: spec}); err != nil {
			return "", err
		}
		return fmt.Sprintf("install ISO ready (%s)", spec.WindowsISO), nil
	}

	imageID, err := resolveImageManifestID(opts)
	if err != nil {
		return "", err
	}
	if imageID == "" {
		return "", fmt.Errorf(
			"no --windows-iso and no windows.install.image in project state — pass --windows-iso or set an image alias",
		)
	}
	ensured, err := imagedl.EnsureISODownloaded(imagedl.EnsureISOOptions{ImageID: imageID})
	if err != nil {
		return "", fmt.Errorf("ensure ISO %s: %w", imageID, err)
	}
	spec.WindowsISO = ensured.Path
	if err := installiso.PrepareForCreate(installiso.PrepareOptions{Spec: spec}); err != nil {
		return "", err
	}
	return fmt.Sprintf("ensured+repacked %s → %s", imageID, spec.WindowsISO), nil
}

func resolveImageManifestID(opts *Options) (string, error) {
	if opts.CreateSpec.WindowsISO != "" {
		return "", nil
	}
	var proj *project.Project
	if opts.ProjectDir != "" {
		if p, err := project.LoadForCLI(opts.ProjectDir); err == nil {
			proj = &p
		}
	}
	sp := prefetch.ResolveStatePath(proj, "")
	if sp == "" {
		return "", nil
	}
	doc, err := state.LoadDocument(sp)
	if err != nil {
		return "", err
	}
	alias := catalog.WindowsImageAliasFromState(doc)
	if alias == "" {
		return "", nil
	}
	mergeOpts := catalog.LoadMergedOptions{
		Repo:         opts.HarnessRoot,
		PreferRemote: true,
	}
	if proj != nil {
		mergeOpts.Workspace = proj.WorkspaceRoot
		mergeOpts.ExtraPaths = append([]string{}, proj.CatalogMergePaths...)
	}
	cat, err := catalog.LoadMergedCatalog(mergeOpts)
	if err != nil {
		return "", err
	}
	img, err := catalog.ResolveWindowsImageAlias(cat, alias, runtime.GOARCH, runtime.GOOS)
	if err != nil {
		return "", err
	}
	return img.ImageManifestID, nil
}
