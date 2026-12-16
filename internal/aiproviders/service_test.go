package aiproviders

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
)

func newProviderTestDB(t *testing.T) *sql.DB {
	t.Helper()
	ctx := context.Background()
	cfg, err := config.LoadSharedFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	now := "2026-01-01T00:00:00Z"
	if _, err := db.Exec(`INSERT INTO workspaces (id, name, locale, created_at) VALUES (1, 'Test', 'en', ?)`, now); err != nil {
		// identity migration may create a bootstrap workspace; otherwise the
		// insert failure is a test setup error.
		t.Fatal(err)
	}
	return db
}

func TestSaveValidatesOpenAICompatibleAndNeverReturnsSecret(t *testing.T) {
	db := newProviderTestDB(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer sk-test-provider" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"mock-model"}]}`))
	}))
	defer server.Close()
	keys := secretbox.New(map[int][]byte{config.GeneralKeyVersion: []byte("01234567890123456789012345678901")}, config.GeneralKeyVersion)
	service := New(db, config.SQLite, keys, server.Client(), nil)
	connection, err := service.Save(context.Background(), 1, SaveInput{
		Provider: ProviderOpenAICompatible, Name: "Mock", APIKey: "sk-test-provider", BaseURL: server.URL + "/v1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if connection.Status != StatusValidated || !connection.APIKeySet {
		t.Fatalf("connection = %+v", connection)
	}
	cfg, found, err := service.Config(context.Background(), 1, ProviderOpenAICompatible)
	if err != nil || !found || cfg.APIKey != "sk-test-provider" {
		t.Fatalf("stored config = %+v found=%v err=%v", cfg, found, err)
	}
	list, err := service.List(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || strings.Contains(list[0].StatusDetail, "sk-test-provider") {
		t.Fatalf("list = %+v", list)
	}
}

func TestInvalidCredentialsAreSavedAsInvalid(t *testing.T) {
	db := newProviderTestDB(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "bad key", http.StatusUnauthorized) }))
	defer server.Close()
	keys := secretbox.New(map[int][]byte{config.GeneralKeyVersion: []byte("01234567890123456789012345678901")}, config.GeneralKeyVersion)
	service := New(db, config.SQLite, keys, server.Client(), nil)
	connection, err := service.Save(context.Background(), 1, SaveInput{Provider: ProviderOpenAICompatible, APIKey: "bad", BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if connection.Status != StatusInvalid {
		t.Fatalf("status = %q", connection.Status)
	}
}
