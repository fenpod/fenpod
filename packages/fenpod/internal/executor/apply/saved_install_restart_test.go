package apply

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/ext"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/vmstop"
)

type fakeInstallStore struct {
	wanted   bool
	saveErr  error
	saves    int
	onSave   func(req ext.InstalledDiskRequest)
	restores int
}

func (f *fakeInstallStore) Restore(ext.InstalledDiskRequest) (bool, string, error) {
	f.restores++
	return false, "", nil
}
func (f *fakeInstallStore) Wanted(ext.InstalledDiskRequest) bool { return f.wanted }
func (f *fakeInstallStore) Save(req ext.InstalledDiskRequest) (string, error) {
	f.saves++
	if f.onSave != nil {
		f.onSave(req)
	}
	return "saved", f.saveErr
}

// savedInstallHarness fakes the VM side of the restart and records the call order.
type savedInstallHarness struct {
	order       []string
	gracefulErr error
	vmState     qemu.VMState
	startErr    error
	// exitsLate: after a shutdown timeout, QEMU exits during the second wait.
	exitsLate bool
}

func (h *savedInstallHarness) install(t *testing.T, store ext.InstalledDiskCache, vmDir string) {
	t.Helper()
	prev := []any{postSetupInstallStore, postSetupInstallReq, postSetupGracefulStop, postSetupStopVM,
		postSetupStartVM, postSetupConfirmDisk, postSetupMarkMediaGone, postSetupRestoreRebootAction, postSetupInspectVM,
		postSetupWaitExit}
	t.Cleanup(func() {
		postSetupInstallStore = prev[0].(func() ext.InstalledDiskCache)
		postSetupInstallReq = prev[1].(func(string) (ext.InstalledDiskRequest, bool))
		postSetupGracefulStop = prev[2].(func(string, vmstop.Options) (vmstop.Result, error))
		postSetupStopVM = prev[3].(func(string, bool) error)
		postSetupStartVM = prev[4].(func(string) (string, error))
		postSetupConfirmDisk = prev[5].(func(string) error)
		postSetupMarkMediaGone = prev[6].(func(string, string) error)
		postSetupRestoreRebootAction = prev[7].(func(string) error)
		postSetupInspectVM = prev[8].(func(string) (string, qemu.VMState, error))
		postSetupWaitExit = prev[9].(func(string, time.Duration) bool)
	})
	postSetupWaitExit = func(string, time.Duration) bool {
		h.order = append(h.order, "wait-exit")
		return h.exitsLate
	}
	postSetupInstallStore = func() ext.InstalledDiskCache { return store }
	postSetupInstallReq = func(string) (ext.InstalledDiskRequest, bool) {
		return ext.InstalledDiskRequest{VMName: "vm1", VMDir: vmDir, InstallFingerprint: "fp"}, true
	}
	postSetupGracefulStop = func(string, vmstop.Options) (vmstop.Result, error) {
		h.order = append(h.order, "shutdown")
		return vmstop.Result{Method: vmstop.MethodAgent}, h.gracefulErr
	}
	postSetupInspectVM = func(string) (string, qemu.VMState, error) { return vmDir, h.vmState, nil }
	postSetupStopVM = func(_ string, force bool) error {
		if force {
			t.Fatal("a saved-install restart must never cut the power")
		}
		h.order = append(h.order, "reap")
		return nil
	}
	postSetupStartVM = func(string) (string, error) {
		h.order = append(h.order, "start")
		return vmDir, h.startErr
	}
	postSetupConfirmDisk = func(string) error { return nil }
	postSetupMarkMediaGone = func(string, string) error { return nil }
	postSetupRestoreRebootAction = func(string) error { return nil }
}

func TestSaveInstallDuringRestartOrder(t *testing.T) {
	vmDir := t.TempDir()
	marker := filepath.Join(vmDir, ".fenpod", postSetupCompleteRebootMarker)
	h := &savedInstallHarness{vmState: qemu.VMPoweroff}
	store := &fakeInstallStore{wanted: true}
	store.onSave = func(ext.InstalledDiskRequest) {
		h.order = append(h.order, "save")
		// The marker must already say "restart issued, not finished": a VM restored
		// from this install has to wait for Windows to settle, and must not restart.
		data, ok := readPostSetupCompleteRebootMarker(marker)
		if !ok || data.IssuedAt == "" || data.CompletedAt != "" {
			t.Fatalf("marker at save time: ok=%v %+v", ok, data)
		}
	}
	h.install(t, store, vmDir)
	handled, err := saveInstallDuringRestart(vmDir, marker, time.Now())
	if err != nil || !handled {
		t.Fatalf("handled=%v err=%v", handled, err)
	}
	if got := strings.Join(h.order, ","); got != "shutdown,reap,save,start" {
		t.Fatalf("order %s", got)
	}
}

