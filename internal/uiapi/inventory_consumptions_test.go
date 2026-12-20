package uiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/inventory"
)

type consumptionTestService struct {
	inventoryTestService
	called     string
	input      inventory.ConsumptionInput
	correction int64
	err        error
}

func (s *consumptionTestService) CanConsume(context.Context, identity.Principal, identity.WorkspaceID) (bool, error) {
	return true, nil
}
func (s *consumptionTestService) PreviewConsumption(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, _ catalog.EntryID, in inventory.ConsumptionInput) (inventory.Consumption, error) {
	s.called = "preview"
	s.input = in
	return inventory.Consumption{Amounts: []inventory.ConsumptionAmount{{Currency: "USD", AmountMinor: 250}}}, s.err
}
func (s *consumptionTestService) Consume(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, _ catalog.EntryID, in inventory.ConsumptionInput, id int64) (inventory.Consumption, error) {
	s.called = "consume"
	s.input = in
	s.correction = id
	return inventory.Consumption{ID: 12, CorrectionOf: id, Amounts: []inventory.ConsumptionAmount{{Currency: "USD", AmountMinor: 250}}}, s.err
}
func (s *consumptionTestService) ConsumptionHistory(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID) ([]inventory.Consumption, error) {
	s.called = "history"
	return []inventory.Consumption{{ID: 12}}, s.err
}
func TestConsumptionRoutes(t *testing.T) {
	f := newCatalogFixture(t)
	service := &consumptionTestService{}
	f.handler = New(f.auth, "service-secret", "https://app.example", WithInventory(service))
	path := f.path("/item/stock/consumptions")
	body := `{"quantity":2,"effectiveOn":"2026-01-01","reason":"Use","categoryId":"category","classification":"variable","expectedRevision":2,"operationKey":"key"}`
	for _, tc := range []struct{ method, path, session, csrf string }{
		{http.MethodGet, path, "", ""}, {http.MethodPost, path, f.secret, ""}, {http.MethodPost, path, f.viewerSecret, f.csrf},
	} {
		service.called = ""
		r := f.request(tc.method, tc.path, body, tc.session, tc.csrf)
		if r.Code != http.StatusUnauthorized && r.Code != http.StatusForbidden {
			t.Fatalf("unauthorized: %d %s", r.Code, r.Body.String())
		}
		if service.called != "" {
			t.Fatal("denied request reached service")
		}
	}
	r := f.request(http.MethodPost, path+"/preview", body, f.secret, f.csrf)
	if r.Code != http.StatusOK || service.called != "preview" || service.input.Reason != "Use" || service.input.Classification != "variable" {
		t.Fatalf("preview: %d %s input=%+v", r.Code, r.Body.String(), service.input)
	}
	var preview struct {
		Amounts []struct{ Currency, AmountMinor string } `json:"amounts"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &preview); err != nil || len(preview.Amounts) != 1 || preview.Amounts[0].AmountMinor != "250" {
		t.Fatalf("preview amounts: %+v %v", preview, err)
	}
	r = f.request(http.MethodPost, path, body, f.secret, f.csrf)
	if r.Code != http.StatusOK || service.called != "consume" || service.correction != 0 {
		t.Fatalf("create: %d %s", r.Code, r.Body.String())
	}
	r = f.request(http.MethodGet, path, "", f.secret, "")
	if r.Code != http.StatusOK || service.called != "history" {
		t.Fatalf("history: %d %s", r.Code, r.Body.String())
	}
	r = f.request(http.MethodPost, path+"/12/corrections", `{"effectiveOn":"2026-01-02","reason":"Correction","expectedRevision":3,"operationKey":"correction"}`, f.secret, f.csrf)
	if r.Code != http.StatusOK || service.correction != 12 {
		t.Fatalf("correction: %d %s", r.Code, r.Body.String())
	}
	service.err = inventory.ErrBackdatedCostConflict
	r = f.request(http.MethodPost, path+"/preview", body, f.secret, f.csrf)
	if r.Code != http.StatusConflict || decodeProblem(t, r)["code"] != "inventory_backdated_cost_conflict" {
		t.Fatalf("backdated: %d %s", r.Code, r.Body.String())
	}
	service.err = identity.ErrForbidden
	r = f.request(http.MethodGet, path, "", f.secret, "")
	if r.Code != http.StatusForbidden {
		t.Fatalf("denied history: %d %s", r.Code, r.Body.String())
	}
}
