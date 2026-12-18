package uiapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/inventory"
)

type inventoryTestService struct{ called bool }

func (s *inventoryTestService) Get(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID) (inventory.Stock, []inventory.Movement, error) {
	s.called = true
	return inventory.Stock{}, nil, inventory.ErrNotTracked
}
func (s *inventoryTestService) Enable(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID, inventory.EnableInput) (inventory.Stock, error) {
	s.called = true
	return inventory.Stock{}, nil
}
func (s *inventoryTestService) Adjust(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID, inventory.AdjustInput) (inventory.Stock, error) {
	s.called = true
	return inventory.Stock{}, nil
}
func (s *inventoryTestService) CanEnable(context.Context, identity.Principal, identity.WorkspaceID) (bool, error) {
	return false, nil
}
func (s *inventoryTestService) CanAdjust(context.Context, identity.Principal, identity.WorkspaceID) (bool, error) {
	return false, nil
}

func TestInventoryRequiresSessionAndCSRF(t *testing.T) {
	f := newCatalogFixture(t)
	service := &inventoryTestService{}
	f.handler = New(f.auth, "service-secret", "https://app.example", WithInventory(service))
	for _, tc := range []struct{ method, suffix, session string }{
		{http.MethodGet, "/item/stock", ""},
		{http.MethodGet, "/item/stock", f.viewerSecret},
		{http.MethodPost, "/item/stock/enable", f.secret},
		{http.MethodPost, "/item/stock/adjustments", f.secret},
	} {
		response := f.request(tc.method, f.path(tc.suffix), `{}`, tc.session, "")
		if response.Code != http.StatusUnauthorized && response.Code != http.StatusForbidden {
			t.Errorf("%s %s: got %d, want unauthorized or forbidden", tc.method, tc.suffix, response.Code)
		}
		if service.called {
			t.Fatal("unauthenticated request reached inventory service")
		}
	}
}

func TestInventoryProblemStatus(t *testing.T) {
	h := &Handler{}
	for _, tc := range []struct {
		err    error
		status int
	}{
		{identity.ErrForbidden, http.StatusForbidden},
		{catalog.ErrNotFound, http.StatusNotFound},
		{identity.ErrNotFound, http.StatusNotFound},
		{inventory.ErrNotTracked, http.StatusNotFound},
		{inventory.ErrInvalidInput, http.StatusUnprocessableEntity},
		{inventory.ErrConflict, http.StatusConflict},
	} {
		response := httptest.NewRecorder()
		h.inventoryProblem(response, httptest.NewRequest(http.MethodGet, "/", nil), tc.err)
		if response.Code != tc.status {
			t.Errorf("%v: got %d, want %d", tc.err, response.Code, tc.status)
		}
	}
}