func TestSaveInstallDuringRestartSkips(t *testing.T) {
	vmDir := t.TempDir()
	marker := filepath.Join(vmDir, ".fenpod", postSetupCompleteRebootMarker)
	t.Run("no store", func(t *testing.T) {
		h := &savedInstallHarness{}
		h.install(t, nil, vmDir)
		postSetupInstallStore = func() ext.InstalledDiskCache { return nil }
		if handled, err := saveInstallDuringRestart(vmDir, marker, time.Now()); handled || err != nil {
			t.Fatalf("handled=%v err=%v", handled, err)
		}
		if len(h.order) != 0 {
			t.Fatalf("VM touched: %v", h.order)
		}
	})
	t.Run("already saved", func(t *testing.T) {
		h := &savedInstallHarness{}
		store := &fakeInstallStore{wanted: false}
		h.install(t, store, vmDir)
		if handled, _ := saveInstallDuringRestart(vmDir, marker, time.Now()); handled {
			t.Fatal("must leave the usual reboot in place")
		}
		if len(h.order) != 0 || store.saves != 0 {
			t.Fatalf("VM touched: %v saves=%d", h.order, store.saves)
		}
	})
	t.Run("shutdown cannot be requested", func(t *testing.T) {
		h := &savedInstallHarness{gracefulErr: errors.New("cannot ask the guest to shut down"), vmState: qemu.VMRunning}
		store := &fakeInstallStore{wanted: true}
		h.install(t, store, vmDir)
		handled, err := saveInstallDuringRestart(vmDir, marker, time.Now())
		if handled || err != nil {
			t.Fatalf("handled=%v err=%v", handled, err)
		}
		if got := strings.Join(h.order, ","); got != "shutdown" || store.saves != 0 {
			t.Fatalf("a running Windows must not be saved or stopped: %s saves=%d", got, store.saves)
		}
	})
}

func TestSaveInstallDuringRestartSaveFailureStillStarts(t *testing.T) {
	vmDir := t.TempDir()
	marker := filepath.Join(vmDir, ".fenpod", postSetupCompleteRebootMarker)
	h := &savedInstallHarness{vmState: qemu.VMPoweroff}
	store := &fakeInstallStore{wanted: true, saveErr: errors.New("disk full")}
	h.install(t, store, vmDir)
	handled, err := saveInstallDuringRestart(vmDir, marker, time.Now())
	if err != nil || !handled {
		t.Fatalf("a failed save must not fail the build: handled=%v err=%v", handled, err)
	}
	if got := strings.Join(h.order, ","); got != "shutdown,reap,start" {
		t.Fatalf("order %s", got)
	}
}

func TestSaveInstallDuringRestartStartFailureIsAnError(t *testing.T) {
	vmDir := t.TempDir()
	marker := filepath.Join(vmDir, ".fenpod", postSetupCompleteRebootMarker)
	h := &savedInstallHarness{vmState: qemu.VMPoweroff, startErr: errors.New("qemu missing")}
	h.install(t, &fakeInstallStore{wanted: true}, vmDir)
	if handled, err := saveInstallDuringRestart(vmDir, marker, time.Now()); !handled || err == nil {
		t.Fatalf("handled=%v err=%v", handled, err)
	}
}

