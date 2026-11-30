package web

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type deniedExport func(context.Context, identity.Principal, identity.WorkspaceID, identity.AuditContext) ([]byte, error)

func (f deniedExport) Export(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, audit identity.AuditContext) ([]byte, error) {
	return f(ctx, actor, workspaceID, audit)
}

func TestExportDenialUsesCurrentWorkspaceRead(t *testing.T) {
	for _, tc := range []struct {
		name     string
		err      error
		loseRead bool
		status   int
	}{
		{"forbidden with read", identity.ErrForbidden, false, http.StatusForbidden},
		{"forbidden without read", identity.ErrForbidden, true, http.StatusNotFound},
		{"invalid credential", identity.ErrInvalidToken, false, http.StatusForbidden},
		{"internal error", errors.New("failure"), false, http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, auth, workspaceID, owner, db := testWebWithMFARawDB(t, 10, false)
			cookies, _ := noJSSession(t, auth, owner.UserID)
			handler.exporter = deniedExport(func(ctx context.Context, _ identity.Principal, workspaceID identity.WorkspaceID, _ identity.AuditContext) ([]byte, error) {
				if tc.loseRead {
					if _, err := db.ExecContext(ctx, `UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, identity.Viewer, workspaceID, owner.UserID); err != nil {
						t.Fatal(err)
					}
				}
				return nil, tc.err
			})
			response := request(handler.Routes(), http.MethodGet, "/workspaces/"+workspaceID.String()+"/settings/export/download", nil, cookies, nil)
			if response.Code != tc.status {
				t.Fatalf("status = %d, want %d", response.Code, tc.status)
			}
		})
	}
}
