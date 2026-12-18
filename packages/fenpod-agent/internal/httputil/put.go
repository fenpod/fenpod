package httputil

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
)

// readerOnly disables OS sendfile on *os.File bodies (sandbox / restricted guests).
type readerOnly struct{ r io.Reader }

func (r readerOnly) Read(p []byte) (int, error) { return r.r.Read(p) }

// PutFileOptions configures a SHA-integrity HTTP PUT (single attempt).
type PutFileOptions struct {
	URL     string
	Path    string
	Digest  string
	Size    int64
	Attempt int
	// OnNotFound, when set, handles HTTP 404 instead of WrapHTTP.
	OnNotFound func(body string) error
	// SkipEchoSHA skips verifying the response X-Fenpod-SHA256 header.
	SkipEchoSHA bool
	// ChecksumBodyFrags: when a non-OK response body contains any fragment
	// (case-insensitive), classify as WrapChecksum (retryable). Empty means
	// never classify from body text — callers must set historical frags:
	// probe={"sha256"}, VS layout={"sha256","short"}.
	ChecksumBodyFrags []string
}

// PutFileWithSHA PUTs a local file with Content-Length and X-Fenpod-SHA256.
// Callers that need retries should wrap with transfer.Do / PutFileWithSHARetry.
func PutFileWithSHA(ctx context.Context, client *http.Client, opts PutFileOptions) error {
	if client == nil {
		client = http.DefaultClient
	}
	attempt := opts.Attempt
	if attempt < 1 {
		attempt = 1
	}
	f, err := os.Open(opts.Path)
	if err != nil {
		return transfer.WrapOther("upload", opts.URL, opts.Path, attempt, err)
	}
	defer f.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, opts.URL, readerOnly{f})
	if err != nil {
		return transfer.WrapOther("upload", opts.URL, opts.Path, attempt, err)
	}
	req.ContentLength = opts.Size
	req.Header.Set("Content-Type", "application/octet-stream")
	if opts.Digest != "" {
		req.Header.Set(transfer.HeaderSHA256, opts.Digest)
	}
	resp, err := client.Do(req)
	if err != nil {
		if transfer.IsTransient(err) {
			return transfer.WrapEOF("upload", opts.URL, opts.Path, attempt, 0, opts.Size, err)
		}
		return transfer.WrapOther("upload", opts.URL, opts.Path, attempt, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	msg := strings.TrimSpace(string(body))
	if resp.StatusCode == http.StatusNotFound && opts.OnNotFound != nil {
		return opts.OnNotFound(msg)
	}
	if resp.StatusCode != http.StatusOK {
		if transfer.BodyContainsAnyFrag(msg, opts.ChecksumBodyFrags) {
			return transfer.WrapChecksum("upload", opts.URL, opts.Path, attempt, "", opts.Digest, 0, opts.Size)
		}
		return transfer.WrapHTTP("upload", opts.URL, opts.Path, attempt, resp.StatusCode, msg)
	}
	if !opts.SkipEchoSHA {
		echo := transfer.NormalizeSHA(resp.Header.Get(transfer.HeaderSHA256))
		if echo != "" && opts.Digest != "" && echo != opts.Digest {
			return transfer.WrapChecksum("upload", opts.URL, opts.Path, attempt, echo, opts.Digest, opts.Size, opts.Size)
		}
	}
	return nil
}

// PutFileWithSHARetry PUTs with transfer.Do (≤ MaxAttempts).
// attempts is the 1-based attempt count of the last try (success or final failure).
func PutFileWithSHARetry(ctx context.Context, client *http.Client, opts PutFileOptions) (attempts int, err error) {
	err = transfer.Do(ctx, func(attempt int) error {
		attempts = attempt
		o := opts
		o.Attempt = attempt
		return PutFileWithSHA(ctx, client, o)
	}, func(attempt int, cause error) error {
		attempts = attempt
		return transfer.WrapTimeout("upload", opts.URL, opts.Path, attempt, cause)
	})
	return attempts, err
}

// ProbeNotFound returns the standard transfer-probe missing-endpoint error.
func ProbeNotFound(body string) error {
	return fmt.Errorf("probe endpoint missing (set FENPOD_TRANSFER_PROBE=1 on host artifact server): HTTP 404 %s", body)
}
