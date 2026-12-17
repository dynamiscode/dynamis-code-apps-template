package transactions

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type expectedRoute struct {
	surface usecases.Surface
	method  string
	path    string
	status  int
}

func TestTransactionRouteBindingsMatchLegacyContracts(t *testing.T) {
	descriptors, err := (&Service{}).AssistantUseCases()
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatalf("register %s: %v", descriptor.ID, err)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry validate: %v", err)
	}
	expected := map[string][]expectedRoute{
		"transactions_list_v1": {
			{usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/transactions/entries", 200},
			{usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/transactions", 200},
		},
		"transactions_totals_v1": {
			{usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/transactions/totals", 200},
		},
		"transactions_create_v1": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/transactions/entries", 201},
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/transactions", 201},
		},
		"transactions_update_v1": {
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/transactions/{entryId}/update-field", 200},
		},
		"transactions_void_v1": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/transactions/entries/{entryId}/void", 200},
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/transactions/{entryId}/void", 200},
		},
		"transactions_methods_v1": {
			{usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/transactions/methods", 200},
			{usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/transactions/payment-methods", 200},
		},
		"transactions_method_create_v1": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/transactions/methods", 201},
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/transactions/payment-methods", 201},
		},
		"transactions_method_update_v1": {
			{usecases.SurfaceAPI, http.MethodPut, "/api/v1/workspaces/{workspaceId}/transactions/methods", 200},
		},
		"payment_methods_check_v1": {
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/transactions/payment-methods/check", 200},
		},
		"transactions_categories_v1": {
			{usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/transactions/categories", 200},
			{usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/transactions/categories", 200},
		},
		"transactions_category_create_v1": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/transactions/categories", 201},
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/transactions/categories", 201},
		},
		"transactions_category_rename_v1": {
			{usecases.SurfaceAPI, http.MethodPatch, "/api/v1/workspaces/{workspaceId}/transactions/categories/{categoryId}", 200},
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/transactions/categories/{categoryId}/rename", 200},
		},
		"transactions_category_archive_v1": {
			{usecases.SurfaceAPI, http.MethodDelete, "/api/v1/workspaces/{workspaceId}/transactions/categories/{categoryId}", 200},
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/transactions/categories/{categoryId}/archive", 200},
		},
		"expense_category_check_v1": {
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/transactions/categories/check", 200},
		},
		"transaction_settings_get_v1": {
			{usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/transactions", 200},
		},
		// MCP-only legacy alias; no HTTP route bindings.
		"transactions_method_list_v1": {},
	}
	permissions := map[string]identity.Permission{
		"transactions_list_v1":             "transactions:read",
		"transactions_totals_v1":           "transaction_totals:read",
		"transactions_create_v1":           "transactions:create",
		"transactions_update_v1":           "transactions:update",
		"transactions_void_v1":             "transactions:void",
		"transactions_methods_v1":          "payment_methods:read",
		"transactions_method_create_v1":    "payment_methods:create",
		"transactions_method_update_v1":    "payment_methods:update",
		"payment_methods_check_v1":         "payment_methods:read",
		"transactions_categories_v1":       "expense_categories:read",
		"transactions_category_create_v1":  "expense_categories:create",
		"transactions_category_rename_v1":  "expense_categories:update",
		"transactions_category_archive_v1": "expense_categories:archive",
		"expense_category_check_v1":        "expense_categories:read",
		"transaction_settings_get_v1":      "transactions:read",
		"transactions_method_list_v1":      "payment_methods:read",
	}
	if len(registry.All()) != len(expected) {
		t.Fatalf("descriptor count = %d, want %d", len(registry.All()), len(expected))
	}
	for _, descriptor := range registry.All() {
		if descriptor.ID == "transactions_method_list_v1" {
			if !descriptor.Supports(usecases.SurfaceMCP) || descriptor.Supports(usecases.SurfaceAssistant) || len(descriptor.Routes()) != 0 {
				t.Fatalf("transactions_method_list_v1 must be MCP-only with no routes")
			}
			continue
		}
		want := expected[descriptor.ID]
		if len(want) == 0 {
			t.Fatalf("unexpected descriptor %q", descriptor.ID)
		}
		if len(descriptor.Permissions) != 1 || descriptor.Permissions[0] != permissions[descriptor.ID] {
			t.Fatalf("%s permissions = %v, want %s", descriptor.ID, descriptor.Permissions, permissions[descriptor.ID])
		}
		if !descriptor.Supports(usecases.SurfaceAssistant) {
			t.Fatalf("%s lost assistant surface", descriptor.ID)
		}
		if descriptor.Writable() && descriptor.Propose() == nil {
			t.Fatalf("%s lost its proposal handler", descriptor.ID)
		}
		routes := descriptor.Routes()
		if len(routes) != len(want) {
			t.Fatalf("%s routes = %d, want %d", descriptor.ID, len(routes), len(want))
		}
		for _, expected := range want {
			found := false
			for _, binding := range routes {
				if binding.Surface == expected.surface && binding.Method == expected.method &&
					binding.Path == expected.path && binding.SuccessStatus == expected.status &&
					binding.DecodeRequest != nil {
					found = true
				}
				if binding.Surface == usecases.SurfaceAPI && !descriptor.Supports(usecases.SurfaceAPI) {
					t.Fatalf("%s supports API route without API surface", descriptor.ID)
				}
				if binding.Surface == usecases.SurfacePrivateUI && !descriptor.Supports(usecases.SurfacePrivateUI) {
					t.Fatalf("%s supports private UI route without private UI surface", descriptor.ID)
				}
			}
			if !found {
				t.Fatalf("%s missing route %s %s %s (%d)", descriptor.ID, expected.surface, expected.method, expected.path, expected.status)
			}
		}
	}
	for _, id := range []string{"transactions_create_v1", "transactions_update_v1", "transactions_void_v1"} {
		descriptor, _ := registry.Get(id)
		classification := descriptor.EffectiveClassification()
		if classification.Class != usecases.ActionClassHighRisk || classification.Category != usecases.ActionCategoryFinancial {
			t.Fatalf("%s classification = %+v, want high_risk financial", id, classification)
		}
	}
}

func TestTransactionRouteDecoders(t *testing.T) {
	// Public API list query: allowed params are read, page is validated.
	request := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/1/transactions/entries?page=2&clientId=abc&categoryId=def&direction=in&from=2026-01-01&to=2026-01-31&paymentMethod=cash&ignored=1", nil)
	raw, err := decodeAPIListTransactions(request)
	if err != nil {
		t.Fatal(err)
	}
	var list transactionListArgs
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	if list.Page != 2 || list.ClientID != "abc" || list.CategoryID != "def" || list.Direction != "in" || list.From != "2026-01-01" || list.To != "2026-01-31" || list.PaymentMethod != "cash" {
		t.Fatalf("decoded list args = %+v", list)
	}
	if _, err := decodeAPIListTransactions(httptest.NewRequest(http.MethodGet, "/?page=0", nil)); err == nil {
		t.Fatal("page=0 decoded without error")
	}
	// Private UI list query shares ParseListQuery validation.
	if _, err := decodeUITransactionList(httptest.NewRequest(http.MethodGet, "/?sort=bogus", nil)); err == nil {
		t.Fatal("invalid UI list query decoded without error")
	}
	validUIList, err := decodeUITransactionList(httptest.NewRequest(http.MethodGet, "/?direction=in&limit=5", nil))
	if err != nil {
		t.Fatal(err)
	}
	var uiList transactionListArgs
	if err := json.Unmarshal(validUIList, &uiList); err != nil || uiList.Query != "direction=in&limit=5" {
		t.Fatalf("UI list decoder = %s, %v", validUIList, err)
	}

	totalsRaw, err := decodeAPITotals(httptest.NewRequest(http.MethodGet, "/?period=custom&start=2026-01-01&end=2026-01-31", nil))
	if err != nil {
		t.Fatal(err)
	}
	var totals transactionTotalsUseCaseInput
	if err := json.Unmarshal(totalsRaw, &totals); err != nil || totals.Period != "custom" || totals.Start != "2026-01-01" || totals.End != "2026-01-31" {
		t.Fatalf("totals decoder = %+v, %v", totals, err)
	}

	createRequest := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"description":"Sale","direction":"in","amountMinor":1200,"currency":"USD","paymentMethod":"cash","occurredOn":"2026-01-02","clientId":"c1","categoryId":"k1","note":"n","replacesEntryId":"r1","refundOfEntryId":"f1"}`))
	createRequest.Header.Set("Content-Type", "application/json")
	createRaw, err := decodeAPICreateTransaction(createRequest)
	if err != nil {
		t.Fatal(err)
	}
	var created transactionCreateUseCaseInput
	if err := json.Unmarshal(createRaw, &created); err != nil || created.AmountMinor != 1200 || created.Description != "Sale" || created.ReplacesEntryID != "r1" || created.RefundOfEntryID != "f1" {
		t.Fatalf("API create decoder = %+v, %v", created, err)
	}
	badType := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}`))
	badType.Header.Set("Content-Type", "text/plain")
	if _, err := decodeAPICreateTransaction(badType); err == nil {
		t.Fatal("wrong content type decoded without error")
	}
	extra := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"description":"Sale","extra":true}`))
	extra.Header.Set("Content-Type", "application/json")
	if _, err := decodeAPICreateTransaction(extra); err == nil {
		t.Fatal("unknown API body field decoded without error")
	}

	voidRequest := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"reason":"Wrong","kind":"non_refund"}`))
	voidRequest.Header.Set("Content-Type", "application/json")
	voidRequest.SetPathValue("entryId", "entry-1")
	voidRaw, err := decodeAPIVoidTransaction(voidRequest)
	if err != nil {
		t.Fatal(err)
	}
	var void transactionVoidUseCaseInput
	if err := json.Unmarshal(voidRaw, &void); err != nil || void.EntryID != "entry-1" || void.Reason != "Wrong" || void.Kind != "non_refund" {
		t.Fatalf("API void decoder = %+v, %v", void, err)
	}

	methodCreateRequest := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Wire"}`))
	methodCreateRequest.Header.Set("Content-Type", "application/json")
	methodCreateRaw, err := decodeAPICreateMethod(methodCreateRequest)
	if err != nil {
		t.Fatal(err)
	}
	var method transactionMethodUseCaseInput
	if err := json.Unmarshal(methodCreateRaw, &method); err != nil || method.Name != "Wire" || !method.Enabled || method.ID != "" {
		t.Fatalf("API method create decoder = %+v, %v", method, err)
	}
	withID := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"id":"cash","name":"Cash"}`))
	withID.Header.Set("Content-Type", "application/json")
	if _, err := decodeAPICreateMethod(withID); err == nil {
		t.Fatal("API method create with id decoded without error")
	}
	methodUpdateRequest := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"id":"cash","name":"Cash","enabled":false}`))
	methodUpdateRequest.Header.Set("Content-Type", "application/json")
	methodUpdateRaw, err := decodeAPIUpdateMethod(methodUpdateRequest)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(methodUpdateRaw, &method); err != nil || method.ID != "cash" || method.Name != "Cash" || method.Enabled {
		t.Fatalf("API method update decoder = %+v, %v", method, err)
	}
	missingEnabled := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"id":"cash","name":"Cash"}`))
	missingEnabled.Header.Set("Content-Type", "application/json")
	if _, err := decodeAPIUpdateMethod(missingEnabled); err == nil {
		t.Fatal("API method update without enabled decoded without error")
	}

	categoryCreate := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Travel"}`))
	categoryCreate.Header.Set("Content-Type", "application/json")
	categoryCreateRaw, err := decodeAPICreateCategory(categoryCreate)
	if err != nil {
		t.Fatal(err)
	}
	var category transactionCategoryUseCaseInput
	if err := json.Unmarshal(categoryCreateRaw, &category); err != nil || category.Name != "Travel" || category.CategoryID != "" {
		t.Fatalf("API category create decoder = %+v, %v", category, err)
	}
	renameRequest := httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(`{"name":"Office"}`))
	renameRequest.Header.Set("Content-Type", "application/json")
	renameRequest.SetPathValue("categoryId", "cat-1")
	renameRaw, err := decodeAPIRenameCategory(renameRequest)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(renameRaw, &category); err != nil || category.CategoryID != "cat-1" || category.Name != "Office" {
		t.Fatalf("API category rename decoder = %+v, %v", category, err)
	}
	archiveRequest := httptest.NewRequest(http.MethodDelete, "/", nil)
	archiveRequest.SetPathValue("categoryId", "cat-1")
	archiveRaw, err := decodeAPIArchiveCategory(archiveRequest)
	if err != nil {
		t.Fatal(err)
	}
	var archivedCategory transactionCategoryUseCaseInput
	if err := json.Unmarshal(archiveRaw, &archivedCategory); err != nil || archivedCategory.CategoryID != "cat-1" || archivedCategory.Name != "" {
		t.Fatalf("API category archive decoder = %+v, %v", archivedCategory, err)
	}

	// Private UI create accepts decimal and minor amount modes.
	uiCreate := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"description":"Tea","direction":"out","amount":"3.25","amountMode":"decimal","amountLocale":"en-US","currency":"usd","paymentMethod":"cash","occurredOn":"2026-01-15"}`))
	uiCreateRaw, err := decodeUICreateTransaction(uiCreate)
	if err != nil {
		t.Fatal(err)
	}
	var uiCreated transactionCreateUseCaseInput
	if err := json.Unmarshal(uiCreateRaw, &uiCreated); err != nil || uiCreated.AmountMinor != 325 || uiCreated.Currency != "USD" || uiCreated.Locale != "en-US" {
		t.Fatalf("UI create decoder = %+v, %v", uiCreated, err)
	}
	uiMinor := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"description":"Tea","direction":"out","amount":"325","amountMode":"minor","currency":"USD","paymentMethod":"cash"}`))
	uiMinorRaw, err := decodeUICreateTransaction(uiMinor)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(uiMinorRaw, &uiCreated); err != nil || uiCreated.AmountMinor != 325 {
		t.Fatalf("UI minor create decoder = %+v, %v", uiCreated, err)
	}
	badAmount := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"description":"Bad","direction":"out","amount":"1.234","amountMode":"decimal","currency":"USD","paymentMethod":"cash"}`))
	if _, err := decodeUICreateTransaction(badAmount); err == nil {
		t.Fatal("invalid decimal amount decoded without error")
	}

	uiUpdate := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"version":2,"field":"amount_minor","value":"500","locale":"en-US","kind":"non_refund"}`))
	uiUpdate.SetPathValue("entryId", "entry-9")
	uiUpdateRaw, err := decodeUIUpdateTransactionField(uiUpdate)
	if err != nil {
		t.Fatal(err)
	}
	var update transactionUpdateUseCaseInput
	if err := json.Unmarshal(uiUpdateRaw, &update); err != nil || update.EntryID != "entry-9" || update.ExpectedRevision != 2 || update.Field != "amount" || update.Value != "500" || update.Kind != "non_refund" {
		t.Fatalf("UI update decoder = %+v, %v", update, err)
	}
	if _, err := decodeUIUpdateTransactionField(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"version":0,"field":"note","value":"x"}`))); err == nil {
		t.Fatal("UI update version 0 decoded without error")
	}

	uiVoid := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"reason":"mistake","kind":"non_refund","confirm":true}`))
	uiVoid.SetPathValue("entryId", "entry-9")
	uiVoidRaw, err := decodeUIVoidTransaction(uiVoid)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(uiVoidRaw, &void); err != nil || void.EntryID != "entry-9" || void.Reason != "mistake" || void.Kind != "non_refund" {
		t.Fatalf("UI void decoder = %+v, %v", void, err)
	}
	noConfirm := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"reason":"mistake","kind":"non_refund"}`))
	if _, err := decodeUIVoidTransaction(noConfirm); err == nil {
		t.Fatal("UI void without confirm decoded without error")
	}

	uiMethod := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Wire","enabled":true}`))
	uiMethodRaw, err := decodeUISaveMethod(uiMethod)
	if err != nil {
		t.Fatal(err)
	}
	var uiMethodInput transactionMethodUseCaseInput
	if err := json.Unmarshal(uiMethodRaw, &uiMethodInput); err != nil || uiMethodInput.Name != "Wire" || !uiMethodInput.Enabled || uiMethodInput.ID != "" {
		t.Fatalf("UI method save decoder = %+v, %v", uiMethodInput, err)
	}
	uiMethodUpdate := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"id":"cash","name":"Cash","enabled":false}`))
	uiMethodUpdateRaw, err := decodeUISaveMethod(uiMethodUpdate)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(uiMethodUpdateRaw, &uiMethodInput); err != nil || uiMethodInput.ID != "cash" || uiMethodInput.Enabled || uiMethodInput.Name != "Cash" {
		t.Fatalf("UI method update decoder = %+v, %v", uiMethodInput, err)
	}
	uiMethodCheck := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Wire","id":"cash"}`))
	uiMethodCheckRaw, err := decodeUICheckMethod(uiMethodCheck)
	if err != nil {
		t.Fatal(err)
	}
	var methodCheck transactionMethodCheckUseCaseInput
	if err := json.Unmarshal(uiMethodCheckRaw, &methodCheck); err != nil || methodCheck.Name != "Wire" || methodCheck.ID != "cash" {
		t.Fatalf("UI method check decoder = %+v, %v", methodCheck, err)
	}

	uiCategoryRename := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Office"}`))
	uiCategoryRename.SetPathValue("categoryId", "cat-2")
	uiCategoryRenameRaw, err := decodeUIRenameCategory(uiCategoryRename)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(uiCategoryRenameRaw, &category); err != nil || category.CategoryID != "cat-2" || category.Name != "Office" {
		t.Fatalf("UI category rename decoder = %+v, %v", category, err)
	}
	uiCategoryArchive := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}`))
	uiCategoryArchive.SetPathValue("categoryId", "cat-2")
	uiCategoryArchiveRaw, err := decodeUIArchiveCategory(uiCategoryArchive)
	if err != nil {
		t.Fatal(err)
	}
	var uiArchivedCategory transactionCategoryUseCaseInput
	if err := json.Unmarshal(uiCategoryArchiveRaw, &uiArchivedCategory); err != nil || uiArchivedCategory.CategoryID != "cat-2" {
		t.Fatalf("UI category archive decoder = %+v, %v", uiArchivedCategory, err)
	}
	if _, err := decodeUIArchiveCategory(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"x":1}`))); err == nil {
		t.Fatal("UI category archive extra field decoded without error")
	}
	uiCategoryCheck := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Travel","categoryId":"cat-2"}`))
	uiCategoryCheckRaw, err := decodeUICheckCategory(uiCategoryCheck)
	if err != nil {
		t.Fatal(err)
	}
	var categoryCheck transactionCategoryCheckUseCaseInput
	if err := json.Unmarshal(uiCategoryCheckRaw, &categoryCheck); err != nil || categoryCheck.Name != "Travel" || categoryCheck.CategoryID != "cat-2" {
		t.Fatalf("UI category check decoder = %+v, %v", categoryCheck, err)
	}
}

