package qemu

import (
	"reflect"
	"strings"
	"testing"
)

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestSystemDiskArgsDefaultsMatchPlainQEMU(t *testing.T) {
	boot := 2
	got := systemDiskArgs("/vm/d.qcow2", &boot, DiskTuning{})
	want := []string{
		"-drive", "if=none,file=/vm/d.qcow2,format=qcow2,id=system",
		"-device", "virtio-blk-pci,drive=system,bootindex=2",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
	got = systemDiskArgs("/vm/d.qcow2", nil, DiskTuning{})
	if got[3] != "virtio-blk-pci,drive=system" {
		t.Fatalf("no bootindex expected: %v", got)
	}
}

func TestSystemDiskArgsAllOptions(t *testing.T) {
	boot := 1
	got := systemDiskArgs("/vm/d.qcow2", &boot, DiskTuning{Cache: "unsafe", AIO: "io_uring", Discard: true, IOThread: true})
	want := []string{
		"-object", "iothread,id=fenpod-io0",
		"-drive", "if=none,file=/vm/d.qcow2,format=qcow2,id=system,cache=unsafe,aio=io_uring,discard=unmap,detect-zeroes=unmap",
		"-device", "virtio-blk-pci,drive=system,iothread=fenpod-io0,discard=on,bootindex=1",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
}

// pinLinuxDiskTuning runs a test with the Linux rules, where native and
// io_uring AIO are allowed, whatever the host running the tests.
func pinLinuxDiskTuning(t *testing.T) {
	t.Helper()
	old := diskTuningGOOS
	diskTuningGOOS = "linux"
	t.Cleanup(func() { diskTuningGOOS = old })
}

func TestDiskTuningFromEnv(t *testing.T) {
	pinLinuxDiskTuning(t)
	base := DiskTuning{Cache: "writeback", AIO: "threads", Discard: true}
	got := diskTuningFromEnv(base, envOf(nil))
	if got != base {
		t.Fatalf("no env must keep the base: %+v", got)
	}
	got = diskTuningFromEnv(base, envOf(map[string]string{
		"FENPOD_QEMU_DISK_CACHE": "unsafe", "FENPOD_QEMU_DISK_AIO": "io_uring",
		"FENPOD_QEMU_DISK_DISCARD": "0", "FENPOD_QEMU_DISK_IOTHREAD": "1",
	}))
	if got != (DiskTuning{Cache: "unsafe", AIO: "io_uring", Discard: false, IOThread: true}) {
		t.Fatalf("%+v", got)
	}
	// "default" and unknown values hand the option back to QEMU.
	got = diskTuningFromEnv(base, envOf(map[string]string{"FENPOD_QEMU_DISK_CACHE": "default", "FENPOD_QEMU_DISK_AIO": "bogus"}))
	if got.Cache != "" || got.AIO != "" {
		t.Fatalf("%+v", got)
	}
}

func TestDiskTuningNativeAIOForcesDirectIO(t *testing.T) {
	pinLinuxDiskTuning(t)
	got := diskTuningFromEnv(DiskTuning{Cache: "writeback"}, envOf(map[string]string{"FENPOD_QEMU_DISK_AIO": "native"}))
	if got.Cache != "none" {
		t.Fatalf("aio=native needs cache=none, got %+v", got)
	}
	args := strings.Join(systemDiskArgs("/d", nil, got), " ")
	if !strings.Contains(args, "cache=none,aio=native") {
		t.Fatalf("%s", args)
	}
}

func TestDiskAIOLinuxOnlyValuesIgnoredElsewhere(t *testing.T) {
	old := diskTuningGOOS
	t.Cleanup(func() { diskTuningGOOS = old })
	env := func(k string) string {
		if k == "FENPOD_QEMU_DISK_AIO" {
			return "native"
		}
		return ""
	}
	diskTuningGOOS = "darwin"
	if got := diskTuningFromEnv(DiskTuning{Cache: "writeback"}, env); got.AIO != "" || got.Cache != "writeback" {
		t.Fatalf("darwin: %+v", got)
	}
	diskTuningGOOS = "linux"
	if got := diskTuningFromEnv(DiskTuning{Cache: "writeback"}, env); got.AIO != "native" || got.Cache != "none" {
		t.Fatalf("linux: %+v", got)
	}
}
