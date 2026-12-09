package web

import (
	"context"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
)

func (env clientsTestEnv) fieldsPath() string {
	return "/workspaces/" + env.workspaceID.String() + "/client-fields"
}

func TestClientFieldsDefineArchiveAndRestoreThroughForms(t *testing.T) {
	env := newClientsTestEnv(t)
	page := request(env.routes, http.MethodGet, env.fieldsPath(), nil, env.cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `name="label"`) ||
		!strings.Contains(page.Body.String(), `id="client-field-label"`) ||
		!strings.Contains(page.Body.String(), `class="input w-full"`) ||
		!strings.Contains(page.Body.String(), `class="detail-back" href="`+env.listPath()+`"`) ||
		!strings.Contains(page.Body.String(), `class="btn btn-primary" type="submit"`) {
		t.Fatalf("owner fields page rendering is incorrect (%d): %s", page.Code, page.Body.String())
	}
	if !strings.Contains(page.Body.String(), `<div class="text-center"><p>No custom fields yet.`) {
		t.Fatalf("empty state is not centered: %s", page.Body.String())
	}
	if !strings.Contains(page.Body.String(), `data-client-field-create hidden`) ||
		!strings.Contains(page.Body.String(), `data-client-field-dialog`) ||
		!strings.Contains(page.Body.String(), `<noscript><details`) {
		t.Fatalf("empty state should offer a create dialog and no-JavaScript form: %s", page.Body.String())
	}
	for _, marker := range []string{`data-entry-field`, `for="client-field-label"`, `for="client-field-type"`, `name="csrf"`, `data-trim=""`} {
		if !strings.Contains(page.Body.String(), marker) {
			t.Errorf("field creation form missing %s", marker)
		}
	}

	created := request(env.routes, http.MethodPost, env.fieldsPath(), url.Values{
		"csrf": {env.csrf}, "label": {"<b>Referral</b> source"}, "type": {"text"},
	}, env.cookies, nil)
	if created.Code != http.StatusSeeOther || created.Header().Get("Location") != env.fieldsPath() {
		t.Fatalf("define = %d location %q: %s", created.Code, created.Header().Get("Location"), created.Body.String())
	}
	list := request(env.routes, http.MethodGet, env.fieldsPath(), nil, env.cookies, nil)
	if !strings.Contains(list.Body.String(), "&lt;b&gt;Referral&lt;/b&gt; source") || strings.Contains(list.Body.String(), "<b>Referral") {
		t.Fatalf("label is not rendered exactly as typed: %s", list.Body.String())
	}
	if !strings.Contains(list.Body.String(), `<table class="table w-full">`) ||
		!strings.Contains(list.Body.String(), `scope="col">Name`) ||
		!strings.Contains(list.Body.String(), `scope="col">Type`) ||
		!strings.Contains(list.Body.String(), `aria-label="More actions: &lt;b&gt;Referral&lt;/b&gt; source"`) ||
		strings.Contains(list.Body.String(), `client-field-card`) {
		t.Fatalf("field list does not expose a table and row actions: %s", list.Body.String())
	}

	var fieldKey int64
	if err := env.db.QueryRow("SELECT id FROM client_fields").Scan(&fieldKey); err != nil {
		t.Fatal(err)
	}
	shortID := clients.FieldID(fieldKey).String()
	if !strings.Contains(list.Body.String(), env.fieldsPath()+"/"+shortID+"/archive") ||
		strings.Contains(list.Body.String(), env.fieldsPath()+"/"+shortID+"/delete") ||
		strings.Contains(list.Body.String(), `>Archived</span>`) {
		t.Fatalf("active field exposes incorrect actions or status: %s", list.Body.String())
	}
	viewer := request(env.routes, http.MethodGet, env.fieldsPath(), nil, env.viewerCookies, nil)
	if strings.Contains(viewer.Body.String(), env.fieldsPath()+"/"+shortID+"/archive") ||
		strings.Contains(viewer.Body.String(), `More actions:`) {
		t.Fatalf("viewer sees management actions: %s", viewer.Body.String())
	}
	archive := request(env.routes, http.MethodPost, env.fieldsPath()+"/"+shortID+"/archive", url.Values{"csrf": {env.csrf}}, env.cookies, nil)
	if archive.Code != http.StatusSeeOther {
		t.Fatalf("archive = %d: %s", archive.Code, archive.Body.String())
	}
	archived := request(env.routes, http.MethodGet, env.fieldsPath(), nil, env.cookies, nil)
	if !strings.Contains(archived.Body.String(), env.fieldsPath()+"/"+shortID+"/restore") ||
		!strings.Contains(archived.Body.String(), env.fieldsPath()+"/"+shortID+"/delete") ||
		!strings.Contains(archived.Body.String(), `>Archived</span>`) ||
		!strings.Contains(archived.Body.String(), `name="confirm_delete"`) ||
		strings.Contains(archived.Body.String(), env.fieldsPath()+"/"+shortID+"/archive") {
		t.Fatalf("archived field does not expose its status and permitted actions: %s", archived.Body.String())
	}
	restore := request(env.routes, http.MethodPost, env.fieldsPath()+"/"+shortID+"/restore", url.Values{"csrf": {env.csrf}}, env.cookies, nil)
	if restore.Code != http.StatusSeeOther {
		t.Fatalf("restore = %d: %s", restore.Code, restore.Body.String())
	}

	blank := request(env.routes, http.MethodPost, env.fieldsPath(), url.Values{
		"csrf": {env.csrf}, "label": {"   "}, "type": {"text"},
	}, env.cookies, nil)
	if blank.Code != http.StatusUnprocessableEntity {
		t.Fatalf("blank label = %d, want 422", blank.Code)
	}
	unknown := request(env.routes, http.MethodPost, env.fieldsPath()+"/"+clients.FieldID(999999).String()+"/archive", url.Values{"csrf": {env.csrf}}, env.cookies, nil)
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("unknown field archive = %d, want 404", unknown.Code)
	}
}

