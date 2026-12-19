package setup

import "testing"

func TestInstallerTransactionActive(t *testing.T) {
	cases := []struct {
		mutex, key probeState
		want       bool
	}{
		{probeAbsent, probeAbsent, false},
		{probePresent, probeAbsent, true},
		{probeAbsent, probePresent, true},
		{probeUnknown, probeAbsent, true},
		{probeAbsent, probeUnknown, true},
		{probeUnknown, probeUnknown, true},
	}
	for _, c := range cases {
		if got := installerTransactionActive(c.mutex, c.key); got != c.want {
			t.Errorf("installerTransactionActive(%v, %v) = %v, want %v", c.mutex, c.key, got, c.want)
		}
	}
}

func TestMsiexecAtWork(t *testing.T) {
	cases := []struct {
		txn, child, want bool
	}{
		{false, false, false},
		{true, false, true},
		{false, true, true},
		{true, true, true},
	}
	for _, c := range cases {
		if got := msiexecAtWork(c.txn, c.child); got != c.want {
			t.Errorf("msiexecAtWork(%v, %v) = %v, want %v", c.txn, c.child, got, c.want)
		}
	}
}
