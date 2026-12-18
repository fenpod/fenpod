package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitWritesTOML(t *testing.T) {
	ws := t.TempDir()
	res, err := Init(InitOptions{Workspace: ws, Template: InitTemplateDevMinimal})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.TOMLPath == "" {
		t.Fatalf("%+v", res)
	}
	raw, err := os.ReadFile(res.TOMLPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "fenpod_schema = 1") || !strings.Contains(string(raw), "dev-minimal") {
		t.Fatalf("%s", raw)
	}
	_, err = Init(InitOptions{Workspace: ws})
	if err == nil {
		t.Fatal("expected exists error")
	}
	_, err = Init(InitOptions{Workspace: ws, Force: true})
	if err != nil {
		t.Fatal(err)
	}
}

func TestInitForce(t *testing.T) {
	ws := t.TempDir()
	_ = os.WriteFile(filepath.Join(ws, ConfigFile), []byte("old"), 0o644)
	_, err := Init(InitOptions{Workspace: ws, Force: true})
	if err != nil {
		t.Fatal(err)
	}
}
