package agent

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
)

func guestFileURLPath(guestPath string) string {
	p := strings.ReplaceAll(guestPath, `\`, "/")
	p = strings.TrimPrefix(p, "/")
	return "/v1/files/" + transfer.EscapePathSegments(p)
}

type rawResponse struct {
	Status int
	Body   []byte
	SHA256 string
}

// requestRaw performs an HTTP call and returns status + raw body (no JSON decode).
func (c Client) requestRaw(method, path string, body []byte, auth bool, timeout time.Duration) (int, []byte, error) {
	resp, err := c.requestRawFull(method, path, body, auth, timeout, "")
	if err != nil {
		return 0, nil, err
	}
	return resp.Status, resp.Body, nil
}

func (c Client) requestRawFull(method, path string, body []byte, auth bool, timeout time.Duration, shaHeader string) (rawResponse, error) {
	u := strings.TrimRight(c.BaseURL, "/") + path
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, u, reader)
	if err != nil {
		return rawResponse{}, err
	}
	if auth && strings.TrimSpace(c.Token) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(c.Token))
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/octet-stream")
		req.ContentLength = int64(len(body))
		if shaHeader != "" {
			req.Header.Set(transfer.HeaderSHA256, shaHeader)
		}
	}
	httpClient := &http.Client{Timeout: c.timeout(timeout)}
	resp, err := httpClient.Do(req)
	if err != nil {
		return rawResponse{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return rawResponse{
		Status: resp.StatusCode,
		Body:   raw,
		SHA256: transfer.NormalizeSHA(resp.Header.Get(transfer.HeaderSHA256)),
	}, nil
}

func (c Client) GuestPathExists(guestPath string) bool {
	code, _, err := c.requestRaw(http.MethodGet, guestFileURLPath(guestPath), nil, true, 30*time.Second)
	return err == nil && code == 200
}

func (c Client) ReadFile(guestPath string) (string, error) {
	path := guestFileURLPath(guestPath)
	var out string
	err := transfer.Do(context.Background(), func(attempt int) error {
		resp, err := c.requestRawFull(http.MethodGet, path, nil, true, 60*time.Second, "")
		if err != nil {
			return transfer.WrapOther("get", c.BaseURL+path, guestPath, attempt, err)
		}
		if resp.Status == 404 {
			out = ""
			return nil
		}
		if resp.Status != 200 {
			return transfer.WrapHTTP("get", c.BaseURL+path, guestPath, attempt, resp.Status, string(resp.Body))
		}
		got := transfer.HexSHA256(resp.Body)
		if resp.SHA256 != "" && got != resp.SHA256 {
			return transfer.WrapChecksum("get", c.BaseURL+path, guestPath, attempt, got, resp.SHA256, int64(len(resp.Body)), int64(len(resp.Body)))
		}
		out = string(resp.Body)
		return nil
	}, nil)
	return out, err
}

func (c Client) WriteFile(guestPath string, content []byte) error {
	return c.WriteFileWithTimeout(guestPath, content, 60*time.Second)
}

// WriteFileWithTimeout PUTs content with X-Fenpod-SHA256 (single attempt).
// Use WriteFileRetry for sharing-violation / transfer integrity retries.
func (c Client) WriteFileWithTimeout(guestPath string, content []byte, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	digest := transfer.HexSHA256(content)
	path := guestFileURLPath(guestPath)
	resp, err := c.requestRawFull(http.MethodPut, path, content, true, timeout, digest)
	if err != nil {
		if transfer.IsTransient(err) {
			return transfer.WrapEOF("put", c.BaseURL+path, guestPath, 1, 0, int64(len(content)), err)
		}
		return transfer.WrapOther("put", c.BaseURL+path, guestPath, 1, err)
	}
	if resp.Status != 200 && resp.Status != 204 {
		msg := string(resp.Body)
		// Historical host PUT classification: sha256 | checksum (not "short").
		if transfer.BodyContainsAnyFrag(msg, []string{"sha256", "checksum"}) {
			return transfer.WrapChecksum("put", c.BaseURL+path, guestPath, 1, "", digest, int64(len(content)), int64(len(content)))
		}
		return transfer.WrapHTTP("put", c.BaseURL+path, guestPath, 1, resp.Status, msg)
	}
	if resp.SHA256 != "" && resp.SHA256 != digest {
		return transfer.WrapChecksum("put", c.BaseURL+path, guestPath, 1, resp.SHA256, digest, int64(len(content)), int64(len(content)))
	}
	return nil
}

// DeleteFile removes a guest path via DELETE /v1/files/...; missing files are OK.
func (c Client) DeleteFile(guestPath string) error {
	code, raw, err := c.requestRaw(http.MethodDelete, guestFileURLPath(guestPath), nil, true, 30*time.Second)
	if err != nil {
		return err
	}
	if code == 404 || code == 200 || code == 204 {
		return nil
	}
	return fmt.Errorf("agent delete file failed HTTP %d: %s", code, string(raw))
}

// GuestFiles adapts Client to hardening.GuestFiles.
type GuestFiles struct {
	Client Client
}

func (g GuestFiles) Exists(path string) bool {
	return g.Client.GuestPathExists(path)
}

func (g GuestFiles) ReadText(path string) string {
	body, err := g.Client.ReadFile(path)
	if err != nil {
		return ""
	}
	return body
}
