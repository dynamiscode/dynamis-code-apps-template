package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestTransactionDetailsUnavailableRelatedValues(t *testing.T) {
	ctx := context.Background()
	h, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	service := transactions.NewService(db, auth)
	h.EnableTransactions(service)
	h.clients = clients.NewService(db, config.SQLite, auth, 10)
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, "transactions:create")
	if err != nil {
		t.Fatal(err)
	}
	entry, err := service.Create(ctx, actor, workspace, transactions.Input{Description: "Visible entry", Direction: "out", AmountMinor: 125, Currency: "USD", PaymentMethod: "card", OccurredOn: "2026-01-02"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?,'transaction-reader',1,'Transaction reader','[]','[{"Permission":"transactions:read"}]')`, workspace); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var user identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES ('transaction-reader@example.com',?) RETURNING id`, now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES (?,?,'member',?) RETURNING id`, workspace, user, now).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id,member_id,role_id) VALUES (?,?,'transaction-reader')`, workspace, member); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	path := "/workspaces/" + workspace.String() + "/transactions?details=" + entry.ID.String()
	for _, locale := range []struct{ code, unavailable string }{{"en", "Unavailable"}, {"es", "No disponible"}} {
		cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}, {Name: "locale", Value: locale.code}}
		page := request(h.Routes(), http.MethodGet, path, nil, cookies, nil)
		body := page.Body.String()
		if page.Code != http.StatusOK || !strings.Contains(body, "Visible entry") || strings.Count(body, locale.unavailable) < 3 || strings.Contains(body, "Former member") || strings.Contains(body, "Exmiembro") || strings.Contains(body, "USD") || strings.Contains(body, "owner@example.com") {
			t.Fatalf("%s restricted details: %d %s", locale.code, page.Code, body)
		}
	}
}

func TestTransactionsNavigationMatchesAccessiblePage(t *testing.T) {
	h, auth, workspace, _, db := testWebWithMFARawDB(t, 10, false)
	h.EnableTransactions(transactions.NewService(db, auth))
	h.clients = clients.NewService(db, config.SQLite, auth, 10)
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?,'transaction-nav',1,'Transaction navigation','[]','[]')`, workspace); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var user identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES ('transaction-nav@example.com',?) RETURNING id`, now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES (?,?,'member',?) RETURNING id`, workspace, user, now).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id,member_id,role_id) VALUES (?,?,'transaction-nav')`, workspace, member); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(context.Background(), user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/transactions"
	for _, tc := range []struct {
		name, grants string
		link         bool
		status       int
		createOnly   bool
	}{
		{"conditional read", `[{"Permission":"transactions:read","Conditions":["created_by_current_member"]}]`, false, http.StatusForbidden, false},
		{"conditional read and create", `[{"Permission":"transactions:read","Conditions":["created_by_current_member"]},{"Permission":"transactions:create"}]`, true, http.StatusOK, true},
		{"create only", `[{"Permission":"transactions:create"}]`, true, http.StatusOK, true},
		{"unrestricted read", `[{"Permission":"transactions:read"}]`, true, http.StatusOK, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := db.Exec(`UPDATE workspace_roles SET grants = ?, version = version + 1 WHERE workspace_id = ? AND id = 'transaction-nav'`, tc.grants, workspace); err != nil {
				t.Fatal(err)
			}
			home := request(h.Routes(), http.MethodGet, "/", nil, cookies, nil)
			if home.Code != http.StatusOK || strings.Contains(home.Body.String(), `href="`+path+`"`) != tc.link {
				t.Fatalf("navigation status=%d link=%v", home.Code, tc.link)
			}
			page := request(h.Routes(), http.MethodGet, path, nil, cookies, nil)
			if page.Code != tc.status {
				t.Fatalf("transactions page status=%d, want %d", page.Code, tc.status)
			}
			if tc.createOnly && (!strings.Contains(page.Body.String(), `id="transactions-create-form"`) || strings.Contains(page.Body.String(), `id="list-results"`)) {
				t.Fatal("create-only page exposes list or lacks create form")
			}
		})
	}
}

