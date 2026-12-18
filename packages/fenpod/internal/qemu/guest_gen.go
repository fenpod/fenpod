package qemu

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// GuestGenPath is the per-VM reincarnation stamp under the QEMU VM directory.
// Destroy+create mints a new value so host durable-ok skips cannot follow a wiped guest.
func GuestGenPath(vmDir string) string {
	return filepath.Join(vmDir, ".fenpod", "guest-gen")
}

// MintGuestGen writes a fresh guest generation id (create / from-scratch path).
func MintGuestGen(vmDir string) (string, error) {
	if strings.TrimSpace(vmDir) == "" {
		return "", fmt.Errorf("vmDir required")
	}
	id, err := newGuestGenID()
	if err != nil {
		return "", err
	}
	path := GuestGenPath(vmDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(id+"\n"), 0o644); err != nil {
		return "", err
	}
	return id, nil
}

// ReadGuestGen returns the current guest generation, or "" if missing.
func ReadGuestGen(vmDir string) string {
	if strings.TrimSpace(vmDir) == "" {
		return ""
	}
	raw, err := os.ReadFile(GuestGenPath(vmDir))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// EnsureGuestGen returns the existing gen or mints one for legacy VMs that
// predate guest-gen files.
func EnsureGuestGen(vmDir string) (string, error) {
	if g := ReadGuestGen(vmDir); g != "" {
		return g, nil
	}
	return MintGuestGen(vmDir)
}

func newGuestGenID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
