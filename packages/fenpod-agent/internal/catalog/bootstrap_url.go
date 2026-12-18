package catalog

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

func validateBootstrapURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fmt.Errorf("bootstrap URL is empty")
	}
	if os.Getenv("FENPOD_CATALOG_ALLOW_REMOTE_BOOTSTRAP") == "1" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("parse bootstrap url: %w", err)
	}
	if u.Scheme != "https" {
		return fmt.Errorf("bootstrap URL must use https (got %q)", u.Scheme)
	}
	host := strings.ToLower(u.Hostname())
	allowed := map[string]bool{
		"community.chocolatey.org": true,
		"get.scoop.sh":             true,
	}
	if !allowed[host] {
		return fmt.Errorf("bootstrap URL host %q not allowed (set FENPOD_CATALOG_ALLOW_REMOTE_BOOTSTRAP=1)", host)
	}
	return nil
}
