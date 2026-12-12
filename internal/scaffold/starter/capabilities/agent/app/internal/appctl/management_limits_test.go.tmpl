package appctl

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestManagementLimitsSetUsesReviewedRevision(t *testing.T) {
	for _, conflict := range []bool{false, true} {
		t.Run(map[bool]string{false: "update", true: "stale"}[conflict], func(t *testing.T) {
			var methods []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				methods = append(methods, r.Method)
				path := "/api/v1/workspaces/2345/managed-workspaces/6789/limits"
				if r.Method == http.MethodGet {
					path += "/revision"
				}
				if r.URL.Path != path || r.Header.Get("Authorization") != "Bearer credential" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				switch r.Method {
				case http.MethodGet:
					_, _ = w.Write([]byte(`{"revision":7}`))
				case http.MethodPut:
					var body map[string]json.RawMessage
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || string(body["expectedRevision"]) != "7" || string(body["descendants"]) != "null" || string(body["memberships"]) != "2" || body["clients"] != nil || body["retainedBytes"] != nil {
						t.Errorf("incorrect limits body: %v, %v", body, err)
					}
					if conflict {
						w.WriteHeader(http.StatusConflict)
						_, _ = w.Write([]byte(`{"type":"managed-limits-stale","detail":"The managed workspace limits changed. Review the current state."}`))
					} else {
						w.WriteHeader(http.StatusNoContent)
					}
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
			code := Run([]string{"management", "limits-set", "--workspace", "2345", "--target", "6789", "--limits", `{"descendants":null,"memberships":2}`, "--expected-revision", "7", "--confirm"}, env, &out, &stderr)
			if len(methods) != 1 || methods[0] != http.MethodPut {
				t.Fatalf("requests: %v", methods)
			}
			if conflict {
				if code != 4 || !strings.Contains(stderr.String(), "Review the current state") {
					t.Fatalf("stale update: code=%d stderr=%s", code, stderr.String())
				}
			} else if code != 0 || !strings.Contains(out.String(), `"processed":true`) {
				t.Fatalf("update: code=%d stdout=%s stderr=%s", code, out.String(), stderr.String())
			}
		})
	}
}

func TestManagementLimitsRevision(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/workspaces/2345/managed-workspaces/6789/limits/revision" || r.Header.Get("Authorization") != "Bearer credential" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"revision":0}`))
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
	code := Run([]string{"management", "limits-revision", "--workspace", "2345", "--target", "6789"}, env, &out, &stderr)
	if code != 0 || calls != 1 || !strings.Contains(out.String(), `"revision":0`) {
		t.Fatalf("revision: code=%d calls=%d stdout=%s stderr=%s", code, calls, out.String(), stderr.String())
	}
}

func TestManagementLimitsSetRequiresRevision(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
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
	for _, revision := range [][]string{nil, {"--expected-revision", "-1"}} {
		var out, stderr bytes.Buffer
		args := []string{"management", "limits-set", "--workspace", "2345", "--target", "6789", "--limits", `{"descendants":null,"memberships":2}`, "--confirm"}
		code := Run(append(args, revision...), env, &out, &stderr)
		if code != 2 || calls != 0 || !strings.Contains(stderr.String(), "--expected-revision") {
			t.Fatalf("invalid revision: code=%d calls=%d stderr=%s", code, calls, stderr.String())
		}
	}
}
