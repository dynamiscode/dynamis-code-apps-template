package core_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/httpapi/core"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

type managedEmailFixture struct{}

func (managedEmailFixture) Managed(context.Context, identity.Principal, identity.WorkspaceID) (workspaceemail.ManagedView, error) {
	return workspaceemail.ManagedView{}, nil
}

func (managedEmailFixture) ApplyManaged(context.Context, identity.Principal, identity.WorkspaceID, string, identity.AuditContext) error {
	return nil
}

func (managedEmailFixture) RemoveManaged(context.Context, identity.Principal, identity.WorkspaceID, string, identity.AuditContext) error {
	return nil
}

func (managedEmailFixture) IngestResendWebhook(context.Context, string, string, string, string, []byte) error {
	return nil
}

func TestRegisterAddsCoreRoutesAndSchemaOnly(t *testing.T) {
	router := httpapi.NewRouter(httpapi.Core{Config: config.HTTP{RequestsPerMinute: 100, AuthRequestsPerMin: 20, MaxConcurrent: 10, RequestTimeout: time.Second, MaxBodyBytes: 1 << 20}})
	if err := core.Register(router, nil, nil, nil, nil, managedEmailFixture{}); err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	router.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("core health status = %d, want %d; config=%+v body=%s", response.Code, http.StatusOK, router.Core().Config, response.Body.String())
	}
	webhookRequest := httptest.NewRequest(http.MethodPost, "/webhooks/resend/synthetic", strings.NewReader(`{"type":"email.delivered","data":{"email_id":"email_1"}}`))
	webhookRequest.Header.Set("Svix-Id", "evt_1")
	webhookRequest.Header.Set("Svix-Timestamp", "1700000000")
	webhookRequest.Header.Set("Svix-Signature", "v1,synthetic")
	webhookResponse := httptest.NewRecorder()
	router.Handler().ServeHTTP(webhookResponse, webhookRequest)
	if webhookResponse.Code != http.StatusNoContent {
		t.Fatalf("resend webhook status = %d, body = %s", webhookResponse.Code, webhookResponse.Body.String())
	}

	openapi, err := router.OpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(openapi), `"/health/live"`) || strings.Contains(string(openapi), `"/files"`) {
		t.Fatalf("selected Core OpenAPI contains wrong paths: %s", openapi)
	}
}
