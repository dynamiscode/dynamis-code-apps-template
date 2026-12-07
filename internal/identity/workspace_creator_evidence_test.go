package identity

import (
	"context"
	"errors"
	"testing"
)

func TestAttestWorkspaceCreator(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, s)
	admin := Principal{UserID: owner.UserID, AuthMethod: "session"}
	var other UserID
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES ('other@example.com', '2026-01-01') RETURNING id`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	legacy := insertWorkspace(t, s, db, "Legacy private name")
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', '2026-01-01')`, legacy, other); err != nil {
		t.Fatal(err)
	}
	limit := int64(4)
	if err := s.SetWorkspaceCreatorAllowance(ctx, admin, owner.UserID, &limit, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateWorkspace(ctx, admin, WorkspaceCreateInput{Name: "Blocked"}, AuditContext{}); !errors.Is(err, ErrWorkspaceCreatorUnknown) {
		t.Fatalf("unknown attribution allowed growth: %v", err)
	}
	if err := s.AttestWorkspaceCreator(ctx, Principal{UserID: other, AuthMethod: "session"}, legacy, owner.UserID, "external record 123", true, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("non-admin attestation: %v", err)
	}
	for _, tc := range []struct {
		reference string
		attested  bool
	}{{"", true}, {"external record 123", false}, {"bad\nreference", true}} {
		if err := s.AttestWorkspaceCreator(ctx, admin, legacy, owner.UserID, tc.reference, tc.attested, AuditContext{}); !errors.Is(err, ErrInvalidCreatorEvidence) {
			t.Fatalf("invalid evidence accepted: %v", err)
		}
	}
	if err := s.AttestWorkspaceCreator(ctx, admin, legacy, owner.UserID, "external record 123", true, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var creator UserID
	var reference string
	var actor UserID
	if err := db.QueryRow(`SELECT creator_user_id, reference, attested_by_user_id FROM workspace_creator_evidence WHERE workspace_id = ?`, legacy).Scan(&creator, &reference, &actor); err != nil {
		t.Fatal(err)
	}
	if creator != owner.UserID || actor != owner.UserID || reference != "external record 123" {
		t.Fatal("attestation was not preserved")
	}
	if err := s.AttestWorkspaceCreator(ctx, admin, legacy, other, "another reference", true, AuditContext{}); !errors.Is(err, ErrInvalidCreatorEvidence) {
		t.Fatalf("known creator changed: %v", err)
	}
	var membership int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ? AND user_id = ? AND role = 'owner'`, legacy, other).Scan(&membership); err != nil || membership != 1 {
		t.Fatalf("membership changed: %v", err)
	}
	var audits int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE event_type = 'workspace.creator_attribution.attested' AND actor_user_id = ? AND target_key = ?`, owner.UserID, legacy).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("audit missing: %v", err)
	}
	if _, err := s.CreateWorkspace(ctx, admin, WorkspaceCreateInput{Name: "Allowed"}, AuditContext{}); err != nil {
		t.Fatalf("verified attribution blocked growth: %v", err)
	}
}
