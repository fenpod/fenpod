package httputil

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

// ValidateFetchURL ensures rawURL is allowed under one of allowedBases.
// Loopback hosts are always permitted for tests. Set FENPOD_AGENT_ALLOW_REMOTE_FETCH=1 to disable checks.
func ValidateFetchURL(rawURL string, allowedBases ...string) error {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return fmt.Errorf("fetch URL is empty")
	}
	if os.Getenv("FENPOD_AGENT_ALLOW_REMOTE_FETCH") == "1" {
		return nil
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("parse fetch url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("fetch URL must use http(s) (got %q)", u.Scheme)
	}
	if isLoopbackHost(u.Hostname()) {
		return nil
	}
	for _, base := range allowedBases {
		base = strings.TrimSpace(base)
		if base == "" {
			continue
		}
		b, err := url.Parse(base)
		if err != nil {
			continue
		}
		if fetchHostMatches(u, b) {
			return nil
		}
	}
	return fmt.Errorf(
		"fetch URL host %q not allowed (configure artifact HTTP base or FENPOD_AGENT_ALLOW_REMOTE_FETCH=1)",
		u.Hostname(),
	)
}

func isLoopbackHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func fetchHostMatches(u, base *url.URL) bool {
	if !strings.EqualFold(u.Hostname(), base.Hostname()) {
		return false
	}
	uPort := u.Port()
	bPort := base.Port()
	if uPort == "" {
		uPort = defaultPort(u.Scheme)
	}
	if bPort == "" {
		bPort = defaultPort(base.Scheme)
	}
	return uPort == bPort
}

func defaultPort(scheme string) string {
	if scheme == "https" {
		return "443"
	}
	return "80"
}
