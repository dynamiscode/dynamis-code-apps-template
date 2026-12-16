package uiapi

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/assistant"
)

func TestAssistantReferenceResolveEndpointAndSendPayload(t *testing.T) {
	f := newAssistantHTTPFixture(t, true)
	base := fmt.Sprintf("/workspaces/%d/assistant", f.workspaceID)
	f.fake.resolvedReferences = []assistant.ReferenceView{
		{Kind: assistant.ReferenceKindRecord, Type: assistant.ReferenceTypeClient, Available: true, Label: "Acme Ltd", Summary: "Client"},
		{Kind: assistant.ReferenceKindList, Type: assistant.ReferenceTypeClients, Available: false},
	}
	body := `{"references":[{"kind":"record","type":"client","id":"client-1"},{"kind":"list","type":"clients","query":"q=acme"}]}`
	if resp := f.request(http.MethodPost, base+"/references/resolve", "service-secret", f.secret, "", "", body); resp.Code != http.StatusForbidden {
		t.Fatalf("resolve without csrf = %d: %s", resp.Code, resp.Body.String())
	}
	response := f.request(http.MethodPost, base+"/references/resolve", "service-secret", f.secret, f.csrf, "", body)
	if response.Code != http.StatusOK {
		t.Fatalf("resolve = %d: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"label":"Acme Ltd"`) || !strings.Contains(response.Body.String(), `"available":false`) {
		t.Fatalf("resolve body = %s", response.Body.String())
	}
	if strings.Contains(response.Body.String(), "q=acme") || strings.Contains(response.Body.String(), "client-1") {
		t.Fatalf("resolve response echoed raw reference identifiers: %s", response.Body.String())
	}
	if resp := f.request(http.MethodPost, base+"/references/resolve", "service-secret", f.secret, f.csrf, "", `{"references":[`); resp.Code != http.StatusBadRequest {
		t.Fatalf("invalid resolve body = %d: %s", resp.Code, resp.Body.String())
	}
	f.fake.err = assistant.ErrInvalidInput
	if resp := f.request(http.MethodPost, base+"/references/resolve", "service-secret", f.secret, f.csrf, "", `{"references":[]}`); resp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid references = %d: %s", resp.Code, resp.Body.String())
	}
	f.fake.err = nil

	sendBody := `{"content":"Compare these","references":[{"kind":"record","type":"client","id":"client-1"}]}`
	send := f.request(http.MethodPost, base+"/conversations/"+f.convID+"/messages", "service-secret", f.secret, f.csrf, "", sendBody)
	if send.Code != http.StatusOK {
		t.Fatalf("send with reference = %d: %s", send.Code, send.Body.String())
	}
	if len(f.fake.sendInput.References) != 1 || f.fake.sendInput.References[0].ID != "client-1" || f.fake.sendInput.References[0].Type != assistant.ReferenceTypeClient {
		t.Fatalf("send references = %+v", f.fake.sendInput.References)
	}

	f.fake.err = assistant.ErrReferenceUnavailable
	if resp := f.request(http.MethodPost, base+"/conversations/"+f.convID+"/messages", "service-secret", f.secret, f.csrf, "", sendBody); resp.Code != http.StatusConflict || !strings.Contains(resp.Body.String(), "assistant-reference-unavailable") {
		t.Fatalf("revoked reference send = %d: %s", resp.Code, resp.Body.String())
	}
}
