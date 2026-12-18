package provision

import (
	"fmt"
	"os"
	"path/filepath"
)

type BuildISOOptions struct {
	VMDir       string
	HarnessRoot string
	TokenVMDir  string
	OutputISO   string
	Catalog     *CatalogSplit
}

// BuildProvisioningISO populates staging, fail-closed validates layout, then builds the ISO.
func BuildProvisioningISO(opts BuildISOOptions) (string, error) {
	if opts.VMDir == "" {
		return "", fmt.Errorf("vm_dir required")
	}
	out := opts.OutputISO
	if out == "" {
		out = DefaultProvisioningISOPath(opts.VMDir)
	}
	staging := filepath.Join(opts.VMDir, "cache", "provisioning-iso-staging")
	if err := PopulateProvisioningStaging(staging, PopulateOptions{
		VMDir:       opts.VMDir,
		HarnessRoot: opts.HarnessRoot,
		TokenVMDir:  opts.TokenVMDir,
		Catalog:     opts.Catalog, // nil → EmptyCatalogSplit inside Populate
	}); err != nil {
		return "", err
	}
	ok, errors := ValidateProvisioningStaging(staging)
	if !ok {
		msg := "Provisioning staging validation failed:"
		for _, e := range errors {
			msg += "\n  - " + e
		}
		return "", fmt.Errorf("%s", msg)
	}
	if err := RunMkiso(staging, out); err != nil {
		return "", err
	}
	if st, err := os.Stat(out); err != nil || st.IsDir() || st.Size() == 0 {
		return "", fmt.Errorf("provisioning ISO missing or empty after mkiso: %s", out)
	}
	return out, nil
}
