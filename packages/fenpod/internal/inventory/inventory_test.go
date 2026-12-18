package inventory

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
)

func TestCollectViaAgent(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true, "mode": "sync",
			"data": map[string]any{
				"programs": []any{map[string]any{"name": "Git"}},
			},
		})
	}))
	t.Cleanup(ts.Close)
	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: time.Second}
	res := Collect(Options{Client: &c})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	if FormatSummary(res) == "" {
		t.Fatal("empty summary")
	}
}
