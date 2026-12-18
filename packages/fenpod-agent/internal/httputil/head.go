package httputil

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
)

// HeadObject HEADs url and returns Content-Length + normalized X-Fenpod-SHA256.
// ok is false on transport errors, non-200, or unparseable Content-Length.
func HeadObject(ctx context.Context, client *http.Client, rawURL string) (size int64, sha256 string, ok bool) {
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, nil)
	if err != nil {
		return 0, "", false
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, "", false
	}
	cl := strings.TrimSpace(resp.Header.Get("Content-Length"))
	n, err := strconv.ParseInt(cl, 10, 64)
	if err != nil {
		return 0, "", false
	}
	return n, transfer.NormalizeSHA(resp.Header.Get(transfer.HeaderSHA256)), true
}

// EscapeMirrorRel percent-encodes each path segment for artifact mirror URLs.
func EscapeMirrorRel(rel string) string {
	return transfer.EscapePathSegments(rel)
}
