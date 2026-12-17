package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestHTTPDispatcherSendsOnlyOpaqueReferencesAndTreatsFailureOutcomeHonestly(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	dispatcher := NewHTTPDispatcher(server.URL, "worker-service-secret")
	err := dispatcher.Dispatch(context.Background(), DispatchRequest{
		WorkspaceID: identity.WorkspaceID(1), ConversationID: 2, RunID: 3,
		StartIntentID: "intent-3", DelegationSecret: "one-time-delegation",
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/runs" || gotAuth != "Bearer worker-service-secret" {
		t.Fatalf("worker request path=%q auth=%q", gotPath, gotAuth)
	}
	if gotBody["delegationSecret"] != "one-time-delegation" || gotBody["workspaceId"] != float64(1) || gotBody["runId"] != float64(3) || gotBody["startIntentId"] != "intent-3" {
		t.Fatalf("dispatch body = %+v", gotBody)
	}
	raw, _ := json.Marshal(gotBody)
	for _, forbidden := range []string{"prompt", "content", "apiKey", "sk-"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("dispatch body included sensitive key %q: %s", forbidden, raw)
		}
	}

	ambiguous := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer ambiguous.Close()
	err = NewHTTPDispatcher(ambiguous.URL, "worker-secret").Dispatch(context.Background(), DispatchRequest{WorkspaceID: 1, ConversationID: 2, RunID: 3, StartIntentID: "i", DelegationSecret: "d"})
	var typed *DispatchError
	if !errors.As(err, &typed) || !typed.Ambiguous || typed.Code != "dispatch_unknown" {
		t.Fatalf("503 dispatch err = %#v", err)
	}
	rejected := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad", http.StatusBadRequest)
	}))
	defer rejected.Close()
	err = NewHTTPDispatcher(rejected.URL, "worker-secret").Dispatch(context.Background(), DispatchRequest{WorkspaceID: 1, ConversationID: 2, RunID: 3, StartIntentID: "i", DelegationSecret: "d"})
	if !errors.As(err, &typed) || typed.Ambiguous || typed.Code != "dispatch_rejected" {
		t.Fatalf("400 dispatch err = %#v", err)
	}
}
