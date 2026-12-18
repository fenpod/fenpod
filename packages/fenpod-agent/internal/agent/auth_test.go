package agent_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/agent"
)

func TestLoadToken(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "token.txt")
	if err := os.WriteFile(path, []byte("  secret-token  \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tok, err := agent.LoadToken(path)
	if err != nil {
		t.Fatal(err)
	}
	if tok != "secret-token" {
		t.Fatalf("token=%q", tok)
	}
}

func TestLoadTokenEmpty(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "token.txt")
	if err := os.WriteFile(path, []byte("   "), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := agent.LoadToken(path); err == nil {
		t.Fatal("expected error for empty token")
	}
}

func TestBearerToken(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if agent.BearerToken(req) != "" {
		t.Fatal("expected empty")
	}
	req.Header.Set("Authorization", "Bearer abc")
	if agent.BearerToken(req) != "abc" {
		t.Fatalf("got %q", agent.BearerToken(req))
	}
	req.Header.Set("Authorization", "Basic abc")
	if agent.BearerToken(req) != "" {
		t.Fatal("expected empty for non-bearer")
	}
}

func TestConstantTimeEqual(t *testing.T) {
	if !agent.ConstantTimeEqual("same", "same") {
		t.Fatal("expected equal")
	}
	if agent.ConstantTimeEqual("a", "b") {
		t.Fatal("expected unequal")
	}
	if agent.ConstantTimeEqual("ab", "abc") {
		t.Fatal("expected unequal length")
	}
}

func TestAuthMiddlewareQueryToken(t *testing.T) {
	t.Setenv("FENPOD_AGENT_ALLOW_QUERY_TOKEN", "1")
	called := false
	h := agent.AuthMiddleware("expected", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	req := httptest.NewRequest(http.MethodGet, "/?token=expected", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !called {
		t.Fatalf("code=%d called=%v", rec.Code, called)
	}
}

func TestUIAuthMiddlewareRedirects(t *testing.T) {
	called := false
	h := agent.UIAuthMiddleware("secret", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	req := httptest.NewRequest(http.MethodGet, "/ui/jobs", nil)
	req.Header.Set("Accept", "text/html")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther || called {
		t.Fatalf("code=%d called=%v loc=%q", rec.Code, called, rec.Header().Get("Location"))
	}
	if rec.Header().Get("Location") != "/ui/login?next=/ui/jobs" {
		t.Fatalf("location=%q", rec.Header().Get("Location"))
	}
}

func TestUIAuthMiddlewareCookie(t *testing.T) {
	called := false
	h := agent.UIAuthMiddleware("secret", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	req := httptest.NewRequest(http.MethodGet, "/ui/", nil)
	req.AddCookie(&http.Cookie{Name: agent.AuthCookieName, Value: "secret"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !called {
		t.Fatalf("code=%d called=%v", rec.Code, called)
	}
}

func TestLoginHandlerSetsCookie(t *testing.T) {
	h := http.StripPrefix("/ui", agent.LoginHandler("secret"))
	req := httptest.NewRequest(http.MethodPost, "/ui/login", strings.NewReader("token=secret&next=%2Fui%2Fjobs"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("code=%d", rec.Code)
	}
	if rec.Header().Get("Location") != "/ui/jobs" {
		t.Fatalf("location=%q", rec.Header().Get("Location"))
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != agent.AuthCookieName {
		t.Fatalf("cookies=%v", cookies)
	}
}
