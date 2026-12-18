package hostlegal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeAndMerge(t *testing.T) {
	entry := map[string]any{
		"legal": map[string]any{
			"summary":    "base",
			"acceptance": "required_before_install",
			"documents": []any{
				map[string]any{"id": "a", "title": "A", "url": "https://example.com/a"},
			},
		},
	}
	mapping := map[string]any{
		"legal": map[string]any{
			"install_notes": "platform note",
		},
	}
	merged := ForHostEntry(entry, mapping)
	if merged == nil {
		t.Fatal("expected merged legal")
	}
	if merged.InstallNotes != "platform note" {
		t.Fatalf("install_notes=%q", merged.InstallNotes)
	}
	if merged.Acceptance != "required_before_install" {
		t.Fatalf("acceptance=%q", merged.Acceptance)
	}
	if !AcceptanceRequired(merged) {
		t.Fatal("expected acceptance required")
	}
	if len(merged.Documents) != 1 || merged.Documents[0].ID != "a" {
		t.Fatalf("documents=%v", merged.Documents)
	}
}

func TestCatalogDigestStable(t *testing.T) {
	cat := map[string]any{
		"version": 1,
		"host_tools": map[string]any{
			"qemu": map[string]any{"display_name": "QEMU"},
		},
		"packages": map[string]any{},
	}
	a, err := CatalogManifestSHA256(cat)
	if err != nil {
		t.Fatal(err)
	}
	b, err := CatalogManifestSHA256(cat)
	if err != nil {
		t.Fatal(err)
	}
	if a != b || len(a) != 64 {
		t.Fatalf("digest unstable a=%s b=%s", a, b)
	}
}

func TestRecordAndMissing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "acceptances.json")
	docs := []Document{{ID: "lic-a", Title: "A", URL: "https://example.com/a"}}
	sha := strings.Repeat("a", 64)
	missing := MissingDocumentIDs(docs, "qemu", sha, path)
	if len(missing) != 1 || missing[0] != "lic-a" {
		t.Fatalf("missing=%v", missing)
	}
	if _, err := RecordAcceptances([]string{"lic-a"}, "qemu", sha, "cli_flag", path); err != nil {
		t.Fatal(err)
	}
	if still := MissingDocumentIDs(docs, "qemu", sha, path); len(still) != 0 {
		t.Fatalf("still missing=%v", still)
	}
	rows := ListAcceptances(path)
	if len(rows) != 1 || rows[0].Method != "cli_flag" {
		t.Fatalf("rows=%v", rows)
	}
	other := strings.Repeat("b", 64)
	if still := MissingDocumentIDs(docs, "qemu", other, path); len(still) != 1 {
		t.Fatalf("digest change should miss: %v", still)
	}
}

func TestEnsureYes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "acceptances.json")
	legal := &Block{
		Acceptance: "required_before_install",
		Documents:  []Document{{ID: "lic-a", Title: "A", URL: "https://example.com/a"}},
	}
	sha := strings.Repeat("c", 64)
	if err := EnsureAcceptance("qemu", legal, sha, EnsureOpts{Path: path}); err == nil {
		t.Fatal("expected error without --yes")
	}
	if err := EnsureAcceptance("qemu", legal, sha, EnsureOpts{Yes: true, Path: path}); err != nil {
		t.Fatal(err)
	}
	if MissingDocumentIDs(legal.Documents, "qemu", sha, path) != nil && len(MissingDocumentIDs(legal.Documents, "qemu", sha, path)) != 0 {
		t.Fatal("expected recorded")
	}
}

func TestFormatTextNoLegal(t *testing.T) {
	text := FormatText("qemu", "QEMU", nil, "")
	if !strings.Contains(text, "No legal block") {
		t.Fatalf("text=%q", text)
	}
	_ = os.TempDir()
}
