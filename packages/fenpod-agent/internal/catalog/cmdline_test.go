package catalog

import "testing"

func TestInstallerCommandLine(t *testing.T) {
	exe := `C:\ProgramData\fenpod\gir-staging\GeneralInvoiceRequestManager500_1.exe`
	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			"InstallShield /v with embedded quotes is passed through raw",
			[]string{"/s", `/v"/quiet INSTALLDIR=\"C:\Program Files (x86)\Sumex\GeneralInvoiceRequest\" "`},
			`"` + exe + `" /s /v"/quiet INSTALLDIR=\"C:\Program Files (x86)\Sumex\GeneralInvoiceRequest\" "`,
		},
		{"plain switches", []string{"/install", "/quiet", "/norestart"}, `"` + exe + `" /install /quiet /norestart`},
		{"argument with spaces is quoted", []string{"/D=C:\\Program Files\\App"}, `"` + exe + `" "/D=C:\Program Files\App"`},
		{"trailing backslash does not escape the closing quote", []string{`C:\Some Dir\`}, `"` + exe + `" "C:\Some Dir\\"`},
		{"no arguments", nil, `"` + exe + `"`},
	}
	for _, tc := range cases {
		if got := installerCommandLine(exe, tc.args); got != tc.want {
			t.Errorf("%s:\n got  %s\n want %s", tc.name, got, tc.want)
		}
	}
}
