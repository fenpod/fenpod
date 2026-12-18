package imagedl

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListReleasesForImage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "image-manifest-releases.json")
	body := `{
	  "schema_version": 1,
	  "families": {
	    "win11-client-arm64": {
	      "releases": [
	        {"rank": 1, "release_key": "25h2-v2", "build_major": 26200, "availability": "microsoft_picker_current"}
	      ]
	    }
	  }
	}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cat, err := LoadReleasesCatalog(path)
	if err != nil {
		t.Fatal(err)
	}
	rows := ListReleasesForImage(cat, "win11-client-arm64")
	if len(rows) != 1 || rows[0].ReleaseKey != "25h2-v2" || rows[0].BuildMajor != 26200 {
		t.Fatalf("%+v", rows)
	}
}
