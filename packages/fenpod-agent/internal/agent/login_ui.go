package agent

import (
	"embed"
	"html/template"
	"net/http"
	"strings"
)

//go:embed login_ui.html
var loginUIHTML embed.FS

type loginPage struct {
	LoginError string
	NextPath   string
}

// LoginHandler serves browser sign-in for the debug UI (public; sets session cookie).
func LoginHandler(expectedToken string) http.Handler {
	tmpl := template.Must(template.ParseFS(loginUIHTML, "login_ui.html"))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := normalizeLoginPath(r.URL.Path)
		switch {
		case path == "/login" && r.Method == http.MethodGet:
			showLoginPage(w, tmpl, "", safeUINext(r.URL.Query().Get("next")))
		case path == "/login" && r.Method == http.MethodPost:
			handleLoginPost(w, r, tmpl, expectedToken)
		case path == "/logout":
			ClearAuthCookie(w)
			http.Redirect(w, r, "/ui/login", http.StatusSeeOther)
		default:
			http.NotFound(w, r)
		}
	})
}

func showLoginPage(w http.ResponseWriter, tmpl *template.Template, errMsg, next string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.Execute(w, loginPage{LoginError: errMsg, NextPath: next}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func handleLoginPost(w http.ResponseWriter, r *http.Request, tmpl *template.Template, expectedToken string) {
	if err := r.ParseForm(); err != nil {
		showLoginPage(w, tmpl, "Invalid form submission.", "/ui/")
		return
	}
	token := strings.TrimSpace(r.FormValue("token"))
	next := safeUINext(r.FormValue("next"))
	if !ConstantTimeEqual(token, expectedToken) {
		showLoginPage(w, tmpl, "Invalid token.", next)
		return
	}
	SetAuthCookie(w, token)
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func safeUINext(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "/ui/") {
		return "/ui/"
	}
	return raw
}

func normalizeLoginPath(raw string) string {
	path := strings.TrimSuffix(raw, "/")
	if strings.HasPrefix(path, "/ui/") {
		path = strings.TrimPrefix(path, "/ui")
	} else if path == "/ui" {
		path = ""
	}
	if path == "" {
		return "/"
	}
	return path
}
