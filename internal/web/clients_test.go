package web

import (
	"context"
	"database/sql"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/listprefs"
	"example.com/dynamis-code/apps-template/internal/listviews"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

type clientsTestEnv struct {
	db            *sql.DB
	routes        http.Handler
	auth          *identity.Service
	workspaceID   identity.WorkspaceID
	ownerID       identity.UserID
	cookies       []*http.Cookie
	csrf          string
	viewerCookies []*http.Cookie
	viewerCSRF    string
}

// newClientsTestEnv wires the web handler with the Clients service, signs in the
// workspace owner, and signs in a viewer invited to the same workspace.
func newClientsTestEnv(t *testing.T) clientsTestEnv {
	t.Helper()
	start := time.Now()
	defer func() { t.Logf("clients fixture setup: %s", time.Since(start)) }()
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns = 1
	cfg.Database.MaxIdleConns = 1
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, cfg.Database.Driver); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, cfg.Database.Driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Clients",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandlerWithServices(auth, nil, nil, cfg.HTTP, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	handler.EnableClients(clients.NewService(db, cfg.Database.Driver, auth, cfg.Data.ClientFieldsMaxPerWorkspace),
		listprefs.NewService(db, cfg.Database.Driver, auth))
	handler.EnableEngagement(engagement.NewService(db, cfg.Database.Driver, auth))
	intakeService := intake.NewService(db, cfg.Database.Driver, auth)
	intakeService.ConfigureEncryption(secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1))
	handler.EnableIntake(intakeService)
	handler.EnableListViews(listviews.NewService(db, cfg.Database.Driver, auth))
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	invitations, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.MembersManage)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'client-reader', 1, 'Client reader', '[]', '[{"Permission":"workspace:read"},{"Permission":"resources:read"},{"Permission":"members:read"},{"Permission":"clients:read"},{"Permission":"client_fields:read"},{"Permission":"engagements:read"},{"Permission":"engagement_stages:read"}]')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO users (email, created_at) VALUES ('viewer@example.com', 'now')`); err != nil {
		t.Fatal(err)
	}
	var viewerID identity.UserID
	if err := db.QueryRowContext(ctx, `SELECT id FROM users WHERE email = 'viewer@example.com'`).Scan(&viewerID); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, invitations, viewerID, identity.Member, identity.AuditContext{}, "client-reader"); err != nil {
		t.Fatal(err)
	}
	viewerSession, err := auth.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return clientsTestEnv{
		db: db, routes: handler.Routes(), auth: auth, workspaceID: owner.WorkspaceID, ownerID: owner.UserID,
		cookies:       []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}},
		csrf:          session.CSRFSecret,
		viewerCookies: []*http.Cookie{{Name: "session", Value: viewerSession.Secret}, {Name: "csrf", Value: viewerSession.CSRFSecret}},
		viewerCSRF:    viewerSession.CSRFSecret,
	}
}

func (env clientsTestEnv) listPath() string {
	return "/workspaces/" + env.workspaceID.String() + "/clients"
}

func TestInvitationForCreateOnlyRoleOpensAllowedAction(t *testing.T) {
	env := newClientsTestEnv(t)
	ctx := context.Background()
	if _, err := env.db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'invited-creator', 1, 'Invited creator', '[]', '[{"Permission":"clients:create"}]')`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	owner, err := env.auth.Authorize(ctx, env.ownerID, env.workspaceID, "invitations:create")
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := env.auth.CreateInvitation(ctx, owner, "invited-creator@example.com", identity.Member, time.Hour, identity.AuditContext{}, "invited-creator")
	if err != nil {
		t.Fatal(err)
	}
	proof, err := env.auth.BeginInvitationEmailVerification(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	path := "/invitations/" + proof.Secret + "/verify"
	page := request(env.routes, http.MethodGet, path, nil, nil, nil)
	csrf := responseCookie(page, "invitation_csrf")
	accepted := request(env.routes, http.MethodPost, path, url.Values{"csrf": {csrf.Value}, "password": {"new-member-password-123"}}, []*http.Cookie{csrf}, nil)
	if accepted.Code != http.StatusSeeOther || accepted.Header().Get("Location") != env.listPath()+"/new" {
		t.Fatalf("create-only invitation destination = %d to %q", accepted.Code, accepted.Header().Get("Location"))
	}
}

