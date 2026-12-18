package probe

import (
	"reflect"
	"testing"
)

const dismTable = `
Deployment Image Servicing and Management tool
Version: 10.0.26300.1

Image Version: 10.0.26300.9457

Features listing for package : Microsoft-Windows-Foundation-Package~31bf3856ad364e35~amd64~~10.0.26300.1

------------------------------------------- | --------
Feature Name                                | State
------------------------------------------- | --------
IIS-WebServerRole                           | Enabled
IIS-WebServer                               | Disabled
IIS-ASPNET45                                | Enable Pending
NetFx3                                      | Disabled with Payload Removed

The operation completed successfully.
`

func TestParseDismFeatureTable(t *testing.T) {
	states := parseDismFeatureTable(dismTable)
	want := map[string]string{
		"iis-webserverrole": "Enabled",
		"iis-webserver":     "Disabled",
		"iis-aspnet45":      "Enable Pending",
		"netfx3":            "Disabled with Payload Removed",
	}
	if !reflect.DeepEqual(states, want) {
		t.Fatalf("states = %v", states)
	}
}

func TestClassifyFeatures(t *testing.T) {
	states := parseDismFeatureTable(dismTable)
	missing, pending := classifyFeatures([]string{"IIS-WebServerRole", "iis-webserver", "IIS-ASPNET45", "IIS-Missing", " "}, states)
	if want := []string{"iis-webserver=Disabled", "IIS-Missing=unknown"}; !reflect.DeepEqual(missing, want) {
		t.Fatalf("missing = %v, want %v", missing, want)
	}
	if want := []string{"IIS-ASPNET45"}; !reflect.DeepEqual(pending, want) {
		t.Fatalf("pending = %v, want %v", pending, want)
	}
}

func TestDismEnableArgsBatchesFeatures(t *testing.T) {
	got := dismEnableArgs([]string{"IIS-WebServer", "IIS-ASPNET45"})
	want := []string{"/English", "/Online", "/Enable-Feature", "/FeatureName:IIS-WebServer", "/FeatureName:IIS-ASPNET45", "/All", "/NoRestart"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("args = %v", got)
	}
}
