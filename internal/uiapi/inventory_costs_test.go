package uiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/inventory"
)

type inventoryCostTestService struct {
	inventoryTestService
	input      inventory.CostLotInput
	correction inventory.CostLotCorrectionInput
	lots       inventory.CostLots
}

func (s *inventoryCostTestService) GetCostLots(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID) (inventory.CostLots, error) {
	s.called = true
	return s.lots, nil
}
func (s *inventoryCostTestService) RecordCostLot(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, _ catalog.EntryID, input inventory.CostLotInput) (inventory.CostLot, error) {
	s.called = true
	s.input = input
	return inventory.CostLot{ID: 7, EvidenceFileID: input.EvidenceFileID, Sources: input.Sources}, nil
}
func (s *inventoryCostTestService) CorrectCostLot(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, _ catalog.EntryID, _ int64, input inventory.CostLotCorrectionInput) (inventory.CostLot, error) {
	s.called = true
	s.correction = input
	return inventory.CostLot{Sources: input.Sources}, nil
}

func TestInventoryCostLotEvidenceUsesPublicID(t *testing.T) {
	id := files.FileID(42).String()
	body, err := json.Marshal(inventoryCostLotView(inventory.CostLot{EvidenceFileID: 42}))
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		EvidenceFileID string `json:"evidenceFileId"`
	}
	if err := json.Unmarshal(body, &view); err != nil || view.EvidenceFileID != id {
		t.Fatalf("evidence ID = %q, error = %v; want %q", view.EvidenceFileID, err, id)
	}
}

func TestInventoryCostLotCreateAcceptsBrowserPayload(t *testing.T) {
	f := newCatalogFixture(t)
	service := &inventoryCostTestService{}
	f.handler = New(f.auth, "service-secret", "https://app.example", WithInventory(service))
	id := files.FileID(42).String()
	body := `{"quantity":2,"sources":[{"movementId":11,"quantity":1},{"movementId":12,"quantity":1}],"unitCost":"1.25","currency":"USD","locale":"en","acquiredOn":"2026-01-01","reference":"receipt","reason":"opening stock","evidenceFileId":"` + id + `","attested":true,"expectedRevision":4,"operationKey":"operation"}`
	response := f.request(http.MethodPost, f.path("/item/stock/cost-lots"), body, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("POST cost lot = %d (%s)", response.Code, response.Body.String())
	}
	want := inventory.CostLotInput{Quantity: 2, Sources: []inventory.LotSourceInput{{MovementID: 11, Quantity: 1}, {MovementID: 12, Quantity: 1}}, UnitCost: "1.25", Currency: "USD", Locale: "en", AcquiredOn: "2026-01-01", Reference: "receipt", Reason: "opening stock", EvidenceFileID: 42, Attested: true, ExpectedRevision: 4, OperationKey: "operation"}
	if !reflect.DeepEqual(service.input, want) {
		t.Fatalf("cost lot input = %+v, want %+v", service.input, want)
	}
	var result struct {
		EvidenceFileID string                     `json:"evidenceFileId"`
		Sources        []inventory.LotSourceInput `json:"sources"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.EvidenceFileID != id || !reflect.DeepEqual(result.Sources, want.Sources) {
		t.Fatalf("response = %s, error = %v", response.Body.String(), err)
	}
}

func TestInventoryCostLotsExposeSourceAvailability(t *testing.T) {
	f := newCatalogFixture(t)
	service := &inventoryCostTestService{lots: inventory.CostLots{
		Sources:    []inventory.CostSource{{MovementID: 11, Kind: "opening", EffectiveOn: "2026-01-01", Reason: "opening count", Quantity: 4, AvailableQuantity: 2}},
		Currencies: []currency.Currency{{Code: "JPY", Decimals: 0}, {Code: "USD", Decimals: 2}, {Code: "BHD", Decimals: 3}},
	}}
	f.handler = New(f.auth, "service-secret", "https://app.example", WithInventory(service))
	response := f.request(http.MethodGet, f.path("/item/stock/cost-lots"), "", f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("GET cost lots = %d (%s)", response.Code, response.Body.String())
	}
	var result struct {
		Sources    []inventory.CostSource `json:"sources"`
		Currencies []struct {
			Code     string `json:"code"`
			Decimals int    `json:"decimals"`
		} `json:"currencies"`
	}
	err := json.Unmarshal(response.Body.Bytes(), &result)
	if err != nil || !reflect.DeepEqual(result.Sources, service.lots.Sources) || len(result.Currencies) != len(service.lots.Currencies) {
		t.Fatalf("cost lots = %s, error = %v", response.Body.String(), err)
	}
	for i, configured := range service.lots.Currencies {
		if result.Currencies[i].Code != configured.Code || result.Currencies[i].Decimals != configured.Decimals {
			t.Fatalf("currency %d = %+v, want %s/%d", i, result.Currencies[i], configured.Code, configured.Decimals)
		}
	}
}

func TestInventoryCostLotCorrectionAcceptsSources(t *testing.T) {
	f := newCatalogFixture(t)
	service := &inventoryCostTestService{}
	f.handler = New(f.auth, "service-secret", "https://app.example", WithInventory(service))
	body := `{"quantity":2,"sources":[{"movementId":11,"quantity":2}],"effectiveOn":"2026-02-01","reason":"reviewed","reference":"receipt","attested":true,"expectedRevision":4,"operationKey":"correction"}`
	response := f.request(http.MethodPost, f.path("/item/stock/cost-lots/7/corrections"), body, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("correction = %d (%s)", response.Code, response.Body.String())
	}
	want := []inventory.LotSourceInput{{MovementID: 11, Quantity: 2}}
	if !reflect.DeepEqual(service.correction.Sources, want) {
		t.Fatalf("correction sources = %+v", service.correction.Sources)
	}
	var result struct {
		Sources []inventory.LotSourceInput `json:"sources"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || !reflect.DeepEqual(result.Sources, want) {
		t.Fatalf("correction response = %s, %v", response.Body.String(), err)
	}
}

func TestInventoryCostLotsRequireSessionAndCSRF(t *testing.T) {
	f := newCatalogFixture(t)
	service := &inventoryCostTestService{}
	f.handler = New(f.auth, "service-secret", "https://app.example", WithInventory(service))
	for _, tc := range []struct{ method, suffix, session string }{
		{http.MethodGet, "/item/stock/cost-lots", ""},
		{http.MethodGet, "/item/stock/cost-lots", f.viewerSecret},
		{http.MethodPost, "/item/stock/cost-lots", f.secret},
		{http.MethodPost, "/item/stock/cost-lots/1/corrections", f.secret},
	} {
		response := f.request(tc.method, f.path(tc.suffix), `{}`, tc.session, "")
		if response.Code != http.StatusUnauthorized && response.Code != http.StatusForbidden {
			t.Errorf("%s %s: got %d, want unauthorized or forbidden", tc.method, tc.suffix, response.Code)
		}
		if service.called {
			t.Fatal("unauthenticated request reached inventory cost service")
		}
	}
}
