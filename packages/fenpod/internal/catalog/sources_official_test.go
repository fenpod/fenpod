package catalog

import "testing"

func TestOfficialSourceRequiresASignature(t *testing.T) {
	src := DefaultOfficialSource()
	if !src.RequireSignature {
		t.Fatal("the official catalog decides what runs in the VM: it must only be used when signed")
	}
	if src.URL != DefaultRemoteURL {
		t.Fatalf("official source URL %q", src.URL)
	}
}
