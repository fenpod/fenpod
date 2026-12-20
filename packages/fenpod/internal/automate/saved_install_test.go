package automate

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/ext"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/repack"
)

type fakeDisks struct {
	restore    func(req ext.InstalledDiskRequest) (bool, string, error)
	restoreReq []ext.InstalledDiskRequest
}

func (f *fakeDisks) Restore(req ext.InstalledDiskRequest) (bool, string, error) {
	f.restoreReq = append(f.restoreReq, req)
	return f.restore(req)
}
func (f *fakeDisks) Wanted(ext.InstalledDiskRequest) bool          { return false }
func (f *fakeDisks) Save(ext.InstalledDiskRequest) (string, error) { return "", nil }

// savedInstallFixture prepares a VM slot with prepared install media whose sidecar
// identifies the install, and fakes the QEMU side.
func savedInstallFixture(t *testing.T) (opts *Options, spec qemu.CreateVmSpec, vmDir string, calls *[]string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	vmDir = filepath.Join(home, ".fenpod", "qemu", "vm1")
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	iso := filepath.Join(home, "install.iso")
	if err := os.WriteFile(iso, []byte("iso"), 0o644); err != nil {
		t.Fatal(err)
	}
	meta := `{"fingerprint":"fp1","source_iso":"/iso/win.iso","noprompt_efi":"x","provisioning_embedded":true,"agent_token":"tok-from-iso"}`
	if err := os.WriteFile(repack.MetaPath(iso), []byte(meta), 0o600); err != nil {
		t.Fatal(err)
	}
	// PrepareForCreate records what this VM was built from in its own folder.
	if err := repack.WriteVMInstallRecord(vmDir, repack.VMInstallRecord{Fingerprint: "fp1", AgentToken: "tok-from-iso"}); err != nil {
		t.Fatal(err)
	}
	spec = qemu.CreateVmSpec{VMName: "vm1", WindowsISO: iso, InstallISORepacked: true}
	var order []string
	calls = &order
	pc, pg, pr := savedInstallConfirmDisk, savedInstallMarkGone, savedInstallRebootAction
	t.Cleanup(func() { savedInstallConfirmDisk, savedInstallMarkGone, savedInstallRebootAction = pc, pg, pr })
	savedInstallConfirmDisk = func(string) error { order = append(order, "confirm-disk-only"); return nil }
	savedInstallMarkGone = func(string, string) error { order = append(order, "mark-media-gone"); return nil }
	savedInstallRebootAction = func(string) error { return nil }
	opts = &Options{
		VMName: "vm1",
		StartVM: func(string) (string, error) {
			// Everything a start from disk needs must be in place by now.
			for _, f := range []string{"launch-spec.json", "guest-installed.marker", filepath.Join(".fenpod", "agent-token.txt"), filepath.Join(".fenpod", "guest-gen")} {
				if _, err := os.Stat(filepath.Join(vmDir, f)); err != nil {
					t.Fatalf("%s missing when the VM is started: %v", f, err)
				}
			}
			order = append(order, "start")
			return vmDir, nil
		},
	}
	return opts, spec, vmDir, calls
}

func TestRestoreSavedInstallStartsFromDisk(t *testing.T) {
	if _, err := qemu.DetectLaunchProfile(); err != nil {
		t.Skip("no supported host profile: ", err)
	}
	opts, spec, vmDir, calls := savedInstallFixture(t)
	store := &fakeDisks{restore: func(req ext.InstalledDiskRequest) (bool, string, error) {
		return true, "Reusing the Windows install saved 2 days ago", os.WriteFile(req.DiskPath, []byte("disk"), 0o644)
	}}
	opts.InstalledDisks = store
	restored, _, msg, err := restoreSavedInstall(opts, spec, vmDir)
	if err != nil || !restored {
		t.Fatalf("restored=%v err=%v", restored, err)
	}
	if !strings.Contains(msg, "Windows Setup skipped") {
		t.Fatalf("message %q", msg)
	}
	if got := strings.Join(*calls, ","); got != "start,confirm-disk-only,mark-media-gone" {
		t.Fatalf("order %s", got)
	}
	req := store.restoreReq[0]
	if req.InstallFingerprint != "fp1" || req.AgentToken != "tok-from-iso" || req.VMDir != vmDir {
		t.Fatalf("request %+v", req)
	}
	// The guest was installed with the token in the media: the host must use it.
	raw, _ := os.ReadFile(filepath.Join(vmDir, ".fenpod", "agent-token.txt"))
	if strings.TrimSpace(string(raw)) != "tok-from-iso" {
		t.Fatalf("agent token %q", raw)
	}
}

