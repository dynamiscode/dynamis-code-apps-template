package finance

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestCardOpeningAndCorrections(t *testing.T) {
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "cards@example.com", Password: "long-enough-password", WorkspaceName: "Cards"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	in := CardCreateInput{Name: "Card", Currency: "USD", Amount: "12.34", Locale: "en", OpeningOn: "2020-01-01", Reference: "Opening statement", Reason: "Onboarding", Attested: true, OperationKey: "open-card"}
	invalid := in
	invalid.Attested = false
	if _, err := s.CreateCard(ctx, actor, owner.WorkspaceID, invalid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing attestation: %v", err)
	}
	invalid = in
	invalid.Amount = "12.345"
	if _, err := s.CreateCard(ctx, actor, owner.WorkspaceID, invalid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("fractional minor unit: %v", err)
	}
	invalid = in
	invalid.Currency = "EUR"
	if _, err := s.CreateCard(ctx, actor, owner.WorkspaceID, invalid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("disabled currency: %v", err)
	}
	invalid = in
	invalid.EvidenceFileID = 999999
	if _, err := s.CreateCard(ctx, actor, owner.WorkspaceID, invalid); err == nil {
		t.Fatal("inaccessible evidence accepted")
	}
	card, err := s.CreateCard(ctx, actor, owner.WorkspaceID, in)
	if err != nil || card.OpeningAmountMinor != 1234 || card.Revision != 1 {
		t.Fatalf("opening: %+v %v", card, err)
	}
	retry, err := s.CreateCard(ctx, actor, owner.WorkspaceID, in)
	if err != nil || retry.ID != card.ID {
		t.Fatalf("opening retry: %+v %v", retry, err)
	}
	invalid = in
	invalid.Amount = "12.35"
	if _, err := s.CreateCard(ctx, actor, owner.WorkspaceID, invalid); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatched retry: %v", err)
	}
	correction := CardCorrectionInput{Amount: "10.00", Locale: "en", EffectiveOn: "2020-02-01", Reason: "Correct opening", Revision: 1, OperationKey: "correct-card"}
	beforeOpening := correction
	beforeOpening.EffectiveOn = "2019-12-31"
	if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, card.ID, beforeOpening); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("correction before opening: %v", err)
	}
	if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, card.ID, correction); err != nil {
		t.Fatal(err)
	}
	if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, card.ID, correction); err != nil {
		t.Fatalf("correction retry: %v", err)
	}
	mismatch := correction
	mismatch.Amount = "9.00"
	if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, card.ID, mismatch); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatched correction: %v", err)
	}
	stale := correction
	stale.OperationKey = "stale"
	if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, card.ID, stale); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale review: %v", err)
	}
	detail, corrections, err := s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || detail.OpeningAmountMinor != 1234 || detail.Revision != 2 || len(corrections) != 1 || corrections[0].AmountMinor != -234 {
		t.Fatalf("correction history: %+v %+v %v", detail, corrections, err)
	}
	var fileID int64
	if err := db.QueryRowContext(ctx, `INSERT INTO files(workspace_id,owner_user_id,object_key,original_name,size,status,created_at,updated_at) VALUES($1,$2,'card-evidence','evidence.txt',1,'ready','2026-01-01','2026-01-01') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&fileID); err != nil {
		t.Fatal(err)
	}
	withEvidence := in
	withEvidence.OperationKey = "evidence-card"
	withEvidence.EvidenceFileID = fileID
	evidenceCard, err := s.CreateCard(ctx, actor, owner.WorkspaceID, withEvidence)
	if err != nil {
		t.Fatalf("ready evidence: %v", err)
	}
	detail, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, evidenceCard.ID)
	if err != nil || detail.EvidenceAvailable == nil || !*detail.EvidenceAvailable {
		t.Fatalf("available evidence: %+v %v", detail, err)
	}
	evidenceCorrection := correction
	evidenceCorrection.OperationKey = "correct-evidence-card"
	token, err := auth.CreateAPIToken(ctx, actor, "finance only", []identity.Permission{"finance_accounts:read", "finance_accounts:update"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	limited, err := auth.AuthenticateAPIToken(ctx, token.Secret, "finance_accounts:update", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PreviewCardCorrection(ctx, limited, owner.WorkspaceID, evidenceCard.ID, evidenceCorrection); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("preview with inaccessible evidence: %v", err)
	}
	if err := s.CorrectCard(ctx, limited, owner.WorkspaceID, evidenceCard.ID, evidenceCorrection); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("correction with inaccessible evidence: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE files SET status='failed' WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, fileID); err != nil {
		t.Fatal(err)
	}
	detail, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, evidenceCard.ID)
	if err != nil || detail.EvidenceAvailable == nil || *detail.EvidenceAvailable || detail.OpeningAmountMinor != 1234 {
		t.Fatalf("unavailable evidence: %+v %v", detail, err)
	}
	retry, err = s.CreateCard(ctx, actor, owner.WorkspaceID, withEvidence)
	if err != nil || retry.ID != evidenceCard.ID {
		t.Fatalf("retry after evidence unavailable: %+v %v", retry, err)
	}
	if _, err := s.PreviewCardCorrection(ctx, actor, owner.WorkspaceID, evidenceCard.ID, evidenceCorrection); err != nil {
		t.Fatalf("preview with unavailable evidence: %v", err)
	}
	if err := s.CorrectCard(ctx, actor, owner.WorkspaceID, evidenceCard.ID, evidenceCorrection); err != nil {
		t.Fatalf("correction with unavailable evidence: %v", err)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.GetCard(ctx, otherActor, other, card.ID); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross-workspace read: %v", err)
	}
	if err := s.CorrectCard(ctx, otherActor, other, card.ID, correction); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross-workspace correction: %v", err)
	}

	admin, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var user identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email,created_at) VALUES ($1,$2) RETURNING id`, "cards-writer@example.com", now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES ($1,$2,$3,$4) RETURNING id`, owner.WorkspaceID, user, identity.Member, now).Scan(&member); err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Card test finance writer", Grants: []identity.RoleGrant{{Permission: "finance_accounts:read"}, {Permission: "finance_accounts:create"}, {Permission: "finance_accounts:update"}, {Permission: "currencies:read"}}}}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, admin, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, admin, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := auth.ListWorkspaceRoles(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	var roleID identity.WorkspaceRoleID
	for _, role := range roles {
		if role.Name == "Card test finance writer" {
			roleID = role.ID
		}
	}
	if roleID == "" {
		t.Fatal("finance role not found")
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, admin, member, []identity.WorkspaceRoleID{roleID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	writer := identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	if _, err := s.Create(ctx, writer, owner.WorkspaceID, CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "1.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "writer-bank"}); err != nil {
		t.Fatalf("existing finance writer denied: %v", err)
	}
	writerCards, err := s.ListCards(ctx, writer, owner.WorkspaceID)
	if err != nil {
		t.Fatalf("finance writer card read: %v", err)
	}
	found := false
	for _, item := range writerCards {
		if item.ID == card.ID && item.CurrentLiabilityMinor == 1000 {
			found = true
		}
	}
	if !found {
		t.Fatalf("finance writer missing visible card: %+v", writerCards)
	}
	if visible, _, err := s.GetCard(ctx, writer, owner.WorkspaceID, card.ID); err != nil || visible.CurrentLiabilityMinor != 1000 {
		t.Fatalf("finance writer card detail: %+v %v", visible, err)
	}
	if _, err := s.CreateCard(ctx, writer, owner.WorkspaceID, in); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("finance writer card create: %v", err)
	}
	if err := s.CorrectCard(ctx, writer, owner.WorkspaceID, card.ID, correction); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("finance writer card correction: %v", err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	target, err := s.CardForPurchaseInTx(ctx, tx, writer, owner.WorkspaceID, card.ID)
	if err != nil || target.ID != card.ID || target.Currency != "USD" || target.OpeningOn != "2020-01-01" || target.Revision != 2 {
		t.Fatalf("purchase target: %+v %v", target, err)
	}
	if _, err := s.CardForPurchaseInTx(ctx, tx, writer, other, card.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("cross-workspace purchase access: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	noCardToken, err := auth.CreateAPIToken(ctx, actor, "currency only", []identity.Permission{"currencies:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	noCardActor, err := auth.AuthenticateAPIToken(ctx, noCardToken.Secret, "currencies:read", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ListCards(ctx, noCardActor, owner.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("card list without read scope: %v", err)
	}
	if hidden, _, err := s.GetCard(ctx, noCardActor, owner.WorkspaceID, card.ID); !errors.Is(err, identity.ErrForbidden) || hidden.ID != 0 || hidden.CurrentLiabilityMinor != 0 {
		t.Fatalf("card detail without read scope: %+v %v", hidden, err)
	}
}