func TestTransactionsSettingsCreateWithoutRead(t *testing.T) {
	h, auth, workspace, _, db := testWebWithMFARawDB(t, 10, false)
	h.EnableTransactions(transactions.NewService(db, auth))
	grants := `[{"Permission":"payment_methods:create"},{"Permission":"payment_methods:update"},{"Permission":"expense_categories:create"},{"Permission":"expense_categories:update"},{"Permission":"expense_categories:archive"}]`
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?,'transaction-creator',1,'Transaction creator','[]',?)`, workspace, grants); err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES ('transaction-creator@example.com',?) RETURNING id`, now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES (?,?,'member',?) RETURNING id`, workspace, user, now).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id,member_id,role_id) VALUES (?,?,'transaction-creator')`, workspace, member); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(context.Background(), user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	base := "/workspaces/" + workspace.String()
	for _, tc := range []struct{ page, path, name, table, column string }{
		{"/settings/transactions/methods", "/transactions/methods", "Private method", "transactions_payment_methods", "display_name"},
		{"/settings/transactions/categories", "/transactions/categories", "Private category", "transactions_expense_categories", "name"},
	} {
		page := request(h.Routes(), http.MethodGet, base+tc.page, nil, cookies, nil)
		if page.Code != http.StatusOK || strings.Contains(page.Body.String(), "Private method") || strings.Contains(page.Body.String(), "Private category") {
			t.Fatalf("create-only page %s: %d", tc.page, page.Code)
		}
		form := url.Values{"csrf": {session.CSRFSecret}, "name": {tc.name}, "enabled": {"true"}}
		result := request(h.Routes(), http.MethodPost, base+tc.path, form, cookies, nil)
		if result.Code != http.StatusOK || !strings.Contains(result.Body.String(), "The request was processed.") || strings.Contains(result.Body.String(), tc.name) || result.Header().Get("Location") != "" {
			t.Fatalf("create-only write %s: %d %s", tc.path, result.Code, result.Body)
		}
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM `+tc.table+` WHERE workspace_id = ? AND `+tc.column+` = ?`, workspace, tc.name).Scan(&count); err != nil || count != 1 {
			t.Fatalf("write %s count=%d err=%v", tc.path, count, err)
		}
	}
	methodPath := base + "/transactions/methods"
	methodForm := func(id, name string, enabled bool) url.Values {
		values := url.Values{"csrf": {session.CSRFSecret}, "id": {id}, "name": {name}}
		if enabled {
			values.Set("enabled", "true")
		}
		return values
	}
	var methodID string
	if err := db.QueryRow(`SELECT name FROM transactions_payment_methods WHERE workspace_id = ? AND display_name = ?`, workspace, "Private method").Scan(&methodID); err != nil {
		t.Fatal(err)
	}
	validMethod := request(h.Routes(), http.MethodPost, methodPath, methodForm(methodID, "Renamed private method", true), cookies, nil)
	if validMethod.Code != http.StatusOK || !strings.Contains(validMethod.Body.String(), "The request was processed.") {
		t.Fatalf("blind method update: %d %s", validMethod.Code, validMethod.Body)
	}
	var renamedMethod string
	if err := db.QueryRow(`SELECT display_name FROM transactions_payment_methods WHERE workspace_id = ? AND name = ?`, workspace, methodID).Scan(&renamedMethod); err != nil || renamedMethod != "Renamed private method" {
		t.Fatalf("method update name=%q err=%v", renamedMethod, err)
	}
	for name, form := range map[string]url.Values{
		"missing":   methodForm("missing-method", "Missing method", true),
		"duplicate": methodForm("", "Renamed private method", true),
	} {
		response := request(h.Routes(), http.MethodPost, methodPath, form, cookies, nil)
		if response.Code != validMethod.Code || response.Body.String() != validMethod.Body.String() || response.Header().Get("Location") != validMethod.Header().Get("Location") {
			t.Errorf("blind method %s differs from success: %d %s", name, response.Code, response.Body)
		}
	}
	var duplicateMethods int
	if err := db.QueryRow(`SELECT COUNT(*) FROM transactions_payment_methods WHERE workspace_id = ? AND display_name = ?`, workspace, "Renamed private method").Scan(&duplicateMethods); err != nil || duplicateMethods != 1 {
		t.Fatalf("duplicate method count=%d err=%v", duplicateMethods, err)
	}
	invalidMethod := request(h.Routes(), http.MethodPost, methodPath, methodForm("", " ", true), cookies, nil)
	if invalidMethod.Code != http.StatusUnprocessableEntity {
		t.Errorf("invalid method syntax: %d", invalidMethod.Code)
	}
	if _, err := db.Exec(`UPDATE transactions_payment_methods SET enabled = CASE WHEN name = ? THEN TRUE ELSE FALSE END WHERE workspace_id = ?`, methodID, workspace); err != nil {
		t.Fatal(err)
	}
	last := request(h.Routes(), http.MethodPost, methodPath, methodForm(methodID, "Renamed private method", false), cookies, nil)
	if last.Code != validMethod.Code || last.Body.String() != validMethod.Body.String() || last.Header().Get("Location") != validMethod.Header().Get("Location") {
		t.Errorf("blind last method differs from success: %d %s", last.Code, last.Body)
	}
	var enabled bool
	if err := db.QueryRow(`SELECT enabled FROM transactions_payment_methods WHERE workspace_id = ? AND name = ?`, workspace, methodID).Scan(&enabled); err != nil || !enabled {
		t.Fatalf("last method changed: enabled=%v err=%v", enabled, err)
	}
	var categoryID int64
	if err := db.QueryRow(`SELECT id FROM transactions_expense_categories WHERE workspace_id = ? AND name = ?`, workspace, "Private category").Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	categoryPath := base + "/transactions/categories/"
	categoryForm := func(name, action string) url.Values {
		return url.Values{"csrf": {session.CSRFSecret}, "name": {name}, "action": {action}}
	}
	categoryURL := categoryPath + transactions.CategoryID(categoryID).String()
	validCategory := request(h.Routes(), http.MethodPost, categoryURL, categoryForm("Renamed private category", "rename"), cookies, nil)
	if validCategory.Code != http.StatusOK || !strings.Contains(validCategory.Body.String(), "The request was processed.") {
		t.Fatalf("blind category update: %d %s", validCategory.Code, validCategory.Body)
	}
	missingCategory := categoryPath + transactions.CategoryID(categoryID+100000).String()
	for name, tc := range map[string]struct {
		path string
		form url.Values
	}{
		"missing":   {missingCategory, categoryForm("Missing category", "rename")},
		"duplicate": {base + "/transactions/categories", categoryForm("Renamed private category", "")},
	} {
		response := request(h.Routes(), http.MethodPost, tc.path, tc.form, cookies, nil)
		if response.Code != validCategory.Code || response.Body.String() != validCategory.Body.String() || response.Header().Get("Location") != validCategory.Header().Get("Location") {
			t.Errorf("blind category %s differs from success: %d %s", name, response.Code, response.Body)
		}
	}
	archived := request(h.Routes(), http.MethodPost, categoryURL, categoryForm("", "archive"), cookies, nil)
	if archived.Code != validCategory.Code || archived.Body.String() != validCategory.Body.String() {
		t.Fatalf("blind archive differs from success: %d %s", archived.Code, archived.Body)
	}
	archivedAgain := request(h.Routes(), http.MethodPost, categoryURL, categoryForm("", "archive"), cookies, nil)
	if archivedAgain.Code != validCategory.Code || archivedAgain.Body.String() != validCategory.Body.String() {
		t.Errorf("blind archived category differs from success: %d %s", archivedAgain.Code, archivedAgain.Body)
	}
	invalidCategory := request(h.Routes(), http.MethodPost, base+"/transactions/categories", categoryForm(" ", ""), cookies, nil)
	if invalidCategory.Code != http.StatusUnprocessableEntity {
		t.Errorf("invalid category syntax: %d", invalidCategory.Code)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM transactions_expense_categories WHERE workspace_id = ? AND name = ? AND archived = TRUE`, workspace, "Renamed private category").Scan(&count); err != nil || count != 1 {
		t.Fatalf("archived category count=%d err=%v", count, err)
	}
}

