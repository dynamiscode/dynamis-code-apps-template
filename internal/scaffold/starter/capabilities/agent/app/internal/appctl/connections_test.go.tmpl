package appctl

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConnectionsReviewAndChange(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/api/v1/workspaces/2345/managed-workspaces/6789/connection" || r.Header.Get("Authorization") != "Bearer credential" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if calls == 1 {
			if r.Method != http.MethodGet {
				t.Errorf("review method: %s", r.Method)
			}
			_, _ = w.Write([]byte(`{"reviewToken":"opaque"}`))
			return
		}
		if r.Method != http.MethodDelete {
			t.Errorf("change method: %s", r.Method)
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["reviewToken"] != "opaque" {
			t.Errorf("review token missing: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	env := func(key string) string {
		if key == "APPCTL_BASE_URL" {
			return server.URL
		}
		if key == "APPCTL_TOKEN" {
			return "credential"
		}
		return ""
	}
	var out, stderr bytes.Buffer
	if code := Run([]string{"connections", "review", "--workspace", "2345", "--target", "6789"}, env, &out, &stderr); code != 0 {
		t.Fatalf("review: %s", stderr.String())
	}
	if code := Run([]string{"connections", "remove", "--workspace", "2345", "--target", "6789", "--review-token", "opaque"}, env, &out, &stderr); code == 0 || calls != 1 {
		t.Fatal("unconfirmed change sent")
	}
	if code := Run([]string{"connections", "remove", "--workspace", "2345", "--target", "6789", "--review-token", "opaque", "--confirm"}, env, &out, &stderr); code != 0 || calls != 2 {
		t.Fatalf("remove: %s", stderr.String())
	}
}
