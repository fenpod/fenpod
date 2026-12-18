// Package transfer defines shared guest↔host binary transfer integrity:
// SHA-256 headers, typed errors, and a hard retry cap of 3 attempts.
package transfer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net"
	"net/url"
	"os"
	"strings"
	"time"
)

// HeaderSHA256 is set on artifact HTTP and agent /v1/files responses/requests
// when a full-body SHA-256 is known.
const HeaderSHA256 = "X-Fenpod-SHA256"

// MaxAttempts is 1 try + 2 retries for transfer-layer failures.
const MaxAttempts = 3

// Kind classifies transfer failures for diagnosis.
type Kind string

const (
	KindEOF              Kind = "eof"
	KindShortBody        Kind = "short_body"
	KindChecksumMismatch Kind = "checksum_mismatch"
	KindTimeout          Kind = "timeout"
	KindHTTP             Kind = "http"
	KindOther            Kind = "other"
)

// Error is a structured transfer failure with enough context to diagnose SLIRP truncations.
type Error struct {
	Kind       Kind
	Op         string // "download", "upload", "put", "get"
	URL        string
	Path       string
	Attempt    int
	MaxAttempt int
	GotBytes   int64
	WantBytes  int64
	GotSHA     string
	WantSHA    string
	Cause      error
}

func (e *Error) Error() string {
	if e == nil {
		return "transfer error"
	}
	var b strings.Builder
	b.WriteString("transfer ")
	if e.Op != "" {
		b.WriteString(e.Op)
		b.WriteString(" ")
	}
	b.WriteString(string(e.Kind))
	if e.URL != "" {
		b.WriteString(" url=")
		b.WriteString(e.URL)
	}
	if e.Path != "" {
		b.WriteString(" path=")
		b.WriteString(e.Path)
	}
	if e.Attempt > 0 {
		max := e.MaxAttempt
		if max <= 0 {
			max = MaxAttempts
		}
		b.WriteString(fmt.Sprintf(" attempt=%d/%d", e.Attempt, max))
	}
	if e.WantBytes > 0 || e.GotBytes > 0 {
		b.WriteString(fmt.Sprintf(" bytes=%d/%d", e.GotBytes, e.WantBytes))
	}
	if e.WantSHA != "" || e.GotSHA != "" {
		b.WriteString(" sha256_got=")
		b.WriteString(shortSHA(e.GotSHA))
		b.WriteString(" want=")
		b.WriteString(shortSHA(e.WantSHA))
	}
	if e.Cause != nil {
		b.WriteString(": ")
		b.WriteString(e.Cause.Error())
	}
	return b.String()
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

func shortSHA(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if len(s) <= 12 {
		if s == "" {
			return "-"
		}
		return s
	}
	return s[:12] + "…"
}

// HexSHA256 returns the lowercase hex digest of data.
func HexSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// NewHasher returns a SHA-256 hasher.
func NewHasher() hash.Hash {
	return sha256.New()
}

// DigestFile returns the lowercase hex SHA-256 of the file at path.
func DigestFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return DigestReader(f)
}

// DigestReader returns the lowercase hex SHA-256 of r.
func DigestReader(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// NormalizeSHA lowercases and validates a hex SHA-256; empty if invalid.
func NormalizeSHA(s string) string {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(s)))
	if len(fields) == 0 || len(fields[0]) != sha256.Size*2 {
		return ""
	}
	if _, err := hex.DecodeString(fields[0]); err != nil {
		return ""
	}
	return fields[0]
}

// BodyContainsAnyFrag reports whether msg contains any of frags (case-insensitive).
// Empty msg or empty frags → false. Used to classify non-OK PUT bodies as checksum failures.
func BodyContainsAnyFrag(msg string, frags []string) bool {
	if msg == "" || len(frags) == 0 {
		return false
	}
	low := strings.ToLower(msg)
	for _, frag := range frags {
		frag = strings.ToLower(strings.TrimSpace(frag))
		if frag != "" && strings.Contains(low, frag) {
			return true
		}
	}
	return false
}

