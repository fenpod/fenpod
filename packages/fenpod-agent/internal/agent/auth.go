package agent

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	AuthCookieName = "fenpod_agent_token"
	authCookiePath = "/ui/"
	authCookieMax  = 7 * 24 * time.Hour
)

// LoadToken reads the bearer token from the configured token file.
func LoadToken(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read token file: %w", err)
	}
	token := strings.TrimSpace(string(data))
	if token == "" {
		return "", fmt.Errorf("token file is empty: %s", path)
	}
	return token, nil
}

// ConstantTimeEqual compares two tokens in constant time.
func ConstantTimeEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// BearerToken extracts the token from an Authorization header.
func BearerToken(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if auth == "" {
		return ""
	}
	const prefix = "Bearer "
	if !strings.HasPrefix(auth, prefix) {
		return ""
	}
	return strings.TrimSpace(auth[len(prefix):])
}

// AuthTokenFromRequest reads bearer auth, optional query token, or UI session cookie.
func AuthTokenFromRequest(r *http.Request) string {
	if got := BearerToken(r); got != "" {
		return got
	}
	if os.Getenv("FENPOD_AGENT_ALLOW_QUERY_TOKEN") == "1" {
		if got := strings.TrimSpace(r.URL.Query().Get("token")); got != "" {
			return got
		}
	}
	if c, err := r.Cookie(AuthCookieName); err == nil {
		return strings.TrimSpace(c.Value)
	}
	return ""
}

// SetAuthCookie stores a validated token for browser UI navigation.
func SetAuthCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     AuthCookieName,
		Value:    token,
		Path:     authCookiePath,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(authCookieMax.Seconds()),
	})
}

// ClearAuthCookie removes the browser UI session.
func ClearAuthCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     AuthCookieName,
		Value:    "",
		Path:     authCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// AuthMiddleware rejects API requests without a valid bearer token (no cookie).
func AuthMiddleware(expected string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := BearerToken(r)
		if got == "" && os.Getenv("FENPOD_AGENT_ALLOW_QUERY_TOKEN") == "1" {
			got = strings.TrimSpace(r.URL.Query().Get("token"))
		}
		if !ConstantTimeEqual(got, expected) {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// UIAuthMiddleware gates the HTML debug UI; redirects browsers to /ui/login when unauthenticated.
func UIAuthMiddleware(expected string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := AuthTokenFromRequest(r)
		if !ConstantTimeEqual(got, expected) {
			if r.Method == http.MethodGet && wantsHTML(r) {
				nextPath := r.URL.Path
				if r.URL.RawQuery != "" {
					nextPath += "?" + r.URL.RawQuery
				}
				http.Redirect(w, r, "/ui/login?next="+urlQueryEscape(nextPath), http.StatusSeeOther)
				return
			}
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func wantsHTML(r *http.Request) bool {
	accept := r.Header.Get("Accept")
	if accept == "" {
		return true
	}
	return strings.Contains(accept, "text/html") || strings.Contains(accept, "*/*")
}

func urlQueryEscape(s string) string {
	// net/url.QueryEscape encodes / which breaks next= paths; encode minimally for redirect target.
	var b strings.Builder
	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
		case r == '-' || r == '_' || r == '.' || r == '~' || r == '/' || r == '?' || r == '&' || r == '=':
			b.WriteRune(r)
		default:
			b.WriteString(fmt.Sprintf("%%%02X", r))
		}
	}
	return b.String()
}
