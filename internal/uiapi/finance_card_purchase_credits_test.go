package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestCardPurchaseCreditAPI(t *testing.T) {
	auth, db := testIdentity(t)
	testCardPurchaseCreditAPI(t, auth, db)
}

func TestCardPurchaseCreditAPIPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testCardPurchaseCreditAPI(t, auth, db)
}

func testCardPurchaseCreditAPI(t *testing.T, auth *identity.Service, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "card-credit-api@example.com", Password: "long-enough-password", WorkspaceName: "Card credit API"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other credit workspace"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var viewerID identity.UserID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES($1,$2) RETURNING id`, "card-credit-viewer@example.com", now).Scan(&viewerID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,$4)`, owner.WorkspaceID, viewerID, identity.Viewer, now); err != nil {
		t.Fatal(err)
	}
	viewerSession, err := auth.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	service := finance.NewService(db, auth)
	supplier, err := service.CreateSupplier(ctx, actor, owner.WorkspaceID, finance.SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	bill, err := service.CreatePayable(ctx, actor, owner.WorkspaceID, finance.PayableInput{SupplierID: supplier.ID, Amount: "100.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Historical bill", CategoryID: category.ID.String(), OperationKey: "bill"})
	if err != nil {
		t.Fatal(err)
	}
	card, err := service.CreateCard(ctx, actor, owner.WorkspaceID, finance.CardCreateInput{Name: "Card", Currency: "USD", Amount: "10.00", Locale: "en", OpeningOn: "2020-01-01", Reference: "Opening", Reason: "Opening", Attested: true, OperationKey: "card"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.PurchasePayableWithCard(ctx, actor, owner.WorkspaceID, finance.CardPayablePurchaseInput{PayableID: bill.ID, CardID: card.ID, Amount: "60.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-02-01", Reference: "purchase-1", Reason: "Historical purchase", OperationKey: "purchase-1", ExpectedOutstandingMinor: "10000", ExpectedCardRevision: 1}); err != nil {
		t.Fatal(err)
	}
	purchases, err := service.ListPayableCardPurchases(ctx, actor, owner.WorkspaceID, bill.ID)
	if err != nil || len(purchases) != 1 {
		t.Fatalf("purchases: %+v %v", purchases, err)
	}
	handler := New(auth, "service-secret", "https://app.example", WithPayables(service), WithFinanceAccounts(service), WithFinancePosition(service))
	send := func(method, path, body, secret, csrf string, workspace identity.WorkspaceID) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer service-secret")
		req.Header.Set("Origin", "https://app.example")
		req.Header.Set("X-CSRF-Token", csrf)
		req.AddCookie(&http.Cookie{Name: "session", Value: secret})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	root := fmt.Sprintf("%s/workspaces/%d/finance", prefix, owner.WorkspaceID)
	purchasePath := fmt.Sprintf("%s/payables/%s/card-purchases/%d", root, fmt.Sprint(bill.ID), purchases[0].ID)
	previewPath := purchasePath + "/credits/preview"
	creditPath := purchasePath + "/credits"
	body := `{"amount":"15.00","effectiveOn":"2021-02-10","reference":"CN-1","reason":"Historical credit","operationKey":"credit-1","expectedCreditableMinor":"6000","expectedCardRevision":2}`
	if response := send(http.MethodPost, previewPath, body, session.Secret, "", owner.WorkspaceID); response.Code != http.StatusForbidden {
		t.Fatalf("preview without CSRF: %d %s", response.Code, response.Body.String())
	}
	if response := send(http.MethodPost, previewPath, body, viewerSession.Secret, viewerSession.CSRFSecret, owner.WorkspaceID); response.Code != http.StatusForbidden {
		t.Fatalf("viewer preview: %d %s", response.Code, response.Body.String())
	}
	if response := send(http.MethodPost, creditPath, body, viewerSession.Secret, viewerSession.CSRFSecret, owner.WorkspaceID); response.Code != http.StatusForbidden {
		t.Fatalf("viewer credit: %d %s", response.Code, response.Body.String())
	}
	otherRoot := fmt.Sprintf("%s/workspaces/%d/finance/payables/%s/card-purchases/%d/credits", prefix, other, fmt.Sprint(bill.ID), purchases[0].ID)
	if response := send(http.MethodPost, otherRoot, body, session.Secret, session.CSRFSecret, owner.WorkspaceID); response.Code != http.StatusNotFound && response.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace credit: %d %s", response.Code, response.Body.String())
	}
	preview := send(http.MethodPost, previewPath, body, session.Secret, session.CSRFSecret, owner.WorkspaceID)
	var previewBody struct {
		AmountMinor           string `json:"amountMinor"`
		Amount                string `json:"amount"`
		Status                string `json:"status"`
		CreditableBeforeMinor string `json:"creditableBeforeMinor"`
		CreditableAfterMinor  string `json:"creditableAfterMinor"`
		CardBeforeMinor       string `json:"cardBeforeMinor"`
		CardAfterMinor        string `json:"cardAfterMinor"`
		ExpenseReductionMinor string `json:"expenseReductionMinor"`
	}
	if err = json.Unmarshal(preview.Body.Bytes(), &previewBody); preview.Code != http.StatusOK || err != nil || previewBody.AmountMinor != "1500" || previewBody.Amount != "15.00" || previewBody.Status != "applied" || previewBody.CreditableBeforeMinor != "6000" || previewBody.CreditableAfterMinor != "4500" || previewBody.CardBeforeMinor != "7000" || previewBody.CardAfterMinor != "5500" || previewBody.ExpenseReductionMinor != "1500" {
		t.Fatalf("preview: %d %s %v", preview.Code, preview.Body.String(), err)
	}
	created := send(http.MethodPost, creditPath, body, session.Secret, session.CSRFSecret, owner.WorkspaceID)
	var creditBody struct {
		ID          string `json:"id"`
		Status      string `json:"status"`
		AmountMinor string `json:"amountMinor"`
		Amount      string `json:"amount"`
		Reference   string `json:"reference"`
	}
	if err = json.Unmarshal(created.Body.Bytes(), &creditBody); created.Code != http.StatusCreated || err != nil || creditBody.ID == "" || creditBody.Status != "applied" || creditBody.AmountMinor != "1500" || creditBody.Amount != "15.00" || creditBody.Reference != "CN-1" {
		t.Fatalf("credit: %d %s %v", created.Code, created.Body.String(), err)
	}
	replay := send(http.MethodPost, creditPath, body, session.Secret, session.CSRFSecret, owner.WorkspaceID)
	if replay.Code != http.StatusCreated || replay.Body.String() != created.Body.String() {
		t.Fatalf("replay: %d %s", replay.Code, replay.Body.String())
	}
	for name, tc := range map[string]struct {
		body   string
		status int
	}{
		"mismatch": {strings.Replace(body, `"15.00"`, `"16.00"`, 1), http.StatusConflict},
		"stale":    {strings.Replace(body, `"credit-1"`, `"stale"`, 1), http.StatusConflict},
		"over":     {`{"amount":"46.00","effectiveOn":"2021-02-10","reference":"CN-OVER","reason":"Historical credit","operationKey":"over","expectedCreditableMinor":"4500","expectedCardRevision":3}`, http.StatusConflict},
		"date":     {`{"amount":"5.00","effectiveOn":"2021-01-31","reference":"CN-DATE","reason":"Historical credit","operationKey":"date","expectedCreditableMinor":"4500","expectedCardRevision":3}`, http.StatusUnprocessableEntity},
	} {
		response := send(http.MethodPost, creditPath, tc.body, session.Secret, session.CSRFSecret, owner.WorkspaceID)
		if response.Code != tc.status {
			t.Fatalf("%s: %d %s", name, response.Code, response.Body.String())
		}
	}
	duplicate := `{"amount":"5.00","effectiveOn":"2021-02-10","reference":"CN-1","reason":"Historical credit","operationKey":"duplicate","expectedCreditableMinor":"4500","expectedCardRevision":3}`
	if response := send(http.MethodPost, creditPath, duplicate, session.Secret, session.CSRFSecret, owner.WorkspaceID); response.Code != http.StatusConflict {
		t.Fatalf("duplicate reference: %d %s", response.Code, response.Body.String())
	}
	detailResponse := send(http.MethodGet, root+"/payables/"+fmt.Sprint(bill.ID), "", session.Secret, "", owner.WorkspaceID)
	var detail struct {
		CardPurchases []struct {
			ID              string `json:"id"`
			AmountMinor     string `json:"amountMinor"`
			CreditableMinor string `json:"creditableMinor"`
			Creditable      string `json:"creditable"`
			HasCredits      bool   `json:"hasCredits"`
		} `json:"cardPurchases"`
		CardCredits []cardPurchaseCreditView `json:"cardCredits"`
	}
	if err = json.Unmarshal(detailResponse.Body.Bytes(), &detail); detailResponse.Code != http.StatusOK || err != nil || len(detail.CardPurchases) != 1 || detail.CardPurchases[0].AmountMinor != "6000" || detail.CardPurchases[0].CreditableMinor != "4500" || detail.CardPurchases[0].Creditable != "45.00" || !detail.CardPurchases[0].HasCredits || len(detail.CardCredits) != 1 || detail.CardCredits[0].Reference != "CN-1" || detail.CardCredits[0].Status != "applied" || detail.CardCredits[0].AmountMinor != "1500" {
		t.Fatalf("payable detail: %d %s %v", detailResponse.Code, detailResponse.Body.String(), err)
	}
	cardResponse := send(http.MethodGet, root+"/cards/"+fmt.Sprint(card.ID), "", session.Secret, "", owner.WorkspaceID)
	var cardDetail struct {
		Card struct {
			CurrentLiability string `json:"currentLiability"`
		} `json:"card"`
		CardCredits []cardPurchaseCreditView `json:"cardCredits"`
	}
	if err = json.Unmarshal(cardResponse.Body.Bytes(), &cardDetail); cardResponse.Code != http.StatusOK || err != nil || cardDetail.Card.CurrentLiability != "USD 55.00" || len(cardDetail.CardCredits) != 1 || cardDetail.CardCredits[0].PurchaseID != fmt.Sprint(purchases[0].ID) {
		t.Fatalf("card detail: %d %s %v", cardResponse.Code, cardResponse.Body.String(), err)
	}
}
