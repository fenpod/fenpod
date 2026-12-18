package trust

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var hex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

type Error struct {
	Msg string
}

func (e *Error) Error() string { return e.Msg }

func failf(format string, args ...any) error {
	return &Error{Msg: fmt.Sprintf(format, args...)}
}

type TrustedKey struct {
	ID           string
	Algorithm    string
	PublicKeyB64 string
	Comment      string
	Revoked      bool
}

func (k TrustedKey) Validate() error {
	if strings.TrimSpace(k.ID) == "" {
		return failf("trusted key missing id")
	}
	if strings.ToLower(k.Algorithm) != "ed25519" {
		return failf("unsupported key algorithm: %q", k.Algorithm)
	}
	raw, err := base64.StdEncoding.DecodeString(k.PublicKeyB64)
	if err != nil {
		return failf("invalid public_key for %q", k.ID)
	}
	if len(raw) != ed25519.PublicKeySize {
		return failf("ed25519 public key must be 32 bytes, got %d", len(raw))
	}
	return nil
}

type Store struct {
	Keys map[string]TrustedKey
}

func NewStore() Store {
	return Store{Keys: map[string]TrustedKey{}}
}

func (s Store) Get(id string) (TrustedKey, bool) {
	k, ok := s.Keys[id]
	if !ok || k.Revoked {
		return TrustedKey{}, false
	}
	return k, true
}

func StripSignatureFields(data map[string]any) map[string]any {
	out := make(map[string]any, len(data))
	for k, v := range data {
		if k == "signatures" {
			continue
		}
		out[k] = v
	}
	return out
}

