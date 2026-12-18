package agent_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestV1RouteTableInfo(t *testing.T) {
	ts, base, _ := testServer(t)
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodGet, base+"/v1/info", nil)
	req.Header.Set("Authorization", authHeader("test-token-secret"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

func TestV1RouteTableNotFound(t *testing.T) {
	ts, base, _ := testServer(t)
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodGet, base+"/v1/does-not-exist", nil)
	req.Header.Set("Authorization", authHeader("test-token-secret"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status %d want 404", resp.StatusCode)
	}
}

func TestV1RouteTableWrongMethodReturns405(t *testing.T) {
	ts, base, _ := testServer(t)
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodPost, base+"/v1/info", nil)
	req.Header.Set("Authorization", authHeader("test-token-secret"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("status %d want 405 for wrong method", resp.StatusCode)
	}
}

func TestV1RouteTableFilesWrongMethodReturns405(t *testing.T) {
	ts, base, _ := testServer(t)
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodPost, base+"/v1/files/x", nil)
	req.Header.Set("Authorization", authHeader("test-token-secret"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("status %d want 405", resp.StatusCode)
	}
}

func TestV1RouteTableLogsList(t *testing.T) {
	ts, base, _ := testServer(t)
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodGet, base+"/v1/logs", nil)
	req.Header.Set("Authorization", authHeader("test-token-secret"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

func TestV1RouteTableRebootBadJSON(t *testing.T) {
	ts, base, _ := testServer(t)
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodPost, base+"/v1/reboot", strings.NewReader("{bad"))
	req.Header.Set("Authorization", authHeader("test-token-secret"))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d want 400", resp.StatusCode)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
}
