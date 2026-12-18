package qemu

import "testing"

func TestIsInstallISOPath(t *testing.T) {
	cases := map[string]bool{
		"/cache/fenpod-arm64-install.iso": true,
		"/tmp/Windows11.iso":              true,
		"/tmp/win11_repack.iso":           true,
		"/tmp/install.iso":                true,
		"/tmp/virtio-win.iso":             false,
		"/tmp/data.img":                   false,
	}
	for path, want := range cases {
		if got := isInstallISOPath(path); got != want {
			t.Fatalf("%s: got %v want %v", path, got, want)
		}
	}
}

func TestDiscoverInstallDriveIDsFallback(t *testing.T) {
	ids := DiscoverInstallDriveIDs(t.TempDir())
	if ids.DeviceID != installDeviceID || len(ids.DriveIDs) < 1 || ids.DriveIDs[0] != installDriveID {
		t.Fatalf("%+v", ids)
	}
}

func TestPeripheralIDFromQDev(t *testing.T) {
	cases := map[string]string{
		"/machine/peripheral/fenpod-install-cd":                               "fenpod-install-cd",
		"/machine/peripheral/fenpod-install-cd/fenpod-install-cd.0/legacy[0]": "fenpod-install-cd",
		"fenpod-install-cd":             "fenpod-install-cd",
		"":                              "",
		"/machine/peripheral/":          "",
		"/machine/unattached/device[0]": "",
	}
	for in, want := range cases {
		if got := peripheralIDFromQDev(in); got != want {
			t.Fatalf("%q: got %q want %q", in, got, want)
		}
	}
}