// End to end through the restart step: a fresh install is shut down, saved and
// started, with no guest reboot; anything else reboots as before.
func TestEnsurePostInstallRestartSavesOnlyFreshInstalls(t *testing.T) {
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT", "1")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_QUIET_WAIT_SEC", "5")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_MIN_QUIET_SEC", "0")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_SETTLE_SEC", "0")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_WAIT_SEC", "30")
	t.Setenv("FENPOD_GUEST_REBOOT_WAIT_MAX_ATTEMPTS", "5")
	t.Setenv("FENPOD_GUEST_REBOOT_WAIT_INTERVAL_SEC", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_READY_STABLE_POLLS", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_MIN_UPTIME_SEC", "0")

	var reboots atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/info":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ready": true, "uptimeSeconds": 300,
				"quiescence": map[string]any{
					"windowsSetupComplete": true, "quiet": true, "quietForSeconds": 60, "busy": []any{},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/ready":
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/health":
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/reboot":
			reboots.Add(1)
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "delaySeconds": 5})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)
	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: 2 * time.Second}

	t.Run("fresh install is saved without a reboot", func(t *testing.T) {
		reboots.Store(0)
		vmDir := t.TempDir()
		h := &savedInstallHarness{vmState: qemu.VMPoweroff}
		store := &fakeInstallStore{wanted: true}
		h.install(t, store, vmDir)
		if err := ensurePostInstallRestart(&c, vmDir, true); err != nil {
			t.Fatal(err)
		}
		if store.saves != 1 || reboots.Load() != 0 {
			t.Fatalf("saves=%d reboots=%d", store.saves, reboots.Load())
		}
		raw, err := os.ReadFile(filepath.Join(vmDir, ".fenpod", postSetupCompleteRebootMarker))
		if err != nil {
			t.Fatal(err)
		}
		var data postSetupCompleteRebootMarkerData
		if json.Unmarshal(raw, &data) != nil || data.CompletedAt == "" {
			t.Fatalf("marker not completed: %s", raw)
		}
	})
	t.Run("a VM this run did not install is never saved", func(t *testing.T) {
		reboots.Store(0)
		vmDir := t.TempDir()
		h := &savedInstallHarness{vmState: qemu.VMPoweroff}
		store := &fakeInstallStore{wanted: true}
		h.install(t, store, vmDir)
		if err := ensurePostInstallRestart(&c, vmDir, false); err != nil {
			t.Fatal(err)
		}
		if store.saves != 0 || len(h.order) != 0 || reboots.Load() != 1 {
			t.Fatalf("saves=%d order=%v reboots=%d", store.saves, h.order, reboots.Load())
		}
	})
}

// softwareSaveHarness adds the agent client and the ready wait to the VM fakes.
func softwareSaveHarness(t *testing.T, h *savedInstallHarness, store ext.InstalledDiskCache, vmDir string, waitErr error) {
	t.Helper()
	h.install(t, store, vmDir)
	pc, pw := postSetupAgentClient, postSetupWaitReady
	t.Cleanup(func() { postSetupAgentClient, postSetupWaitReady = pc, pw })
	postSetupAgentClient = func(string) (agent.Client, error) { return agent.Client{}, nil }
	postSetupWaitReady = func(*agent.Client, string) error {
		h.order = append(h.order, "wait-ready")
		return waitErr
	}
}

func TestSaveInstalledSoftwareOrderAndRequest(t *testing.T) {
	vmDir := t.TempDir()
	h := &savedInstallHarness{vmState: qemu.VMPoweroff}
	store := &fakeInstallStore{wanted: true}
	store.onSave = func(req ext.InstalledDiskRequest) {
		h.order = append(h.order, "save")
		if req.SoftwareFingerprint != "plan-a" || req.InstallFingerprint != "fp" {
			t.Fatalf("saved under the wrong identity: %+v", req)
		}
	}
	softwareSaveHarness(t, h, store, vmDir, nil)
	saved, err := SaveInstalledSoftware(vmDir, " plan-a ")
	if err != nil || !saved {
		t.Fatalf("saved=%v err=%v", saved, err)
	}
	if got := strings.Join(h.order, ","); got != "shutdown,reap,save,start,wait-ready" {
		t.Fatalf("order %s", got)
	}
}

