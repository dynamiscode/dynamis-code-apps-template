import { spawnSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { test } from 'node:test'
import { strict as assert } from 'node:assert'

const script = resolve(dirname(fileURLToPath(import.meta.url)), '../frontend/scripts/generate-settings-manifest.mjs')
const settingsRouteRoot = 'frontend/src/routes/workspaces/$workspaceId/settings'

function write(root, relativePath, content) {
  const path = join(root, relativePath)
  mkdirSync(dirname(path), { recursive: true })
  writeFileSync(path, content)
}

function pageSource(meta) {
  return `import { defineSettingsPage } from '../../../../settings/types'\nexport const settings = defineSettingsPage(${JSON.stringify(meta, null, 2)})\n`
}

function scopeSource(meta) {
  return `import { defineSettingsScope } from '../../../../settings/types'\nexport const settingsScope = defineSettingsScope(${JSON.stringify(meta, null, 2)})\n`
}

function label(en, es) {
  return { en, es }
}

function page(id, scope, path, order, extra = {}) {
  return { id, scope, path, label: label(id, id), order, ...extra }
}

function makeFixture({ pages = [], routeScopes = [], routeTreePaths = [], coreScopes = [scope('workspace', 10)], extraFiles = [], routeTree = true } = {}) {
  const root = mkdtempSync(join(tmpdir(), 'settings-manifest-'))
  write(
    root,
    'frontend/src/settings/types.ts',
    'export const defineSettingsPage = (value: unknown) => value\nexport const defineSettingsScope = (value: unknown) => value\n',
  )
  const scopeCalls = coreScopes
    .map((entry) => `  defineSettingsScope(${JSON.stringify(entry, null, 2)}),`)
    .join('\n')
  write(
    root,
    'frontend/src/settings/core-scopes.ts',
    `import { defineSettingsScope } from './types'\nexport const coreScopes = [\n${scopeCalls}\n]\n`,
  )
  const routeFiles = new Map()
  const append = (file, content) => routeFiles.set(file, `${routeFiles.get(file) ?? ''}${content}`)
  for (const entry of pages) append(entry.file, pageSource(entry.meta))
  for (const entry of routeScopes) append(entry.file, scopeSource(entry.meta))
  for (const entry of extraFiles) append(entry.file, entry.content)
  for (const [file, content] of routeFiles) write(root, `${settingsRouteRoot}/${file}`, content)
  if (routeTree) {
    const keys = routeTreePaths.map((path) => `  '${path}': typeof XRoute`).join('\n')
    write(root, 'frontend/src/routeTree.gen.ts', `export interface FileRoutesByTo {\n${keys}\n}\n`)
  }
  return root
}

function scope(id, order, extra = {}) {
  return { id, label: label(id, id), order, ...extra }
}

function run(root, ...args) {
  return spawnSync(process.execPath, [script, '--root', root, ...args], { encoding: 'utf8' })
}

function withFixture(options, fn) {
  const root = makeFixture(options)
  try {
    return fn(root)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
}

function errorOutput(result) {
  return `${result.stdout}\n${result.stderr}`
}

const basePath = '/workspaces/$workspaceId/settings'

test('generates sorted manifest with real URLs, scopes, and lookup maps, then passes check', () => {
  withFixture(
    {
      coreScopes: [scope('workspace', 10), scope('people', 30)],
      pages: [
        {
          file: 'general.tsx',
          meta: page('general', 'workspace', `${basePath}/general`, 5, {
            gate: { always: true, feature: 'clients', anyPermissions: ['workspace:read', 'workspace:update'], roles: ['owner', 'admin'] },
          }),
        },
        {
          file: 'transactions/index.tsx',
          meta: page('transactions', 'transactions', `${basePath}/transactions`, 2),
        },
        {
          file: 'export_.download.tsx',
          meta: page('exportDownload', 'workspace', `${basePath}/export/download`, 1),
        },
      ],
      routeScopes: [
        {
          file: 'transactions/index.tsx',
          meta: scope('transactions', 20, { icon: 'transactions', feature: 'transactions' }),
        },
      ],
      routeTreePaths: [`${basePath}/general`, `${basePath}/transactions`, `${basePath}/export/download`],
    },
    (root) => {
      const writeResult = run(root)
      assert.equal(writeResult.status, 0, errorOutput(writeResult))
      const manifest = readFileSync(join(root, 'frontend/src/settings-manifest.gen.ts'), 'utf8')
      assert.match(manifest, /export const settingsPages: readonly SettingsPageMeta\[\]/)
      assert.match(manifest, /export const settingsScopes: readonly SettingsScopeMeta\[\]/)
      assert.match(manifest, /export const settingsPageById: Readonly<Record<string, SettingsPageMeta>>/)
      assert.match(manifest, /export const settingsScopeById: Readonly<Record<string, SettingsScopeMeta>>/)
      assert.match(manifest, /export const settingsPagesByScope: Readonly<Record<string, readonly SettingsPageMeta\[\]>>/)
      assert.match(manifest, /export const settingsPageByPath: Readonly<Record<string, SettingsPageMeta>>/)
      assert.match(manifest, /export const settingsScopeByPath: Readonly<Record<string, SettingsScopeMeta>>/)

      const order = ['"id": "exportDownload"', '"id": "transactions"', '"id": "general"']
      const positions = order.map((needle) => manifest.indexOf(needle))
      assert.ok(positions.every((position) => position >= 0))
      assert.ok(positions[0] < positions[1] && positions[1] < positions[2], 'pages sort by order then path')
      const scopesSection = manifest.slice(manifest.indexOf('export const settingsScopes'))
      const scopeOrder = ['"id": "workspace"', '"id": "transactions"', '"id": "people"']
      const scopePositions = scopeOrder.map((needle) => scopesSection.indexOf(needle))
      assert.ok(
        scopePositions.every((position) => position >= 0) &&
          scopePositions[0] < scopePositions[1] &&
          scopePositions[1] < scopePositions[2],
        'scopes sort by order then id',
      )
      assert.match(manifest, /"path": "\/workspaces\/\$workspaceId\/settings\/transactions"/)
      assert.match(manifest, /"path": "\/workspaces\/\$workspaceId\/settings\/export\/download"/)
      assert.match(manifest, /"always": true/)
      assert.match(manifest, /"anyPermissions": \[\s*"workspace:read",\s*"workspace:update"\s*\]/)

      const checkResult = run(root, '--check')
      assert.equal(checkResult.status, 0, errorOutput(checkResult))
    },
  )
})

test('preserves hidden pages and exempts the settings root landing index', () => {
  withFixture(
    {
      pages: [
        { file: 'general.tsx', meta: page('general', 'workspace', `${basePath}/general`, 1) },
        { file: 'roles/$roleId.tsx', meta: page('roleDetail', 'workspace', `${basePath}/roles/$roleId`, 2, { hidden: true }) },
      ],
      extraFiles: [{ file: 'index.tsx', content: "export const Route = {}\n" }],
      routeTreePaths: [`${basePath}/general`, `${basePath}/roles/$roleId`],
    },
    (root) => {
      const writeResult = run(root)
      assert.equal(writeResult.status, 0, errorOutput(writeResult))
      const manifest = readFileSync(join(root, 'frontend/src/settings-manifest.gen.ts'), 'utf8')
      assert.match(manifest, /"id": "roleDetail"[\s\S]*"hidden": true/)
      const pagesBlock = manifest.slice(manifest.indexOf('"id": "general"'), manifest.indexOf('"id": "roleDetail"'))
      assert.doesNotMatch(pagesBlock, /"hidden": true/)
      const checkResult = run(root, '--check')
      assert.equal(checkResult.status, 0, errorOutput(checkResult))
    },
  )
})

test('route hub files can declare defineSettingsScope metadata with a derived path', () => {
  withFixture(
    {
      coreScopes: [scope('workspace', 10)],
      pages: [
        { file: 'general.tsx', meta: page('general', 'workspace', `${basePath}/general`, 1) },
        { file: 'client-fields.tsx', meta: page('clientFields', 'clients', `${basePath}/client-fields`, 2) },
      ],
      routeScopes: [
        {
          file: 'clients/index.tsx',
          meta: scope('clients', 20, {
            job: label('Clients job', 'Trabajo de clientes'),
            icon: 'clients',
            path: `${basePath}/clients`,
          }),
        },
      ],
      routeTreePaths: [`${basePath}/general`, `${basePath}/client-fields`, `${basePath}/clients`],
    },
    (root) => {
      const writeResult = run(root)
      assert.equal(writeResult.status, 0, errorOutput(writeResult))
      const manifest = readFileSync(join(root, 'frontend/src/settings-manifest.gen.ts'), 'utf8')
      assert.match(manifest, /"id": "clients",\s*"label": \{\s*"en": "clients"/)
      assert.match(manifest, /"id": "clients"[\s\S]*?"path": "\/workspaces\/\$workspaceId\/settings\/clients"/)
      assert.match(manifest, /"\/workspaces\/\$workspaceId\/settings\/clients": \{\s*"id": "clients"/)
      const checkResult = run(root, '--check')
      assert.equal(checkResult.status, 0, errorOutput(checkResult))
    },
  )
})

test('rejects non-boolean hidden metadata', () => {
  withFixture(
    {
      pages: [{ file: 'general.tsx', meta: page('general', 'workspace', `${basePath}/general`, 1, { hidden: 'yes' }) }],
      routeTreePaths: [`${basePath}/general`],
    },
    (root) => {
      const result = run(root)
      assert.notEqual(result.status, 0)
      assert.match(errorOutput(result), /settings\.hidden must be a boolean/)
    },
  )
})

test('check fails on an unannotated settings route file with a clear message', () => {
  withFixture(
    {
      pages: [{ file: 'general.tsx', meta: page('general', 'workspace', `${basePath}/general`, 1) }],
      extraFiles: [{ file: 'intake.tsx', content: "export const Route = {}\n" }],
      routeTreePaths: [`${basePath}/general`, `${basePath}/intake`],
    },
    (root) => {
      assert.equal(run(root).status, 0)
      const result = run(root, '--check')
      assert.notEqual(result.status, 0)
      const output = errorOutput(result)
      assert.match(output, /unannotated settings route file/)
      assert.match(output, /settings\/intake\.tsx/)
    },
  )
})

test('fails when exported metadata path differs from derived file path', () => {
  withFixture(
    {
      pages: [{ file: 'general.tsx', meta: page('general', 'workspace', `${basePath}/other`, 1) }],
      routeTreePaths: [`${basePath}/general`, `${basePath}/other`],
    },
    (root) => {
      const result = run(root)
      assert.notEqual(result.status, 0)
      const output = errorOutput(result)
      assert.match(output, /differs from derived route path/)
      assert.match(output, /settings\/general\.tsx/)
      assert.match(output, /\/settings\/other/)
      assert.match(output, /\/settings\/general/)
    },
  )
})

test('rejects manifest paths outside the workspace route shape', () => {
  withFixture(
    {
      coreScopes: [scope('workspace', 10, { path: '/elsewhere' })],
    },
    (root) => {
      const result = run(root)
      assert.notEqual(result.status, 0)
      assert.match(errorOutput(result), /settingsScope\.path "\/elsewhere" must match \/workspaces\/\$workspaceId/)
    },
  )
})

test('fails on duplicate page id', () => {
  withFixture(
    {
      pages: [
        { file: 'general.tsx', meta: page('shared', 'workspace', `${basePath}/general`, 1) },
        { file: 'currencies.tsx', meta: page('shared', 'workspace', `${basePath}/currencies`, 2) },
      ],
      routeTreePaths: [`${basePath}/general`, `${basePath}/currencies`],
    },
    (root) => {
      const result = run(root)
      assert.notEqual(result.status, 0)
      assert.match(errorOutput(result), /duplicate page id "shared"/)
    },
  )
})

test('fails on duplicate scope id across core and route declarations', () => {
  withFixture(
    {
      coreScopes: [scope('workspace', 10)],
      routeScopes: [{ file: 'general.tsx', meta: scope('workspace', 20) }],
      routeTreePaths: [`${basePath}/general`],
    },
    (root) => {
      const result = run(root)
      assert.notEqual(result.status, 0)
      assert.match(errorOutput(result), /duplicate scope id "workspace"/)
    },
  )
})

test('fails when a page references an undeclared scope', () => {
  withFixture(
    {
      pages: [{ file: 'general.tsx', meta: page('general', 'ghost', `${basePath}/general`, 1) }],
      routeTreePaths: [`${basePath}/general`],
    },
    (root) => {
      const result = run(root)
      assert.notEqual(result.status, 0)
      assert.match(errorOutput(result), /references undeclared scope "ghost"/)
    },
  )
})

test('detects a stale manifest', () => {
  withFixture(
    {
      pages: [{ file: 'general.tsx', meta: page('general', 'workspace', `${basePath}/general`, 1) }],
      routeTreePaths: [`${basePath}/general`],
    },
    (root) => {
      assert.equal(run(root).status, 0)
      const manifestPath = join(root, 'frontend/src/settings-manifest.gen.ts')
      writeFileSync(manifestPath, `${readFileSync(manifestPath, 'utf8')}\n// stale\n`)
      const result = run(root, '--check')
      assert.notEqual(result.status, 0)
      assert.match(errorOutput(result), /stale settings manifest/)
    },
  )
})

test('scans scaffold .tsx.tmpl templates and strips the template suffix', () => {
  withFixture(
    {
      pages: [
        {
          file: 'general.tsx.tmpl',
          meta: page('general', 'workspace', `${basePath}/general`, 10),
        },
      ],
      routeTreePaths: [`${basePath}/general`],
    },
    (root) => {
      const writeResult = run(root)
      assert.equal(writeResult.status, 0, errorOutput(writeResult))
      const manifest = readFileSync(join(root, 'frontend/src/settings-manifest.gen.ts'), 'utf8')
      assert.match(manifest, /"path": "\/workspaces\/\$workspaceId\/settings\/general"/)
      assert.doesNotMatch(manifest, /\.tmpl/)
      const checkResult = run(root, '--check')
      assert.equal(checkResult.status, 0, errorOutput(checkResult))
    },
  )
})

test('check fails when a manifest path is missing from routeTree.gen.ts', () => {
  withFixture(
    {
      pages: [
        { file: 'general.tsx', meta: page('general', 'workspace', `${basePath}/general`, 1) },
        { file: 'currencies.tsx', meta: page('currencies', 'workspace', `${basePath}/currencies`, 2) },
      ],
      routeTreePaths: [`${basePath}/general`],
    },
    (root) => {
      assert.equal(run(root).status, 0)
      const result = run(root, '--check')
      assert.notEqual(result.status, 0)
      const output = errorOutput(result)
      assert.match(output, /not found in frontend\/src\/routeTree\.gen\.ts/)
      assert.match(output, /\/settings\/currencies/)
    },
  )
})

test('write mode works before routeTree.gen.ts exists while check requires it', () => {
  withFixture(
    {
      pages: [{ file: 'general.tsx', meta: page('general', 'workspace', `${basePath}/general`, 1) }],
      routeTree: false,
    },
    (root) => {
      assert.equal(run(root).status, 0)
      const result = run(root, '--check')
      assert.notEqual(result.status, 0)
      assert.match(errorOutput(result), /missing or unreadable frontend\/src\/routeTree\.gen\.ts/)
    },
  )
})
