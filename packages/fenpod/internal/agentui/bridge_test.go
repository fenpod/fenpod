package agentui

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPageEscapes(t *testing.T) {
	p := string(Page("http://127.0.0.1:18080/", `tok"<x>`, "/ui/progress"))
	if !strings.Contains(p, `action="http://127.0.0.1:18080/ui/login"`) {
		t.Fatalf("action: %s", p)
	}
	if strings.Contains(p, `tok"<x>`) || !strings.Contains(p, "tok&#34;&lt;x&gt;") {
		t.Fatalf("token not escaped: %s", p)
	}
}

func TestNormalizeNext(t *testing.T) {
	for in, want := range map[string]string{"/ui": "/ui", "/ui/progress": "/ui/progress", "/v1/x": "/ui/", "": "/ui/"} {
		if got := NormalizeNext(in); got != want {
			t.Errorf("%q -> %q want %q", in, got, want)
		}
	}
}

func TestServeAnswersThenStops(t *testing.T) {
	url, done, err := Serve([]byte("hello"), 300*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(url, "http://127.0.0.1:") {
		t.Fatalf("url %s", url)
	}
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "hello" || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("%q %v", b, resp.Header)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("server did not stop after ttl")
	}
}