func TestSaveInstalledSoftwareLeavesTheVMAlone(t *testing.T) {
	vmDir := t.TempDir()
	cases := map[string]func(h *savedInstallHarness) (ext.InstalledDiskCache, string){
		"no fingerprint": func(*savedInstallHarness) (ext.InstalledDiskCache, string) {
			return &fakeInstallStore{wanted: true}, ""
		},
		"already saved": func(*savedInstallHarness) (ext.InstalledDiskCache, string) {
			return &fakeInstallStore{wanted: false}, "plan-a"
		},
		"no store at all": func(*savedInstallHarness) (ext.InstalledDiskCache, string) { return nil, "plan-a" },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			h := &savedInstallHarness{vmState: qemu.VMPoweroff}
			store, fp := setup(h)
			softwareSaveHarness(t, h, store, vmDir, nil)
			if store == nil {
				postSetupInstallStore = func() ext.InstalledDiskCache { return nil }
			}
			saved, err := SaveInstalledSoftware(vmDir, fp)
			if saved || err != nil || len(h.order) != 0 {
				t.Fatalf("saved=%v err=%v touched=%v", saved, err, h.order)
			}
		})
	}
	t.Run("shutdown cannot be requested", func(t *testing.T) {
		h := &savedInstallHarness{gracefulErr: errors.New("cannot ask the guest to shut down"), vmState: qemu.VMRunning}
		store := &fakeInstallStore{wanted: true}
		softwareSaveHarness(t, h, store, vmDir, nil)
		saved, err := SaveInstalledSoftware(vmDir, "plan-a")
		if saved || err != nil || store.saves != 0 || strings.Join(h.order, ",") != "shutdown" {
			t.Fatalf("a running Windows must be left running: saved=%v err=%v order=%v", saved, err, h.order)
		}
	})
	t.Run("shutdown started but never finishes: error, no reboot", func(t *testing.T) {
		h := &savedInstallHarness{gracefulErr: vmstop.ErrTimeout, vmState: qemu.VMRunning}
		store := &fakeInstallStore{wanted: true}
		softwareSaveHarness(t, h, store, vmDir, nil)
		saved, err := SaveInstalledSoftware(vmDir, "plan-a")
		if saved || err == nil || store.saves != 0 || strings.Join(h.order, ",") != "shutdown,wait-exit" {
			t.Fatalf("saved=%v err=%v order=%v", saved, err, h.order)
		}
	})
}

func TestSaveInstalledSoftwareFailures(t *testing.T) {
	vmDir := t.TempDir()
	t.Run("save fails: VM still comes back", func(t *testing.T) {
		h := &savedInstallHarness{vmState: qemu.VMPoweroff}
		store := &fakeInstallStore{wanted: true, saveErr: errors.New("disk full")}
		softwareSaveHarness(t, h, store, vmDir, nil)
		saved, err := SaveInstalledSoftware(vmDir, "plan-a")
		if err != nil || !saved {
			t.Fatalf("a failed save must not fail the build: saved=%v err=%v", saved, err)
		}
		if got := strings.Join(h.order, ","); got != "shutdown,reap,start,wait-ready" {
			t.Fatalf("order %s", got)
		}
	})
	t.Run("VM does not come back: error", func(t *testing.T) {
		h := &savedInstallHarness{vmState: qemu.VMPoweroff}
		softwareSaveHarness(t, h, &fakeInstallStore{wanted: true}, vmDir, errors.New("agent not ready"))
		if _, err := SaveInstalledSoftware(vmDir, "plan-a"); err == nil || !strings.Contains(err.Error(), "agent not ready") {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("VM does not start: error", func(t *testing.T) {
		h := &savedInstallHarness{vmState: qemu.VMPoweroff, startErr: errors.New("qemu missing")}
		softwareSaveHarness(t, h, &fakeInstallStore{wanted: true}, vmDir, nil)
		if _, err := SaveInstalledSoftware(vmDir, "plan-a"); err == nil {
			t.Fatal("a VM that does not start again is an error")
		}
	})
}

// Once Windows was told to shut down, a slow shutdown (servicing on the way out)
// is waited for and never answered with a guest reboot or a QMP reset.
func TestSlowShutdownIsWaitedForNotRebooted(t *testing.T) {
	cases := []struct {
		name        string
		exitsLate   bool
		wantHandled bool
		wantErr     bool
		wantOrder   string
		wantSaves   int
	}{
		{"exits during the second wait: saved and started", true, true, false, "shutdown,wait-exit,reap,save,start", 1},
		{"still running: error, VM not touched further", false, true, true, "shutdown,wait-exit", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			vmDir := t.TempDir()
			marker := filepath.Join(vmDir, ".fenpod", postSetupCompleteRebootMarker)
			h := &savedInstallHarness{gracefulErr: vmstop.ErrTimeout, vmState: qemu.VMRunning, exitsLate: tc.exitsLate}
			store := &fakeInstallStore{wanted: true}
			store.onSave = func(ext.InstalledDiskRequest) { h.order = append(h.order, "save") }
			h.install(t, store, vmDir)
			handled, err := saveInstallDuringRestart(vmDir, marker, time.Now())
			if handled != tc.wantHandled || (err != nil) != tc.wantErr {
				t.Fatalf("handled=%v err=%v", handled, err)
			}
			if got := strings.Join(h.order, ","); got != tc.wantOrder || store.saves != tc.wantSaves {
				t.Fatalf("order %s saves=%d", got, store.saves)
			}
		})
	}
}
