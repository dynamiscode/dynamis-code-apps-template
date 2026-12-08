package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/listprefs"
	"example.com/dynamis-code/apps-template/internal/listviews"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestTransactionsViewRoutesDenyViewer(t *testing.T) {
	ctx := context.Background()
	h, auth, workspace, owner, db := testWebWithMFARawDB(t, 2, false)
	h.EnableTransactions(transactions.NewService(db, auth))
	h.EnableListPreferences(listprefs.NewService(db, config.SQLite, auth))
	views := listviews.NewService(db, config.SQLite, auth)
	h.EnableListViews(views)
	principal, err := auth.Authorize(ctx, owner.UserID, workspace, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	view, err := views.Create(ctx, principal, workspace, listviews.ListTransactions, "Shared", true, listviews.State{})
	if err != nil {
		t.Fatal(err)
	}
	inviter, err := auth.Authorize(ctx, owner.UserID, workspace, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	user := fixtureInvitedUser(t, auth, inviter, "viewer@example.com", identity.Viewer, identity.WorkspaceRead)
	session, err := auth.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	base := "/workspaces/" + workspace.String() + "/lists/transactions/views"
	id := strconv.FormatInt(view.ID, 10)
	for _, suffix := range []string{"", "/" + id + "/apply", "/" + id + "/update", "/" + id + "/rename", "/" + id + "/delete", "/" + id + "/default", "/clear/default"} {
		response := request(h.Routes(), http.MethodPost, base+suffix, url.Values{"csrf": {session.CSRFSecret}, "name": {"Changed"}}, cookies, nil)
		if response.Code != http.StatusForbidden {
			t.Errorf("%s = %d, want 403", suffix, response.Code)
		}
	}
}

func TestTransactionsVoidedStatusInVisibleRow(t *testing.T) {
	ctx := context.Background()
	h, auth, workspace, owner, db := testWebWithMFARawDB(t, 2, false)
	service := transactions.NewService(db, auth)
	h.EnableTransactions(service)
	h.clients = clients.NewService(db, config.SQLite, auth, 10)
	h.EnableListPreferences(listprefs.NewService(db, config.SQLite, auth))
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	ids := make(map[string]string)
	for _, description := range []string{"Voided receipt", "Active receipt"} {
		entry, err := service.Create(ctx, actor, workspace, transactions.Input{Description: description, Direction: "in", AmountMinor: 500, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2026-01-02"})
		if err != nil {
			t.Fatal(err)
		}
		ids[description] = entry.ID.String()
		if description == "Voided receipt" {
			if _, err := service.Void(ctx, actor, workspace, entry.ID, "Correction", "non_refund"); err != nil {
				t.Fatal(err)
			}
		}
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/transactions"
	routes := h.Routes()
	for _, state := range []struct {
		column, visible, badgeColumn string
	}{
		{"", "", "description"},
		{"status", "false", "description"},
		{"description", "false", "date"},
		{"status", "true", "date"},
	} {
		if state.column != "" {
			response := request(routes, http.MethodPost, path+"/preferences/columns/"+state.column, url.Values{"csrf": {session.CSRFSecret}, "visible": {state.visible}}, cookies, nil)
			if response.Code != http.StatusSeeOther {
				t.Fatalf("change %s visibility: %d %s", state.column, response.Code, response.Body)
			}
		}
		for _, fragment := range []bool{false, true} {
			target := path
			headers := map[string]string{}
			if fragment {
				target += "?part=results"
				headers["HX-Request"] = "true"
			}
			response := request(routes, http.MethodGet, target, nil, cookies, headers)
			body := response.Body.String()
			if response.Code != http.StatusOK {
				t.Fatalf("transactions, fragment=%t: %d %s", fragment, response.Code, body)
			}
			for _, pattern := range []string{`(?s)<tr class="list-row">.*?</tr>`, `(?s)<li class="list-row card relative p-4">.*?</li>`} {
				rows := regexp.MustCompile(pattern).FindAllString(body, -1)
				found := 0
				for _, row := range rows {
					for description, id := range ids {
						if !strings.Contains(row, id) {
							continue
						}
						found++
						cell := regexp.MustCompile(`(?s)<(?:td|dd)\b[^>]*data-column="` + state.badgeColumn + `"[^>]*>.*?</(?:td|dd)>`).FindString(row)
						if cell == "" || strings.Contains(cell, `>Voided</span>`) != (description == "Voided receipt") {
							t.Fatalf("incorrect void status in %s, fragment=%t: %s", state.badgeColumn, fragment, row)
						}
					}
				}
				if found != 2 {
					t.Fatalf("expected both receipts in desktop/mobile rows, fragment=%t: %s", fragment, body)
				}
			}
		}
	}
}