func TestTransactionsCreateWithoutTransactionRead(t *testing.T) {
	h, auth, workspace, _, db := testWebWithMFARawDB(t, 10, false)
	h.EnableTransactions(transactions.NewService(db, auth))
	h.clients = clients.NewService(db, config.SQLite, auth, 10)
	grants := `[{"Permission":"transactions:create"},{"Permission":"transactions:update"},{"Permission":"transactions:void"},{"Permission":"currencies:read"},{"Permission":"payment_methods:read"}]`
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?,'entry-creator',1,'Entry creator','[]',?)`, workspace, grants); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var user identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES ('entry-creator@example.com',?) RETURNING id`, now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES (?,?,'member',?) RETURNING id`, workspace, user, now).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id,member_id,role_id) VALUES (?,?,'entry-creator')`, workspace, member); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(context.Background(), user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/transactions"
	page := request(h.Routes(), http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `id="transactions-create-form"`) || strings.Contains(page.Body.String(), `id="list-results"`) {
		t.Fatalf("create-only page: %d", page.Code)
	}
	form := url.Values{"csrf": {session.CSRFSecret}, "description": {"Private receipt"}, "direction": {"in"}, "amount_minor": {"125"}, "currency": {"USD"}, "payment_method": {"cash"}, "occurred_on": {"2026-01-02"}}
	result := request(h.Routes(), http.MethodPost, path, form, cookies, nil)
	if result.Code != http.StatusOK || !strings.Contains(result.Body.String(), "The request was processed.") || strings.Contains(result.Body.String(), "Private receipt") || result.Header().Get("Location") != "" {
		t.Fatalf("create-only write: %d %s", result.Code, result.Body)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM transactions_entries WHERE workspace_id = ? AND description = ?`, workspace, "Private receipt").Scan(&count); err != nil || count != 1 {
		t.Fatalf("receipt count=%d err=%v", count, err)
	}
	var entryID int64
	if err := db.QueryRow(`SELECT id FROM transactions_entries WHERE workspace_id = ? AND description = ?`, workspace, "Private receipt").Scan(&entryID); err != nil {
		t.Fatal(err)
	}
	receiptID := entryID
	entryPath := path + "/entries/" + transactions.EntryID(entryID).String()
	update := request(h.Routes(), http.MethodPost, entryPath+"/field", url.Values{"csrf": {session.CSRFSecret}, "version": {"1"}, "field": {"description"}, "value": {"Updated private receipt"}, "kind": {"non_refund"}}, cookies, nil)
	if update.Code != http.StatusOK || !strings.Contains(update.Body.String(), "The request was processed.") || strings.Contains(update.Body.String(), "Updated private receipt") {
		t.Fatalf("update-only result: %d %s", update.Code, update.Body)
	}
	missingPath := path + "/entries/" + transactions.EntryID(entryID+100000).String()
	for _, locale := range []struct{ code, message string }{
		{"en", "You need unrestricted transaction read access to create or correct a refund. Ask a workspace administrator for access."},
		{"es", "Necesitas acceso de lectura sin restricciones a los movimientos para crear o corregir un reembolso. Solicita acceso a una persona administradora del espacio de trabajo."},
	} {
		localizedCookies := append(append([]*http.Cookie(nil), cookies...), &http.Cookie{Name: "locale", Value: locale.code})
		for _, operation := range []struct {
			existing, missing string
			form              url.Values
		}{
			{entryPath + "/field", missingPath + "/field", url.Values{"csrf": {session.CSRFSecret}, "version": {"1"}, "field": {"description"}, "value": {"No disclosure"}, "kind": {"refund"}}},
			{entryPath + "/void", missingPath + "/void", url.Values{"csrf": {session.CSRFSecret}, "confirm_void": {"yes"}, "kind": {"refund"}}},
		} {
			existing := request(h.Routes(), http.MethodPost, operation.existing, operation.form, localizedCookies, nil)
			missing := request(h.Routes(), http.MethodPost, operation.missing, operation.form, localizedCookies, nil)
			if existing.Code != http.StatusForbidden || missing.Code != existing.Code || missing.Body.String() != existing.Body.String() || !strings.Contains(existing.Body.String(), locale.message) {
				t.Fatalf("%s refund denial differs or lacks guidance: %d / %d, %s", locale.code, existing.Code, missing.Code, existing.Body)
			}
		}
		refundForm := url.Values{"csrf": {session.CSRFSecret}, "description": {"Refund"}, "direction": {"out"}, "amount_minor": {"10"}, "currency": {"USD"}, "payment_method": {"cash"}, "occurred_on": {"2026-01-02"}}
		refundForm.Set("refund_of_entry_id", transactions.EntryID(receiptID).String())
		existing := request(h.Routes(), http.MethodPost, path, refundForm, localizedCookies, nil)
		refundForm.Set("refund_of_entry_id", transactions.EntryID(receiptID+100000).String())
		missing := request(h.Routes(), http.MethodPost, path, refundForm, localizedCookies, nil)
		if existing.Code != http.StatusForbidden || missing.Code != existing.Code || missing.Body.String() != existing.Body.String() || !strings.Contains(existing.Body.String(), locale.message) {
			t.Fatalf("%s refund creation denial differs or lacks guidance: %d / %d, %s", locale.code, existing.Code, missing.Code, existing.Body)
		}
	}
	voided := request(h.Routes(), http.MethodPost, entryPath+"/void", url.Values{"csrf": {session.CSRFSecret}, "confirm_void": {"yes"}, "kind": {"non_refund"}}, cookies, nil)
	if voided.Code != http.StatusOK || !strings.Contains(voided.Body.String(), "The request was processed.") || strings.Contains(voided.Body.String(), "Updated private receipt") {
		t.Fatalf("blind receipt void: %d %s", voided.Code, voided.Body)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM transactions_entries WHERE workspace_id = ? AND id = ? AND voided_at IS NULL`, workspace, entryID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("receipt unexpectedly voided count=%d err=%v", count, err)
	}
	form.Set("description", "Private expense")
	form.Set("direction", "out")
	result = request(h.Routes(), http.MethodPost, path, form, cookies, nil)
	if result.Code != http.StatusOK || !strings.Contains(result.Body.String(), "The request was processed.") || strings.Contains(result.Body.String(), "Private expense") {
		t.Fatalf("expense create-only result: %d %s", result.Code, result.Body)
	}
	if err := db.QueryRow(`SELECT id FROM transactions_entries WHERE workspace_id = ? AND description = ?`, workspace, "Private expense").Scan(&entryID); err != nil {
		t.Fatal(err)
	}
	entryPath = path + "/entries/" + transactions.EntryID(entryID).String()
	update = request(h.Routes(), http.MethodPost, entryPath+"/field", url.Values{"csrf": {session.CSRFSecret}, "version": {"1"}, "field": {"description"}, "value": {"Updated private expense"}, "kind": {"non_refund"}}, cookies, nil)
	if update.Code != http.StatusOK || !strings.Contains(update.Body.String(), "The request was processed.") || strings.Contains(update.Body.String(), "Updated private expense") {
		t.Fatalf("expense update-only result: %d %s", update.Code, update.Body)
	}
	for name, target := range map[string]string{"stale": entryPath, "missing": missingPath} {
		response := request(h.Routes(), http.MethodPost, target+"/field", url.Values{"csrf": {session.CSRFSecret}, "version": {"1"}, "field": {"description"}, "value": {"Hidden attempt"}, "kind": {"non_refund"}}, cookies, nil)
		if response.Code != update.Code || response.Body.String() != update.Body.String() {
			t.Errorf("blind %s update differs from success: %d %s", name, response.Code, response.Body)
		}
	}
	voided = request(h.Routes(), http.MethodPost, entryPath+"/void", url.Values{"csrf": {session.CSRFSecret}, "confirm_void": {"yes"}, "kind": {"non_refund"}}, cookies, nil)
	if voided.Code != http.StatusOK || !strings.Contains(voided.Body.String(), "The request was processed.") || strings.Contains(voided.Body.String(), "Updated private expense") {
		t.Fatalf("expense void-only result: %d %s", voided.Code, voided.Body)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM transactions_entries WHERE workspace_id = ? AND id = ? AND description = ? AND voided_at IS NOT NULL`, workspace, entryID, "Updated private expense").Scan(&count); err != nil || count != 1 {
		t.Fatalf("expense update/void count=%d err=%v", count, err)
	}
	grants = `[{"Permission":"transactions:read"},{"Permission":"transactions:create"},{"Permission":"transactions:update"},{"Permission":"transactions:void"},{"Permission":"currencies:read"},{"Permission":"payment_methods:read"}]`
	if _, err := db.Exec(`UPDATE workspace_roles SET grants = ?, version = version + 1 WHERE workspace_id = ? AND id = 'entry-creator'`, grants, workspace); err != nil {
		t.Fatal(err)
	}
	refundForm := url.Values{"csrf": {session.CSRFSecret}, "entry_page": {"1"}, "correction_action": {"refund:" + transactions.EntryID(receiptID).String()}}
	refundPage := request(h.Routes(), http.MethodPost, path, refundForm, cookies, nil)
	if refundPage.Code != http.StatusOK || !strings.Contains(refundPage.Body.String(), `name="refund_of_entry_id"`) {
		t.Fatalf("refund preparation without category read: %d %s", refundPage.Code, refundPage.Body)
	}
}
