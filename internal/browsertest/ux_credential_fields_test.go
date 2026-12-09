//go:build browser

package browsertest

import (
	"context"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
)

func TestUXCredentialScopeAndExpiryErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		noJS bool
	}{{"javascript", false}, {"no_javascript", true}} {
		t.Run(tc.name, func(t *testing.T) {
			tab, workspace := pendingTransactionBoundaryFixture(t)
			if tc.noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			navigate(t, tab, workspace+"/settings/tokens")
			fill(t, tab, "#token-name", "Scope validation draft")
			run(t, tab, chromedp.SetValue("#token-expiry", "2099-12-31"))
			click(t, tab, `form[action$="/settings/tokens"] button[value="create"]`)
			eventually(t, tab, `document.querySelector('[role="alert"]')?.textContent.includes('Select at least one scope')`, "missing scope was not rejected")
			if !eval[bool](t, tab, `document.querySelector('#token-name')?.value === 'Scope validation draft' && document.querySelector('#token-expiry')?.value === '2099-12-31' && !document.querySelector('input[name="scope"]:checked') && !document.querySelector('.success code') && ![...document.querySelectorAll('.settings-record strong')].some(e => e.textContent.trim() === 'Scope validation draft')`) {
				t.Error("missing scope did not preserve the draft or created a token")
			}
			if !eval[bool](t, tab, `(() => {
				const group = document.querySelector('fieldset:has(input[name="scope"])');
				return !!group?.querySelector('legend') && (group.getAttribute('aria-describedby') || '').split(/\s+/).some(id => {
					const error = document.getElementById(id);
					return error?.getClientRects().length > 0 && error.textContent.includes('Select at least one scope');
				});
			})()`) {
				t.Error("scope error is not associated with the scope group")
			}

			click(t, tab, `input[name="scope"][value="workspace:read"]`)
			run(t, tab, chromedp.SetValue("#token-expiry", "2000-01-01"))
			click(t, tab, `form[action$="/settings/tokens"] button[value="create"]`)
			waitCredentialState(t, tab, func(s credentialState) bool { return s.ExpiryError }, "past expiry was not rejected")
			if !eval[bool](t, tab, `document.querySelector('#token-name')?.value === 'Scope validation draft' && document.querySelector('input[name="scope"][value="workspace:read"]')?.checked && !document.querySelector('.success code') && ![...document.querySelectorAll('.settings-record strong')].some(e => e.textContent.trim() === 'Scope validation draft')`) {
				t.Error("past expiry did not preserve the draft or created a token")
			}
			if !eval[bool](t, tab, `(() => {
				const field = document.querySelector('#token-expiry');
				return field?.getAttribute('aria-invalid') === 'true' && (field.getAttribute('aria-describedby') || '').split(/\s+/).some(id => {
					const error = document.getElementById(id);
					return error?.getClientRects().length > 0 && error.textContent.trim().length > 0;
				});
			})()`) {
				t.Error("expiry error is not associated with the expiry field")
			}
			run(t, tab, chromedp.SetValue("#token-expiry", "2099-12-31"))
			click(t, tab, `form[action$="/settings/tokens"] button[value="create"]`)
			waitCredentialState(t, tab, func(s credentialState) bool { return s.SecretVisible && s.Record }, "corrected scope and expiry did not create a token")
		})
	}
}

type credentialState struct {
	Name          string `json:"name"`
	Expiry        string `json:"expiry"`
	ScopeChecked  bool   `json:"scopeChecked"`
	ScopeError    bool   `json:"scopeError"`
	ExpiryError   bool   `json:"expiryError"`
	SecretVisible bool   `json:"secretVisible"`
	Record        bool   `json:"record"`
}

func waitCredentialState(t *testing.T, tab context.Context, done func(credentialState) bool, message string) {
	t.Helper()
	deadline := time.Now().Add(actionWait)
	var state credentialState
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithDeadline(tab, deadline)
		value, err := chromedp.Run(ctx, chromedp.Evaluate[credentialState](`(() => ({
			name: document.querySelector('#token-name')?.value || '',
			expiry: document.querySelector('#token-expiry')?.value || '',
			scopeChecked: !!document.querySelector('input[name="scope"][value="workspace:read"]:checked'),
			scopeError: !!document.querySelector('[role="alert"]')?.textContent.includes('Select at least one scope'),
			expiryError: !!document.querySelector('[role="alert"]')?.textContent.includes('The token expiration is invalid.'),
			secretVisible: !!document.querySelector('.success code')?.textContent.trim(),
			record: [...document.querySelectorAll('.settings-record strong')].some(e => e.textContent.trim() === 'Scope validation draft')
		}))()`))
		cancel()
		if err == nil {
			state = value
			if done(state) {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("%s (name=%q expiry=%q scopeChecked=%t scopeError=%t expiryError=%t secretVisible=%t record=%t)", message, state.Name, state.Expiry, state.ScopeChecked, state.ScopeError, state.ExpiryError, state.SecretVisible, state.Record)
}
