package qemu

import (
	"fmt"
	"os"
	"runtime"
	"strings"
)

// DiskTuning is how the system disk is attached to QEMU.
//
// The zero value attaches it with QEMU's own defaults (cache=writeback, a thread
// pool for I/O, no discard, the main loop for virtio-blk).
type DiskTuning struct {
	Cache    string // "" | writeback | none | unsafe | directsync | writethrough
	AIO      string // "" | threads | native | io_uring
	Discard  bool   // pass TRIM through and free the space in the qcow2 file
	IOThread bool   // handle virtio-blk requests off QEMU's main loop
}

var validDiskCache = map[string]bool{"writeback": true, "none": true, "unsafe": true, "directsync": true, "writethrough": true}

// diskTuningGOOS is the host OS; a variable so tests can change it.
var diskTuningGOOS = runtime.GOOS

var validDiskAIO = map[string]bool{"threads": true, "native": true, "io_uring": true}

// diskTuningFromEnv applies FENPOD_QEMU_DISK_* on top of base.
//
//	FENPOD_QEMU_DISK_CACHE     writeback|none|unsafe|directsync|writethrough|default
//	FENPOD_QEMU_DISK_AIO       threads|native|io_uring|default
//	FENPOD_QEMU_DISK_DISCARD   1|0
//	FENPOD_QEMU_DISK_IOTHREAD  1|0
//
// "default" (or an unknown value) leaves the option to QEMU.
func diskTuningFromEnv(base DiskTuning, getenv func(string) string) DiskTuning {
	if getenv == nil {
		getenv = os.Getenv
	}
	t := base
	if v := strings.ToLower(strings.TrimSpace(getenv("FENPOD_QEMU_DISK_CACHE"))); v != "" {
		t.Cache = ""
		if validDiskCache[v] {
			t.Cache = v
		}
	}
	if v := strings.ToLower(strings.TrimSpace(getenv("FENPOD_QEMU_DISK_AIO"))); v != "" {
		t.AIO = ""
		if validDiskAIO[v] {
			t.AIO = v
		}
	}
	if v, ok := envSwitch(getenv("FENPOD_QEMU_DISK_DISCARD")); ok {
		t.Discard = v
	}
	if v, ok := envSwitch(getenv("FENPOD_QEMU_DISK_IOTHREAD")); ok {
		t.IOThread = v
	}
	// native and io_uring exist only in Linux builds of QEMU; elsewhere QEMU
	// refuses to start, so keep its default instead.
	if (t.AIO == "native" || t.AIO == "io_uring") && diskTuningGOOS != "linux" {
		fmt.Fprintf(os.Stderr, "FENPOD_QEMU_DISK_AIO=%s works only on Linux hosts: ignored\n", t.AIO)
		t.AIO = ""
	}
	// aio=native needs O_DIRECT; QEMU refuses it with a cached mode.
	if t.AIO == "native" && t.Cache != "none" && t.Cache != "directsync" {
		t.Cache = "none"
	}
	return t
}

func envSwitch(raw string) (value, set bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	default:
		return false, false
	}
}

const systemIOThreadID = "fenpod-io0"

// systemDiskArgs returns the QEMU arguments for the system disk. The drive id is
// always "system": query-blockstats and the install stall detector look it up by
// that name.
func systemDiskArgs(diskPath string, bootindex *int, t DiskTuning) []string {
	drive := fmt.Sprintf("if=none,file=%s,format=qcow2,id=system", diskPath)
	if t.Cache != "" {
		drive += ",cache=" + t.Cache
	}
	if t.AIO != "" {
		drive += ",aio=" + t.AIO
	}
	if t.Discard {
		drive += ",discard=unmap,detect-zeroes=unmap"
	}
	device := "virtio-blk-pci,drive=system"
	var args []string
	if t.IOThread {
		args = append(args, "-object", "iothread,id="+systemIOThreadID)
		device += ",iothread=" + systemIOThreadID
	}
	if t.Discard {
		device += ",discard=on"
	}
	if bootindex != nil {
		device += fmt.Sprintf(",bootindex=%d", *bootindex)
	}
	return append(args, "-drive", drive, "-device", device)
}
