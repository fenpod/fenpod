package qmp

import (
	"testing"
)

func TestEventClassification(t *testing.T) {
	guestReset := Event{Name: "SHUTDOWN", Guest: true, Reason: "guest-reset"}
	if !guestReset.IsGuestReboot() || guestReset.IsHostDriven() || guestReset.IsGuestPanic() {
		t.Fatalf("%+v", guestReset)
	}
	hostReset := Event{Name: "RESET", Guest: false, Reason: "host-qmp-system-reset"}
	if hostReset.IsGuestReboot() || !hostReset.IsHostDriven() {
		t.Fatalf("%+v", hostReset)
	}
	// Real QEMU under reboot=shutdown emits SHUTDOWN (not RESET) for host system_reset.
	hostShutdown := Event{Name: "SHUTDOWN", Guest: false, Reason: "host-qmp-system-reset"}
	if hostShutdown.IsGuestReboot() || !hostShutdown.IsHostDriven() {
		t.Fatalf("host SHUTDOWN must be host-driven, not guest reboot: %+v", hostShutdown)
	}
	panicEv := Event{Name: "GUEST_PANICKED"}
	if !panicEv.IsGuestPanic() {
		t.Fatal(panicEv)
	}
	// Host pause / panic=pause STOP must not look like a guest reboot.
	stop := Event{Name: "STOP"}
	if stop.IsGuestReboot() {
		t.Fatalf("STOP without guest reason must not be IsGuestReboot: %+v", stop)
	}
}

func TestParseEvent(t *testing.T) {
	ev := parseEvent(map[string]any{
		"event": "SHUTDOWN",
		"data":  map[string]any{"guest": true, "reason": "guest-reset"},
	})
	if ev.Name != "SHUTDOWN" || !ev.Guest || ev.Reason != "guest-reset" {
		t.Fatalf("%+v", ev)
	}
	if FormatEvent(ev) != "SHUTDOWN guest=true reason=guest-reset" {
		t.Fatalf("%q", FormatEvent(ev))
	}
}
