package tasks_test

import (
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/tasks"
)

func TestGuestScriptAndServiceTasksRegistered(t *testing.T) {
	r := tasks.NewRegistry()
	tasks.RegisterAllHandlers(r)
	for _, name := range []string{
		"fenpod.guest-script",
		"windows.service-install",
		"windows.service-uninstall",
	} {
		if !tasks.Allowed(name, tasks.DefaultAllowedTasks) {
			t.Fatalf("%s not in DefaultAllowedTasks", name)
		}
		_, mode, ok := r.Handler(name)
		if !ok {
			t.Fatalf("handler not registered: %s", name)
		}
		if mode != tasks.TaskModeAsync {
			t.Fatalf("%s expected async mode, got %s", name, mode)
		}
	}
	if !tasks.Allowed("fenpod.agent-upgrade", tasks.DefaultAllowedTasks) {
		t.Fatal("fenpod.agent-upgrade not in DefaultAllowedTasks")
	}
	_, mode, ok := r.Handler("fenpod.agent-upgrade")
	if !ok {
		t.Fatal("fenpod.agent-upgrade handler not registered")
	}
	if mode != tasks.TaskModeSync {
		t.Fatalf("fenpod.agent-upgrade expected sync mode, got %s", mode)
	}
	if !tasks.Allowed("fenpod.guest-boot-diag", tasks.DefaultAllowedTasks) {
		t.Fatal("fenpod.guest-boot-diag not in DefaultAllowedTasks")
	}
	_, mode, ok = r.Handler("fenpod.guest-boot-diag")
	if !ok {
		t.Fatal("fenpod.guest-boot-diag handler not registered")
	}
	if mode != tasks.TaskModeSync {
		t.Fatalf("fenpod.guest-boot-diag expected sync mode, got %s", mode)
	}
}
