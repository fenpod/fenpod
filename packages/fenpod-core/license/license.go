// Package license gates Fenpod Pro features at runtime.
//
// A Pro-capable binary (built with -tags fenpod_pro) still runs as Community
// when the license is missing, invalid, or expired. Activate with:
//
//	fenpod license activate /path/to/license.json
//
// Local Pro overlay development: FENPOD_PRO_DEV=1
package license

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Status is the outcome of Evaluate.
type Status string

const (
	StatusMissing Status = "missing"
	StatusInvalid Status = "invalid"
	StatusExpired Status = "expired"
	StatusValid   Status = "valid"
	StatusDev     Status = "dev"
)

// Document is the on-disk Pro license (JSON).
type Document struct {
	Version   int    `json:"version"`
	Customer  string `json:"customer,omitempty"`
	Edition   string `json:"edition"`
	NotBefore string `json:"not_before,omitempty"`
	NotAfter  string `json:"not_after"`
	KeyID     string `json:"key_id,omitempty"`
	// Signature is reserved for signed licenses (optional in v1).
	Signature string `json:"signature,omitempty"`
	// Kind is empty for a plain licence file. Other values are owned by a
	// registered Hook, which may keep its own data in Extra.
	Kind  string            `json:"kind,omitempty"`
	Extra map[string]string `json:"extra,omitempty"`
}

// Hook lets an extension (linked at build time) contribute other kinds of
// licence documents. Every field is optional.
type Hook struct {
	// Refresh may update a stored document before it is checked (for example
	// to re-check it). It returns the document to evaluate.
	Refresh func(path string, doc Document) Document
	// Describe returns the status line of a valid document ("" = default).
	Describe func(doc Document) string
	// Missing returns the status line when no licence is installed ("" = default).
	Missing func() string
	// Verify, when set, must accept a document before it counts as valid
	// (for example a signature or kind check). An error makes it invalid.
	Verify func(doc Document) error
	// AllowDev, when set, decides whether FENPOD_PRO_DEV is honoured (an
	// extension can refuse it in release builds). Unset = honoured.
	AllowDev func() bool
}

var hook Hook

// RegisterHook installs h. Call it from an init function, before Evaluate.
func RegisterHook(h Hook) {
	hook = h
	ResetCache()
}

// Write stores doc as the active licence (0600) and clears the cache.
func Write(doc Document) (string, error) {
	dest := Path()
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	if err := WriteFileAtomic(dest, append(raw, '\n')); err != nil {
		return "", err
	}
	ResetCache()
	return dest, nil
}

// WriteFileAtomic writes raw to path through a temporary file in the same
// directory (mode 0600) renamed over path, so readers and concurrent writers
// never see a partial file.
func WriteFileAtomic(path string, raw []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name) // no-op after a successful rename
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, 0o600); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// Result is Evaluate output.
type Result struct {
	Status   Status   `json:"status"`
	Path     string   `json:"path"`
	Document Document `json:"document,omitempty"`
	Message  string   `json:"message"`
	Enabled  bool     `json:"enabled"`
}

const (
	envDev     = "FENPOD_PRO_DEV"
	fileName   = "license.json"
	editionPro = "pro"
)

var (
	evalOnce sync.Once
	cached   Result
)

// Path returns the active license file path.
func Path() string {
	if p := strings.TrimSpace(os.Getenv("FENPOD_PRO_LICENSE")); p != "" {
		return p
	}
	if dir := configDir(); dir != "" {
		return filepath.Join(dir, fileName)
	}
	return fileName
}

func configDir() string {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "fenpod")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".config", "fenpod")
}

// Evaluate reads and checks the license (cached for process lifetime).
func Evaluate() Result {
	evalOnce.Do(func() {
		cached = evaluateUncached()
	})
	return cached
}

// ResetCache clears the Evaluate cache (tests / after activate).
func ResetCache() {
	evalOnce = sync.Once{}
	cached = Result{}
}

