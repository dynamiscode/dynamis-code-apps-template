package catalog

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestCatalogRouteBindings(t *testing.T) {
	descriptors, err := (&Service{}).UseCases()
	if err != nil {
		t.Fatal(err)
	}
	type expected struct {
		descriptor string
		surface    usecases.Surface
		method     string
		path       string
		status     int
	}
	want := []expected{
		{"catalog_list_v1", usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/catalog", http.StatusOK},
		{"catalog_list_v1", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/catalog", http.StatusOK},
		{"catalog_create_v1", usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/catalog", http.StatusCreated},
		{"catalog_create_v1", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/catalog", http.StatusCreated},
		{"catalog_update_v1", usecases.SurfaceAPI, http.MethodPut, "/api/v1/workspaces/{workspaceId}/catalog/{entryId}", http.StatusNoContent},
		{"catalog_update_v1", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/catalog/{entryId}/edit", http.StatusOK},
		{"catalog_archive_v1", usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/catalog/{entryId}/archive", http.StatusNoContent},
		{"catalog_archive_v1", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/catalog/{entryId}/archive", http.StatusOK},
		{"catalog_unarchive_v1", usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/catalog/{entryId}/unarchive", http.StatusNoContent},
		{"catalog_unarchive_v1", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/catalog/{entryId}/unarchive", http.StatusOK},
		{"catalog_delete_v1", usecases.SurfaceAPI, http.MethodDelete, "/api/v1/workspaces/{workspaceId}/catalog/{entryId}", http.StatusNoContent},
		{"catalog_delete_v1", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/catalog/{entryId}/delete", http.StatusOK},
		{"catalog_price_add_v1", usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/catalog/{entryId}/prices", http.StatusCreated},
		{"catalog_price_add_v1", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/catalog/{entryId}/prices", http.StatusCreated},
		{"catalog_price_update_v1", usecases.SurfaceAPI, http.MethodPut, "/api/v1/workspaces/{workspaceId}/catalog/{entryId}/prices/{priceId}", http.StatusNoContent},
		{"catalog_price_update_v1", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/catalog/{entryId}/prices/{priceId}/edit", http.StatusOK},
		{"catalog_price_delete_v1", usecases.SurfaceAPI, http.MethodDelete, "/api/v1/workspaces/{workspaceId}/catalog/{entryId}/prices/{priceId}", http.StatusNoContent},
		{"catalog_price_delete_v1", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/catalog/{entryId}/prices/{priceId}/delete", http.StatusOK},
	}
	byID := make(map[string]*usecases.Descriptor, len(descriptors))
	for _, descriptor := range descriptors {
		byID[descriptor.ID] = descriptor
	}
	for _, row := range want {
		descriptor, ok := byID[row.descriptor]
		if !ok {
			t.Fatalf("missing descriptor %q", row.descriptor)
		}
		found := false
		for _, binding := range descriptor.Routes() {
			if binding.Surface == row.surface && binding.Method == row.method && binding.Path == row.path {
				found = true
				if binding.SuccessStatus != row.status {
					t.Fatalf("%s %s %s status = %d, want %d", row.descriptor, row.surface, row.path, binding.SuccessStatus, row.status)
				}
				if binding.DecodeRequest == nil {
					t.Fatalf("%s %s %s has no decoder", row.descriptor, row.surface, row.path)
				}
			}
		}
		if !found {
			t.Fatalf("%s missing route %s %s %s", row.descriptor, row.surface, row.method, row.path)
		}
	}
}

func TestCatalogRouteDecoders(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/1/catalog?includeArchived=true", nil)
	raw, err := catalogListAPIRoute(request)
	if err != nil {
		t.Fatal(err)
	}
	var list catalogListInput
	if err := json.Unmarshal(raw, &list); err != nil || !list.IncludeArchived {
		t.Fatalf("list api decode = %s, %v", raw, err)
	}
	raw, err = catalogListUIRoute(httptest.NewRequest(http.MethodGet, "/_internal/ui/v1/workspaces/1/catalog", nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &list); err != nil || !list.IncludeArchived {
		t.Fatalf("list ui decode = %s, %v", raw, err)
	}

	createRequest := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/1/catalog",
		strings.NewReader(`{"name":"Visit","durationMinutes":30,"price":{"amount":"12.00","currency":"USD"}}`))
	raw, err = catalogCreateUIRoute(createRequest)
	if err != nil {
		t.Fatal(err)
	}
	var create catalogCreateInput
	if err := json.Unmarshal(raw, &create); err != nil {
		t.Fatal(err)
	}
	if create.Name != "Visit" || create.DurationMinutes == nil || *create.DurationMinutes != 30 ||
		len(create.Prices) != 1 || create.Prices[0].Mode != "fixed" || create.Prices[0].Variant != "Standard" || create.Prices[0].Amount == nil || *create.Prices[0].Amount != "12.00" {
		t.Fatalf("create ui decode = %+v", create)
	}
	manualRequest := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/1/catalog",
		strings.NewReader(`{"name":"Visit","price":{"currency":"USD"}}`))
	raw, err = catalogCreateUIRoute(manualRequest)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &create); err != nil || len(create.Prices) != 1 || create.Prices[0].Mode != "manual" || create.Prices[0].Variant != "Standard" {
		t.Fatalf("manual create ui decode = %s, %+v", raw, create)
	}

	updateRequest := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/1/catalog/e1", strings.NewReader(`{"name":"Updated"}`))
	updateRequest.SetPathValue("entryId", "e1")
	updateRequest.Header.Set("If-Match", `"v4"`)
	raw, err = catalogUpdateAPIRoute(updateRequest)
	if err != nil {
		t.Fatal(err)
	}
	var update catalogUpdateInput
	if err := json.Unmarshal(raw, &update); err != nil || update.EntryID != "e1" || update.Revision != 4 || update.Name != "Updated" {
		t.Fatalf("update api decode = %s, %+v, %v", raw, update, err)
	}
	missingMatch := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/1/catalog/e1", strings.NewReader(`{"name":"Updated"}`))
	missingMatch.SetPathValue("entryId", "e1")
	raw, err = catalogUpdateAPIRoute(missingMatch)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &update); err != nil || update.Revision != -1 {
		t.Fatalf("missing If-Match decode = %s, %+v, %v", raw, update, err)
	}
	malformedMatch := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/1/catalog/e1", strings.NewReader(`{"name":"Updated"}`))
	malformedMatch.SetPathValue("entryId", "e1")
	malformedMatch.Header.Set("If-Match", "v1")
	raw, err = catalogUpdateAPIRoute(malformedMatch)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &update); err != nil || update.Revision != -2 {
		t.Fatalf("malformed If-Match decode = %s, %+v, %v", raw, update, err)
	}
	updateUI := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/1/catalog/e1/edit", strings.NewReader(`{"name":"Updated","revision":3}`))
	updateUI.SetPathValue("entryId", "e1")
	raw, err = catalogUpdateUIRoute(updateUI)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &update); err != nil || update.EntryID != "e1" || update.Revision != 3 {
		t.Fatalf("update ui decode = %s, %+v, %v", raw, update, err)
	}

	restoreAsArchive := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/1/catalog/e1/archive", strings.NewReader(`{"archived":false}`))
	if _, err := catalogArchiveUIRoute(restoreAsArchive); err == nil {
		t.Fatal("archive accepted a restore request")
	}

	deleteUI := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/1/catalog/e1/delete", strings.NewReader(`{"confirm":true}`))
	deleteUI.SetPathValue("entryId", "e1")
	raw, err = catalogDeleteUIRoute(deleteUI)
	if err != nil {
		t.Fatal(err)
	}
	var entry catalogEntryInput
	if err := json.Unmarshal(raw, &entry); err != nil || entry.EntryID != "e1" {
		t.Fatalf("delete ui decode = %s, %+v, %v", raw, entry, err)
	}
	unconfirmed := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/1/catalog/e1/delete", strings.NewReader(`{"confirm":false}`))
	unconfirmed.SetPathValue("entryId", "e1")
	if _, err := catalogDeleteUIRoute(unconfirmed); err == nil {
		t.Fatal("delete ui accepted unconfirmed request")
	}

	priceRequest := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/1/catalog/e1/prices/p1", strings.NewReader(`{"mode":"manual","currency":"USD","variant":"Visit"}`))
	priceRequest.SetPathValue("entryId", "e1")
	priceRequest.SetPathValue("priceId", "p1")
	raw, err = catalogPriceUpdateAPIRoute(priceRequest)
	if err != nil {
		t.Fatal(err)
	}
	var price catalogPriceUpdateInput
	if err := json.Unmarshal(raw, &price); err != nil || price.EntryID != "e1" || price.PriceID != "p1" || price.Revision != 0 || price.Mode != "manual" {
		t.Fatalf("price update api decode = %s, %+v, %v", raw, price, err)
	}

	descriptors, err := (&Service{}).UseCases()
	if err != nil {
		t.Fatal(err)
	}
	var uiDecoder func(*http.Request) (json.RawMessage, error)
	for _, descriptor := range descriptors {
		if descriptor.ID != "catalog_price_update_v1" {
			continue
		}
		for _, binding := range descriptor.Routes() {
			if binding.Surface == usecases.SurfacePrivateUI {
				uiDecoder = binding.DecodeRequest
			}
		}
	}
	if uiDecoder == nil {
		t.Fatal("catalog_price_update_v1 has no private UI decoder")
	}
	archiveUI := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/1/catalog/e1/archive", strings.NewReader(`{"archived":true}`))
	archiveUI.SetPathValue("entryId", "e1")
	if raw, err := catalogArchiveUIRoute(archiveUI); err != nil {
		t.Fatalf("archive ui decode: %v", err)
	} else if err := json.Unmarshal(raw, &entry); err != nil || entry.EntryID != "e1" {
		t.Fatalf("archive ui decode = %s, %+v, %v", raw, entry, err)
	}
	noArchiveFlag := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/1/catalog/e1/archive", strings.NewReader(`{}`))
	noArchiveFlag.SetPathValue("entryId", "e1")
	if _, err := catalogArchiveUIRoute(noArchiveFlag); err == nil {
		t.Fatal("archive ui accepted missing archived flag")
	}

	priceUI := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/1/catalog/e1/prices/p1/edit", strings.NewReader(`{"mode":"manual","currency":"USD","variant":"Visit","revision":7}`))
	priceUI.SetPathValue("entryId", "e1")
	priceUI.SetPathValue("priceId", "p1")
	raw, err = uiDecoder(priceUI)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &price); err != nil || price.EntryID != "e1" || price.PriceID != "p1" || price.Revision != 7 || price.Mode != "manual" {
		t.Fatalf("price update ui decode = %s, %+v, %v", raw, price, err)
	}
}
