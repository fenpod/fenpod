package paths

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMkdirAllRepairsDanglingLink(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, root string) (dir, wantTarget string)
	}{
		{"link itself dangles", func(t *testing.T, root string) (string, string) {
			target := filepath.Join(root, "data", "windows-vm-cache")
			link := filepath.Join(root, "rt", "cache")
			mustLink(t, target, link)
			return link, target
		}},
		{"subfolder below a dangling link", func(t *testing.T, root string) (string, string) {
			target := filepath.Join(root, "data", "host-cache")
			link := filepath.Join(root, "rt", ".cache")
			mustLink(t, target, link)
			return filepath.Join(link, "fenpod", "catalogs"), filepath.Join(target, "fenpod", "catalogs")
		}},
		{"relative link target", func(t *testing.T, root string) (string, string) {
			link := filepath.Join(root, "rt", "iso-drop")
			mustLink(t, filepath.Join("..", "data", "iso-drop"), link)
			return link, filepath.Join(root, "data", "iso-drop")
		}},
		{"plain folder", func(t *testing.T, root string) (string, string) {
			d := filepath.Join(root, "a", "b")
			return d, d
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir, want := tc.setup(t, root)
			if err := MkdirAll(dir, 0o755); err != nil {
				t.Fatalf("MkdirAll: %v", err)
			}
			if fi, err := os.Stat(want); err != nil || !fi.IsDir() {
				t.Fatalf("%s not a folder: %v", want, err)
			}
			if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
				t.Fatalf("%s not usable: %v", dir, err)
			}
		})
	}
}

func TestMkdirAllKeepsRealErrors(t *testing.T) {
	root := t.TempDir()
	f := filepath.Join(root, "file")
	if err := os.WriteFile(f, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := MkdirAll(filepath.Join(f, "sub"), 0o755); err == nil {
		t.Fatal("want an error below a regular file")
	}
}

func mustLink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}
