package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestCurrencySettingsStaleFormPreservesNewerDefault(t *testing.T) {
	ctx := context.Background()
	h, auth, workspaceID, owner, db := testWebWithMFARawDB(t, 1, false)
	service := currency.NewService(db, auth)
	principal, err := auth.Authorize(ctx, owner.UserID, workspaceID, "currencies:update")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SetCurrencies(ctx, principal, workspaceID, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "EUR", Decimals: 2}}); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspaceID.String() + "/settings/currencies"
	routes := h.Routes()
	var snapshot []string
	for i := range 2 {
		page := request(routes, http.MethodGet, path, nil, cookies, nil)
		if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `name="default" value="USD" checked`) || !strings.Contains(page.Body.String(), `name="default" value="EUR"`) {
			t.Fatalf("form %d did not show the initial currency configuration: %d %s", i+1, page.Code, page.Body.String())
		}
		snapshot = currencySnapshots(t, page.Body.String())
	}
	first := url.Values{"csrf": {session.CSRFSecret}, "default": {"EUR"}, "snapshot": snapshot}
	stale := url.Values{"csrf": {session.CSRFSecret}, "default": {"USD"}, "new_code": {"GBP"}, "snapshot": snapshot}
	response := request(routes, http.MethodPost, path, first, cookies, nil)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("first save: %d %s", response.Code, response.Body.String())
	}
	response = request(routes, http.MethodPost, path, stale, cookies, nil)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `value="GBP" selected`) || !strings.Contains(response.Body.String(), `name="default" value="USD" checked`) {
		t.Fatalf("stale save did not retain draft: %d %s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	if !strings.Contains(body, "Current saved currencies") || !strings.Contains(body, "EUR — Default currency") || !strings.Contains(body, "Reload currency settings") {
		t.Fatal("stale save did not show the current default and recovery link")
	}
	currencies, err := service.ListCurrencies(ctx, principal, workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	var defaultCode string
	var hasGBP bool
	for _, c := range currencies {
		if c.Default {
			defaultCode = c.Code
		}
		if c.Code == "GBP" {
			hasGBP = true
		}
	}
	if defaultCode != "EUR" {
		t.Fatalf("stale save lost the newer default: got %q, currencies: %+v", defaultCode, currencies)
	}
	if hasGBP {
		t.Fatalf("stale save added GBP: %+v", currencies)
	}
}

func TestCurrencySettingsRejectsTamperedSnapshot(t *testing.T) {
	ctx := context.Background()
	h, auth, workspaceID, owner, db := testWebWithMFARawDB(t, 1, false)
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspaceID.String() + "/settings/currencies"
	form := url.Values{"csrf": {session.CSRFSecret}, "default": {"USD"}, "snapshot": {`{"Code":"USD","Decimals":3,"Default":true}`}}
	response := request(h.Routes(), http.MethodPost, path, form, cookies, nil)
	if response.Code != http.StatusConflict {
		t.Fatalf("tampered snapshot: %d %s", response.Code, response.Body.String())
	}
	principal, err := auth.Authorize(ctx, owner.UserID, workspaceID, "currencies:read")
	if err != nil {
		t.Fatal(err)
	}
	got, err := currency.NewService(db, auth).ListCurrencies(ctx, principal, workspaceID)
	if err != nil || len(got) != 1 || got[0] != (currency.Currency{Code: "USD", Decimals: 2, Default: true}) {
		t.Fatalf("tampered save changed currencies: %+v, %v", got, err)
	}
}

func TestCurrencySettingsRejectsABASnapshot(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		name := "service"
		if legacy {
			name = "legacy SQL"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			h, auth, workspaceID, owner, db := testWebWithMFARawDB(t, 1, false)
			service := currency.NewService(db, auth)
			principal, err := auth.Authorize(ctx, owner.UserID, workspaceID, "currencies:update")
			if err != nil {
				t.Fatal(err)
			}
			session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
			path := "/workspaces/" + workspaceID.String() + "/settings/currencies"
			page := request(h.Routes(), http.MethodGet, path, nil, cookies, nil)
			if page.Code != http.StatusOK {
				t.Fatalf("page: %d", page.Code)
			}
			snapshot := currencySnapshots(t, page.Body.String())
			if legacy {
				if _, err := db.ExecContext(ctx, `INSERT INTO workspace_currencies (workspace_id, code, decimals, is_default) VALUES ($1, 'EUR', 2, FALSE)`, workspaceID); err != nil {
					t.Fatal(err)
				}
				if _, err := db.ExecContext(ctx, `DELETE FROM workspace_currencies WHERE workspace_id = $1 AND code = 'EUR'`, workspaceID); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := service.SetCurrencies(ctx, principal, workspaceID, []currency.Currency{{Code: "EUR", Decimals: 2, Default: true}}); err != nil {
					t.Fatal(err)
				}
				if err := service.SetCurrencies(ctx, principal, workspaceID, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}}); err != nil {
					t.Fatal(err)
				}
			}
			form := url.Values{"csrf": {session.CSRFSecret}, "default": {"USD"}, "new_code": {"GBP"}, "snapshot": snapshot}
			response := request(h.Routes(), http.MethodPost, path, form, cookies, nil)
			if response.Code != http.StatusConflict {
				t.Fatalf("stale save: %d %s", response.Code, response.Body.String())
			}
			got, err := service.ListCurrencies(ctx, principal, workspaceID)
			if err != nil || len(got) != 1 || got[0] != (currency.Currency{Code: "USD", Decimals: 2, Default: true}) {
				t.Fatalf("stale save changed currencies: %+v, %v", got, err)
			}
		})
	}
}
