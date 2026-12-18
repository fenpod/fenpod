package serviceops

// ProgressFn mirrors catalog provider progress callbacks for guest→host reporting.
type ProgressFn func(status, message string)