func evaluateUncached() Result {
	path := Path()
	if truthy(os.Getenv(envDev)) && (hook.AllowDev == nil || hook.AllowDev()) {
		return Result{
			Status:  StatusDev,
			Path:    path,
			Message: "FENPOD_PRO_DEV=1 — Pro features enabled without a license (development only)",
			Enabled: true,
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			msg := "no Pro license — running as Community; activate with: fenpod license activate <file>"
			if hook.Missing != nil {
				if m := hook.Missing(); m != "" {
					msg = m
				}
			}
			return Result{
				Status:  StatusMissing,
				Path:    path,
				Message: msg,
				Enabled: false,
			}
		}
		return Result{
			Status:  StatusInvalid,
			Path:    path,
			Message: fmt.Sprintf("cannot read license: %v", err),
			Enabled: false,
		}
	}
	var doc Document
	if err := json.Unmarshal(raw, &doc); err != nil {
		return Result{
			Status:  StatusInvalid,
			Path:    path,
			Message: fmt.Sprintf("license JSON invalid: %v", err),
			Enabled: false,
		}
	}
	if hook.Refresh != nil {
		doc = hook.Refresh(path, doc)
	}
	if err := checkDoc(doc); err != nil {
		st := StatusInvalid
		msg := err.Error()
		if strings.Contains(msg, "expired") {
			st = StatusExpired
		}
		return Result{
			Status:   st,
			Path:     path,
			Document: doc,
			Message:  msg,
			Enabled:  false,
		}
	}
	msg := fmt.Sprintf("Pro license valid until %s", doc.NotAfter)
	if hook.Describe != nil {
		if m := hook.Describe(doc); m != "" {
			msg = m
		}
	}
	return Result{
		Status:   StatusValid,
		Path:     path,
		Document: doc,
		Message:  msg,
		Enabled:  true,
	}
}

// checkDoc runs validateDoc and then the registered Verify hook.
func checkDoc(doc Document) error {
	if err := validateDoc(doc); err != nil {
		return err
	}
	if hook.Verify != nil {
		if err := hook.Verify(doc); err != nil {
			return fmt.Errorf("license not accepted by this build: %w", err)
		}
	}
	return nil
}

func validateDoc(doc Document) error {
	if doc.Version != 1 {
		return fmt.Errorf("unsupported license version %d", doc.Version)
	}
	if !strings.EqualFold(strings.TrimSpace(doc.Edition), editionPro) {
		return fmt.Errorf("license edition %q is not pro", doc.Edition)
	}
	after, err := time.Parse(time.RFC3339, strings.TrimSpace(doc.NotAfter))
	if err != nil {
		return fmt.Errorf("not_after: %w", err)
	}
	now := time.Now().UTC()
	if !after.After(now) {
		return fmt.Errorf("Pro license expired on %s — renew to restore Pro; Community features still work", doc.NotAfter)
	}
	if nb := strings.TrimSpace(doc.NotBefore); nb != "" {
		before, err := time.Parse(time.RFC3339, nb)
		if err != nil {
			return fmt.Errorf("not_before: %w", err)
		}
		if now.Before(before) {
			return fmt.Errorf("license not valid before %s", doc.NotBefore)
		}
	}
	return nil
}

// Enabled reports whether Pro feature registration should run.
func Enabled() bool {
	return Evaluate().Enabled
}

// Activate copies src into the standard license path and re-evaluates.
func Activate(src string) (string, error) {
	raw, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	var doc Document
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "", fmt.Errorf("license JSON: %w", err)
	}
	if err := checkDoc(doc); err != nil {
		return "", err
	}
	dir := filepath.Dir(Path())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dest := Path()
	if err := WriteFileAtomic(dest, raw); err != nil {
		return "", err
	}
	ResetCache()
	res := Evaluate()
	if !res.Enabled {
		return dest, fmt.Errorf("license installed at %s but not usable: %s", dest, res.Message)
	}
	return dest, nil
}

func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
