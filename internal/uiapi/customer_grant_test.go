package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestCustomerGrantHTTPJourney(t *testing.T) {
	f := newClientDetailFixture(t)
	ctx := context.Background()
	var user identity.UserID
	if err := f.db.QueryRowContext(ctx, `INSERT INTO users (email, created_at, email_verified_at) VALUES (?, ?, ?) RETURNING id`, f.client.Email, "2026-01-01T00:00:00Z", "2026-01-01T00:00:00Z").Scan(&user); err != nil {
		t.Fatal(err)
	}
	session, err := f.auth.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("/workspaces/%d/clients/%s/customer-grant", f.owner.WorkspaceID, f.client.ID.String())
	body := `{"evidence":"Identity checked in person"}`
	if got := f.request(http.MethodPost, base+"/issue", body, f.reader, f.readerCSRF); got.Code != http.StatusForbidden {
		t.Fatalf("reader issue = %d", got.Code)
	}
	if got := f.request(http.MethodPost, base+"/issue", body, f.secret, ""); got.Code != http.StatusForbidden {
		t.Fatalf("issue without CSRF = %d", got.Code)
	}
	issued := f.request(http.MethodPost, base+"/issue", body, f.secret, f.csrf)
	if issued.Code != http.StatusOK || issued.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("issue = %d %s", issued.Code, issued.Body.String())
	}
	var invitation struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(issued.Body.Bytes(), &invitation); err != nil || invitation.Code == "" {
		t.Fatalf("issue response missing code: %v", err)
	}
	input, err := json.Marshal(map[string]string{"code": invitation.Code})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.request(http.MethodPost, "/customer-grants/review", string(input), session.Secret, ""); got.Code != http.StatusForbidden {
		t.Fatalf("review without CSRF = %d", got.Code)
	}
	if got := f.request(http.MethodPost, "/customer-grants/review", string(input), f.secret, f.csrf); got.Code != http.StatusUnprocessableEntity || strings.Contains(got.Body.String(), invitation.Code) {
		t.Fatalf("wrong account review = %d %s", got.Code, got.Body.String())
	}
	review := f.request(http.MethodPost, "/customer-grants/review", string(input), session.Secret, session.CSRFSecret)
	if review.Code != http.StatusOK || !strings.Contains(review.Body.String(), f.client.DisplayName) {
		t.Fatalf("review = %d %s", review.Code, review.Body.String())
	}
	accepted := f.request(http.MethodPost, "/customer-grants/accept", string(input), session.Secret, session.CSRFSecret)
	if accepted.Code != http.StatusOK {
		t.Fatalf("accept = %d %s", accepted.Code, accepted.Body.String())
	}
	if got := f.request(http.MethodPost, "/customer-grants/accept", string(input), session.Secret, session.CSRFSecret); got.Code != http.StatusUnprocessableEntity || strings.Contains(got.Body.String(), invitation.Code) {
		t.Fatalf("replay = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodGet, base, "", session.Secret, ""); got.Code != http.StatusForbidden && got.Code != http.StatusNotFound {
		t.Fatalf("customer staff access = %d", got.Code)
	}
	if got := f.request(http.MethodPost, base+"/revoke", `{}`, f.secret, f.csrf); got.Code != http.StatusOK {
		t.Fatalf("revoke = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodGet, base, "", f.secret, ""); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"status":"revoked"`) {
		t.Fatalf("revoked status = %d %s", got.Code, got.Body.String())
	}
}
