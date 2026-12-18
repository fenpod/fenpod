package guestlogs

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
)

func TestTailText(t *testing.T) {
	in := "a\nb\nc\nd\ne"
	if got := TailText(in, 2); got != "d\ne" {
		t.Fatalf("%q", got)
	}
}

func TestFetchAllViaAgent(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if strings.Contains(r.URL.Path, "install-catalog-plan") {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("line1\nCatalog plan complete\n"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(ts.Close)
	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: time.Second}
	res := Fetch(Options{Client: &c, All: true, Lines: 10})
	if !res.OK || !strings.Contains(res.Text, "Catalog plan complete") {
		t.Fatalf("%+v", res)
	}
}

func TestListKnownLogs(t *testing.T) {
	res := Fetch(Options{List: true})
	if !res.OK || len(res.Paths) < 3 {
		t.Fatalf("%+v", res)
	}
}
