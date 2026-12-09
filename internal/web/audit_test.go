package web

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
)

func TestAuditFragmentUsesWorkspaceLocale(t *testing.T) {
	handler, auth, workspaceID, owner := testWeb(t, 10)
	ctx := context.Background()
	if err := auth.SetUserLocale(ctx, owner.UserID, "", identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	principal, err := auth.Authorize(ctx, owner.UserID, workspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.UpdateWorkspaceLocale(ctx, principal, "es", identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspaceID.String() + "/settings/audit"
	for _, target := range []string{path + "?all=1", path + "?part=table"} {
		response := request(handler, http.MethodGet, target, nil, cookies, map[string]string{"HX-Request": "true", "Accept-Language": "en"})
		if response.Code != http.StatusOK || response.Header().Get("Content-Language") != "es" || !strings.Contains(response.Body.String(), "Historial de auditoría") {
			t.Errorf("%s: status=%d language=%q, want Spanish audit history", target, response.Code, response.Header().Get("Content-Language"))
		}
	}
}

func TestAuditTablePreservesLongValuesAndActorFallback(t *testing.T) {
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	value := strings.Repeat("x", 880) + "<end>"
	data := viewmodel.PageData{Locale: "en", Catalog: catalog, AuditHistory: []identity.AuditHistoryEntry{{
		EventType: value, ActorUserID: 42, AuthMethod: value, Action: value, Outcome: value,
		TargetType: value, TargetLabel: value, CategoryName: value,
		CategoryPreviousName: value, CategoryNewName: value,
	}}}
	var output strings.Builder
	if err := auditTable(data).Render(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	body := output.String()
	if strings.Count(body, strings.Repeat("x", 880)+"&lt;end&gt;") != 9 {
		t.Error("long audit values were truncated or not escaped")
	}
	if !strings.Contains(body, "<code>"+strconv.Itoa(42)+"</code>") {
		t.Error("missing actor ID fallback")
	}
}

func TestAuditTableDisplaysKnownActor(t *testing.T) {
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	data := viewmodel.PageData{
		Locale: "en", Catalog: catalog,
		AuditHistory:     []identity.AuditHistoryEntry{{ActorUserID: 42}},
		AuditActorEmails: map[identity.UserID]string{42: "actor@example.com"},
	}
	var output strings.Builder
	if err := auditTable(data).Render(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "actor@example.com") || strings.Contains(output.String(), "<code>42</code>") {
		t.Error("known actor was not displayed by email")
	}
}

func TestAuditTableDisplaysNeutralActorLabel(t *testing.T) {
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		locale string
		want   string
	}{
		{"en", "Unknown actor"},
		{"es", "Actor desconocido"},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			data := viewmodel.PageData{
				Locale: tc.locale, Catalog: catalog,
				AuditHistory: []identity.AuditHistoryEntry{{ActorUserID: 0}},
			}
			var output strings.Builder
			if err := auditTable(data).Render(context.Background(), &output); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(output.String(), tc.want) {
				t.Errorf("missing neutral actor label %q", tc.want)
			}
		})
	}
}

func TestAuditFragmentHonorsPermissions(t *testing.T) {
	for _, tc := range []struct {
		name        string
		permissions []identity.Permission
		want        int
	}{
		{"audit-reader", []identity.Permission{identity.WorkspaceRead, identity.AuditRead}, http.StatusOK},
		{"viewer", []identity.Permission{identity.WorkspaceRead}, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, auth, workspaceID, owner := testWeb(t, 10)
			ctx := context.Background()
			if err := auth.RecordAudit(ctx, identity.AuditEvent{
				EventType: "audit.permission.test", ActorUserID: owner.UserID, WorkspaceID: workspaceID,
				Action: "audit.permission.test", Outcome: "success", CreatedAt: time.Now().UTC(),
			}); err != nil {
				t.Fatal(err)
			}
			if err := auth.RecordAudit(ctx, identity.AuditEvent{
				EventType: "audit.system.test", WorkspaceID: workspaceID,
				Action: "audit.system.test", Outcome: "success", CreatedAt: time.Now().UTC(),
			}); err != nil {
				t.Fatal(err)
			}
			invitations, err := auth.Authorize(ctx, owner.UserID, workspaceID, identity.InvitationsManage)
			if err != nil {
				t.Fatal(err)
			}
			roleID := fixtureWorkspaceRole(t, auth, invitations, tc.permissions...)
			invitation, err := auth.CreateInvitation(ctx, invitations, tc.name+"@example.com", identity.Viewer, time.Hour, identity.AuditContext{}, roleID)
			if err != nil {
				t.Fatal(err)
			}
			userID, _, err := auth.CreateInvitedLocalUser(ctx, fixtureInvitationProof(t, auth, invitation.Secret), "viewer-long-password", identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			session, err := auth.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			path := "/workspaces/" + workspaceID.String() + "/settings/audit?part=table"
			response := request(handler, http.MethodGet, path, nil, []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}, map[string]string{"HX-Request": "true"})
			if response.Code != tc.want {
				t.Fatalf("audit fragment status = %d, want %d", response.Code, tc.want)
			}
			body := response.Body.String()
			if tc.want == http.StatusOK {
				if !strings.Contains(body, "audit.permission.test") || !strings.Contains(body, "audit.system.test") {
					t.Error("audit reader did not receive both human and system events")
				}
				for _, event := range []string{"audit.permission.test", "audit.system.test"} {
					for _, row := range strings.Split(body, "</tr>") {
						if strings.Contains(row, event) && !strings.Contains(row, "Unknown actor") {
							t.Errorf("%s did not use the neutral actor label", event)
						}
					}
				}
				if strings.Contains(body, "<code>"+strconv.FormatInt(int64(owner.UserID), 10)+"</code>") || strings.Contains(body, "owner@example.com") {
					t.Error("audit reader without member access received actor identity")
				}
			} else if strings.Contains(body, "audit.permission.test") {
				t.Error("unauthorized fragment exposed audit event")
			}
		})
	}
}
