package scratch

import "github.com/fenpod/fenpod/packages/fenpod/internal/workloadhints"

func init() {
	workloadhints.RegisterAlwaysRun("sumex-rest-run-services", "demoapp-smoke-guest", "demoapp-dev-login")
}
