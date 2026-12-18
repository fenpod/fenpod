package catalog

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestRunProviderStepInvalidInstallJSON(t *testing.T) {
	step := Step{
		Provider: "exe",
		Install:  json.RawMessage(`{not-json}`),
	}
	_, err := RunProviderStep(context.Background(), step, ProviderContext{})
	if err == nil {
		t.Fatal("expected decode error")
	}
	if !strings.Contains(err.Error(), "decode install spec") {
		t.Fatalf("unexpected: %v", err)
	}
}

func TestRunProviderStepUnknownProvider(t *testing.T) {
	step := Step{Provider: "homebrew", PackageID: "pkg"}
	_, err := RunProviderStep(context.Background(), step, ProviderContext{})
	if err == nil {
		t.Fatal("expected error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "homebrew") {
		t.Fatalf("unexpected: %s", msg)
	}
}

func TestKnownProvidersCount(t *testing.T) {
	if len(KnownProviders) != 9 {
		t.Fatalf("update KnownProviders when adding providers (len=%d)", len(KnownProviders))
	}
}
