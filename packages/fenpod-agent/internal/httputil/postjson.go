package httputil

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"time"
)

// PostJSON POSTs body to url and requires HTTP 200.
func PostJSON(url string, body []byte, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("POST %s returned %d: %s", url, resp.StatusCode, string(b))
	}
	return nil
}
