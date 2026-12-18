package qemu

import (
	"path/filepath"
	"testing"
)

func TestImageManifestIDDefaultFollowsVMArch(t *testing.T) {
	root := t.TempDir()
	cases := map[string]string{
		"fenpod-vm-amd64": "win11-client-amd64",
		"fenpod-demo-x64": "win11-client-amd64",
		"fenpod-vm-arm64": "win11-client-arm64",
	}
	for dir, want := range cases {
		if got := ImageManifestID(filepath.Join(root, dir)); got != want {
			t.Errorf("ImageManifestID(%s) = %q, want %q", dir, got, want)
		}
	}
}