func TestTransactionSurfaceResponsesAndActions(t *testing.T) {
	service, auth, actor, workspace := transactionUseCaseFixture(t)
	descriptors, err := service.AssistantUseCases()
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	kernel, err := usecases.NewKernel(registry, auth)
	if err != nil {
		t.Fatal(err)
	}
	execute := func(surface usecases.Surface, principal usecases.PrincipalKind, id string, raw json.RawMessage) usecases.Response {
		t.Helper()
		response, err := kernel.Execute(context.Background(), usecases.Request{
			UseCase: id, Surface: surface, PrincipalKind: principal,
			Actor: actor, WorkspaceID: workspace, Input: raw,
		})
		if err != nil {
			t.Fatalf("%s on %s: %v", id, surface, err)
		}
		return response
	}

	createRequest := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"description":"Sale","direction":"in","amountMinor":1000,"currency":"USD","paymentMethod":"cash","occurredOn":"2026-01-15"}`))
	createRequest.Header.Set("Content-Type", "application/json")
	createRaw, err := decodeAPICreateTransaction(createRequest)
	if err != nil {
		t.Fatal(err)
	}
	created := execute(usecases.SurfaceAPI, usecases.PrincipalAPIToken, "transactions_create_v1", createRaw)
	entry, ok := created.Data.(Entry)
	if !ok || entry.ID == 0 || entry.AmountMinor != 1000 {
		t.Fatalf("API create data = %#v", created.Data)
	}
	if created.Reference == nil || created.Reference.Type != "transaction" || created.Reference.ID != entry.ID.String() {
		t.Fatalf("API create reference = %+v", created.Reference)
	}

	listRaw, err := decodeAPIListTransactions(httptest.NewRequest(http.MethodGet, "/?page=1&direction=in", nil))
	if err != nil {
		t.Fatal(err)
	}
	listed := execute(usecases.SurfaceAPI, usecases.PrincipalAPIToken, "transactions_list_v1", listRaw)
	entries, ok := listed.Data.([]Entry)
	if !ok || len(entries) != 1 || entries[0].ID != entry.ID {
		t.Fatalf("API list data = %#v", listed.Data)
	}
	totalsRaw, _ := decodeAPITotals(httptest.NewRequest(http.MethodGet, "/?period=custom&start=2026-01-01&end=2026-01-31", nil))
	totals := execute(usecases.SurfaceAPI, usecases.PrincipalAPIToken, "transactions_totals_v1", totalsRaw)
	if _, ok := totals.Data.(Totals); !ok {
		t.Fatalf("API totals data = %#v", totals.Data)
	}
	methods := execute(usecases.SurfaceAPI, usecases.PrincipalAPIToken, "transactions_methods_v1", json.RawMessage(`{}`))
	if items, ok := methods.Data.([]Method); !ok || len(items) == 0 {
		t.Fatalf("API methods data = %#v", methods.Data)
	}

	methodRequest := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Wire"}`))
	methodRequest.Header.Set("Content-Type", "application/json")
	methodRaw, err := decodeAPICreateMethod(methodRequest)
	if err != nil {
		t.Fatal(err)
	}
	methodCreated := execute(usecases.SurfaceAPI, usecases.PrincipalAPIToken, "transactions_method_create_v1", methodRaw)
	wire, ok := methodCreated.Data.(Method)
	if !ok || wire.ID == "" || wire.Name != "Wire" || !wire.Enabled {
		t.Fatalf("API method create data = %#v", methodCreated.Data)
	}
	if methodCreated.Reference == nil || methodCreated.Reference.Type != "payment_method" {
		t.Fatalf("API method create reference = %+v", methodCreated.Reference)
	}
	methodUpdateRequest := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"id":"`+wire.ID+`","name":"Wire transfer","enabled":false}`))
	methodUpdateRequest.Header.Set("Content-Type", "application/json")
	methodUpdateRaw, err := decodeAPIUpdateMethod(methodUpdateRequest)
	if err != nil {
		t.Fatal(err)
	}
	methodUpdated := execute(usecases.SurfaceAPI, usecases.PrincipalAPIToken, "transactions_method_update_v1", methodUpdateRaw)
	if updated, ok := methodUpdated.Data.(Method); !ok || updated.Name != "Wire transfer" || updated.Enabled {
		t.Fatalf("API method update data = %#v", methodUpdated.Data)
	}

	categoryRequest := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Travel"}`))
	categoryRequest.Header.Set("Content-Type", "application/json")
	categoryRaw, err := decodeAPICreateCategory(categoryRequest)
	if err != nil {
		t.Fatal(err)
	}
	categoryCreated := execute(usecases.SurfaceAPI, usecases.PrincipalAPIToken, "transactions_category_create_v1", categoryRaw)
	category, ok := categoryCreated.Data.(Category)
	if !ok || category.ID == 0 || category.Name != "Travel" {
		t.Fatalf("API category create data = %#v", categoryCreated.Data)
	}
	if categoryCreated.Reference == nil || categoryCreated.Reference.Type != "expense_category" {
		t.Fatalf("API category create reference = %+v", categoryCreated.Reference)
	}
	categories := execute(usecases.SurfaceAPI, usecases.PrincipalAPIToken, "transactions_categories_v1", json.RawMessage(`{}`))
	if items, ok := categories.Data.([]Category); !ok || len(items) != 1 || items[0].ID != category.ID {
		t.Fatalf("API categories data = %#v", categories.Data)
	}
	renameRequest := httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(`{"name":"Office"}`))
	renameRequest.Header.Set("Content-Type", "application/json")
	renameRequest.SetPathValue("categoryId", category.ID.String())
	renameRaw, err := decodeAPIRenameCategory(renameRequest)
	if err != nil {
		t.Fatal(err)
	}
	renamed := execute(usecases.SurfaceAPI, usecases.PrincipalAPIToken, "transactions_category_rename_v1", renameRaw)
	if updated, ok := renamed.Data.(Category); !ok || updated.Name != "Office" {
		t.Fatalf("API category rename data = %#v", renamed.Data)
	}
	archiveRequest := httptest.NewRequest(http.MethodDelete, "/", nil)
	archiveRequest.SetPathValue("categoryId", category.ID.String())
	archiveRaw, err := decodeAPIArchiveCategory(archiveRequest)
	if err != nil {
		t.Fatal(err)
	}
	archived := execute(usecases.SurfaceAPI, usecases.PrincipalAPIToken, "transactions_category_archive_v1", archiveRaw)
	if updated, ok := archived.Data.(Category); !ok || !updated.Archived {
		t.Fatalf("API category archive data = %#v", archived.Data)
	}

	voidRequest := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"reason":"Wrong","kind":"non_refund"}`))
	voidRequest.Header.Set("Content-Type", "application/json")
	voidRequest.SetPathValue("entryId", entry.ID.String())
	voidRaw, err := decodeAPIVoidTransaction(voidRequest)
	if err != nil {
		t.Fatal(err)
	}
	voided := execute(usecases.SurfaceAPI, usecases.PrincipalAPIToken, "transactions_void_v1", voidRaw)
	if updated, ok := voided.Data.(Entry); !ok || updated.VoidedAt == "" {
		t.Fatalf("API void data = %#v", voided.Data)
	}

	// Private UI surface returns legacy raw shapes.
	uiCreateRequest := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"description":"Tea","direction":"out","amount":"3.25","amountMode":"decimal","amountLocale":"en-US","currency":"USD","paymentMethod":"cash","occurredOn":"2026-01-16","note":""}`))
	uiCreateRaw, err := decodeUICreateTransaction(uiCreateRequest)
	if err != nil {
		t.Fatal(err)
	}
	uiCreated := execute(usecases.SurfacePrivateUI, usecases.PrincipalUser, "transactions_create_v1", uiCreateRaw)
	action, ok := uiCreated.Data.(uiTransactionActionResult)
	if !ok || !action.OK || action.Entry == nil || action.Entry.AmountMinor != 325 || action.Entry.AmountFormatted != "USD 3.25" {
		t.Fatalf("UI create data = %#v", uiCreated.Data)
	}
	if uiCreated.Reference == nil || uiCreated.Reference.Type != "transaction" {
		t.Fatalf("UI create reference = %+v", uiCreated.Reference)
	}
	uiEntryID := action.Entry.ID

	uiUpdateRequest := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"version":1,"field":"note","value":"restock","kind":"non_refund"}`))
	uiUpdateRequest.SetPathValue("entryId", uiEntryID)
	uiUpdateRaw, err := decodeUIUpdateTransactionField(uiUpdateRequest)
	if err != nil {
		t.Fatal(err)
	}
	uiUpdated := execute(usecases.SurfacePrivateUI, usecases.PrincipalUser, "transactions_update_v1", uiUpdateRaw)
	if result, ok := uiUpdated.Data.(uiTransactionActionResult); !ok || !result.OK || result.Entry == nil || result.Entry.Note != "restock" {
		t.Fatalf("UI update data = %#v", uiUpdated.Data)
	}
	if _, err := kernel.Execute(context.Background(), usecases.Request{
		UseCase: "transactions_update_v1", Surface: usecases.SurfacePrivateUI, PrincipalKind: usecases.PrincipalUser,
		Actor: actor, WorkspaceID: workspace, Input: uiUpdateRaw,
	}); !errors.Is(err, workspacetools.ErrPreconditionFailed) {
		t.Fatalf("stale UI update err = %v", err)
	}

	uiVoidRequest := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"reason":"mistake","kind":"non_refund","confirm":true}`))
	uiVoidRequest.SetPathValue("entryId", uiEntryID)
	uiVoidRaw, err := decodeUIVoidTransaction(uiVoidRequest)
	if err != nil {
		t.Fatal(err)
	}
	uiVoided := execute(usecases.SurfacePrivateUI, usecases.PrincipalUser, "transactions_void_v1", uiVoidRaw)
	if result, ok := uiVoided.Data.(uiTransactionActionResult); !ok || !result.OK || result.Entry == nil || result.Entry.VoidedAt == "" || result.Entry.VoidReason != "mistake" {
		t.Fatalf("UI void data = %#v", uiVoided.Data)
	}

	uiMethods := execute(usecases.SurfacePrivateUI, usecases.PrincipalUser, "transactions_methods_v1", json.RawMessage(`{}`))
	methodContext, ok := uiMethods.Data.(uiMethodContext)
	if !ok || methodContext.WorkspaceID != int64(workspace) || !methodContext.CanRead || !methodContext.CanCreate || !methodContext.CanUpdate || len(methodContext.Methods) == 0 {
		t.Fatalf("UI methods data = %#v", uiMethods.Data)
	}
	uiSaveRequest := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Cash Two","enabled":true}`))
	uiSaveRaw, err := decodeUISaveMethod(uiSaveRequest)
	if err != nil {
		t.Fatal(err)
	}
	uiSaved := execute(usecases.SurfacePrivateUI, usecases.PrincipalUser, "transactions_method_create_v1", uiSaveRaw)
	if result, ok := uiSaved.Data.(uiMethodSaveResult); !ok || result.Method == nil || result.Method.Name != "Cash Two" {
		t.Fatalf("UI method save data = %#v", uiSaved.Data)
	}
	uiUpdateMethodRequest := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"id":"cash","name":"Cash Renamed","enabled":false}`))
	uiUpdateMethodRaw, err := decodeUISaveMethod(uiUpdateMethodRequest)
	if err != nil {
		t.Fatal(err)
	}
	uiUpdatedMethod := execute(usecases.SurfacePrivateUI, usecases.PrincipalUser, "transactions_method_create_v1", uiUpdateMethodRaw)
	if result, ok := uiUpdatedMethod.Data.(uiMethodSaveResult); !ok || result.Method == nil || result.Method.ID != "cash" || result.Method.Enabled {
		t.Fatalf("UI method update data = %#v", uiUpdatedMethod.Data)
	}
	uiMethodCheckRaw, err := decodeUICheckMethod(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Fresh"}`)))
	if err != nil {
		t.Fatal(err)
	}
	uiMethodCheck := execute(usecases.SurfacePrivateUI, usecases.PrincipalUser, "payment_methods_check_v1", uiMethodCheckRaw)
	if check, ok := uiMethodCheck.Data.(transactionNameCheckView); !ok || check.Name != "Fresh" || !check.Available {
		t.Fatalf("UI method check data = %#v", uiMethodCheck.Data)
	}

	uiCategories := execute(usecases.SurfacePrivateUI, usecases.PrincipalUser, "transactions_categories_v1", json.RawMessage(`{}`))
	categoryContext, ok := uiCategories.Data.(uiCategoryContext)
	if !ok || categoryContext.WorkspaceID != int64(workspace) || !categoryContext.CanRead || !categoryContext.CanCreate || !categoryContext.CanUpdate || !categoryContext.CanArchive || len(categoryContext.Categories) != 1 {
		t.Fatalf("UI categories data = %#v", uiCategories.Data)
	}
	uiCategoryCreateRaw, err := decodeUICreateCategory(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Supplies"}`)))
	if err != nil {
		t.Fatal(err)
	}
	uiCategoryCreated := execute(usecases.SurfacePrivateUI, usecases.PrincipalUser, "transactions_category_create_v1", uiCategoryCreateRaw)
	uiCategoryResult, ok := uiCategoryCreated.Data.(uiCategoryChangeResult)
	if !ok || !uiCategoryResult.Saved || uiCategoryResult.Category == nil || uiCategoryResult.Category.Name != "Supplies" {
		t.Fatalf("UI category create data = %#v", uiCategoryCreated.Data)
	}
	uiCategoryID := uiCategoryResult.Category.ID
	uiRenameRequest := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Office"}`))
	uiRenameRequest.SetPathValue("categoryId", uiCategoryID)
	uiRenameRaw, err := decodeUIRenameCategory(uiRenameRequest)
	if err != nil {
		t.Fatal(err)
	}
	uiRenamed := execute(usecases.SurfacePrivateUI, usecases.PrincipalUser, "transactions_category_rename_v1", uiRenameRaw)
	if result, ok := uiRenamed.Data.(uiCategoryChangeResult); !ok || result.Category == nil || result.Category.Name != "Office" {
		t.Fatalf("UI category rename data = %#v", uiRenamed.Data)
	}
	uiArchiveRequest := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}`))
	uiArchiveRequest.SetPathValue("categoryId", uiCategoryID)
	uiArchiveRaw, err := decodeUIArchiveCategory(uiArchiveRequest)
	if err != nil {
		t.Fatal(err)
	}
	uiArchived := execute(usecases.SurfacePrivateUI, usecases.PrincipalUser, "transactions_category_archive_v1", uiArchiveRaw)
	if result, ok := uiArchived.Data.(uiCategoryChangeResult); !ok || result.Category == nil || !result.Category.Archived {
		t.Fatalf("UI category archive data = %#v", uiArchived.Data)
	}
	uiCategoryCheckRaw, err := decodeUICheckCategory(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Unique"}`)))
	if err != nil {
		t.Fatal(err)
	}
	uiCategoryCheck := execute(usecases.SurfacePrivateUI, usecases.PrincipalUser, "expense_category_check_v1", uiCategoryCheckRaw)
	if check, ok := uiCategoryCheck.Data.(transactionNameCheckView); !ok || check.Name != "Unique" || !check.Available {
		t.Fatalf("UI category check data = %#v", uiCategoryCheck.Data)
	}

	uiListRaw, err := decodeUITransactionList(httptest.NewRequest(http.MethodGet, "/?limit=5&page=1", nil))
	if err != nil {
		t.Fatal(err)
	}
	_ = execute(usecases.SurfacePrivateUI, usecases.PrincipalUser, "transactions_list_v1", uiListRaw)
	uiSettings := execute(usecases.SurfacePrivateUI, usecases.PrincipalUser, "transaction_settings_get_v1", json.RawMessage(`{}`))
	if view, ok := uiSettings.Data.(TransactionSettingsView); !ok || !view.TransactionsEnabled || view.WorkspaceID != int64(workspace) {
		t.Fatalf("UI settings data = %#v", uiSettings.Data)
	}
}
