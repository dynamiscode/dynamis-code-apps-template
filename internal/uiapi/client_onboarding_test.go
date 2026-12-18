package uiapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestClientOnboardingContextAndMutation(t *testing.T) {
	f := newClientDetailFixture(t)
	response := f.request(http.MethodGet, f.path(), "", f.secret, "")
	if response.Code != http.StatusOK {
		t.Fatalf("context: %d %s", response.Code, response.Body.String())
	}
	var context struct {
		Onboarding *struct {
			Status string `json:"status"`
		} `json:"onboarding"`
		CanUpdate bool `json:"canUpdateOnboarding"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &context); err != nil {
		t.Fatal(err)
	}
	if context.Onboarding == nil || context.Onboarding.Status != "not_started" || !context.CanUpdate {
		t.Fatalf("missing onboarding: %s", response.Body.String())
	}
	response = f.request(http.MethodPost, f.path()+"/onboarding", `{"action":"agreement","evidenceType":"external","evidenceReference":"agreement"}`, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("mutation: %d %s", response.Code, response.Body.String())
	}
	response = f.request(http.MethodPost, f.path()+"/onboarding", `{"action":"payment","evidenceType":"external","evidenceReference":"receipt"}`, f.reader, f.readerCSRF)
	if response.Code != http.StatusForbidden {
		t.Fatalf("unauthorized mutation: %d %s", response.Code, response.Body.String())
	}
}
