package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestCardPayablePurchaseAPI(t *testing.T) {
	ctx := context.Background()
	auth, db := testIdentity(t)
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "card-purchase-api@example.com", Password: "long-enough-password", WorkspaceName: "Card purchases"}, identity.AuditContext{})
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
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other purchases"}, identity.AuditContext{})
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
	card, err := service.CreateCard(ctx, actor, owner.WorkspaceID, finance.CardCreateInput{Name: "Card", Currency: "USD", Amount: "12.34", Locale: "en", OpeningOn: "2020-01-01", Reference: "Opening statement", Reason: "Onboarding", Attested: true, OperationKey: "card-opening"})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(auth, "service-secret", "https://app.example", WithPayables(service), WithFinanceAccounts(service), WithFinancePosition(service))
	send := func(method, path, body, csrf string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer service-secret")
		req.Header.Set("Origin", "https://app.example")
		req.Header.Set("X-CSRF-Token", csrf)
		req.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	root := fmt.Sprintf("%s/workspaces/%d/finance", prefix, owner.WorkspaceID)
	payables := root + "/payables"
	assertCardPosition := func(date, amount string) {
		t.Helper()
		r := send("GET", root+"/position?asOf="+date, "", "")
		var report struct {
			Currencies []struct {
				Currency string `json:"currency"`
				Cards    struct {
					Amount  string `json:"amount"`
					Sources []struct {
						ID     string `json:"id"`
						Name   string `json:"name"`
						Amount string `json:"amount"`
					} `json:"sources"`
				} `json:"cards"`
			} `json:"currencies"`
		}
		err := json.Unmarshal(r.Body.Bytes(), &report)
		if r.Code != http.StatusOK || err != nil || len(report.Currencies) != 1 || report.Currencies[0].Currency != "USD" || report.Currencies[0].Cards.Amount != amount || len(report.Currencies[0].Cards.Sources) != 1 || report.Currencies[0].Cards.Sources[0].ID != fmt.Sprint(card.ID) || report.Currencies[0].Cards.Sources[0].Name != "Card" || report.Currencies[0].Cards.Sources[0].Amount != amount {
			t.Fatalf("card position: %d %s %v", r.Code, r.Body.String(), err)
		}
	}
	createPayable := func(key string) string {
		t.Helper()
		body := fmt.Sprintf(`{"supplierId":%q,"categoryId":%q,"amount":"100.00","currency":"USD","effectiveOn":"2021-01-01","dueOn":"2021-01-31","reason":"Historical bill","operationKey":%q}`, supplier.ID.String(), category.ID.String(), key)
		r := send("POST", payables, body, session.CSRFSecret)
		var result struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(r.Body.Bytes(), &result); r.Code != http.StatusCreated || err != nil || result.ID == "" {
			t.Fatalf("create payable: %d %s %v", r.Code, r.Body.String(), err)
		}
		return result.ID
	}
	payableID := createPayable("purchase-bill")
	otherPayableID := createPayable("other-bill")
	path := payables + "/" + payableID + "/card-purchases"
	body := fmt.Sprintf(`{"cardId":%q,"amount":"40.00","currency":"USD","effectiveOn":"2021-02-01","reference":"receipt-1","reason":"Historical purchase","operationKey":"purchase-1","expectedOutstandingMinor":"10000","expectedCardRevision":1}`, fmt.Sprint(card.ID))
	if r := send("POST", path, body, ""); r.Code != http.StatusForbidden {
		t.Fatalf("purchase without CSRF: %d %s", r.Code, r.Body.String())
	}
	otherWorkspacePath := fmt.Sprintf("%s/workspaces/%d/finance/payables/%s/card-purchases", prefix, other, payableID)
	if r := send("POST", otherWorkspacePath, body, session.CSRFSecret); r.Code != http.StatusNotFound && r.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace purchase: %d %s", r.Code, r.Body.String())
	}
	created := send("POST", path, body, session.CSRFSecret)
	var result struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &result); created.Code != http.StatusCreated || err != nil || result.ID != payableID {
		t.Fatalf("purchase: %d %s %v", created.Code, created.Body.String(), err)
	}
	if r := send("POST", path, body, session.CSRFSecret); r.Code != http.StatusCreated || r.Body.String() != created.Body.String() {
		t.Fatalf("purchase replay: %d %s", r.Code, r.Body.String())
	}
	if r := send("POST", path, strings.Replace(body, `"40.00"`, `"41.00"`, 1), session.CSRFSecret); r.Code != http.StatusConflict {
		t.Fatalf("changed purchase replay: %d %s", r.Code, r.Body.String())
	}
	if r := send("POST", path, strings.Replace(body, `"purchase-1"`, `"purchase-stale"`, 1), session.CSRFSecret); r.Code != http.StatusConflict {
		t.Fatalf("stale purchase: %d %s", r.Code, r.Body.String())
	}
	type detailView struct {
		Payable struct {
			OutstandingMinor string `json:"outstandingMinor"`
		} `json:"payable"`
		Revisions []struct {
			Revision    int64  `json:"revision"`
			Amount      string `json:"amount"`
			EffectiveOn string `json:"effectiveOn"`
		} `json:"revisions"`
		CardPurchases []struct {
			ID               string `json:"id"`
			CardID           string `json:"cardId"`
			PayableID        string `json:"payableId"`
			Amount           string `json:"amount"`
			Reference        string `json:"reference"`
			Corrected        bool   `json:"corrected"`
			CorrectionOn     string `json:"correctionOn"`
			CorrectionReason string `json:"correctionReason"`
		} `json:"cardPurchases"`
	}
	getDetail := func(id string) detailView {
		t.Helper()
		r := send("GET", payables+"/"+id, "", "")
		var detail detailView
		if err := json.Unmarshal(r.Body.Bytes(), &detail); r.Code != http.StatusOK || err != nil {
			t.Fatalf("payable detail: %d %s %v", r.Code, r.Body.String(), err)
		}
		return detail
	}
	detail := getDetail(payableID)
	if len(detail.Revisions) != 1 || detail.Revisions[0].Revision != 1 || detail.Revisions[0].Amount != "USD 100.00" || detail.Revisions[0].EffectiveOn != "2021-01-01" {
		t.Fatalf("original bill: %+v", detail.Revisions)
	}
	if detail.Payable.OutstandingMinor != "6000" || len(detail.CardPurchases) != 1 || detail.CardPurchases[0].ID == "" || detail.CardPurchases[0].CardID != fmt.Sprint(card.ID) || detail.CardPurchases[0].PayableID != payableID || detail.CardPurchases[0].Amount != "40.00" || detail.CardPurchases[0].Reference != "receipt-1" || detail.CardPurchases[0].Corrected {
		t.Fatalf("purchase detail: %+v", detail)
	}
	if unrelated := getDetail(otherPayableID); unrelated.Payable.OutstandingMinor != "10000" || len(unrelated.CardPurchases) != 0 {
		t.Fatalf("unrelated payable history: %+v", unrelated)
	}
	assertCardPosition("2021-02-02", "USD 52.34")
	cardResponse := send("GET", root+"/cards/"+fmt.Sprint(card.ID), "", "")
	var cardDetail struct {
		CardPurchases []struct {
			PayableID        string `json:"payableId"`
			Reference        string `json:"reference"`
			Corrected        bool   `json:"corrected"`
			CorrectionOn     string `json:"correctionOn"`
			CorrectionReason string `json:"correctionReason"`
		} `json:"cardPurchases"`
	}
	if err := json.Unmarshal(cardResponse.Body.Bytes(), &cardDetail); cardResponse.Code != http.StatusOK || err != nil || len(cardDetail.CardPurchases) != 1 || cardDetail.CardPurchases[0].PayableID != payableID || cardDetail.CardPurchases[0].Reference != "receipt-1" {
		t.Fatalf("card purchase history: %d %s %v", cardResponse.Code, cardResponse.Body.String(), err)
	}
	purchaseID := detail.CardPurchases[0].ID
	correction := `{"effectiveOn":"2021-02-02","reason":"Incorrect receipt","operationKey":"purchase-correction","expectedOutstandingMinor":"6000","expectedCardRevision":2}`
	correctionPath := path + "/" + purchaseID + "/corrections"
	if r := send("POST", correctionPath, correction, ""); r.Code != http.StatusForbidden {
		t.Fatalf("correction without CSRF: %d %s", r.Code, r.Body.String())
	}
	wrongPayablePath := payables + "/" + otherPayableID + "/card-purchases/" + purchaseID + "/corrections"
	if r := send("POST", wrongPayablePath, correction, session.CSRFSecret); r.Code != http.StatusNotFound {
		t.Fatalf("correction under unrelated payable: %d %s", r.Code, r.Body.String())
	}
	if r := send("POST", correctionPath, strings.Replace(correction, `"expectedCardRevision":2`, `"expectedCardRevision":1`, 1), session.CSRFSecret); r.Code != http.StatusConflict {
		t.Fatalf("stale correction: %d %s", r.Code, r.Body.String())
	}
	if r := send("POST", correctionPath, strings.Replace(correction, "2021-02-02", "2999-02-02", 1), session.CSRFSecret); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("future correction: %d %s", r.Code, r.Body.String())
	}
	corrected := send("POST", correctionPath, correction, session.CSRFSecret)
	result.ID = ""
	if err := json.Unmarshal(corrected.Body.Bytes(), &result); corrected.Code != http.StatusCreated || err != nil || result.ID != payableID {
		t.Fatalf("correction: %d %s %v", corrected.Code, corrected.Body.String(), err)
	}
	if r := send("POST", correctionPath, correction, session.CSRFSecret); r.Code != http.StatusCreated || r.Body.String() != corrected.Body.String() {
		t.Fatalf("correction replay: %d %s", r.Code, r.Body.String())
	}
	detail = getDetail(payableID)
	if detail.Payable.OutstandingMinor != "10000" || len(detail.CardPurchases) != 1 || detail.CardPurchases[0].ID != purchaseID || !detail.CardPurchases[0].Corrected || detail.CardPurchases[0].CorrectionOn != "2021-02-02" || detail.CardPurchases[0].CorrectionReason != "Incorrect receipt" {
		t.Fatalf("corrected history: %+v", detail)
	}
	cardResponse = send("GET", root+"/cards/"+fmt.Sprint(card.ID), "", "")
	if err := json.Unmarshal(cardResponse.Body.Bytes(), &cardDetail); cardResponse.Code != http.StatusOK || err != nil || len(cardDetail.CardPurchases) != 1 || !cardDetail.CardPurchases[0].Corrected || cardDetail.CardPurchases[0].CorrectionOn != "2021-02-02" || cardDetail.CardPurchases[0].CorrectionReason != "Incorrect receipt" {
		t.Fatalf("corrected card history: %d %s %v", cardResponse.Code, cardResponse.Body.String(), err)
	}
	assertCardPosition("2021-02-01", "USD 52.34")
	assertCardPosition("2021-02-02", "USD 12.34")
	updatedCard, _, err := service.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || updatedCard.CurrentLiabilityMinor != 1234 || updatedCard.Revision != 3 {
		t.Fatalf("corrected card liability: %+v %v", updatedCard, err)
	}
	var movements int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&movements); err != nil || movements != 0 {
		t.Fatalf("card purchase created bank movements: %d %v", movements, err)
	}
}
