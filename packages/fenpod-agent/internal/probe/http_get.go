package probe

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type httpGetCheck struct {
	URL          string
	Status       int // default 200
	BodyContains string
	MinBodyBytes int
	Headers      map[string]string
	Timeout      time.Duration // per request; default 30s
	Wait         time.Duration // keep retrying until the check passes; 0 = single attempt
}

const httpGetRetryInterval = 2 * time.Second

// evalHTTPGetWait runs the check, retrying until it passes or Wait elapses.
func evalHTTPGetWait(c httpGetCheck) (bool, string) {
	deadline := time.Now().Add(c.Wait)
	attempts := 0
	for {
		attempts++
		ok, detail := evalHTTPGetOnce(c)
		if ok || c.Wait <= 0 || !time.Now().Add(httpGetRetryInterval).Before(deadline) {
			if attempts > 1 {
				detail = fmt.Sprintf("%s (attempt %d)", detail, attempts)
			}
			return ok, detail
		}
		time.Sleep(httpGetRetryInterval)
	}
}

func evalHTTPGetOnce(c httpGetCheck) (bool, string) {
	status := c.Status
	if status == 0 {
		status = http.StatusOK
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	req, err := http.NewRequest(http.MethodGet, c.URL, nil)
	if err != nil {
		return false, err.Error()
	}
	for k, v := range c.Headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{
		Timeout: timeout,
		// Report the first response: a redirect is an answer, not something to follow.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err.Error()
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != status {
		return false, fmt.Sprintf("status=%d want %d", resp.StatusCode, status)
	}
	if c.BodyContains != "" && !strings.Contains(string(body), c.BodyContains) {
		return false, fmt.Sprintf("status=%d body missing %q", resp.StatusCode, c.BodyContains)
	}
	if c.MinBodyBytes > 0 && len(body) < c.MinBodyBytes {
		return false, fmt.Sprintf("bytes=%d want >=%d", len(body), c.MinBodyBytes)
	}
	return true, fmt.Sprintf("status=%d bytes=%d", resp.StatusCode, len(body))
}
