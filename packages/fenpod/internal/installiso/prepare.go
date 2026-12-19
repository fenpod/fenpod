package installiso

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod/internal/provision"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/repack"
	"github.com/fenpod/fenpod/packages/fenpod/internal/unattend"
)

// PrepareOptions controls Autounattend render + install ISO repack for create-vm.
type PrepareOptions struct {
	Spec             *qemu.CreateVmSpec
	UnattendTemplate string
	RepackCache      string
	VirtioISO        string
	DriverTree       string
	ImageIndexSet    bool
	SkipProvisioning bool                           // when true, Autounattend+virtio only (no agent SetupComplete)
	OnIndexResolved  func(index int, source string) // optional log hook
}

// NeedsRepack reports whether the spec still points at a stock (non-repacked) ISO.
func NeedsRepack(spec qemu.CreateVmSpec) bool {
	if spec.WindowsISO == "" {
		return false
	}
	if spec.InstallISORepacked {
		return false
	}
	if repack.IsRepackedInstallISOPath(spec.WindowsISO) {
		return false
	}
	return true
}

// PrepareForCreate renders Autounattend (when unattended), builds provisioning staging
// (agent + SetupComplete), and repacks the install ISO in place on spec.
func PrepareForCreate(opts PrepareOptions) error {
	if opts.Spec == nil {
		return fmt.Errorf("spec required")
	}
	spec := opts.Spec
	wantProvisioning := !opts.SkipProvisioning && !spec.AttendedInstall
	retailSource := spec.WindowsISO
	if spec.SourceWindowsISO != "" && !repack.IsRepackedInstallISOPath(spec.SourceWindowsISO) {
		retailSource = spec.SourceWindowsISO
	}

	if spec.WindowsISO != "" && repack.IsRepackedInstallISOPath(spec.WindowsISO) {
		if meta, err := repack.ReadMetadata(spec.WindowsISO); err == nil {
			if meta.SourceISO != "" {
				retailSource = meta.SourceISO
			}
			if meta.ProvisioningEmbedded || !wantProvisioning {
				spec.InstallISORepacked = true
				spec.ProvisioningEmbeddedInInstallISO = meta.ProvisioningEmbedded
				if meta.SourceISO != "" {
					spec.SourceWindowsISO = meta.SourceISO
				}
				if wantProvisioning {
					if err := useISOAgentToken(spec, meta.AgentToken); err != nil {
						return err
					}
					if err := recordInstallISO(spec, meta); err != nil {
						return err
					}
				}
				return nil
			}
			// Cached ISO lacks provisioning — re-repack from retail source.
			if retailSource != "" {
				if st, err := os.Stat(retailSource); err == nil && !st.IsDir() {
					spec.SourceWindowsISO = retailSource
					spec.WindowsISO = retailSource
					spec.InstallISORepacked = false
				}
			}
		}
	}
	if !NeedsRepack(*spec) {
		return nil
	}
	cache := opts.RepackCache
	if cache == "" {
		var err error
		cache, err = repack.DefaultCacheDir()
		if err != nil {
			return err
		}
	}
	virtio := opts.VirtioISO
	driverTree := opts.DriverTree
	if driverTree == "" {
		// Resolved here once so a missing driver source fails before the long repack.
		var err error
		driverTree, err = repack.EnsureDriverTree(virtio, cache)
		if err != nil {
			return fmt.Errorf("virtio-win: %w", err)
		}
	}
	repackOpts := repack.Options{
		SourceISO:         spec.WindowsISO,
		CacheDir:          cache,
		VirtioISO:         virtio,
		DriverTree:        driverTree,
		RequireAgentToken: env.AgentToken(),
	}
	var res *repack.Result
	var err error
	if spec.AttendedInstall {
		res, err = repack.EnsureMinimalRepackedInstallISO(repackOpts)
	} else {
		if !opts.ImageIndexSet {
			resolved, rerr := unattend.ResolveImageIndex(spec.WindowsISO)
			if rerr != nil {
				return fmt.Errorf("image resolve-index: %w", rerr)
			}
			spec.ImageIndex = resolved.Index
			if opts.OnIndexResolved != nil {
				opts.OnIndexResolved(resolved.Index, resolved.Source)
			}
		}
		osArch := "amd64"
		if runtime.GOARCH == "arm64" {
			osArch = "arm64"
		}
		outXML := filepath.Join(cache, "fenpod-unattend-rendered-"+spec.VMName+".xml")
		prepared, perr := unattend.PrepareForQEMUInstall(unattend.PrepareOptions{
			TemplatePath: opts.UnattendTemplate,
			OutputPath:   outXML,
			Params: unattend.RenderParams{
				ImageIndex: spec.ImageIndex,
				VMUser:     spec.VMUser,
				VMPassword: spec.VMPassword,
				VMHostname: spec.VMHostname,
				OSArch:     osArch,
			},
		})
		if perr != nil {
			return fmt.Errorf("autounattend render: %w", perr)
		}
		spec.AutounattendPath = prepared
		repackOpts.AutounattendXML = prepared

		if wantProvisioning {
			staging, serr := ensureProvisioningStaging(spec)
			if serr != nil {
				return serr
			}
			repackOpts.ProvisioningStaging = staging
		}
		res, err = repack.EnsureRepackedInstallISO(repackOpts)
	}
	if err != nil {
		return fmt.Errorf("install ISO repack: %w", err)
	}
	if _, err := os.Stat(res.ISOPath); err != nil {
		return fmt.Errorf("repacked ISO missing: %w", err)
	}
	if retailSource != "" && !repack.IsRepackedInstallISOPath(retailSource) {
		spec.SourceWindowsISO = retailSource
	} else if meta, merr := repack.ReadMetadata(res.ISOPath); merr == nil && meta.SourceISO != "" {
		spec.SourceWindowsISO = meta.SourceISO
	} else {
		spec.SourceWindowsISO = spec.WindowsISO
	}
	spec.WindowsISO = res.ISOPath
	spec.InstallISORepacked = true
	if res.Metadata.ProvisioningEmbedded {
		spec.ProvisioningEmbeddedInInstallISO = true
	}
	if wantProvisioning {
		if err := useISOAgentToken(spec, res.Metadata.AgentToken); err != nil {
			return err
		}
		if err := recordInstallISO(spec, res.Metadata); err != nil {
			return err
		}
	}
	return nil
}

