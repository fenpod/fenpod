package env

import (
	"testing"
	"time"
)

func TestGuestURLCatalogEnvTimeoutsDefaults(t *testing.T) {
	t.Setenv("FENPOD_GUEST_URL_CATALOG_ITEM_TIMEOUT_SEC", "")
	t.Setenv("FENPOD_GUEST_URL_CATALOG_DISCOVER_TIMEOUT_SEC", "")
	t.Setenv("FENPOD_GUEST_URL_CATALOG_DOWNLOAD_TIMEOUT_SEC", "")
	t.Setenv("FENPOD_GUEST_URL_CATALOG_INSTALL_TIMEOUT_SEC", "")
	t.Setenv("FENPOD_HOST_MIRROR", "")
	if GuestURLCatalogItemTimeoutSec() != 600 {
		t.Fatalf("%d", GuestURLCatalogItemTimeoutSec())
	}
	if GuestURLCatalogDownloadTimeoutSec() != 900 {
		t.Fatalf("%d", GuestURLCatalogDownloadTimeoutSec())
	}
	if GuestURLCatalogScriptBufferSec() != 300 {
		t.Fatalf("%d", GuestURLCatalogScriptBufferSec())
	}
	envMap := GuestURLCatalogEnvTimeouts(600)
	if envMap["FENPOD_GUEST_URL_CATALOG_ITEM_TIMEOUT_SEC"] != "600" {
		t.Fatalf("%v", envMap)
	}
	if _, ok := envMap["FENPOD_GUEST_URL_CATALOG_DISCOVER_TIMEOUT_SEC"]; !ok {
		t.Fatal(envMap)
	}
}

func TestResolveGuestScriptTimeoutMs(t *testing.T) {
	t.Setenv("FENPOD_GUEST_INSTALL_TIMEOUT_MS", "")
	if got := ResolveGuestScriptTimeoutMs(map[string]any{"timeout_seconds": 7200}); got != 7_200_000 {
		t.Fatalf("%d", got)
	}
	if got := ResolveGuestScriptTimeoutMs(map[string]any{}); got != GuestInstallTimeoutMs() {
		t.Fatalf("%d", got)
	}
}

func TestGuestWaitTimeoutDefaults(t *testing.T) {
	t.Setenv("FENPOD_GUEST_WAIT_TIMEOUT_SEC", "")
	t.Setenv("FENPOD_GUEST_WAIT_MAX_ATTEMPTS", "")
	t.Setenv("FENPOD_GUEST_WAIT_INTERVAL_SEC", "")
	got := GuestWaitTimeout()
	if got < 30*time.Minute {
		t.Fatalf("guest wait too short for Windows install: %s", got)
	}
	t.Setenv("FENPOD_GUEST_WAIT_TIMEOUT_SEC", "120")
	if GuestWaitTimeout() != 120*time.Second {
		t.Fatalf("%s", GuestWaitTimeout())
	}
}

func TestGuestWaitStallDefaults(t *testing.T) {
	t.Setenv("FENPOD_GUEST_WAIT_STALL_SEC", "")
	t.Setenv("FENPOD_GUEST_WAIT_RESET_MAX", "")
	t.Setenv("FENPOD_GUEST_WAIT_RESET_ON_STALL", "")
	if GuestWaitStallTimeout() != 45*time.Second {
		t.Fatalf("%s", GuestWaitStallTimeout())
	}
	if GuestWaitResetMax() != 2 {
		t.Fatalf("%d", GuestWaitResetMax())
	}
	if !GuestWaitResetOnStall() {
		t.Fatal("reset on stall should default on")
	}
	t.Setenv("FENPOD_GUEST_WAIT_RESET_ON_STALL", "0")
	if GuestWaitResetOnStall() {
		t.Fatal("expected off")
	}
}

func TestDefaultVMHostname(t *testing.T) {
	t.Setenv("VM_HOSTNAME", "")
	if DefaultVMHostname() != "fenpod-vm.local" {
		t.Fatalf("%s", DefaultVMHostname())
	}
	t.Setenv("VM_HOSTNAME", "custom.local")
	if DefaultVMHostname() != "custom.local" {
		t.Fatalf("%s", DefaultVMHostname())
	}
}
