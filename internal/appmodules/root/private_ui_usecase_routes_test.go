package root

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestClientBulkArchiveUseCaseOnPrivateUI(t *testing.T) {
	f := newClientAuthorizationFixture(t, identity.Owner, false)
	path := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/clients/bulk-archive", f.a.id)
	body := fmt.Sprintf(`{"items":[{"clientId":%q}]}`, f.a.client.String())

	request := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	request.Header.Set("Authorization", "Bearer matrix-service-secret")
	request.Header.Set("Origin", "https://matrix.example")
	request.Header.Set("X-CSRF-Token", f.actor.csrf)
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: "session", Value: f.actor.cookies[0].Value})
	response := httptest.NewRecorder()
	f.app.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("bulk archive status = %d, body = %s", response.Code, response.Body.String())
	}
	var payload struct {
		Data struct {
			Mode  string `json:"mode"`
			Items []struct {
				Status string `json:"status"`
				Result *struct {
					Data struct {
						Status string `json:"status"`
					} `json:"data"`
				} `json:"result"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Data.Mode != "partial" || len(payload.Data.Items) != 1 || payload.Data.Items[0].Status != "archived" {
		t.Fatalf("bulk archive response = %+v", payload.Data)
	}
	if response.Header().Get("Cache-Control") != "private, no-store" || response.Header().Get("X-Request-ID") == "" {
		t.Fatalf("response headers = %v", response.Header())
	}

	noCredential := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	noCredential.AddCookie(&http.Cookie{Name: "session", Value: f.actor.cookies[0].Value})
	noCredentialResponse := httptest.NewRecorder()
	f.app.Handler.ServeHTTP(noCredentialResponse, noCredential)
	if noCredentialResponse.Code != http.StatusUnauthorized || !bytes.Contains(noCredentialResponse.Body.Bytes(), []byte("service-authentication-required")) {
		t.Fatalf("missing service credential status = %d body = %s", noCredentialResponse.Code, noCredentialResponse.Body.String())
	}

	badOrigin := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	badOrigin.Header.Set("Authorization", "Bearer matrix-service-secret")
	badOrigin.Header.Set("Origin", "https://attacker.example")
	badOrigin.Header.Set("X-CSRF-Token", f.actor.csrf)
	badOrigin.AddCookie(&http.Cookie{Name: "session", Value: f.actor.cookies[0].Value})
	badOriginResponse := httptest.NewRecorder()
	f.app.Handler.ServeHTTP(badOriginResponse, badOrigin)
	if badOriginResponse.Code != http.StatusForbidden || !bytes.Contains(badOriginResponse.Body.Bytes(), []byte("origin-forbidden")) {
		t.Fatalf("bad origin status = %d body = %s", badOriginResponse.Code, badOriginResponse.Body.String())
	}

	noCSRF := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	noCSRF.Header.Set("Authorization", "Bearer matrix-service-secret")
	noCSRF.Header.Set("Origin", "https://matrix.example")
	noCSRF.AddCookie(&http.Cookie{Name: "session", Value: f.actor.cookies[0].Value})
	noCSRFResponse := httptest.NewRecorder()
	f.app.Handler.ServeHTTP(noCSRFResponse, noCSRF)
	if noCSRFResponse.Code != http.StatusForbidden || !bytes.Contains(noCSRFResponse.Body.Bytes(), []byte("csrf-invalid")) {
		t.Fatalf("missing csrf status = %d body = %s", noCSRFResponse.Code, noCSRFResponse.Body.String())
	}

	viewer := newClientAuthorizationFixture(t, identity.Viewer, false)
	viewerPath := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/clients/bulk-archive", viewer.a.id)
	viewerBody := fmt.Sprintf(`{"items":[{"clientId":%q}]}`, viewer.a.client.String())
	viewerRequest := httptest.NewRequest(http.MethodPost, viewerPath, bytes.NewBufferString(viewerBody))
	viewerRequest.Header.Set("Authorization", "Bearer matrix-service-secret")
	viewerRequest.Header.Set("Origin", "https://matrix.example")
	viewerRequest.Header.Set("X-CSRF-Token", viewer.actor.csrf)
	viewerRequest.AddCookie(&http.Cookie{Name: "session", Value: viewer.actor.cookies[0].Value})
	viewerResponse := httptest.NewRecorder()
	viewer.app.Handler.ServeHTTP(viewerResponse, viewerRequest)
	if viewerResponse.Code != http.StatusForbidden || !bytes.Contains(viewerResponse.Body.Bytes(), []byte("forbidden")) {
		t.Fatalf("viewer bulk archive status = %d body = %s", viewerResponse.Code, viewerResponse.Body.String())
	}
}
