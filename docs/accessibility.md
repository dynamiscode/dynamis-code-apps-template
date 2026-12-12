# Accessibility

The target is WCAG 2.2 Level AA. Automated checks are evidence for the paths they exercise, not a full accessibility audit or a conformance certification.

## Automated checks

`make accessibility-smoke` starts a disposable Go backend and TanStack frontend, then runs `cmd/browsersmoke` in Chrome for English and Spanish. The runner scans its configured pages with axe, fails on critical or serious violations, and checks selected keyboard behavior, 320 CSS-pixel reflow, and named nodes in the accessibility tree. Read the runner output and `cmd/browsersmoke/accessibility.go` for the exact pages and assertions.

To run the runner against an already running instance, set `A11Y_BASE_URL`, `A11Y_EMAIL`, and `A11Y_PASSWORD`, then run `go run ./cmd/browsersmoke -mode accessibility`. Set `A11Y_LOCALE` to `en` or `es`, and set `CHROME_PATH` if Chrome is outside a standard location. The runner does not print the password.

`make browser-regression` covers selected server-rendered root and generated-app journeys, including no-JavaScript email-provider validation. `make webmcp-smoke` and `make starter-webmcp-smoke` check the optional browser-agent controls. A passing automated gate does not establish accessibility for untested routes, roles, or states.

## Manual checklist

For the changed journey, use a real browser and record the revision, viewport, locale, role, actions, and result. Check:

- Keyboard navigation, visible focus, control names, and focus after an action or error.
- Programmatic form labels, associated field errors, and accessible status or alert messages.
- Reflow at narrow widths and 200% zoom, including any scrollable region.
- Light and dark contrast, usable target sizes, and reduced-motion behavior.
- Relevant empty, denied, loading, failure, and recovery states.
- Screen-reader behavior for the affected interaction when available.

Use ordinary accessible controls for WebMCP preparation. Preparation must not submit a mutation; the user completes the visible action. See the [WebMCP contract](web.md#webmcp-progressive-enhancement) and [UX review](ux-review.md).

## Historical evidence

Earlier accessibility and screenshot results for the retired Go-rendered UI, including Items and its HTMX interactions, do not establish coverage of the TanStack frontend. Historical measurement records remain under `docs`; use current browser evidence for the changed journey.
