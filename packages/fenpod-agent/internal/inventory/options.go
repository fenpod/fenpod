package inventory

// Options controls guest software inventory collection.
type Options struct {
	MaxPrograms     int
	IncludeAppx     bool
	IncludeFeatures bool
	IncludeWinget   bool
	IncludeChoco    bool
}

// DefaultOptions matches Get-GuestSoftwareInventory.ps1 defaults.
func DefaultOptions() Options {
	return Options{
		MaxPrograms:     600,
		IncludeFeatures: true,
		IncludeWinget:   true,
		IncludeChoco:    true,
	}
}
