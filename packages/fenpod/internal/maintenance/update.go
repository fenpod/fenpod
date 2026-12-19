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

// verifiedFile is a downloaded manifest that passed every check, held in memory
// until all requested files have passed theirs.
type verifiedFile struct {
	raw      []byte
	sig      []byte // raw <url>.sig bytes; nil when the file had no sidecar
	signedBy string
}

// fetchVerified downloads a published manifest and checks it: it is JSON of the
// expected shape, and its signature (<url>.sig, or inline) is by a trusted key
// and matches the content. Nothing is written to disk.
//
// These files decide what gets downloaded and run inside the VM, so nothing
// unchecked is ever written. Fenpod's own published files must be signed; a file
// from another address (--catalog-url, FENPOD_CATALOG_URL) may be unsigned unless
// FENPOD_REQUIRE_SIGNED_CATALOG is set, but a signature that is there must verify.
func fetchVerified(url string, requireSignature bool, validate func(doc any) error) (verifiedFile, error) {
	raw, err := fetchBytes(url)
	if err != nil {
		return verifiedFile{}, err
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return verifiedFile{}, fmt.Errorf("%s is not valid JSON: %w", url, err)
	}
	if validate != nil {
		if err := validate(doc); err != nil {
			return verifiedFile{}, err
		}
	}
	var sidecar map[string]any
	var sigRaw []byte
	if got, sigErr := fetchBytes(url + ".sig"); sigErr == nil {
		if err := json.Unmarshal(got, &sidecar); err != nil {
			return verifiedFile{}, fmt.Errorf("signature file %s.sig is not valid JSON: %w", url, err)
		}
		sigRaw = got
	}
	store, err := trust.LoadTrustedKeys()
	if err != nil {
		return verifiedFile{}, fmt.Errorf("trusted keys: %w", err)
	}
	signedBy, err := trust.VerifyCatalogBytes(raw, sidecar, store, requireSignature)
	if err != nil {
		return verifiedFile{}, fmt.Errorf("signature check failed, nothing was changed: %w", err)
	}
	return verifiedFile{raw: raw, sig: sigRaw, signedBy: signedBy}, nil
}

// writeAtomic replaces path with raw through a temp file and a rename, so a
// failed write never leaves a truncated file behind.
func writeAtomic(path string, raw []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".partial"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// installVerified writes f at dest together with its signature sidecar
// (dest.sig), or removes a stale sidecar when f came without one, so the pair
// on disk always verifies. The sidecar goes first: a crash in between leaves the
// old content with a non-matching sidecar, which is refused, never trusted.
func installVerified(dest string, f verifiedFile) error {
	sigPath := dest + ".sig"
	if f.sig != nil {
		if err := writeAtomic(sigPath, f.sig); err != nil {
			return err
		}
	} else if err := os.Remove(sigPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	return writeAtomic(dest, f.raw)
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

	// Download and check every requested file first; write only when all passed,
	// so a failure never leaves one file replaced and the other not.
	type job struct {
		label, name string
		file        verifiedFile
		path        *string
		signedBy    *string
	}
	var jobs []job
	var unsigned []string
	fetch := func(label, url, officialURL, name string, validate func(any) error, path, signedBy *string) {
		f, err := fetchVerified(url, url == officialURL, validate)
		if err != nil {
			res.Errors = append(res.Errors, label+": "+err.Error())
			return
		}
		jobs = append(jobs, job{label: label, name: name, file: f, path: path, signedBy: signedBy})
	}
	if !opts.ImagesOnly {
		fetch("catalog", catalogURL(opts), DefaultCatalogURL, paths.CatalogJSONName, validateCatalogDoc, &res.CatalogPath, &res.CatalogSignedBy)
	}
	if !opts.CatalogOnly {
		fetch("image-manifest", manifestURL(opts), DefaultImageManifestURL, paths.ImageManifestJSONName, validateImageManifestDoc, &res.ImageManifestPath, &res.ImageManifestSignedBy)
	}
	if len(res.Errors) > 0 {
		res.Message = "update failed; the files already on this machine are unchanged"
		return res
	}
	var written []string
	for _, j := range jobs {
		dest := filepath.Join(cache, j.name)
		if err := installVerified(dest, j.file); err != nil {
			res.Errors = append(res.Errors, j.label+": "+err.Error())
			continue
		}
		*j.path, *j.signedBy = dest, j.file.signedBy
		written = append(written, j.label)
		if j.file.signedBy == "" {
			unsigned = append(unsigned, j.label)
		}
		if opts.WriteLocal && root != "" {
			local := filepath.Join(root, paths.WindowsVMRelpath(), j.name)
			if err := installVerified(local, j.file); err != nil {
				res.Errors = append(res.Errors, j.label+" write-local: "+err.Error())
				continue
			}
			*j.path = local
		}
	}
	res.OK = len(res.Errors) == 0
	switch {
	case !res.OK && len(written) == 0:
		res.Message = "update failed; the files already on this machine are unchanged"
	case !res.OK:
		res.Message = "update partly failed; updated in cache: " + strings.Join(written, ", ")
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
