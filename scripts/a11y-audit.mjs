// A11y audit (P21): run vendored axe-core over fixed routes in headless
// Chrome with Playwright. Complements (does not replace) cmd/browsersmoke -mode
// accessibility, which additionally drives keyboard/AX-tree/320px checks.
//
// Usage:
//   node scripts/a11y-audit.mjs [--strict] [--json <path>] [--checklist]
//   A11Y_BASE_URL=http://127.0.0.1:58190 A11Y_EMAIL=... A11Y_PASSWORD=... \
//     node scripts/a11y-audit.mjs
//
// Env: A11Y_BASE_URL (default http://127.0.0.1:58190), CHROME_PATH,
// A11Y_EMAIL/A11Y_PASSWORD (enable authed clients/settings routes).
// Without credentials only public /login is audited; authed routes are
// reported as SKIPPED, never silently faked.
// Axe source: vendored cmd/browsersmoke/axe.min.js (4.14.0, matches the Go
// smoke gate). If that file is missing, axe 4.14.0 is fetched from the
// jsDelivr CDN and injected — dev tooling only, never shipped to the app.
// Exit: 0 no critical/serious violations (any violation with --strict),
// 1 violations over the gate, 2 server/browser/config error.
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { launchBrowser, VIEWPORT, settle, fixedRoutes, signIn, assertServerUp } from "./browser-utils.mjs";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const vendoredAxe = path.join(repoRoot, "cmd/browsersmoke/axe.min.js");
const AXE_CDN = "https://cdn.jsdelivr.net/npm/axe-core@4.14.0/axe.min.js";
const AXE_RUN_EXPR = `new Promise((done) => {
  axe.run(document, { runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"] } })
    .then(done)
    .catch((error) => done({ error: error.message }));
})`;

const SR_CHECKLIST = `
Manual screen-reader walkthrough checklist (per template, P21):
- [ ] Landmarks: banner/navigation/main/contentinfo present once, in order
- [ ] Headings: one h1, no skipped levels, heading nav matches visual outline
- [ ] Tab order reaches every control; visible focus at all times; no traps
- [ ] Dialog: focus moves in on open, trapped while open, returns on close
- [ ] Form errors: described by text + aria-describedby, announced (role=alert/status)
- [ ] Async updates (toasts, tables): announced via live region, not color alone
- [ ] Icon-only buttons have accessible names (axe flags some; SR confirms meaning)
- [ ] Tables: th scope/caption or aria-labelledby; row/column headers announced
- [ ] Language: html lang matches content (en/es route), tested in both locales
- [ ] Zoom/reflow: 200% zoom and 320px width keep content usable, no 2D scroll
`;

async function loadAxeSource() {
  if (existsSync(vendoredAxe)) return { source: readFileSync(vendoredAxe, "utf8"), origin: vendoredAxe };
  const response = await fetch(AXE_CDN, { signal: AbortSignal.timeout(15000) });
  if (!response.ok) throw new Error(`vendored axe not found at ${vendoredAxe} and CDN fetch failed (HTTP ${response.status})`);
  return { source: await response.text(), origin: AXE_CDN };
}

async function auditRoute(page, baseUrl, route, axeSource) {
  await page.goto(`${baseUrl}${route.path}`);
  await settle(page);
  const hasAxe = await page.evaluate("typeof window.axe !== 'undefined'");
  if (!hasAxe) await page.addScriptTag({ content: axeSource });
  let timer;
  let result;
  try {
    result = await Promise.race([
      page.evaluate(AXE_RUN_EXPR),
      new Promise((_, reject) => { timer = setTimeout(() => reject(new Error(`axe timed out on ${route.path}`)), 60000); }),
    ]);
  } finally {
    clearTimeout(timer);
  }
  if (result?.error) throw new Error(`axe failed on ${route.path}: ${result.error}`);
  return result.violations || [];
}

function summarize(violations) {
  const counts = { critical: 0, serious: 0, moderate: 0, minor: 0 };
  for (const v of violations) counts[v.impact] = (counts[v.impact] || 0) + v.nodes.length;
  return counts;
}

async function main(argv) {
  if (argv.includes("--help")) {
    console.log("Usage: node scripts/a11y-audit.mjs [--strict] [--json <path>] [--checklist]\nRuns axe-core (wcag2a/aa, wcag21aa, wcag22aa) over /login plus /clients and /settings when A11Y_EMAIL/A11Y_PASSWORD are set. Exit: 0 clean at gate, 1 critical/serious found (any with --strict), 2 server/browser error.");
    return 0;
  }
  if (argv.includes("--checklist")) {
    console.log(SR_CHECKLIST);
    return 0;
  }
  const strict = argv.includes("--strict");
  const jsonIndex = argv.indexOf("--json");
  const jsonPath = jsonIndex >= 0 ? argv[jsonIndex + 1] : null;
  if (jsonIndex >= 0 && !jsonPath) {
    console.error("a11y-audit: --json requires a path");
    return 2;
  }
  const baseUrl = (process.env.A11Y_BASE_URL || "http://127.0.0.1:58190").replace(/\/$/, "");
  const email = process.env.A11Y_EMAIL || "";
  const password = process.env.A11Y_PASSWORD || "";

  await assertServerUp(baseUrl);
  const { source: axeSource, origin: axeOrigin } = await loadAxeSource();
  console.log(`a11y-audit: axe from ${axeOrigin}`);

  let browser;
  try {
    browser = await launchBrowser();
  } catch (error) {
    console.error(`a11y-audit: ${error.message}`);
    return 2;
  }

  const report = { baseUrl, routes: [] };
  let failed = false;
  try {
    const page = await browser.newPage({ viewport: VIEWPORT });
    const routes = fixedRoutes(null);
    if (email && password) {
      const workspacePath = await signIn(page, baseUrl, email, password);
      routes.push(...fixedRoutes(workspacePath).slice(1));
    } else {
      console.error("a11y-audit: A11Y_EMAIL/A11Y_PASSWORD unset; SKIPPED authed routes (clients, settings) — login only");
    }

    for (const route of routes) {
      const violations = await auditRoute(page, baseUrl, route, axeSource);
      const counts = summarize(violations);
      const overGate = counts.critical > 0 || counts.serious > 0 || (strict && violations.length > 0);
      if (overGate) failed = true;
      console.log(
        `${route.name} (${route.path}): ${violations.length} violation rules — critical ${counts.critical}, serious ${counts.serious}, moderate ${counts.moderate}, minor ${counts.minor} node(s) ${overGate ? "FAIL" : "ok"}`,
      );
      for (const v of violations) {
        console.log(`  [${v.impact}] ${v.id}: ${v.help} (${v.nodes.length} node(s), e.g. ${JSON.stringify(v.nodes[0]?.target ?? [])})`);
      }
      report.routes.push({ name: route.name, path: route.path, counts, violations });
    }
  } catch (error) {
    console.error(`a11y-audit: ${error.message}`);
    return 2;
  } finally {
    await browser.close();
  }

  if (jsonPath) writeFileSync(jsonPath, JSON.stringify(report, null, 2));
  console.log("a11y-audit: manual SR walkthrough still required per template — run: node scripts/a11y-audit.mjs --checklist");
  return failed ? 1 : 0;
}

main(process.argv.slice(2)).then(
  (code) => process.exit(code),
  (error) => {
    console.error(`a11y-audit: ${error.message}`);
    process.exit(2);
  },
);
