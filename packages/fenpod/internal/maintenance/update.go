package maintenance

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod/internal/trust"
)

const (
	DefaultCatalogURL       = "https://fenpod.com/fenpod-catalog.json"
	DefaultImageManifestURL = "https://fenpod.com/image-manifest.json"
)

// HTTPClient is injectable for tests.
var HTTPClient = http.DefaultClient

type UpdateOptions struct {
	CatalogOnly bool
	ImagesOnly  bool
	WriteLocal  bool
	CatalogURL  string
	ManifestURL string
	HarnessRoot string
	CacheDir    string
}

type UpdateResult struct {
	OK                bool   `json:"ok"`
	Implementation    string `json:"implementation"`
	CatalogPath       string `json:"catalog_path,omitempty"`
	ImageManifestPath string `json:"image_manifest_path,omitempty"`
	// Key id that signed each file ("" when a file from a custom address is unsigned).
	CatalogSignedBy       string   `json:"catalog_signed_by,omitempty"`
	ImageManifestSignedBy string   `json:"image_manifest_signed_by,omitempty"`
	Errors                []string `json:"errors,omitempty"`
	Message               string   `json:"message,omitempty"`
}

func catalogURL(opts UpdateOptions) string {
	if opts.CatalogURL != "" {
		return opts.CatalogURL
	}
	if u := strings.TrimSpace(os.Getenv("FENPOD_CATALOG_URL")); u != "" {
		return u
	}
	return DefaultCatalogURL
}

func manifestURL(opts UpdateOptions) string {
	if opts.ManifestURL != "" {
		return opts.ManifestURL
	}
	if u := strings.TrimSpace(os.Getenv("FENPOD_IMAGE_MANIFEST_URL")); u != "" {
		return u
	}
	return DefaultImageManifestURL
}

// maxManifestBytes bounds a downloaded manifest (the catalog is about 40 KB).
const maxManifestBytes = 32 << 20

func fetchBytes(url string) ([]byte, error) {
	client := HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; fenpod-update/1.0)")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d fetching %s", resp.StatusCode, url)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxManifestBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxManifestBytes {
		return nil, fmt.Errorf("%s is larger than %d MB", url, maxManifestBytes>>20)
	}
	return raw, nil
}

// fetchVerified downloads a published manifest and puts it at dest only after it
// passed every check: it is JSON of the expected shape, and its signature
// (<url>.sig, or inline) is by a trusted key and matches the content.
//
// These files decide what gets downloaded and run inside the VM, so nothing
// unchecked is ever written. Fenpod's own published files must be signed; a file
// from another address (--catalog-url, FENPOD_CATALOG_URL) may be unsigned unless
// FENPOD_REQUIRE_SIGNED_CATALOG is set, but a signature that is there must verify.
func fetchVerified(url, dest string, requireSignature bool, validate func(doc any) error) (signedBy string, err error) {
	raw, err := fetchBytes(url)
	if err != nil {
		return "", err
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "", fmt.Errorf("%s is not valid JSON: %w", url, err)
	}
	if validate != nil {
		if err := validate(doc); err != nil {
			return "", err
		}
	}
	var sidecar map[string]any
	if sigRaw, sigErr := fetchBytes(url + ".sig"); sigErr == nil {
		if err := json.Unmarshal(sigRaw, &sidecar); err != nil {
			return "", fmt.Errorf("signature file %s.sig is not valid JSON: %w", url, err)
		}
	}
	store, err := trust.LoadTrustedKeys()
	if err != nil {
		return "", fmt.Errorf("trusted keys: %w", err)
	}
	signedBy, err = trust.VerifyCatalogBytes(raw, sidecar, store, requireSignature)
	if err != nil {
		return "", fmt.Errorf("signature check failed, nothing was changed: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	tmp := dest + ".partial"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return signedBy, nil
}

func validateCatalogDoc(doc any) error {
	_, err := catalog.ValidatePayload(doc)
	return err
}

func validateImageManifestDoc(doc any) error {
	m, ok := doc.(map[string]any)
	if !ok {
		return fmt.Errorf("image manifest must be a JSON object")
	}
	if _, ok := m["images"].([]any); !ok {
		return fmt.Errorf("image manifest has no \"images\" list")
	}
	return nil
}

func copyToLocal(src, local string) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		return err
	}
	return os.WriteFile(local, raw, 0o644)
}

// UpdateManifests downloads the published catalog and/or image manifest into the
// host cache, after checking their signatures (see fetchVerified).
func UpdateManifests(opts UpdateOptions) UpdateResult {
	res := UpdateResult{Implementation: "go"}
	if opts.CatalogOnly && opts.ImagesOnly {
		res.Errors = append(res.Errors, "use at most one of --catalog-only and --images-only")
		return res
	}
	root := opts.HarnessRoot
	if root == "" {
		if r, err := paths.ResolveHarnessRoot(""); err == nil {
			root = r
		}
	}
	cache := opts.CacheDir
	if cache == "" {
		if root != "" {
			cache = paths.FenpodHostCacheDirFrom(root)
		} else if home, err := os.UserHomeDir(); err == nil {
			cache = filepath.Join(home, ".fenpod", "cache")
		} else {
			res.Errors = append(res.Errors, "cannot resolve cache dir")
			return res
		}
	}

	ok := true
	var unsigned []string
	update := func(label, url, officialURL, name string, validate func(any) error) (path, signedBy string) {
		dest := filepath.Join(cache, name)
		signedBy, err := fetchVerified(url, dest, url == officialURL, validate)
		if err != nil {
			ok = false
			res.Errors = append(res.Errors, label+": "+err.Error())
			return "", ""
		}
		if signedBy == "" {
			unsigned = append(unsigned, label)
		}
		if opts.WriteLocal && root != "" {
			local := filepath.Join(root, paths.WindowsVMRelpath(), name)
			if err := copyToLocal(dest, local); err != nil {
				ok = false
				res.Errors = append(res.Errors, label+" write-local: "+err.Error())
				return dest, signedBy
			}
			return local, signedBy
		}
		return dest, signedBy
	}
	if !opts.ImagesOnly {
		res.CatalogPath, res.CatalogSignedBy = update("catalog", catalogURL(opts), DefaultCatalogURL, paths.CatalogJSONName, validateCatalogDoc)
	}
	if !opts.CatalogOnly {
		res.ImageManifestPath, res.ImageManifestSignedBy = update("image-manifest", manifestURL(opts), DefaultImageManifestURL, paths.ImageManifestJSONName, validateImageManifestDoc)
	}
	res.OK = ok
	switch {
	case !ok:
		res.Message = "update failed; the files already on this machine are unchanged"
	case len(unsigned) > 0:
		res.Message = "updated published manifests in cache (not signed: " + strings.Join(unsigned, ", ") + ")"
	default:
		res.Message = "updated published manifests in cache (signatures verified)"
	}
	return res
}

type UpgradeResult struct {
	OK             bool   `json:"ok"`
	Implementation string `json:"implementation"`
	Mode           string `json:"mode"`
	Message        string `json:"message"`
	DryRun         bool   `json:"dry_run"`
}

// UpgradeCLI reports how to upgrade the Go binary.
func UpgradeCLI(dryRun bool) UpgradeResult {
	msg := "Go fenpod is built from source (packages/fenpod). Rebuild: (cd packages/fenpod && go install ./cmd/fenpod)."
	return UpgradeResult{
		OK: true, Implementation: "go", Mode: "source", Message: msg, DryRun: dryRun,
	}
}
