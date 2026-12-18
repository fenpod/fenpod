package guest

import (
	"os"
	"path/filepath"
	"testing"
)

func fingerprintPlan(hook string) map[string]any {
	install := map[string]any{"winget_id": "Git.Git"}
	if hook != "" {
		install["post_script"] = hook
		install["post_script_root"] = "harness"
	}
	return map[string]any{
		"version": 1,
		"steps": []any{
			map[string]any{"package_id": "git", "provider": "winget", "install": install},
			map[string]any{"package_id": "7zip", "provider": "winget", "install": map[string]any{"winget_id": "7zip.7zip"}},
		},
	}
}

func TestSoftwareFingerprintIsStableAndDoesNotTouchThePlan(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "hook.ps1"), []byte("# v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := fingerprintPlan("hook.ps1")
	a, err := SoftwareFingerprint(plan, nil, root)
	if err != nil || len(a) != 32 {
		t.Fatalf("%q %v", a, err)
	}
	install := plan["steps"].([]any)[0].(map[string]any)["install"].(map[string]any)
	if _, touched := install["post_script_guest"]; touched {
		t.Fatal("the caller's plan must not be changed")
	}
	b, _ := SoftwareFingerprint(fingerprintPlan("hook.ps1"), nil, root)
	if a != b {
		t.Fatalf("same plan, same files: %s != %s", a, b)
	}
}

func TestSoftwareFingerprintChangesWithPlanAndScriptContent(t *testing.T) {
	root := t.TempDir()
	hook := filepath.Join(root, "hook.ps1")
	if err := os.WriteFile(hook, []byte("# v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	base, _ := SoftwareFingerprint(fingerprintPlan("hook.ps1"), nil, root)

	if err := os.WriteFile(hook, []byte("# v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	edited, _ := SoftwareFingerprint(fingerprintPlan("hook.ps1"), nil, root)
	if edited == base {
		t.Fatal("an edited script is different software")
	}

	other := fingerprintPlan("hook.ps1")
	other["steps"] = append(other["steps"].([]any), map[string]any{"package_id": "x", "provider": "winget", "install": map[string]any{"winget_id": "X.X"}})
	added, _ := SoftwareFingerprint(other, nil, root)
	if added == edited {
		t.Fatal("another package list is different software")
	}

	swapped := fingerprintPlan("hook.ps1")
	steps := swapped["steps"].([]any)
	steps[0], steps[1] = steps[1], steps[0]
	reordered, _ := SoftwareFingerprint(swapped, nil, root)
	if reordered == edited {
		t.Fatal("install order is part of the fingerprint")
	}
}

func TestSoftwareFingerprintEmptyPlanAndMissingScript(t *testing.T) {
	if fp, err := SoftwareFingerprint(map[string]any{"version": 1, "steps": []any{}}, nil, t.TempDir()); fp != "" || err != nil {
		t.Fatalf("nothing to install has no fingerprint: %q %v", fp, err)
	}
	if fp, err := SoftwareFingerprint(fingerprintPlan("missing.ps1"), nil, t.TempDir()); err == nil || fp != "" {
		t.Fatalf("a script that cannot be read must be an error: %q %v", fp, err)
	}
}

func TestSoftwareFingerprintIgnoresWhereFilesWerePutInTheGuest(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "hook.ps1"), []byte("# v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := SoftwareFingerprint(fingerprintPlan("hook.ps1"), nil, root)
	if err != nil {
		t.Fatal(err)
	}
	// The same plan after staging and enrichment, as the apply step leaves it.
	staged := fingerprintPlan("hook.ps1")
	if _, err := EnrichCatalogPlanPostScripts(staged, nil, root); err != nil {
		t.Fatal(err)
	}
	staged["steps"].([]any)[1].(map[string]any)["artifact_path"] = `C:\ProgramData\fenpod\catalog-staging\7z.exe`
	after, err := SoftwareFingerprint(staged, nil, root)
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatalf("staging must not change what the software is: %s != %s", before, after)
	}
}
