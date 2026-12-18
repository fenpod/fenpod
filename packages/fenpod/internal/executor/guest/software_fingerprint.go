package guest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

// SoftwareFingerprint identifies what a catalog plan installs: the plan itself
// (packages, their order and arguments, artifact hashes) and the content of
// every script and file the plan copies into the guest. Two runs with the same
// fingerprint ask for the same software. It is empty for a plan with no steps.
//
// It does not say which version a package manager picks for "latest": whoever
// keeps a VM by this fingerprint must limit how long it is reused.
func SoftwareFingerprint(plan map[string]any, proj *project.Project, harnessRoot string) (string, error) {
	if planSteps(plan) == 0 {
		return "", nil
	}
	// Enrichment mutates the plan: work on a copy.
	raw, err := json.Marshal(plan) // map keys are sorted: stable
	if err != nil {
		return "", err
	}
	var clone map[string]any
	if err := json.Unmarshal(raw, &clone); err != nil {
		return "", err
	}
	h := sha256.New()
	fmt.Fprintf(h, "plan\n%s\n", raw)
	if harnessRoot != "" {
		copies, err := EnrichCatalogPlanPostScripts(clone, proj, harnessRoot)
		if err != nil {
			return "", err
		}
		sort.Slice(copies, func(i, j int) bool {
			if copies[i][1] != copies[j][1] {
				return copies[i][1] < copies[j][1]
			}
			return copies[i][0] < copies[j][0]
		})
		for _, c := range copies {
			sum, err := hashPath(c[0])
			if err != nil {
				return "", fmt.Errorf("fingerprint %s: %w", c[0], err)
			}
			fmt.Fprintf(h, "file\n%s\n%s\n", c[1], sum)
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:32], nil
}

func planSteps(plan map[string]any) int {
	switch steps := plan["steps"].(type) {
	case []any:
		return len(steps)
	case []map[string]any:
		return len(steps)
	}
	return 0
}

// hashPath hashes a file, or a folder with the names and contents of all its files.
func hashPath(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return hashFile(path)
	}
	h := sha256.New()
	err = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(path, p)
		if err != nil {
			return err
		}
		sum, err := hashFile(p)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s\n%s\n", filepath.ToSlash(rel), sum)
		return nil
	}) // WalkDir visits in lexical order: stable
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
