package agent_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestV1ErrorsAreJSON(t *testing.T) {
	ts, base, _ := testServer(t)
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodGet, base+"/v1/info", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type %q want application/json", ct)
	}
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["error"] == "" {
		t.Fatalf("missing error field: %#v", body)
	}
}

func TestV1NotFoundJSON(t *testing.T) {
	ts, base, _ := testServer(t)
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodGet, base+"/v1/missing", nil)
	req.Header.Set("Authorization", authHeader("test-token-secret"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["error"] != "not found" {
		t.Fatalf("error=%q", body["error"])
	}
}
