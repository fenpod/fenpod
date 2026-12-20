package repack

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const netkvmInf = "[Version]\r\nCatalogFile = netkvm.cat ; signed\r\n" +
	"[SourceDisksFiles]\r\nnetkvm.sys  = 1,,\r\nnetkvmp.exe = 1,,\r\n[Strings]\r\nx = \"y\"\r\n"

// writeNetKVM writes a NetKVM folder with a real file list, leaving out skip.
func writeNetKVM(t *testing.T, root string, skip ...string) {
	t.Helper()
	dir := filepath.Join(root, "NetKVM", "w11", VirtioWinArchDir())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"netkvm.inf": netkvmInf, "netkvm.cat": "c", "NETKVM.SYS": "s", "netkvmp.exe": "e",
	} {
		if slices.Contains(skip, name) {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// stubTools makes only the named tools available and runs them through run.
func stubTools(t *testing.T, run func(name string, args []string) error, tools ...string) {
	t.Helper()
	oldLook, oldRun := LookPath, RunCommand
	t.Cleanup(func() { LookPath, RunCommand = oldLook, oldRun })
	LookPath = func(file string) (string, error) {
		if slices.Contains(tools, file) {
			return file, nil
		}
		return "", os.ErrNotExist
	}
	RunCommand = func(name string, args ...string) error { return run(name, args) }
}

func fakeISO(t *testing.T, dir string) string {
	t.Helper()
	iso := filepath.Join(dir, "virtio-win.iso")
	if err := os.WriteFile(iso, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return iso
}

func TestInfFiles(t *testing.T) {
	want := []string{"netkvm.cat", "netkvm.sys", "netkvmp.exe"}
	if got := infFiles([]byte(netkvmInf)); !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
	utf16 := []byte{0xff, 0xfe}
	for _, b := range []byte(netkvmInf) {
		utf16 = append(utf16, b, 0)
	}
	// The byte order mark hides only the first section header.
	if got := infFiles(utf16); !slices.Contains(got, "netkvm.sys") {
		t.Fatalf("UTF-16: got %v", got)
	}
}

func TestIncompleteDriverTreeIsExtractedAgain(t *testing.T) {
	dir := t.TempDir()
	tree := filepath.Join(dir, "tree")
	writeDrivers(t, tree)
	writeNetKVM(t, tree, "NETKVM.SYS", "netkvmp.exe")
	if driverTreeReady(tree) {
		t.Fatal("a network driver without its .sys file must not count as ready")
	}
	stubTools(t, func(_ string, args []string) error {
		// Whole folders, so that hard links into the Server folders resolve.
		if !slices.Equal(args[4:], []string{"viostor", "NetKVM"}) {
			t.Errorf("bsdtar extracts %v", args[4:])
		}
		writeDrivers(t, args[3])
		writeNetKVM(t, args[3])
		return nil
	}, "bsdtar")
	if _, err := EnsureDriverTreeFromVirtioISO(fakeISO(t, dir), tree); err != nil {
		t.Fatal(err)
	}
	if missing := missingDriverFiles(tree); len(missing) > 0 {
		t.Fatalf("still missing %v", missing)
	}
}

func TestFailedExtractionLeavesNothingAndTriesTheNextTool(t *testing.T) {
	dir := t.TempDir()
	iso, tree := fakeISO(t, dir), filepath.Join(dir, "tree")
	partial := func(args []string) error {
		writeDrivers(t, args[3])
		return errors.New("Hard-link target does not exist")
	}
	stubTools(t, func(_ string, args []string) error { return partial(args) }, "bsdtar")
	if _, err := EnsureDriverTreeFromVirtioISO(iso, tree); err == nil || !strings.Contains(err.Error(), "Hard-link") {
		t.Fatalf("err=%v", err)
	}
	if driverTreeReady(tree) {
		t.Fatal("a failed extraction must not leave drivers behind")
	}
	stubTools(t, func(name string, args []string) error {
		if name == "bsdtar" {
			return partial(args)
		}
		root := filepath.Dir(filepath.Dir(filepath.Dir(args[len(args)-1])))
		writeDrivers(t, root)
		writeNetKVM(t, root)
		return nil
	}, "bsdtar", "xorriso")
	if _, err := EnsureDriverTreeFromVirtioISO(iso, tree); err != nil {
		t.Fatal(err)
	}
	left, _ := filepath.Glob(filepath.Join(dir, "fenpod-drivers-*"))
	if len(left) > 0 {
		t.Fatalf("work folders left: %v", left)
	}
}

func TestCopyDriverTreeRefusesAnIncompleteDriver(t *testing.T) {
	tree := t.TempDir()
	writeDrivers(t, tree)
	writeNetKVM(t, tree, "NETKVM.SYS")
	if err := CopyDriverTree(tree, t.TempDir()); err == nil || !strings.Contains(err.Error(), "netkvm.sys") {
		t.Fatalf("err=%v", err)
	}
}

func TestFingerprintCoversEveryDriverFile(t *testing.T) {
	dir := t.TempDir()
	iso, tree := fakeISO(t, dir), filepath.Join(dir, "tree")
	writeDrivers(t, tree)
	writeNetKVM(t, tree, "NETKVM.SYS")
	before, err := Fingerprint(iso, iso, tree, "")
	if err != nil {
		t.Fatal(err)
	}
	writeNetKVM(t, tree)
	after, err := Fingerprint(iso, iso, tree, "")
	if err != nil || before == after {
		t.Fatalf("an ISO built without netkvm.sys would be reused: %s %s err=%v", before, after, err)
	}
}