// recordInstallISO writes the install ISO's fingerprint and agent token into the
// VM's own folder, so a saved install is keyed on what THIS VM was built with
// even if another VM's build rewrites the shared ISO sidecar meanwhile.
func recordInstallISO(spec *qemu.CreateVmSpec, meta repack.Metadata) error {
	if spec.VMName == "" {
		return nil
	}
	vmDir, err := paths.QemuVMDir(spec.VMName)
	if err != nil {
		return err
	}
	rec := repack.VMInstallRecord{Fingerprint: meta.Fingerprint}
	if meta.ProvisioningEmbedded && !meta.AttendedMinimal {
		rec.AgentToken = meta.AgentToken
	}
	return repack.WriteVMInstallRecord(vmDir, rec)
}

// useISOAgentToken makes the VM use the agent token embedded in its install ISO.
// A cached ISO keeps the token it was built with, so a VM directory that was
// destroyed and re-created (new random token) adopts the ISO's token instead of
// forcing a rebuild of the ISO. The staging copy follows, because create-vm
// restores the VM's token from it after a from-scratch wipe.
func useISOAgentToken(spec *qemu.CreateVmSpec, isoToken string) error {
	isoToken = strings.TrimSpace(isoToken)
	if isoToken == "" || env.AgentToken() != "" || spec.VMName == "" {
		// No token recorded for the ISO, or an explicit FENPOD_AGENT_TOKEN (which
		// the ISO was required to match): keep the VM's own token.
		return ensureAgentTokenForVM(spec.VMName)
	}
	vmDir, err := paths.QemuVMDir(spec.VMName)
	if err != nil {
		return err
	}
	if err := provision.WriteAgentToken(vmDir, isoToken); err != nil {
		return err
	}
	if staging, err := provisioningStagingDir(spec); err == nil {
		tokenPath := filepath.Join(staging, repack.AgentTokenFile)
		if raw, rerr := os.ReadFile(tokenPath); rerr == nil && strings.TrimSpace(string(raw)) != isoToken {
			if werr := os.WriteFile(tokenPath, []byte(isoToken+"\n"), 0o600); werr != nil {
				return werr
			}
		}
	}
	return nil
}

func provisioningStagingDir(spec *qemu.CreateVmSpec) (string, error) {
	harness := spec.RepoRoot
	if harness == "" {
		r, err := paths.ResolveHarnessRoot("")
		if err != nil {
			return "", err
		}
		harness = r
	}
	return filepath.Join(harness, paths.WindowsVMRelpath(), "cache", "provisioning-iso-staging"), nil
}

func ensureProvisioningStaging(spec *qemu.CreateVmSpec) (string, error) {
	harness := spec.RepoRoot
	if harness == "" {
		r, err := paths.ResolveHarnessRoot("")
		if err != nil {
			return "", err
		}
		harness = r
	}
	windowsVM := filepath.Join(harness, paths.WindowsVMRelpath())
	staging := filepath.Join(windowsVM, "cache", "provisioning-iso-staging")
	tokenVM, err := paths.QemuVMDir(spec.VMName)
	if err != nil {
		return "", err
	}
	if err := provision.PopulateProvisioningStaging(staging, provision.PopulateOptions{
		VMDir:       windowsVM,
		HarnessRoot: harness,
		TokenVMDir:  tokenVM,
		Catalog:     provision.EmptyCatalogSplit(),
	}); err != nil {
		return "", fmt.Errorf("provisioning staging: %w", err)
	}
	ok, errors := provision.ValidateProvisioningStaging(staging)
	if !ok {
		msg := "Provisioning staging validation failed:"
		for _, e := range errors {
			msg += "\n  - " + e
		}
		return "", fmt.Errorf("%s", msg)
	}
	return staging, nil
}

func ensureAgentTokenForVM(vmName string) error {
	if vmName == "" {
		return nil
	}
	vmDir, err := paths.QemuVMDir(vmName)
	if err != nil {
		return err
	}
	_, err = provision.EnsureAgentToken(vmDir)
	return err
}
