package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/inventory"
)

type purchaseTestService struct {
	inventoryTestService
	called     bool
	input      inventory.PurchaseInput
	err        error
	history    []inventory.Purchase
	historyErr error
}

func (s *purchaseTestService) Get(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID) (inventory.Stock, []inventory.Movement, error) {
	return inventory.Stock{Unit: "unit", Revision: 1}, nil, nil
}

func (s *purchaseTestService) PurchaseHistory(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID) ([]inventory.Purchase, error) {
	return s.history, s.historyErr
}

func (s *purchaseTestService) Purchase(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, _ catalog.EntryID, input inventory.PurchaseInput) (inventory.Purchase, error) {
	s.called = true
	s.input = input
	return inventory.Purchase{ID: 12, PayableID: 13}, s.err
}

func TestInventoryStockPurchaseCapability(t *testing.T) {
	f := newCatalogFixture(t)
	f.handler = New(f.auth, "service-secret", "https://app.example", WithInventory(&purchaseTestService{}))
	response := f.request(http.MethodGet, f.path("/item/stock"), "", f.secret, "")
	if response.Code != http.StatusOK {
		t.Fatalf("stock: got %d: %s", response.Code, response.Body.String())
	}
	var body struct {
		CanAdjust   bool `json:"canAdjust"`
		CanPurchase bool `json:"canPurchase"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.CanAdjust || !body.CanPurchase {
		t.Fatalf("purchase capability must not depend on adjustment capability: %+v", body)
	}
}

func TestInventoryPurchaseHistoryIsWithheldWithoutRelatedReadAccess(t *testing.T) {
	f := newCatalogFixture(t)
	service := &purchaseTestService{history: []inventory.Purchase{{
		ID: 12, Quantity: 3, UnitCostMinor: 1250, Currency: "USD", EffectiveOn: "2026-01-01",
		SupplierID: 1, SupplierName: "Supplier", Reference: "invoice", PayableID: 13,
		AccountID: 2, AccountMovementID: 3,
	}}}
	f.handler = New(f.auth, "service-secret", "https://app.example", WithInventory(service))
	read := func() struct {
		CanReadPurchases bool                    `json:"canReadPurchases"`
		Purchases        []inventoryPurchaseJSON `json:"purchases"`
	} {
		t.Helper()
		response := f.request(http.MethodGet, f.path("/item/stock"), "", f.secret, "")
		if response.Code != http.StatusOK {
			t.Fatalf("stock: got %d: %s", response.Code, response.Body.String())
		}
		var body struct {
			CanReadPurchases bool                    `json:"canReadPurchases"`
			Purchases        []inventoryPurchaseJSON `json:"purchases"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	visible := read()
	if !visible.CanReadPurchases || len(visible.Purchases) != 1 || visible.Purchases[0].UnitCostMinor != "1250" || visible.Purchases[0].CurrencyDecimals != 2 || visible.Purchases[0].SupplierName != "Supplier" || visible.Purchases[0].AccountID != finance.AccountID(2).String() {
		t.Fatalf("incorrect history: %+v", visible)
	}
	service.historyErr = identity.ErrForbidden
	hidden := read()
	if hidden.CanReadPurchases || len(hidden.Purchases) != 0 {
		t.Fatalf("unauthorized history disclosed: %+v", hidden)
	}
}

func TestInventoryPurchaseAuthorizationAndResponse(t *testing.T) {
	f := newCatalogFixture(t)
	service := &purchaseTestService{}
	f.handler = New(f.auth, "service-secret", "https://app.example", WithInventory(service))
	path := f.path("/item/purchases")
	body := fmt.Sprintf(`{"supplierId":%q,"quantity":2,"unitCost":"12.50","currency":"USD","effectiveOn":"2026-01-01","dueOn":"2026-02-01","categoryId":"category","expectedRevision":1,"operationKey":"operation"}`, finance.SupplierID(1).String())
	for _, tc := range []struct{ session, csrf string }{{"", ""}, {f.secret, ""}, {f.viewerSecret, f.csrf}} {
		response := f.request(http.MethodPost, path, body, tc.session, tc.csrf)
		if response.Code != http.StatusUnauthorized && response.Code != http.StatusForbidden {
			t.Fatalf("unauthorized purchase: got %d", response.Code)
		}
		if service.called {
			t.Fatal("unauthorized purchase reached service")
		}
	}
	response := f.request(http.MethodPost, path, body, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("purchase: got %d: %s", response.Code, response.Body.String())
	}
	var result struct {
		PurchaseID        string `json:"purchaseId"`
		PayableID         string `json:"payableId"`
		AccountMovementID string `json:"accountMovementId"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !service.called || service.input.UnitCost != "12.50" || service.input.Locale != "en" || service.input.SupplierID != 1 || result.PurchaseID != "12" || result.PayableID != "13" || result.AccountMovementID != "" {
		t.Fatalf("unexpected purchase input/result: %+v %+v", service.input, result)
	}
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{finance.ErrInsufficientFunds, http.StatusUnprocessableEntity, "purchase-insufficient-funds"},
		{finance.ErrInvalidInput, http.StatusUnprocessableEntity, "stock-invalid"},
		{finance.ErrConflict, http.StatusConflict, "stock-conflict"},
		{identity.ErrForbidden, http.StatusForbidden, "forbidden"},
	} {
		service.err = tc.err
		response = f.request(http.MethodPost, path, body, f.secret, f.csrf)
		if response.Code != tc.status || decodeProblem(t, response)["code"] != tc.code {
			t.Fatalf("%v: got %d: %s", tc.err, response.Code, response.Body.String())
		}
	}
}
