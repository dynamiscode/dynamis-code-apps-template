package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"

	"github.com/chromedp/cdproto/accessibility"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
)

// axeSource is the vendored axe-core 4.14.0 build (matches package-lock.json).
//
//go:embed axe.min.js
var axeSource string

const axeRunExpr = `new Promise((done) => {
	axe.run(document, { runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"] } })
		.then(done)
		.catch((error) => done({ error: error.message }));
})`

type axeRun struct {
	Error      string         `json:"error"`
	Violations []axeViolation `json:"violations"`
}

type axeViolation struct {
	ID     string    `json:"id"`
	Impact string    `json:"impact"`
	Help   string    `json:"help"`
	Nodes  []axeNode `json:"nodes"`
}

type axeNode struct {
	Target         json.RawMessage `json:"target"`
	FailureSummary string          `json:"failureSummary"`
}

const documentOverflowExpr = `document.documentElement.scrollWidth > document.documentElement.clientWidth`

type a11yRun struct {
	*browser
	base, email, password, locale string
}

// runAccessibility audits the live frontend backed by the private Go API.
func runAccessibility() error {
	base := os.Getenv("A11Y_BASE_URL")
	email := os.Getenv("A11Y_EMAIL")
	password := os.Getenv("A11Y_PASSWORD")
	locale := envDefault("A11Y_LOCALE", "en")
	if base == "" || email == "" || password == "" || (locale != "en" && locale != "es") {
		return fmt.Errorf("A11Y_BASE_URL, A11Y_EMAIL, A11Y_PASSWORD, and A11Y_LOCALE=en|es are required: %w", errUsage)
	}

	b, stop, err := newBrowser()
	if err != nil {
		return err
	}
	defer stop()

	run := &a11yRun{browser: b, base: base, email: email, password: password, locale: locale}
	if err := run.flow(); err != nil {
		return err
	}
	if b.failed {
		return errors.New("accessibility audit found critical or serious violations")
	}
	fmt.Println("accessibility: keyboard, 320px reflow, and accessibility tree passed")
	return nil
}

