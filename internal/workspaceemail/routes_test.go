package workspaceemail

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
)

func workspaceEmailRouteMux(t *testing.T, service *Service, owner identity.Principal) *http.ServeMux {
	t.Helper()
	registry, kernel := workspaceEmailKernel(t, service)
	adapter, err := httpadapter.New(registry, kernel, usecases.SurfacePrivateUI, usecases.Exposure{},
		func(*http.Request) (httpadapter.Authentication, error) {
			return httpadapter.Authentication{
				Actor: owner, WorkspaceID: owner.WorkspaceID,
				PrincipalKind: usecases.PrincipalUser, RequestID: "ws-email-route",
			}, nil
		},
		httpadapter.WithResponseTransform(func(response usecases.Response) any { return response.Data }),
	)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := adapter.Register(mux); err != nil {
		t.Fatal(err)
	}
	return mux
}

func TestWorkspaceEmailRoutesMatchLegacyRawShapeAndMaskSecrets(t *testing.T) {
	service, _, owner, _ := testService(t, nil)
	mux := workspaceEmailRouteMux(t, service, owner)
	path := "/_internal/ui/v1/workspaces/" + strconv.FormatInt(int64(owner.WorkspaceID), 10) + "/settings/email"

	get := httptest.NewRecorder()
	mux.ServeHTTP(get, httptest.NewRequest(http.MethodGet, path, nil))
	if get.Code != http.StatusOK {
		t.Fatalf("GET %s = %d: %s", path, get.Code, get.Body.String())
	}
	var before map[string]any
	if err := json.Unmarshal(get.Body.Bytes(), &before); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"workspaceId", "workspaceName", "role", "canRead", "canUpdate", "configured", "provider", "senderAddress", "senderName", "host", "port", "username", "passwordSet", "accountTokenSet", "resendWebhookURL", "resendWebhookSecretSet", "senderDomainStatus", "effective"} {
		if _, ok := before[key]; !ok {
			t.Fatalf("GET response missing %q: %s", key, get.Body.String())
		}
	}
	if _, wrapped := before["data"]; wrapped {
		t.Fatalf("GET returned registry envelope: %s", get.Body.String())
	}
	if before["canRead"] != true || before["canUpdate"] != true {
		t.Fatalf("GET permissions = %#v", before)
	}

	body := `{"provider":"smtp","senderName":"Alpha Mail","senderAddress":"mailer@alpha.example","host":"smtp.alpha.example","port":587,"username":"alpha-user","password":"submitted-secret-value","accountToken":""}`
	patch := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPatch, path, bytes.NewBufferString(body))
	mux.ServeHTTP(patch, request)
	if patch.Code != http.StatusOK {
		t.Fatalf("PATCH %s = %d: %s", path, patch.Code, patch.Body.String())
	}
	if bytes.Contains(patch.Body.Bytes(), []byte("submitted-secret-value")) {
		t.Fatalf("PATCH leaked secret: %s", patch.Body.String())
	}
	var saved map[string]any
	if err := json.Unmarshal(patch.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	if _, wrapped := saved["data"]; wrapped {
		t.Fatalf("PATCH returned registry envelope: %s", patch.Body.String())
	}
	if saved["configured"] != true || saved["passwordSet"] != true || saved["accountTokenSet"] != false || saved["provider"] != "smtp" {
		t.Fatalf("PATCH body = %#v", saved)
	}
}
