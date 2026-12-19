package paths

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsVMRelpath(t *testing.T) {
	want := filepath.Join("packages", "windows-vm")
	if WindowsVMRelpath() != want {
		t.Fatalf("got %q", WindowsVMRelpath())
	}
}

func TestExtractInstallShieldRelpath(t *testing.T) {
	want := filepath.Join("packages", "windows-vm", "contrib", "extract-installshield")
	if ExtractInstallShieldRelpath() != want {
		t.Fatalf("got %q", ExtractInstallShieldRelpath())
	}
}

func TestGuestHTTPPath(t *testing.T) {
	t.Setenv("FENPOD_GUEST_REPO_ROOT", "")
	t.Setenv("FENPOD_REPO_ROOT", "")
	t.Setenv("FENPOD_QEMU_GUEST_REPO_ROOT", "")
	got := GuestHTTPPath(filepath.Join("windows-vm", "scripts", "x.ps1"))
	if !strings.HasSuffix(got, "/windows-vm/scripts/x.ps1") {
		t.Fatalf("got %q", got)
	}
	if !strings.HasPrefix(got, "http://") {
		t.Fatalf("expected http URL %q", got)
	}
}

func TestProjectStatePathFrom(t *testing.T) {
	repo := filepath.FromSlash("/r")
	got := ProjectStatePathFrom(repo, "sumex-tardoc-reference", "")
	want := filepath.Join(repo, "projects", "sumex-tardoc-reference", "state", "target.yaml")
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestDemoMinimalWindowsStatePathFrom(t *testing.T) {
	repo := filepath.FromSlash("/r")
	got := DemoMinimalWindowsStatePathFrom(repo)
	if filepath.Base(got) != DemoMinimalStateFilename {
		t.Fatalf("name %q", got)
	}
}

func TestGuestRepoRelpathWinRejectsAbsolute(t *testing.T) {
	_, err := GuestRepoRelpathWin("/abs/x.ps1")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestHostCacheAndLastRun(t *testing.T) {
	t.Setenv("FENPOD_HOST_CACHE_ROOT", "")
	repo := filepath.FromSlash("/r")
	if FenpodHostCacheDirFrom(repo) != filepath.Join(repo, ".cache", "fenpod") {
		t.Fatalf("cache %q", FenpodHostCacheDirFrom(repo))
	}
	if LastRunJSONPathFrom(repo) != filepath.Join(repo, ".cache", "fenpod", "last-run.json") {
		t.Fatalf("last-run %q", LastRunJSONPathFrom(repo))
	}
}

func TestResolveHarnessRootFromNestedDir(t *testing.T) {
	t.Setenv("FENPOD_HARNESS_ROOT", "")
	t.Setenv("FENPOD_REPO_ROOT", "")
	t.Setenv("FENPOD_ROOT", "")
	harness := t.TempDir()
	vm := filepath.Join(harness, WindowsVMRelpath())
	if err := os.MkdirAll(vm, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vm, ImageManifestJSONName), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	ws := filepath.Join(harness, "projects", "demo")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := ResolveHarnessRoot(ws)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.Abs(harness)
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestAllocateProjectDirUnique(t *testing.T) {
	harness := t.TempDir()
	vm := filepath.Join(harness, WindowsVMRelpath())
	if err := os.MkdirAll(vm, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vm, ImageManifestJSONName), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := AllocateProjectDir(harness, "my-app")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(first, 0o755); err != nil {
		t.Fatal(err)
	}
	second, err := AllocateProjectDir(harness, "my-app")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(second) != "my-app-2" {
		t.Fatalf("second=%q", second)
	}
}

func TestHarnessRootFromVMDir(t *testing.T) {
	harness := t.TempDir()
	vm := filepath.Join(harness, WindowsVMRelpath())
	if err := os.MkdirAll(vm, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vm, ImageManifestJSONName), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := HarnessRootFromVMDir(vm)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.Abs(harness)
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func writeRuntimeMarker(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, "packages", "windows-vm")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ImageManifestJSONName), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolveHarnessRootFallsBackToInstalledRuntime(t *testing.T) {
	for _, k := range []string{"FENPOD_HARNESS_ROOT", "FENPOD_REPO_ROOT", "FENPOD_ROOT"} {
		t.Setenv(k, "")
	}
	home := t.TempDir()
	t.Setenv("FENPOD_HOME", home)
	empty := t.TempDir()

	if _, err := ResolveHarnessRoot(empty); err == nil {
		t.Fatal("expected error without runtime")
	}

	ver := filepath.Join(home, "runtime", "0.1.0")
	writeRuntimeMarker(t, ver)
	if err := os.Symlink(ver, filepath.Join(home, "runtime", "current")); err != nil {
		t.Fatal(err)
	}
	got, err := ResolveHarnessRoot(empty)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(ver)
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}

	// A checkout near start still wins over the installed runtime.
	checkout := t.TempDir()
	writeRuntimeMarker(t, checkout)
	got, err = ResolveHarnessRoot(filepath.Join(checkout))
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := filepath.Abs(checkout); got != want {
		t.Fatalf("checkout: got %q want %q", got, want)
	}

	// Env still wins over everything.
	envRoot := t.TempDir()
	writeRuntimeMarker(t, envRoot)
	t.Setenv("FENPOD_HARNESS_ROOT", envRoot)
	got, _ = ResolveHarnessRoot(checkout)
	if want, _ := filepath.Abs(envRoot); got != want {
		t.Fatalf("env: got %q want %q", got, want)
	}
}

func TestResolveHarnessRootUsesTheRuntimeInstalledBesideTheBinary(t *testing.T) {
	for _, k := range []string{"FENPOD_HARNESS_ROOT", "FENPOD_REPO_ROOT", "FENPOD_ROOT"} {
		t.Setenv(k, "")
	}
	home := t.TempDir()
	t.Setenv("FENPOD_HOME", home)
	empty := t.TempDir()

	// A package layout: <prefix>/bin/fenpod and <prefix>/share/fenpod/runtime, with
	// the binary reached through a link, as from a package manager's bin folder.
	prefix := t.TempDir()
	realBin := filepath.Join(prefix, "bin", "fenpod")
	if err := os.MkdirAll(filepath.Dir(realBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(realBin, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "fenpod")
	if err := os.Symlink(realBin, link); err != nil {
		t.Skipf("symlinks not available: %v", err)
	}
	old := executablePath
	executablePath = func() (string, error) { return link, nil }
	t.Cleanup(func() { executablePath = old })

	if got := RuntimeBesideBinary(); got != "" {
		t.Fatalf("no runtime installed yet, got %q", got)
	}
	packaged := filepath.Join(prefix, "share", "fenpod", "runtime")
	writeRuntimeMarker(t, packaged)
	want, _ := filepath.EvalSymlinks(packaged)

	got, err := ResolveHarnessRoot(empty)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}

	// It wins over a runtime under $FENPOD_HOME, which may be of another version...
	ver := filepath.Join(home, "runtime", "0.0.9")
	writeRuntimeMarker(t, ver)
	if err := os.Symlink(ver, filepath.Join(home, "runtime", "current")); err != nil {
		t.Fatal(err)
	}
	if got, _ = ResolveHarnessRoot(empty); got != want {
		t.Fatalf("with an installed runtime too: got %q want %q", got, want)
	}

	// ...and loses to a checkout and to the explicit setting.
	checkout := t.TempDir()
	writeRuntimeMarker(t, checkout)
	wantCheckout, _ := filepath.Abs(checkout)
	if got, _ = ResolveHarnessRoot(checkout); got != wantCheckout {
		t.Fatalf("checkout: got %q want %q", got, wantCheckout)
	}
	explicit := t.TempDir()
	writeRuntimeMarker(t, explicit)
	t.Setenv("FENPOD_HARNESS_ROOT", explicit)
	wantExplicit, _ := filepath.Abs(explicit)
	if got, _ = ResolveHarnessRoot(empty); got != wantExplicit {
		t.Fatalf("explicit: got %q want %q", got, wantExplicit)
	}
}
