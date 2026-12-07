package appctl

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestManagementPresetCommands(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/api/v1/workspaces/2345/management/presets" || r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer credential" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var body struct {
			Name     string `json:"name"`
			Controls struct {
				Descendants struct {
					Action string `json:"action"`
					Value  int    `json:"value"`
				} `json:"descendants"`
				RetainedBytes struct {
					Action string `json:"action"`
					Value  int    `json:"value"`
				} `json:"retainedBytes"`
			} `json:"controls"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Name != "Small" || body.Controls.Descendants.Action != "set" || body.Controls.Descendants.Value != 0 || body.Controls.RetainedBytes.Action != "set" || body.Controls.RetainedBytes.Value != 0 {
			t.Errorf("incorrect preset snapshot: %+v, %v", body, err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"6789"}`))
	}))
	defer server.Close()
	env := func(key string) string {
		switch key {
		case "APPCTL_BASE_URL":
			return server.URL
		case "APPCTL_TOKEN":
			return "credential"
		}
		return ""
	}
	var out, stderr bytes.Buffer
	args := []string{"management", "presets-save", "--workspace", "2345", "--snapshot", `{"name":"Small","controls":{"descendants":{"action":"set","value":0},"retainedBytes":{"action":"set","value":0}}}`}
	if code := Run(args, env, &out, &stderr); code == 0 || calls != 0 {
		t.Fatal("unconfirmed preset was sent")
	}
	if code := Run(append(args, "--confirm"), env, &out, &stderr); code != 0 || calls != 1 {
		t.Fatalf("save failed: %s", stderr.String())
	}
}

func TestManagementPresetPreviewAndApply(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body struct {
			Controls    map[string]map[string]string `json:"controls"`
			ReviewToken string                       `json:"reviewToken"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Controls["clients"]["action"] != "reset" {
			t.Errorf("incorrect controls: %+v, %v", body, err)
		}
		if calls == 1 {
			if r.URL.Path != "/api/v1/workspaces/2345/managed-workspaces/6789/preset/preview" {
				t.Errorf("incorrect preview path: %s", r.URL.Path)
			}
			_, _ = w.Write([]byte(`{"reviewToken":"reviewed"}`))
		} else {
			if r.URL.Path != "/api/v1/workspaces/2345/managed-workspaces/6789/preset/apply" || body.ReviewToken != "reviewed" {
				t.Errorf("incorrect apply request: %s %+v", r.URL.Path, body)
			}
			_, _ = w.Write([]byte(`{"status":"approval_requested"}`))
		}
	}))
	defer server.Close()
	env := func(key string) string {
		switch key {
		case "APPCTL_BASE_URL":
			return server.URL
		case "APPCTL_TOKEN":
			return "credential"
		}
		return ""
	}
	var out, stderr bytes.Buffer
	preview := []string{"management", "preset-preview", "--workspace", "2345", "--target", "6789", "--controls", `{"clients":{"action":"reset"}}`}
	if code := Run(preview, env, &out, &stderr); code != 0 || calls != 1 {
		t.Fatalf("preview failed: %s", stderr.String())
	}
	apply := []string{"management", "preset-apply", "--workspace", "2345", "--target", "6789", "--controls", `{"clients":{"action":"reset"}}`, "--review-token", "reviewed"}
	if code := Run(apply, env, &out, &stderr); code == 0 || calls != 1 {
		t.Fatal("unconfirmed apply was sent")
	}
	if code := Run(append(apply, "--confirm"), env, &out, &stderr); code != 0 || calls != 2 {
		t.Fatalf("apply failed: %s", stderr.String())
	}
}
