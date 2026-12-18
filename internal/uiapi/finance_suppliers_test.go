package uiapi

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type supplierFailureService struct{}

func (supplierFailureService) ListSuppliers(context.Context, identity.Principal, identity.WorkspaceID, bool) ([]finance.Supplier, error) {
	return nil, finance.ErrInvalidInput
}
func (supplierFailureService) GetSupplier(context.Context, identity.Principal, identity.WorkspaceID, finance.SupplierID) (finance.Supplier, []finance.SupplierClientLink, error) {
	return finance.Supplier{}, nil, identity.ErrNotFound
}
func (supplierFailureService) CreateSupplier(context.Context, identity.Principal, identity.WorkspaceID, finance.SupplierInput) (finance.Supplier, error) {
	return finance.Supplier{}, finance.ErrInvalidInput
}
func (supplierFailureService) UpdateSupplier(context.Context, identity.Principal, identity.WorkspaceID, finance.SupplierID, int64, finance.SupplierInput, bool) error {
	return finance.ErrConflict
}
func (supplierFailureService) LinkSupplierClient(context.Context, identity.Principal, identity.WorkspaceID, finance.SupplierID, int64, clients.ClientID) error {
	return identity.ErrForbidden
}

func TestSupplierUIAuthorizationAndFailures(t *testing.T) {
	f := newTxnListFixture(t)
	f.handler = New(f.service, "service-secret", "https://app.example", WithSuppliers(supplierFailureService{}))
	path := fmt.Sprintf("/workspaces/%d/finance/suppliers", f.owner.WorkspaceID)
	tests := []struct {
		name, method, path, body, session, csrf string
		want                                    int
	}{
		{"signed out", http.MethodGet, path, "", "", "", http.StatusUnauthorized},
		{"foreign workspace", http.MethodGet, "/workspaces/999999/finance/suppliers", "", f.secret, "", http.StatusForbidden},
		{"missing csrf", http.MethodPost, path, `{"name":"A"}`, f.secret, "", http.StatusForbidden},
		{"invalid input", http.MethodPost, path, `{"name":""}`, f.secret, f.csrf, http.StatusUnprocessableEntity},
		{"malformed supplier", http.MethodGet, path + "/invalid", "", f.secret, "", http.StatusNotFound},
		{"stale update", http.MethodPost, path + "/" + finance.SupplierID(1).String(), `{"name":"A","revision":1}`, f.secret, f.csrf, http.StatusConflict},
		{"denied link", http.MethodPost, path + "/" + finance.SupplierID(1).String() + "/clients", fmt.Sprintf(`{"revision":1,"clientId":%q}`, clients.ClientID(1).String()), f.secret, f.csrf, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := f.request(tt.method, tt.path, tt.body, tt.session, tt.csrf)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body.String())
			}
		})
	}
}
