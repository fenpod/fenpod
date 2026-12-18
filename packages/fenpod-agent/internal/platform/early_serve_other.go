//go:build !windows

package platform

func StartEarlyServe(_, _, _ string) error { return nil }
func StopEarlyServe(_ string) error        { return nil }
func EarlyServeAlive(_ string) bool        { return false }
