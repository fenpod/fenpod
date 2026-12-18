package env

import (
	"testing"
	"time"
)

func TestCatalogAndGuestRebootEnvDefaults(t *testing.T) {
	t.Setenv("FENPOD_CATALOG_REBOOT_PASSES", "")
	t.Setenv("FENPOD_GUEST_SCRIPT_REBOOT_PASSES", "")
	t.Setenv("FENPOD_GUEST_PACKAGE_FAILURE_RETRIES", "")
	t.Setenv("FENPOD_GUEST_PACKAGE_FAILURE_RETRY_BACKOFF_SEC", "")
	if CatalogRebootPasses() != 2 {
		t.Fatalf("catalog passes=%d", CatalogRebootPasses())
	}
	if GuestScriptRebootPasses() != 12 {
		t.Fatalf("script passes=%d", GuestScriptRebootPasses())
	}
	if GuestPackageFailureRetries() != 2 {
		t.Fatalf("failure retries=%d", GuestPackageFailureRetries())
	}
	if GuestPackageFailureRetryBackoff() != 10*time.Second {
		t.Fatalf("backoff=%s", GuestPackageFailureRetryBackoff())
	}
	t.Setenv("FENPOD_CATALOG_REBOOT_PASSES", "4")
	if CatalogRebootPasses() != 4 {
		t.Fatalf("got %d", CatalogRebootPasses())
	}
	t.Setenv("FENPOD_GUEST_PACKAGE_FAILURE_RETRIES", "0")
	if GuestPackageFailureRetries() != 0 {
		t.Fatalf("expected 0 retries")
	}
}

func TestPostSetupCompleteRebootEnvDefaults(t *testing.T) {
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT", "")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_QUIET_WAIT_SEC", "")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_MIN_QUIET_SEC", "")
	if !PostSetupCompleteRebootEnabled() {
		t.Fatal("expected default on")
	}
	if PostSetupCompleteQuietWait() != 600*time.Second {
		t.Fatalf("quiet wait=%s", PostSetupCompleteQuietWait())
	}
	if PostSetupCompleteMinQuiet() != 30*time.Second {
		t.Fatalf("min quiet=%s", PostSetupCompleteMinQuiet())
	}
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_SERVICING_QUIET_SEC", "")
	if PostSetupCompleteServicingQuiet() != 180*time.Second {
		t.Fatalf("servicing quiet=%s", PostSetupCompleteServicingQuiet())
	}
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_HTTP_TIMEOUT_SEC", "")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_ATTEMPTS", "")
	if PostSetupCompleteRebootHTTPTimeout() != 90*time.Second {
		t.Fatalf("http timeout=%s", PostSetupCompleteRebootHTTPTimeout())
	}
	if PostSetupCompleteRebootAttempts() != 3 {
		t.Fatalf("attempts=%d", PostSetupCompleteRebootAttempts())
	}
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_WAIT_SEC", "")
	if PostSetupCompleteRebootWait() != 30*time.Minute {
		t.Fatalf("reboot wait=%s", PostSetupCompleteRebootWait())
	}
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_SERVICING_TIMEOUT_SEC", "")
	if PostSetupCompleteServicingTimeout() != 90*time.Minute {
		t.Fatalf("servicing timeout=%s", PostSetupCompleteServicingTimeout())
	}
	t.Setenv("FENPOD_GUEST_WAIT_SETUPCOMPLETE_MAX_SEC", "")
	if GuestWaitSetupCompleteMax() != 90*time.Minute {
		t.Fatalf("setupcomplete max=%s", GuestWaitSetupCompleteMax())
	}
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT", "0")
	if PostSetupCompleteRebootEnabled() {
		t.Fatal("expected off")
	}
}

func TestInstallHandoffAndPostHandoffEnv(t *testing.T) {
	t.Setenv("FENPOD_QEMU_INSTALL_HANDOFF_HOST_RECOVERY", "")
	t.Setenv("FENPOD_POST_HANDOFF_BOOTSTRAP", "")
	t.Setenv("FENPOD_POST_HANDOFF_GRACE_SEC", "")
	if !InstallHandoffHostRecoveryEnabled() || !PostHandoffBootstrapEnabled() {
		t.Fatal("expected defaults on")
	}
	if PostHandoffGrace() != 180*time.Second {
		t.Fatalf("%s", PostHandoffGrace())
	}
	t.Setenv("FENPOD_QEMU_INSTALL_HANDOFF_HOST_RECOVERY", "0")
	if InstallHandoffHostRecoveryEnabled() {
		t.Fatal("expected off")
	}
}
