package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestUXPendingSetupRateLimitAndRecovery(t *testing.T) {
	now := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	limiter := newRateLimiter(10, 1)
	limiter.now = func() time.Time { return now }
	handler := rateLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}), limiter)
	request := func(address string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/setup", nil)
		req.RemoteAddr = address
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	if response := request("192.0.2.1:1234"); response.Code != http.StatusNoContent {
		t.Fatalf("first setup request status = %d", response.Code)
	}
	limited := request("192.0.2.1:5678")
	if limited.Code != http.StatusTooManyRequests || limited.Header().Get("Retry-After") != "60" {
		t.Fatalf("limited setup status = %d, retry = %q", limited.Code, limited.Header().Get("Retry-After"))
	}
	if response := request("192.0.2.2:1234"); response.Code != http.StatusNoContent {
		t.Fatalf("different source setup status = %d", response.Code)
	}
	now = now.Add(time.Minute)
	if response := request("192.0.2.1:1234"); response.Code != http.StatusNoContent {
		t.Fatalf("setup retry status = %d", response.Code)
	}
}
