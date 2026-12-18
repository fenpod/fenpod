// Package edition identifies the linked Fenpod product edition.
//
// Community binaries never import fenpod-pro. Pro binaries blank-import
// fenpod-pro/register, which calls MarkProBinary() always and Set(Pro) only
// when a valid license (or FENPOD_PRO_DEV) enables Pro features.
package edition

import "sync/atomic"

// Name is the product edition string exposed by `fenpod version`.
type Name string

const (
	// Community is the Apache-2.0 open edition (default).
	Community Name = "community"
	// Pro is the proprietary extension edition.
	Pro Name = "pro"
)

var (
	current   atomic.Value // stores Name
	proBinary atomic.Bool  // true when fenpod_pro register was linked
)

func init() {
	current.Store(Community)
}

// Get returns the active runtime edition (community unless Pro features enabled).
func Get() Name {
	if v, ok := current.Load().(Name); ok && v != "" {
		return v
	}
	return Community
}

// Set records the active runtime edition. Only fenpod-pro/register should call this
// after a valid license check.
func Set(n Name) {
	if n == "" {
		n = Community
	}
	current.Store(n)
}

// MarkProBinary records that this process was built with the Pro overlay linked.
// Call even when the license is missing/expired so status can distinguish
// "Community binary" from "Pro binary falling back to Community".
func MarkProBinary() {
	proBinary.Store(true)
}

// ProBinary reports whether the Pro overlay was linked into this binary.
func ProBinary() bool {
	return proBinary.Load()
}

// IsPro reports whether Pro features are active in this process.
func IsPro() bool {
	return Get() == Pro
}
