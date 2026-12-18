package guest

import "testing"

func TestGuestDeliverPath(t *testing.T) {
	cases := []struct {
		rel  string
		want string
	}{
		{"rest-services.json", `C:\ProgramData\fenpod\scripts\rest-services.json`},
		{"lib/powershell/SumexProvisionHelpers.ps1", `C:\ProgramData\fenpod\lib\powershell\SumexProvisionHelpers.ps1`},
		{`lib\powershell\SumexProvisionHelpers.ps1`, `C:\ProgramData\fenpod\lib\powershell\SumexProvisionHelpers.ps1`},
		{"subdir/helper.ps1", `C:\ProgramData\fenpod\scripts\subdir\helper.ps1`},
	}
	for _, tc := range cases {
		if got := GuestDeliverPath(tc.rel); got != tc.want {
			t.Fatalf("GuestDeliverPath(%q)=%q want %q", tc.rel, got, tc.want)
		}
	}
}
