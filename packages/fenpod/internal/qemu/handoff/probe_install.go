package handoff

func ProbeInstallHandoffReady(vmDir string) (bool, string) {
	if GuestHandoffSafePushed(vmDir) {
		return true, "guest-push"
	}
	return false, ""
}
