package web

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// Ported from scripts/playwright/clients-list.spec.mjs (javaScriptEnabled:false block).

func TestNoJavaScriptClientsCreateEditArchiveAndValidation(t *testing.T) {
	env := newClientsTestEnv(t)
	listPath := env.listPath()
	createPage := request(env.routes, http.MethodGet, listPath+"/new", nil, env.cookies, nil)
	for _, want := range []string{`data-entry-field`, `for="client-display-name"`, `id="client-display-name"`, `for="client-email"`, `id="client-email"`, `for="client-phone"`, `id="client-phone"`, `for="client-notes"`, `id="client-notes"`} {
		if createPage.Code != http.StatusOK || !strings.Contains(createPage.Body.String(), want) {
			t.Fatalf("create page missing %q: %d", want, createPage.Code)
		}
	}
	if !strings.Contains(createPage.Body.String(), `<details data-client-advanced>`) || !strings.Contains(createPage.Body.String(), `<summary>Advanced</summary>`) || !strings.Contains(createPage.Body.String(), `data-unsaved-warning`) {
		t.Fatalf("create page must show optional fields in a closed Advanced section and protect changes: %s", createPage.Body.String())
	}
	rejected := request(env.routes, http.MethodPost, listPath+"/new", url.Values{
		"csrf": {env.csrf}, "display_name": {"Ada"}, "email": {"invalid"}, "phone": {"123"}, "notes": {"Draft notes"},
	}, env.cookies, nil)
	if rejected.Code != http.StatusUnprocessableEntity || !strings.Contains(rejected.Body.String(), `<details data-client-advanced open>`) ||
		!strings.Contains(rejected.Body.String(), `value="invalid"`) || !strings.Contains(rejected.Body.String(), `Draft notes`) {
		t.Fatalf("rejected create must reopen Advanced with draft: %d %s", rejected.Code, rejected.Body.String())
	}

	blank := request(env.routes, http.MethodPost, listPath, url.Values{"csrf": {env.csrf}, "display_name": {"   "}}, env.cookies, nil)
	if blank.Code != http.StatusUnprocessableEntity || !strings.Contains(blank.Body.String(), `role="alert"`) {
		t.Fatalf("blank client create = %d: %s", blank.Code, blank.Body.String())
	}
	created := request(env.routes, http.MethodPost, listPath, url.Values{"csrf": {env.csrf}, "display_name": {"Native client"}}, env.cookies, nil)
	detailPath := created.Header().Get("Location")
	if created.Code != http.StatusSeeOther || !regexp.MustCompile(`/clients/[^/?]+$`).MatchString(detailPath) {
		t.Fatalf("client create = %d, location %q", created.Code, detailPath)
	}
	saved := request(env.routes, http.MethodPost, detailPath, url.Values{"csrf": {env.csrf}, "version": {"1"}, "display_name": {"Native client updated"}}, env.cookies, nil)
	if saved.Code != http.StatusSeeOther {
		t.Fatalf("client save = %d: %s", saved.Code, saved.Body.String())
	}
	detail := request(env.routes, http.MethodGet, detailPath, nil, env.cookies, nil)
	if !strings.Contains(detail.Body.String(), "Native client updated") {
		t.Fatalf("client detail missing saved name: %s", detail.Body.String())
	}
	archived := request(env.routes, http.MethodPost, detailPath+"/archive", url.Values{"csrf": {env.csrf}, "confirm_archive": {"yes"}}, env.cookies, nil)
	if archived.Code != http.StatusSeeOther {
		t.Fatalf("client archive = %d: %s", archived.Code, archived.Body.String())
	}
	after := request(env.routes, http.MethodGet, detailPath, nil, env.cookies, nil)
	if !strings.Contains(after.Body.String(), "Restore") {
		t.Fatalf("archived client lacks Restore action: %s", after.Body.String())
	}
}

