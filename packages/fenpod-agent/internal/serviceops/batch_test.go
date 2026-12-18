package serviceops

import "testing"

func TestDedupeServiceNames(t *testing.T) {
	got := dedupeServiceNames([]string{" W3SVC ", "w3svc", "", "Spooler", "Spooler"})
	if len(got) != 2 || got[0] != "W3SVC" || got[1] != "Spooler" {
		t.Fatalf("dedupeServiceNames=%v", got)
	}
}