func TestClientFieldFormsRefuseViewersAndMembers(t *testing.T) {
	env := newClientsTestEnv(t)
	viewerPage := request(env.routes, http.MethodGet, env.fieldsPath(), nil, env.viewerCookies, nil)
	if viewerPage.Code != http.StatusOK || strings.Contains(viewerPage.Body.String(), `name="label"`) {
		t.Fatalf("viewer fields page = %d, want read-only: %s", viewerPage.Code, viewerPage.Body.String())
	}
	viewerPost := request(env.routes, http.MethodPost, env.fieldsPath(), url.Values{
		"csrf": {env.viewerCSRF}, "label": {"Blocked"}, "type": {"text"},
	}, env.viewerCookies, nil)
	if viewerPost.Code != http.StatusForbidden {
		t.Fatalf("viewer define = %d, want 403", viewerPost.Code)
	}

	memberCookies, memberCSRF := addWebMember(t, env, "web-member@example.com")
	memberPost := request(env.routes, http.MethodPost, env.fieldsPath(), url.Values{
		"csrf": {memberCSRF}, "label": {"Blocked"}, "type": {"text"},
	}, memberCookies, nil)
	if memberPost.Code != http.StatusForbidden {
		t.Fatalf("member define = %d, want 403", memberPost.Code)
	}
	after := request(env.routes, http.MethodGet, env.fieldsPath(), nil, env.cookies, nil)
	if after.Code != http.StatusOK || strings.Contains(after.Body.String(), "Blocked") {
		t.Fatalf("denied field creation changed the fields page: %d %s", after.Code, after.Body.String())
	}
}

