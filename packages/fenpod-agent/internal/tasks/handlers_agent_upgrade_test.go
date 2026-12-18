package tasks_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/tasks"
)

func TestHandleAgentUpgradeRequiresSourcePath(t *testing.T) {
	r := tasks.NewRegistry()
	tasks.RegisterAllHandlers(r)
	handler, mode, ok := r.Handler("fenpod.agent-upgrade")
	if !ok {
		t.Fatal("handler missing")
	}
	if mode != tasks.TaskModeSync {
		t.Fatalf("mode=%s want sync", mode)
	}
	res, err := handler(&tasks.Context{Ctx: context.Background(), Workdir: t.TempDir()}, json.RawMessage("{}"))
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.Error == "" {
		t.Fatalf("res=%+v", res)
	}
}

func TestHandleAgentUpgradeStartsDetached(t *testing.T) {
	if os.Getenv("GOOS") == "windows" {
		t.Skip("covered by Windows integration; linux uses ErrUnsupported spawn")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "fenpod-agent-upgrade.exe")
	if err := os.WriteFile(binary, []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := tasks.NewRegistry()
	tasks.RegisterAllHandlers(r)
	handler, _, ok := r.Handler("fenpod.agent-upgrade")
	if !ok {
		t.Fatal("handler missing")
	}
	payload, _ := json.Marshal(map[string]string{"source_path": binary})
	res, err := handler(&tasks.Context{Ctx: context.Background(), Workdir: dir}, payload)
	if err != nil {
		t.Fatal(err)
	}
	if res.OK {
		t.Fatalf("expected spawn failure off-windows, got %+v", res)
	}
}
func TestAgentUpgradeTaskAllowed(t *testing.T) {
	if !tasks.Allowed("fenpod.agent-upgrade", tasks.DefaultAllowedTasks) {
		t.Fatal("fenpod.agent-upgrade not allowed")
	}
}
