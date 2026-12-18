package repack

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFingerprintChangesWithAutounattend(t *testing.T) {
	dir := t.TempDir()
	iso := filepath.Join(dir, "win.iso")
	if err := os.WriteFile(iso, []byte("iso"), 0o644); err != nil {
		t.Fatal(err)
	}
	a1 := filepath.Join(dir, "a1.xml")
	a2 := filepath.Join(dir, "a2.xml")
	_ = os.WriteFile(a1, []byte("<one/>"), 0o644)
	_ = os.WriteFile(a2, []byte("<two/>"), 0o644)
	fp1, err := Fingerprint(iso, a1, "", "")
	if err != nil {
		t.Fatal(err)
	}
	fp2, err := Fingerprint(iso, a2, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if fp1 == fp2 || len(fp1) != 16 {
		t.Fatalf("fp1=%s fp2=%s", fp1, fp2)
	}
}

func TestMinimalFingerprintLen(t *testing.T) {
	dir := t.TempDir()
	iso := filepath.Join(dir, "win.iso")
	_ = os.WriteFile(iso, []byte("iso"), 0o644)
	fp, err := MinimalFingerprint(iso, "", "")
	if err != nil || len(fp) != 16 {
		t.Fatalf("fp=%s err=%v", fp, err)
	}
}

func TestCachePath(t *testing.T) {
	p := CachePath("/cache", "abc123", false)
	want := "fenpod-" + strings.ToLower(VirtioWinArchDir()) + "-install-abc123.iso"
	if filepath.Base(p) != want {
		t.Fatalf("got %s want %s", filepath.Base(p), want)
	}
	att := CachePath("/cache", "abc123", true)
	if !strings.Contains(filepath.Base(att), "install-attended-") {
		t.Fatalf("attended=%s", att)
	}
}

func TestIsRepackedInstallISOPath(t *testing.T) {
	if !IsRepackedInstallISOPath("/x/fenpod-arm64-install-deadbeef.iso") {
		t.Fatal("expected repacked")
	}
	if IsRepackedInstallISOPath("/x/Win11_24H2_ARM64.iso") {
		t.Fatal("retail should not match")
	}
}

func TestXorrisoArgv(t *testing.T) {
	dir := t.TempDir()
	efi := filepath.Join(dir, "efi/microsoft/boot")
	_ = os.MkdirAll(efi, 0o755)
	_ = os.WriteFile(filepath.Join(efi, "efisys_noprompt.bin"), []byte("x"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "boot"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "boot/etfsboot.com"), []byte("x"), 0o644)

	old := LookPath
	LookPath = func(file string) (string, error) {
		if file == "xorriso" {
			return "/usr/bin/xorriso", nil
		}
		return "", os.ErrNotExist
	}
	defer func() { LookPath = old }()

	cmd, err := XorrisoArgv(dir, filepath.Join(dir, "out.iso"), "T")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(cmd, " ")
	if !strings.Contains(joined, "efi/microsoft/boot/efisys_noprompt.bin") {
		t.Fatalf("cmd=%v", cmd)
	}
	if !strings.Contains(joined, "-eltorito-alt-boot") {
		t.Fatalf("cmd=%v", cmd)
	}
}

func TestXorrisoArgvMissingNoprompt(t *testing.T) {
	dir := t.TempDir()
	old := LookPath
	LookPath = func(file string) (string, error) {
		return "/usr/bin/xorriso", nil
	}
	defer func() { LookPath = old }()
	if _, err := XorrisoArgv(dir, filepath.Join(dir, "out.iso"), "T"); err == nil {
		t.Fatal("expected error")
	}
}

func TestCopyDriverTree(t *testing.T) {
	dir := t.TempDir()
	arch := VirtioWinArchDir()
	infDir := filepath.Join(dir, "tree", "viostor", "w11", arch)
	_ = os.MkdirAll(infDir, 0o755)
	_ = os.WriteFile(filepath.Join(infDir, "viostor.inf"), []byte("x"), 0o644)
	root := filepath.Join(dir, "iso")
	_ = os.MkdirAll(root, 0o755)
	if err := CopyDriverTree(filepath.Join(dir, "tree"), root); err != nil {
		t.Fatal(err)
	}
	if !fileExists(filepath.Join(root, "viostor", "w11", arch, "viostor.inf")) {
		t.Fatal("missing viostor")
	}
}

func TestVerifyStagingRequiresPayloads(t *testing.T) {
	dir := t.TempDir()
	efi := filepath.Join(dir, "efi/microsoft/boot")
	_ = os.MkdirAll(efi, 0o755)
	_ = os.WriteFile(filepath.Join(efi, "efisys_noprompt.bin"), []byte("x"), 0o644)
	if err := VerifyRepackStagingTree(dir); err == nil || !strings.Contains(err.Error(), "Autounattend") {
		t.Fatalf("err=%v", err)
	}
	xml := `<?xml version="1.0"?><unattend xmlns="urn:schemas-microsoft-com:unattend"></unattend>`
	_ = os.WriteFile(filepath.Join(dir, AutounattendRoot), []byte(xml), 0o644)
	if err := VerifyRepackStagingTree(dir); err == nil || !strings.Contains(err.Error(), "viostor") {
		t.Fatalf("err=%v", err)
	}
	arch := VirtioWinArchDir()
	infDir := filepath.Join(dir, "viostor", "w11", arch)
	_ = os.MkdirAll(infDir, 0o755)
	_ = os.WriteFile(filepath.Join(infDir, "viostor.inf"), []byte("x"), 0o644)
	if err := VerifyRepackStagingTree(dir); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureNopromptClonesEfisys(t *testing.T) {
	dir := t.TempDir()
	efi := filepath.Join(dir, "efi/microsoft/boot")
	_ = os.MkdirAll(efi, 0o755)
	_ = os.WriteFile(filepath.Join(efi, "efisys.bin"), []byte("efi"), 0o644)
	if err := EnsureNopromptEFIBootImage(dir); err != nil {
		t.Fatal(err)
	}
	if !fileExists(filepath.Join(dir, EFINopromptRel)) {
		t.Fatal("noprompt missing")
	}
}

func TestPruneSuperseded(t *testing.T) {
	dir := t.TempDir()
	old := CachePath(dir, "aaaaaaaaaaaaaaaa", false)
	keep := CachePath(dir, "bbbbbbbbbbbbbbbb", false)
	_ = os.WriteFile(old, []byte("old"), 0o644)
	_ = os.WriteFile(MetaPath(old), []byte("{}"), 0o644)
	_ = os.WriteFile(keep, []byte("new"), 0o644)
	attended := CachePath(dir, "cccccccccccccccc", true)
	_ = os.WriteFile(attended, []byte("att"), 0o644)

	removed, err := PruneSuperseded(keep, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0] != old {
		t.Fatalf("removed=%v", removed)
	}
	if fileExists(old) || fileExists(MetaPath(old)) {
		t.Fatal("old should be gone")
	}
	if !fileExists(attended) {
		t.Fatal("attended must not be pruned with unattended keep")
	}
}

func TestBuildRepackedISOInvokesXorriso(t *testing.T) {
	dir := t.TempDir()
	efi := filepath.Join(dir, "efi/microsoft/boot")
	_ = os.MkdirAll(efi, 0o755)
	_ = os.WriteFile(filepath.Join(efi, "efisys_noprompt.bin"), []byte("x"), 0o644)
	out := filepath.Join(dir, "out.iso")

	oldLook := LookPath
	oldRun := RunCommand
	LookPath = func(file string) (string, error) {
		if file == "xorriso" {
			return "/usr/bin/xorriso", nil
		}
		return "", os.ErrNotExist
	}
	RunCommand = func(name string, args ...string) error {
		return os.WriteFile(out, make([]byte, 2*1024*1024), 0o644)
	}
	defer func() { LookPath = oldLook; RunCommand = oldRun }()

	if err := BuildRepackedISO(dir, out); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(out)
	if err != nil || st.Size() < MinRepackedISOBytes {
		t.Fatalf("out size=%v err=%v", st, err)
	}
}

func TestValidateAutounattendRejectsTokens(t *testing.T) {
	err := ValidateAutounattendXML(`<unattend>@@FENPOD_USER@@</unattend>`, "t.xml")
	if err == nil {
		t.Fatal("expected token error")
	}
}