func CanonicalManifestBytes(data map[string]any) ([]byte, error) {
	body := StripSignatureFields(data)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(body); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func ManifestSHA256Hex(data map[string]any) (string, error) {
	raw, err := CanonicalManifestBytes(data)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func ManifestSHA256HexFromBytes(raw []byte) (string, error) {
	var data any
	if err := json.Unmarshal(raw, &data); err != nil {
		return "", failf("catalog is not valid JSON: %v", err)
	}
	m, ok := data.(map[string]any)
	if !ok {
		return "", failf("catalog root must be a JSON object")
	}
	return ManifestSHA256Hex(m)
}

func ValidateSidecar(data map[string]any) error {
	if catalogVersion(data["version"]) != 1 {
		return failf("signature sidecar version must be 1")
	}
	digest := strings.ToLower(strings.TrimSpace(strOf(data["manifest_sha256"])))
	if !hex64.MatchString(digest) {
		return failf("manifest_sha256 must be 64 hex characters")
	}
	sigs, ok := data["signatures"].([]any)
	if !ok || len(sigs) == 0 {
		return failf("signatures must be a non-empty array")
	}
	for _, entry := range sigs {
		m, ok := entry.(map[string]any)
		if !ok {
			return failf("each signature entry must be an object")
		}
		if strings.ToLower(strings.TrimSpace(strOf(m["algorithm"]))) != "ed25519" {
			return failf("only ed25519 signatures are supported")
		}
		keyID := strings.TrimSpace(strOf(m["key_id"]))
		if keyID == "" {
			return failf("signature missing key_id")
		}
		value := strings.TrimSpace(strOf(m["value"]))
		if value == "" {
			return failf("signature %q missing value", keyID)
		}
		if _, err := base64.StdEncoding.DecodeString(value); err != nil {
			return failf("signature %q value is not valid base64", keyID)
		}
	}
	return nil
}

func SidecarFromInline(data map[string]any) (map[string]any, bool, error) {
	block, ok := data["signatures"]
	if !ok || block == nil {
		return nil, false, nil
	}
	list, ok := block.([]any)
	if !ok {
		return nil, false, failf("catalog signatures must be an array")
	}
	var sigs []any
	for _, x := range list {
		if m, ok := x.(map[string]any); ok {
			sigs = append(sigs, m)
		}
	}
	if len(sigs) == 0 {
		return nil, false, nil
	}
	digest, err := ManifestSHA256Hex(data)
	if err != nil {
		return nil, false, err
	}
	return map[string]any{
		"version":         1,
		"manifest_sha256": digest,
		"signatures":      sigs,
	}, true, nil
}

func RequireSignedCatalog() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_REQUIRE_SIGNED_CATALOG")))
	return v == "1" || v == "true" || v == "yes"
}

func VerifyCatalogBytes(raw []byte, sidecar map[string]any, store Store, requireSignature bool, allowedKeyIDs ...string) (string, error) {
	require := requireSignature || RequireSignedCatalog()
	if sidecar == nil {
		var doc any
		if err := json.Unmarshal(raw, &doc); err != nil {
			return "", failf("catalog is not valid JSON: %v", err)
		}
		if m, ok := doc.(map[string]any); ok {
			inline, ok, err := SidecarFromInline(m)
			if err != nil {
				return "", err
			}
			if ok {
				sidecar = inline
			}
		}
	}
	if sidecar == nil {
		if require {
			return "", failf("signed catalog required (source require_signature, FENPOD_REQUIRE_SIGNED_CATALOG, or missing .sig sidecar)")
		}
		return "", nil
	}
	return VerifySidecar(raw, sidecar, store, allowedKeyIDs)
}

func VerifySidecar(raw []byte, sidecar map[string]any, store Store, allowed []string) (string, error) {
	if err := ValidateSidecar(sidecar); err != nil {
		return "", err
	}
	expected := strings.ToLower(strings.TrimSpace(strOf(sidecar["manifest_sha256"])))
	actual, err := ManifestSHA256HexFromBytes(raw)
	if err != nil {
		return "", err
	}
	if expected != actual {
		return "", failf("manifest_sha256 mismatch (sidecar %s, catalog %s)", expected, actual)
	}
	allowedSet := map[string]struct{}{}
	for _, id := range allowed {
		allowedSet[strings.TrimSpace(id)] = struct{}{}
	}
	var last error
	sigs, _ := sidecar["signatures"].([]any)
	for _, entry := range sigs {
		m, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		keyID := strings.TrimSpace(strOf(m["key_id"]))
		if len(allowedSet) > 0 {
			if _, ok := allowedSet[keyID]; !ok {
				continue
			}
		}
		trusted, ok := store.Get(keyID)
		if !ok {
			last = failf("unknown or revoked trusted key: %q", keyID)
			continue
		}
		if err := verifyEd25519(expected, strings.TrimSpace(strOf(m["value"])), trusted.PublicKeyB64); err != nil {
			last = err
			continue
		}
		return keyID, nil
	}
	if last != nil {
		return "", last
	}
	return "", failf("no acceptable signature found")
}

func verifyEd25519(digestHex, signatureB64, publicKeyB64 string) error {
	pubRaw, err := base64.StdEncoding.DecodeString(publicKeyB64)
	if err != nil {
		return failf("invalid signature material: %v", err)
	}
	sigRaw, err := base64.StdEncoding.DecodeString(signatureB64)
	if err != nil {
		return failf("invalid signature material: %v", err)
	}
	digestRaw, err := hex.DecodeString(digestHex)
	if err != nil {
		return failf("invalid signature material: %v", err)
	}
	if len(digestRaw) != 32 {
		return failf("manifest digest must be 32 bytes")
	}
	if !ed25519.Verify(ed25519.PublicKey(pubRaw), digestRaw, sigRaw) {
		return failf("Ed25519 signature verification failed")
	}
	return nil
}

func SignCatalogBytesForTest(raw []byte, keyID, privateKeyB64 string) (map[string]any, error) {
	digestHex, err := ManifestSHA256HexFromBytes(raw)
	if err != nil {
		return nil, err
	}
	digestRaw, err := hex.DecodeString(digestHex)
	if err != nil {
		return nil, err
	}
	seed, err := base64.StdEncoding.DecodeString(privateKeyB64)
	if err != nil {
		return nil, err
	}
	priv := ed25519.NewKeyFromSeed(seed)
	sig := ed25519.Sign(priv, digestRaw)
	return map[string]any{
		"version":         1,
		"manifest_sha256": digestHex,
		"signatures": []any{
			map[string]any{
				"key_id":    keyID,
				"algorithm": "ed25519",
				"value":     base64.StdEncoding.EncodeToString(sig),
			},
		},
	}, nil
}

func LoadKeysFromBytes(raw []byte) (Store, error) {
	store := NewStore()
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return store, failf("invalid trusted-keys JSON: %v", err)
	}
	rows, ok := data["keys"].([]any)
	if !ok {
		if data["keys"] == nil {
			return store, nil
		}
		return store, failf("trusted-keys.keys must be an array")
	}
	for _, item := range rows {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		key := TrustedKey{
			ID:           strings.TrimSpace(strOf(m["id"])),
			Algorithm:    strings.ToLower(strings.TrimSpace(strOf(m["algorithm"]))),
			PublicKeyB64: strings.TrimSpace(strOf(m["public_key"])),
			Comment:      strOf(m["comment"]),
			Revoked:      m["revoked"] == true,
		}
		if key.Algorithm == "" {
			key.Algorithm = "ed25519"
		}
		if err := key.Validate(); err != nil {
			return store, err
		}
		store.Keys[key.ID] = key
	}
	return store, nil
}

func LoadKeysFromFile(path string) (Store, error) {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return NewStore(), nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return NewStore(), err
	}
	store, err := LoadKeysFromBytes(raw)
	if err != nil {
		return store, failf("invalid trusted-keys file %s: %v", path, err)
	}
	return store, nil
}

func SaveKeys(path string, store Store) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	ids := make([]string, 0, len(store.Keys))
	for id := range store.Keys {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	keys := make([]any, 0, len(ids))
	for _, id := range ids {
		k := store.Keys[id]
		row := map[string]any{
			"id":         k.ID,
			"algorithm":  k.Algorithm,
			"public_key": k.PublicKeyB64,
		}
		if k.Comment != "" {
			row["comment"] = k.Comment
		}
		if k.Revoked {
			row["revoked"] = true
		}
		keys = append(keys, row)
	}
	payload := map[string]any{"version": 1, "keys": keys}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

func strOf(v any) string {
	s, _ := v.(string)
	return s
}

func catalogVersion(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}
