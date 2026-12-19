package catalog

import "testing"

func TestParseWingetExport(t *testing.T) {
	// As written by winget 1.11 (with a byte order mark in front).
	data := []byte("\xEF\xBB\xBF" + `{
	  "$schema": "https://aka.ms/winget-packages.schema.2.0.json",
	  "CreationDate": "2026-12-19T01:12:00.000-00:00",
	  "Sources": [
	    {"Packages": [{"PackageIdentifier": "7zip.7zip"}, {"PackageIdentifier": "Microsoft.Edge"}],
	     "SourceDetails": {"Name": "winget", "Type": "Microsoft.PreIndexed.Package"}},
	    {"Packages": [{"PackageIdentifier": "9WZDNCRFJ3PS", "Version": "1.0"}],
	     "SourceDetails": {"Name": "msstore"}}
	  ],
	  "WinGetVersion": "1.11.510"
	}`)
	ids, err := parseWingetExport(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"7zip.7zip", "microsoft.edge", "9wzdncrfj3ps"} {
		if !ids[want] {
			t.Errorf("missing %s in %v", want, ids)
		}
	}
	if len(ids) != 3 {
		t.Errorf("got %v", ids)
	}

	state := &RunState{wingetInstalled: ids}
	if !state.listedAsInstalled("Microsoft.Edge") || !state.listedAsInstalled(" 7ZIP.7zip ") {
		t.Error("ids must match whatever their case")
	}
	// Not listed means "ask winget about this one", not "missing".
	if state.listedAsInstalled("Git.Git") || state.listedAsInstalled("7zip") {
		t.Error("a package the list does not name must not count as installed")
	}
	var none *RunState
	if none.listedAsInstalled("7zip.7zip") {
		t.Error("no run state: nothing is listed")
	}
}

func TestParseWingetExportRejectsWhatIsNotAnExport(t *testing.T) {
	if _, err := parseWingetExport([]byte("No installed package found.")); err == nil {
		t.Error("want an error for text that is not JSON")
	}
	ids, err := parseWingetExport([]byte(`{"Sources": []}`))
	if err != nil || len(ids) != 0 {
		t.Errorf("empty export: ids=%v err=%v", ids, err)
	}
}
