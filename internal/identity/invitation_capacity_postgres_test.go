package identity

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPostgresInvitationMembershipAdmissionRaces(t *testing.T) {
	for _, mode := range []string{"direct", "handoff", "registration"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			db := testdb.Postgres(t)
			a, err := NewService(db, config.Postgres)
			if err != nil {
				t.Fatal(err)
			}
			b, err := NewService(db, config.Postgres)
			if err != nil {
				t.Fatal(err)
			}
			owner, err := a.BootstrapFirstOwner(ctx, BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Owner"}, AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			actor := mustAuthorize(t, a, owner.UserID, owner.WorkspaceID, InvitationsManage)
			if _, err := a.exec(ctx, db, `INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (?, 2)`, owner.WorkspaceID); err != nil {
				t.Fatal(err)
			}
			type attempt struct {
				secret, token, binding, proof string
				user                          UserID
			}
			var attempts [2]attempt
			for i := range attempts {
				email := fmt.Sprintf("member%d@example.com", i)
				inv, err := a.CreateInvitation(ctx, actor, email, Admin, time.Hour, AuditContext{})
				if err != nil {
					t.Fatal(err)
				}
				attempts[i].secret = inv.Secret
				if mode == "registration" {
					proof, err := a.BeginInvitationEmailVerification(ctx, inv.Secret)
					if err != nil {
						t.Fatal(err)
					}
					attempts[i].proof = proof.Secret
				} else {
					attempts[i].user = postgresInsertUser(t, a, email)
					if _, err := a.exec(ctx, db, `UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(time.Now()), attempts[i].user); err != nil {
						t.Fatal(err)
					}
					if mode == "handoff" {
						handoff, err := a.BeginInvitationReturn(ctx, inv.Secret)
						if err != nil {
							t.Fatal(err)
						}
						attempts[i].token, attempts[i].binding = handoff.Token, handoff.Binding
					}
				}
			}
			accept := func(service *Service, i int) error {
				switch mode {
				case "direct":
					_, err := service.AcceptInvitation(ctx, attempts[i].secret, attempts[i].user, AuditContext{})
					return err
				case "handoff":
					_, err := service.AcceptInvitationReturn(ctx, attempts[i].token, attempts[i].binding, attempts[i].user, AuditContext{})
					return err
				default:
					_, _, err := service.CreateInvitedLocalUser(ctx, attempts[i].proof, "long-enough-password", AuditContext{})
					return err
				}
			}
			start := make(chan struct{})
			var wg sync.WaitGroup
			var results [2]error
			for i, service := range []*Service{a, b} {
				wg.Add(1)
				go func(i int, service *Service) { defer wg.Done(); <-start; results[i] = accept(service, i) }(i, service)
			}
			close(start)
			wg.Wait()
			loser, successes := -1, 0
			for i, result := range results {
				if result == nil {
					successes++
					continue
				}
				if !errors.Is(result, ErrManagedMembershipCapacity) && !errors.Is(result, ErrManagedWorkspaceAdmissionRetry) {
					t.Fatalf("initial %s loser: %v", mode, result)
				}
				loser = i
			}
			if successes != 1 {
				t.Fatalf("%s successes = %d, results %v", mode, successes, results)
			}
			if _, err := a.exec(ctx, db, `UPDATE managed_workspace_limits SET membership_limit = 3 WHERE workspace_id = ?`, owner.WorkspaceID); err != nil {
				t.Fatal(err)
			}
			if err := accept(a, loser); err != nil {
				t.Fatalf("%s retry after capacity increase: %v", mode, err)
			}
			if err := accept(a, loser); !errors.Is(err, ErrInvalidInvitation) {
				t.Fatalf("%s invitation reused: %v", mode, err)
			}
			if _, err := a.exec(ctx, db, `UPDATE managed_workspace_limits SET membership_limit = 4 WHERE workspace_id = ?`, owner.WorkspaceID); err != nil {
				t.Fatal(err)
			}
			inv, err := a.CreateInvitation(ctx, actor, "single@example.com", Admin, time.Hour, AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			attempts[0] = attempt{secret: inv.Secret}
			if mode == "registration" {
				proof, err := a.BeginInvitationEmailVerification(ctx, inv.Secret)
				if err != nil {
					t.Fatal(err)
				}
				attempts[0].proof = proof.Secret
			} else {
				attempts[0].user = postgresInsertUser(t, a, "single@example.com")
				if _, err := a.exec(ctx, db, `UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(time.Now()), attempts[0].user); err != nil {
					t.Fatal(err)
				}
				if mode == "handoff" {
					handoff, err := a.BeginInvitationReturn(ctx, inv.Secret)
					if err != nil {
						t.Fatal(err)
					}
					attempts[0].token, attempts[0].binding = handoff.Token, handoff.Binding
				}
			}
			start = make(chan struct{})
			for i, service := range []*Service{a, b} {
				wg.Add(1)
				go func(i int, service *Service) { defer wg.Done(); <-start; results[i] = accept(service, 0) }(i, service)
			}
			close(start)
			wg.Wait()
			successes = 0
			for _, result := range results {
				if result == nil {
					successes++
					continue
				}
				if !errors.Is(result, ErrInvalidInvitation) && !errors.Is(result, ErrManagedWorkspaceAdmissionRetry) {
					t.Fatalf("%s single-use loser: %v", mode, result)
				}
			}
			if successes != 1 {
				t.Fatalf("%s single-use successes = %d: %v", mode, successes, results)
			}
			var memberCount int
			if err := a.queryRow(ctx, db, `SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ?`, owner.WorkspaceID).Scan(&memberCount); err != nil || memberCount != 4 {
				t.Fatalf("%s membership count = %d: %v", mode, memberCount, err)
			}
		})
	}
}
