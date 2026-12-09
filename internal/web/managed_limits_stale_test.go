package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"golang.org/x/net/html"
)

func TestManagedLimitsStaleDraftDoesNotRevertNewerChange(t *testing.T) {
	ctx := context.Background()
	h, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.InvitationsManage)
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, principal, "owner@example.com", identity.ManagementGrants{Limits: identity.ManagementRight{Exercise: true}}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := auth.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	target, err := auth.AcceptManagedWorkspaceInvitation(ctx, session.Secret, handoff.Token, handoff.Binding, identity.WorkspaceCreateInput{Name: "Managed target", Locale: "en"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	descendants, memberships := int64(2), int64(4)
	if err := auth.SetManagedLimits(ctx, principal, target, identity.ManagedWorkspaceLimits{Descendants: &descendants, Memberships: &memberships}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/managed-workspaces/" + target.String() + "/limits"
	routes := h.Routes()
	snapshot := func() url.Values {
		t.Helper()
		response := request(routes, http.MethodGet, path, nil, cookies, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("load limits: status %d", response.Code)
		}
		root, err := html.Parse(strings.NewReader(response.Body.String()))
		if err != nil {
			t.Fatal(err)
		}
		values := url.Values{}
		var visit func(*html.Node, bool)
		visit = func(node *html.Node, inForm bool) {
			if node.Type == html.ElementNode && node.Data == "form" {
				inForm = false
				for _, attr := range node.Attr {
					if attr.Key == "action" && attr.Val == path {
						inForm = true
					}
				}
			}
			if inForm && node.Type == html.ElementNode && node.Data == "input" {
				var name, value string
				for _, attr := range node.Attr {
					switch attr.Key {
					case "name":
						name = attr.Val
					case "value":
						value = attr.Val
					}
				}
				if name != "" {
					values.Add(name, value)
				}
			}
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				visit(child, inForm)
			}
		}
		visit(root, false)
		if values.Get("csrf") == "" || values.Get("descendants") != "2" || values.Get("memberships") != "4" {
			t.Fatalf("unexpected limits snapshot: %v", values)
		}
		return values
	}
	clients, retained := int64(17), int64(42)
	if err := auth.SetManagedLimits(ctx, principal, target, identity.ManagedWorkspaceLimits{Descendants: &descendants, Memberships: &memberships, Clients: &clients, RetainedBytes: &retained}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	aba := snapshot()
	for _, value := range []int64{9, descendants} {
		if _, err := db.Exec(`UPDATE managed_workspace_limits SET descendant_workspace_limit = ? WHERE workspace_id = ?`, value, target); err != nil {
			t.Fatal(err)
		}
	}
	aba.Set("memberships", "8")
	aba.Set("action", "save")
	abaResponse := request(routes, http.MethodPost, path, aba, cookies, nil)
	if !strings.Contains(abaResponse.Body.String(), "Review this update again") || !strings.Contains(abaResponse.Body.String(), `value="8"`) {
		t.Fatal("legacy ABA write did not reject and retain the draft")
	}
	legacy := snapshot()
	if err := auth.SetManagedLimitsPreserving(ctx, principal, target, identity.ManagedWorkspaceLimits{Descendants: &descendants, Memberships: &memberships}, identity.AuditContext{}, true, true); err != nil {
		t.Fatal(err)
	}
	legacy.Set("memberships", "8")
	legacy.Set("action", "save")
	legacyResponse := request(routes, http.MethodPost, path, legacy, cookies, nil)
	if !strings.Contains(legacyResponse.Body.String(), "Review this update again") || !strings.Contains(legacyResponse.Body.String(), `value="8"`) {
		t.Fatal("unconditional legacy update did not invalidate the draft")
	}
	a, b := snapshot(), snapshot()
	a.Set("descendants", "3")
	a.Set("action", "save")
	response := request(routes, http.MethodPost, path, a, cookies, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Limits saved.") {
		t.Fatalf("first save failed: status %d", response.Code)
	}
	view, err := auth.ManagedLimits(ctx, principal, target)
	if err != nil || view.Direct.Descendants == nil || *view.Direct.Descendants != 3 || view.Direct.Clients == nil || *view.Direct.Clients != clients || view.Direct.RetainedBytes == nil || *view.Direct.RetainedBytes != retained {
		t.Fatalf("first change or hidden limits not saved: %+v, %v", view.Direct, err)
	}
	b.Set("memberships", "5")
	b.Set("action", "save")
	response = request(routes, http.MethodPost, path, b, cookies, nil)
	if !strings.Contains(response.Body.String(), "Review this update again") || !strings.Contains(response.Body.String(), `value="5"`) {
		t.Fatal("stale save did not retain the draft with a review error")
	}
	view, err = auth.ManagedLimits(ctx, principal, target)
	if err != nil || view.Direct.Descendants == nil || *view.Direct.Descendants != 3 || view.Direct.Memberships == nil || *view.Direct.Memberships != 4 {
		t.Fatalf("stale draft changed limits: %+v, %v", view.Direct, err)
	}
}
