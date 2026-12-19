package catalog

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod/internal/trust"
)

const DefaultRemoteURL = "https://fenpod.com/fenpod-catalog.json"

// HTTPClient is injectable for tests.
var HTTPClient = http.DefaultClient

// FetchOptions controls remote catalog download + signature verification.
type FetchOptions struct {
	URL         string
	WriteLocal  bool
	HarnessRoot string
	CachePath   string
	Offline     bool // copy local → cache only
	RequireSig  bool // or FENPOD_REQUIRE_SIGNED_CATALOG
}

// FetchResult is the outcome of catalog fetch.
type FetchResult struct {
	OK             bool   `json:"ok"`
	Implementation string `json:"implementation"`
	URL            string `json:"url,omitempty"`
	CachePath      string `json:"cache_path,omitempty"`
	LocalPath      string `json:"local_path,omitempty"`
	Offline        bool   `json:"offline,omitempty"`
	SignatureKey   string `json:"signature_key,omitempty"`
	Message        string `json:"message,omitempty"`
}

func RemoteURL(override string) (string, error) {
	skip := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_SKIP_REMOTE_CATALOG")))
	if skip == "1" || skip == "true" || skip == "yes" {
		if strings.TrimSpace(override) == "" {
			return "", fmt.Errorf("remote catalog fetch disabled (FENPOD_SKIP_REMOTE_CATALOG); pass --url or --offline")
		}
	}
	if u := strings.TrimSpace(override); u != "" {
		return u, nil
	}
	if u := strings.TrimSpace(os.Getenv("FENPOD_CATALOG_URL")); u != "" {
		return u, nil
	}
	return DefaultRemoteURL, nil
}

func fetchBytes(url string) ([]byte, error) {
	client := HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; fenpod-catalog/1.0)")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s failed: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: HTTP %d", url, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if len(raw) < 32 {
		return nil, fmt.Errorf("response too small to be a catalog")
	}
	text := strings.TrimSpace(string(raw))
	if strings.HasPrefix(text, "<") {
		return nil, fmt.Errorf("response looks like HTML, not JSON")
	}
	return raw, nil
}

func loadSidecar(url string, catalogRaw []byte) (map[string]any, error) {
	// Prefer remote .sig sidecar; fall back to inline signatures.
	sigURL := url + ".sig"
	if raw, err := fetchBytes(sigURL); err == nil {
		var sidecar map[string]any
		if err := json.Unmarshal(raw, &sidecar); err != nil {
			return nil, fmt.Errorf("invalid signature sidecar JSON: %w", err)
		}
		return sidecar, nil
	}
	var doc map[string]any
	if err := json.Unmarshal(catalogRaw, &doc); err != nil {
		return nil, nil
	}
	inline, ok, err := trust.SidecarFromInline(doc)
	if err != nil {
		return nil, err
	}
	if ok {
		return inline, nil
	}
	return nil, nil
}

// Fetch downloads (or offline-copies) the published catalog, validates, and verifies signatures when present.
func Fetch(opts FetchOptions) (FetchResult, error) {
	res := FetchResult{Implementation: "go", Offline: opts.Offline}
	root := opts.HarnessRoot
	if root == "" {
		r, err := paths.ResolveHarnessRoot("")
		if err != nil {
			return res, err
		}
		root = r
	}
	cache := opts.CachePath
	if cache == "" {
		cache = paths.RemoteCatalogCachePath(root)
	}
	local := paths.CatalogLocalPath(root)

	if opts.Offline {
		raw, err := os.ReadFile(local)
		if err != nil {
			return res, fmt.Errorf("offline catalog fetch: %w", err)
		}
		var data any
		if err := json.Unmarshal(raw, &data); err != nil {
			return res, err
		}
		if _, err := ValidatePayload(data); err != nil {
			return res, err
		}
		if err := paths.MkdirAll(filepath.Dir(cache), 0o755); err != nil {
			return res, err
		}
		if err := os.WriteFile(cache, raw, 0o644); err != nil {
			return res, err
		}
		res.OK = true
		res.CachePath = cache
		res.LocalPath = local
		res.Message = "copied local catalog to cache (--offline)"
		return res, nil
	}

	url, err := RemoteURL(opts.URL)
	if err != nil {
		return res, err
	}
	res.URL = url
	raw, err := fetchBytes(url)
	if err != nil {
		return res, err
	}
	var data any
	if err := json.Unmarshal(raw, &data); err != nil {
		return res, fmt.Errorf("invalid JSON: %w", err)
	}
	if _, err := ValidatePayload(data); err != nil {
		return res, err
	}

	sidecar, err := loadSidecar(url, raw)
	if err != nil {
		return res, err
	}
	store, err := trust.LoadTrustedKeys()
	if err != nil {
		return res, fmt.Errorf("trusted keys: %w", err)
	}
	// Fenpod's own published catalog must be signed; one from another address
	// may be unsigned unless the caller or the environment requires a signature.
	keyID, err := trust.VerifyCatalogBytes(raw, sidecar, store, opts.RequireSig || url == DefaultRemoteURL)
	if err != nil {
		return res, fmt.Errorf("catalog signature: %w", err)
	}
	res.SignatureKey = keyID

	pretty, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		pretty = raw
	} else {
		pretty = append(pretty, '\n')
	}
	if err := paths.MkdirAll(filepath.Dir(cache), 0o755); err != nil {
		return res, err
	}
	if err := os.WriteFile(cache, pretty, 0o644); err != nil {
		return res, err
	}
	res.CachePath = cache
	if opts.WriteLocal {
		if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
			return res, err
		}
		if err := os.WriteFile(local, pretty, 0o644); err != nil {
			return res, err
		}
		res.LocalPath = local
	}
	res.OK = true
	res.Message = "fetched remote catalog"
	if keyID != "" {
		res.Message += " (signed by " + keyID + ")"
	}
	return res, nil
}
