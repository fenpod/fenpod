package httputil

import (
	"strings"
	"testing"
)

func TestValidateFetchURLAllowsLoopback(t *testing.T) {
	if err := ValidateFetchURL("http://127.0.0.1:8080/file.bin"); err != nil {
		t.Fatal(err)
	}
}

func TestValidateFetchURLMatchesBase(t *testing.T) {
	base := "http://10.0.2.2:18765/harness"
	if err := ValidateFetchURL(base+"/pkg.exe", base); err != nil {
		t.Fatal(err)
	}
}

func TestValidateFetchURLRejectsUnknownHost(t *testing.T) {
	err := ValidateFetchURL("https://evil.example/x.bin", "http://10.0.2.2:18765/harness")
	if err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("unexpected: %v", err)
	}
}

func TestValidateFetchURLOverride(t *testing.T) {
	t.Setenv("FENPOD_AGENT_ALLOW_REMOTE_FETCH", "1")
	if err := ValidateFetchURL("https://evil.example/x.bin"); err != nil {
		t.Fatal(err)
	}
}
