package repack

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod/internal/unattend"
)

// EnsureMinimalRepackedInstallISO builds an attended (manual OOBE) install ISO with Win11 bypasses.
func EnsureMinimalRepackedInstallISO(opts Options) (*Result, error) {
	if opts.SourceISO == "" || !fileExists(opts.SourceISO) {
		return nil, fmt.Errorf("Windows ISO not found: %s", opts.SourceISO)
	}
	if IsRepackedInstallISOPath(opts.SourceISO) {
		return nil, fmt.Errorf(
			"source ISO must be the retail Windows ISO, not a repacked cache: %s",
			opts.SourceISO,
		)
	}
	if opts.CacheDir == "" {
		return nil, fmt.Errorf("cache dir required")
	}
	if err := paths.MkdirAll(opts.CacheDir, 0o755); err != nil {
		return nil, err
	}

	tree := opts.DriverTree
	if tree == "" {
		var err error
		tree, err = EnsureDriverTree(opts.VirtioISO, opts.CacheDir)
		if err != nil {
			return nil, err
		}
	}

	fp, err := MinimalFingerprint(opts.SourceISO, tree, opts.ProvisioningStaging)
	if err != nil {
		return nil, err
	}
	output := CachePath(opts.CacheDir, fp, true)
	srcAbs, _ := filepath.Abs(opts.SourceISO)
	meta := Metadata{
		Fingerprint:          fp,
		SourceISO:            srcAbs,
		AttendedMinimal:      true,
		NopromptEFI:          EFINopromptRel,
		ProvisioningEmbedded: opts.ProvisioningStaging != "" && dirExists(opts.ProvisioningStaging),
	}

	if stored, ok := reusableCachedISO(output, meta, opts); ok {
		if err := verifyRepackedISOArchiveMinimal(output); err == nil {
			return &Result{ISOPath: output, Fingerprint: fp, Cached: true, Metadata: stored}, nil
		}
		invalidateCache(output)
	}
	if meta.ProvisioningEmbedded {
		meta.AgentToken = stagedAgentToken(opts.ProvisioningStaging)
	}

	if _, err := requireXorriso(); err != nil {
		return nil, err
	}

	removeStaleRepackDirs(opts.CacheDir, staleRepackAge)
	work, err := os.MkdirTemp(opts.CacheDir, "fenpod-iso-repack-attended-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)

	isoRoot := filepath.Join(work, "iso")
	outISO := filepath.Join(work, "out.iso")

	if err := ExtractISOTree(opts.SourceISO, isoRoot); err != nil {
		return nil, err
	}
	MakeTreeWritable(isoRoot)
	if opts.ProvisioningStaging != "" && dirExists(opts.ProvisioningStaging) {
		if err := CopyProvisioningStagingToISORoot(isoRoot, opts.ProvisioningStaging); err != nil {
			return nil, err
		}
	}
	if err := CopyDriverTree(tree, isoRoot); err != nil {
		return nil, err
	}
	guestInf := filepath.Join(isoRoot, VirtioGuestDirName, ViostorInfRel())
	if !fileExists(guestInf) {
		if err := CopyVirtioGuestTree(tree, isoRoot); err != nil {
			return nil, err
		}
	}
	osArch := "amd64"
	if VirtioWinArchDir() == "ARM64" {
		osArch = "arm64"
	}
	if err := unattend.WriteAttendedBypassAutounattend(filepath.Join(isoRoot, AutounattendRoot), osArch); err != nil {
		return nil, err
	}
	if err := VerifyMinimalRepackStagingTree(isoRoot); err != nil {
		return nil, err
	}
	if err := BuildRepackedISO(isoRoot, outISO); err != nil {
		return nil, err
	}
	if err := verifyRepackedISOArchiveMinimal(outISO); err != nil {
		return nil, err
	}
	_ = os.Remove(output)
	if err := os.Rename(outISO, output); err != nil {
		if err2 := copyFile(outISO, output); err2 != nil {
			return nil, err
		}
		_ = os.Remove(outISO)
	}
	if err := writeMetadata(output, meta); err != nil {
		return nil, err
	}
	removed, _ := PruneSuperseded(output, true)
	return &Result{
		ISOPath: output, Fingerprint: fp, Cached: false, Removed: removed, Metadata: meta,
	}, nil
}

func verifyRepackedISOArchiveMinimal(isoPath string) error {
	st, err := os.Stat(isoPath)
	if err != nil || st.Size() < MinRepackedISOBytes {
		return fmt.Errorf("repacked install ISO missing or too small: %s", isoPath)
	}
	bsdtar, err := LookPath("bsdtar")
	if err != nil {
		return nil
	}
	listing, err := captureStdout(bsdtar, "-tf", isoPath)
	if err != nil {
		return fmt.Errorf("could not verify repacked ISO %s: %w", filepath.Base(isoPath), err)
	}
	if !isoArchiveListsPath(listing, filepath.ToSlash(ViostorInfRel())) {
		return fmt.Errorf("repacked ISO %s missing %s — rebuild required", filepath.Base(isoPath), ViostorInfRel())
	}
	if !isoArchiveListsPath(listing, AutounattendRoot) {
		return fmt.Errorf("attended repack ISO %s missing %s", filepath.Base(isoPath), AutounattendRoot)
	}
	return nil
}
