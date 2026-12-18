package httputil

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
)

// DownloadToFile GETs url and writes the response body to dest.
// Enforces Content-Length and X-Fenpod-SHA256 when present; retries ≤3 on transient errors.
func DownloadToFile(ctx context.Context, url, dest string) error {
	return downloadToFile(ctx, url, dest)
}

// DownloadToFilePreferMirror tries mirrorURL first when set, then publicURL.
func DownloadToFilePreferMirror(ctx context.Context, mirrorURL, publicURL, dest string) error {
	if mirrorURL != "" {
		if err := downloadToFile(ctx, mirrorURL, dest); err == nil {
			return nil
		} else if publicURL == "" || publicURL == mirrorURL {
			return err
		} else if pubErr := downloadToFile(ctx, publicURL, dest); pubErr != nil {
			return fmt.Errorf("mirror %s: %v; public %s: %w", mirrorURL, err, publicURL, pubErr)
		}
		return nil
	}
	return downloadToFile(ctx, publicURL, dest)
}

func downloadToFile(ctx context.Context, url, dest string) error {
	return transfer.Do(ctx, func(attempt int) error {
		return downloadToFileOnce(ctx, url, dest, attempt)
	}, func(attempt int, cause error) error {
		return transfer.WrapTimeout("download", url, dest, attempt, cause)
	})
}

// DownloadToFileAtomic downloads to dest+".part", rejects empty bodies, then renames to dest.
func DownloadToFileAtomic(ctx context.Context, url, dest string) error {
	part := dest + ".part"
	_ = os.Remove(part)
	if err := DownloadToFile(ctx, url, part); err != nil {
		_ = os.Remove(part)
		return err
	}
	st, err := os.Stat(part)
	if err != nil || st.Size() == 0 {
		_ = os.Remove(part)
		return fmt.Errorf("empty download")
	}
	_ = os.Remove(dest)
	if err := os.Rename(part, dest); err != nil {
		_ = os.Remove(part)
		return err
	}
	return nil
}

func downloadToFileOnce(ctx context.Context, url, dest string, attempt int) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return transfer.WrapOther("download", url, dest, attempt, err)
	}
	client := &http.Client{Timeout: 30 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		if ne, ok := err.(net.Error); ok && ne.Timeout() {
			return transfer.WrapTimeout("download", url, dest, attempt, err)
		}
		if transfer.IsTransient(err) {
			return transfer.WrapEOF("download", url, dest, attempt, 0, 0, err)
		}
		return transfer.WrapOther("download", url, dest, attempt, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return transfer.WrapHTTP("download", url, dest, attempt, resp.StatusCode, string(body))
	}
	wantSHA := transfer.NormalizeSHA(resp.Header.Get(transfer.HeaderSHA256))
	wantBytes := resp.ContentLength

	f, err := os.Create(dest)
	if err != nil {
		return transfer.WrapOther("download", url, dest, attempt, err)
	}
	h := sha256.New()
	written, err := io.Copy(io.MultiWriter(f, h), resp.Body)
	if err != nil {
		f.Close()
		_ = os.Remove(dest)
		if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
			return transfer.WrapEOF("download", url, dest, attempt, written, wantBytes, err)
		}
		if transfer.IsTransient(err) {
			return transfer.WrapEOF("download", url, dest, attempt, written, wantBytes, err)
		}
		return transfer.WrapOther("download", url, dest, attempt, err)
	}
	if wantBytes > 0 && written != wantBytes {
		f.Close()
		_ = os.Remove(dest)
		return transfer.WrapEOF("download", url, dest, attempt, written, wantBytes, io.ErrUnexpectedEOF)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(dest)
		return transfer.WrapOther("download", url, dest, attempt, err)
	}
	gotSHA := hex.EncodeToString(h.Sum(nil))
	if wantSHA != "" && gotSHA != wantSHA {
		_ = os.Remove(dest)
		return transfer.WrapChecksum("download", url, dest, attempt, gotSHA, wantSHA, written, wantBytes)
	}
	return nil
}