func TestClientCreateOnlyDoesNotRevealCreatedClient(t *testing.T) {
	env := newClientsTestEnv(t)
	ctx := context.Background()
	if _, err := env.db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'creator', 1, 'Creator', '[]', '[{"Permission":"clients:create"},{"Permission":"client_fields:create"}]')`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.ExecContext(ctx, `INSERT INTO users (email, created_at) VALUES ('creator@example.com', 'now')`); err != nil {
		t.Fatal(err)
	}
	var userID identity.UserID
	if err := env.db.QueryRowContext(ctx, `SELECT id FROM users WHERE email = 'creator@example.com'`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	owner, err := env.auth.Authorize(ctx, env.ownerID, env.workspaceID, identity.MembersManage)
	if err != nil {
		t.Fatal(err)
	}
	if err := env.auth.AddMember(ctx, owner, userID, identity.Member, identity.AuditContext{}, "creator"); err != nil {
		t.Fatal(err)
	}
	session, err := env.auth.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	home := request(env.routes, http.MethodGet, "/", nil, cookies, nil)
	if home.Code != http.StatusOK || !strings.Contains(home.Body.String(), `href="`+env.listPath()+`/new"`) {
		t.Fatalf("create-only workspace navigation = %d: %s", home.Code, home.Body.String())
	}
	page := request(env.routes, http.MethodGet, env.listPath()+"/new", nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `name="display_name"`) {
		t.Fatalf("create page = %d", page.Code)
	}
	if strings.Contains(page.Body.String(), "Back to clients") || !strings.Contains(page.Body.String(), "Back to workspaces") {
		t.Fatal("create-only client page links to an unreadable list")
	}
	created := request(env.routes, http.MethodPost, env.listPath(), url.Values{"csrf": {session.CSRFSecret}, "display_name": {"Hidden client"}}, cookies, nil)
	if created.Code != http.StatusSeeOther || created.Header().Get("Location") != env.listPath()+"/result" {
		t.Fatalf("write-only create = %d, location %q", created.Code, created.Header().Get("Location"))
	}
	result := request(env.routes, http.MethodGet, created.Header().Get("Location"), nil, cookies, nil)
	if result.Code != http.StatusOK || strings.Contains(result.Body.String(), "Hidden client") || !strings.Contains(result.Body.String(), `href="/"`) {
		t.Fatalf("write-only result = %d: %s", result.Code, result.Body.String())
	}
	fields := request(env.routes, http.MethodGet, "/workspaces/"+env.workspaceID.String()+"/client-fields", nil, cookies, nil)
	if fields.Code != http.StatusOK || !strings.Contains(fields.Body.String(), `name="label"`) || strings.Contains(fields.Body.String(), "No custom fields") {
		t.Fatalf("create-only fields = %d", fields.Code)
	}
	env.seedClient(t, "Another owner's client")
	if _, err := env.db.ExecContext(ctx, `UPDATE workspace_roles SET grants = '[{"Permission":"clients:create"},{"Permission":"clients:read","Conditions":["created_by_current_member"]},{"Permission":"client_fields:create"}]' WHERE workspace_id = ? AND id = 'creator'`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	list := request(env.routes, http.MethodGet, env.listPath()+"?all=1", nil, cookies, nil)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), "Hidden client") || strings.Contains(list.Body.String(), "Another owner") {
		t.Fatalf("conditional client list = %d: %s", list.Code, list.Body.String())
	}
	for _, suffix := range []string{"/engagements", "/catalog", "/transactions", "/files"} {
		if strings.Contains(list.Body.String(), `href="/workspaces/`+env.workspaceID.String()+suffix+`"`) {
			t.Fatalf("conditional client navigation exposes unauthorized %s", suffix)
		}
	}
	var clientID clients.ClientID
	if err := env.db.QueryRowContext(ctx, `SELECT id FROM clients WHERE display_name = 'Hidden client'`).Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.ExecContext(ctx, `UPDATE workspace_roles SET grants = '[{"Permission":"clients:update"}]' WHERE workspace_id = ? AND id = 'creator'`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	updated := request(env.routes, http.MethodPost, env.listPath()+"/"+clientID.String(), url.Values{"csrf": {session.CSRFSecret}, "version": {"1"}, "display_name": {"Updated client"}}, cookies, nil)
	if updated.Code != http.StatusSeeOther || updated.Header().Get("Location") != env.listPath()+"/result" {
		t.Fatalf("write-only update = %d, location %q", updated.Code, updated.Header().Get("Location"))
	}
	for _, target := range []clients.ClientID{clientID, clients.ClientID(999999)} {
		concealed := request(env.routes, http.MethodPost, env.listPath()+"/"+target.String(), url.Values{"csrf": {session.CSRFSecret}, "version": {"1"}, "display_name": {"Updated client"}}, cookies, nil)
		if concealed.Code != updated.Code || concealed.Header().Get("Location") != updated.Header().Get("Location") {
			t.Fatalf("unreadable stale or missing update = %d to %q", concealed.Code, concealed.Header().Get("Location"))
		}
	}
	invalid := request(env.routes, http.MethodPost, env.listPath()+"/"+clientID.String(), url.Values{"csrf": {session.CSRFSecret}, "version": {"2"}, "display_name": {""}}, cookies, nil)
	if invalid.Code != http.StatusUnprocessableEntity || strings.Contains(invalid.Body.String(), clientID.String()) || strings.Contains(invalid.Body.String(), "Updated client") {
		t.Fatalf("write-only invalid update = %d: %s", invalid.Code, invalid.Body.String())
	}
	if _, err := env.db.ExecContext(ctx, `UPDATE workspace_roles SET grants = '[{"Permission":"clients:update","Conditions":["created_by_current_member"]}]' WHERE workspace_id = ? AND id = 'creator'`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	var otherID clients.ClientID
	if err := env.db.QueryRowContext(ctx, `SELECT id FROM clients WHERE display_name = ?`, "Another owner's client").Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	denied := request(env.routes, http.MethodPost, env.listPath()+"/"+otherID.String(), url.Values{"csrf": {session.CSRFSecret}, "version": {"1"}, "display_name": {"Updated client"}}, cookies, nil)
	if denied.Code != updated.Code || denied.Header().Get("Location") != updated.Header().Get("Location") {
		t.Fatalf("unreadable conditional denial = %d to %q", denied.Code, denied.Header().Get("Location"))
	}
}

// TestClientsListMatchAnyJoinsFilters checks that match=any returns the union of two filters
// on different fields, and match=all returns their intersection.
func TestClientsListMatchAnyJoinsFilters(t *testing.T) {
	env := newClientsTestEnv(t)
	for _, client := range []struct{ name, email string }{
		{"Ada", "ada@example.test"}, {"Bea", "bea@example.test"}, {"Cy", "cy@example.test"},
	} {
		created := request(env.routes, http.MethodPost, env.listPath(), url.Values{
			"csrf": {env.csrf}, "display_name": {client.name}, "email": {client.email},
		}, env.cookies, nil)
		if created.Code != http.StatusSeeOther {
			t.Fatalf("create %s = %d", client.name, created.Code)
		}
	}
	list := func(t *testing.T, query string) (int, string) {
		t.Helper()
		response := request(env.routes, http.MethodGet, env.listPath()+withAll(query), nil, env.viewerCookies, nil)
		return response.Code, response.Body.String()
	}
	// Ada matches the name filter, Cy matches the email filter, and nobody matches both.
	code, body := list(t, "?filter=displayName:contains:Ada&filter=email:contains:cy@&match=any")
	results := strings.SplitN(body, `id="list-results"`, 2)
	if code != http.StatusOK || len(results) != 2 || !strings.Contains(results[1], ">Ada<") || !strings.Contains(results[1], ">Cy<") || strings.Contains(results[1], ">Bea<") {
		t.Fatalf("match=any = %d, want Ada and Cy: %s", code, body)
	}
	code, body = list(t, "?filter=displayName:contains:Ada&filter=email:contains:cy@&match=all")
	results = strings.SplitN(body, `id="list-results"`, 2)
	if code != http.StatusOK || len(results) != 2 || strings.Contains(results[1], ">Ada<") || strings.Contains(results[1], ">Cy<") || strings.Contains(results[1], ">Bea<") {
		t.Fatalf("match=all = %d, want no clients: %s", code, body)
	}
	code, _ = list(t, "?filter=displayName:contains:Ada&match=sometimes")
	if code != http.StatusBadRequest {
		t.Fatalf("invalid match = %d, want 400", code)
	}
	// The rows-per-page dropdown sits on the toolbar, offers 10, 30, 50, and 100, and keeps the match mode.
	code, body = list(t, "?filter=displayName:contains:Ada&filter=email:contains:cy@&match=any")
	if code != http.StatusOK || !strings.Contains(body, `list-page-size`) ||
		!strings.Contains(body, `limit=10`) || !strings.Contains(body, `limit=30`) ||
		!strings.Contains(body, `limit=100`) || !strings.Contains(body, `match=any`) {
		t.Fatalf("rows-per-page dropdown missing or match not kept: %d %s", code, body)
	}
}

// TestClientsAddFilterStepsChooseFieldThenCondition checks the two-step add-filter menu: the first
// step links each field, and the second step shows that field's conditions as radio buttons.
func TestClientsAddFilterStepsChooseFieldThenCondition(t *testing.T) {
	env := newClientsTestEnv(t)
	env.seedClient(t, "Ada")
	list := func(t *testing.T, query string) (int, string) {
		t.Helper()
		response := request(env.routes, http.MethodGet, env.listPath()+withAll(query), nil, env.viewerCookies, nil)
		return response.Code, response.Body.String()
	}
	code, body := list(t, "?filter=displayName:contains:Ada&sort=displayName")
	if code != http.StatusOK || !strings.Contains(body, `class="client-field-choices"`) ||
		!strings.Contains(body, `filter_field=displayName`) || !strings.Contains(body, `sort=displayName`) {
		t.Fatalf("step one lacks field links that keep the sort: %d %s", code, body)
	}
	code, body = list(t, "?filter=displayName:contains:Ada&filter_field=displayName")
	if code != http.StatusOK || strings.Contains(body, `class="client-field-choices"`) ||
		!strings.Contains(body, `type="radio" name="filter_op"`) || !strings.Contains(body, `name="filter_field" value="displayName"`) {
		t.Fatalf("step two lacks the condition radios: %d %s", code, body)
	}
	// Only fields with a range operator get the "to" value: text has none, a date has one.
	if _, body = list(t, "?filter=displayName:contains:Ada&filter_field=displayName"); strings.Contains(body, `filter_value_to`) {
		t.Fatalf("text field shows the range value: %s", body)
	}
	if _, body = list(t, "?filter=displayName:contains:Ada&filter_field=createdAt"); !strings.Contains(body, `filter_value_to`) {
		t.Fatalf("date field lacks the range value: %s", body)
	}
}

func TestClientsSearchWithoutMatchesShowsFilteredEmptyState(t *testing.T) {
	env := newClientsTestEnv(t)
	env.seedClient(t, "Ada")
	response := request(env.routes, http.MethodGet, env.listPath()+"?all=1&q=unmatched", nil, env.cookies, nil)
	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, "No clients match") || strings.Contains(body, "Add your first client") || !strings.Contains(body, `href="`+env.listPath()+`?all=1"`) {
		t.Fatalf("search empty state = %d: %s", response.Code, body)
	}
}

func TestClientsListShowsCreateFormOnlyToWriters(t *testing.T) {
	env := newClientsTestEnv(t)
	owner := request(env.routes, http.MethodGet, env.listPath()+"?all=1", nil, env.cookies, nil)
	if owner.Code != http.StatusOK || !strings.Contains(owner.Body.String(), `href="`+env.listPath()+`/new"`) {
		t.Fatalf("owner list = %d, want a link to the create page: %s", owner.Code, owner.Body.String())
	}
	body := owner.Body.String()
	emptyCard := strings.Index(body, `id="client-empty-state"`)
	createLink := strings.Index(body, `href="`+env.listPath()+`/new"`)
	if emptyCard < 0 || createLink < emptyCard || strings.Count(body, `href="`+env.listPath()+`/new"`) != 1 ||
		strings.Contains(body, `class="list-toolbar"`) || strings.Contains(body, `filter_field=archiveStatus`) ||
		!strings.Contains(body, `data-client-dialog`) {
		t.Fatalf("pristine list must show only the centered create action: %s", body)
	}
	viewerEmpty := request(env.routes, http.MethodGet, env.listPath()+"?all=1", nil, env.viewerCookies, nil)
	if strings.Contains(viewerEmpty.Body.String(), `href="`+env.listPath()+`/new"`) || strings.Contains(viewerEmpty.Body.String(), `data-client-dialog`) {
		t.Fatalf("viewer empty list must not offer create: %s", viewerEmpty.Body.String())
	}

	// With a row present the create action and menu sit above the filter toolbar.
	env.seedClient(t, "Ada")
	body = request(env.routes, http.MethodGet, env.listPath()+"?all=1", nil, env.cookies, nil).Body.String()
	heading := strings.Index(body, `class="feature-list-heading"`)
	actions := strings.Index(body, `class="feature-list-heading-actions"`)
	results := strings.Index(body, `id="client-results"`)
	createControls := strings.Index(body, `class="btn btn-primary" href="`+env.listPath()+`/new"`)
	menu := strings.Index(body, `aria-label="Manage"`)
	filterControls := strings.Index(body, `aria-label="Filter"`)
	listResults := strings.Index(body, `id="list-results"`)
	if heading < 0 || actions <= heading || createControls <= actions || menu <= createControls || results <= menu ||
		filterControls <= results || listResults <= filterControls {
		t.Fatalf("create and menu must be in the heading, before the filter toolbar: %s", body)
	}
	viewer := request(env.routes, http.MethodGet, env.listPath()+"?all=1", nil, env.viewerCookies, nil)
	body = viewer.Body.String()
	if viewer.Code != http.StatusOK || strings.Contains(body, `href="`+env.listPath()+`/new"`) ||
		strings.Contains(body, `data-client-dialog`) {
		t.Fatalf("viewer list = %d, want read-only without create controls: %s", viewer.Code, body)
	}
}

func TestClientsArchivedFilterAndMenus(t *testing.T) {
	env := newClientsTestEnv(t)
	created := request(env.routes, http.MethodPost, env.listPath(), url.Values{"csrf": {env.csrf}, "display_name": {"Ada"}}, env.cookies, nil)
	if created.Code != http.StatusSeeOther {
		t.Fatalf("create client = %d", created.Code)
	}
	path := created.Header().Get("Location")
	for _, page := range []string{env.listPath() + "?all=1", path} {
		body := request(env.routes, http.MethodGet, page, nil, env.cookies, nil).Body.String()
		for _, marker := range []string{`list-row-menu-button`, `list-action-items`, `list-action-item`, `action="` + path + `/delete"`, `name="csrf"`} {
			if !strings.Contains(body, marker) {
				t.Fatalf("%s menu missing %q: %s", page, marker, body)
			}
		}
	}
	active := request(env.routes, http.MethodGet, env.listPath()+"?all=1", nil, env.cookies, nil).Body.String()
	if !strings.Contains(active, `action="`+path+`/archive`) || strings.Contains(active, `<span>Edit</span>`) {
		t.Fatal("active client menu must offer archive instead of duplicate edit")
	}
	viewer := request(env.routes, http.MethodGet, env.listPath()+"?all=1", nil, env.viewerCookies, nil).Body.String()
	if strings.Contains(viewer, `action="`+path+`/archive`) {
		t.Fatal("viewer must not be offered archive")
	}
	confirmation := request(env.routes, http.MethodPost, path+"/archive", url.Values{"csrf": {env.csrf}}, env.cookies, nil)
	if !strings.Contains(confirmation.Body.String(), `name="confirm_archive"`) {
		t.Fatal("archive without confirmation must show a confirmation form")
	}
	archived := request(env.routes, http.MethodPost, path+"/archive", url.Values{"csrf": {env.csrf}, "confirm_archive": {"yes"}}, env.cookies, nil)
	if archived.Code != http.StatusSeeOther {
		t.Fatalf("archive client = %d", archived.Code)
	}
	body := request(env.routes, http.MethodGet, env.listPath()+"?all=1", nil, env.viewerCookies, nil).Body.String()
	if !strings.Contains(body, `filter_field=archiveStatus`) || !strings.Contains(body, `class="list-toolbar"`) {
		t.Fatalf("archived client must keep filter controls available: %s", body)
	}
	body = request(env.routes, http.MethodGet, env.listPath()+"?all=1&filter=archiveStatus:equals:archived", nil, env.viewerCookies, nil).Body.String()
	if !strings.Contains(body, ">Ada<") || strings.Contains(body, `action="`+path+`/delete"`) || strings.Contains(body, `action="`+path+`/unarchive"`) {
		t.Fatalf("viewer archived list must show client without mutation actions: %s", body)
	}
}

