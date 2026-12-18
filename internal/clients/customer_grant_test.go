package clients

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestCustomerGrantSQLite(t *testing.T)   { testCustomerGrant(t, newFixture(t)) }
func TestCustomerGrantPostgres(t *testing.T) { testCustomerGrant(t, newPostgresFixture(t)) }

func testCustomerGrant(t *testing.T, f fixture) {
	t.Helper()
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	f.service.now = func() time.Time { return now }
	address := fmt.Sprintf("customer-%d@example.com", f.workspaceID)
	client, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "Client", Email: address}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	if err := f.db.QueryRowContext(f.ctx, `INSERT INTO users (email, created_at, email_verified_at) VALUES ($1,$2,$2) RETURNING id`, address, verificationTime(now)).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.IssueCustomerGrant(f.ctx, f.member, f.workspaceID, client.ID, "identity checked"); err == nil {
		t.Fatal("member issued grant without permission")
	}
	grant, err := f.service.IssueCustomerGrant(f.ctx, f.owner, f.workspaceID, client.ID, "identity checked")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.ReviewCustomerGrant(f.ctx, f.owner.UserID, grant.Code); err == nil {
		t.Fatal("wrong account reviewed grant")
	}
	if _, err := f.db.ExecContext(f.ctx, `UPDATE users SET email_verified_at = NULL WHERE id = $1`, user); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.ReviewCustomerGrant(f.ctx, user, grant.Code); err == nil {
		t.Fatal("unverified account reviewed grant")
	}
	if err := f.service.AcceptCustomerGrant(f.ctx, user, grant.Code); err == nil {
		t.Fatal("unverified account accepted grant")
	}
	if _, err := f.db.ExecContext(f.ctx, `UPDATE users SET email_verified_at = $1 WHERE id = $2`, verificationTime(now), user); err != nil {
		t.Fatal(err)
	}
	review, err := f.service.ReviewCustomerGrant(f.ctx, user, grant.Code)
	if err != nil || review.ClientName != "Client" {
		t.Fatalf("review: %+v %v", review, err)
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); <-start; results <- f.service.AcceptCustomerGrant(f.ctx, user, grant.Code) }()
	}
	close(start)
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("accepted %d times", successes)
	}
	export := func(actor identity.Principal) []map[string]any {
		t.Helper()
		tx, err := f.db.BeginTx(f.ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		sections, _, err := f.service.ExportSection(f.ctx, tx, actor, f.workspaceID, 100)
		if err != nil {
			t.Fatal(err)
		}
		grants, _ := sections["customerGrants"].([]map[string]any)
		return grants
	}
	visible := export(f.owner)
	if len(visible) != 1 || visible[0]["attestedBy"] != f.owner.UserID || visible[0]["acceptedBy"] != nil {
		t.Fatalf("authorized grant actors = %+v", visible)
	}
	encoded, err := json.Marshal(visible)
	if err != nil || strings.Contains(string(encoded), grant.Code) || strings.Contains(string(encoded), identity.SecretHash(grant.Code)) {
		t.Fatalf("grant export contains a secret or could not be encoded: %v", err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Grant export reader", Grants: []identity.RoleGrant{{Permission: clientRead}}}}
	preview, err := f.auth.PreviewWorkspaceRoleChange(f.ctx, f.owner, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.auth.ApplyWorkspaceRoleChange(f.ctx, f.owner, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := f.auth.ListWorkspaceRoles(f.ctx, f.owner)
	if err != nil {
		t.Fatal(err)
	}
	var role identity.WorkspaceRoleID
	for _, r := range roles {
		if r.Name == "Grant export reader" {
			role = r.ID
		}
	}
	var member identity.MemberID
	if err := f.db.QueryRowContext(f.ctx, `SELECT id FROM workspace_members WHERE workspace_id = $1 AND user_id = $2`, f.workspaceID, f.viewer.UserID).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if err := f.auth.SetMemberWorkspaceRoles(f.ctx, f.owner, member, []identity.WorkspaceRoleID{role}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	restricted := export(f.viewer)
	if len(restricted) != 1 || restricted[0]["attestedBy"] != nil || restricted[0]["acceptedBy"] != nil {
		t.Fatalf("restricted grant export leaked actors: %+v", restricted)
	}
	if err := f.auth.AddMember(f.ctx, f.owner, user, identity.Member, identity.AuditContext{}, role); err != nil {
		t.Fatal(err)
	}
	self := export(identity.Principal{UserID: user, WorkspaceID: f.workspaceID, AuthMethod: "test"})
	if len(self) != 1 || self[0]["acceptedBy"] != user || self[0]["attestedBy"] != nil {
		t.Fatalf("self grant export = %+v", self)
	}
	visible = export(f.owner)
	if len(visible) != 1 || visible[0]["acceptedBy"] != user {
		t.Fatalf("member grant actor missing: %+v", visible)
	}
	if _, err := f.db.ExecContext(f.ctx, `DELETE FROM workspace_members WHERE workspace_id = $1 AND user_id = $2`, f.workspaceID, user); err != nil {
		t.Fatal(err)
	}
	visible = export(f.owner)
	if len(visible) != 1 || visible[0]["acceptedBy"] != nil {
		t.Fatalf("removed member grant actor leaked: %+v", visible)
	}
	if !f.service.CustomerCanAccessClient(f.ctx, user, f.workspaceID, client.ID) {
		t.Fatal("accepted customer cannot access own client")
	}
	if _, err := f.auth.Authorize(f.ctx, user, f.workspaceID, identity.ResourcesWrite); err == nil {
		t.Fatal("customer grant granted workspace staff access")
	}
	if f.service.CustomerCanAccessClient(f.ctx, f.owner.UserID, f.workspaceID, client.ID) || f.service.CustomerCanAccessClient(f.ctx, user, f.workspaceID+1, client.ID) || f.service.CustomerCanAccessClient(f.ctx, user, f.workspaceID, client.ID+1) {
		t.Fatal("grant leaked to another user or workspace")
	}
	if err := f.service.AcceptCustomerGrant(f.ctx, user, grant.Code); err == nil {
		t.Fatal("replay accepted")
	}
	status, err := f.service.CustomerGrantStatus(f.ctx, f.owner, f.workspaceID, client.ID)
	if err != nil || status.Status != "accepted" {
		t.Fatalf("status %+v %v", status, err)
	}
	if err := f.service.RevokeCustomerGrant(f.ctx, f.owner, f.workspaceID, client.ID); err != nil {
		t.Fatal(err)
	}
	requireAudit(t, f, wantAudit{"customer_grant.issue", "customer_grant.issued", "client", int64(client.ID), f.owner, "{}"})
	requireAudit(t, f, wantAudit{"customer_grant.revoke", "customer_grant.revoked", "client", int64(client.ID), f.owner, "{}"})
	if f.service.CustomerCanAccessClient(f.ctx, user, f.workspaceID, client.ID) {
		t.Fatal("revoked grant still grants access")
	}
	status, err = f.service.CustomerGrantStatus(f.ctx, f.owner, f.workspaceID, client.ID)
	if err != nil || status.Status != "revoked" {
		t.Fatalf("status %+v %v", status, err)
	}
	grant, err = f.service.IssueCustomerGrant(f.ctx, f.owner, f.workspaceID, client.ID, "identity checked")
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(24 * time.Hour)
	if err := f.service.AcceptCustomerGrant(f.ctx, user, grant.Code); err == nil {
		t.Fatal("expired invitation accepted")
	}
	now = now.Add(time.Hour)
	grant, err = f.service.IssueCustomerGrant(f.ctx, f.owner, f.workspaceID, client.ID, "identity checked")
	if err != nil {
		t.Fatal(err)
	}
	email := "changed@example.com"
	if _, err := f.service.Update(f.ctx, f.owner, f.workspaceID, client.ID, client.Version, UpdateInput{Email: &email}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := f.service.AcceptCustomerGrant(f.ctx, user, grant.Code); err == nil {
		t.Fatal("old address accepted")
	}
	other, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "Other client", Email: address}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherGrant, err := f.service.IssueCustomerGrant(f.ctx, f.owner, f.workspaceID, other.ID, "identity checked")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.AcceptCustomerGrant(f.ctx, user, otherGrant.Code); err != nil {
		t.Fatal(err)
	}
	other, err = f.service.Update(f.ctx, f.owner, f.workspaceID, other.ID, other.Version, UpdateInput{Email: &email}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if f.service.CustomerCanAccessClient(f.ctx, user, f.workspaceID, other.ID) {
		t.Fatal("address change did not revoke accepted grant")
	}
	if _, err := f.service.Update(f.ctx, f.owner, f.workspaceID, other.ID, other.Version, UpdateInput{Email: &address}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if f.service.CustomerCanAccessClient(f.ctx, user, f.workspaceID, other.ID) {
		t.Fatal("restoring address revived revoked grant")
	}
	pending, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "Pending client", Email: address}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	pendingGrant, err := f.service.IssueCustomerGrant(f.ctx, f.owner, f.workspaceID, pending.ID, "identity checked")
	if err != nil {
		t.Fatal(err)
	}
	for range 20 {
		_, _ = f.service.ReviewCustomerGrant(f.ctx, f.owner.UserID, "")
	}
	if err := f.service.customerGrantAttempt(f.ctx, f.owner.UserID); err == nil {
		t.Fatal("principal exceeded redemption limit")
	}
	if _, err := f.service.ReviewCustomerGrant(f.ctx, user, pendingGrant.Code); err != nil {
		t.Fatalf("other principal blocked by exhausted limit: %v", err)
	}
	var stale int
	if err := f.db.QueryRowContext(f.ctx, `SELECT COUNT(*) FROM customer_grant_attempts WHERE window_start < $1`, verificationTime(now.Add(-24*time.Hour))).Scan(&stale); err != nil {
		t.Fatal(err)
	}
	if stale != 0 {
		t.Fatalf("stale rate-limit windows retained: %d", stale)
	}
}
