package artifact

import (
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestAcquireRefcountKeepsListenerAcrossNestedRelease(t *testing.T) {
	harness := t.TempDir()
	ws := t.TempDir()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	t.Setenv("FENPOD_ARTIFACT_HTTP", "1")
	t.Setenv("FENPOD_ARTIFACT_HTTP_PORT", strconv.Itoa(port))

	roots := Roots{HarnessRoot: harness, WorkspaceRoot: ws, ProgressDir: filepath.Join(ws, ".fenpod", "progress")}
	outer, _, err := Acquire(roots)
	if err != nil {
		t.Fatal(err)
	}
	defer outer()

	inner, _, err := Acquire(roots)
	if err != nil {
		t.Fatal(err)
	}
	inner() // nested apply step returns — must NOT stop the listener

	if !healthOK(port) {
		t.Fatal("listener stopped after nested release; outer Acquire should keep it up")
	}
	outer()
	if healthOK(port) {
		t.Fatal("listener still up after final release")
	}
}

func TestEnsureReplacesWrongWorkspace(t *testing.T) {
	harness := t.TempDir()
	wrongWS := t.TempDir()
	rightWS := t.TempDir()
	if err := os.MkdirAll(filepath.Join(rightWS, ".fenpod"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rightWS, ".fenpod", "demoapp-repo.zip"), []byte("repo"), 0o644); err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	t.Setenv("FENPOD_ARTIFACT_HTTP", "1")
	t.Setenv("FENPOD_ARTIFACT_HTTP_PORT", strconv.Itoa(port))

	if _, err := startOwned(port, Roots{HarnessRoot: harness, WorkspaceRoot: wrongWS}, false); err != nil {
		t.Fatal(err)
	}

	res, err := Ensure(Roots{HarnessRoot: harness, WorkspaceRoot: rightWS, ProgressDir: filepath.Join(rightWS, ".fenpod", "progress")})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Replaced || res.Server == nil {
		t.Fatalf("expected replace+owned server: %+v", res)
	}
	t.Cleanup(res.Server.Stop)

	resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/workspace/.fenpod/demoapp-repo.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(body) != "repo" {
		t.Fatalf("status=%d body=%q", resp.StatusCode, body)
	}
}