// addWebMember signs in a Member of the test workspace and returns its cookies
// and CSRF token.
func addWebMember(t *testing.T, env clientsTestEnv, email string) ([]*http.Cookie, string) {
	t.Helper()
	ctx := context.Background()
	var userID identity.UserID
	if err := env.db.QueryRow("INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id",
		email, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	owner, err := env.auth.Authorize(ctx, env.ownerID, env.workspaceID, identity.MembersManage)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'client-editor', 1, 'Client editor', '[]', '[{"Permission":"workspace:read"},{"Permission":"resources:read"},{"Permission":"resources:write"},{"Permission":"members:read"},{"Permission":"clients:read"},{"Permission":"clients:create"},{"Permission":"clients:update"},{"Permission":"clients:archive"},{"Permission":"clients:restore"},{"Permission":"client_fields:read"}]') ON CONFLICT DO NOTHING`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	if err := env.auth.AddMember(ctx, owner, userID, identity.Member, identity.AuditContext{}, "client-editor"); err != nil {
		t.Fatal(err)
	}
	session, err := env.auth.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}, session.CSRFSecret
}

// TestClientFieldRefusalKeepsTheChosenType re-renders the define form with the
// type the owner picked, so a refused save does not reset it to Text.
func TestClientFieldRefusalKeepsTheChosenType(t *testing.T) {
	env := newClientsTestEnv(t)
	refused := request(env.routes, http.MethodPost, env.fieldsPath(), url.Values{
		"csrf": {env.csrf}, "label": {""}, "type": {"number"},
	}, env.cookies, nil)
	if refused.Code != http.StatusUnprocessableEntity {
		t.Fatalf("blank label = %d: %s", refused.Code, refused.Body.String())
	}
	if !strings.Contains(refused.Body.String(), `data-client-field-create-error`) ||
		!strings.Contains(refused.Body.String(), `<noscript><details open>`) {
		t.Fatalf("rejected create form is not accessible in dialog and no-JavaScript fallback: %s", refused.Body.String())
	}
	tokens := html.NewTokenizer(strings.NewReader(refused.Body.String()))
	inTypeSelect := false
	for {
		switch tokens.Next() {
		case html.ErrorToken:
			t.Fatalf("refused form lost the chosen type: %s", refused.Body.String())
		case html.StartTagToken:
			token := tokens.Token()
			if token.Data == "select" {
				for _, attr := range token.Attr {
					if attr.Key == "id" && attr.Val == "client-field-type" {
						inTypeSelect = true
					}
				}
			}
			if inTypeSelect && token.Data == "option" {
				value, selected := "", false
				for _, attr := range token.Attr {
					if attr.Key == "value" {
						value = attr.Val
					}
					if attr.Key == "selected" {
						selected = true
					}
				}
				if value == "number" && selected {
					return
				}
			}
		case html.EndTagToken:
			if tokens.Token().Data == "select" && inTypeSelect {
				t.Fatalf("refused form lost the chosen type: %s", refused.Body.String())
			}
		}
	}
}

func TestClientFieldSupportedTypesAndRejectedDrafts(t *testing.T) {
	env := newClientsTestEnv(t)
	for _, field := range []struct{ kind, label string }{
		{"text", "Text"}, {"number", "Number"}, {"date", "Date"},
		{"yes_no", "Yes/no"}, {"single_choice", "Single choice"},
	} {
		t.Run(field.kind, func(t *testing.T) {
			refused := request(env.routes, http.MethodPost, env.fieldsPath(), url.Values{
				"csrf": {env.csrf}, "label": {""}, "type": {field.kind},
			}, env.cookies, nil)
			if refused.Code != http.StatusUnprocessableEntity || !strings.Contains(refused.Body.String(), `<option value="`+field.kind+`" selected>`) {
				t.Fatalf("rejected %s draft = %d: %s", field.kind, refused.Code, refused.Body.String())
			}
			created := request(env.routes, http.MethodPost, env.fieldsPath(), url.Values{
				"csrf": {env.csrf}, "label": {"Field " + field.label}, "type": {field.kind},
			}, env.cookies, nil)
			if created.Code != http.StatusSeeOther {
				t.Fatalf("create %s = %d: %s", field.kind, created.Code, created.Body.String())
			}
			page := request(env.routes, http.MethodGet, env.fieldsPath(), nil, env.cookies, nil)
			if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), ">Field "+field.label+" </th><td>"+field.label+"</td>") {
				t.Fatalf("saved %s field missing from list: %s", field.kind, page.Body.String())
			}
		})
	}
	invalid := request(env.routes, http.MethodPost, env.fieldsPath(), url.Values{
		"csrf": {env.csrf}, "label": {"Unsupported field"}, "type": {"unsupported"},
	}, env.cookies, nil)
	if invalid.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unsupported field type = %d", invalid.Code)
	}
	page := request(env.routes, http.MethodGet, env.fieldsPath(), nil, env.cookies, nil)
	if strings.Contains(page.Body.String(), "Unsupported field") {
		t.Fatal("unsupported field type was saved")
	}
}

func TestClientFieldDeleteControlsRequireBothPermissions(t *testing.T) {
	env := newClientsTestEnv(t)
	created := request(env.routes, http.MethodPost, env.fieldsPath(), url.Values{
		"csrf": {env.csrf}, "label": {"Tier"}, "type": {"single_choice"},
	}, env.cookies, nil)
	if created.Code != http.StatusSeeOther {
		t.Fatalf("create field = %d", created.Code)
	}
	var fieldID clients.FieldID
	if err := env.db.QueryRow("SELECT id FROM client_fields WHERE label = 'Tier'").Scan(&fieldID); err != nil {
		t.Fatal(err)
	}
	fieldPath := env.fieldsPath() + "/" + fieldID.String()
	added := request(env.routes, http.MethodPost, fieldPath+"/options", url.Values{
		"csrf": {env.csrf}, "label": {"Gold"},
	}, env.cookies, nil)
	if added.Code != http.StatusSeeOther {
		t.Fatalf("add option = %d", added.Code)
	}
	var optionID clients.OptionID
	if err := env.db.QueryRow("SELECT id FROM client_field_options WHERE field_id = ?", fieldID).Scan(&optionID); err != nil {
		t.Fatal(err)
	}
	optionDelete := fieldPath + "/options/" + optionID.String() + "/delete"
	archived := request(env.routes, http.MethodPost, fieldPath+"/archive", url.Values{"csrf": {env.csrf}}, env.cookies, nil)
	if archived.Code != http.StatusSeeOther {
		t.Fatalf("archive field = %d", archived.Code)
	}
	for _, tc := range []struct {
		name, grants string
		allowed      bool
	}{
		{"delete only", `[{"Permission":"workspace:read"},{"Permission":"client_fields:read"},{"Permission":"client_fields:delete"}]`, false},
		{"update only", `[{"Permission":"workspace:read"},{"Permission":"client_fields:read"},{"Permission":"clients:update"}]`, false},
		{"both", `[{"Permission":"workspace:read"},{"Permission":"client_fields:read"},{"Permission":"client_fields:delete"},{"Permission":"clients:update"}]`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := env.db.Exec(`UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'client-reader'`, tc.grants, env.workspaceID); err != nil {
				t.Fatal(err)
			}
			page := request(env.routes, http.MethodGet, env.fieldsPath(), nil, env.viewerCookies, nil)
			if page.Code != http.StatusOK {
				t.Fatalf("field list = %d", page.Code)
			}
			for _, path := range []string{fieldPath + "/delete", optionDelete} {
				if strings.Contains(page.Body.String(), `action="`+path+`"`) != tc.allowed {
					t.Fatalf("delete control %s, allowed %t: %s", path, tc.allowed, page.Body.String())
				}
				if !tc.allowed {
					refused := request(env.routes, http.MethodPost, path, url.Values{
						"csrf": {env.viewerCSRF}, "confirm_delete": {"yes"},
					}, env.viewerCookies, nil)
					if refused.Code != http.StatusForbidden {
						t.Fatalf("delete %s = %d", path, refused.Code)
					}
				}
			}
		})
	}
	deleted := request(env.routes, http.MethodPost, optionDelete, url.Values{"csrf": {env.viewerCSRF}}, env.viewerCookies, nil)
	if deleted.Code != http.StatusSeeOther {
		t.Fatalf("authorized option deletion = %d", deleted.Code)
	}
	deleted = request(env.routes, http.MethodPost, fieldPath+"/delete", url.Values{"csrf": {env.viewerCSRF}, "confirm_delete": {"yes"}}, env.viewerCookies, nil)
	if deleted.Code != http.StatusSeeOther {
		t.Fatalf("authorized field deletion = %d", deleted.Code)
	}
}

func TestClientFieldOptionRejectsWrongTypeAndArchivedField(t *testing.T) {
	env := newClientsTestEnv(t)
	for _, field := range []struct{ label, kind string }{{"Notes", "text"}, {"Tier", "single_choice"}} {
		created := request(env.routes, http.MethodPost, env.fieldsPath(), url.Values{
			"csrf": {env.csrf}, "label": {field.label}, "type": {field.kind},
		}, env.cookies, nil)
		if created.Code != http.StatusSeeOther {
			t.Fatalf("create %s = %d", field.label, created.Code)
		}
	}
	var textID, choiceID clients.FieldID
	if err := env.db.QueryRow("SELECT id FROM client_fields WHERE label = 'Notes'").Scan(&textID); err != nil {
		t.Fatal(err)
	}
	if err := env.db.QueryRow("SELECT id FROM client_fields WHERE label = 'Tier'").Scan(&choiceID); err != nil {
		t.Fatal(err)
	}
	textPath := env.fieldsPath() + "/" + textID.String() + "/options"
	refused := request(env.routes, http.MethodPost, textPath, url.Values{"csrf": {env.csrf}, "label": {"Gold"}}, env.cookies, nil)
	if refused.Code != http.StatusUnprocessableEntity {
		t.Fatalf("option on text field = %d", refused.Code)
	}
	choicePath := env.fieldsPath() + "/" + choiceID.String()
	archived := request(env.routes, http.MethodPost, choicePath+"/archive", url.Values{"csrf": {env.csrf}}, env.cookies, nil)
	if archived.Code != http.StatusSeeOther {
		t.Fatalf("archive field = %d", archived.Code)
	}
	page := request(env.routes, http.MethodGet, env.fieldsPath(), nil, env.cookies, nil)
	if strings.Contains(page.Body.String(), `action="`+choicePath+`/options"`) {
		t.Fatal("archived field offers adding options")
	}
	refused = request(env.routes, http.MethodPost, choicePath+"/options", url.Values{"csrf": {env.csrf}, "label": {"Gold"}}, env.cookies, nil)
	if refused.Code != http.StatusConflict {
		t.Fatalf("option on archived field = %d", refused.Code)
	}
	page = request(env.routes, http.MethodGet, env.fieldsPath(), nil, env.cookies, nil)
	if strings.Contains(page.Body.String(), ">Gold<") {
		t.Fatal("rejected option was saved")
	}
}

func TestClientFieldCreateOnlyPermissionDoesNotExposeFields(t *testing.T) {
	env := newClientsTestEnv(t)
	created := request(env.routes, http.MethodPost, env.fieldsPath(), url.Values{
		"csrf": {env.csrf}, "label": {"Private field"}, "type": {"text"},
	}, env.cookies, nil)
	if created.Code != http.StatusSeeOther {
		t.Fatalf("create private field = %d", created.Code)
	}
	if _, err := env.db.Exec(`UPDATE workspace_roles SET grants = '[{"Permission":"workspace:read"},{"Permission":"client_fields:create"}]' WHERE workspace_id = ? AND id = 'client-reader'`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	page := request(env.routes, http.MethodGet, env.fieldsPath(), nil, env.viewerCookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `name="label"`) || strings.Contains(page.Body.String(), "Private field") {
		t.Fatalf("create-only page = %d: %s", page.Code, page.Body.String())
	}
	created = request(env.routes, http.MethodPost, env.fieldsPath(), url.Values{
		"csrf": {env.viewerCSRF}, "label": {"New field"}, "type": {"date"},
	}, env.viewerCookies, nil)
	if created.Code != http.StatusSeeOther || created.Header().Get("Location") != env.listPath()+"/result" {
		t.Fatalf("create-only submission = %d, location %q", created.Code, created.Header().Get("Location"))
	}
	ownerPage := request(env.routes, http.MethodGet, env.fieldsPath(), nil, env.cookies, nil)
	if !strings.Contains(ownerPage.Body.String(), "New field") {
		t.Fatal("create-only submission did not save the field")
	}
	if _, err := env.db.Exec(`UPDATE workspace_roles SET grants = '[{"Permission":"workspace:read"}]' WHERE workspace_id = ? AND id = 'client-reader'`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	denied := request(env.routes, http.MethodGet, env.fieldsPath(), nil, env.viewerCookies, nil)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("page without field permissions = %d", denied.Code)
	}
}
