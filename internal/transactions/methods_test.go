package transactions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestMethodsSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "transactions.db"), MaxOpenConns: 4, MaxIdleConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	checkMethods(t, db, config.SQLite)
}

func TestMethodsPostgres(t *testing.T) {
	checkMethods(t, testdb.Postgres(t), config.Postgres)
}

func checkMethods(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "methods@example.com", Password: "long-enough-password", WorkspaceName: "Methods"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	entry, err := s.Create(ctx, actor, owner.WorkspaceID, Input{Description: "Entry", Direction: "in", AmountMinor: 5, Currency: "USD", PaymentMethod: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveMethod(ctx, actor, owner.WorkspaceID, "cash", "Notes", false); err != nil {
		t.Fatal(err)
	}
	readOnly := actor
	readOnly.TokenKind = "test"
	readOnly.Permissions = map[identity.Permission]bool{"payment_methods:read": true}
	visible, err := s.ListMethods(ctx, readOnly, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, method := range visible {
		if method.ID == "cash" && method.Name == "Notes" && !method.Enabled {
			found = true
		}
	}
	if !found {
		t.Fatalf("read-only owner cannot see disabled method: %+v", visible)
	}
	filterMethods, err := s.ListFilterMethods(ctx, readOnly, owner.WorkspaceID)
	if err != nil || len(filterMethods) != len(visible) {
		t.Fatalf("historical method choices: %+v, %v", filterMethods, err)
	}
	if _, err := s.SaveMethod(ctx, readOnly, owner.WorkspaceID, "cash", "Notes", true); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("read-only owner managed method: %v", err)
	}
	var metadata string
	if err := db.QueryRowContext(ctx, `SELECT metadata FROM audit_events WHERE workspace_id = $1 AND event_type = 'transactions.method.updated' ORDER BY id DESC LIMIT 1`, owner.WorkspaceID).Scan(&metadata); err != nil {
		t.Fatal(err)
	}
	var event struct {
		MethodID string `json:"methodId"`
		Before   Method `json:"before"`
		After    Method `json:"after"`
	}
	if err := json.Unmarshal([]byte(metadata), &event); err != nil {
		t.Fatal(err)
	}
	if event.MethodID != "cash" || event.Before.Name != "cash" || !event.Before.Enabled || event.After.Name != "Notes" || event.After.Enabled {
		t.Fatalf("method audit: %+v", event)
	}
	history, err := auth.ListAuditHistory(ctx, actor, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	found = false
	for _, item := range history {
		if item.EventType == "transactions.method.updated" && item.TargetLabel == "cash" {
			found = true
		}
	}
	if !found {
		t.Fatalf("audit history did not identify the method: %+v", history)
	}
	if _, err := s.Create(ctx, actor, owner.WorkspaceID, Input{Description: "Entry", Direction: "in", AmountMinor: 5, Currency: "USD", PaymentMethod: "cash"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("disabled method accepted: %v", err)
	}
	entries, err := s.List(ctx, actor, owner.WorkspaceID, ListFilter{Page: 1})
	if err != nil || len(entries) != 1 || entries[0].ID != entry.ID || entries[0].PaymentMethodName != "Notes" {
		t.Fatalf("historical entry: %+v, %v", entries, err)
	}
	if _, err := s.SaveMethod(ctx, actor, owner.WorkspaceID, "cash", "Notes", true); err != nil {
		t.Fatal(err)
	}
	created, err := s.SaveMethod(ctx, actor, owner.WorkspaceID, "", "cash", true)
	if err != nil || created.ID == "cash" {
		t.Fatalf("add renamed default name: %+v, %v", created, err)
	}
	for _, method := range []struct{ id, name string }{{"cash", "Notes"}, {"check", "check"}, {"transfer", "transfer"}} {
		if _, err := s.SaveMethod(ctx, actor, owner.WorkspaceID, method.id, method.name, false); err != nil {
			t.Fatal(err)
		}
	}
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, method := range []Method{{ID: "card", Name: "card"}, created} {
		wg.Add(1)
		go func(m Method) {
			defer wg.Done()
			<-start
			_, err := s.SaveMethod(ctx, actor, owner.WorkspaceID, m.ID, m.Name, false)
			errs <- err
		}(method)
	}
	close(start)
	wg.Wait()
	close(errs)
	successes := 0
	for err := range errs {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent disables: %d succeeded, want 1", successes)
	}
	methods, err := s.Methods(ctx, actor, owner.WorkspaceID)
	if err != nil || len(methods) != 1 {
		t.Fatalf("enabled methods after concurrency: %v, %v", methods, err)
	}
	remaining := methods[0]
	all, err := s.ListMethods(ctx, actor, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	foundRemaining := false
	for _, method := range all {
		if method.ID == remaining {
			foundRemaining = true
			if _, err := s.SaveMethod(ctx, actor, owner.WorkspaceID, method.ID, method.Name, false); !errors.Is(err, ErrLastMethod) {
				t.Fatalf("last method: %v", err)
			}
		}
	}
	if !foundRemaining {
		t.Fatalf("enabled method %q missing from method list", remaining)
	}
	blindMethodWriter := actor
	blindMethodWriter.TokenKind = "test"
	blindMethodWriter.Permissions = map[identity.Permission]bool{"payment_methods:create": true, "payment_methods:update": true}
	for _, attempt := range []struct {
		id, name string
		enabled  bool
	}{
		{remaining, remaining, false},
		{"missing-method", "Unused name", false},
		{"", "Notes", true},
	} {
		if got, err := s.SaveMethod(ctx, blindMethodWriter, owner.WorkspaceID, attempt.id, attempt.name, attempt.enabled); err != nil || got != (Method{}) {
			t.Fatalf("write-only method processed response: %+v, %v", got, err)
		}
	}
	methods, err = s.Methods(ctx, actor, owner.WorkspaceID)
	if err != nil || len(methods) != 1 || methods[0] != remaining {
		t.Fatalf("last method invariant: %v, %v", methods, err)
	}
	for i := range 103 {
		if _, err := db.ExecContext(ctx, `INSERT INTO transactions_payment_methods (workspace_id, name, display_name, enabled) VALUES ($1, $2, $3, $4)`, owner.WorkspaceID, fmt.Sprintf("historical-%03d", i), fmt.Sprintf("Historical %03d", i), i != 0); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.SaveMethod(ctx, blindMethodWriter, owner.WorkspaceID, "", "Over limit", true); err != nil || got != (Method{}) {
		t.Fatalf("write-only method limit response: %+v, %v", got, err)
	}
	if _, err := s.SaveMethod(ctx, blindMethodWriter, owner.WorkspaceID, "", "Invalid", false); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid method syntax: %v", err)
	}
	first, err := s.ListMethodPage(ctx, actor, owner.WorkspaceID, "", false)
	if err != nil || len(first) != 101 {
		t.Fatalf("first method page = %d, %v", len(first), err)
	}
	second, err := s.ListMethodPage(ctx, actor, owner.WorkspaceID, first[99].ID, false)
	if err != nil || len(second) != 8 || second[0].ID != first[100].ID {
		t.Fatalf("second method page = %+v, %v", second, err)
	}
	enabled, err := s.ListMethodPage(ctx, actor, owner.WorkspaceID, "", true)
	if err != nil || len(enabled) != 101 {
		t.Fatalf("enabled page = %d, %v", len(enabled), err)
	}
	for _, method := range enabled {
		if !method.Enabled {
			t.Fatalf("enabled page includes disabled method: %+v", method)
		}
	}
	unauthorized := actor
	unauthorized.TokenKind = "test"
	unauthorized.Permissions = map[identity.Permission]bool{}
	if _, err := s.ListMethodPage(ctx, unauthorized, owner.WorkspaceID, "", false); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized method page: %v", err)
	}
	writeOnly := actor
	writeOnly.TokenKind = "test"
	writeOnly.Permissions = map[identity.Permission]bool{
		"payment_methods:create":     true,
		"payment_methods:update":     true,
		"expense_categories:create":  true,
		"expense_categories:update":  true,
		"expense_categories:archive": true,
	}
	if _, err := s.Currencies(ctx, writeOnly, owner.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("currencies without read: %v", err)
	}
	currencyReader := writeOnly
	currencyReader.Permissions = map[identity.Permission]bool{"currencies:read": true}
	if _, err := s.Currencies(ctx, currencyReader, owner.WorkspaceID); err != nil {
		t.Fatalf("currency read without transaction access: %v", err)
	}
	if _, err := s.ListMethods(ctx, writeOnly, owner.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("methods without read: %v", err)
	}
	if _, err := s.Categories(ctx, writeOnly, owner.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("categories without read: %v", err)
	}
	// Use an existing method: the fixture above deliberately exceeds the create limit.
	if result, err := s.SaveMethod(ctx, writeOnly, owner.WorkspaceID, "cash", "Renamed cash", false); err != nil || result != (Method{}) {
		t.Fatalf("write-only method update: %+v, %v", result, err)
	}
	if result, err := s.ChangeCategory(ctx, writeOnly, owner.WorkspaceID, 0, "Travel", false); err != nil || result != (Category{}) {
		t.Fatalf("write-only category create: %+v, %v", result, err)
	}
	if got, err := s.ChangeCategory(ctx, writeOnly, owner.WorkspaceID, 0, "Travel", false); err != nil || got != (Category{}) {
		t.Fatalf("write-only duplicate category response: %+v, %v", got, err)
	}
	if _, err := s.ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Travel", false); !errors.Is(err, ErrDuplicateCategory) {
		t.Fatalf("readable duplicate category: %v", err)
	}
	categories, err := s.Categories(ctx, actor, owner.WorkspaceID)
	if err != nil || len(categories) != 1 {
		t.Fatalf("created category: %+v, %v", categories, err)
	}
	if result, err := s.ChangeCategory(ctx, writeOnly, owner.WorkspaceID, categories[0].ID, "Trips", false); err != nil || result != (Category{}) {
		t.Fatalf("write-only category update: %+v, %v", result, err)
	}
	if result, err := s.ChangeCategory(ctx, writeOnly, owner.WorkspaceID, categories[0].ID, "", true); err != nil || result != (Category{}) {
		t.Fatalf("write-only category archive: %+v, %v", result, err)
	}
	categories, err = s.Categories(ctx, actor, owner.WorkspaceID)
	if err != nil || len(categories) != 1 || !categories[0].Archived {
		t.Fatalf("archived category visibility: %+v, %v", categories, err)
	}
	if got, err := s.ChangeCategory(ctx, writeOnly, owner.WorkspaceID, categories[0].ID, "", true); err != nil || got != (Category{}) {
		t.Fatalf("write-only archived category: %+v, %v", got, err)
	}
	if got, err := s.ChangeCategory(ctx, writeOnly, owner.WorkspaceID, categories[0].ID+1000, "", true); err != nil || got != (Category{}) {
		t.Fatalf("write-only missing category: %+v, %v", got, err)
	}
	if got, err := s.ChangeCategory(ctx, writeOnly, owner.WorkspaceID, categories[0].ID+1000, "Unused", false); err != nil || got != (Category{}) {
		t.Fatalf("write-only missing category update: %+v, %v", got, err)
	}
	if _, err := s.ChangeCategory(ctx, writeOnly, owner.WorkspaceID, 0, "", true); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid category syntax: %v", err)
	}
	createOnly := writeOnly
	createOnly.Permissions = map[identity.Permission]bool{"expense_categories:create": true, "payment_methods:create": true}
	if _, err := s.ChangeCategory(ctx, createOnly, owner.WorkspaceID, categories[0].ID, "No", false); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("category update with create only: %v", err)
	}
	if _, err := s.ChangeCategory(ctx, createOnly, owner.WorkspaceID, categories[0].ID, "", true); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("category archive with create only: %v", err)
	}
	if _, err := s.SaveMethod(ctx, createOnly, owner.WorkspaceID, "cash", "No", true); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("method update with create only: %v", err)
	}
	// Peeks require unconditional read plus create/update: a
	// create/update-only actor gets no existence oracle (writes conceal
	// duplicates from such actors with blind success).
	peekCategory, err := s.ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "PeekCat", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		actor identity.Principal
	}{
		{"write-only", writeOnly},
		{"create-only", createOnly},
	} {
		if _, err := s.CategoryNameAvailable(ctx, tc.actor, owner.WorkspaceID, "Unused", 0); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("%s category peek (create): %v", tc.name, err)
		}
		if _, err := s.CategoryNameAvailable(ctx, tc.actor, owner.WorkspaceID, "Unused", peekCategory.ID); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("%s category peek (update): %v", tc.name, err)
		}
		if _, err := s.PaymentMethodNameAvailable(ctx, tc.actor, owner.WorkspaceID, "Unused", ""); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("%s method peek (create): %v", tc.name, err)
		}
		if _, err := s.PaymentMethodNameAvailable(ctx, tc.actor, owner.WorkspaceID, "Unused", "cash"); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("%s method peek (update): %v", tc.name, err)
		}
	}
	// Reader+create peeks see duplicates; reader+update peeks only for
	// an exclude id; reader alone never peeks.
	readerCreate := actor
	readerCreate.TokenKind = "test"
	readerCreate.Permissions = map[identity.Permission]bool{
		"expense_categories:create": true, "expense_categories:read": true,
		"payment_methods:create": true, "payment_methods:read": true,
	}
	if available, err := s.CategoryNameAvailable(ctx, readerCreate, owner.WorkspaceID, "PeekCat", 0); err != nil || available {
		t.Fatalf("reader+create duplicate category peek: %v, %v", available, err)
	}
	if available, err := s.CategoryNameAvailable(ctx, readerCreate, owner.WorkspaceID, "Unused", 0); err != nil || !available {
		t.Fatalf("reader+create available category peek: %v, %v", available, err)
	}
	if available, err := s.PaymentMethodNameAvailable(ctx, readerCreate, owner.WorkspaceID, "Renamed cash", ""); err != nil || available {
		t.Fatalf("reader+create duplicate method peek: %v, %v", available, err)
	}
	if available, err := s.PaymentMethodNameAvailable(ctx, readerCreate, owner.WorkspaceID, "Unused", ""); err != nil || !available {
		t.Fatalf("reader+create available method peek: %v, %v", available, err)
	}
	readerUpdate := actor
	readerUpdate.TokenKind = "test"
	readerUpdate.Permissions = map[identity.Permission]bool{
		"expense_categories:update": true, "expense_categories:read": true,
		"payment_methods:update": true, "payment_methods:read": true,
	}
	if available, err := s.CategoryNameAvailable(ctx, readerUpdate, owner.WorkspaceID, "PeekCat", peekCategory.ID); err != nil || !available {
		t.Fatalf("reader+update self category peek: %v, %v", available, err)
	}
	if _, err := s.CategoryNameAvailable(ctx, readerUpdate, owner.WorkspaceID, "Unused", 0); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reader+update category create peek: %v", err)
	}
	if available, err := s.PaymentMethodNameAvailable(ctx, readerUpdate, owner.WorkspaceID, "Renamed cash", "cash"); err != nil || !available {
		t.Fatalf("reader+update self method peek: %v, %v", available, err)
	}
	if _, err := s.PaymentMethodNameAvailable(ctx, readerUpdate, owner.WorkspaceID, "Unused", ""); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reader+update method create peek: %v", err)
	}
	readerOnly := actor
	readerOnly.TokenKind = "test"
	readerOnly.Permissions = map[identity.Permission]bool{
		"expense_categories:read": true, "payment_methods:read": true,
	}
	if _, err := s.CategoryNameAvailable(ctx, readerOnly, owner.WorkspaceID, "Unused", 0); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reader-only category peek: %v", err)
	}
	if _, err := s.PaymentMethodNameAvailable(ctx, readerOnly, owner.WorkspaceID, "Unused", "cash"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reader-only method peek: %v", err)
	}
}
