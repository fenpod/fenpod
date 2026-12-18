package maintenance

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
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
	OK                bool     `json:"ok"`
	Implementation    string   `json:"implementation"`
	CatalogPath       string   `json:"catalog_path,omitempty"`
	ImageManifestPath string   `json:"image_manifest_path,omitempty"`
	Errors            []string `json:"errors,omitempty"`
	Message           string   `json:"message,omitempty"`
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

func fetchURL(url, dest string) error {
	client := HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; fenpod-update/1.0)")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d fetching %s", resp.StatusCode, url)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, resp.Body)
	return err
}

// UpdateManifests downloads published catalog and/or image-manifest into host cache.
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

	doCatalog := !opts.ImagesOnly
	doImages := !opts.CatalogOnly
	ok := true

	if doCatalog {
		dest := filepath.Join(cache, paths.CatalogJSONName)
		if err := fetchURL(catalogURL(opts), dest); err != nil {
			ok = false
			res.Errors = append(res.Errors, "catalog: "+err.Error())
		} else {
			res.CatalogPath = dest
			if opts.WriteLocal && root != "" {
				local := filepath.Join(root, paths.WindowsVMRelpath(), paths.CatalogJSONName)
				if raw, err := os.ReadFile(dest); err == nil {
					_ = os.MkdirAll(filepath.Dir(local), 0o755)
					if err := os.WriteFile(local, raw, 0o644); err != nil {
						ok = false
						res.Errors = append(res.Errors, "catalog write-local: "+err.Error())
					} else {
						res.CatalogPath = local
					}
				}
			}
		}
	}
	if doImages {
		dest := filepath.Join(cache, paths.ImageManifestJSONName)
		if err := fetchURL(manifestURL(opts), dest); err != nil {
			ok = false
			res.Errors = append(res.Errors, "image-manifest: "+err.Error())
		} else {
			res.ImageManifestPath = dest
			if opts.WriteLocal && root != "" {
				local := filepath.Join(root, paths.WindowsVMRelpath(), paths.ImageManifestJSONName)
				if raw, err := os.ReadFile(dest); err == nil {
					_ = os.MkdirAll(filepath.Dir(local), 0o755)
					if err := os.WriteFile(local, raw, 0o644); err != nil {
						ok = false
						res.Errors = append(res.Errors, "image-manifest write-local: "+err.Error())
					} else {
						res.ImageManifestPath = local
					}
				}
			}
		}
	}
	res.OK = ok
	if ok {
		res.Message = "updated published manifests in cache"
	} else {
		res.Message = "update failed"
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
