package catalog

// Installer success exit codes (Windows convention).
const (
	ExitSuccess                = 0
	ExitSuccessReboot          = 3010
	ExitSuccessRebootInitiated = 1641
	CatalogRebootExit          = 301
)

var successExitCodes = map[int]bool{
	ExitSuccess:                true,
	ExitSuccessReboot:          true,
	ExitSuccessRebootInitiated: true,
}

var rebootExitCodes = map[int]bool{
	ExitSuccessReboot:          true,
	ExitSuccessRebootInitiated: true,
}

// IsSuccess reports whether an installer exit code is treated as success.
func IsSuccess(code int) bool {
	return successExitCodes[code]
}

// IsRebootRequested reports whether an installer exit code signals reboot pending.
func IsRebootRequested(code int) bool {
	return rebootExitCodes[code]
}

// Winget HRESULTs (unsigned process exit codes on Windows).
const (
	WingetPackageAlreadyInstalled = 0x8A150014
	WingetUpdateNotApplicable     = 0x8A15002B
	WingetNoApplicableInstaller   = 0x8A150010
	WingetPinnedCertMismatch      = 0x8A15005E
)

// IsWingetBenignExit reports winget exit codes that mean the package is already present.
func IsWingetBenignExit(code int) bool {
	u := uint32(code)
	return u == WingetPackageAlreadyInstalled || u == WingetUpdateNotApplicable
}