func TestRestoreSavedInstallFallsBackToSetup(t *testing.T) {
	if _, err := qemu.DetectLaunchProfile(); err != nil {
		t.Skip("no supported host profile: ", err)
	}
	t.Run("nothing saved", func(t *testing.T) {
		opts, spec, vmDir, calls := savedInstallFixture(t)
		opts.InstalledDisks = &fakeDisks{restore: func(ext.InstalledDiskRequest) (bool, string, error) { return false, "", nil }}
		if restored, _, _, err := restoreSavedInstall(opts, spec, vmDir); restored || err != nil {
			t.Fatalf("restored=%v err=%v", restored, err)
		}
		if len(*calls) != 0 {
			t.Fatalf("VM started: %v", *calls)
		}
	})
	t.Run("saved install unusable leaves no disk behind", func(t *testing.T) {
		opts, spec, vmDir, calls := savedInstallFixture(t)
		opts.InstalledDisks = &fakeDisks{restore: func(req ext.InstalledDiskRequest) (bool, string, error) {
			_ = os.WriteFile(req.DiskPath, []byte("half"), 0o644)
			return false, "", errors.New("copy failed")
		}}
		if restored, _, _, err := restoreSavedInstall(opts, spec, vmDir); restored || err != nil {
			t.Fatalf("restored=%v err=%v", restored, err)
		}
		if _, err := os.Stat(filepath.Join(vmDir, "vm1.qcow2")); !os.IsNotExist(err) {
			t.Fatal("a half-restored disk would make Windows Setup refuse the slot")
		}
		if len(*calls) != 0 {
			t.Fatalf("VM started: %v", *calls)
		}
	})
	t.Run("switched off for this run", func(t *testing.T) {
		opts, spec, vmDir, _ := savedInstallFixture(t)
		store := &fakeDisks{restore: func(ext.InstalledDiskRequest) (bool, string, error) { return true, "x", nil }}
		opts.InstalledDisks = store
		opts.NoSavedInstall = true
		if restored, _, _, _ := restoreSavedInstall(opts, spec, vmDir); restored || len(store.restoreReq) != 0 {
			t.Fatal("--no-saved-install must not even ask the store")
		}
	})
	t.Run("community has no store", func(t *testing.T) {
		opts, spec, vmDir, _ := savedInstallFixture(t)
		prev := ext.GetInstalledDiskCache()
		ext.RegisterInstalledDiskCache(nil)
		t.Cleanup(func() { ext.RegisterInstalledDiskCache(prev) })
		if restored, _, _, err := restoreSavedInstall(opts, spec, vmDir); restored || err != nil {
			t.Fatalf("restored=%v err=%v", restored, err)
		}
	})
}

func TestRestoreSavedInstallStartFailureIsReported(t *testing.T) {
	if _, err := qemu.DetectLaunchProfile(); err != nil {
		t.Skip("no supported host profile: ", err)
	}
	opts, spec, vmDir, _ := savedInstallFixture(t)
	opts.InstalledDisks = &fakeDisks{restore: func(req ext.InstalledDiskRequest) (bool, string, error) {
		return true, "reusing", os.WriteFile(req.DiskPath, []byte("disk"), 0o644)
	}}
	opts.StartVM = func(string) (string, error) { return "", errors.New("qemu exited") }
	_, _, _, err := restoreSavedInstall(opts, spec, vmDir)
	if err == nil || !strings.Contains(err.Error(), "FENPOD_INSTALLED_DISK_CACHE=0") {
		t.Fatalf("want an error that says how to reinstall, got %v", err)
	}
}

