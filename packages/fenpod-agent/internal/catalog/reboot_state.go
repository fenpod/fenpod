package catalog

// noteReboot records installer exit codes that require a guest reboot.
func noteReboot(state *RunState, code int) {
	if state != nil && IsRebootRequested(code) {
		state.RebootRequested = true
	}
}
