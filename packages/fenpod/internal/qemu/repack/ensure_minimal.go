package repack

import (
	"fmt"
	"os"
	"path/filepath"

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
	if err := os.MkdirAll(opts.CacheDir, 0o755); err != nil {
		return nil, err
	}

	tree := opts.DriverTree
	if tree == "" {
		virtioPath := opts.VirtioISO
		if virtioPath == "" {
			var err error
			virtioPath, err = EnsureVirtioISO("", opts.CacheDir)
			if err != nil {
				return nil, err
			}
			if virtioPath == "" {
				return nil, fmt.Errorf("virtio-win.iso is required for attended install repack")
			}
		}
		guestTree := filepath.Join(opts.CacheDir, "virtio-win-driver-tree")
		var err error
		tree, err = EnsureDriverTreeFromVirtioISO(virtioPath, guestTree)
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

	if !opts.Force && metadataMatches(output, meta) {
		if st, err := os.Stat(output); err == nil && st.Size() > MinRepackedISOBytes {
			if err := verifyRepackedISOArchiveMinimal(output); err == nil {
				return &Result{ISOPath: output, Fingerprint: fp, Cached: true, Metadata: meta}, nil
			}
			invalidateCache(output)
		}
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
