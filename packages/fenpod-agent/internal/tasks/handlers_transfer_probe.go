package tasks

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/httputil"
	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
)

type transferProbePayload struct {
	SizeMB  int    `json:"size_mb,omitempty"`
	Rounds  int    `json:"rounds,omitempty"`
	BaseURL string `json:"base_url,omitempty"`
	Name    string `json:"name,omitempty"`
}

type transferProbeRound struct {
	Round         int      `json:"round"`
	Bytes         int64    `json:"bytes"`
	SHA256        string   `json:"sha256"`
	UploadTries   int      `json:"upload_tries"`
	DownloadTries int      `json:"download_tries"`
	Errors        []string `json:"errors,omitempty"`
}

type transferProbeResult struct {
	OK      bool                 `json:"ok"`
	Rounds  int                  `json:"rounds"`
	SizeMB  int                  `json:"size_mb"`
	Bytes   int64                `json:"bytes"`
	SHA256  string               `json:"sha256"`
	Detail  []transferProbeRound `json:"detail"`
	Message string               `json:"message,omitempty"`
}

func handleTransferProbe(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req transferProbePayload
	if len(payload) > 0 {
		if err := decodePayload(payload, &req); err != nil {
			return SyncFail(400, err.Error()), nil
		}
	}
	if req.SizeMB <= 0 {
		req.SizeMB = 32
	}
	if req.SizeMB > 512 {
		return SyncFail(400, "size_mb capped at 512"), nil
	}
	if req.Rounds <= 0 {
		req.Rounds = 2
	}
	if req.Rounds > 10 {
		req.Rounds = 10
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "blob.bin"
	}
	base := strings.TrimRight(firstNonEmpty(req.BaseURL, ctx.ArtifactHTTPBase), "/")
	if base == "" {
		return SyncFail(400, "artifact HTTP base required (payload.base_url or agent ArtifactHTTPBase)"), nil
	}
	probeURL := base + "/probe/" + name

	work := filepath.Join(os.TempDir(), "fenpod-transfer-probe")
	_ = os.MkdirAll(work, 0o755)
	local := filepath.Join(work, name)

	size := int64(req.SizeMB) << 20
	if err := writePatternedBlob(local, size); err != nil {
		return SyncFail(1, "generate blob: "+err.Error()), nil
	}
	digest, err := transfer.DigestFile(local)
	if err != nil {
		return SyncFail(1, err.Error()), nil
	}

	out := transferProbeResult{
		OK: true, Rounds: req.Rounds, SizeMB: req.SizeMB, Bytes: size, SHA256: digest,
	}
	client := &http.Client{Timeout: 30 * time.Minute}
	for round := 1; round <= req.Rounds; round++ {
		detail := transferProbeRound{Round: round, Bytes: size, SHA256: digest}
		upTries, upErr := putProbeBlob(ctx.Ctx, client, probeURL, local, digest, size)
		detail.UploadTries = upTries
		if upErr != nil {
			detail.Errors = append(detail.Errors, upErr.Error())
			out.OK = false
			out.Detail = append(out.Detail, detail)
			out.Message = upErr.Error()
			return TaskResult{Mode: TaskModeSync, OK: false, ExitCode: 1, Data: encodeJSONMust(out)}, nil
		}
		dlPath := local + ".download"
		_ = os.Remove(dlPath)
		dlTries, dlErr := getProbeBlob(ctx.Ctx, probeURL, dlPath)
		detail.DownloadTries = dlTries
		if dlErr != nil {
			detail.Errors = append(detail.Errors, dlErr.Error())
			out.OK = false
			out.Detail = append(out.Detail, detail)
			out.Message = dlErr.Error()
			return TaskResult{Mode: TaskModeSync, OK: false, ExitCode: 1, Data: encodeJSONMust(out)}, nil
		}
		got, err := transfer.DigestFile(dlPath)
		if err != nil {
			detail.Errors = append(detail.Errors, err.Error())
			out.OK = false
			out.Detail = append(out.Detail, detail)
			out.Message = err.Error()
			return TaskResult{Mode: TaskModeSync, OK: false, ExitCode: 1, Data: encodeJSONMust(out)}, nil
		}
		if got != digest {
			msg := transfer.WrapChecksum("download", probeURL, dlPath, 1, got, digest, size, size).Error()
			detail.Errors = append(detail.Errors, msg)
			out.OK = false
			out.Detail = append(out.Detail, detail)
			out.Message = msg
			return TaskResult{Mode: TaskModeSync, OK: false, ExitCode: 1, Data: encodeJSONMust(out)}, nil
		}
		_ = os.Remove(dlPath)
		out.Detail = append(out.Detail, detail)
	}
	out.Message = fmt.Sprintf("transfer probe ok rounds=%d size_mb=%d sha256=%s", req.Rounds, req.SizeMB, digest[:12])
	return SyncOK(out), nil
}

func writePatternedBlob(path string, size int64) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	const chunk = 64 << 10
	buf := make([]byte, chunk)
	var written int64
	for written < size {
		n := chunk
		if remain := size - written; int64(n) > remain {
			n = int(remain)
		}
		for i := 0; i < n; i++ {
			buf[i] = byte((written + int64(i)) % 251)
		}
		if _, err := f.Write(buf[:n]); err != nil {
			return err
		}
		written += int64(n)
	}
	return f.Close()
}

func putProbeBlob(ctx context.Context, client *http.Client, putURL, local, digest string, size int64) (tries int, err error) {
	return httputil.PutFileWithSHARetry(ctx, client, httputil.PutFileOptions{
		URL: putURL, Path: local, Digest: digest, Size: size,
		OnNotFound:  httputil.ProbeNotFound,
		SkipEchoSHA: true,
		// Historical probe classification: "sha256" only (not short/checksum).
		ChecksumBodyFrags: []string{"sha256"},
	})
}

func getProbeBlob(ctx context.Context, getURL, dest string) (tries int, err error) {
	// httputil already retries ≤3; count as MaxAttempts on success path.
	err = httputil.DownloadToFile(ctx, getURL, dest)
	tries = 1
	if err != nil {
		tries = transfer.MaxAttempts
	}
	return tries, err
}
