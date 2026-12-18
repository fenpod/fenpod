package progress

import coreprogress "github.com/fenpod/fenpod/packages/fenpod-core/progress"

// StatusFromProvider maps catalog provider callback status strings to progress.Status.
func StatusFromProvider(st string) Status {
	return coreprogress.StatusFromProvider(st)
}
