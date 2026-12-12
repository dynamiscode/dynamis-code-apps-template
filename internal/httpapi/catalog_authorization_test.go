package httpapi_test

import (
	"context"
	"encoding/json"
	"example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/identity"
	"net/http"
	"testing"
	"time"
)

func TestCatalogRESTCompleteRoleMatrix(t *testing.T) {
	routes, db, workspace, ownerToken := testHandler(t)
	ctx := context.Background()
	auth, err := identity.NewService(db, "sqlite")
	if err != nil {
		t.Fatal(err)
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(workspace)
	var ownerID identity.UserID
	if err := db.QueryRowContext(ctx, "SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = 'owner'", workspaceID).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, ownerID, workspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'catalog-reader', 1, 'Catalog reader', '[]', '[{"Permission":"resources:read"},{"Permission":"catalog_entries:read"},{"Permission":"prices:read"},{"Permission":"currencies:read"}]')`, workspaceID); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + workspace + "/catalog"
	for _, role := range []identity.Role{identity.Owner, identity.Admin, identity.Member, identity.Viewer} {
		t.Run(string(role), func(t *testing.T) {
			user := ownerID
			if role != identity.Owner {
				invitationRole := role
				var roleIDs []identity.WorkspaceRoleID
				if role == identity.Member || role == identity.Viewer {
					invitationRole = identity.Member
					roleIDs = append(roleIDs, "catalog-reader")
				}
				inv, err := auth.CreateInvitation(ctx, actor, string(role)+"@example.com", invitationRole, time.Hour, identity.AuditContext{}, roleIDs...)
				if err != nil {
					t.Fatal(err)
				}
				proof, err := auth.BeginInvitationEmailVerification(ctx, inv.Secret)
				if err != nil {
					t.Fatal(err)
				}
				user, _, err = auth.CreateInvitedLocalUser(ctx, proof.Secret, "long-enough-password", identity.AuditContext{})
				if err != nil {
					t.Fatal(err)
				}
			}
			principal, err := auth.Authorize(ctx, user, workspaceID, identity.ResourcesRead)
			if err != nil {
				t.Fatal(err)
			}
			scopes := []identity.Permission{identity.ResourcesRead, "catalog_entries:read", "prices:read", "currencies:read"}
			if role == identity.Owner || role == identity.Admin {
				scopes = append(scopes, "catalog_entries:create", "catalog_entries:update", "catalog_entries:archive", "catalog_entries:restore", "catalog_entries:delete", "prices:create", "prices:update", "prices:delete")
			}
			token, err := auth.CreateAPIToken(ctx, principal, "catalog", scopes, nil, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			seed := serveAuthorized(routes, http.MethodPost, path, `{"name":"Seed","prices":[{"mode":"manual","currency":"USD","variant":"Initial"}]}`, ownerToken, nil)
			var entry struct {
				ID       string `json:"id"`
				Revision int64  `json:"revision"`
			}
			if err := json.Unmarshal(seed.Body.Bytes(), &entry); err != nil || entry.ID == "" {
				t.Fatal(seed.Body.String())
			}
			entryPath := path + "/" + entry.ID
			seedPrice := serveAuthorized(routes, http.MethodPost, entryPath+"/prices", `{"mode":"manual","currency":"USD","variant":"Visit"}`, ownerToken, nil)
			var row struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(seedPrice.Body.Bytes(), &row); err != nil || row.ID == "" {
				t.Fatal(seedPrice.Body.String())
			}
			if r := serveAuthorized(routes, http.MethodGet, path, "", token.Secret, nil); r.Code != http.StatusOK {
				t.Fatalf("read: %d", r.Code)
			}
			writable := role == identity.Owner || role == identity.Admin
			for _, op := range []struct {
				method, target, body string
				success              int
			}{
				{http.MethodPost, path, `{"name":"New","prices":[{"mode":"manual","currency":"USD","variant":"Initial"}]}`, http.StatusCreated},
				{http.MethodPut, entryPath, `{"name":"Edited"}`, http.StatusNoContent},
				{http.MethodPost, entryPath + "/prices", `{"mode":"manual","currency":"USD","variant":"Other"}`, http.StatusCreated},
				{http.MethodPut, entryPath + "/prices/" + row.ID, `{"mode":"manual","currency":"USD","variant":"Edited"}`, http.StatusNoContent},
				{http.MethodDelete, entryPath + "/prices/" + row.ID, "", http.StatusNoContent},
				{http.MethodPost, entryPath + "/archive", "", http.StatusNoContent},
				{http.MethodPost, entryPath + "/unarchive", "", http.StatusNoContent},
				{http.MethodDelete, entryPath, "", http.StatusNoContent},
			} {
				want := http.StatusForbidden
				if writable {
					want = op.success
				}
				var before string
				if !writable {
					list := serveAuthorized(routes, http.MethodGet, path+"?includeArchived=true", "", ownerToken, nil)
					if list.Code != http.StatusOK {
						t.Fatalf("catalog before denied write = %d %s", list.Code, list.Body.String())
					}
					before = list.Body.String()
				}
				result := serveAuthorized(routes, op.method, op.target, op.body, token.Secret, map[string]string{"If-Match": httpapi.ETag(entry.Revision)})
				if result.Code != want {
					t.Errorf("%s %s: %d want %d", op.method, op.target, result.Code, want)
				}
				if !writable {
					list := serveAuthorized(routes, http.MethodGet, path+"?includeArchived=true", "", ownerToken, nil)
					if list.Code != http.StatusOK || list.Body.String() != before {
						t.Fatalf("%s %s changed catalog despite refusal: %d %s", op.method, op.target, list.Code, list.Body.String())
					}
				}
			}
		})
	}
}
