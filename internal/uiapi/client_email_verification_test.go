package uiapi

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestClientEmailVerificationHTTPAuthorization(t *testing.T) {
	f := newClientDetailFixture(t)
	base := fmt.Sprintf("/workspaces/%d/clients/%s/email-verification", f.owner.WorkspaceID, f.client.ID.String())
	body := `{"evidence":"reviewed reference"}`
	if got := f.request(http.MethodPost, base+"/attest", body, f.reader, f.readerCSRF); got.Code != http.StatusForbidden {
		t.Fatalf("reader attestation = %d", got.Code)
	}
	if got := f.request(http.MethodPost, base+"/attest", body, f.secret, ""); got.Code != http.StatusForbidden {
		t.Fatalf("missing csrf = %d", got.Code)
	}
	if got := f.request(http.MethodPost, base+"/attest", body, f.secret, f.csrf); got.Code != http.StatusOK {
		t.Fatalf("attestation = %d %s", got.Code, got.Body.String())
	}
	status := f.request(http.MethodGet, base, "", f.secret, "")
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"method":"attestation"`) {
		t.Fatalf("status = %d %s", status.Code, status.Body.String())
	}
	invalid := f.request(http.MethodPost, "/public/client-email-verification/"+f.owner.WorkspaceID.String(), `{"code":"not-a-secret"}`, "", "")
	if invalid.Code != http.StatusUnprocessableEntity || strings.Contains(invalid.Body.String(), "not-a-secret") {
		t.Fatalf("invalid code = %d %s", invalid.Code, invalid.Body.String())
	}
}
