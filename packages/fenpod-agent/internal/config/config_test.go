package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/config"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/taskpolicy"
)

func TestSaveLoadRoundtrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	cfg := config.Default()
	cfg.Profile = "setup"
	cfg.Listen = "127.0.0.1:9090"
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Profile != "setup" || loaded.Listen != "127.0.0.1:9090" {
		t.Fatalf("unexpected cfg: %+v", loaded)
	}
}

func TestLoadAppliesSetupAllowList(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"profile":"setup"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.AllowedTasks) != len(taskpolicy.SetupAllowedTasks) {
		t.Fatalf("allowed=%d setup=%d", len(cfg.AllowedTasks), len(taskpolicy.SetupAllowedTasks))
	}
}

func TestLoadAppliesRuntimeAllowList(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"profile":"runtime"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.AllowedTasks) != len(taskpolicy.DefaultAllowedTasks) {
		t.Fatalf("allowed=%d runtime=%d", len(cfg.AllowedTasks), len(taskpolicy.DefaultAllowedTasks))
	}
}

func TestLoadPreservesExplicitAllowedTasks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	raw := `{"profile":"setup","allowedTasks":["artifact.fetch"]}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.AllowedTasks) != 1 || cfg.AllowedTasks[0] != "artifact.fetch" {
		t.Fatalf("allowed=%v", cfg.AllowedTasks)
	}
}

func TestFinalizeRuntime(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"profile":"setup"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := config.FinalizeRuntime(path); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Profile != "runtime" {
		t.Fatalf("profile=%q", cfg.Profile)
	}
	if len(cfg.AllowedTasks) != len(taskpolicy.DefaultAllowedTasks) {
		t.Fatalf("allowed=%d", len(cfg.AllowedTasks))
	}
	if cfg.RawExecEnabled {
		t.Fatal("FinalizeRuntime must disable raw exec")
	}
}

func TestFinalizeRuntimeMissingFile(t *testing.T) {
	if err := config.FinalizeRuntime(filepath.Join(t.TempDir(), "missing.json")); err != nil {
		t.Fatal(err)
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := config.Load(filepath.Join(t.TempDir(), "missing.json"))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestLoadEmptyJSONAppliesDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	def := config.Default()
	if cfg.Listen != def.Listen || cfg.Workdir != def.Workdir || cfg.ServiceName != def.ServiceName {
		t.Fatalf("defaults not applied: %+v", cfg)
	}
	if len(cfg.AllowedTasks) != len(def.AllowedTasks) {
		t.Fatalf("allowed tasks=%d want %d", len(cfg.AllowedTasks), len(def.AllowedTasks))
	}
}

func TestDefaultServiceName(t *testing.T) {
	if config.Default().ServiceName == "" {
		t.Fatal("empty service name")
	}
}
