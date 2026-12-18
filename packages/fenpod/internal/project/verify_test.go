package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHostScriptStepsFilters(t *testing.T) {
	p := Project{DeploySteps: []DeployStep{
		{Kind: "host-pytest", Recipe: "tests"},
		{Kind: "host-script", Recipe: "scripts/verify.sh"},
		{Kind: "host-script", Recipe: ""},
	}}
	got := HostScriptSteps(p)
	if len(got) != 1 || got[0].Recipe != "scripts/verify.sh" {
		t.Fatalf("%+v", got)
	}
}

func TestResolveHostScriptPathWorkspaceRelative(t *testing.T) {
	ws := t.TempDir()
	script := filepath.Join(ws, "scripts", "check.sh")
	if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := Project{WorkspaceRoot: ws}
	got, err := ResolveHostScriptPath(p, "scripts/check.sh", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.Abs(script)
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestRunVerifyStopsOnFailure(t *testing.T) {
	ws := t.TempDir()
	scripts := filepath.Join(ws, "scripts")
	_ = os.MkdirAll(scripts, 0o755)
	_ = os.WriteFile(filepath.Join(scripts, "fail.sh"), []byte("#!/usr/bin/env bash\nexit 2\n"), 0o755)
	_ = os.WriteFile(filepath.Join(scripts, "ok.sh"), []byte("#!/usr/bin/env bash\ntouch ran\n"), 0o755)
	p := Project{
		WorkspaceRoot: ws,
		HarnessRoot:   t.TempDir(),
		TOMLPath:      filepath.Join(ws, "fenpod.toml"),
		DeploySteps: []DeployStep{
			{Kind: "host-script", Recipe: "scripts/fail.sh"},
			{Kind: "host-script", Recipe: "scripts/ok.sh"},
		},
	}
	res, err := RunVerify(p, nil)
	if err == nil || res.ExitCode != 2 {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(ws, "ran")); err == nil {
		t.Fatal("ok.sh should not have run")
	}
}

func TestRunVerifyOK(t *testing.T) {
	ws := t.TempDir()
	scripts := filepath.Join(ws, "scripts")
	_ = os.MkdirAll(scripts, 0o755)
	marker := filepath.Join(ws, "ran.txt")
	_ = os.WriteFile(filepath.Join(scripts, "touch.sh"), []byte("#!/usr/bin/env bash\ntouch ran.txt\n"), 0o755)
	p := Project{
		WorkspaceRoot: ws,
		HarnessRoot:   t.TempDir(),
		TOMLPath:      filepath.Join(ws, "fenpod.toml"),
		DeploySteps:   []DeployStep{{Kind: "host-script", Recipe: "scripts/touch.sh"}},
	}
	res, err := RunVerify(p, nil)
	if err != nil || !res.OK {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal(err)
	}
}

func TestHostVerifyStepsKeepsOrderAndPytest(t *testing.T) {
	p := Project{DeploySteps: []DeployStep{
		{Kind: "host-pytest", Recipe: "tests"},
		{Kind: "guest-recipe", Recipe: "x"},
		{Kind: "host-script", Recipe: ""},
		{Kind: "host-script", Recipe: "scripts/verify.sh"},
	}}
	got := HostVerifySteps(p)
	if len(got) != 2 || got[0].Kind != "host-pytest" || got[1].Recipe != "scripts/verify.sh" {
		t.Fatalf("%+v", got)
	}
}

func TestRunVerifyHostPytestRetired(t *testing.T) {
	ws := t.TempDir()
	_ = os.MkdirAll(filepath.Join(ws, "scripts"), 0o755)
	_ = os.WriteFile(filepath.Join(ws, "scripts", "ok.sh"), []byte("#!/usr/bin/env bash\ntouch ran\n"), 0o755)
	p := Project{
		WorkspaceRoot: ws,
		HarnessRoot:   t.TempDir(),
		DeploySteps: []DeployStep{
			{Kind: "host-pytest", Recipe: "tests"},
			{Kind: "host-script", Recipe: "scripts/ok.sh"},
		},
	}
	res, err := RunVerify(p, nil)
	if err == nil || !strings.Contains(err.Error(), "host-check") || res.ExitCode != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(ws, "ran")); err == nil {
		t.Fatal("later steps must not run")
	}
}
