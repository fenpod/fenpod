package inventory

import "testing"

func TestNormalizeOSVersion(t *testing.T) {
	c, v := normalizeOSVersion("Windows 10 Pro", "6.3", "26300", "25H2", 10, 0, true)
	if c != "Windows 11 Pro" || v != "10.0 (25H2)" {
		t.Fatalf("win11: %q %q", c, v)
	}
	c, v = normalizeOSVersion("Windows 10 Pro", "6.3", "19045", "22H2", 10, 0, true)
	if c != "Windows 10 Pro" || v != "10.0 (22H2)" {
		t.Fatalf("win10: %q %q", c, v)
	}
	c, v = normalizeOSVersion("Windows Server 2022 Standard Evaluation", "6.3", "20348", "", 10, 0, true)
	if c != "Windows Server 2022 Standard Evaluation" || v != "10.0" {
		t.Fatalf("server: %q %q", c, v)
	}
	if _, v = normalizeOSVersion("X", "6.3", "", "", 0, 0, false); v != "6.3" {
		t.Fatalf("fallback: %q", v)
	}
}
