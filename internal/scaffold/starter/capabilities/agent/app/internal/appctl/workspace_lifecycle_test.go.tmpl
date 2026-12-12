package appctl

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWorkspaceLifecycleCommands(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer credential" {
			t.Error("missing credential")
		}
		switch calls {
		case 1:
			if r.Method != http.MethodGet || r.URL.Path != "/api/v1/workspaces/2345/deletion" {
				t.Errorf("preview: %s %s", r.Method, r.URL.Path)
			}
			_, _ = w.Write([]byte(`{"consequenceToken":"reviewed"}`))
		case 2:
			var input map[string]string
			if r.Method != http.MethodPut || json.NewDecoder(r.Body).Decode(&input) != nil || input["consequenceToken"] != "reviewed" || input["at"] != "2030-01-02T03:04:05Z" {
				t.Errorf("schedule: %s %+v", r.Method, input)
			}
			w.WriteHeader(http.StatusNoContent)
		case 3:
			if r.Method != http.MethodGet || r.URL.Path != "/api/v1/recoverable-workspaces" {
				t.Errorf("recovery list: %s %s", r.Method, r.URL.Path)
			}
			_, _ = w.Write([]byte(`{"workspaces":[]}`))
		case 4:
			if r.Method != http.MethodPost || r.URL.Path != "/api/v1/recoverable-workspaces/2345/restore" {
				t.Errorf("restore: %s %s", r.Method, r.URL.Path)
			}
			w.WriteHeader(http.StatusNoContent)
		}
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
	run := func(args ...string) int { out.Reset(); stderr.Reset(); return Run(args, env, &out, &stderr) }
	if run("workspace", "deletion-preview", "--workspace", "2345") != 0 {
		t.Fatal(stderr.String())
	}
	if run("workspace", "deletion-schedule", "--workspace", "2345", "--at", "2030-01-02T03:04:05Z", "--preview-token", "reviewed") == 0 || calls != 1 {
		t.Fatal("unconfirmed deletion was sent")
	}
	if run("workspace", "deletion-schedule", "--workspace", "2345", "--at", "2030-01-02T03:04:05Z", "--preview-token", "reviewed", "--confirm") != 0 {
		t.Fatal(stderr.String())
	}
	if run("workspace", "recoverable") != 0 {
		t.Fatal(stderr.String())
	}
	if run("workspace", "restore", "--workspace", "2345", "--confirm") != 0 {
		t.Fatal(stderr.String())
	}
}
