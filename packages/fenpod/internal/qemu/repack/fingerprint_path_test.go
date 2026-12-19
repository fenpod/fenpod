package repack

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// An ISO reached through a versioned runtime folder that links into a shared
// data folder must keep its fingerprint across upgrades (new runtime folder).
func TestFingerprintStableAcrossRuntimeSymlinks(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data", "iso-drop")
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	iso := filepath.Join(data, "win.iso")
	other := filepath.Join(data, "other.iso")
	mt := time.Unix(1700000000, 0)
	for _, p := range []string{iso, other} {
		if err := os.WriteFile(p, []byte("same-size"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	xml := filepath.Join(root, "a.xml")
	if err := os.WriteFile(xml, []byte("<x/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	var viaVersion []string
	for _, v := range []string{"0.1.2", "0.1.3"} {
		rt := filepath.Join(root, "runtime", v)
		if err := os.MkdirAll(rt, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(data, filepath.Join(rt, "iso-drop")); err != nil {
			t.Fatal(err)
		}
		viaVersion = append(viaVersion, filepath.Join(rt, "iso-drop", "win.iso"))
	}
	fp := func(p string) string {
		t.Helper()
		f, err := Fingerprint(p, xml, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	mfp := func(p string) string {
		t.Helper()
		f, err := MinimalFingerprint(p, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	if fp(viaVersion[0]) != fp(viaVersion[1]) || fp(viaVersion[0]) != fp(iso) {
		t.Fatal("fingerprint changed with the runtime folder")
	}
	if mfp(viaVersion[0]) != mfp(viaVersion[1]) {
		t.Fatal("minimal fingerprint changed with the runtime folder")
	}
	if fp(iso) == fp(other) || mfp(iso) == mfp(other) {
		t.Fatal("two different ISOs with the same size and mtime must not collide")
	}
}
