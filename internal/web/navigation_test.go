package web

import molecules "example.com/dynamis-code/apps-template/internal/web/components/molecules"
import organisms "example.com/dynamis-code/apps-template/internal/web/components/organisms"
import templates "example.com/dynamis-code/apps-template/internal/web/components/templates"

import (
	"bytes"
	"context"
	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
	"net/http"
	"strings"
	"testing"
)

func TestAvatarUsesSessionProfileAcrossRenderPaths(t *testing.T) {
	env := newClientsTestEnv(t)
	for _, path := range []string{"/account", "/workspaces/" + env.workspaceID.String(), env.listPath()} {
		response := request(env.routes, http.MethodGet, path, nil, env.cookies, nil)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `class="text-sm font-semibold">O</span>`) {
			t.Errorf("%s: expected signed-in avatar initial (status %d)", path, response.Code)
		}
	}
}

func TestCatalogWorkspaceNavigation(t *testing.T) {
	_, _, workspaceID, _ := testWeb(t, 10)
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	data := viewmodel.PageData{Catalog: catalog, Locale: "en", Workspace: identity.WorkspaceSummary{ID: workspaceID}, NavPage: "catalog"}
	for _, enabled := range []bool{false, true} {
		data.NavPaths = map[string]string{}
		if enabled {
			data.NavPaths["catalog"] = "/workspaces/" + workspaceID.String() + "/catalog"
		}
		var body bytes.Buffer
		if err := organisms.WorkspaceNav(data).Render(context.Background(), &body); err != nil {
			t.Fatal(err)
		}
		link := `aria-current="page" href="/workspaces/` + workspaceID.String() + `/catalog"`
		if strings.Contains(body.String(), link) != enabled {
			t.Errorf("catalog enabled=%v: active catalog link mismatch", enabled)
		}
	}
}

func TestAccountNavigationCurrentPage(t *testing.T) {
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	for page, path := range map[string]string{"account": "/account", "notifications": "/notifications", "language": "/settings/language", "security": "/security", "sessions": "/sessions"} {
		data := viewmodel.PageData{Catalog: catalog, Locale: "en", NavPage: page}
		var body bytes.Buffer
		if err := organisms.AccountNavigation(data).Render(context.Background(), &body); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(body.String(), `aria-current="page" href="`+path+`"`) || strings.Count(body.String(), `aria-current="page"`) != 1 {
			t.Errorf("%s: expected one current navigation link", page)
		}
		if !strings.Contains(body.String(), `<nav class="sidebar-navigation" aria-label=`) || !strings.Contains(body.String(), `<ul class="menu w-full">`) || !strings.Contains(body.String(), `class="menu-title`) || strings.Contains(body.String(), `class="border`) {
			t.Errorf("%s: expected semantic sidebar links without borders", page)
		}
	}
}

func TestWorkspaceSidebarNavigationPermissions(t *testing.T) {
	_, _, workspaceID, _ := testWeb(t, 10)
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	base := "/workspaces/" + workspaceID.String()
	for _, tc := range []struct {
		name    string
		data    viewmodel.PageData
		present []string
		absent  []string
	}{
		{"invitation settings", viewmodel.PageData{NavSection: "settings", NavPage: "invitations", Workspace: identity.WorkspaceSummary{ID: workspaceID}, NavPaths: map[string]string{"people": base + "/settings/invitations", "tokens": base + "/settings/tokens"}}, []string{base + "/settings/invitations", base + "/settings/tokens"}, []string{base + "/settings/members", base + "/settings/export", base + "/settings/email", base + "/settings/audit"}},
		{"owner settings", viewmodel.PageData{NavSection: "settings", NavPage: "email", Workspace: identity.WorkspaceSummary{ID: workspaceID}, NavPaths: map[string]string{"email": base + "/settings/email", "audit": base + "/settings/audit", "provisioning": base + "/settings/provisioning", "intake": base + "/intake"}}, []string{base + "/settings/email", base + "/settings/audit", base + "/settings/provisioning", base + "/intake"}, nil},
		{"workspace features disabled", viewmodel.PageData{NavPage: "workspace", Workspace: identity.WorkspaceSummary{ID: workspaceID}, NavPaths: map[string]string{"home": base}}, []string{base}, []string{base + "/clients", base + "/engagements", base + "/catalog", base + "/files"}},
		{"workspace features enabled", viewmodel.PageData{NavPage: "catalog", ClientsNavPath: base + "/clients", Workspace: identity.WorkspaceSummary{ID: workspaceID}, NavPaths: map[string]string{"engagements": base + "/engagements", "catalog": base + "/catalog", "files": base + "/files"}}, []string{base + "/clients", base + "/engagements", base + "/catalog", base + "/files"}, nil},
		{"client create only", viewmodel.PageData{NavPage: "clients", ClientsNavPath: base + "/clients/new", Workspace: identity.WorkspaceSummary{ID: workspaceID}}, []string{base + "/clients/new"}, []string{base + "/engagements", base + "/catalog", base + "/files"}},
		{"transactions granted", viewmodel.PageData{NavPage: "transactions", Workspace: identity.WorkspaceSummary{ID: workspaceID}, NavPaths: map[string]string{"transactions": base + "/transactions"}}, []string{base + "/transactions"}, nil},
		{"transactions denied", viewmodel.PageData{NavPage: "workspace", Workspace: identity.WorkspaceSummary{ID: workspaceID}, NavPaths: map[string]string{"home": base}}, nil, []string{base + "/transactions"}},
		{"scheduling granted", viewmodel.PageData{NavPage: "scheduling", Workspace: identity.WorkspaceSummary{ID: workspaceID}, NavPaths: map[string]string{"scheduling": base + "/scheduling"}}, []string{base + "/scheduling"}, nil},
		{"scheduling denied", viewmodel.PageData{NavPage: "workspace", Workspace: identity.WorkspaceSummary{ID: workspaceID}, NavPaths: map[string]string{"home": base}}, nil, []string{base + "/scheduling"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.data.Catalog, tc.data.Locale = catalog, "en"
			var body bytes.Buffer
			if err := organisms.WorkspaceNav(tc.data).Render(context.Background(), &body); err != nil {
				t.Fatal(err)
			}
			html := body.String()
			if !strings.Contains(html, `<nav class="sidebar-navigation" aria-label=`) || !strings.Contains(html, `<ul class="menu w-full">`) || !strings.Contains(html, `class="menu-title`) || strings.Count(html, `aria-current="page"`) != 1 || strings.Contains(html, `class="border`) || strings.Contains(html, `class="btn`) {
				t.Errorf("sidebar semantics or current page incorrect: %s", html)
			}
			for _, path := range tc.present {
				if !strings.Contains(html, `href="`+path+`"`) {
					t.Errorf("missing destination %s", path)
				}
			}
			for _, path := range tc.absent {
				if strings.Contains(html, `href="`+path+`"`) {
					t.Errorf("unexpected destination %s", path)
				}
			}
		})
	}
}

