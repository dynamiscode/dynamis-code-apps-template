package intake

import (
	"context"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPostgresOfferingConcurrentRetry(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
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
	s := NewService(db, config.Postgres, auth)
	s.ConfigureCatalog()
	s.ConfigureEncryption(secretbox.New(map[int][]byte{1: make([]byte, 32)}, 1))
	if _, err := db.Exec(`INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES ($1, 'Open', 'open', 1)`, boot.WorkspaceID); err != nil {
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
	if err := s.SetOfferingPublished(ctx, owner, boot.WorkspaceID, int64(entry.ID), int64(entry.Prices[0].ID), true, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	offerings, err := s.PublicOfferings(ctx, token)
	if err != nil || len(offerings) != 1 {
		t.Fatalf("offerings: %+v %v", offerings, err)
	}
	o := offerings[0]
	input := Submission{DisplayName: "Visitor", Email: "visitor@example.test", Consent: true, ConsentVersion: ConsentVersion("Consent"), EntryID: o.EntryID, PriceID: o.PriceID, EntryRevision: o.EntryRevision, PriceRevision: o.PriceRevision, RequestKey: "request-key-for-offering-tests-0004"}
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() { <-start; results <- s.Submit(ctx, token, input, identity.AuditContext{}) }()
	}
	close(start)
	first, second := <-results, <-results
	if first != nil && second != nil {
		t.Fatalf("both submissions failed: %v; %v", first, second)
	}
	if err := s.Submit(ctx, token, input, identity.AuditContext{}); err != nil {
		t.Fatalf("retry after concurrent requests: %v", err)
	}
	var clients, engagements, snapshots int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM clients), (SELECT COUNT(*) FROM engagements), (SELECT COUNT(*) FROM intake_offering_requests)`).Scan(&clients, &engagements, &snapshots); err != nil {
		t.Fatal(err)
	}
	if clients != 1 || engagements != 1 || snapshots != 1 {
		t.Fatalf("partial or duplicate creation: %d %d %d", clients, engagements, snapshots)
	}
	var text, version string
	if err := db.QueryRow(`SELECT intake_consent_text, intake_consent_version FROM clients`).Scan(&text, &version); err != nil || text != "Consent" || version != ConsentVersion("Consent") {
		t.Fatalf("consent snapshot: %q %q %v", text, version, err)
	}
}

func TestPostgresOfferingReadsWithCatalogEnabled(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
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
	s := NewService(db, config.Postgres, auth)
	s.ConfigureCatalog()
	s.ConfigureEncryption(secretbox.New(map[int][]byte{1: make([]byte, 32)}, 1))
	if _, err := db.Exec(`INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES ($1, 'Open', 'open', 1)`, boot.WorkspaceID); err != nil {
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
	if err := s.SetOfferingPublished(ctx, owner, boot.WorkspaceID, int64(entry.ID), int64(entry.Prices[0].ID), true, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	choices, err := s.OfferingChoices(ctx, owner, boot.WorkspaceID)
	if err != nil || len(choices) != 1 || !choices[0].Published {
		t.Fatalf("choices: %+v %v", choices, err)
	}
	offering := choices[0]
	input := Submission{DisplayName: "Visitor", Email: "visitor@example.test", Consent: true, ConsentVersion: ConsentVersion("Consent"), EntryID: offering.EntryID, PriceID: offering.PriceID, EntryRevision: offering.EntryRevision, PriceRevision: offering.PriceRevision, RequestKey: "request-key-for-offering-tests-0007"}
	if err := s.Submit(ctx, token, input, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var engagementID int64
	if err := db.QueryRow(`SELECT engagement_id FROM intake_offering_requests`).Scan(&engagementID); err != nil {
		t.Fatal(err)
	}
	request, err := s.GetOfferingRequest(ctx, owner, boot.WorkspaceID, engagement.ID(engagementID))
	if err != nil || request.Name != "Consultation" {
		t.Fatalf("offering request: %+v %v", request, err)
	}
}
