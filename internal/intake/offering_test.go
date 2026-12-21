package intake

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
)

func TestOfferingRequiresCatalogConfiguration(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.test", Password: "long-enough-password", WorkspaceName: "Test"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, "public_intake:manage")
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, config.SQLite, auth)
	s.ConfigureEncryption(secretbox.New(map[int][]byte{1: make([]byte, 32)}, 1))
	if _, err := db.Exec(`INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Open', 'open', 1)`, boot.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	token, err := s.Create(ctx, owner, boot.WorkspaceID, "Consent", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	entry, err := catalog.NewService(db, auth, nil).Create(ctx, owner, boot.WorkspaceID, "Consultation", nil, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetOfferingPublished(ctx, owner, boot.WorkspaceID, int64(entry.ID), int64(entry.Prices[0].ID), true, identity.AuditContext{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("publish without catalog config: %v", err)
	}
	if offerings, err := s.PublicOfferings(ctx, token); err != nil || len(offerings) != 0 {
		t.Fatalf("public offerings without catalog config: %+v %v", offerings, err)
	}
	if err := s.Submit(ctx, token, Submission{DisplayName: "Visitor", Email: "visitor@example.test", Consent: true, ConsentVersion: ConsentVersion("Consent"), EntryID: int64(entry.ID), PriceID: int64(entry.Prices[0].ID), EntryRevision: entry.Revision, PriceRevision: entry.Prices[0].Revision, RequestKey: "request-key-for-offering-tests-0006"}, identity.AuditContext{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("submit offering without catalog config: %v", err)
	}
	var clients, engagements int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM clients), (SELECT COUNT(*) FROM engagements)`).Scan(&clients, &engagements); err != nil || clients != 0 || engagements != 0 {
		t.Fatalf("created records without catalog config: %d %d %v", clients, engagements, err)
	}
}

func TestPublishedOfferingSubmission(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.test", Password: "long-enough-password", WorkspaceName: "Test"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, "public_intake:manage")
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, config.SQLite, auth)
	s.ConfigureCatalog()
	s.ConfigureEncryption(secretbox.New(map[int][]byte{1: make([]byte, 32)}, 1))
	if _, err := db.Exec(`INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Open', 'open', 1)`, boot.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	token, err := s.Create(ctx, owner, boot.WorkspaceID, "Consent", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	amount := "123.45"
	entry, err := catalog.NewService(db, auth, nil).Create(ctx, owner, boot.WorkspaceID, "Consultation", nil, []catalog.PriceOption{{Mode: "fixed", Amount: &amount, Currency: "USD", Variant: "Standard", Eligibility: "Adults"}})
	if err != nil {
		t.Fatal(err)
	}
	price := entry.Prices[0]
	var adminID identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES ('admin@example.test', '2026-01-01') RETURNING id`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'admin', '2026-01-01')`, boot.WorkspaceID, adminID); err != nil {
		t.Fatal(err)
	}
	admin, err := auth.Authorize(ctx, adminID, boot.WorkspaceID, "public_intake:manage")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetOfferingPublished(ctx, admin, boot.WorkspaceID, int64(entry.ID), int64(price.ID), true, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("admin publish: %v", err)
	}
	if err := s.SetOfferingPublished(ctx, owner, boot.WorkspaceID, int64(entry.ID), int64(price.ID), true, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetOfferingPublished(ctx, owner, boot.WorkspaceID+1, int64(entry.ID), int64(price.ID), true, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("foreign workspace: %v", err)
	}
	offerings, err := s.PublicOfferings(ctx, token)
	if err != nil || len(offerings) != 1 || offerings[0].Amount == nil || *offerings[0].Amount != amount {
		t.Fatalf("offerings: %+v %v", offerings, err)
	}
	offering := offerings[0]
	input := Submission{DisplayName: "Visitor", Email: "visitor@example.test", Consent: true, ConsentVersion: ConsentVersion("Consent"), EntryID: offering.EntryID, PriceID: offering.PriceID, EntryRevision: offering.EntryRevision, PriceRevision: offering.PriceRevision, RequestKey: "request-key-for-offering-tests-0002"}
	staleConsent := input
	staleConsent.ConsentVersion = ConsentVersion("Other")
	if err := s.Submit(ctx, token, staleConsent, identity.AuditContext{}); !errors.Is(err, ErrConsentChanged) {
		t.Fatalf("stale consent: %v", err)
	}
	stale := input
	stale.PriceRevision++
	if err := s.Submit(ctx, token, stale, identity.AuditContext{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stale price: %v", err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			results <- s.Submit(ctx, token, input, identity.AuditContext{})
		}()
	}
	close(start)
	for range 2 {
		if err := <-results; err != nil {
			t.Fatalf("concurrent retry: %v", err)
		}
	}
	if err := s.Submit(ctx, token, input, identity.AuditContext{}); err != nil {
		t.Fatalf("retry: %v", err)
	}
	changed := input
	changed.DisplayName = "Other"
	if err := s.Submit(ctx, token, changed, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("different retry: %v", err)
	}
	var clients, engagements, snapshots int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM clients), (SELECT COUNT(*) FROM engagements), (SELECT COUNT(*) FROM intake_offering_requests)`).Scan(&clients, &engagements, &snapshots); err != nil {
		t.Fatal(err)
	}
	if clients != 1 || engagements != 1 || snapshots != 1 {
		t.Fatalf("unexpected counts: %d %d %d", clients, engagements, snapshots)
	}
	var consentText, consentVersion string
	if err := db.QueryRow(`SELECT intake_consent_text, intake_consent_version FROM clients`).Scan(&consentText, &consentVersion); err != nil || consentText != "Consent" || consentVersion != ConsentVersion("Consent") {
		t.Fatalf("consent snapshot: %q %q %v", consentText, consentVersion, err)
	}
	if err := s.SetConsent(ctx, owner, boot.WorkspaceID, "Changed consent", identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := s.Submit(ctx, token, input, identity.AuditContext{}); err != nil {
		t.Fatalf("retry after consent change: %v", err)
	}
	if err := s.SetConsent(ctx, owner, boot.WorkspaceID, "Consent", identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var engagementID int64
	if err := db.QueryRow(`SELECT engagement_id FROM intake_offering_requests`).Scan(&engagementID); err != nil {
		t.Fatal(err)
	}
	if err := s.SetOfferingPublished(ctx, owner, boot.WorkspaceID, int64(entry.ID), int64(price.ID), false, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if values, err := s.PublicOfferings(ctx, token); err != nil || len(values) != 0 {
		t.Fatalf("unpublished: %+v %v", values, err)
	}
	if err := s.SetOfferingPublished(ctx, owner, boot.WorkspaceID, int64(entry.ID), int64(price.ID), true, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := s.GetOfferingRequest(ctx, owner, boot.WorkspaceID, engagement.ID(engagementID))
	if err != nil || snapshot.Name != "Consultation" || snapshot.Amount == nil || *snapshot.Amount != amount {
		t.Fatalf("snapshot: %+v %v", snapshot, err)
	}
	limitedToken, err := auth.CreateAPIToken(ctx, owner, "engagement-only", []identity.Permission{"engagements:read", "clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	limited, err := auth.AuthenticateAPIToken(ctx, limitedToken.Secret, "engagements:read", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetOfferingRequest(ctx, limited, boot.WorkspaceID, engagement.ID(engagementID)); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("price scope: %v", err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = s.ExportSection(ctx, tx, limited, boot.WorkspaceID, 100)
	tx.Rollback()
	if !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("export scope: %v", err)
	}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	exported, count, err := s.ExportSection(ctx, tx, owner, boot.WorkspaceID, 100)
	tx.Rollback()
	if err != nil || count != 2 || exported["intakeOfferingRequests"] == nil || exported["intakePublishedOfferings"] == nil {
		t.Fatalf("export: %v %d %v", exported, count, err)
	}
	catalogToken, err := auth.CreateAPIToken(ctx, owner, "catalog-only", []identity.Permission{"catalog_entries:read", "prices:read", "currencies:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	catalogActor, err := auth.AuthenticateAPIToken(ctx, catalogToken.Secret, "catalog_entries:read", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	exported, count, err = s.ExportSection(ctx, tx, catalogActor, boot.WorkspaceID, 100)
	tx.Rollback()
	if err != nil || count != 1 || exported["intakePublishedOfferings"] == nil || exported["intakeOfferingRequests"] != nil {
		t.Fatalf("catalog-only export: %v %d %v", exported, count, err)
	}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, count, err = s.ExportSection(ctx, tx, owner, boot.WorkspaceID, 1)
	tx.Rollback()
	if err != nil || count != 1 {
		t.Fatalf("limited export: %d %v", count, err)
	}
	otherEntry, err := catalog.NewService(db, auth, nil).Create(ctx, owner, boot.WorkspaceID, "Other", nil, []catalog.PriceOption{{Mode: "fixed", Amount: &amount, Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`UPDATE intake_offering_requests SET price_id = ? WHERE engagement_id = ?`, otherEntry.Prices[0].ID, engagementID); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	_, _, err = s.ExportSection(ctx, tx, owner, boot.WorkspaceID, 100)
	tx.Rollback()
	if !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("mismatched offering reference: %v", err)
	}
	if _, err := s.GetOfferingRequest(ctx, owner, boot.WorkspaceID+1, engagement.ID(engagementID)); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("foreign snapshot: %v", err)
	}
	second := input
	second.RequestKey = "request-key-for-offering-tests-0005"
	if err := s.Submit(ctx, token, second, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var duplicates, transactions int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM clients WHERE possible_duplicate = 1), (SELECT COUNT(*) FROM transactions_entries)`).Scan(&duplicates, &transactions); err != nil {
		t.Fatal(err)
	}
	if duplicates != 1 || transactions != 0 {
		t.Fatalf("duplicate flags %d, transactions %d", duplicates, transactions)
	}
	catalogService := catalog.NewService(db, auth, nil)
	if _, err := catalogService.AddPrice(ctx, owner, boot.WorkspaceID, entry.ID.String(), catalog.PriceOption{Mode: "manual", Currency: "USD", Variant: "Other"}); err != nil {
		t.Fatal(err)
	}
	if err := catalogService.DeletePrice(ctx, owner, boot.WorkspaceID, entry.ID, price.ID); !errors.Is(err, catalog.ErrInUse) {
		t.Fatalf("historical price deletion: %v", err)
	}
	if err := catalogService.Delete(ctx, owner, boot.WorkspaceID, entry.ID); !errors.Is(err, catalog.ErrInUse) {
		t.Fatalf("historical entry deletion: %v", err)
	}
	if _, err := db.Exec(`UPDATE catalog_entries SET archived_at = '2026-01-01' WHERE id = ?`, entry.ID); err != nil {
		t.Fatal(err)
	}
	input.RequestKey = "request-key-for-offering-tests-0003"
	if err := s.Submit(ctx, token, input, identity.AuditContext{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("archived: %v", err)
	}
}
