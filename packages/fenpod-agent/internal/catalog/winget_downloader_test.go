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

func TestCheckNoReparsePoints(t *testing.T) {
	profile := filepath.Join("p", "dev")
	settings := filepath.Join(profile, "AppData", "Local", "Packages", "App", "LocalState", "settings.json")
	cases := []struct {
		name    string
		reparse string // path reported as reparse point ("" none)
		missing string // path reported as missing
		path    string
		wantErr bool
	}{
		{"clean", "", "", settings, false},
		{"missing folder", "", filepath.Join(profile, "AppData", "Local", "Packages", "App"), settings, false},
		{"junction LocalState", filepath.Join(profile, "AppData", "Local", "Packages", "App", "LocalState"), "", settings, true},
		{"junction AppData", filepath.Join(profile, "AppData"), "", settings, true},
		{"link settings", settings, "", settings, true},
		{"link tmp", settings + ".fenpod-tmp", "", settings, true},
		{"profile root itself not checked", profile, "", settings, false},
		{"outside the profile", "", "", filepath.Join("p", "other", "settings.json"), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkNoReparsePoints(profile, tc.path, func(p string) (bool, error) {
				if p == tc.missing {
					return false, os.ErrNotExist
				}
				return p == tc.reparse, nil
			})
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestApplyUserWingetDownloaderRefusesSymlink(t *testing.T) {
	profile := t.TempDir()
	target := t.TempDir()
	local := filepath.Join(profile, "LocalState")
	if err := os.Symlink(target, local); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	changed, err := applyUserWingetDownloader(profile, filepath.Join(local, "settings.json"), "wininet")
	if changed || err == nil {
		t.Fatalf("must refuse a linked folder: changed=%v err=%v", changed, err)
	}
	if _, statErr := os.Stat(filepath.Join(target, "settings.json")); !os.IsNotExist(statErr) {
		t.Fatal("nothing may be written through the link")
	}
	if _, err := applyUserWingetDownloader(profile, filepath.Join(profile, "Real", "settings.json"), "wininet"); err != nil {
		t.Fatalf("a real folder must be written: %v", err)
	}
}
