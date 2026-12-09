//go:build browser

package browsertest

import "testing"

func TestIntakeRotationCancelPreservesDraftAndRevocation(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	navigate(t, tab, workspace+"/intake")
	waitVisible(t, tab, "#intake-link")
	oldLink := eval[string](t, tab, `document.querySelector('#intake-link').value`)
	if oldLink == "" {
		t.Fatal("active intake link missing")
	}
	fill(t, tab, "#intake-consent", "Unsaved consent & draft")
	click(t, tab, `button[name=action][value=rotate]`)
	waitVisible(t, tab, "#intake-confirm-title")
	click(t, tab, `button[form=intake-cancel]`)
	eventually(t, tab, `document.querySelector('#intake-consent')?.value === 'Unsaved consent & draft'`, "cancel lost unsaved consent")
	if link := eval[string](t, tab, `document.querySelector('#intake-link')?.value`); link != oldLink {
		t.Fatal("cancel changed the intake link")
	}
	if status := eval[int](t, tab, `(async () => (await fetch(`+jsString(oldLink)+`)).status)()`, awaitPromise); status != 200 {
		t.Fatalf("cancelled link status = %d, want 200", status)
	}
	navigate(t, tab, workspace+"/intake")
	waitVisible(t, tab, "#intake-consent")
	if consent := eval[string](t, tab, `document.querySelector('#intake-consent').value`); consent != "I agree" {
		t.Fatalf("cancel saved the draft: %q", consent)
	}
	fill(t, tab, "#intake-consent", "Replacement consent")
	click(t, tab, `button[name=action][value=rotate]`)
	waitVisible(t, tab, "#intake-confirm-title")
	click(t, tab, `form:has(input[name=action][value=rotate]) button[type=submit]`)
	waitVisible(t, tab, "#intake-link")
	newLink := eval[string](t, tab, `document.querySelector('#intake-link').value`)
	if newLink == "" || newLink == oldLink {
		t.Fatal("confirmed rotation did not replace the link")
	}
	statuses := eval[[]int](t, tab, `(async () => { const url = `+jsString(oldLink)+`; return [(await fetch(url)).status, (await fetch(url, {method: 'POST', headers: {'Content-Type': 'application/x-www-form-urlencoded'}, body: 'name=Visitor&email=visitor%40example.invalid&consent=on'})).status]; })()`, awaitPromise)
	if len(statuses) != 2 || statuses[0] != 404 || statuses[1] != 404 {
		t.Fatalf("rotated link GET/POST statuses = %v, want [404 404]", statuses)
	}
	if status := eval[int](t, tab, `(async () => (await fetch(`+jsString(newLink)+`)).status)()`, awaitPromise); status != 200 {
		t.Fatalf("replacement link status = %d, want 200", status)
	}
	click(t, tab, `button[name=action][value=disable]`)
	waitVisible(t, tab, "#intake-confirm-title")
	click(t, tab, `form:has(input[name=action][value=disable]) button[type=submit]`)
	eventually(t, tab, `!document.querySelector('#intake-link') && !!document.querySelector('button[name=action][value=create]')`, "disable did not remove link")
	statuses = eval[[]int](t, tab, `(async () => { const url = `+jsString(newLink)+`; return [(await fetch(url)).status, (await fetch(url, {method: 'POST', headers: {'Content-Type': 'application/x-www-form-urlencoded'}, body: 'name=Visitor&email=visitor%40example.invalid&consent=on'})).status]; })()`, awaitPromise)
	if len(statuses) != 2 || statuses[0] != 404 || statuses[1] != 404 {
		t.Fatalf("disabled link GET/POST statuses = %v, want [404 404]", statuses)
	}
}
