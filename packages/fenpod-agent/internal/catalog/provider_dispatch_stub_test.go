//go:build !windows

package catalog

import (
	"context"
	"strings"
	"testing"
)

func TestRunProviderStepKnownProvidersRequireWindows(t *testing.T) {
	for _, provider := range KnownProviders {
		t.Run(provider, func(t *testing.T) {
			step := Step{Provider: provider, PackageID: "test-" + provider}
			_, err := RunProviderStep(context.Background(), step, ProviderContext{})
			if err == nil {
				t.Fatal("expected error on non-windows")
			}
			if !strings.Contains(err.Error(), "requires windows") {
				t.Fatalf("unexpected: %v", err)
			}
			if !strings.Contains(err.Error(), provider) {
				t.Fatalf("error should name provider: %v", err)
			}
		})
	}
}
