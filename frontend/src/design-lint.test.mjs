// Design lint gate (plan §2.20 / T13). Run: node --test frontend/src/design-lint.test.mjs
// Scans routes/ + components/ (.tsx) for token-system violations. Prints per-rule
// counts with worst files, then fails if any non-allowlisted violation remains.
import { strict as assert } from 'node:assert'
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join, relative, sep } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import ts from 'typescript'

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
]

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
        (m) => !/(?:^|:)(?:group-)?data-\[/.test(m[0]) &&
          !ARBITRARY_ALLOWLIST.some((e) => e.token === m[0] && e.file === rel),
      ).length,
  },
  {
    name: 'opacity- utilities',
    check: (_rel, text) =>
      matches(text, /(?:[\w-]+(?:-\[[^\]]+\])?:)*opacity-\d+\b/g).filter(
        (m) => !/(?:^|:)(?:disabled|aria-disabled|data-\[(?:disabled|pending|visible)\]|data-visible):/.test(m[0]) &&
          !/(?:^|:)opacity-(?:0|100)$/.test(m[0]),
      ).length,
  },
  {
    name: 'shadow-xl/shadow-lg',
    check: (_rel, text) => matches(text, /\bshadow-(?:xl|lg)\b/g).length,
  },
  {
    name: 'inline <svg outside icon component',
    check: (rel, text) => {
      if (SVG_ALLOWLIST.some((e) => e.file === rel)) return 0
      // Chart viewBoxes are calculated from data-dependent dimensions.
      const chart = rel === 'components/charts.tsx'
        ? /<svg\b(?=[^>]*viewBox=\{`0 0 \$\{width\} \$\{height\}`\})[^>]*>/g
        : null
      return matches(chart ? text.replace(chart, '') : text, /<svg\b/g).length
    },
  },
  {
    name: 'positive tabIndex',
    check: (_rel, text) =>
      matches(text, /tabIndex\s*=\s*(?:\{\s*|")?(\d+)/g).filter((m) => Number(m[1]) > 0).length,
  },
  {
    name: 'router-managed active links without activeOptions',
    check: (_rel, text) => {
      const source = ts.createSourceFile('source.tsx', text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX)
      let count = 0
      function containsActiveState(node) {
        if (ts.isIdentifier(node) && node.text === 'isActive') return true
        return ts.forEachChild(node, containsActiveState) ?? false
      }
      function isActiveRenderChild(child) {
        if (!ts.isJsxExpression(child) || !child.expression) return false
        let expression = child.expression
        while (ts.isParenthesizedExpression(expression)) expression = expression.expression
        return (ts.isArrowFunction(expression) || ts.isFunctionExpression(expression)) && containsActiveState(expression)
      }
      function visit(node) {
        if ((ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) && node.tagName.getText(source) === 'Link') {
          const attributes = node.attributes.properties
          const hasActiveOptions = attributes.some((attribute) =>
            ts.isJsxAttribute(attribute) && attribute.name.getText(source) === 'activeOptions',
          )
          const usesActiveState = attributes.some((attribute) => {
            if (ts.isJsxSpreadAttribute(attribute)) return containsActiveState(attribute.expression)
            const name = attribute.name.getText(source)
            if (['activeProps', 'inactiveProps', 'aria-current'].includes(name)) return true
            if (!attribute.initializer) return false
            if (name === 'className' && /data-\[status=active\]|aria-\[current(?:=page)?\]/.test(attribute.initializer.getText(source))) return true
            return ts.isJsxExpression(attribute.initializer) && containsActiveState(attribute.initializer)
          }) || (ts.isJsxOpeningElement(node) && node.parent.children.some(isActiveRenderChild))
          if (usesActiveState && !hasActiveOptions) count++
        }
        ts.forEachChild(node, visit)
      }
      visit(source)
      return count
    },
  },
]

test('design lint: arbitrary variants are not arbitrary values', () => {
  const check = RULES.find((rule) => rule.name === 'arbitrary values').check
  assert.equal(check('components/example.tsx', 'data-[selected]:bg-primary group-data-[side=left]:block md:group-data-[state=open]:block'), 0)
  assert.equal(check('components/example.tsx', 'data-[selected]:w-[17px] md:group-data-[state=open]:w-[17px]'), 2)
  assert.equal(check('components/example.tsx', 'text-[1.75rem]'), 1)
})

test('design lint: router-managed active links require activeOptions', () => {
  const check = RULES.find((rule) => rule.name === 'router-managed active links without activeOptions').check
  assert.equal(check('', '<Link to="/home" />'), 0)
  assert.equal(check('', '<Link aria-current={active ? "page" : undefined} />'), 1)
  assert.equal(check('', '<Link activeProps={{ className: "active" }} />'), 1)
  assert.equal(check('', '<Link className="md:data-[status=active]:font-bold" />'), 1)
  assert.equal(check('', '<Link activeProps={{ className: "active" }} activeOptions={{ exact: true }} />'), 0)
  assert.equal(check('', '<Link className={({ isActive }) => isActive ? "active" : ""} />'), 1)
  assert.equal(check('', '<Link className={({ isActive }) => isActive ? "active" : ""} activeOptions={{ exact: true }} />'), 0)
  assert.equal(check('', '<Link>{({ isActive }) => isActive ? "Active" : "Inactive"}</Link>'), 1)
  assert.equal(check('', '<Link activeOptions={{ exact: true }}>{({ isActive }) => isActive ? "Active" : "Inactive"}</Link>'), 0)
  assert.equal(check('', '<Link>{function ({ isActive }) { return isActive ? "Active" : "Inactive" }}</Link>'), 1)
  assert.equal(check('', '<Link>{(({ isActive }) => isActive ? "Active" : "Inactive")}</Link>'), 1)
  assert.equal(check('', '<Link title="isActive" className="isActive" />'), 0)
  assert.equal(check('', '<Link title={"isActive"} />'), 0)
  assert.equal(check('', '<Link>{() => "isActive"}</Link>'), 0)
  assert.equal(check('', '<Link><Link>{({ isActive }) => isActive ? "Active" : "Inactive"}</Link></Link>'), 1)
  assert.equal(check('', '<Link onClick={() => value > 0} aria-current={active ? "page" : undefined}>Home</Link>'), 1)
  assert.equal(check('', '<Link title=">" activeProps={{ className: "active" }} />'), 1)
  assert.equal(check('', '<><Link to="/home" /><Link aria-current="page" /><Link inactiveProps={{ className: "muted" }} /></>'), 2)
  assert.equal(check('', 'const example = "<Link activeProps={x} />"; // <Link aria-current="page" />'), 0)
})

test('design lint: opacity allows interaction states but flags faded content', () => {
  const check = RULES.find((rule) => rule.name === 'opacity- utilities').check
  assert.equal(check('', 'disabled:opacity-50 data-[disabled]:opacity-50 aria-disabled:opacity-50'), 0)
  assert.equal(check('', 'opacity-0 data-[visible]:opacity-100'), 0)
  assert.equal(check('', 'text-sm opacity-80 hover:opacity-60'), 2)
})

test('design lint: chart SVGs are not inline icons', () => {
  const check = RULES.find((rule) => rule.name === 'inline <svg outside icon component').check
  const chart = '<svg viewBox={`0 0 ${width} ${height}`}><path /></svg>'
  assert.equal(check('components/charts.tsx', chart), 0)
  assert.equal(check('components/charts.tsx', '<svg><path /></svg>'), 1)
  assert.equal(check('components/Other.tsx', chart), 1)
})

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
