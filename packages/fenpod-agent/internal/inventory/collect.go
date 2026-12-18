package inventory

// Collect builds the v1 software inventory document (Get-GuestSoftwareInventory.ps1 shape).
func Collect(opts Options) (map[string]any, error) {
	if opts.MaxPrograms <= 0 {
		opts.MaxPrograms = DefaultOptions().MaxPrograms
	}
	if opts.MaxPrograms > 2000 {
		opts.MaxPrograms = 2000
	}
	return collectPlatform(opts)
}
