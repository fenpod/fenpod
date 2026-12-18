package catalog

import (
	"strings"
	"testing"
)

func TestValidateBootstrapURLAllowsKnownHosts(t *testing.T) {
	for _, u := range []string{
		"https://community.chocolatey.org/install.ps1",
		"https://get.scoop.sh",
	} {
		if err := validateBootstrapURL(u); err != nil {
			t.Fatalf("%s: %v", u, err)
		}
	}
}

func TestValidateBootstrapURLRejectsUnknownHost(t *testing.T) {
	err := validateBootstrapURL("https://evil.example/bootstrap.ps1")
	if err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("unexpected: %v", err)
	}
}

func TestValidateBootstrapURLOverride(t *testing.T) {
	t.Setenv("FENPOD_CATALOG_ALLOW_REMOTE_BOOTSTRAP", "1")
	if err := validateBootstrapURL("https://evil.example/bootstrap.ps1"); err != nil {
		t.Fatal(err)
	}
}
