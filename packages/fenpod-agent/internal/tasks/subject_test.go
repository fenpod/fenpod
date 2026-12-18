package tasks

import (
	"encoding/json"
	"testing"
)

func TestTaskSubject(t *testing.T) {
	cases := map[string]string{
		`{"script_path":"C:\\ProgramData\\fenpod\\scripts\\Demoapp-Build.ps1","args":["-Secret","x"]}`: "Demoapp-Build.ps1",
		`{"recipe":"dotnet-sdk-9"}`:                              "dotnet-sdk-9",
		`{"project":"C:/project/tariffs/SumexProxy.API.csproj"}`: "SumexProxy.API.csproj",
		`{"plan":{"task":"tariffproxy.smoke","components":{}}}`:  "tariffproxy.smoke",
		`{"spec":{"name":"Tariffs.Example","port":52480}}`:       "Tariffs.Example",
		`{"url":"http://host/secret?token=1","timeout":5}`:       "",
		`{"name":42}`: "",
		`not json`:    "",
	}
	for payload, want := range cases {
		if got := taskSubject(json.RawMessage(payload)); got != want {
			t.Errorf("taskSubject(%s) = %q, want %q", payload, got, want)
		}
	}
}
