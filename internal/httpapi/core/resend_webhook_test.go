package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

type resendWebhookStub struct {
	token, id, timestamp, signature string
	body                            string
	err                             error
}

func (s *resendWebhookStub) IngestResendWebhook(_ context.Context, token, id, timestamp, signature string, body []byte) error {
	s.token, s.id, s.timestamp, s.signature, s.body = token, id, timestamp, signature, string(body)
	return s.err
}

func TestResendWebhookPreservesRawBodyAndMapsFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
	}{
		{"accepted", nil, http.StatusNoContent},
		{"invalid signature", workspaceemail.ErrResendWebhookInvalid, http.StatusBadRequest},
		{"storage unavailable", context.DeadlineExceeded, http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &resendWebhookStub{err: tc.err}
			body := "{ \"type\": \"email.delivered\" }\n"
			request := httptest.NewRequest(http.MethodPost, "/webhooks/resend/synthetic", strings.NewReader(body))
			request.SetPathValue("endpointToken", "synthetic")
			request.Header.Set("Svix-Id", "msg_1")
			request.Header.Set("Svix-Timestamp", "1700000000")
			request.Header.Set("Svix-Signature", "v1,synthetic")
			response := httptest.NewRecorder()
			resendWebhook(service).ServeHTTP(response, request)
			if response.Code != tc.status || service.token != "synthetic" || service.id != "msg_1" || service.timestamp != "1700000000" || service.signature != "v1,synthetic" || service.body != body {
				t.Fatalf("status=%d token=%q id=%q timestamp=%q signature=%q body=%q", response.Code, service.token, service.id, service.timestamp, service.signature, service.body)
			}
			if response.Code == http.StatusNoContent && response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("accepted response cache control = %q", response.Header().Get("Cache-Control"))
			}
		})
	}
}

func TestResendWebhookRejectsOversizedBody(t *testing.T) {
	service := &resendWebhookStub{}
	request := httptest.NewRequest(http.MethodPost, "/webhooks/resend/synthetic", strings.NewReader(strings.Repeat("x", maxResendWebhookBodyBytes+1)))
	request.SetPathValue("endpointToken", "synthetic")
	response := httptest.NewRecorder()
	resendWebhook(service).ServeHTTP(response, request)
	if response.Code != http.StatusRequestEntityTooLarge || service.token != "" {
		t.Fatalf("oversized status=%d token=%q", response.Code, service.token)
	}
}
