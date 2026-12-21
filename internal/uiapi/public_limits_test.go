package uiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/publiclimits"
)

func TestPublicLimitsRESTAuthorizationAndEnforcement(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{
		Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "limits.db"), MaxOpenConns: 1, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	handler := New(auth, "service-secret", "https://app.example", WithPublicLimits(publiclimits.New(db, config.SQLite)))
	request := func(body, credential, origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, prefix+"/public/limits/consume", strings.NewReader(body))
		if credential != "" {
			req.Header.Set("Authorization", "Bearer "+credential)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	body := `{"buckets":[{"key":"opaque-key","limit":1,"windowSeconds":60}]}`
	if got := request(body, "", "https://app.example"); got.Code != http.StatusUnauthorized {
		t.Fatalf("missing service credential = %d", got.Code)
	}
	if got := request(body, "service-secret", "https://evil.example"); got.Code != http.StatusForbidden {
		t.Fatalf("bad origin = %d", got.Code)
	}
	if got := request(`{"buckets":[]}`, "service-secret", "https://app.example"); got.Code != http.StatusBadRequest {
		t.Fatalf("empty buckets = %d %s", got.Code, got.Body.String())
	}
	allowed := request(body, "service-secret", "https://app.example")
	var result publiclimits.Result
	if allowed.Code != http.StatusOK || json.Unmarshal(allowed.Body.Bytes(), &result) != nil || !result.Allowed {
		t.Fatalf("allowed = %d %s", allowed.Code, allowed.Body.String())
	}
	throttled := request(body, "service-secret", "https://app.example")
	if throttled.Code != http.StatusTooManyRequests || throttled.Header().Get("Retry-After") == "" {
		t.Fatalf("throttled = %d %s", throttled.Code, throttled.Body.String())
	}
	if err := json.Unmarshal(throttled.Body.Bytes(), &result); err != nil || result.Allowed || result.RetryAfterSeconds < 1 {
		t.Fatalf("throttled body = %s", throttled.Body.String())
	}
	if strings.Contains(allowed.Body.String(), "opaque-key") || strings.Contains(throttled.Body.String(), "opaque-key") {
		t.Fatal("limiter response echoed key")
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM public_rate_limit_windows`); err != nil {
		t.Fatal(err)
	}
}