// seedClient creates one client through the form so a list is no longer pristine-empty.
func (e clientsTestEnv) seedClient(t *testing.T, name string) {
	t.Helper()
	created := request(e.routes, http.MethodPost, e.listPath(), url.Values{"csrf": {e.csrf}, "display_name": {name}}, e.cookies, nil)
	if created.Code != http.StatusSeeOther {
		t.Fatalf("seed client = %d: %s", created.Code, created.Body.String())
	}
}

// pageSizeIsLive reports whether the page-size form swaps the results region in place.
func pageSizeIsLive(body string) bool {
	start := strings.Index(body, "list-page-size")
	if start < 0 {
		return false
	}
	end := strings.Index(body[start:], "</details>")
	return end >= 0 && strings.Contains(body[start:start+end], "hx-get=")
}

func TestClientsListTemplShellLoadsRealtimeAssetsAndKeepsNativeForms(t *testing.T) {
	env := newClientsTestEnv(t)
	seeded := request(env.routes, http.MethodPost, env.listPath(), url.Values{
		"csrf": {env.csrf}, "display_name": {"Contoso"}, "email": {"contoso@example.test"},
	}, env.cookies, nil)
	if seeded.Code != http.StatusSeeOther {
		t.Fatalf("seed client = %d", seeded.Code)
	}
	if err := env.auth.UpdateWorkspaceLocale(context.Background(), mustOwnerPrincipal(t, env), "es", identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	page := request(env.routes, http.MethodGet, env.listPath()+"?all=1", nil, env.cookies, nil)
	body := page.Body.String()
	htmx := strings.Index(body, `<script defer src="/assets/htmx.min.js">`)
	app := strings.Index(body, `<script defer src="/assets/alpine-components.js">`)
	if page.Code != http.StatusOK || page.Header().Get("Content-Language") != "es" ||
		!strings.Contains(body, `href="/assets/clients.css"`) || htmx < 0 || app < 0 ||
		!strings.Contains(body, `method="get"`) ||
		!strings.Contains(body, `method="post"`) || !pageSizeIsLive(body) || !strings.Contains(body, `hx-target="#client-create-content"`) {
		t.Fatalf("Clients page contract: status=%d locale=%q css=%t htmx=%d app=%d get=%t post=%t hxGet=%t",
			page.Code, page.Header().Get("Content-Language"), strings.Contains(body, `href="/assets/clients.css"`), htmx, app,
			strings.Contains(body, `method="get"`), strings.Contains(body, `method="post"`),
			strings.Contains(body, `hx-get=`))
	}
}

func TestClientCreateRedirectsToShortIDDetailAndShowsValues(t *testing.T) {
	env := newClientsTestEnv(t)
	created := request(env.routes, http.MethodPost, env.listPath(), url.Values{
		"csrf": {env.csrf}, "display_name": {"Ada Lovelace"}, "email": {"ada@example.com"},
	}, env.cookies, nil)
	if created.Code != http.StatusSeeOther {
		t.Fatalf("create = %d, want 303: %s", created.Code, created.Body.String())
	}
	location := created.Header().Get("Location")
	if !strings.HasPrefix(location, env.listPath()+"/") {
		t.Fatalf("create redirect = %q, want the client detail path", location)
	}
	detailID := strings.TrimPrefix(location, env.listPath()+"/")
	if _, err := clients.ParseClientID(detailID); err != nil {
		t.Fatalf("detail path segment %q is not a client short ID: %v", detailID, err)
	}
	detail := request(env.routes, http.MethodGet, location, nil, env.viewerCookies, nil)
	if detail.Code != http.StatusOK || !strings.Contains(detail.Body.String(), "Ada Lovelace") ||
		!strings.Contains(detail.Body.String(), "ada@example.com") {
		t.Fatalf("viewer detail = %d: %s", detail.Code, detail.Body.String())
	}
	if strings.Contains(detail.Body.String(), `name="display_name"`) {
		t.Fatal("viewer detail renders an edit form")
	}
}

func TestClientIntakeDuplicateShowsWarningOnDetail(t *testing.T) {
	env := newClientsTestEnv(t)
	first := request(env.routes, http.MethodPost, env.listPath(), url.Values{
		"csrf": {env.csrf}, "display_name": {"First"}, "email": {"ada@example.com"},
	}, env.cookies, nil)
	if first.Code != http.StatusSeeOther {
		t.Fatalf("create = %d: %s", first.Code, first.Body.String())
	}
	owner, err := env.auth.Authorize(context.Background(), env.ownerID, env.workspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engagement.NewService(env.db, config.SQLite, env.auth).CreateStage(context.Background(), owner, env.workspaceID, engagement.StageInput{Name: "New", Kind: "open"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	svc := intake.NewService(env.db, config.SQLite, env.auth)
	svc.ConfigureEncryption(secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1))
	token, err := svc.Create(context.Background(), owner, env.workspaceID, "Consent", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	submitted := request(env.routes, http.MethodPost, "/intake/"+token, url.Values{
		"name": {"Second"}, "email": {"ADA@example.com"}, "consent": {"on"},
	}, nil, nil)
	if submitted.Code != http.StatusOK {
		t.Fatalf("intake = %d: %s", submitted.Code, submitted.Body.String())
	}
	var clientID clients.ClientID
	if err := env.db.QueryRow(`SELECT id FROM clients WHERE display_name = ?`, "Second").Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	detail := request(env.routes, http.MethodGet, env.listPath()+"/"+clientID.String(), nil, env.cookies, nil)
	if detail.Code != http.StatusOK || !strings.Contains(detail.Body.String(), "Possible duplicate client.") {
		t.Fatalf("duplicate detail lacks warning: %d %s", detail.Code, detail.Body.String())
	}
}

func TestClientDetailUsesSharedTemplComponents(t *testing.T) {
	env := newClientsTestEnv(t)
	created := request(env.routes, http.MethodPost, env.listPath(), url.Values{
		"csrf": {env.csrf}, "display_name": {"Ada Lovelace"},
	}, env.cookies, nil)
	detail := request(env.routes, http.MethodGet, created.Header().Get("Location"), nil, env.cookies, nil)
	body := detail.Body.String()
	if detail.Code != http.StatusOK || !strings.Contains(body, `id="inline-display_name"`) ||
		!strings.Contains(body, `name="field" value="display_name"`) ||
		!strings.Contains(body, `name="field" value="notes"`) {
		t.Fatalf("client detail rendering or script boundary is incorrect: %s", body)
	}
}

func TestClientCreateRefusesBlankNameWithMessageAndRefusesViewer(t *testing.T) {
	env := newClientsTestEnv(t)
	blank := request(env.routes, http.MethodPost, env.listPath(), url.Values{
		"csrf": {env.csrf}, "display_name": {"   "},
	}, env.cookies, nil)
	if blank.Code != http.StatusUnprocessableEntity || !strings.Contains(blank.Body.String(), "The display name is required.") {
		t.Fatalf("blank create = %d: %s", blank.Code, blank.Body.String())
	}
	if !strings.Contains(blank.Body.String(), `id="client-new-page"`) ||
		!strings.Contains(blank.Body.String(), `action="`+env.listPath()+`/new"`) {
		t.Fatalf("blank create must return the form on the create page: %s", blank.Body.String())
	}
	badEmail := request(env.routes, http.MethodPost, env.listPath(), url.Values{
		"csrf": {env.csrf}, "display_name": {"Ada"}, "email": {"Ada <ada@example.com>"},
	}, env.cookies, nil)
	if badEmail.Code != http.StatusUnprocessableEntity || !strings.Contains(badEmail.Body.String(), "The email address is invalid.") {
		t.Fatalf("bad email create = %d: %s", badEmail.Code, badEmail.Body.String())
	}
	if !strings.Contains(badEmail.Body.String(), `data-dirty-on-load`) || !strings.Contains(badEmail.Body.String(), `value="Ada &lt;ada@example.com&gt;"`) {
		t.Fatalf("invalid draft was not returned as dirty: %s", badEmail.Body.String())
	}
	viewerWrite := request(env.routes, http.MethodPost, env.listPath(), url.Values{
		"csrf": {env.viewerCSRF}, "display_name": {"Blocked"},
	}, env.viewerCookies, nil)
	if viewerWrite.Code != http.StatusForbidden {
		t.Fatalf("viewer create = %d, want 403", viewerWrite.Code)
	}
}

func TestClientModalCreateRetainsDraftAndRedirects(t *testing.T) {
	env := newClientsTestEnv(t)
	page := request(env.routes, http.MethodGet, env.listPath(), nil, env.cookies, nil)
	if !strings.Contains(page.Body.String(), `data-client-dialog`) || !strings.Contains(page.Body.String(), `data-client-create`) {
		t.Fatal("clients page lacks the create dialog or its link")
	}
	viewer := request(env.routes, http.MethodGet, env.listPath(), nil, env.viewerCookies, nil)
	if strings.Contains(viewer.Body.String(), `data-client-dialog`) || strings.Contains(viewer.Body.String(), `data-client-create`) {
		t.Fatal("viewer can access client creation")
	}
	headers := map[string]string{"HX-Request": "true"}
	invalid := request(env.routes, http.MethodPost, env.listPath()+"/new", url.Values{
		"csrf": {env.csrf}, "client_modal": {"1"}, "display_name": {"Ada"},
		"email": {"Ada <ada@example.com>"}, "phone": {"123"}, "notes": {"Remember this"},
	}, env.cookies, headers)
	body := invalid.Body.String()
	if invalid.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "The email address is invalid.") ||
		!strings.Contains(body, `value="Ada &lt;ada@example.com&gt;"`) || !strings.Contains(body, `value="123"`) ||
		!strings.Contains(body, "Remember this") || strings.Contains(body, `id="client-new-page"`) {
		t.Fatalf("modal validation lost draft or error: %d %s", invalid.Code, body)
	}
	created := request(env.routes, http.MethodPost, env.listPath()+"/new", url.Values{
		"csrf": {env.csrf}, "client_modal": {"1"}, "display_name": {"Ada"},
	}, env.cookies, headers)
	location := created.Header().Get("X-Client-Location")
	if created.Code != http.StatusNoContent || !strings.HasPrefix(location, env.listPath()+"/") {
		t.Fatalf("modal create = %d, location %q", created.Code, location)
	}
	detail := request(env.routes, http.MethodGet, location, nil, env.cookies, nil)
	if detail.Code != http.StatusOK || !strings.Contains(detail.Body.String(), "Ada") {
		t.Fatalf("created client detail = %d", detail.Code)
	}
}

func TestClientDetailRefusesMalformedAndIntegerIDs(t *testing.T) {
	env := newClientsTestEnv(t)
	for _, probe := range []string{"1", "0", "not-a-short-id", env.workspaceID.String()} {
		response := request(env.routes, http.MethodGet, env.listPath()+"/"+probe, nil, env.cookies, nil)
		if response.Code != http.StatusNotFound {
			t.Fatalf("probe %q = %d, want 404", probe, response.Code)
		}
	}
}

func TestClientUpdateChecksVersionAndShowsMessage(t *testing.T) {
	env := newClientsTestEnv(t)
	created := request(env.routes, http.MethodPost, env.listPath(), url.Values{
		"csrf": {env.csrf}, "display_name": {"Before"},
	}, env.cookies, nil)
	detailPath := created.Header().Get("Location")
	saved := request(env.routes, http.MethodPost, detailPath, url.Values{
		"csrf": {env.csrf}, "version": {"1"}, "display_name": {"After"}, "phone": {"555"},
	}, env.cookies, nil)
	if saved.Code != http.StatusSeeOther {
		t.Fatalf("update = %d: %s", saved.Code, saved.Body.String())
	}
	stale := request(env.routes, http.MethodPost, detailPath, url.Values{
		"csrf": {env.csrf}, "version": {"1"}, "display_name": {"Stale"},
	}, env.cookies, nil)
	if stale.Code != http.StatusPreconditionFailed || !strings.Contains(stale.Body.String(), "This client changed.") {
		t.Fatalf("stale update = %d: %s", stale.Code, stale.Body.String())
	}
	viewerEdit := request(env.routes, http.MethodPost, detailPath, url.Values{
		"csrf": {env.viewerCSRF}, "version": {"2"}, "display_name": {"Viewer"},
	}, env.viewerCookies, nil)
	if viewerEdit.Code != http.StatusForbidden {
		t.Fatalf("viewer update = %d, want 403", viewerEdit.Code)
	}
}

func TestClientLabelsFollowWorkspaceLocale(t *testing.T) {
	env := newClientsTestEnv(t)
	if err := env.auth.UpdateWorkspaceLocale(context.Background(), mustOwnerPrincipal(t, env), "es", identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	response := request(env.routes, http.MethodGet, env.listPath()+"?all=1", nil, env.cookies, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "<title>Clientes ·") {
		t.Fatalf("Spanish list = %d, want Spanish title: %s", response.Code, response.Body.String())
	}
	form := request(env.routes, http.MethodGet, env.listPath()+"/new", nil, env.cookies, nil)
	if form.Code != http.StatusOK || !strings.Contains(form.Body.String(), "Nombre para mostrar") ||
		!strings.Contains(form.Body.String(), "<title>Clientes ·") {
		t.Fatalf("Spanish create page = %d, want Spanish labels: %s", form.Code, form.Body.String())
	}
}

func mustOwnerPrincipal(t *testing.T, env clientsTestEnv) identity.Principal {
	t.Helper()
	principal, err := env.auth.Authorize(context.Background(), env.ownerID, env.workspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	return principal
}

// The list filters and sorts from an ordinary GET form, for every role that
// can read. An invalid choice gets a message, not a server error.
func TestClientsListFilterAndSortFromTheForm(t *testing.T) {
	env := newClientsTestEnv(t)
	for _, name := range []string{"Ada", "Bea", "Cy"} {
		created := request(env.routes, http.MethodPost, env.listPath(), url.Values{
			"csrf": {env.csrf}, "display_name": {name},
		}, env.cookies, nil)
		if created.Code != http.StatusSeeOther {
			t.Fatalf("create %s = %d", name, created.Code)
		}
	}
	list := func(t *testing.T, query string) (int, string) {
		t.Helper()
		response := request(env.routes, http.MethodGet, env.listPath()+withAll(query), nil, env.viewerCookies, nil)
		return response.Code, response.Body.String()
	}
	code, body := list(t, "?sort=displayName&order=desc")
	if code != http.StatusOK || strings.Index(body, ">Cy<") < 0 ||
		strings.Index(body, ">Cy<") >= strings.Index(body, ">Bea<") ||
		strings.Index(body, ">Bea<") >= strings.Index(body, ">Ada<") ||
		!strings.Contains(body, `aria-label="Filter"`) {
		t.Fatalf("sorted list = %d: %s", code, body)
	}
	code, body = list(t, "?filter_field=displayName&filter_op=contains&filter_value=A")
	if code != http.StatusOK || !strings.Contains(body, ">Ada<") || !strings.Contains(body, ">Bea<") ||
		strings.Contains(body, ">Cy<") || !strings.Contains(body, `aria-label="Filter"`) {
		t.Fatalf("filtered list = %d: %s", code, body)
	}
	// Archive status is omitted until the workspace has archived clients.
	if !strings.Contains(body, `class="client-field-choices"`) || strings.Contains(body, `filter_field=archiveStatus`) {
		t.Fatalf("list must hide the archive filter when no clients are archived: %s", body)
	}
	code, body = list(t, "?filter_field=displayName&filter_op=before&filter_value=x")
	if code != http.StatusBadRequest || !strings.Contains(body, "Choose a valid sort or filter.") {
		t.Fatalf("invalid filter = %d: %s", code, body)
	}
	// A page that is not a number shows the first page, so an old bookmark still opens.
	code, body = list(t, "?page=not-a-number")
	if code != http.StatusOK {
		t.Fatalf("invalid page = %d: %s", code, body)
	}

	// A choice field's form offers its options, and filtering by one works.
	service := clients.NewService(env.db, config.SQLite, env.auth, 50)
	owner := mustOwnerPrincipal(t, env)
	tier, err := service.DefineField(context.Background(), owner, env.workspaceID,
		clients.FieldInput{Label: "Tier", Type: clients.FieldTypeSingleChoice}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	gold, err := service.AddOption(context.Background(), owner, env.workspaceID, tier.ID, "Gold", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	code, body = list(t, "?filter_field="+tier.ID.String()+"&filter_op=equals")
	if code != http.StatusOK || !strings.Contains(body, `value="`+gold.ID.String()+`"`) ||
		!strings.Contains(body, "Gold") || !strings.Contains(body, `<details class="dropdown list-menu" open>`) {
		t.Fatalf("choice form = %d: %s", code, body)
	}
}

func TestClientsListUsesResponsiveTableAndSavedColumns(t *testing.T) {
	env := newClientsTestEnv(t)
	created := request(env.routes, http.MethodPost, env.listPath(), url.Values{
		"csrf": {env.csrf}, "display_name": {"Ada Lovelace"}, "email": {"ada@example.com"},
	}, env.cookies, nil)
	if created.Code != http.StatusSeeOther {
		t.Fatalf("create client = %d", created.Code)
	}
	response := request(env.routes, http.MethodGet, env.listPath()+"?all=1", nil, env.viewerCookies, nil)
	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, `class="list-view-table"`) ||
		!strings.Contains(body, `class="list-view-cards"`) ||
		!strings.Contains(body, `aria-label="Columns"`) ||
		!strings.Contains(body, `name="visible" value="1"`) {
		t.Fatalf("Clients list should render the responsive table and default column controls: %d %s", response.Code, body)
	}
	service := clients.NewService(env.db, config.SQLite, env.auth, 50)
	owner := mustOwnerPrincipal(t, env)
	field, err := service.DefineField(context.Background(), owner, env.workspaceID,
		clients.FieldInput{Label: "Account tier", Type: clients.FieldTypeText}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	clientID, err := clients.ParseClientID(strings.TrimPrefix(created.Header().Get("Location"), env.listPath()+"/"))
	if err != nil {
		t.Fatal(err)
	}
	client, err := service.Get(context.Background(), owner, env.workspaceID, clientID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SetValue(context.Background(), owner, env.workspaceID, clientID, client.Version, field.ID, "A-17", identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	showCustom := request(env.routes, http.MethodPost, env.listPath()+"/preferences/columns/"+field.ID.String(), url.Values{
		"csrf": {env.viewerCSRF}, "visible": {"true"},
	}, env.viewerCookies, nil)
	if showCustom.Code != http.StatusSeeOther {
		t.Fatalf("show custom column = %d %s", showCustom.Code, showCustom.Body.String())
	}
	response = request(env.routes, http.MethodGet, env.listPath()+"?all=1", nil, env.viewerCookies, nil)
	if !strings.Contains(response.Body.String(), `data-column="`+field.ID.String()+`">A-17`) {
		t.Fatalf("visible custom field value missing from table: %s", response.Body.String())
	}
	hideName := request(env.routes, http.MethodPost, env.listPath()+"/preferences/columns/displayName", url.Values{
		"csrf": {env.viewerCSRF}, "visible": {"false"},
	}, env.viewerCookies, nil)
	if hideName.Code != http.StatusSeeOther {
		t.Fatalf("hide default column = %d %s", hideName.Code, hideName.Body.String())
	}
	response = request(env.routes, http.MethodGet, env.listPath()+"?all=1", nil, env.viewerCookies, nil)
	if response.Code != http.StatusOK || strings.Contains(response.Body.String(), `data-column="displayName"`) ||
		!strings.Contains(response.Body.String(), `class="list-row-link"`) ||
		strings.Contains(response.Body.String(), `>Ada Lovelace<`) {
		t.Fatalf("hidden column remains visible: %d %s", response.Code, response.Body.String())
	}
	ownerList := request(env.routes, http.MethodGet, env.listPath()+"?all=1", nil, env.cookies, nil)
	if !strings.Contains(ownerList.Body.String(), `data-column="displayName"`) {
		t.Fatalf("viewer column choice leaked to workspace owner: %s", ownerList.Body.String())
	}
	reset := request(env.routes, http.MethodPost, env.listPath()+"/preferences/columns/reset", url.Values{
		"csrf": {env.viewerCSRF},
	}, env.viewerCookies, nil)
	if reset.Code != http.StatusSeeOther {
		t.Fatalf("reset columns = %d %s", reset.Code, reset.Body.String())
	}
	response = request(env.routes, http.MethodGet, env.listPath()+"?all=1", nil, env.viewerCookies, nil)
	if !strings.Contains(response.Body.String(), `data-column="displayName"`) {
		t.Fatalf("reset did not restore the default columns: %s", response.Body.String())
	}
}

func TestClientsListCombinesFiltersAndPreservesPageQuery(t *testing.T) {
	env := newClientsTestEnv(t)
	for _, name := range []string{"Ada", "Bea", "Cara"} {
		created := request(env.routes, http.MethodPost, env.listPath(), url.Values{
			"csrf": {env.csrf}, "display_name": {name},
		}, env.cookies, nil)
		if created.Code != http.StatusSeeOther {
			t.Fatalf("create %s = %d", name, created.Code)
		}
	}
	response := request(env.routes, http.MethodGet,
		env.listPath()+"?all=1&filter=phone:is_empty:&filter=displayName:contains:a&sort=displayName&order=asc&limit=1",
		nil, env.viewerCookies, nil)
	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, `>Ada<`) ||

		!strings.Contains(body, `filter=phone%3Ais_empty%3A`) {
		t.Fatalf("combined filtered page = %d: %s", response.Code, body)
	}
	cursorAt := strings.Index(body, "page=2")
	if cursorAt < 0 {
		t.Fatalf("filtered page lacks a link to page 2: %s", body)
	}
	hrefStart := strings.LastIndex(body[:cursorAt], `href="`)
	hrefEnd := strings.Index(body[cursorAt:], `"`)
	if hrefStart < 0 || hrefEnd < 0 {
		t.Fatalf("filtered page lacks a next-page link: %s", body)
	}
	link := body[hrefStart+len(`href="`) : cursorAt+hrefEnd]
	if !strings.Contains(link, "page=2") || !strings.Contains(link, "filter=") ||
		!strings.Contains(link, "sort=displayName") || !strings.Contains(link, "limit=1") {
		t.Fatalf("next link lost query state: %s", link)
	}
	// A field can carry more than one condition, so a repeated field is a valid query.
	if response := request(env.routes, http.MethodGet,
		env.listPath()+"?all=1&filter=displayName:contains:a&filter=displayName:contains:b", nil, env.viewerCookies, nil); response.Code != http.StatusOK {
		t.Fatalf("repeated filter field = %d, want 200", response.Code)
	}
}

// TestClientsListSameFieldConditionsAndConnectors checks two conditions on one field under both
// modes, the connector text between chips, removal links, and the 20-filter limit.
func TestClientsListSameFieldConditionsAndConnectors(t *testing.T) {
	env := newClientsTestEnv(t)
	for _, name := range []string{"Ada", "Bea", "Cy"} {
		created := request(env.routes, http.MethodPost, env.listPath(), url.Values{
			"csrf": {env.csrf}, "display_name": {name},
		}, env.cookies, nil)
		if created.Code != http.StatusSeeOther {
			t.Fatalf("create %s = %d", name, created.Code)
		}
	}
	list := func(t *testing.T, query string) (int, string) {
		t.Helper()
		response := request(env.routes, http.MethodGet, env.listPath()+withAll(query), nil, env.viewerCookies, nil)
		return response.Code, response.Body.String()
	}
	// Names containing "a" and "d": only Ada. Containing "a" or "d": Ada and Bea.
	code, body := list(t, "?filter=displayName:contains:a&filter=displayName:contains:d&match=all")
	if code != http.StatusOK || !strings.Contains(body, ">Ada<") || strings.Contains(body, ">Bea<") {
		t.Fatalf("same-field all = %d, want only Ada: %s", code, body)
	}
	code, body = list(t, "?filter=displayName:contains:a&filter=displayName:contains:d&match=any")
	if code != http.StatusOK || !strings.Contains(body, ">Ada<") || !strings.Contains(body, ">Bea<") || strings.Contains(body, ">Cy<") {
		t.Fatalf("same-field any = %d, want Ada and Bea: %s", code, body)
	}
	if !strings.Contains(body, `class="list-filter-connector"`) || !strings.Contains(body, "or") {
		t.Fatalf("any mode lacks the or connector: %s", body)
	}
	// Each remove link must remove only its own condition and preserve the other.
	chips := strings.Split(body, `<li class="list-filter-chip">`)
	if len(chips) != 3 {
		t.Fatalf("want two filter chips: %s", body)
	}
	for i, want := range []struct {
		removed, remaining string
		bea                bool
	}{{"a", "d", false}, {"d", "a", true}} {
		chip := strings.SplitN(chips[i+1], `</li>`, 2)[0]
		if !strings.Contains(chip, "<strong>"+want.removed+"</strong>") {
			t.Fatalf("chip does not show condition %q: %s", want.removed, chip)
		}
		const prefix = `class="list-filter-chip-remove" href="`
		start := strings.Index(chip, prefix)
		if start < 0 {
			t.Fatalf("chip lacks remove link: %s", chip)
		}
		href := strings.SplitN(chip[start+len(prefix):], `"`, 2)[0]
		response := request(env.routes, http.MethodGet, html.UnescapeString(href), nil, env.viewerCookies, nil)
		removedBody := response.Body.String()
		removedResults := strings.SplitN(removedBody, `id="list-results"`, 2)
		if response.Code != http.StatusOK || len(removedResults) != 2 ||
			!strings.Contains(removedBody, "<strong>"+want.remaining+"</strong>") ||
			strings.Contains(removedBody, "<strong>"+want.removed+"</strong>") ||
			!strings.Contains(removedResults[1], ">Ada<") ||
			strings.Contains(removedResults[1], ">Bea<") != want.bea ||
			strings.Contains(removedResults[1], ">Cy<") {
			t.Fatalf("removing %q did not preserve %q and its matching rows: %d %s", want.removed, want.remaining, response.Code, removedBody)
		}
	}
	// Twenty conditions reach the limit: the add menu shows the notice and no field list.
	var query strings.Builder
	query.WriteString("?")
	for i := 0; i < 20; i++ {
		query.WriteString("filter=displayName:contains:x" + strconv.Itoa(i) + "&")
	}
	code, body = list(t, query.String())
	if code != http.StatusOK || !strings.Contains(body, "up to 20 filters") || strings.Contains(body, `class="client-field-choices"`) {
		t.Fatalf("limit notice missing at 20 filters = %d: %s", code, body)
	}
}

// TestClientEditRefusalKeepsTheTypedValues re-renders the edit form with what
// the user typed, so a refused save does not discard it.
func TestClientEditRefusalKeepsTheTypedValues(t *testing.T) {
	env := newClientsTestEnv(t)
	created := request(env.routes, http.MethodPost, env.listPath(), url.Values{
		"csrf": {env.csrf}, "display_name": {"Before"},
	}, env.cookies, nil)
	detailPath := created.Header().Get("Location")
	refused := request(env.routes, http.MethodPost, detailPath, url.Values{
		"csrf": {env.csrf}, "version": {"1"}, "display_name": {"   "}, "phone": {"555-0100"},
	}, env.cookies, nil)
	if refused.Code != http.StatusUnprocessableEntity || !strings.Contains(refused.Body.String(), "The display name is required.") {
		t.Fatalf("blank edit = %d: %s", refused.Code, refused.Body.String())
	}
	if !strings.Contains(refused.Body.String(), `value="555-0100"`) {
		t.Fatalf("refused edit lost the typed phone: %s", refused.Body.String())
	}
}