func (s *a11yRun) flow() error {
	if err := s.goTo(s.base + "/login"); err != nil {
		return err
	}
	if err := s.waitFor("#email"); err != nil {
		return err
	}
	if err := s.audit("login"); err != nil {
		return err
	}
	if err := s.expectMobileNoOverflow("login"); err != nil {
		return err
	}
	if err := s.requireAXNodes("login", [][2]string{{"textbox", "Email"}, {"button", "Sign in"}}); err != nil {
		return err
	}
	if err := s.do(chromedp.Focus("#email")); err != nil {
		return err
	}
	if err := s.press("\t"); err != nil {
		return err
	}
	if err := s.waitUntil(`document.activeElement?.id === "password"`); err != nil {
		return fmt.Errorf("login keyboard order: %w", err)
	}
	if err := s.press("\t"); err != nil {
		return err
	}
	// The password visibility toggle is a tab stop between field and submit.
	if err := s.waitUntil(`document.activeElement?.matches('button[aria-pressed]')`); err != nil {
		return fmt.Errorf("login password toggle keyboard order: %w", err)
	}
	if err := s.press("\t"); err != nil {
		return err
	}
	if err := s.waitUntil(`document.activeElement?.matches('form:has(#email) button[type="submit"]')`); err != nil {
		return fmt.Errorf("login submit keyboard order: %w", err)
	}
	if err := s.goTo(s.base + "/password-reset"); err != nil {
		return err
	}
	if err := s.waitFor("#password-reset-heading"); err != nil {
		return err
	}
	if err := s.audit("password reset"); err != nil {
		return err
	}
	if err := s.expectMobileNoOverflow("password reset"); err != nil {
		return err
	}
	if err := s.goTo(s.base + "/login"); err != nil {
		return err
	}
	if err := s.waitFor("#email"); err != nil {
		return err
	}
	if err := s.signIn(); err != nil {
		return err
	}
	location, err := s.location()
	if err != nil {
		return err
	}
	current, err := url.Parse(location)
	if err != nil {
		return err
	}
	workspacePath := current.Path
	if err := s.goTo(s.base + "/account/language"); err != nil {
		return err
	}
	if err := s.waitFor(`input[name="locale"][value="` + s.locale + `"]`); err != nil {
		return err
	}
	// The server renders this form before React attaches its submit handler.
	// SDK radio inputs carry no React onChange (the primitive binds its own
	// press handlers in the same commit), so the form handler is the signal.
	if err := s.waitUntil(`(() => {
		const form = document.querySelector('form:has(input[name="locale"])');
		const formKey = form && Object.keys(form).find((key) => key.startsWith("__reactProps$"));
		return Boolean(formKey && typeof form[formKey].onSubmit === "function");
	})()`); err != nil {
		return fmt.Errorf("language form did not hydrate: %w", err)
	}
	// SDK radios render a visible button[role=radio] plus a hidden native
	// carrier input (pointer-events:none, clipped 1px). Clicking the carrier
	// misses the label, so the group value never changes and the submit
	// silently posts the previous value. Click the button instead, and
	// require it checked before submitting.
	radioButton := `label:has(> input[name="locale"][value="` + s.locale + `"]) > button[role="radio"]`
	if err := s.click(radioButton); err != nil {
		return err
	}
	if err := s.waitUntil(`document.querySelector(` + jsString(radioButton) + `)?.getAttribute("aria-checked") === "true"`); err != nil {
		return fmt.Errorf("language option %q not checked: %w", s.locale, err)
	}
	if err := s.click(`form:has(input[name="locale"]) button[type="submit"]`); err != nil {
		return err
	}
	if err := s.waitUntil(`Boolean(document.querySelector('[role="status"], [role="alert"]'))`); err != nil {
		body, _ := eval[string](s.browser, "document.body.innerText")
		location, _ := s.location()
		return fmt.Errorf("language update did not complete at %s: %s: %w", location, body, err)
	}
	if alert, err := eval[string](s.browser, `document.querySelector('[role="alert"]')?.innerText ?? ""`); err != nil {
		return err
	} else if alert != "" {
		return fmt.Errorf("language update failed: %s", alert)
	}
	if err := s.goTo(s.base + workspacePath); err != nil {
		return err
	}
	if err := s.waitUntil(`document.documentElement.lang === ` + jsString(s.locale)); err != nil {
		return fmt.Errorf("locale not applied: %w", err)
	}
	for _, page := range []struct{ path, name, marker string }{
		{workspacePath, "workspace", "#home-due-actions"},
		{workspacePath + "/clients", "clients", `a[href$="/clients/new"]`},
		{workspacePath + "/clients/new", "new client", "#client-display-name"},
		{workspacePath + "/files", "files", "#files-list-heading"},
		{workspacePath + "/settings/members", "members", "#member-search"},
		{workspacePath + "/settings/invitations", "invitations", "#invite-email"},
		{workspacePath + "/settings/tokens", "tokens", "#token-name"},
		{workspacePath + "/settings/general", "general settings", "#workspace-locale"},
		{"/notifications", "notifications", "h1"},
		{"/account", "account", "h1"},
		{"/account/language", "language", `input[name="locale"]`},
		{"/account/sessions", "sessions", "h1"},
		{"/account/security", "security", "h1"},
	} {
		if err := s.goTo(s.base + page.path); err != nil {
			return err
		}
		if err := s.waitFor(page.marker); err != nil {
			return fmt.Errorf("%s unavailable or unauthorized: %w", page.name, err)
		}
		if err := s.waitUntil(`location.pathname === ` + jsString(page.path)); err != nil {
			return fmt.Errorf("%s redirected or unavailable: %w", page.name, err)
		}
		if err := s.audit(page.name + " (" + s.locale + ")"); err != nil {
			return err
		}
		if err := s.expectMobileNoOverflow(page.name); err != nil {
			return err
		}
	}
	if _, err := cdpCall(s.browser, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{
		Features: []*emulation.MediaFeature{{Name: "prefers-reduced-motion", Value: "reduce"}},
	}); err != nil {
		return err
	}
	if reduced, err := eval[bool](s.browser, `matchMedia("(prefers-reduced-motion: reduce)").matches`); err != nil {
		return err
	} else if !reduced {
		return errors.New("reduced-motion preference was not honored")
	}
	return nil
}

