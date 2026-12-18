package license_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-core/license"
)

func TestMissingIsDisabled(t *testing.T) {
	t.Setenv("FENPOD_PRO_DEV", "")
	dir := t.TempDir()
	t.Setenv("FENPOD_PRO_LICENSE", filepath.Join(dir, "missing.json"))
	license.ResetCache()
	res := license.Evaluate()
	if res.Status != license.StatusMissing || res.Enabled {
		t.Fatalf("got %+v", res)
	}
}

func TestExpiredFallsBack(t *testing.T) {
	t.Setenv("FENPOD_PRO_DEV", "")
	dir := t.TempDir()
	path := filepath.Join(dir, "license.json")
	body := `{"version":1,"edition":"pro","not_after":"2020-01-01T00:00:00Z","customer":"old"}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_PRO_LICENSE", path)
	license.ResetCache()
	res := license.Evaluate()
	if res.Status != license.StatusExpired || res.Enabled {
		t.Fatalf("got %+v", res)
	}
}

func TestValidEnables(t *testing.T) {
	t.Setenv("FENPOD_PRO_DEV", "")
	dir := t.TempDir()
	path := filepath.Join(dir, "license.json")
	after := time.Now().UTC().Add(48 * time.Hour).Format(time.RFC3339)
	body := `{"version":1,"edition":"pro","not_after":"` + after + `","customer":"acme"}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_PRO_LICENSE", path)
	license.ResetCache()
	res := license.Evaluate()
	if res.Status != license.StatusValid || !res.Enabled {
		t.Fatalf("got %+v", res)
	}
}

func TestDevOverride(t *testing.T) {
	t.Setenv("FENPOD_PRO_DEV", "1")
	t.Setenv("FENPOD_PRO_LICENSE", filepath.Join(t.TempDir(), "nope.json"))
	license.ResetCache()
	res := license.Evaluate()
	if res.Status != license.StatusDev || !res.Enabled {
		t.Fatalf("got %+v", res)
	}
}

func TestActivate(t *testing.T) {
	t.Setenv("FENPOD_PRO_DEV", "")
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("FENPOD_PRO_LICENSE", "") // use default under XDG
	license.ResetCache()

	src := filepath.Join(t.TempDir(), "lic.json")
	after := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	body := `{"version":1,"edition":"pro","not_after":"` + after + `"}`
	if err := os.WriteFile(src, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	dest, err := license.Activate(src)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(cfg, "fenpod", "license.json")
	if dest != want {
		t.Fatalf("dest=%s want=%s", dest, want)
	}
	if !license.Enabled() {
		t.Fatal("expected enabled after activate")
	}
}

func TestHookRefreshAndDescribe(t *testing.T) {
	t.Setenv("FENPOD_PRO_DEV", "")
	t.Setenv("FENPOD_PRO_LICENSE", filepath.Join(t.TempDir(), "license.json"))
	defer license.RegisterHook(license.Hook{})
	license.RegisterHook(license.Hook{Missing: func() string { return "custom missing" }})
	if res := license.Evaluate(); res.Status != license.StatusMissing || res.Message != "custom missing" {
		t.Fatalf("missing: %+v", res)
	}
	future := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	if _, err := license.Write(license.Document{Version: 1, Edition: "pro", Kind: "x", NotAfter: future, Extra: map[string]string{"k": "v"}}); err != nil {
		t.Fatal(err)
	}
	license.RegisterHook(license.Hook{
		Refresh: func(_ string, d license.Document) license.Document {
			d.NotAfter = time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
			return d
		},
		Describe: func(license.Document) string { return "custom valid" },
	})
	if res := license.Evaluate(); res.Status != license.StatusExpired {
		t.Fatalf("refresh not applied: %+v", res)
	}
	license.RegisterHook(license.Hook{Describe: func(d license.Document) string { return "custom valid " + d.Extra["k"] }})
	if res := license.Evaluate(); !res.Enabled || res.Message != "custom valid v" {
		t.Fatalf("describe: %+v", res)
	}
}

func TestHookVerifyAndAllowDev(t *testing.T) {
	t.Setenv("FENPOD_PRO_DEV", "")
	dir := t.TempDir()
	t.Setenv("FENPOD_PRO_LICENSE", filepath.Join(dir, "license.json"))
	defer license.RegisterHook(license.Hook{})
	future := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	path, err := license.Write(license.Document{Version: 1, Edition: "pro", NotAfter: future})
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode: %v %v", fi, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".*tmp*")); len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}
	license.RegisterHook(license.Hook{Verify: func(license.Document) error { return os.ErrPermission }})
	if res := license.Evaluate(); res.Enabled || res.Status != license.StatusInvalid {
		t.Fatalf("verify ignored: %+v", res)
	}
	src := filepath.Join(dir, "other.json")
	if err := os.WriteFile(src, []byte(`{"version":1,"edition":"pro","not_after":"`+future+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := license.Activate(src); err == nil {
		t.Fatal("Activate accepted a document Verify refuses")
	}
	t.Setenv("FENPOD_PRO_DEV", "1")
	license.RegisterHook(license.Hook{AllowDev: func() bool { return false }})
	if res := license.Evaluate(); res.Status == license.StatusDev {
		t.Fatalf("dev honoured when refused: %+v", res)
	}
	license.RegisterHook(license.Hook{})
	if res := license.Evaluate(); res.Status != license.StatusDev {
		t.Fatalf("dev not honoured by default: %+v", res)
	}
}
