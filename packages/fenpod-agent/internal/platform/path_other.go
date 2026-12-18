//go:build !windows

package platform

// MergeMachinePathIntoEnviron is a no-op off Windows.
func MergeMachinePathIntoEnviron(environ []string) []string {
	return environ
}