func TestEngagementSidebarCurrentPage(t *testing.T) {
	_, _, workspaceID, _ := testWeb(t, 10)
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	base := "/workspaces/" + workspaceID.String()
	for _, tc := range []struct {
		path, current string
	}{
		{base + "/engagements", "/engagements"},
		{base + "/engagements/board", "/engagements"},
		{base + "/engagement-stages", "/engagement-stages"},
		{base + "/engagement-stages/example", "/engagement-stages"},
		{base + "/clients", "/clients"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			data := viewmodel.PageData{Catalog: catalog, Locale: "en", Workspace: identity.WorkspaceSummary{ID: workspaceID}, NavPage: "clients", CurrentPath: tc.path, ClientsEnabled: true, ClientsNavPath: base + "/clients", EngagementEnabled: true, NavPaths: map[string]string{"engagements": base + "/engagements", "stages": base + "/engagement-stages"}}
			var body bytes.Buffer
			if err := organisms.WorkspaceNav(data).Render(context.Background(), &body); err != nil {
				t.Fatal(err)
			}
			if strings.Count(body.String(), `aria-current="page"`) != 1 || !strings.Contains(body.String(), `aria-current="page" href="`+base+tc.current+`"`) {
				t.Errorf("incorrect sidebar current page: %s", body.String())
			}
		})
	}
}

func TestNavigationComponentsEscapeInput(t *testing.T) {
	_, _, workspaceID, _ := testWeb(t, 10)
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	components := map[string]func(viewmodel.PageData) templ.Component{
		"ui-head": templates.UiHead, "skip-link": molecules.SkipLink, "workspace-context": organisms.WorkspaceContext,
		"account-menu": organisms.AccountMenu, "workspace-nav": organisms.WorkspaceNav, "people-tabs": organisms.PeopleTabs,
	}
	data := viewmodel.PageData{
		Catalog: catalog, Locale: "es", NavSection: "settings", NavPage: "invitations",
		Workspace: identity.WorkspaceSummary{ID: workspaceID, Name: "<script>", Role: identity.Viewer},
		NavPaths:  map[string]string{"people": "/workspaces/" + workspaceID.String() + "/settings/invitations"},
		CSRF:      `"><script>`,
	}
	for name, component := range components {
		var body bytes.Buffer
		if err := component(data).Render(context.Background(), &body); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.Contains(body.String(), "<script>") {
			t.Errorf("%s renders unescaped input", name)
		}
		switch name {
		case "workspace-context":
			if !strings.Contains(body.String(), "&lt;script&gt;") {
				t.Error("workspace name was not escaped")
			}
		case "workspace-nav":
			if !strings.Contains(body.String(), `aria-current="page"`) {
				t.Error("settings active state changed")
			}
		case "account-menu":
			if !strings.Contains(body.String(), `name="csrf" value="&#34;&gt;&lt;script&gt;"`) {
				t.Error("logout CSRF value was not preserved and escaped")
			}
		case "ui-head":
			if !strings.Contains(body.String(), `data-msg-step-of=`) || !strings.Contains(body.String(), "{step}") {
				t.Error("translated form-script messages are missing")
			}
		}
	}
}
