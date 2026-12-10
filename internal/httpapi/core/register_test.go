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

func TestRegisterAddsCoreRoutesAndSchemaOnly(t *testing.T) {
	router := httpapi.NewRouter(httpapi.Core{Config: config.HTTP{RequestsPerMinute: 100, AuthRequestsPerMin: 20, MaxConcurrent: 10, RequestTimeout: time.Second}})
	if err := core.Register(router, nil, nil, nil, nil, managedEmailFixture{}); err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	router.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("core health status = %d, want %d; config=%+v body=%s", response.Code, http.StatusOK, router.Core().Config, response.Body.String())
	}

	openapi, err := router.OpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(openapi), `"/health/live"`) || strings.Contains(string(openapi), `"/files"`) {
		t.Fatalf("selected Core OpenAPI contains wrong paths: %s", openapi)
	}
}
