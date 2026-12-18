package clients

import (
	"fmt"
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
	var stale int
	if err := f.db.QueryRowContext(f.ctx, `SELECT COUNT(*) FROM customer_grant_attempts WHERE window_start < $1`, verificationTime(now.Add(-24*time.Hour))).Scan(&stale); err != nil {
		t.Fatal(err)
	}
	if stale != 0 {
		t.Fatalf("stale rate-limit windows retained: %d", stale)
	}
}
