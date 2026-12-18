//go:build !windows

package catalog

import "context"

func runPostScript(_ context.Context, _ InstallSpec, _ string, _ ProviderContext) error {
	return nil
}
