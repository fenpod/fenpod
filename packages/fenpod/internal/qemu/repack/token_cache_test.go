package repack

import (
	"os"
	"path/filepath"
	"testing"
)

func stagingWithToken(t *testing.T, token string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "SetupComplete.cmd"), []byte("@echo off\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, AgentTokenFile), []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func isoInputs(t *testing.T) (iso, xml string) {
	t.Helper()
	dir := t.TempDir()
	iso = filepath.Join(dir, "win.iso")
	xml = filepath.Join(dir, "autounattend.xml")
	if err := os.WriteFile(iso, []byte("iso"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(xml, []byte("<unattend/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	return iso, xml
}

func TestFingerprintIgnoresAgentToken(t *testing.T) {
	iso, xml := isoInputs(t)
	a, err := Fingerprint(iso, xml, "", stagingWithToken(t, "token-one"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Fingerprint(iso, xml, "", stagingWithToken(t, "token-two"))
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("a new random token must not change the install ISO key: %s vs %s", a, b)
	}
	other := stagingWithToken(t, "token-one")
	if err := os.WriteFile(filepath.Join(other, "SetupComplete.cmd"), []byte("@echo changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Fingerprint(iso, xml, "", other)
	if err != nil {
		t.Fatal(err)
	}
	if c == a {
		t.Fatal("a changed provisioning script must change the key")
	}
}

func cachedISO(t *testing.T, meta Metadata) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fenpod-amd64-install-abc.iso")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	// Sparse file: big enough to pass the size check without writing data.
	if err := f.Truncate(MinRepackedISOBytes + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := writeMetadata(path, meta); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReusableCachedISOCarriesItsToken(t *testing.T) {
	stored := Metadata{Fingerprint: "abc", SourceISO: "/iso/win.iso", NopromptEFI: EFINopromptRel,
		ProvisioningEmbedded: true, AgentToken: "token-of-the-iso"}
	path := cachedISO(t, stored)
	expected := stored
	expected.AgentToken = "" // the caller does not know the ISO's token
	got, ok := reusableCachedISO(path, expected, Options{ProvisioningStaging: stagingWithToken(t, "new-random-token")})
	if !ok || got.AgentToken != "token-of-the-iso" {
		t.Fatalf("want reuse with the ISO's token, got ok=%v meta=%+v", ok, got)
	}
	if st, err := os.Stat(MetaPath(path)); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("the sidecar holds a token and must be owner-only: %v %v", st.Mode().Perm(), err)
	}
}

func TestReusableCachedISORefusals(t *testing.T) {
	base := Metadata{Fingerprint: "abc", SourceISO: "/iso/win.iso", NopromptEFI: EFINopromptRel, ProvisioningEmbedded: true}
	staging := stagingWithToken(t, "vm-token")

	withToken := base
	withToken.AgentToken = "iso-token"
	path := cachedISO(t, withToken)
	if _, ok := reusableCachedISO(path, base, Options{ProvisioningStaging: staging, RequireAgentToken: "explicit-token"}); ok {
		t.Fatal("an explicit token that differs from the ISO's must force a rebuild")
	}
	if _, ok := reusableCachedISO(path, base, Options{ProvisioningStaging: staging, RequireAgentToken: "iso-token"}); !ok {
		t.Fatal("an explicit token equal to the ISO's allows reuse")
	}
	if _, ok := reusableCachedISO(path, base, Options{ProvisioningStaging: staging, Force: true}); ok {
		t.Fatal("force must rebuild")
	}
	changed := base
	changed.SourceISO = "/iso/other.iso"
	if _, ok := reusableCachedISO(path, changed, Options{ProvisioningStaging: staging}); ok {
		t.Fatal("different inputs must not reuse")
	}

	// A cache entry from before tokens were recorded: its token is unknown.
	legacy := cachedISO(t, base)
	if _, ok := reusableCachedISO(legacy, base, Options{ProvisioningStaging: staging}); ok {
		t.Fatal("an ISO with an unknown token must be rebuilt")
	}
	// Without provisioning there is no token to know.
	plain := Metadata{Fingerprint: "abc", SourceISO: "/iso/win.iso", NopromptEFI: EFINopromptRel}
	if _, ok := reusableCachedISO(cachedISO(t, plain), plain, Options{}); !ok {
		t.Fatal("an ISO without provisioning is reusable as before")
	}
}
