package apply

import "time"

// everyInterval returns a check that is true once per interval of elapsed time.
// Polls take varying time, so elapsed seldom lands on an exact multiple.
func everyInterval(interval time.Duration) func(elapsed time.Duration) bool {
	next := interval
	return func(elapsed time.Duration) bool {
		if elapsed < next {
			return false
		}
		next = elapsed - elapsed%interval + interval
		return true
	}
}
