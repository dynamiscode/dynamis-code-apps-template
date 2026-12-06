package workspaceemail

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
)

func TestManagedConnectionRevocationWarnsWithoutLeaking(t *testing.T) {
	for _, hasDefault := range []bool{false, true} {
		t.Run(map[bool]string{false: "no-default", true: "default-configured"}[hasDefault], func(t *testing.T) {
			ctx := context.Background()
			var fallback appmail.Sender
			if hasDefault {
				fallback = &recordingSender{}
			}
			service, db, manager, _ := testService(t, fallback)
			now := time.Now().UTC().Format(time.RFC3339Nano)
			var target identity.WorkspaceID
			if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Private child", now).Scan(&target); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, target, manager.UserID, identity.Owner, now); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, target, manager.WorkspaceID, now, `{"connections":{"exercise":true,"delegate":true}}`); err != nil {
				t.Fatal(err)
			}
			if err := service.Save(ctx, manager, manager.WorkspaceID, validInput("secret-value"), identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
			view, err := service.Managed(ctx, manager, target)
			if err != nil {
				t.Fatal(err)
			}
			if err := service.ApplyManaged(ctx, manager, target, view.ReviewToken, identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
			if _, err := service.auth.UpdateManagedWorkspaceGrants(ctx, manager, target, 0, identity.ManagementGrants{}, identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
			if err := service.auth.AuthorizeManagedWorkspace(ctx, manager, target, identity.ManagementConnections); !errors.Is(err, identity.ErrForbidden) {
				t.Fatalf("authority remains: %v", err)
			}
			_, err = service.SenderFor(ctx, target.String())
			if hasDefault && err != nil {
				t.Fatal(err)
			}
			if !hasDefault && !errors.Is(err, appmail.ErrNotConfigured) {
				t.Fatalf("missing sender: %v", err)
			}
			for _, workspace := range []identity.WorkspaceID{target, manager.WorkspaceID} {
				var body string
				if err := db.QueryRow(`SELECT body FROM notifications WHERE workspace_id = ? AND user_id = ? AND notification_type = 'managed_email'`, workspace, manager.UserID).Scan(&body); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(body, "instance default") || strings.Contains(body, "secret-value") || strings.Contains(body, "Private child") || strings.Contains(body, "smtp.example.com") {
					t.Fatalf("unsafe or missing warning: %q", body)
				}
			}
		})
	}
}