// signIn fills the login form on the current page and waits for the home page.
func (s *a11yRun) signIn() error {
	if err := s.typeText("#email", s.email); err != nil {
		return err
	}
	if err := s.typeText("#password", s.password); err != nil {
		return err
	}
	if err := s.click(`button[type="submit"]`); err != nil {
		return err
	}
	if err := s.waitUntilTimeout(`/^\/workspaces\/[^/]+$/.test(location.pathname)`, navigationTimeout); err != nil {
		return err
	}
	return nil
}

// audit runs axe with the WCAG 2 A/AA and 2.1/2.2 AA tags and records a
// failure when any critical or serious violation remains.
func (s *browser) audit(name string) error {
	if _, err := eval[any](s, axeSource); err != nil {
		return fmt.Errorf("%s: loading axe: %w", name, err)
	}
	results, err := eval[axeRun](s, axeRunExpr, chromedp.EvalAwaitPromise)
	if err != nil {
		return fmt.Errorf("%s: running axe: %w", name, err)
	}
	if results.Error != "" {
		return fmt.Errorf("%s: %s", name, results.Error)
	}
	var blocking []axeViolation
	for _, violation := range results.Violations {
		if violation.Impact == "critical" || violation.Impact == "serious" {
			blocking = append(blocking, violation)
		}
	}
	fmt.Printf("%s: %d violations, %d critical/serious\n", name, len(results.Violations), len(blocking))
	for _, violation := range blocking {
		fmt.Fprintf(os.Stderr, "%s: %s %s: %s\n", name, violation.Impact, violation.ID, violation.Help)
		targets := make([]json.RawMessage, 0, len(violation.Nodes))
		for _, node := range violation.Nodes {
			targets = append(targets, node.Target)
		}
		targetJSON, _ := json.Marshal(targets)
		fmt.Fprintf(os.Stderr, "%s: targets %s\n", name, targetJSON)
		for _, node := range violation.Nodes {
			fmt.Fprintf(os.Stderr, "%s %s\n", node.Target, node.FailureSummary)
		}
	}
	if len(blocking) > 0 {
		s.failed = true
	}
	return nil
}

// expectFocusRole checks that the focused element has the given ARIA role.
func (s *a11yRun) expectFocusRole(role, message string) error {
	if err := s.waitUntil(fmt.Sprintf(`document.activeElement?.getAttribute("role") === %s`, jsString(role))); err != nil {
		return fmt.Errorf("%s: %w", message, err)
	}
	return nil
}

// expectMobileNoOverflow checks the page at 320 CSS pixels, then restores desktop size.
func (s *a11yRun) expectMobileNoOverflow(name string) error {
	if err := s.setViewport(320, 800); err != nil {
		return err
	}
	overflow, err := eval[bool](s.browser, documentOverflowExpr)
	if err != nil {
		return err
	}
	if overflow {
		return fmt.Errorf("%s page has horizontal overflow at 320 CSS pixels", name)
	}
	return s.setViewport(1280, 900)
}

// requireAXNodes checks that the accessibility tree has each role with its name.
func (s *a11yRun) requireAXNodes(prefix string, pairs [][2]string) error {
	result, err := cdpCall(s.browser, accessibility.GetFullAXTree, accessibility.GetFullAXTreeParams{})
	if err != nil {
		return err
	}
	nodes := result.Nodes
	for _, pair := range pairs {
		if !hasAXNode(nodes, pair[0], pair[1]) {
			return fmt.Errorf("%s accessibility tree lacks %s named %s", prefix, pair[0], pair[1])
		}
	}
	return nil
}

func hasAXNode(nodes []*accessibility.Node, role, name string) bool {
	for _, node := range nodes {
		if axText(node.Role) == role && axText(node.Name) == name {
			return true
		}
	}
	return false
}

func axText(value *accessibility.Value) string {
	if value == nil {
		return ""
	}
	var text string
	if err := json.Unmarshal([]byte(value.Value), &text); err != nil {
		return ""
	}
	return text
}