func TestClientEditPreservesRejectedDraftAndStoredValues(t *testing.T) {
	env := newClientsTestEnv(t)
	created := request(env.routes, http.MethodPost, env.listPath(), url.Values{
		"csrf": {env.csrf}, "display_name": {"Original"}, "email": {"original@example.com"}, "notes": {"Original notes"},
	}, env.cookies, nil)
	path := created.Header().Get("Location")
	updated := request(env.routes, http.MethodPost, path, url.Values{
		"csrf": {env.csrf}, "version": {"1"}, "display_name": {"Current"}, "email": {"current@example.com"}, "notes": {"Current notes"},
	}, env.cookies, nil)
	if updated.Code != http.StatusSeeOther {
		t.Fatalf("update = %d: %s", updated.Code, updated.Body.String())
	}
	conflict := request(env.routes, http.MethodPost, path, url.Values{
		"csrf": {env.csrf}, "version": {"1"}, "display_name": {"My draft"}, "email": {"draft@example.com"}, "notes": {"Draft notes"},
	}, env.cookies, nil)
	body := conflict.Body.String()
	if conflict.Code != http.StatusPreconditionFailed || !strings.Contains(body, "Current notes") ||
		!strings.Contains(body, `value="My draft"`) || !strings.Contains(body, `value="draft@example.com"`) ||
		!strings.Contains(body, "Draft notes") || !strings.Contains(body, `value="2"`) ||
		!strings.Contains(body, "data-detail-dialog") {
		t.Fatalf("conflict lost stored values or draft: %d %s", conflict.Code, body)
	}
	if !regexp.MustCompile(`(?s)<dialog open[^>]*>.*?<p data-client-current[^>]*>.*?Current value:.*?Current notes.*?</p>`).MatchString(body) {
		t.Fatalf("edit conflict must show current notes in the dialog: %s", body)
	}
	view := request(env.routes, http.MethodGet, path, nil, env.cookies, nil)
	if !strings.Contains(view.Body.String(), "Current notes") || strings.Contains(view.Body.String(), "Draft notes") {
		t.Fatalf("conflict changed stored client: %s", view.Body.String())
	}
}

func TestClientInlineFieldsRenderAndPreserveDrafts(t *testing.T) {
	env := newClientsTestEnv(t)
	created := request(env.routes, http.MethodPost, env.listPath(), url.Values{
		"csrf": {env.csrf}, "display_name": {"Original"}, "email": {"original@example.com"}, "phone": {"123"},
	}, env.cookies, nil)
	if created.Code != http.StatusSeeOther {
		t.Fatalf("create = %d: %s", created.Code, created.Body.String())
	}
	path := created.Header().Get("Location")
	page := request(env.routes, http.MethodGet, path, nil, env.cookies, nil).Body.String()
	for _, want := range []string{
		`<h1>Original</h1>`, `action="` + path + `/field"`, `name="field" value="display_name"`,
		`name="field" value="email"`, `name="field" value="phone"`, `name="field" value="notes"`, `type="email"`,
		`data-inline-cancel`, `name="version" value="1"`,
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("detail missing %q: %s", want, page)
		}
	}
	viewer := request(env.routes, http.MethodGet, path, nil, env.viewerCookies, nil).Body.String()
	if strings.Contains(viewer, `action="`+path+`/field"`) || !strings.Contains(viewer, "original@example.com") {
		t.Fatalf("viewer can edit or cannot see saved value: %s", viewer)
	}
	invalid := request(env.routes, http.MethodPost, path+"/field", url.Values{
		"csrf": {env.csrf}, "version": {"1"}, "field": {"display_name"}, "value": {"   "},
	}, env.cookies, nil)
	if invalid.Code != http.StatusUnprocessableEntity || !strings.Contains(invalid.Body.String(), `value="   "`) ||
		!strings.Contains(invalid.Body.String(), `data-inline-dirty-on-load`) ||
		!strings.Contains(invalid.Body.String(), `aria-describedby="inline-display_name-error"`) {
		t.Fatalf("invalid draft lost: %d %s", invalid.Code, invalid.Body.String())
	}
	saved := request(env.routes, http.MethodPost, path+"/field", url.Values{
		"csrf": {env.csrf}, "version": {"1"}, "field": {"phone"}, "value": {"456"},
	}, env.cookies, nil)
	if saved.Code != http.StatusSeeOther {
		t.Fatalf("save = %d: %s", saved.Code, saved.Body.String())
	}
	conflict := request(env.routes, http.MethodPost, path+"/field", url.Values{
		"csrf": {env.csrf}, "version": {"1"}, "field": {"email"}, "value": {"draft@example.com"},
	}, env.cookies, nil)
	body := conflict.Body.String()
	for _, want := range []string{`value="draft@example.com"`, `data-inline-explicit-retry`, `name="version" value="2"`, `Try again`, `data-inline-cancel`} {
		if conflict.Code != http.StatusConflict || !strings.Contains(body, want) {
			t.Fatalf("conflict missing %q: %d %s", want, conflict.Code, body)
		}
	}
}

