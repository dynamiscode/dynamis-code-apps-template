package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestTransactionsREST(t *testing.T) {
	_, db, workspace, ownerToken := testHandler(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_currencies (workspace_id, code, decimals, is_default) VALUES ($1, 'USD', 2, TRUE), ($1, 'EUR', 2, FALSE)`, identity.ParseWorkspaceIDOrZero(workspace)); err != nil {
		t.Fatal(err)
	}
	h := &handler{identity: auth, transactions: transactions.NewService(db, auth)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/transactions/entries", h.listTransactionsEntries)
	mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/transactions/totals", h.transactionsTotals)
	mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/transactions/entries", h.createTransactionsEntry)
	mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/transactions/entries/{entryId}/void", h.voidTransactionsEntry)
	mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/transactions/methods", h.listTransactionsMethods)
	mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/transactions/categories", h.listTransactionsCategories)
	mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/transactions/categories", h.changeTransactionsCategory)
	mux.HandleFunc("PATCH /api/v1/workspaces/{workspaceId}/transactions/categories/{categoryId}", h.changeTransactionsCategory)
	mux.HandleFunc("DELETE /api/v1/workspaces/{workspaceId}/transactions/categories/{categoryId}", h.changeTransactionsCategory)
	mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/transactions/methods", h.saveTransactionsMethod)
	mux.HandleFunc("PUT /api/v1/workspaces/{workspaceId}/transactions/methods", h.saveTransactionsMethod)
	path := "/api/v1/workspaces/" + workspace + "/transactions"

	receipt := serveAuthorized(mux, http.MethodPost, path+"/entries", `{"description":"Receipt","direction":"in","amountMinor":1200,"currency":"USD","paymentMethod":"cash","occurredOn":"2024-01-01"}`, ownerToken, nil)
	var receiptEntry struct {
		ID string `json:"id"`
	}
	if receipt.Code != http.StatusCreated || json.Unmarshal(receipt.Body.Bytes(), &receiptEntry) != nil || receiptEntry.ID == "" {
		t.Fatalf("totals receipt = %d %s", receipt.Code, receipt.Body.String())
	}
	for _, entry := range []string{
		`{"description":"Refund","direction":"out","amountMinor":200,"currency":"USD","paymentMethod":"cash","occurredOn":"2024-01-31","refundOfEntryId":"` + receiptEntry.ID + `"}`,
		`{"description":"Receipt","direction":"in","amountMinor":500,"currency":"EUR","paymentMethod":"card","occurredOn":"2024-01-15"}`,
		`{"description":"Receipt","direction":"in","amountMinor":900,"currency":"USD","paymentMethod":"cash","occurredOn":"2024-02-01"}`,
	} {
		response := serveAuthorized(mux, http.MethodPost, path+"/entries", entry, ownerToken, nil)
		if response.Code != http.StatusCreated {
			t.Fatalf("totals entry = %d %s", response.Code, response.Body.String())
		}
	}
	voidCandidate := serveAuthorized(mux, http.MethodPost, path+"/entries", `{"description":"Receipt","direction":"in","amountMinor":777,"currency":"USD","paymentMethod":"cash","occurredOn":"2024-01-15"}`, ownerToken, nil)
	var voidEntry struct {
		ID string `json:"id"`
	}
	if voidCandidate.Code != http.StatusCreated || json.Unmarshal(voidCandidate.Body.Bytes(), &voidEntry) != nil || voidEntry.ID == "" {
		t.Fatalf("totals void candidate = %d %s", voidCandidate.Code, voidCandidate.Body.String())
	}
	if voided := serveAuthorized(mux, http.MethodPost, path+"/entries/"+voidEntry.ID+"/void", `{"kind":"non_refund"}`, ownerToken, nil); voided.Code != http.StatusOK {
		t.Fatalf("totals void = %d %s", voided.Code, voided.Body.String())
	}
	response := serveAuthorized(mux, http.MethodGet, path+"/totals?period=custom&start=2024-01-01&end=2024-01-31", "", ownerToken, nil)
	var totals transactions.Totals
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &totals) != nil || len(totals.Currencies) != 2 {
		t.Fatalf("totals = %d %s", response.Code, response.Body.String())
	}
	if totals.Currencies[0].Currency != "EUR" || totals.Currencies[0].MoneyIn != "500" || totals.Currencies[1].Currency != "USD" || totals.Currencies[1].MoneyIn != "1200" || totals.Currencies[1].MoneyOut != "200" || totals.Currencies[1].Net != "1000" || len(totals.Currencies[1].Categories) != 1 || !totals.Currencies[1].Categories[0].Uncategorized {
		t.Fatalf("currency totals = %+v", totals.Currencies)
	}
	if response := serveAuthorized(mux, http.MethodGet, path+"/totals?period=custom&start=2024-02-01&end=2024-01-01", "", ownerToken, nil); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid totals period = %d %s", response.Code, response.Body.String())
	}

	empty := serveAuthorized(mux, http.MethodGet, path+"/categories", "", ownerToken, nil)
	if empty.Code != http.StatusOK || strings.TrimSpace(empty.Body.String()) != "[]" {
		t.Fatalf("categories = %d %s", empty.Code, empty.Body.String())
	}
	createdCategory := serveAuthorized(mux, http.MethodPost, path+"/categories", `{"name":"Rent"}`, ownerToken, nil)
	var category transactions.Category
	if createdCategory.Code != http.StatusCreated || json.Unmarshal(createdCategory.Body.Bytes(), &category) != nil {
		t.Fatalf("create category = %d %s", createdCategory.Code, createdCategory.Body.String())
	}
	categoryPath := path + "/categories/" + category.ID.String()
	out := `{"description":"Expense","direction":"out","amountMinor":1,"currency":"USD","paymentMethod":"cash","categoryId":"` + category.ID.String() + `"}`
	in := strings.Replace(out, `"out"`, `"in"`, 1)
	if response := serveAuthorized(mux, http.MethodPost, path+"/entries", in, ownerToken, nil); response.Code != http.StatusBadRequest {
		t.Fatalf("categorized income = %d %s", response.Code, response.Body.String())
	}
	if response := serveAuthorized(mux, http.MethodPost, path+"/entries", out, ownerToken, nil); response.Code != http.StatusCreated {
		t.Fatalf("categorized expense = %d %s", response.Code, response.Body.String())
	}
	if response := serveAuthorized(mux, http.MethodPatch, categoryPath, `{"name":"Office rent"}`, ownerToken, nil); response.Code != http.StatusOK {
		t.Fatalf("rename = %d %s", response.Code, response.Body.String())
	}
	if response := serveAuthorized(mux, http.MethodDelete, categoryPath, "", ownerToken, nil); response.Code != http.StatusOK {
		t.Fatalf("archive = %d %s", response.Code, response.Body.String())
	}
	if response := serveAuthorized(mux, http.MethodPost, path+"/entries", out, ownerToken, nil); response.Code != http.StatusBadRequest {
		t.Fatalf("archived category = %d %s", response.Code, response.Body.String())
	}
	if response := serveAuthorized(mux, http.MethodGet, path+"/entries", "", ownerToken, nil); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"categoryName":"Office rent"`) {
		t.Fatalf("history = %d %s", response.Code, response.Body.String())
	}
	methods := serveAuthorized(mux, http.MethodGet, path+"/methods", "", ownerToken, nil)
	var available []transactions.Method
	if methods.Code != http.StatusOK || json.Unmarshal(methods.Body.Bytes(), &available) != nil || len(available) != 4 {
		t.Fatalf("methods = %d %s", methods.Code, methods.Body.String())
	}
	for _, method := range []string{"check", "transfer", "cash", "card"} {
		found := false
		for _, got := range available {
			found = found || (got.ID == method && got.Enabled)
		}
		if !found {
			t.Errorf("missing method %q", method)
		}
	}
	createdMethod := serveAuthorized(mux, http.MethodPost, path+"/methods", `{"name":"Wire"}`, ownerToken, nil)
	var wire transactions.Method
	if createdMethod.Code != http.StatusCreated || json.Unmarshal(createdMethod.Body.Bytes(), &wire) != nil || wire.ID == "" || wire.Name != "Wire" || !wire.Enabled {
		t.Fatalf("create method = %d %s", createdMethod.Code, createdMethod.Body.String())
	}
	disabledMethod := serveAuthorized(mux, http.MethodPut, path+"/methods", `{"id":"`+wire.ID+`","name":"Bank wire","enabled":false}`, ownerToken, nil)
	var disabled transactions.Method
	if disabledMethod.Code != http.StatusOK || json.Unmarshal(disabledMethod.Body.Bytes(), &disabled) != nil || disabled.ID != wire.ID || disabled.Name != "Bank wire" || disabled.Enabled {
		t.Fatalf("disable method = %d %s", disabledMethod.Code, disabledMethod.Body.String())
	}
	ownerMethods := serveAuthorized(mux, http.MethodGet, path+"/methods", "", ownerToken, nil)
	if ownerMethods.Code != http.StatusOK || !strings.Contains(ownerMethods.Body.String(), `"name":"Bank wire","enabled":false`) {
		t.Fatalf("owner methods = %d %s", ownerMethods.Code, ownerMethods.Body.String())
	}
	disabledEntry := serveAuthorized(mux, http.MethodPost, path+"/entries", `{"description":"Receipt","direction":"in","amountMinor":1,"currency":"USD","paymentMethod":"`+wire.ID+`"}`, ownerToken, nil)
	if disabledEntry.Code != http.StatusBadRequest {
		t.Fatalf("disabled method entry = %d %s", disabledEntry.Code, disabledEntry.Body.String())
	}
	body := `{"description":"  Cash sale  ","direction":"in","amountMinor":1250,"currency":"USD","paymentMethod":"cash","occurredOn":"2025-01-02","note":"Sale note"}`
	created := serveAuthorized(mux, http.MethodPost, path+"/entries", body, ownerToken, nil)
	if created.Code != http.StatusCreated || !strings.Contains(created.Body.String(), `"amountMinor":1250`) || !strings.Contains(created.Body.String(), `"description":"Cash sale"`) {
		t.Fatalf("create = %d %s", created.Code, created.Body.String())
	}
	var sale struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &sale); err != nil || sale.ID == "" {
		t.Fatalf("created ID = %q, %v", sale.ID, err)
	}
	for _, tc := range []struct {
		query string
		want  string
	}{
		{"?direction=in&paymentMethod=cash&from=2025-01-02&to=2025-01-02", sale.ID},
		{"?direction=out&from=2025-01-02&to=2025-01-02", ""},
		{"?clientId=" + clients.ClientID(999999).String(), ""},
		{"?categoryId=" + category.ID.String() + "&direction=in", ""},
	} {
		response := serveAuthorized(mux, http.MethodGet, path+"/entries"+tc.query, "", ownerToken, nil)
		var entries []struct {
			ID string `json:"id"`
		}
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &entries) != nil || (tc.want != "" && (len(entries) != 1 || entries[0].ID != tc.want)) || (tc.want == "" && len(entries) != 0) {
			t.Fatalf("filter %s = %d %s", tc.query, response.Code, response.Body.String())
		}
	}
	for _, query := range []string{"?clientId=bad!", "?categoryId=bad!", "?direction=bad", "?from=2025-99-99"} {
		if response := serveAuthorized(mux, http.MethodGet, path+"/entries"+query, "", ownerToken, nil); response.Code != http.StatusBadRequest {
			t.Fatalf("invalid filter %s = %d %s", query, response.Code, response.Body.String())
		}
	}
	refundCategoryResponse := serveAuthorized(mux, http.MethodPost, path+"/categories", `{"name":"Refunds"}`, ownerToken, nil)
	var refundCategory transactions.Category
	if refundCategoryResponse.Code != http.StatusCreated || json.Unmarshal(refundCategoryResponse.Body.Bytes(), &refundCategory) != nil {
		t.Fatalf("refund category = %d %s", refundCategoryResponse.Code, refundCategoryResponse.Body.String())
	}
	refundBody := `{"description":"Refund","direction":"out","amountMinor":500,"currency":"USD","paymentMethod":"cash","refundOfEntryId":"` + sale.ID + `","categoryId":"` + refundCategory.ID.String() + `"}`
	refund := serveAuthorized(mux, http.MethodPost, path+"/entries", refundBody, ownerToken, nil)
	if refund.Code != http.StatusCreated || !strings.Contains(refund.Body.String(), `"refundOfEntryId":"`+sale.ID+`"`) || !strings.Contains(refund.Body.String(), `"categoryId":"`+refundCategory.ID.String()+`"`) {
		t.Fatalf("refund = %d %s", refund.Code, refund.Body.String())
	}
	excess := serveAuthorized(mux, http.MethodPost, path+"/entries", `{"description":"Refund","direction":"out","amountMinor":751,"currency":"USD","paymentMethod":"cash","refundOfEntryId":"`+sale.ID+`"}`, ownerToken, nil)
	if excess.Code != http.StatusBadRequest {
		t.Fatalf("excess refund = %d %s", excess.Code, excess.Body.String())
	}
	if response := serveAuthorized(mux, http.MethodPost, path+"/entries/"+sale.ID+"/void", `{"kind":"non_refund"}`, ownerToken, nil); response.Code != http.StatusBadRequest {
		t.Fatalf("void receipt with active refund = %d %s", response.Code, response.Body.String())
	}
	var refundEntry struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(refund.Body.Bytes(), &refundEntry); err != nil || refundEntry.ID == "" {
		t.Fatalf("refund ID = %q, %v", refundEntry.ID, err)
	}
	if response := serveAuthorized(mux, http.MethodPost, path+"/entries/"+refundEntry.ID+"/void", `{"kind":"refund"}`, ownerToken, nil); response.Code != http.StatusOK {
		t.Fatalf("void refund = %d %s", response.Code, response.Body.String())
	}
	for _, correction := range []string{
		`{"description":"Replacement","direction":"out","amountMinor":500,"currency":"USD","paymentMethod":"cash","replacesEntryId":"` + refundEntry.ID + `"}`,
		`{"description":"Replacement","direction":"out","amountMinor":1251,"currency":"USD","paymentMethod":"cash","refundOfEntryId":"` + sale.ID + `","replacesEntryId":"` + refundEntry.ID + `"}`,
	} {
		if response := serveAuthorized(mux, http.MethodPost, path+"/entries", correction, ownerToken, nil); response.Code != http.StatusBadRequest {
			t.Fatalf("invalid refund replacement = %d %s", response.Code, response.Body.String())
		}
	}
	replacedRefund := serveAuthorized(mux, http.MethodPost, path+"/entries", `{"description":"Replacement","direction":"out","amountMinor":500,"currency":"USD","paymentMethod":"cash","refundOfEntryId":"`+sale.ID+`","replacesEntryId":"`+refundEntry.ID+`"}`, ownerToken, nil)
	if replacedRefund.Code != http.StatusCreated {
		t.Fatalf("refund replacement = %d %s", replacedRefund.Code, replacedRefund.Body.String())
	}
	original := serveAuthorized(mux, http.MethodPost, path+"/entries", body, ownerToken, nil)
	var correction struct {
		ID string `json:"id"`
	}
	if original.Code != http.StatusCreated || json.Unmarshal(original.Body.Bytes(), &correction) != nil || correction.ID == "" {
		t.Fatalf("original = %d %s", original.Code, original.Body.String())
	}
	voided := serveAuthorized(mux, http.MethodPost, path+"/entries/"+correction.ID+"/void", `{"kind":"non_refund","reason":"Wrong amount"}`, ownerToken, nil)
	if voided.Code != http.StatusOK || !strings.Contains(voided.Body.String(), `"voidReason":"Wrong amount"`) || !strings.Contains(voided.Body.String(), `"voidedBy":`) || !strings.Contains(voided.Body.String(), `"voidedAt":`) {
		t.Fatalf("void = %d %s", voided.Code, voided.Body.String())
	}
	replacement := serveAuthorized(mux, http.MethodPost, path+"/entries", `{"description":"Replacement","direction":"in","amountMinor":1000,"currency":"USD","paymentMethod":"cash","replacesEntryId":"`+correction.ID+`"}`, ownerToken, nil)
	if replacement.Code != http.StatusCreated || !strings.Contains(replacement.Body.String(), `"replacesEntryId":"`+correction.ID+`"`) {
		t.Fatalf("replacement = %d %s", replacement.Code, replacement.Body.String())
	}
	var replacementEntry struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(replacement.Body.Bytes(), &replacementEntry); err != nil || replacementEntry.ID == "" {
		t.Fatalf("replacement ID = %q, %v", replacementEntry.ID, err)
	}
	if response := serveAuthorized(mux, http.MethodPost, path+"/entries/"+replacementEntry.ID+"/void", `{"kind":"non_refund"}`, ownerToken, nil); response.Code != http.StatusOK {
		t.Fatalf("void replacement = %d %s", response.Code, response.Body.String())
	}
	if response := serveAuthorized(mux, http.MethodPost, path+"/entries", `{"description":"Replacement","direction":"in","amountMinor":900,"currency":"USD","paymentMethod":"cash","replacesEntryId":"`+replacementEntry.ID+`"}`, ownerToken, nil); response.Code != http.StatusCreated {
		t.Fatalf("second replacement = %d %s", response.Code, response.Body.String())
	}
	repeated := serveAuthorized(mux, http.MethodPost, path+"/entries/"+correction.ID+"/void", `{"kind":"non_refund","reason":"Again"}`, ownerToken, nil)
	if repeated.Code != http.StatusBadRequest {
		t.Fatalf("repeated void = %d %s", repeated.Code, repeated.Body.String())
	}
	list := serveAuthorized(mux, http.MethodGet, path+"/entries", "", ownerToken, nil)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"note":"Sale note"`) || !strings.Contains(list.Body.String(), `"description":"Cash sale"`) {
		t.Fatalf("list = %d %s", list.Code, list.Body.String())
	}
	invalidPage := serveAuthorized(mux, http.MethodGet, path+"/entries?page=0", "", ownerToken, nil)
	if invalidPage.Code != http.StatusBadRequest {
		t.Errorf("invalid page = %d %s", invalidPage.Code, invalidPage.Body.String())
	}
	nextPage := serveAuthorized(mux, http.MethodGet, path+"/entries?page=2", "", ownerToken, nil)
	if nextPage.Code != http.StatusOK || strings.TrimSpace(nextPage.Body.String()) != "[]" {
		t.Errorf("next page = %d %s", nextPage.Code, nextPage.Body.String())
	}
	for _, invalid := range []string{
		`{"direction":"in","amountMinor":1,"currency":"USD","paymentMethod":"cash"}`,
		`{"description":"   ","direction":"in","amountMinor":1,"currency":"USD","paymentMethod":"cash"}`,
		`{"description":"` + strings.Repeat("é", 201) + `","direction":"in","amountMinor":1,"currency":"USD","paymentMethod":"cash"}`,
		`{"description":"Entry","direction":"in","amountMinor":0,"currency":"USD","paymentMethod":"cash"}`,
		`{"description":"Entry","direction":"in","amountMinor":1,"currency":"USD","paymentMethod":"disabled"}`,
		`{"description":"Entry","direction":"in","amountMinor":1,"currency":"USD","paymentMethod":"cash","clientId":"` + clients.ClientID(999999).String() + `"}`,
		`{"description":"Entry","direction":"in","amountMinor":1,"currency":"USD","paymentMethod":"cash","extra":true}`,
	} {
		response := serveAuthorized(mux, http.MethodPost, path+"/entries", invalid, ownerToken, nil)
		if response.Code != http.StatusBadRequest {
			t.Errorf("invalid create = %d %s", response.Code, response.Body.String())
		}
	}

	ctx := context.Background()
	workspaceID := identity.ParseWorkspaceIDOrZero(workspace)
	var ownerID identity.UserID
	if err := db.QueryRowContext(ctx, "SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = 'owner'", workspaceID).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, ownerID, workspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	other, err := auth.CreateWorkspace(ctx, owner, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherPath := "/api/v1/workspaces/" + other.String() + "/transactions"
	if _, err := db.Exec("INSERT INTO transactions_payment_methods (workspace_id, name, display_name, enabled) VALUES (?, 'cash', 'Cash', TRUE) ON CONFLICT (workspace_id, name) DO NOTHING", other); err != nil {
		t.Fatal(err)
	}
	probe := serveAuthorized(mux, http.MethodPost, path+"/entries", body, ownerToken, nil)
	var probeEntry struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(probe.Body.Bytes(), &probeEntry); probe.Code != http.StatusCreated || err != nil || probeEntry.ID == "" {
		t.Fatalf("foreign void target = %d %s, %v", probe.Code, probe.Body.String(), err)
	}
	for _, operation := range []struct{ method, suffix, body string }{
		{http.MethodGet, "/totals", ""},
		{http.MethodGet, "/entries", ""},
		{http.MethodGet, "/methods", ""},
		{http.MethodPost, "/methods", `{"name":"Foreign"}`},
		{http.MethodPut, "/methods", `{"id":"cash","name":"Cash","enabled":false}`},
		{http.MethodPost, "/entries/" + probeEntry.ID + "/void", `{"kind":"non_refund","reason":"Wrong"}`},
		{http.MethodPost, "/entries", body},
	} {
		response := serveAuthorized(mux, operation.method, otherPath+operation.suffix, operation.body, ownerToken, nil)
		if response.Code != http.StatusNotFound {
			t.Errorf("foreign workspace %s %s = %d %s", operation.method, operation.suffix, response.Code, response.Body.String())
		}
	}
	var foreignEntries, foreignMethods int
	var foreignCashEnabled bool
	if err := db.QueryRow("SELECT COUNT(*) FROM transactions_entries WHERE workspace_id = ?", other).Scan(&foreignEntries); err != nil || foreignEntries != 0 {
		t.Fatalf("foreign entries after denied writes = %d, %v", foreignEntries, err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM transactions_payment_methods WHERE workspace_id = ? AND display_name = ?", other, "Foreign").Scan(&foreignMethods); err != nil || foreignMethods != 0 {
		t.Fatalf("foreign methods after denied writes = %d, %v", foreignMethods, err)
	}
	if err := db.QueryRow("SELECT enabled FROM transactions_payment_methods WHERE workspace_id = ? AND name = 'cash'", other).Scan(&foreignCashEnabled); err != nil || !foreignCashEnabled {
		t.Fatalf("foreign cash after denied update = %t, %v", foreignCashEnabled, err)
	}
	probeKey, err := transactions.ParseEntryID(probeEntry.ID)
	if err != nil {
		t.Fatal(err)
	}
	var voidedCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM transactions_entries WHERE id = ? AND voided_at IS NOT NULL", probeKey).Scan(&voidedCount); err != nil || voidedCount != 0 {
		t.Fatalf("foreign void changed entry: %d, %v", voidedCount, err)
	}
	snapshot := func(suffix string) string {
		t.Helper()
		response := serveAuthorized(mux, http.MethodGet, path+suffix, "", ownerToken, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("snapshot %s = %d %s", suffix, response.Code, response.Body.String())
		}
		return response.Body.String()
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'transactions-member', 1, 'Transactions member', '[]', '[{"Permission":"resources:read"},{"Permission":"resources:write"},{"Permission":"transactions:read"},{"Permission":"transactions:create"},{"Permission":"payment_methods:read"},{"Permission":"expense_categories:read"},{"Permission":"currencies:read"},{"Permission":"clients:read"}]')`, workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'transactions-viewer', 1, 'Transactions viewer', '[]', '[{"Permission":"resources:read"}]')`, workspaceID); err != nil {
		t.Fatal(err)
	}
	var adminMethod transactions.Method
	for _, role := range []identity.Role{identity.Admin, identity.Member, identity.Viewer} {
		var roleIDs []identity.WorkspaceRoleID
		invitationRole := role
		if role == identity.Member {
			roleIDs = append(roleIDs, "transactions-member")
		} else if role == identity.Viewer {
			invitationRole = identity.Member
			roleIDs = append(roleIDs, "transactions-viewer")
		}
		invitation, err := auth.CreateInvitation(ctx, owner, string(role)+"@transactions.example.com", invitationRole, time.Hour, identity.AuditContext{}, roleIDs...)
		if err != nil {
			t.Fatal(err)
		}
		proof, err := auth.BeginInvitationEmailVerification(ctx, invitation.Secret)
		if err != nil {
			t.Fatal(err)
		}
		userID, _, err := auth.CreateInvitedLocalUser(ctx, proof.Secret, "long-enough-password", identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		principal, err := auth.Authorize(ctx, userID, workspaceID, identity.ResourcesRead)
		if err != nil {
			t.Fatal(err)
		}
		scopes := []identity.Permission{identity.ResourcesRead}
		if role != identity.Viewer {
			scopes = append(scopes, identity.ResourcesWrite, "transactions:read", "transactions:create", "payment_methods:read", "expense_categories:read", "currencies:read", "clients:read")
			if role == identity.Admin {
				scopes = append(scopes, "transaction_totals:read", "transactions:void", "transactions:update", "payment_methods:create", "payment_methods:update", "expense_categories:create", "expense_categories:update", "expense_categories:archive")
			}
		}
		token, err := auth.CreateAPIToken(ctx, principal, "transactions", scopes, nil, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		totals := serveAuthorized(mux, http.MethodGet, path+"/totals", "", token.Secret, nil)
		wantTotals := http.StatusForbidden
		if role == identity.Admin {
			wantTotals = http.StatusOK
		}
		if totals.Code != wantTotals {
			t.Errorf("%s totals = %d %s", role, totals.Code, totals.Body.String())
		}
		want := http.StatusOK
		if role == identity.Viewer {
			want = http.StatusForbidden
		}
		for _, suffix := range []string{"/entries", "/methods", "/categories"} {
			response := serveAuthorized(mux, http.MethodGet, path+suffix, "", token.Secret, nil)
			if response.Code != want {
				t.Errorf("%s GET %s = %d %s", role, suffix, response.Code, response.Body.String())
			}
			if suffix == "/methods" && response.Code == http.StatusOK {
				hasDisabled := strings.Contains(response.Body.String(), `"name":"Bank wire"`)
				if !hasDisabled {
					t.Errorf("%s method visibility = %s", role, response.Body.String())
				}
			}
		}
		entriesBefore := snapshot("/entries")
		response := serveAuthorized(mux, http.MethodPost, path+"/entries", body, token.Secret, nil)
		want = http.StatusCreated
		if role == identity.Viewer {
			want = http.StatusForbidden
		}
		if response.Code != want {
			t.Errorf("%s create = %d %s", role, response.Code, response.Body.String())
		}
		if role == identity.Viewer && snapshot("/entries") != entriesBefore {
			t.Fatal("viewer create changed entries despite refusal")
		}
		categoriesBefore, methodsBefore := snapshot("/categories"), snapshot("/methods")
		response = serveAuthorized(mux, http.MethodPost, path+"/categories", `{"name":"Role category"}`, token.Secret, nil)
		methodResponse := serveAuthorized(mux, http.MethodPost, path+"/methods", `{"name":"Admin method"}`, token.Secret, nil)
		want = http.StatusForbidden
		if role == identity.Admin {
			want = http.StatusCreated
		}
		if response.Code != want {
			t.Errorf("%s category create = %d %s", role, response.Code, response.Body.String())
		}
		if methodResponse.Code != want {
			t.Errorf("%s create method = %d %s", role, methodResponse.Code, methodResponse.Body.String())
		}
		if role != identity.Admin && (snapshot("/categories") != categoriesBefore || snapshot("/methods") != methodsBefore) {
			t.Fatalf("%s changed categories or methods despite refusal", role)
		}
		if role == identity.Admin && (json.Unmarshal(methodResponse.Body.Bytes(), &adminMethod) != nil || adminMethod.ID == "") {
			t.Fatalf("admin method = %s", methodResponse.Body.String())
		}
		updateResponse := serveAuthorized(mux, http.MethodPut, path+"/methods", `{"id":"`+wire.ID+`","name":"Bank wire","enabled":true}`, token.Secret, nil)
		want = http.StatusForbidden
		if role == identity.Admin {
			want = http.StatusOK
		}
		if updateResponse.Code != want {
			t.Errorf("%s update method = %d %s", role, updateResponse.Code, updateResponse.Body.String())
		}
		if role != identity.Admin && snapshot("/methods") != methodsBefore {
			t.Fatalf("%s changed method despite refusal", role)
		}
		if role == identity.Admin {
			if reset := serveAuthorized(mux, http.MethodPut, path+"/methods", `{"id":"`+wire.ID+`","name":"Bank wire","enabled":false}`, ownerToken, nil); reset.Code != http.StatusOK {
				t.Fatalf("reset method = %d %s", reset.Code, reset.Body.String())
			}
		}
		target := serveAuthorized(mux, http.MethodPost, path+"/entries", body, ownerToken, nil)
		var targetEntry struct {
			ID string `json:"id"`
		}
		if target.Code != http.StatusCreated || json.Unmarshal(target.Body.Bytes(), &targetEntry) != nil || targetEntry.ID == "" {
			t.Fatalf("target = %d %s", target.Code, target.Body.String())
		}
		entriesBefore = snapshot("/entries")
		response = serveAuthorized(mux, http.MethodPost, path+"/entries/"+targetEntry.ID+"/void", `{"kind":"non_refund","reason":"Wrong"}`, token.Secret, nil)
		if response.Code != want {
			t.Errorf("%s void = %d %s", role, response.Code, response.Body.String())
		}
		if role != identity.Admin && snapshot("/entries") != entriesBefore {
			t.Fatalf("%s void changed entries despite refusal", role)
		}
		if role == identity.Member {
			refundBody := `{"description":"Refund","direction":"out","amountMinor":1,"currency":"USD","paymentMethod":"cash","refundOfEntryId":"` + sale.ID + `"}`
			if response := serveAuthorized(mux, http.MethodPost, path+"/entries", refundBody, token.Secret, nil); response.Code != http.StatusCreated {
				t.Errorf("member refund = %d %s", response.Code, response.Body.String())
			}
			correctionBody := `{"description":"Replacement","direction":"in","amountMinor":1,"currency":"USD","paymentMethod":"cash","replacesEntryId":"` + correction.ID + `"}`
			entriesBefore = snapshot("/entries")
			if response := serveAuthorized(mux, http.MethodPost, path+"/entries", correctionBody, token.Secret, nil); response.Code != http.StatusForbidden {
				t.Errorf("member replacement = %d %s", response.Code, response.Body.String())
			}
			if snapshot("/entries") != entriesBefore {
				t.Fatal("member replacement changed entries despite refusal")
			}
		}
	}
	for _, id := range []string{"check", "transfer", "cash", "card"} {
		response := serveAuthorized(mux, http.MethodPut, path+"/methods", `{"id":"`+id+`","name":"`+id+`","enabled":false}`, ownerToken, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("disable %s = %d %s", id, response.Code, response.Body.String())
		}
	}
	last := serveAuthorized(mux, http.MethodPut, path+"/methods", `{"id":"`+adminMethod.ID+`","name":"Admin method","enabled":false}`, ownerToken, nil)
	if last.Code != http.StatusConflict || !strings.Contains(last.Body.String(), "last-payment-method") {
		t.Fatalf("disable last method = %d %s", last.Code, last.Body.String())
	}
	reenabled := serveAuthorized(mux, http.MethodPut, path+"/methods", `{"id":"`+wire.ID+`","name":"Bank wire","enabled":true}`, ownerToken, nil)
	if reenabled.Code != http.StatusOK || !strings.Contains(reenabled.Body.String(), `"enabled":true`) {
		t.Fatalf("reenable method = %d %s", reenabled.Code, reenabled.Body.String())
	}
	entryWithRenamedMethod := serveAuthorized(mux, http.MethodPost, path+"/entries", `{"description":"Receipt","direction":"in","amountMinor":1,"currency":"USD","paymentMethod":"`+wire.ID+`"}`, ownerToken, nil)
	if entryWithRenamedMethod.Code != http.StatusCreated || !strings.Contains(entryWithRenamedMethod.Body.String(), `"paymentMethod":"`+wire.ID+`"`) {
		t.Fatalf("renamed method entry = %d %s", entryWithRenamedMethod.Code, entryWithRenamedMethod.Body.String())
	}
}

func TestTransactionsRESTIndependentScopes(t *testing.T) {
	routes, db, workspace, _ := testHandler(t)
	ctx := context.Background()
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(workspace)
	var ownerID identity.UserID
	if err := db.QueryRowContext(ctx, "SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = 'owner'", workspaceID).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, ownerID, workspaceID, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(ctx, actor, "transaction-scopes", []identity.Permission{"expense_categories:create", "payment_methods:create"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + workspace + "/transactions"
	for _, operation := range []struct {
		path, body string
	}{
		{"/categories", `{"name":"Private category"}`},
		{"/methods", `{"name":"Private method"}`},
	} {
		response := serveAuthorized(routes, http.MethodPost, path+operation.path, operation.body, token.Secret, nil)
		if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
			t.Fatalf("write %s = %d %s", operation.path, response.Code, response.Body.String())
		}
		response = serveAuthorized(routes, http.MethodGet, path+operation.path, "", token.Secret, nil)
		if response.Code != http.StatusForbidden {
			t.Fatalf("read %s = %d %s", operation.path, response.Code, response.Body.String())
		}
	}
	for _, query := range []string{
		"SELECT COUNT(*) FROM transactions_expense_categories WHERE workspace_id = ? AND name = 'Private category'",
		"SELECT COUNT(*) FROM transactions_payment_methods WHERE workspace_id = ? AND display_name = 'Private method'",
	} {
		var count int
		if err := db.QueryRowContext(ctx, query, workspaceID).Scan(&count); err != nil || count != 1 {
			t.Fatalf("write was not persisted: count=%d err=%v", count, err)
		}
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_currencies (workspace_id, code, decimals, is_default) VALUES (?, 'USD', 2, TRUE)`, workspaceID); err != nil {
		t.Fatal(err)
	}
	entryToken, err := auth.CreateAPIToken(ctx, actor, "transaction-create-only", []identity.Permission{"transactions:create", "payment_methods:read", "currencies:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	response := serveAuthorized(routes, http.MethodPost, path+"/entries", `{"description":"Private entry","direction":"in","amountMinor":12,"currency":"USD","paymentMethod":"cash"}`, entryToken.Secret, nil)
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
		t.Fatalf("create entry = %d %s", response.Code, response.Body.String())
	}
	if response = serveAuthorized(routes, http.MethodGet, path+"/entries", "", entryToken.Secret, nil); response.Code != http.StatusForbidden {
		t.Fatalf("read entries = %d %s", response.Code, response.Body.String())
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM transactions_entries WHERE workspace_id = ? AND description = 'Private entry'", workspaceID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("entry was not persisted: count=%d err=%v", count, err)
	}
}

