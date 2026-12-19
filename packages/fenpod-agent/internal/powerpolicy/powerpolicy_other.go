//go:build !windows

package powerpolicy

import "context"

// KeepAwake does nothing off Windows.
func KeepAwake(context.Context) Result {
	return Result{Reason: "not a Windows guest"}
}
