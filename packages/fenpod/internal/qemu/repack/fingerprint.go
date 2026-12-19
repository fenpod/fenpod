package repack

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

// AgentTokenFile is the guest agent token inside the provisioning staging tree.
const AgentTokenFile = "token.txt"

// Fingerprint returns the 16-char cache key (source + Autounattend + optional viostor/staging).
func Fingerprint(sourceISO, autounattendXML, driverTree, provisioningStaging string) (string, error) {
	h := sha256.New()
	h.Write([]byte(stableISOPath(sourceISO)))
	st, err := os.Stat(sourceISO)
	if err != nil {
		return "", fmt.Errorf("source ISO: %w", err)
	}
	h.Write([]byte(fmt.Sprintf("%d", st.ModTime().UnixNano())))
	h.Write([]byte(fmt.Sprintf("%d", st.Size())))
	xmlBytes, err := os.ReadFile(autounattendXML)
	if err != nil {
		return "", fmt.Errorf("autounattend: %w", err)
	}
	h.Write(xmlBytes)
	if err := hashViostorMarker(h, driverTree); err != nil {
		return "", err
	}
	if provisioningStaging != "" {
		if err := hashTree(h, provisioningStaging); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

// MinimalFingerprint salts attended-minimal builds (no Autounattend content).
func MinimalFingerprint(sourceISO, driverTree, provisioningStaging string) (string, error) {
	h := sha256.New()
	h.Write([]byte(MinimalFingerprintSalt))
	h.Write([]byte(stableISOPath(sourceISO)))
	st, err := os.Stat(sourceISO)
	if err != nil {
		return "", fmt.Errorf("source ISO: %w", err)
	}
	h.Write([]byte(fmt.Sprintf("%d", st.ModTime().UnixNano())))
	h.Write([]byte(fmt.Sprintf("%d", st.Size())))
	if err := hashViostorMarker(h, driverTree); err != nil {
		return "", err
	}
	if provisioningStaging != "" {
		if err := hashTree(h, provisioningStaging); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

func hashViostorMarker(h io.Writer, driverTree string) error {
	if driverTree == "" {
		return nil
	}
	marker := filepath.Join(driverTree, ViostorInfRel())
	st, err := os.Stat(marker)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if _, err := h.Write([]byte(fmt.Sprintf("%d", st.ModTime().UnixNano()))); err != nil {
		return err
	}
	_, err = h.Write([]byte(fmt.Sprintf("%d", st.Size())))
	return err
}

func hashTree(h io.Writer, root string) error {
	st, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !st.IsDir() {
		return nil
	}
	var files []string
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return err
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, path := range files {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == AgentTokenFile {
			// The token is random per VM directory. It is not part of what makes
			// two install ISOs the same: the ISO's own token travels in its sidecar
			// and the VM adopts it (see Metadata.AgentToken).
			continue
		}
		if _, err := h.Write([]byte(rel)); err != nil {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if _, err := h.Write(raw); err != nil {
			return err
		}
	}
	return nil
}

// stableISOPath is the source ISO path used in the fingerprint. Symlinks are
// resolved, so an ISO reached through a versioned runtime folder that links to
// a shared data folder keeps the same key across upgrades. Two different files
// still never share a resolved path.
func stableISOPath(sourceISO string) string {
	abs, err := filepath.Abs(sourceISO)
	if err != nil {
		abs = sourceISO
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return abs
}
