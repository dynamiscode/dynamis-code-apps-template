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

func TestExpectedExpenseConversionReview(t *testing.T) {
	ctx := context.Background()
	auth, db := testIdentity(t)
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "forecast-api@example.com", Password: "long-enough-password", WorkspaceName: "Forecast"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	ownerSession, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'forecast-reader', 1, 'Forecast reader', '[]', '[{"Permission":"payables:read"}]')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	var viewerID identity.UserID
	if err = db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, '2026-01-01T00:00:00Z') RETURNING id`, "forecast-viewer@example.com").Scan(&viewerID); err != nil {
		t.Fatal(err)
	}
	inviter, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	if err = auth.AddMember(ctx, inviter, viewerID, identity.Member, identity.AuditContext{}, "forecast-reader"); err != nil {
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
	handler := New(auth, "service-secret", "https://app.example", WithExpectedExpenses(service))
	base := fmt.Sprintf("%s/workspaces/%d/finance/expected-expenses", prefix, owner.WorkspaceID)
	send := func(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer service-secret")
		request.Header.Set("Origin", "https://app.example")
		request.Header.Set("X-CSRF-Token", csrf)
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	create := fmt.Sprintf(`{"supplierId":%q,"concept":"Monthly supplies","amount":"125.50","currency":"USD","dueOn":"2026-03-01","operationKey":"forecast-create"}`, supplier.ID.String())
	response := send("POST", base, create, ownerSession.Secret, ownerSession.CSRFSecret)
	var created struct {
		ExpectedExpense struct {
			ID string `json:"id"`
		} `json:"expectedExpense"`
	}
	if err = json.Unmarshal(response.Body.Bytes(), &created); response.Code != http.StatusOK || err != nil || created.ExpectedExpense.ID == "" {
		t.Fatalf("create: %d %s %v", response.Code, response.Body.String(), err)
	}
	path := base + "/" + created.ExpectedExpense.ID
	conversion := fmt.Sprintf(`"amount":"125.50","currency":"USD","effectiveOn":"2026-02-01","dueOn":"2026-03-01","documentNumber":"INV-1","categoryId":%q,"classification":"fixed","reason":"Historical bill","operationKey":"forecast-convert"`, category.ID.String())

	response = send("POST", path+"/convert", "{"+conversion+"}", ownerSession.Secret, ownerSession.CSRFSecret)
	if response.Code != http.StatusConflict {
		t.Fatalf("missing review token: %d %s", response.Code, response.Body.String())
	}
	response = send("POST", path+"/convert", "{"+conversion+`,"reviewOnly":true}`, ownerSession.Secret, ownerSession.CSRFSecret)
	var review struct {
		ReviewToken string `json:"reviewToken"`
	}
	if err = json.Unmarshal(response.Body.Bytes(), &review); response.Code != http.StatusOK || err != nil || review.ReviewToken == "" {
		t.Fatalf("review: %d %s %v", response.Code, response.Body.String(), err)
	}
	confirmation := "{" + conversion + fmt.Sprintf(`,"reviewToken":%q}`, review.ReviewToken)
	response = send("POST", path+"/convert", confirmation, viewerSession.Secret, viewerSession.CSRFSecret)
	if response.Code != http.StatusForbidden {
		t.Fatalf("read-only conversion: %d %s", response.Code, response.Body.String())
	}
	response = send("GET", path, "", ownerSession.Secret, "")
	var detail struct {
		ExpectedExpense struct {
			Status    string  `json:"status"`
			PayableID *string `json:"payableId"`
		} `json:"expectedExpense"`
	}
	if err = json.Unmarshal(response.Body.Bytes(), &detail); response.Code != http.StatusOK || err != nil || detail.ExpectedExpense.Status != "expected" || detail.ExpectedExpense.PayableID != nil {
		t.Fatalf("before confirmation: %d %s %v", response.Code, response.Body.String(), err)
	}
	response = send("POST", path+"/convert", confirmation, ownerSession.Secret, ownerSession.CSRFSecret)
	var converted struct {
		PayableID string `json:"payableId"`
	}
	if err = json.Unmarshal(response.Body.Bytes(), &converted); response.Code != http.StatusOK || err != nil || converted.PayableID == "" {
		t.Fatalf("confirmation: %d %s %v", response.Code, response.Body.String(), err)
	}
	response = send("GET", path, "", ownerSession.Secret, "")
	if err = json.Unmarshal(response.Body.Bytes(), &detail); response.Code != http.StatusOK || err != nil || detail.ExpectedExpense.Status != "converted" || detail.ExpectedExpense.PayableID == nil || *detail.ExpectedExpense.PayableID != converted.PayableID {
		t.Fatalf("after confirmation: %d %s %v", response.Code, response.Body.String(), err)
	}
}
