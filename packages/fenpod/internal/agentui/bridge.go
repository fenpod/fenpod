// Package agentui opens the guest fenpod-agent debug UI in a host browser, signing in
// with the per-VM token through a short-lived loopback page (no manual token paste).
package agentui

import (
	"fmt"
	"html"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Page returns an HTML page that POSTs token and next to <base>/ui/login.
func Page(base, token, next string) []byte {
	action := html.EscapeString(strings.TrimRight(base, "/") + "/ui/login")
	return []byte(fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"/><title>Fenpod agent sign-in…</title></head>
<body>
<p>Signing in to fenpod-agent…</p>
<form id="f" method="post" action="%s">
  <input type="hidden" name="token" value="%s"/>
  <input type="hidden" name="next" value="%s"/>
</form>
<script>document.getElementById("f").submit();</script>
</body>
</html>
`, action, html.EscapeString(token), html.EscapeString(next)))
}

// NormalizeNext keeps the landing path under /ui/.
func NormalizeNext(next string) string {
	if next == "/ui" || strings.HasPrefix(next, "/ui/") {
		return next
	}
	return "/ui/"
}

// Serve starts a loopback server answering every GET with page until ttl elapses.
// It returns the URL and a channel closed when the server has stopped.
func Serve(page []byte, ttl time.Duration) (string, <-chan struct{}, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(page)
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}
	done := make(chan struct{})
	go func() {
		_ = srv.Serve(ln)
		close(done)
	}()
	time.AfterFunc(ttl, func() { _ = srv.Close() })
	return "http://" + ln.Addr().String() + "/", done, nil
}

// OpenBrowser opens url with the platform's default browser.
func OpenBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}
