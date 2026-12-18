package apply

import (
	"testing"
	"time"
)

func TestPostSetupCompleteQuietDrainOptsWiresEnv(t *testing.T) {
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_MIN_QUIET_SEC", "7")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_SERVICING_QUIET_SEC", "11")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_SERVICING_TIMEOUT_SEC", "13")

	opts := postSetupCompleteQuietDrainOpts(90*time.Second, nil)
	if opts.Timeout != 90*time.Second {
		t.Fatalf("timeout=%s", opts.Timeout)
	}
	if opts.MinQuiet != 7*time.Second {
		t.Fatalf("minQuiet=%s", opts.MinQuiet)
	}
	if opts.AfterServicingQuiet != 11*time.Second {
		t.Fatalf("afterServicing=%s", opts.AfterServicingQuiet)
	}
	if opts.ServicingTimeout != 13*time.Second {
		t.Fatalf("servicingTimeout=%s", opts.ServicingTimeout)
	}
}
