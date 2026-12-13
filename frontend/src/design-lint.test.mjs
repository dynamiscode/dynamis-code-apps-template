// Design lint gate (plan §2.20 / T13). Run: node --test frontend/src/design-lint.test.mjs
// Scans routes/ + components/ (.tsx) for token-system violations. Prints per-rule
// counts with worst files, then fails if any non-allowlisted violation remains.
import { strict as assert } from 'node:assert'
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join, relative, sep } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const srcDir = dirname(fileURLToPath(import.meta.url))

function tsxFiles(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) return tsxFiles(path)
    return entry.isFile() && entry.name.endsWith('.tsx') ? [path] : []
  })
}

const FILES = [...tsxFiles(join(srcDir, 'routes')), ...tsxFiles(join(srcDir, 'components'))]
  .sort()
  .map((path) => ({ rel: relative(srcDir, path).split(sep).join('/'), text: readFileSync(path, 'utf8') }))

// Justified exceptions only. Each entry names the exact token (and file where
// the same token elsewhere is still a violation) plus its reason. No blanket
// file exemptions: an entry here silences one rule for one token/file only.
const ARBITRARY_ALLOWLIST = [
  // T5: active sidebar row indicator bar; inset shadow is the bar, no token equivalent.
  { token: 'shadow-[inset_2px_0_0_var(--color-primary)]', file: 'components/AppShell.tsx' },
  // T8: button press feedback scale on the shared Button primitive.
  { token: 'active:scale-[.98]', file: 'components/ui/button.tsx' },
  // T6: sidebar height below the topbar; calc against --topbar-h has no spacing token.
  { token: 'lg:h-[calc(100dvh-var(--topbar-h))]', file: 'components/AppShell.tsx' },
  // Catalog stat figures keep the large display size; headings use the same
  // token but are NOT exempt here — they must move to a text token in the sweep.
  { token: 'text-[1.75rem]', file: 'routes/workspaces/$workspaceId/catalog.tsx' },
]

const SVG_ALLOWLIST = [
  // BrandMark is the logo itself; it is the icon component by design.
  { file: 'components/BrandMark.tsx' },
  // FilterPanel funnel glyph; replace with a lucide icon when FilterPanel is swept.
  { file: 'components/FilterPanel.tsx' },
  // ui/dialog renders the lucide X icon, no inline <svg> — no entry needed.
]

const NAV_FILES = new Set(['AppShell.tsx', 'SettingsNav.tsx', 'AccountNav.tsx', 'HubTabs.tsx'])

function countByFile(check) {
  const counts = new Map()
  for (const { rel, text } of FILES) {
    const n = check(rel, text)
    if (n > 0) counts.set(rel, n)
  }
  return counts
}

function matches(text, pattern) {
  return [...text.matchAll(pattern)]
}

const RULES = [
  {
    name: 'hex literals',
    check: (_rel, text) => matches(text, /#[0-9a-fA-F]{3,8}\b/g).length,
  },
  {
    name: 'raw palette utilities',
    check: (_rel, text) =>
      matches(text, /\b(?:text|bg|border|ring|fill|stroke|from|via|to|divide|outline|placeholder|caret|accent|decoration)-(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)-\d+\b/g).length,
  },
  {
    name: 'arbitrary values',
    check: (rel, text) =>
      matches(text, /[\w:.-]+-\[[^\]\s]*\]/g).filter(
        (m) => !ARBITRARY_ALLOWLIST.some((e) => e.token === m[0] && e.file === rel),
      ).length,
  },
  {
    name: 'opacity- utilities',
    check: (_rel, text) => matches(text, /\bopacity-\d+\b/g).length,
  },
  {
    name: 'shadow-xl/shadow-lg',
    check: (_rel, text) => matches(text, /\bshadow-(?:xl|lg)\b/g).length,
  },
  {
    name: 'inline <svg outside icon component',
    check: (rel, text) =>
      SVG_ALLOWLIST.some((e) => e.file === rel) ? 0 : matches(text, /<svg\b/g).length,
  },
  {
    name: 'positive tabIndex',
    check: (_rel, text) =>
      matches(text, /tabIndex\s*=\s*(?:\{\s*|")?(\d+)/g).filter((m) => Number(m[1]) > 0).length,
  },
  {
    // Heuristic, deliberately narrow: only files that are one of the four nav
    // components or that define/use a NavLink. For each <Link opening tag
    // (text up to the next '>'), activeOptions must appear inside the tag.
    // Multi-line tags work; a '>' inside a tag expression would end the scan
    // early — none of the scoped files do that today.
    name: 'nav Link without activeOptions',
    check: (rel, text) => {
      const base = rel.split('/').pop()
      if (!NAV_FILES.has(base) && !text.includes('NavLink')) return 0
      let violations = 0
      for (const m of matches(text, /<Link\b/g)) {
        const end = text.indexOf('>', m.index)
        const tag = end === -1 ? text.slice(m.index) : text.slice(m.index, end)
        if (!tag.includes('activeOptions')) violations++
      }
      return violations
    },
  },
]

for (const rule of RULES) {
  test(`design lint: no ${rule.name}`, () => {
    const counts = countByFile(rule.check)
    const total = [...counts.values()].reduce((sum, n) => sum + n, 0)
    const worst = [...counts.entries()].sort((a, b) => b[1] - a[1])
    console.log(`design-lint ${rule.name}: ${total}`)
    for (const [file, n] of worst.slice(0, 15)) console.log(`  ${file}: ${n}`)
    assert.equal(
      total,
      0,
      `${rule.name}: ${total} violation(s) — use design tokens/utilities, or add a justified allowlist entry in design-lint.test.mjs:\n` +
        worst.map(([file, n]) => `  ${file}: ${n}`).join('\n'),
    )
  })
}
