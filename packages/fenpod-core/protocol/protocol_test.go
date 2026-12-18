package protocol

import (
	"strings"
	"testing"
)

func TestCurrentMap(t *testing.T) {
	m := Current().Map()
	if m["http"] != 1 || m["progress"] != 1 || m["transfer"] != 1 {
		t.Fatalf("unexpected Current map: %#v", m)
	}
}

func TestCheckLegacyNoProtocols(t *testing.T) {
	if err := Check("0.1.0", nil); err != nil {
		t.Fatal(err)
	}
	if err := Check("0.1.0", map[string]any{}); err != nil {
		t.Fatal(err)
	}
}

func TestCheckCurrentProtocols(t *testing.T) {
	if err := Check("0.1.1", mapAsAny(Current().Map())); err != nil {
		t.Fatal(err)
	}
}

func TestCheckProtocolTooOld(t *testing.T) {
	want := Current()
	want.Progress = 2
	agent := mapAsAny(Current().Map()) // progress=1
	err := CheckAgainst("0.1.0", agent, want, MinAgentVersion)
	if err == nil || !strings.Contains(err.Error(), "progress") {
		t.Fatalf("err=%v", err)
	}
}

func TestCheckAgentTooOld(t *testing.T) {
	err := Check("0.0.9", nil)
	if err == nil || !strings.Contains(err.Error(), "below minimum") {
		t.Fatalf("err=%v", err)
	}
}

func TestCheckMissingAgentVersion(t *testing.T) {
	err := Check("", nil)
	if err == nil || !strings.Contains(err.Error(), "version missing") {
		t.Fatalf("err=%v", err)
	}
}

func TestCompareSemver(t *testing.T) {
	if CompareSemver("0.1.0", "0.1.0") != 0 {
		t.Fatal("eq")
	}
	if CompareSemver("0.1.1", "0.1.0") != 1 {
		t.Fatal("gt")
	}
	if CompareSemver("0.1.0-dev", "0.1.0") != 0 {
		t.Fatal("prerelease ignored")
	}
	if CompareSemver("0.0.9", MinAgentVersion) >= 0 {
		t.Fatal("0.0.9 should be below min")
	}
}

func TestParseVersions(t *testing.T) {
	v, ok := ParseVersions(map[string]any{"http": float64(1), "progress": float64(2)})
	if !ok || v.HTTP != 1 || v.Progress != 2 {
		t.Fatalf("got %#v ok=%v", v, ok)
	}
	if _, ok := ParseVersions(nil); ok {
		t.Fatal("nil should be absent")
	}
}

func mapAsAny(m map[string]int) map[string]any {
	out := make(map[string]any, len(m))
	for k, n := range m {
		out[k] = n
	}
	return out
}
