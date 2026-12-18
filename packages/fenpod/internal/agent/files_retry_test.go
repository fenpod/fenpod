package agent

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWriteFileRetrySharingViolationThenOK(t *testing.T) {
	var puts atomic.Int32
	var deletes atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodDelete:
			deletes.Add(1)
			w.WriteHeader(http.StatusNoContent)
		case http.MethodPut:
			n := puts.Add(1)
			if n < 3 {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`The process cannot access the file because it is being used by another process.`))
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)

	c := Client{BaseURL: ts.URL, Token: "tok"}
	err := c.WriteFileRetry(`C:\ProgramData\fenpod\catalog-staging\vc_redist.x64.exe`, []byte("MZ"), time.Second, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if puts.Load() < 3 {
		t.Fatalf("puts=%d", puts.Load())
	}
	if deletes.Load() < 3 {
		t.Fatalf("deletes=%d", deletes.Load())
	}
}

func TestWriteFileRetryNonRetryable(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("disk full"))
	}))
	t.Cleanup(ts.Close)

	c := Client{BaseURL: ts.URL, Token: "tok"}
	err := c.WriteFileRetry(`C:\tmp\a.exe`, []byte("x"), time.Second, 2*time.Second)
	if err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("%v", err)
	}
}