// EscapePathSegments percent-encodes each /-separated path segment.
// Backslashes are normalized to slashes first.
func EscapePathSegments(rel string) string {
	parts := strings.Split(strings.ReplaceAll(rel, `\`, "/"), "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

// backoffHook, when set (tests only), replaces Backoff.
var backoffHook func(attempt int) time.Duration

// TestingSetBackoff installs a backoff override for tests; restores on cleanup.
func TestingSetBackoff(t interface{ Cleanup(func()) }, fn func(attempt int) time.Duration) {
	prev := backoffHook
	backoffHook = fn
	t.Cleanup(func() { backoffHook = prev })
}

// TestingZeroBackoff makes transfer retries immediate (CI-friendly failure matrices).
func TestingZeroBackoff(t interface{ Cleanup(func()) }) {
	TestingSetBackoff(t, func(int) time.Duration { return 0 })
}

// Backoff returns attempt*2s (attempt is 1-based), unless a test hook is set.
func Backoff(attempt int) time.Duration {
	if backoffHook != nil {
		return backoffHook(attempt)
	}
	if attempt < 1 {
		attempt = 1
	}
	return time.Duration(attempt) * 2 * time.Second
}

// Do runs fn up to MaxAttempts. Retries when IsTransient(err) after Backoff.
// attempt passed to fn is 1-based. If ctx is cancelled during backoff and onCancel
// is set, returns onCancel(attempt, ctx.Err()); otherwise returns ctx.Err().
func Do(ctx context.Context, fn func(attempt int) error, onCancel func(attempt int, cause error) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	var last error
	for attempt := 1; attempt <= MaxAttempts; attempt++ {
		last = fn(attempt)
		if last == nil {
			return nil
		}
		if !IsTransient(last) || attempt >= MaxAttempts {
			return last
		}
		select {
		case <-ctx.Done():
			if onCancel != nil {
				return onCancel(attempt, ctx.Err())
			}
			return ctx.Err()
		case <-time.After(Backoff(attempt)):
		}
	}
	return last
}

// IsTransient reports whether err should be retried (≤ MaxAttempts).
func IsTransient(err error) bool {
	if err == nil {
		return false
	}
	var te *Error
	if errors.As(err, &te) {
		switch te.Kind {
		case KindEOF, KindShortBody, KindChecksumMismatch, KindTimeout:
			return true
		case KindHTTP:
			return false
		}
	}
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	s := strings.ToLower(err.Error())
	for _, frag := range []string{
		"unexpected eof",
		"connection reset",
		"connection refused",
		"broken pipe",
		"i/o timeout",
		"tls handshake timeout",
		"stream closed",
		"use of closed network connection",
		"short body",
		"checksum",
		"sha256",
	} {
		if strings.Contains(s, frag) {
			return true
		}
	}
	return false
}

// WrapEOF builds a typed EOF/short-body error.
func WrapEOF(op, url, path string, attempt int, got, want int64, cause error) *Error {
	kind := KindEOF
	if want > 0 && got > 0 && got < want {
		kind = KindShortBody
	}
	return &Error{
		Kind: kind, Op: op, URL: url, Path: path,
		Attempt: attempt, MaxAttempt: MaxAttempts,
		GotBytes: got, WantBytes: want, Cause: cause,
	}
}

// WrapChecksum builds a typed checksum mismatch error.
func WrapChecksum(op, url, path string, attempt int, gotSHA, wantSHA string, gotBytes, wantBytes int64) *Error {
	return &Error{
		Kind: KindChecksumMismatch, Op: op, URL: url, Path: path,
		Attempt: attempt, MaxAttempt: MaxAttempts,
		GotSHA: gotSHA, WantSHA: wantSHA,
		GotBytes: gotBytes, WantBytes: wantBytes,
		Cause: fmt.Errorf("sha256 mismatch"),
	}
}

// WrapHTTP builds a typed HTTP status error (not retried by default).
func WrapHTTP(op, url, path string, attempt, status int, body string) *Error {
	return &Error{
		Kind: KindHTTP, Op: op, URL: url, Path: path,
		Attempt: attempt, MaxAttempt: MaxAttempts,
		Cause: fmt.Errorf("HTTP %d: %s", status, strings.TrimSpace(body)),
	}
}

// WrapTimeout builds a typed timeout error.
func WrapTimeout(op, url, path string, attempt int, cause error) *Error {
	return &Error{
		Kind: KindTimeout, Op: op, URL: url, Path: path,
		Attempt: attempt, MaxAttempt: MaxAttempts, Cause: cause,
	}
}

// WrapOther wraps an unclassified error with attempt context.
func WrapOther(op, url, path string, attempt int, cause error) *Error {
	return &Error{
		Kind: KindOther, Op: op, URL: url, Path: path,
		Attempt: attempt, MaxAttempt: MaxAttempts, Cause: cause,
	}
}

// SidecarPath returns path + ".sha256".
func SidecarPath(filePath string) string {
	return filePath + ".sha256"
}

// WriteSidecar writes a single-line hex digest sidecar next to filePath.
func WriteSidecar(filePath, digest string) error {
	digest = NormalizeSHA(digest)
	if digest == "" {
		return fmt.Errorf("invalid sha256 for sidecar")
	}
	return os.WriteFile(SidecarPath(filePath), []byte(digest+"\n"), 0o644)
}

// ReadSidecar reads a .sha256 sidecar; empty if missing/invalid.
func ReadSidecar(filePath string) string {
	raw, err := os.ReadFile(SidecarPath(filePath))
	if err != nil {
		return ""
	}
	return NormalizeSHA(string(raw))
}
