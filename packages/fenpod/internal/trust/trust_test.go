package trust

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestSignAndVerifyCatalog(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	keyID := "test-key-1"
	privB64 := base64.StdEncoding.EncodeToString(priv.Seed())
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	catalog := map[string]any{
		"version":        1,
		"windows_images": map[string]any{},
		"packages": map[string]any{
			"demo": map[string]any{"provider": "winget", "versions": map[string]any{}, "default_version": "latest"},
		},
	}
	raw, err := json.MarshalIndent(catalog, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	sidecar, err := SignCatalogBytesForTest(raw, keyID, privB64)
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore()
	store.Keys[keyID] = TrustedKey{ID: keyID, Algorithm: "ed25519", PublicKeyB64: pubB64}
	matched, err := VerifyCatalogBytes(raw, sidecar, store, true)
	if err != nil {
		t.Fatal(err)
	}
	if matched != keyID {
		t.Fatalf("matched %s", matched)
	}
}

func TestWrongKeyRejected(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	otherPub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"version": 1, "windows_images": map[string]any{}, "packages": map[string]any{}})
	sidecar, err := SignCatalogBytesForTest(raw, "test-key-1", base64.StdEncoding.EncodeToString(priv.Seed()))
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore()
	store.Keys["other"] = TrustedKey{
		ID: "other", Algorithm: "ed25519", PublicKeyB64: base64.StdEncoding.EncodeToString(otherPub),
	}
	if _, err := VerifyCatalogBytes(raw, sidecar, store, true); err == nil {
		t.Fatal("expected TrustError")
	}
}

func TestRequireSignatureWithoutSig(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{"version": 1, "windows_images": map[string]any{}, "packages": map[string]any{}})
	if _, err := VerifyCatalogBytes(raw, nil, NewStore(), true); err == nil {
		t.Fatal("expected error")
	}
}

func TestTrustedKeysRoundtrip(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	keyID := "test-key-1"
	path := filepath.Join(t.TempDir(), "trusted-keys.json")
	store := NewStore()
	store.Keys[keyID] = TrustedKey{
		ID: keyID, Algorithm: "ed25519", PublicKeyB64: base64.StdEncoding.EncodeToString(pub), Comment: "test",
	}
	if err := SaveKeys(path, store); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadKeysFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Keys[keyID].PublicKeyB64 != store.Keys[keyID].PublicKeyB64 {
		t.Fatalf("%+v", loaded.Keys[keyID])
	}
}

func TestManifestSHA256Stable(t *testing.T) {
	data := map[string]any{"version": 1, "packages": map[string]any{"a": 1}, "signatures": []any{map[string]any{"ignore": true}}}
	h1, err := ManifestSHA256Hex(data)
	if err != nil {
		t.Fatal(err)
	}
	data["signatures"] = []any{}
	h2, err := ManifestSHA256Hex(data)
	if err != nil {
		t.Fatal(err)
	}
	if h1 != h2 {
		t.Fatalf("%s != %s", h1, h2)
	}
}

func TestLoadMissingKeysFile(t *testing.T) {
	store, err := LoadKeysFromFile(filepath.Join(t.TempDir(), "nope.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(store.Keys) != 0 {
		t.Fatal(store.Keys)
	}
}

func TestBundledOfficialKey(t *testing.T) {
	store, err := BundledKeys()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Get("winbox-official-2026"); !ok {
		t.Fatalf("%v", store.Keys)
	}
}

func TestLoadTrustedKeysUserOverrides(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Setenv("FENPOD_CONFIG_DIR", dir)
	store := NewStore()
	store.Keys["winbox-official-2026"] = TrustedKey{
		ID: "winbox-official-2026", Algorithm: "ed25519", PublicKeyB64: base64.StdEncoding.EncodeToString(pub), Comment: "override",
	}
	if err := SaveKeys(UserKeysPath(), store); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadTrustedKeys()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Keys["winbox-official-2026"].Comment != "override" {
		t.Fatalf("%+v", loaded.Keys["winbox-official-2026"])
	}
}
