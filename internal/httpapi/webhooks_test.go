package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/webhooks"
)

func TestWebhookRESTContracts(t *testing.T) {
	handler, db, workspaceID, token := testHandler(t)
	var tokenKey identity.APITokenID
	if err := db.QueryRow("SELECT id FROM api_tokens LIMIT 1").Scan(&tokenKey); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	base := "/api/v1/workspaces/" + workspaceID + "/webhooks"
	missingToken := serveAuthorized(handler, http.MethodPost, base,
		`{"name":"clients","url":"`+server.URL+`/hook","events":["client.created"]}`,
		token, nil)
	if missingToken.Code == http.StatusCreated {
		t.Fatalf("webhook creation accepted a missing token: %s", missingToken.Body.String())
	}
	created := serveAuthorized(handler, http.MethodPost, base,
		`{"name":"clients","url":"`+server.URL+`/hook","events":["client.created"],"tokenId":"`+tokenKey.String()+`"}`,
		token, nil)
	if created.Code != http.StatusCreated || !strings.Contains(created.Body.String(), `"secret"`) || created.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("webhook create = %d, %s", created.Code, created.Body.String())
	}
	var createdValue struct {
		ID     string `json:"id"`
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createdValue); err != nil || createdValue.ID == "" || createdValue.Secret == "" {
		t.Fatalf("webhook response = %+v, %v", createdValue, err)
	}
	if _, err := webhooks.ParseWebhookID(createdValue.ID); err != nil {
		t.Fatalf("webhook id %q is not a short ID: %v", createdValue.ID, err)
	}
	listed := serveAuthorized(handler, http.MethodGet, base, "", token, nil)
	if listed.Code != http.StatusOK || strings.Contains(listed.Body.String(), createdValue.Secret) {
		t.Fatalf("webhook list leaked secret: %d, %s", listed.Code, listed.Body.String())
	}
	rotated := serveAuthorized(handler, http.MethodPost, base+"/"+createdValue.ID+"/secret", "", token, nil)
	if rotated.Code != http.StatusOK || rotated.Header().Get("Cache-Control") != "no-store" || strings.Contains(rotated.Body.String(), createdValue.Secret) {
		t.Fatalf("webhook rotate = %d, %s", rotated.Code, rotated.Body.String())
	}
	var rotatedValue struct {
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(rotated.Body.Bytes(), &rotatedValue); err != nil || rotatedValue.Secret == "" || rotatedValue.Secret == createdValue.Secret {
		t.Fatalf("webhook rotation did not return a new secret: %v", err)
	}
	client := serveAuthorized(handler, http.MethodPost, "/api/v1/workspaces/"+workspaceID+"/clients",
		`{"displayName":"Webhook client"}`, token, nil)
	if client.Code != http.StatusCreated {
		t.Fatalf("webhook client = %d, %s", client.Code, client.Body.String())
	}
	deliveries := serveAuthorized(handler, http.MethodGet, base+"/"+createdValue.ID+"/deliveries", "", token, nil)
	if deliveries.Code != http.StatusOK || !strings.Contains(deliveries.Body.String(), `"status":"pending"`) {
		t.Fatalf("webhook deliveries = %d, %s", deliveries.Code, deliveries.Body.String())
	}
	deleted := serveAuthorized(handler, http.MethodDelete, base+"/"+createdValue.ID, "", token, nil)
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("webhook delete = %d, %s", deleted.Code, deleted.Body.String())
	}
}

// Integer keys and the old hex form are not webhook IDs: every webhook route
// answers them with the same not-found as a missing webhook.
func TestWebhookRoutesAnswerIntegerAndHexIDsAsNotFound(t *testing.T) {
	handler, _, workspaceID, token := testHandler(t)
	base := "/api/v1/workspaces/" + workspaceID + "/webhooks"
	for _, input := range []string{"1", strings.Repeat("a", 32)} {
		for _, call := range []struct {
			method, path string
		}{
			{http.MethodDelete, base + "/" + input},
			{http.MethodPost, base + "/" + input + "/secret"},
			{http.MethodGet, base + "/" + input + "/deliveries"},
		} {
			response := serveAuthorized(handler, call.method, call.path, "", token, nil)
			if response.Code != http.StatusNotFound {
				t.Fatalf("%s %s = %d, %s; want 404", call.method, call.path, response.Code, response.Body.String())
			}
		}
	}
}