func TestTransactionsRESTConcealedTarget(t *testing.T) {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	(&handler{}).transactionsError(response, request, errors.Join(identity.ErrNotFound, transactions.ErrInvalidInput))
	if response.Code != http.StatusNotFound {
		t.Fatalf("concealed target = %d %s", response.Code, response.Body.String())
	}
}

func TestTransactionsRESTBlindConfigurationOutcomes(t *testing.T) {
	routes, db, workspace, ownerToken := testHandler(t)
	ctx := context.Background()
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(workspace)
	var ownerID identity.UserID
	if err := db.QueryRowContext(ctx, "SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = 'owner'", workspaceID).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, ownerID, workspaceID, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(ctx, actor, "blind-config", []identity.Permission{"expense_categories:create", "expense_categories:archive", "payment_methods:create", "payment_methods:update"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + workspace + "/transactions"
	category := serveAuthorized(routes, http.MethodPost, base+"/categories", `{"name":"Existing"}`, ownerToken, nil)
	var existing transactions.Category
	if category.Code != http.StatusCreated || json.Unmarshal(category.Body.Bytes(), &existing) != nil || existing.ID == 0 {
		t.Fatalf("seed category = %d %s", category.Code, category.Body.String())
	}
	if response := serveAuthorized(routes, http.MethodPost, base+"/methods", `{"name":"Existing method"}`, ownerToken, nil); response.Code != http.StatusCreated {
		t.Fatalf("seed method = %d %s", response.Code, response.Body.String())
	}
	if _, err := db.ExecContext(ctx, "UPDATE transactions_payment_methods SET enabled = FALSE WHERE workspace_id = ? AND name <> 'cash'", workspaceID); err != nil {
		t.Fatal(err)
	}
	for _, operation := range []struct{ method, path, body string }{
		{http.MethodPost, "/categories", `{"name":"New category"}`},
		{http.MethodPost, "/categories", `{"name":"Existing"}`},
		{http.MethodDelete, "/categories/" + existing.ID.String(), ""},
		{http.MethodDelete, "/categories/" + transactions.CategoryID(999999).String(), ""},
		{http.MethodPut, "/methods", `{"id":"cash","name":"Cash","enabled":false}`},
		{http.MethodPost, "/methods", `{"name":"New method"}`},
		{http.MethodPost, "/methods", `{"name":"Existing method"}`},
		{http.MethodPut, "/methods", `{"id":"missing","name":"Missing","enabled":true}`},
	} {
		response := serveAuthorized(routes, operation.method, base+operation.path, operation.body, token.Secret, nil)
		if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
			t.Errorf("%s %s = %d %s", operation.method, operation.path, response.Code, response.Body.String())
		}
	}
	var enabled bool
	if err := db.QueryRowContext(ctx, "SELECT enabled FROM transactions_payment_methods WHERE workspace_id = ? AND name = 'cash'", workspaceID).Scan(&enabled); err != nil || !enabled {
		t.Fatalf("last method changed: enabled=%v err=%v", enabled, err)
	}
	var duplicates int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM transactions_expense_categories WHERE workspace_id = ? AND name = 'Existing'", workspaceID).Scan(&duplicates); err != nil || duplicates != 1 {
		t.Fatalf("duplicate category changed: count=%d err=%v", duplicates, err)
	}
}