func TestRestorePrefersAVMSavedWithTheSameSoftware(t *testing.T) {
	if _, err := qemu.DetectLaunchProfile(); err != nil {
		t.Skip("no supported host profile: ", err)
	}
	// Saved with this software: used, and Windows alone is not even asked for.
	opts, spec, vmDir, _ := savedInstallFixture(t)
	opts.SoftwareFingerprint = "plan-a"
	store := &fakeDisks{restore: func(req ext.InstalledDiskRequest) (bool, string, error) {
		return true, "Reusing the VM", os.WriteFile(req.DiskPath, []byte("disk+software"), 0o644)
	}}
	opts.InstalledDisks = store
	restored, withSoftware, _, err := restoreSavedInstall(opts, spec, vmDir)
	if err != nil || !restored || !withSoftware {
		t.Fatalf("restored=%v withSoftware=%v err=%v", restored, withSoftware, err)
	}
	if len(store.restoreReq) != 1 || store.restoreReq[0].SoftwareFingerprint != "plan-a" {
		t.Fatalf("requests: %+v", store.restoreReq)
	}

	// Nothing saved with this software: fall back to Windows alone.
	opts, spec, vmDir, _ = savedInstallFixture(t)
	opts.SoftwareFingerprint = "plan-b"
	store = &fakeDisks{restore: func(req ext.InstalledDiskRequest) (bool, string, error) {
		if req.SoftwareFingerprint != "" {
			return false, "", nil
		}
		return true, "Reusing the Windows install", os.WriteFile(req.DiskPath, []byte("disk"), 0o644)
	}}
	opts.InstalledDisks = store
	restored, withSoftware, _, err = restoreSavedInstall(opts, spec, vmDir)
	if err != nil || !restored || withSoftware {
		t.Fatalf("restored=%v withSoftware=%v err=%v", restored, withSoftware, err)
	}
	if len(store.restoreReq) != 2 || store.restoreReq[0].SoftwareFingerprint != "plan-b" || store.restoreReq[1].SoftwareFingerprint != "" {
		t.Fatalf("software first, then Windows alone: %+v", store.restoreReq)
	}

	// An unusable save with software (too old, half copied) must not block Windows alone.
	opts, spec, vmDir, _ = savedInstallFixture(t)
	opts.SoftwareFingerprint = "plan-c"
	store = &fakeDisks{restore: func(req ext.InstalledDiskRequest) (bool, string, error) {
		if req.SoftwareFingerprint != "" {
			_ = os.WriteFile(req.DiskPath, []byte("half"), 0o644)
			return false, "", errors.New("it is 9 days old (limit 7)")
		}
		if _, err := os.Stat(req.DiskPath); err == nil {
			t.Fatal("a half-restored disk was left in the VM slot")
		}
		return true, "Reusing the Windows install", os.WriteFile(req.DiskPath, []byte("disk"), 0o644)
	}}
	opts.InstalledDisks = store
	if restored, withSoftware, _, err := restoreSavedInstall(opts, spec, vmDir); err != nil || !restored || withSoftware {
		t.Fatalf("restored=%v withSoftware=%v err=%v", restored, withSoftware, err)
	}
}

// The install ISO is prepared, and recorded in the VM's folder, before --from-scratch
// deletes that folder. The rebuild must still find the saved install.
func TestFromScratchStillFindsTheSavedInstall(t *testing.T) {
	if _, err := qemu.DetectLaunchProfile(); err != nil {
		t.Skip("no supported host profile: ", err)
	}
	opts, spec, vmDir, _ := savedInstallFixture(t)
	old := filepath.Join(vmDir, "vm1.qcow2")
	if err := os.WriteFile(old, []byte("old disk"), 0o644); err != nil {
		t.Fatal(err)
	}
	opts.CreateSpec = spec
	opts.FromScratch, opts.ConfirmDestroy = true, true
	opts.Inspect = qemu.InspectVM
	opts.DestroyVM = qemu.DestroyVM
	opts.CreateVM = func(qemu.CreateVmSpec) (qemu.CreateResult, error) {
		t.Fatal("Windows Setup was started although an install is saved")
		return qemu.CreateResult{}, nil
	}
	store := &fakeDisks{restore: func(req ext.InstalledDiskRequest) (bool, string, error) {
		if _, err := os.Stat(old); !os.IsNotExist(err) {
			t.Fatal("the old disk is still there")
		}
		return true, "Reusing the Windows install", os.WriteFile(req.DiskPath, []byte("disk"), 0o644)
	}}
	opts.InstalledDisks = store
	res := &Result{}
	if _, _, err := runCreateVM(opts, res); err != nil {
		t.Fatal(err)
	}
	if !res.RestoredInstall || len(store.restoreReq) != 1 || store.restoreReq[0].InstallFingerprint != "fp1" {
		t.Fatalf("restored=%v requests=%+v", res.RestoredInstall, store.restoreReq)
	}
}
