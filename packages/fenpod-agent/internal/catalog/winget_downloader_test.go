package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func downloaderOf(t *testing.T, raw []byte) string {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, raw)
	}
	network, _ := doc["network"].(map[string]any)
	s, _ := network["downloader"].(string)
	return s
}

func TestMergeWingetDownloader(t *testing.T) {
	out, changed := mergeWingetDownloader(nil, "wininet", false)
	if !changed || downloaderOf(t, out) != "wininet" {
		t.Fatalf("empty file: changed=%v %s", changed, out)
	}
	out, changed = mergeWingetDownloader([]byte("\ufeff{\"visual\":{\"progressBar\":\"rainbow\"},\"network\":{\"doProgressTimeoutInSeconds\":20}}"), "wininet", false)
	if !changed || downloaderOf(t, out) != "wininet" {
		t.Fatalf("existing settings: changed=%v %s", changed, out)
	}
	var doc map[string]any
	_ = json.Unmarshal(out, &doc)
	if doc["visual"] == nil || doc["network"].(map[string]any)["doProgressTimeoutInSeconds"] == nil {
		t.Fatalf("other settings must survive: %s", out)
	}
}

func TestMergeWingetDownloaderRespectsAnExistingChoice(t *testing.T) {
	in := []byte(`{"network":{"downloader":"do"}}`)
	if out, changed := mergeWingetDownloader(in, "wininet", false); changed || string(out) != string(in) {
		t.Fatalf("the user's choice must win: %s", out)
	}
	if out, changed := mergeWingetDownloader(in, "wininet", true); !changed || downloaderOf(t, out) != "wininet" {
		t.Fatalf("force: %s", out)
	}
	if _, changed := mergeWingetDownloader([]byte(`{"network":{"downloader":"wininet"}}`), "wininet", true); changed {
		t.Fatal("same value is not a change")
	}
}

func TestMergeWingetDownloaderLeavesUnreadableFilesAlone(t *testing.T) {
	for _, in := range []string{"{ // comment\n \"network\": {} }", "not json", `{"network":"x"}`} {
		if out, changed := mergeWingetDownloader([]byte(in), "wininet", true); changed || string(out) != in {
			t.Fatalf("%q must stay untouched, got %q", in, out)
		}
	}
}

func TestApplyWingetDownloaderWritesOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Settings", "defaultState", "settings.json")
	changed, err := applyWingetDownloader(path, "wininet", false)
	if err != nil || !changed {
		t.Fatalf("first write: %v %v", changed, err)
	}
	raw, _ := os.ReadFile(path)
	if downloaderOf(t, raw) != "wininet" {
		t.Fatalf("%s", raw)
	}
	if changed, err := applyWingetDownloader(path, "wininet", false); err != nil || changed {
		t.Fatalf("second write must be a no-op: %v %v", changed, err)
	}
}

func TestWingetDownloaderChoice(t *testing.T) {
	for raw, want := range map[string]string{"": "wininet", "WinINet": "wininet", "direct": "wininet", "do": "do"} {
		if got, manage := wingetDownloaderChoice(raw); !manage || got != want {
			t.Fatalf("%q: %q %v", raw, got, manage)
		}
	}
	for _, raw := range []string{"default", "off", "0"} {
		if _, manage := wingetDownloaderChoice(raw); manage {
			t.Fatalf("%q must leave winget alone", raw)
		}
	}
}

func TestWingetSettingsFileFromExport(t *testing.T) {
	export := "some banner\n" + `{"adminSettings":{},"userSettingsFile":"C:\\WINDOWS\\system32\\config\\systemprofile\\AppData\\Local\\Microsoft/WinGet\\Settings\\defaultState\\settings.json"}`
	got := wingetSettingsFileFromExport(export)
	if !strings.HasSuffix(got, "settings.json") || !strings.Contains(got, "systemprofile") {
		t.Fatalf("got %q", got)
	}
	if wingetSettingsFileFromExport("no json here") != "" {
		t.Fatal("no JSON means no path")
	}
}
