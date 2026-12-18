package project

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExpandEnvDefault(t *testing.T) {
	t.Setenv("HC_SET", "9999")
	t.Setenv("HC_EMPTY", "")
	got := ExpandEnvDefault("http://${HC_HOST:-127.0.0.1}:${HC_SET:-1}/${HC_EMPTY:-x}${HC_NONE}")
	if got != "http://127.0.0.1:9999/x" {
		t.Fatal(got)
	}
}

func TestStatusAllowed(t *testing.T) {
	cases := []struct {
		code   int
		expect []string
		want   bool
	}{
		{200, nil, true}, {302, nil, true}, {404, nil, false},
		{401, []string{"2xx", "401"}, true}, {500, []string{"2xx", "3xx", "4xx"}, false},
		{301, []string{"200", "301"}, true},
	}
	for _, c := range cases {
		if got := StatusAllowed(c.code, c.expect); got != c.want {
			t.Errorf("StatusAllowed(%d,%v)=%v", c.code, c.expect, got)
		}
	}
}

func TestRunVerifyHostCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/swagger" {
			http.Redirect(w, r, "/swagger/index.html", http.StatusMovedPermanently)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	t.Setenv("HC_BASE", srv.URL)

	ws := t.TempDir()
	_ = os.MkdirAll(filepath.Join(ws, "scripts"), 0o755)
	_ = os.MkdirAll(filepath.Join(ws, "checks"), 0o755)
	_ = os.WriteFile(filepath.Join(ws, "scripts", "run.sh"), []byte("#!/bin/sh\n"), 0o755)
	_ = os.WriteFile(filepath.Join(ws, ".gitignore"), []byte("build/\r\nrepo/\n"), 0o644)
	checks := `
[[http]]
name = "root"
url = "${HC_BASE}/"

[[http]]
name = "api"
url = "${HC_BASE}/swagger"
expect = ["200", "301"]

[[file]]
path = "scripts/run.sh"
executable = true

[[contains]]
path = ".gitignore"
any_line = ["repo", "repo/"]
`
	_ = os.WriteFile(filepath.Join(ws, "checks", "host-checks.toml"), []byte(checks), 0o644)
	p := Project{WorkspaceRoot: ws, HarnessRoot: t.TempDir(), DeploySteps: []DeployStep{{Kind: "host-check"}}}
	res, err := RunVerify(p, nil)
	if err != nil || !res.OK || !strings.Contains(res.Message, "host-check: 1") {
		t.Fatalf("%+v %v", res, err)
	}

	// Failures are all reported, then verify fails.
	bad := checks + "\n[[file]]\npath = \"missing.txt\"\n\n[[http]]\nname = \"down\"\nurl = \"http://127.0.0.1:1/\"\ntimeout_sec = 2\n"
	_ = os.WriteFile(filepath.Join(ws, "checks", "host-checks.toml"), []byte(bad), 0o644)
	hc, err := LoadHostChecks(filepath.Join(ws, "checks", "host-checks.toml"))
	if err != nil {
		t.Fatal(err)
	}
	failed := 0
	for _, r := range RunHostChecks(hc, ws) {
		if !r.OK {
			failed++
		}
	}
	if failed != 2 {
		t.Fatalf("want 2 failures, got %d", failed)
	}
	if _, err := RunVerify(p, nil); err == nil {
		t.Fatal("verify should fail")
	}
}

func TestLoadHostChecksRejectsEmpty(t *testing.T) {
	f := filepath.Join(t.TempDir(), "c.toml")
	_ = os.WriteFile(f, []byte("# nothing\n"), 0o644)
	if _, err := LoadHostChecks(f); err == nil {
		t.Fatal("empty checks file should error")
	}
}
