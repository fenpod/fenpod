package powerpolicy

import (
	"context"
	"runtime"
	"testing"
)

func TestKeepAwakeSettingsCoverDisplaySleepAndHibernate(t *testing.T) {
	got := map[string]int{}
	for _, s := range KeepAwakeSettings() {
		got[s.Name] = s.Minutes
	}
	for _, name := range []string{
		"monitor-timeout-ac", "monitor-timeout-dc",
		"standby-timeout-ac", "standby-timeout-dc",
		"hibernate-timeout-ac", "hibernate-timeout-dc",
	} {
		minutes, ok := got[name]
		if !ok {
			t.Errorf("missing setting %s", name)
		}
		if minutes != 0 {
			t.Errorf("%s = %d, want 0 (never)", name, minutes)
		}
	}
	if len(got) != 6 {
		t.Errorf("got %d settings, want 6", len(got))
	}
}

func TestIsFenpodVM(t *testing.T) {
	for _, m := range []string{"QEMU", "qemu", " QEMU "} {
		if !IsFenpodVM(m) {
			t.Errorf("%q must count as a Fenpod VM", m)
		}
	}
	for _, m := range []string{"", "Dell Inc.", "LENOVO", "Microsoft Corporation", "VMware, Inc."} {
		if IsFenpodVM(m) {
			t.Errorf("%q must not count as a Fenpod VM", m)
		}
	}
}

func TestKeepAwakeOffWindowsDoesNothing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("changes real power settings on Windows")
	}
	res := KeepAwake(context.Background())
	if res.Applied || res.Reason == "" {
		t.Fatalf("res=%+v", res)
	}
}
