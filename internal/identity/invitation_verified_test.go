package identity

import (
	"context"
	"errors"
	"testing"
)

func TestInvitationRequiresVerifiedRecipientEmail(t *testing.T) {
	for _, handoff := range []bool{false, true} {
		t.Run(map[bool]string{false: "secret", true: "handoff"}[handoff], func(t *testing.T) {
			service, db := newTestService(t)
			ctx := context.Background()
			owner := bootstrapOwner(t, service)
			principal := mustAuthorize(t, service, owner.UserID, owner.WorkspaceID, InvitationsManage)
			invitation, err := service.CreateInvitation(ctx, principal, "recipient@example.com", Admin, 0, AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			user := insertUser(t, service, db, "recipient@example.com")
			accept := func() error {
				if handoff {
					returnTo, err := service.BeginInvitationReturn(ctx, invitation.Secret)
					if err != nil {
						return err
					}
					_, err = service.AcceptInvitationReturn(ctx, returnTo.Token, returnTo.Binding, user, AuditContext{})
					return err
				}
				_, err := service.AcceptInvitation(ctx, invitation.Secret, user, AuditContext{})
				return err
			}
			if err := accept(); !errors.Is(err, ErrInvalidInvitation) {
				t.Fatalf("unverified recipient: got %v, want invalid invitation", err)
			}
			if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), user); err != nil {
				t.Fatal(err)
			}
			if err := accept(); err != nil {
				t.Fatalf("verified recipient: %v", err)
			}
		})
	}
}
