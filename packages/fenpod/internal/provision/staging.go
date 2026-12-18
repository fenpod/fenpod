package provision

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/executor/guest"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

type PopulateOptions struct {
	VMDir       string
	HarnessRoot string
	TokenVMDir  string
	Catalog     *CatalogSplit
	Project     *project.Project
}

func provisioningPayloadDir(vmDir string) string {
	if envDir := strings.TrimSpace(os.Getenv("FENPOD_PROVISIONING_PAYLOAD_DIR")); envDir != "" {
		if st, err := os.Stat(envDir); err == nil && st.IsDir() {
			return envDir
		}
		return ""
	}
	local := filepath.Join(vmDir, "provisioning-payload")
	if st, err := os.Stat(local); err == nil && st.IsDir() {
		return local
	}
	return ""
}

func markerComment() string {
	return "Empty marker: specialize pass finds this volume and copies payload to " + env.ProvisioningGuestRootWin() + "."
}

func PopulateProvisioningStaging(staging string, opts PopulateOptions) error {
	harnessVM := windowsVMDir(opts.HarnessRoot)
	if harnessVM == "" {
		harnessVM = opts.VMDir
	}
	if _, err := os.Stat(staging); err == nil {
		if err := os.RemoveAll(staging); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(staging, env.ProvisioningMarker()), []byte(markerComment()+"\n"), 0o644); err != nil {
		return err
	}
	if err := WriteSpecializeStageScripts(staging, harnessVM); err != nil {
		return err
	}
	if err := WriteUACPolicyToStaging(staging); err != nil {
		return err
	}
	if err := WriteWUDeferPolicyToStaging(staging); err != nil {
		return err
	}
	if err := CopyGuestHostToolsToStaging(staging, opts.HarnessRoot); err != nil {
		return err
	}
	if err := StageFenpodAgent(staging, opts.VMDir, opts.TokenVMDir); err != nil {
		return err
	}
	if err := WriteSetupCompleteAgentCMD(staging); err != nil {
		return err
	}
	scriptsDir := filepath.Join(staging, "scripts")
	if err := os.MkdirAll(scriptsDir, 0o755); err != nil {
		return err
	}
	catalog := opts.Catalog
	if catalog == nil {
		// create-vm / health-gate / nil callers still need plan JSON on the ISO.
		catalog = EmptyCatalogSplit()
	}
	plans := []map[string]any{}
	if catalog.InitialPlan != nil {
		plans = append(plans, catalog.InitialPlan)
	}
	if catalog.AdditionalPlan != nil {
		plans = append(plans, catalog.AdditionalPlan)
	}
	if len(plans) > 0 {
		copies, err := guest.CollectPostScriptCopiesFromPlans(plans, opts.Project, opts.HarnessRoot)
		if err != nil {
			return err
		}
		if errs := guest.CopyPostScriptFilesToDir(copies, scriptsDir); len(errs) > 0 {
			return fmt.Errorf("post_script staging: %s", strings.Join(errs, "; "))
		}
	}
	if src := provisioningPayloadDir(opts.VMDir); src != "" {
		if err := copyTree(src, filepath.Join(staging, "payload")); err != nil {
			return err
		}
	}
	return WriteCatalogPlansToStaging(staging, catalog)
}
