//go:build !windows

package catalog

// The lookups exist on Windows only; elsewhere nothing counts as installed.
func platformInstalledProbes() installedProbes { return installedProbes{} }
