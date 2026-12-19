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

// GuestReads reports the reads of the host's progress served by this process:
// how many began, the highest numbered one answered in full, and whether this
// process runs the server at all. projectup sets it to artifact.HostProgressReads;
// nil (or serving false) keeps the fixed wait.
var GuestReads func() (started, answered uint64, serving bool)

// guestReadCheckInterval is how often QuiesceForGuest looks for the guest's read.
const guestReadCheckInterval = 100 * time.Millisecond

// QuiesceForGuest publishes the current snapshot once more and gives the guest
// tray the chance to read it before the HTTP server stops. Call via defer after
// artifact.Acquire when a Publisher is serving host-to-guest.json through that
// listener, including after Complete/Fail.
//
// When this process runs the server it knows what the guest read:
//   - the guest read the progress after this publish: done, usually within one
//     guest poll (GuestPollInterval) instead of the full wait;
//   - nothing in the guest ever read it (no tray, no desktop session): there is
//     nobody to wait for.
//
// Otherwise the snapshot is re-published GuestPollRepublishCount times,
// GuestPollInterval apart, as before. That is also the longest this ever takes.
//
// pub may be nil (early failure before New); the wait still runs so callers can
// always defer QuiesceForGuest(pub) after Acquire.
func QuiesceForGuest(pub *Publisher) {
	republish := func() {
		if pub != nil {
			pub.mu.Lock()
			pub.publishLocked()
			pub.mu.Unlock()
		}
	}
	if GuestReads != nil {
		if started, _, serving := GuestReads(); serving {
			if started == 0 {
				republish()
				return
			}
			republish()
			// Reads numbered above this began after the publish above.
			published, _, _ := GuestReads()
			checksPerPoll := int(GuestPollInterval / guestReadCheckInterval)
			for i := 0; i < GuestPollRepublishCount*checksPerPoll; i++ {
				if _, answered, _ := GuestReads(); answered > published {
					return
				}
				sleepFn(guestReadCheckInterval)
				if (i+1)%checksPerPoll == 0 {
					republish()
				}
			}
			return
		}
	}
	for i := 0; i < GuestPollRepublishCount; i++ {
		republish()
		sleepFn(GuestPollInterval)
	}
}

// HoldForGuestPoll is QuiesceForGuest(nil): wait only, no republish.
// Prefer QuiesceForGuest when a Publisher is available.
func HoldForGuestPoll() {
	QuiesceForGuest(nil)
}
