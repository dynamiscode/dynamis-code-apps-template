package identity

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func ownershipTestSession(t *testing.T, service *Service, userID UserID) string {
	t.Helper()
	session, err := service.CreateSession(context.Background(), userID, "local", "", time.Hour, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return session.Secret
}

func TestOwnershipTransferAuthenticationAndCancellation(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, MembersManage)
	target := insertUser(t, service, db, "transfer-target@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, target, Member)
	other := insertUser(t, service, db, "transfer-other@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, other, Member)
	member := memberIDFor(t, service, owner, target)
	ownerSession := ownershipTestSession(t, service, bootstrap.UserID)
	targetSession := ownershipTestSession(t, service, target)
	otherSession := ownershipTestSession(t, service, other)
	if err := service.ProposeOwnershipTransfer(ctx, ownerSession, bootstrap.WorkspaceID, member, OwnershipReauthentication{Password: "wrong"}, AuditContext{}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
	if err := service.ProposeOwnershipTransfer(ctx, ownerSession, bootstrap.WorkspaceID, member, OwnershipReauthentication{OIDCProof: "owner-long-password"}, AuditContext{}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("password in proof field: %v", err)
	}
	if err := service.ProposeOwnershipTransfer(ctx, ownerSession, bootstrap.WorkspaceID, member, OwnershipReauthentication{Password: "owner-long-password"}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	pending, err := service.ListPendingOwnershipTransfersForUser(ctx, target)
	if err != nil || len(pending) != 1 || pending[0].TargetUserID != target {
		t.Fatalf("target pending: %+v %v", pending, err)
	}
	if _, err := service.PendingOwnershipTransfer(ctx, other, bootstrap.WorkspaceID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other lookup: %v", err)
	}
	if err := service.AcceptOwnershipTransfer(ctx, otherSession, bootstrap.WorkspaceID, OwnershipReauthentication{Password: "user-long-password"}, AuditContext{}); !errors.Is(err, ErrInvalidOwnershipTransfer) {
		t.Fatalf("other acceptance: %v", err)
	}
	if err := service.CancelOwnershipTransfer(ctx, ownerSession, bootstrap.WorkspaceID, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.AcceptOwnershipTransfer(ctx, targetSession, bootstrap.WorkspaceID, OwnershipReauthentication{Password: "user-long-password"}, AuditContext{}); !errors.Is(err, ErrInvalidOwnershipTransfer) {
		t.Fatalf("cancelled acceptance: %v", err)
	}
}

func TestOwnershipAcceptanceCompetesWithRemoval(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, MembersManage)
	target := insertUser(t, service, db, "racing-target@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, target, Member)
	member := memberIDFor(t, service, owner, target)
	ownerSession := ownershipTestSession(t, service, bootstrap.UserID)
	targetSession := ownershipTestSession(t, service, target)
	if err := service.ProposeOwnershipTransfer(ctx, ownerSession, bootstrap.WorkspaceID, member, OwnershipReauthentication{Password: "owner-long-password"}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make([]error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		results[0] = service.AcceptOwnershipTransfer(ctx, targetSession, bootstrap.WorkspaceID, OwnershipReauthentication{Password: "user-long-password"}, AuditContext{})
	}()
	go func() {
		defer wg.Done()
		results[1] = service.RemoveMember(ctx, owner, member, AuditContext{})
	}()
	wg.Wait()
	if results[0] != nil && !errors.Is(results[0], ErrInvalidOwnershipTransfer) && !isConcurrentWriteConflict(results[0]) {
		t.Fatalf("accept error = %v", results[0])
	}
	if results[1] != nil && !errors.Is(results[1], ErrLastOwner) && !isConcurrentWriteConflict(results[1]) {
		t.Fatalf("remove error = %v", results[1])
	}
	if (results[0] == nil) == (results[1] == nil) {
		t.Fatalf("expected exactly one side to win: accept=%v remove=%v", results[0], results[1])
	}
	var owners int
	var ownerID UserID
	if err := db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(user_id), 0) FROM workspace_members WHERE workspace_id = ? AND role = 'owner'`, bootstrap.WorkspaceID).Scan(&owners, &ownerID); err != nil || owners != 1 {
		t.Fatalf("owners = %d, %v", owners, err)
	}
	expectedOwner := bootstrap.UserID
	if results[0] == nil {
		expectedOwner = target
	}
	if ownerID != expectedOwner {
		t.Fatalf("owner = %d, want %d (accept=%v remove=%v)", ownerID, expectedOwner, results[0], results[1])
	}
}

func TestLeaveRevokesWorkspaceTokensAndPreservesOwner(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	user := insertUser(t, service, db, "leaving@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, user, Member)
	if _, err := db.Exec(`INSERT INTO api_tokens (user_id, workspace_id, name, secret_hash, scopes, created_at) VALUES (?, ?, 'test', 'test-hash', '[]', ?)`, user, bootstrap.WorkspaceID, timestamp(service.now())); err != nil {
		t.Fatal(err)
	}
	ownerSession := ownershipTestSession(t, service, bootstrap.UserID)
	userSession := ownershipTestSession(t, service, user)
	if err := service.LeaveWorkspace(ctx, ownerSession, bootstrap.WorkspaceID, AuditContext{}); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("owner leave: %v", err)
	}
	if err := service.LeaveWorkspace(ctx, userSession, bootstrap.WorkspaceID, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	insertMembership(t, service, db, bootstrap.WorkspaceID, user, Member)
	var revoked *string
	if err := db.QueryRow(`SELECT revoked_at FROM api_tokens WHERE secret_hash = 'test-hash'`).Scan(&revoked); err != nil || revoked == nil {
		t.Fatalf("revoked = %v, %v", revoked, err)
	}
}

func TestOwnershipOIDCProofBindingAndReplay(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	oidcSession, err := service.CreateSession(ctx, bootstrap.UserID, "oidc", "provider", time.Hour, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	other := insertUser(t, service, db, "proof-other@example.com")
	if _, err := db.Exec(`INSERT INTO ownership_reauthentication_proofs (secret_hash, user_id, session_id, workspace_id, operation, target_member_id, transfer_id, expires_at) VALUES (?, ?, ?, ?, 'accept', 42, 'transfer', ?)`, hashSecret("proof"), bootstrap.UserID, oidcSession.ID, bootstrap.WorkspaceID, timestamp(service.now().Add(time.Minute))); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	session := oidcSession.Session
	wrong := session
	wrong.UserID = other
	if err := service.consumeOwnershipReauthentication(ctx, tx, wrong, bootstrap.WorkspaceID, 42, "transfer", "accept", OwnershipReauthentication{OIDCProof: "proof"}); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("wrong user: %v", err)
	}
	if err := service.consumeOwnershipReauthentication(ctx, tx, session, bootstrap.WorkspaceID, 43, "transfer", "accept", OwnershipReauthentication{OIDCProof: "proof"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong target: %v", err)
	}
	if err := service.consumeOwnershipReauthentication(ctx, tx, session, bootstrap.WorkspaceID, 42, "replacement", "accept", OwnershipReauthentication{OIDCProof: "proof"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("replacement transfer: %v", err)
	}
	if err := service.consumeOwnershipReauthentication(ctx, tx, session, bootstrap.WorkspaceID, 42, "transfer", "propose", OwnershipReauthentication{OIDCProof: "proof"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong operation: %v", err)
	}
	if err := service.consumeOwnershipReauthentication(ctx, tx, session, bootstrap.WorkspaceID, 42, "transfer", "accept", OwnershipReauthentication{OIDCProof: "proof"}); err != nil {
		t.Fatal(err)
	}
	if err := service.consumeOwnershipReauthentication(ctx, tx, session, bootstrap.WorkspaceID, 42, "transfer", "accept", OwnershipReauthentication{OIDCProof: "proof"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("replay: %v", err)
	}
}

func TestOwnershipOIDCAuthenticationTime(t *testing.T) {
	now := time.Now().UTC()
	if !validOwnershipAuthTime(now, now, now) {
		t.Fatal("fresh authentication rejected")
	}
	if validOwnershipAuthTime(now.Add(-3*time.Minute), now.Add(-4*time.Minute), now) {
		t.Fatal("stale authentication accepted")
	}
	if validOwnershipAuthTime(now.Add(-time.Minute), now, now) {
		t.Fatal("authentication before request accepted")
	}
}

func TestAddMemberRequiresAndAssignsRolesAtomically(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, MembersManage)
	user := insertUser(t, service, db, "explicit-role@example.com")
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'role-test', 1, 'Test', '[]', '[]')`, bootstrap.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if err := service.AddMember(ctx, owner, user, Member, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("roleless add: %v", err)
	}
	if err := service.AddMember(ctx, owner, user, Member, AuditContext{}, WorkspaceRoleID("missing")); !errors.Is(err, ErrInvalidRole) {
		t.Fatalf("invalid role: %v", err)
	}
	if err := service.AddMember(ctx, owner, user, Member, AuditContext{}, WorkspaceRoleID("role-test")); err != nil {
		t.Fatal(err)
	}
	member := memberIDFor(t, service, owner, user)
	roles, err := service.ListMemberWorkspaceRoles(ctx, owner, member)
	if err != nil || len(roles) != 1 || roles[0] != WorkspaceRoleID("role-test") {
		t.Fatalf("assigned roles = %v, %v", roles, err)
	}
}

func TestOwnershipExpirationOnLookup(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, MembersManage)
	target := insertUser(t, service, db, "expiration-target@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, target, Member)
	member := memberIDFor(t, service, owner, target)
	session := ownershipTestSession(t, service, bootstrap.UserID)
	if err := service.ProposeOwnershipTransfer(ctx, session, bootstrap.WorkspaceID, member, OwnershipReauthentication{Password: "owner-long-password"}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	future := service.now().Add(ownershipTransferLifetime)
	service.now = func() time.Time { return future }
	pending, err := service.ListPendingOwnershipTransfersForUser(ctx, target)
	if err != nil || len(pending) != 0 {
		t.Fatalf("expired pending = %v, %v", pending, err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE event_type = 'workspace.ownership.expired' AND workspace_id = ?`, bootstrap.WorkspaceID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("expiration audit = %d, %v", count, err)
	}
}
