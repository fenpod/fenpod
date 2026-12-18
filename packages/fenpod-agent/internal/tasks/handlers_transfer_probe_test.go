package tasks_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/jobs"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/tasks"
	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
)

func TestTransferProbeRoundTrip(t *testing.T) {
	transfer.TestingZeroBackoff(t)
	var mu sync.Mutex
	store := map[string][]byte{}
	digests := map[string]string{}
	var getHits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/probe/") {
			http.NotFound(w, r)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/probe/")
		switch r.Method {
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			want := transfer.NormalizeSHA(r.Header.Get(transfer.HeaderSHA256))
			sum := sha256.Sum256(body)
			got := hex.EncodeToString(sum[:])
			if want != "" && want != got {
				http.Error(w, "sha256 mismatch", http.StatusBadRequest)
				return
			}
			mu.Lock()
			store[name] = append([]byte(nil), body...)
			digests[name] = got
			mu.Unlock()
			w.Header().Set(transfer.HeaderSHA256, got)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "sha256": got})
		case http.MethodGet, http.MethodHead:
			mu.Lock()
			getHits++
			body, ok := store[name]
			dig := digests[name]
			truncate := getHits == 1
			mu.Unlock()
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.Header().Set(transfer.HeaderSHA256, dig)
			if r.Method == http.MethodHead {
				return
			}
			if truncate {
				_, _ = w.Write(body[:len(body)/4])
				return
			}
			_, _ = w.Write(body)
		default:
			http.Error(w, "method", http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	ex := tasks.NewExecutor(tasks.ExecutorConfig{
		Jobs:             jobs.NewManager(""),
		Allowed:          tasks.DefaultAllowedTasks,
		Workdir:          dir,
		ArtifactHTTPBase: srv.URL,
	})
	payload, _ := json.Marshal(map[string]any{
		"size_mb": 1,
		"rounds":  1,
		"name":    "probe.bin",
	})
	res, err := ex.Run(context.Background(), "fenpod.transfer-probe", payload)
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("result: %#v data=%s", res, string(res.Data))
	}
	if getHits < 2 {
		t.Fatalf("expected truncated GET then retry, hits=%d", getHits)
	}
}

func TestTransferProbeAllowed(t *testing.T) {
	if !tasks.Allowed("fenpod.transfer-probe", tasks.DefaultAllowedTasks) {
		t.Fatal("fenpod.transfer-probe not allowed")
	}
}
