package workloadhints

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// Section is the optional "hints" object of a project's catalog merge file. It
// tells the apply step things about that project's own packages which the
// catalog entry does not say: which must run on every apply, which may install
// while Visual Studio does, which guest logs to show while one runs.
//
//	"hints": {
//	  "always_run": ["my-deploy", "my-smoke-test"],
//	  "overlap_safe_with_visual_studio": ["my-git"],
//	  "visual_studio_packages": ["my-visual-studio"],
//	  "live_log_tails": {"my-deploy": ["C:\\ProgramData\\fenpod\\logs\\my-deploy.log"]},
//	  "diagnostic_logs": ["my-deploy.log"],
//	  "repo_zip_hints": {"my-repo.zip": "run scripts/package-repo.sh first"}
//	}
type Section struct {
	AlwaysRun                   []string            `json:"always_run"`
	OverlapSafeWithVisualStudio []string            `json:"overlap_safe_with_visual_studio"`
	VisualStudioPackages        []string            `json:"visual_studio_packages"`
	LiveLogTails                map[string][]string `json:"live_log_tails"`
	DiagnosticLogs              []string            `json:"diagnostic_logs"`
	RepoZipHints                map[string]string   `json:"repo_zip_hints"`
}

// LoadCatalogMergeFiles registers the "hints" section of each catalog merge file
// (a project's own and those of the projects it depends on). A file without the
// section, or a missing file, registers nothing; loading the same file twice
// changes nothing.
func LoadCatalogMergeFiles(paths []string) error {
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue // the catalog loader reports a missing merge file
		}
		if err != nil {
			return err
		}
		var doc struct {
			Hints *json.RawMessage `json:"hints"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			continue // not valid JSON: the catalog loader reports it with details
		}
		if doc.Hints == nil {
			continue
		}
		var section Section
		if err := json.Unmarshal(*doc.Hints, &section); err != nil {
			return fmt.Errorf("%s: \"hints\": %w", path, err)
		}
		section.register()
	}
	return nil
}

func (s Section) register() {
	RegisterAlwaysRun(s.AlwaysRun...)
	RegisterOverlapSafeWithVisualStudio(s.OverlapSafeWithVisualStudio...)
	RegisterVisualStudioPackage(s.VisualStudioPackages...)
	for id, tails := range s.LiveLogTails {
		RegisterLiveLogTails(id, tails...)
	}
	RegisterDiagnosticLogs(s.DiagnosticLogs...)
	for zip, hint := range s.RepoZipHints {
		RegisterRepoZipHint(zip, hint)
	}
}
