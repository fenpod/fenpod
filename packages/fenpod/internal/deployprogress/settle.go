package deployprogress

import "time"

// GuestPollInterval matches the agent tray poller (deploy_progress_poll.go).
// Keep these in sync: host quiesce must cover several guest polls.
const GuestPollInterval = 2 * time.Second

// GuestPollRepublishCount is how many times the terminal snapshot is rewritten
// while artifact HTTP is still up. Spacing is GuestPollInterval, so the guest
// has this many chances to observe Complete/Fail before release().
const GuestPollRepublishCount = 3

// GuestPollSettle is the total hold after a terminal publish before Acquire
// release() may stop the listener.
const GuestPollSettle = GuestPollRepublishCount * GuestPollInterval

// sleepFn is replaced in tests.
var sleepFn = time.Sleep

// QuiesceForGuest re-publishes the current snapshot GuestPollRepublishCount
// times, waiting GuestPollInterval between writes. Call via defer after
// artifact.Acquire when a Publisher is serving host-to-guest.json through that
// listener — including after Complete/Fail — so the guest tray can catch the
// terminal frame before the HTTP server stops.
//
// pub may be nil (early failure before New); the hold still runs so callers can
// always defer QuiesceForGuest(pub) after Acquire.
func QuiesceForGuest(pub *Publisher) {
	for i := 0; i < GuestPollRepublishCount; i++ {
		if pub != nil {
			pub.mu.Lock()
			pub.publishLocked()
			pub.mu.Unlock()
		}
		sleepFn(GuestPollInterval)
	}
}

// HoldForGuestPoll is QuiesceForGuest(nil): wait only, no republish.
// Prefer QuiesceForGuest when a Publisher is available.
func HoldForGuestPoll() {
	QuiesceForGuest(nil)
}
