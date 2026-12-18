package qemu

import (
	"strings"
	"testing"
)

func noenv(string) string { return "" }

func TestResolveSizingDefaultWithoutProfile(t *testing.T) {
	got, why, err := ResolveSizing(SizingInputs{HostCPUs: 16, HostMemoryMB: 64000, Getenv: noenv})
	if err != nil || got != DefaultSizing || why != "default size" {
		t.Fatalf("%+v %q %v", got, why, err)
	}
}

func TestResolveSizingProfilesOnALargeHost(t *testing.T) {
	cases := map[string]Sizing{
		"small":  {CPUs: 2, MemoryMB: 4096},
		"medium": {CPUs: 4, MemoryMB: 8192},
		"large":  {CPUs: 8, MemoryMB: 16384},
		"LARGE ": {CPUs: 8, MemoryMB: 16384},
	}
	for profile, want := range cases {
		got, _, err := ResolveSizing(SizingInputs{Profile: profile, HostCPUs: 16, HostMemoryMB: 64000, Getenv: noenv})
		if err != nil || got != want {
			t.Errorf("%q: got %+v err %v, want %+v", profile, got, err, want)
		}
	}
}

func TestResolveSizingReducedToTheHost(t *testing.T) {
	// 8 cores, 16 GB (a common laptop): large asks for 8 CPUs / 16 GB.
	got, why, err := ResolveSizing(SizingInputs{Profile: "large", HostCPUs: 8, HostMemoryMB: 16384, Getenv: noenv})
	if err != nil || got != (Sizing{CPUs: 8, MemoryMB: 8192}) {
		t.Fatalf("%+v %v", got, err)
	}
	if !strings.Contains(why, "half of the host") {
		t.Fatalf("why = %q", why)
	}
	// 4 cores, 8 GB: medium keeps the 4 GB floor and never exceeds the cores.
	got, _, _ = ResolveSizing(SizingInputs{Profile: "medium", HostCPUs: 4, HostMemoryMB: 8192, Getenv: noenv})
	if got != (Sizing{CPUs: 4, MemoryMB: 4096}) {
		t.Fatalf("%+v", got)
	}
	got, _, _ = ResolveSizing(SizingInputs{Profile: "large", HostCPUs: 2, HostMemoryMB: 6000, Getenv: noenv})
	if got != (Sizing{CPUs: 2, MemoryMB: 4096}) {
		t.Fatalf("small host: %+v", got)
	}
	// Unknown host memory: the profile target stands.
	got, _, _ = ResolveSizing(SizingInputs{Profile: "large", HostCPUs: 0, HostMemoryMB: 0, Getenv: noenv})
	if got != (Sizing{CPUs: 8, MemoryMB: 16384}) {
		t.Fatalf("unknown host: %+v", got)
	}
}

func TestResolveSizingEnvOverridesAreTakenAsGiven(t *testing.T) {
	env := map[string]string{"FENPOD_VM_CPUS": "12", "FENPOD_VM_MEMORY_MB": "24576"}
	got, why, err := ResolveSizing(SizingInputs{Profile: "small", HostCPUs: 4, HostMemoryMB: 8192,
		Getenv: func(k string) string { return env[k] }})
	if err != nil || got != (Sizing{CPUs: 12, MemoryMB: 24576}) || !strings.Contains(why, "FENPOD_VM_CPUS") {
		t.Fatalf("%+v %q %v", got, why, err)
	}
	// One override only: the other value comes from the profile.
	got, _, err = ResolveSizing(SizingInputs{Profile: "medium", HostCPUs: 16, HostMemoryMB: 64000,
		Getenv: func(k string) string { return map[string]string{"FENPOD_VM_CPUS": "6"}[k] }})
	if err != nil || got != (Sizing{CPUs: 6, MemoryMB: 8192}) {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestResolveSizingRejectsBadInput(t *testing.T) {
	if _, _, err := ResolveSizing(SizingInputs{Profile: "huge", Getenv: noenv}); err == nil {
		t.Fatal("unknown profile must be an error")
	}
	for k, v := range map[string]string{"FENPOD_VM_CPUS": "0", "FENPOD_VM_MEMORY_MB": "512"} {
		k, v := k, v
		if _, _, err := ResolveSizing(SizingInputs{Getenv: func(key string) string {
			if key == k {
				return v
			}
			return ""
		}}); err == nil {
			t.Errorf("%s=%s must be an error", k, v)
		}
	}
	if _, _, err := ResolveSizing(SizingInputs{Getenv: func(k string) string {
		if k == "FENPOD_VM_CPUS" {
			return "four"
		}
		return ""
	}}); err == nil {
		t.Fatal("non-numeric CPUs must be an error")
	}
}

func TestParseMeminfoTotalMB(t *testing.T) {
	if got := parseMeminfoTotalMB("MemTotal:       64012345 kB\nMemFree: 1 kB\n"); got != 62512 {
		t.Fatalf("got %d", got)
	}
	if got := parseMeminfoTotalMB("nothing here"); got != 0 {
		t.Fatalf("got %d", got)
	}
}

func TestParseSysctlMemsizeMB(t *testing.T) {
	if got := parseSysctlMemsizeMB("17179869184\n"); got != 16384 {
		t.Fatalf("got %d", got)
	}
	if got := parseSysctlMemsizeMB("oops"); got != 0 {
		t.Fatalf("got %d", got)
	}
}
