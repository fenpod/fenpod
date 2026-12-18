package scratch

import (
	"fmt"
	"os"
	"sync/atomic"
)

var durableRecordingBlocked atomic.Bool

// BlockDurableRecording stops RecordDurablePackageOK (host SIGINT / cancel).
// Completed packages already recorded stay; in-flight work must not become a skip
// for a partially applied or wiped guest.
func BlockDurableRecording(reason string) {
	durableRecordingBlocked.Store(true)
	msg := "Interrupted — durable package skips will not be recorded for in-flight work."
	if reason != "" {
		msg = msg + " (" + reason + ")"
	}
	msg += " If the guest was wiped or apply is incomplete, re-run with --from-scratch or FENPOD_APPLY_SKIP_COMPLETED=0."
	fmt.Fprintln(os.Stderr, msg)
}

// DurableRecordingBlocked reports whether durable OK recording is suppressed.
func DurableRecordingBlocked() bool {
	return durableRecordingBlocked.Load()
}

// ResetDurableRecordingBlock clears the interrupt guard (tests only).
func ResetDurableRecordingBlock() {
	durableRecordingBlocked.Store(false)
}
