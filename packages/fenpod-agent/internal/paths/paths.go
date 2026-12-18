// Package paths holds canonical Fenpod guest filesystem paths.
package paths

const (
	DefaultServiceName = "FenpodAgent"

	LegacyFenpodRoot   = `C:\ProgramData\fenpod`
	ProgramDataAgent   = `C:\ProgramData\FenpodAgent`
	ProgramFilesAgent  = `C:\Program Files\Fenpod Agent`
	SetupCompleteLog   = `C:\Provisioning\fenpod\setupcomplete.log`
	SetupCompleteOK    = "fenpod-setupcomplete ok"
	SetupCompleteStart = "fenpod-setupcomplete start"

	ProvisioningRoot        = `C:\Provisioning\fenpod`
	LegacyCatalogStaging    = LegacyFenpodRoot + `\url-catalog-staging`
	LegacyCatalogInitialLog = LegacyFenpodRoot + `\logs\install-catalog-plan-initial.log`
	GuestScriptsDir         = LegacyFenpodRoot + `\scripts`
	// GuestWorkspaceRoot holds project source trees synced from the host (repo-sync task).
	GuestWorkspaceRoot = `C:\project`
	// IIS content roots a site deployment may write to (windows.iis-site task).
	IISSitesRoot   = `C:\Sites`
	IISInetpubRoot = `C:\inetpub`
)
