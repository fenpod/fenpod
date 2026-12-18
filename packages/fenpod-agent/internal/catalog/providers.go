package catalog

// KnownProviders lists catalog provider strings implemented on Windows guests.
var KnownProviders = []string{
	"choco_bootstrap",
	"choco",
	"scoop_bootstrap",
	"scoop",
	"winget",
	"exe",
	"msi",
	"zip",
	"portable_zip",
}
