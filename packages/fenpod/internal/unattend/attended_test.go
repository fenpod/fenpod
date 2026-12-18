package unattend

import (
	"strings"
	"testing"
)

func TestBuildAttendedBypass(t *testing.T) {
	text, err := BuildAttendedBypassAutounattend("arm64")
	if err != nil {
		t.Fatal(err)
	}
	if err := AssertAttendedBypassAutounattend(text); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "Microsoft-Windows-PnpCustomizationsWinPE") {
		t.Fatal("winpe missing")
	}
	if !strings.Contains(text, StageCmdFilename) {
		t.Fatal("stage cmd missing")
	}
	if strings.Contains(text, "<ImageInstall>") {
		t.Fatal("must not automate ImageInstall")
	}
}