func TestClientInlineConflictShowsCurrentValueBeforeRetry(t *testing.T) {
	env := newClientsTestEnv(t)
	created := request(env.routes, http.MethodPost, env.listPath(), url.Values{
		"csrf": {env.csrf}, "display_name": {"Client"}, "email": {"old@example.com"}, "notes": {"Old notes"},
	}, env.cookies, nil)
	path := created.Header().Get("Location")
	for _, tc := range []struct {
		field, current, draft, version, nextVersion string
	}{
		{"email", "current@example.com", "draft@example.com", "1", "2"},
		{"notes", "Current notes", "Draft notes", "3", "4"},
	} {
		saved := request(env.routes, http.MethodPost, path+"/field", url.Values{
			"csrf": {env.csrf}, "version": {tc.version}, "field": {tc.field}, "value": {tc.current},
		}, env.cookies, nil)
		if saved.Code != http.StatusSeeOther {
			t.Fatalf("save %s = %d: %s", tc.field, saved.Code, saved.Body.String())
		}
		conflict := request(env.routes, http.MethodPost, path+"/field", url.Values{
			"csrf": {env.csrf}, "version": {tc.version}, "field": {tc.field}, "value": {tc.draft},
		}, env.cookies, nil)
		body := conflict.Body.String()
		current := regexp.MustCompile(`(?s)<p data-client-current[^>]*>.*?Current value:.*?` + regexp.QuoteMeta(tc.current) + `.*?</p>`)
		if conflict.Code != http.StatusConflict || !current.MatchString(body) ||
			!strings.Contains(body, tc.draft) || !strings.Contains(body, `name="version" value="`+tc.nextVersion+`"`) {
			t.Fatalf("%s conflict must show current value and draft: %d %s", tc.field, conflict.Code, body)
		}
		view := request(env.routes, http.MethodGet, path, nil, env.cookies, nil)
		if !strings.Contains(view.Body.String(), tc.current) || strings.Contains(view.Body.String(), tc.draft) {
			t.Fatalf("%s conflict changed stored value: %s", tc.field, view.Body.String())
		}
		retry := request(env.routes, http.MethodPost, path+"/field", url.Values{
			"csrf": {env.csrf}, "version": {tc.nextVersion}, "field": {tc.field}, "value": {tc.draft},
		}, env.cookies, nil)
		if retry.Code != http.StatusSeeOther {
			t.Fatalf("retry %s = %d: %s", tc.field, retry.Code, retry.Body.String())
		}
		view = request(env.routes, http.MethodGet, path, nil, env.cookies, nil)
		if !strings.Contains(view.Body.String(), tc.draft) {
			t.Fatalf("%s retry did not save draft: %s", tc.field, view.Body.String())
		}
	}
}