func TestTransactionsRESTBlindVoidKinds(t *testing.T) {
	routes, db, workspace, ownerToken := testHandler(t)
	ctx := context.Background()
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(workspace)
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_currencies (workspace_id, code, decimals, is_default) VALUES (?, 'USD', 2, TRUE)`, workspaceID); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + workspace + "/transactions/entries"
	create := func(body string) string {
		t.Helper()
		response := serveAuthorized(routes, http.MethodPost, base, body, ownerToken, nil)
		var entry struct {
			ID string `json:"id"`
		}
		if response.Code != http.StatusCreated || json.Unmarshal(response.Body.Bytes(), &entry) != nil || entry.ID == "" {
			t.Fatalf("seed entry = %d %s", response.Code, response.Body.String())
		}
		return entry.ID
	}
	receipt := create(`{"description":"Receipt","direction":"in","amountMinor":20,"currency":"USD","paymentMethod":"cash"}`)
	refund := create(`{"description":"Refund","direction":"out","amountMinor":5,"currency":"USD","paymentMethod":"cash","refundOfEntryId":"` + receipt + `"}`)
	ordinary := create(`{"description":"Ordinary","direction":"in","amountMinor":10,"currency":"USD","paymentMethod":"cash"}`)
	var ownerID identity.UserID
	if err := db.QueryRowContext(ctx, "SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = 'owner'", workspaceID).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, ownerID, workspaceID, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(ctx, actor, "blind-void", []identity.Permission{"transactions:void"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	missing := transactions.EntryID(999999).String()
	var refundDenial problem
	for _, target := range []string{refund, ordinary, missing} {
		response := serveAuthorized(routes, http.MethodPost, base+"/"+target+"/void", `{"kind":"refund"}`, token.Secret, nil)
		if response.Code != http.StatusForbidden {
			t.Errorf("refund declaration %s = %d %s", target, response.Code, response.Body.String())
		}
		var denial problem
		if err := json.Unmarshal(response.Body.Bytes(), &denial); err != nil {
			t.Fatal(err)
		}
		denial.Instance, denial.RequestID = "", ""
		if refundDenial.Code == "" {
			refundDenial = denial
		} else if denial != refundDenial {
			t.Error("refund declarations returned different errors")
		}
	}
	for _, target := range []string{refund, missing, ordinary} {
		response := serveAuthorized(routes, http.MethodPost, base+"/"+target+"/void", `{"kind":"non_refund"}`, token.Secret, nil)
		if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
			t.Errorf("non-refund declaration %s = %d %s", target, response.Code, response.Body.String())
		}
	}
}
