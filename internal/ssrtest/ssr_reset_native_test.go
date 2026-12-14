//go:build browser

package ssrtest

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	_ "modernc.org/sqlite"
)

func TestSSRPasswordResetNative(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	for _, app := range []string{"root", "generated"} {
		t.Run(app, func(t *testing.T) {
			origin, dbPath := startSSRSignInAppWithDB(t, app)
			db, err := sql.Open("sqlite", dbPath)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			for _, mode := range []string{"no-javascript", "before-hydration"} {
				t.Run(mode, func(t *testing.T) {
					token := "reset-fixture-" + mode
					sum := sha256.Sum256([]byte(token))
					now := time.Now().UTC()
					_, err := db.Exec(`INSERT INTO password_resets (id, user_id, token_hash, created_at, expires_at) SELECT ?, id, ?, ?, ? FROM users WHERE email = ?`, mode, fmt.Sprintf("%x", sum), now.Format(time.RFC3339Nano), now.Add(time.Hour).Format(time.RFC3339Nano), fixtureOwnerEmail)
					if err != nil {
						t.Fatal(err)
					}
					tab := fixture.newTab(t, 1280, 900, "")
					call(t, tab, network.Enable, network.EnableParams{})
					var mu sync.Mutex
					var requests []string
					_ = chromedp.Listen(tab, func(event any) {
						if request, ok := event.(*network.EventRequestWillBeSent); ok {
							mu.Lock()
							requests = append(requests, request.Request.URL)
							mu.Unlock()
						}
					})
					if mode == "no-javascript" {
						call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
					} else {
						call(t, tab, network.SetCacheDisabled, network.SetCacheDisabledParams{CacheDisabled: true})
						call(t, tab, network.SetBlockedURLs, network.SetBlockedURLsParams{URLPatterns: []*network.BlockPattern{
							{URLPattern: origin + "/@vite/*", Block: true}, {URLPattern: origin + "/@react-refresh", Block: true},
							{URLPattern: origin + "/src/*", Block: true}, {URLPattern: origin + "/node_modules/*", Block: true},
						}})
					}
					run(t, tab, chromedp.Navigate(origin+"/password-reset/"+token+"?state="))
					waitVisible(t, tab, "#password")
					if mode == "before-hydration" && eval[bool](t, tab, `Object.keys(document.querySelector('form')).some(key => key.startsWith('__reactProps'))`) {
						t.Fatal("reset form hydrated before submission")
					}
					// Focus-based entry, not MouseClickXY at a measured rect: vite-dev
					// applies the per-route stylesheet after first paint, so a rect
					// measured pre-CSS is stale by click time (login #email measured
					// at y=1615 in a 900px viewport; typed text lost its prefix and
					// sign-in never left /login). Focus+select by node is immune to
					// layout shift; KeyEvent (not SendKeys, which hangs with scripts
					// disabled) types; then verify the DOM value so dropped keys
					// fail here, not as a downstream mismatch.
					enter := func(selector, value string) {
						if !eval[bool](t, tab, fmt.Sprintf(`(() => { const el = document.querySelector(%s); el.focus(); el.select(); return document.activeElement === el })()`, jsString(selector))) {
							t.Fatalf("could not focus %s", selector)
						}
						run(t, tab, chromedp.KeyEvent(value))
						if got := eval[string](t, tab, fmt.Sprintf(`document.querySelector(%s)?.value ?? ''`, jsString(selector))); got != value {
							t.Fatalf("entry into %s did not hold entered value (got %d chars, want %d)", selector, len(got), len(value))
						}
					}
					enter("#password", "reset-password-fixture-123")
					enter("#password-confirmation", "reset-mismatch-fixture-456")
					click(t, tab, `form button[type="submit"]`)
					eventually(t, tab, `document.body.textContent.includes('The passwords do not match.')`, "reset mismatch did not show recovery")
					if mode == "before-hydration" && eval[bool](t, tab, `Object.keys(document.querySelector('form')).some(key => key.startsWith('__reactProps'))`) {
						t.Fatal("reset recovery form hydrated before submission")
					}
					enter("#password", "reset-password-fixture-123")
					enter("#password-confirmation", "reset-password-fixture-123")
					if !eval[bool](t, tab, fmt.Sprintf(`document.querySelector('#password').value === %s && document.querySelector('#password-confirmation').value === %s`, jsString("reset-password-fixture-123"), jsString("reset-password-fixture-123"))) {
						t.Fatal("reset fields did not contain the entered password")
					}
					if mode == "before-hydration" && eval[bool](t, tab, `Object.keys(document.querySelector('form')).some(key => key.startsWith('__reactProps'))`) {
						t.Fatal("reset recovery form hydrated during input")
					}
					click(t, tab, `form button[type="submit"]`)
					eventually(t, tab, `location.pathname === '/login'`, "valid reset did not return to sign-in")
					eventually(t, tab, `document.activeElement === document.querySelector('#email')`, "sign-in email did not receive autofocus")
					enter("#email", fixtureOwnerEmail)
					enter("#password", "reset-password-fixture-123")
					if !eval[bool](t, tab, fmt.Sprintf(`document.querySelector('#email').value === %s && document.querySelector('#password').value === %s`, jsString(fixtureOwnerEmail), jsString("reset-password-fixture-123"))) {
						t.Fatal("sign-in fields did not contain the entered credentials")
					}
					click(t, tab, `form button[type="submit"]`)
					eventually(t, tab, `location.pathname !== '/login'`, "new password did not sign in")
					mu.Lock()
					defer mu.Unlock()
					for _, address := range requests {
						decoded, _ := url.QueryUnescape(address)
						for _, secret := range []string{"reset-password-fixture-123", "reset-mismatch-fixture-456"} {
							if strings.Contains(address, secret) || strings.Contains(decoded, secret) {
								t.Error("password appeared in a request URL")
							}
						}
					}
				})
			}
		})
	}
}
