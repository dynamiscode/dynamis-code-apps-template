#!/usr/bin/env node
import { existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import vm from 'node:vm'

const defaultRoot = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const routesRelative = 'frontend/src/routes'
const settingsRoutesRelative = `${routesRelative}/workspaces/$workspaceId/settings`
const coreScopesRelative = 'frontend/src/settings/core-scopes.ts'
const manifestRelative = 'frontend/src/settings-manifest.gen.ts'
const routeTreeRelative = 'frontend/src/routeTree.gen.ts'

function usage() {
  return [
    'Usage: node scripts/generate-settings-manifest.mjs [--check] [--root <dir>] [--quiet]',
    '',
    'Writes frontend/src/settings-manifest.gen.ts from settings route metadata and',
    'frontend/src/settings/core-scopes.ts. --check verifies the manifest is current,',
    'every settings route exports metadata, and every manifest path is in routeTree.gen.ts.',
  ].join('\n')
}

function parseArgs(argv) {
  const options = { root: defaultRoot, check: false, quiet: false }
  for (let index = 0; index < argv.length; index += 1) {
    const arg = argv[index]
    if (arg === '--check') options.check = true
    else if (arg === '--write') options.check = false
    else if (arg === '--quiet' || arg === '-q') options.quiet = true
    else if (arg === '--help' || arg === '-h') {
      console.log(usage())
      process.exit(0)
    } else if (arg === '--root') {
      const value = argv[index + 1]
      if (!value) throw new Error('--root requires a directory')
      options.root = resolve(value)
      index += 1
    } else if (arg.startsWith('--root=')) {
      options.root = resolve(arg.slice('--root='.length))
    } else {
      throw new Error(`unknown argument: ${arg}`)
    }
  }
  return options
}

function toPosix(path) {
  return path.split(sep).join('/')
}

function findMatching(source, openIndex) {
  const pairs = { '(': ')', '[': ']', '{': '}' }
  const expected = pairs[source[openIndex]]
  if (!expected) throw new Error(`internal: expected an opening bracket at ${openIndex}`)
  const stack = [expected]
  let index = openIndex + 1
  while (index < source.length) {
    const char = source[index]
    if (char === '"' || char === "'" || char === '`') {
      index = skipString(source, index)
      continue
    }
    if (char === '/' && source[index + 1] === '/') {
      const newline = source.indexOf('\n', index + 2)
      if (newline === -1) return -1
      index = newline + 1
      continue
    }
    if (char === '/' && source[index + 1] === '*') {
      const end = source.indexOf('*/', index + 2)
      if (end === -1) return -1
      index = end + 2
      continue
    }
    if (pairs[char]) {
      stack.push(pairs[char])
      index += 1
      continue
    }
    if (char === stack[stack.length - 1]) {
      stack.pop()
      if (stack.length === 0) return index
    }
    index += 1
  }
  return -1
}

function skipString(source, quoteIndex) {
  const quote = source[quoteIndex]
  let index = quoteIndex + 1
  while (index < source.length) {
    if (source[index] === '\\') {
      index += 2
      continue
    }
    if (source[index] === quote) return index + 1
    index += 1
  }
  return -1
}

function skipTrivia(source, index) {
  let current = index
  while (current < source.length) {
    if (/\s/.test(source[current])) {
      current += 1
      continue
    }
    if (source[current] === '/' && source[current + 1] === '/') {
      const newline = source.indexOf('\n', current + 2)
      current = newline === -1 ? source.length : newline + 1
      continue
    }
    if (source[current] === '/' && source[current + 1] === '*') {
      const end = source.indexOf('*/', current + 2)
      current = end === -1 ? source.length : end + 2
      continue
    }
    break
  }
  return current
}

function evaluateLiteral(expression, fileLabel) {
  const sandbox = {
    defineSettingsPage: (value) => value,
    defineSettingsScope: (value) => value,
  }
  try {
    return vm.runInNewContext(`(${expression})`, sandbox, { timeout: 2000 })
  } catch (error) {
    throw new Error(`${fileLabel}: cannot evaluate metadata literal: ${error.message}`)
  }
}

function extractExportedMeta(source, name, fileLabel) {
  const declaration = new RegExp(`\\bexport\\s+const\\s+${name}\\b\\s*(?::[^=]+)?=`).exec(source)
  if (!declaration) return null
  const start = skipTrivia(source, declaration.index + declaration[0].length)
  const rest = source.slice(start)
  const call = /^(defineSettings(?:Page|Scope))\s*(?:<[^>]*>)?\s*\(/.exec(rest)
  let expression
  if (call) {
    const open = start + call[0].length - 1
    const close = findMatching(source, open)
    if (close === -1) throw new Error(`${fileLabel}: ${name} metadata call is not terminated`)
    expression = source.slice(start, close + 1).replace(/^defineSettings(Page|Scope)\s*<[^>]*>\s*\(/, 'defineSettings$1(')
  } else if (rest[0] === '{') {
    const close = findMatching(source, start)
    if (close === -1) throw new Error(`${fileLabel}: ${name} metadata object is not terminated`)
    expression = source.slice(start, close + 1)
  } else {
    let end = start
    while (end < source.length && source[end] !== '\n' && source[end] !== ';') end += 1
    expression = source.slice(start, end).trim()
  }
  if (!expression) throw new Error(`${fileLabel}: ${name} metadata is empty`)
  return evaluateLiteral(expression, fileLabel)
}

function extractCoreScopes(source, fileLabel) {
  const scopes = []
  const callPattern = /\bdefineSettingsScope\s*(?:<[^>]*>)?\s*\(/g
  let match
  while ((match = callPattern.exec(source))) {
    const open = match.index + match[0].length - 1
    const close = findMatching(source, open)
    if (close === -1) throw new Error(`${fileLabel}: defineSettingsScope call is not terminated`)
    const expression = source.slice(open + 1, close)
    scopes.push(evaluateLiteral(expression, `${fileLabel} defineSettingsScope`))
    callPattern.lastIndex = close + 1
  }
  return scopes
}

function isObject(value) {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
}

function normalizeLabel(value, where) {
  if (!isObject(value)) throw new Error(`${where}: label must be an object with en and es strings`)
  for (const locale of ['en', 'es']) {
    if (typeof value[locale] !== 'string' || value[locale].trim() === '') {
      throw new Error(`${where}: label.${locale} must be a non-empty string`)
    }
  }
  return { en: value.en, es: value.es }
}

function normalizeStringArray(value, where, field) {
  if (!Array.isArray(value) || value.some((item) => typeof item !== 'string' || item.trim() === '')) {
    throw new Error(`${where}: gate.${field} must be an array of non-empty strings`)
  }
  return [...value]
}

function normalizeGate(value, where) {
  if (value === undefined) return undefined
  if (!isObject(value)) throw new Error(`${where}: gate must be an object`)
  const allowed = new Set(['feature', 'anyPermissions', 'roles', 'always'])
  for (const key of Object.keys(value)) {
    if (!allowed.has(key)) throw new Error(`${where}: unknown gate field "${key}"`)
  }
  const gate = {}
  if (value.feature !== undefined) {
    if (typeof value.feature !== 'string' || value.feature.trim() === '') {
      throw new Error(`${where}: gate.feature must be a non-empty string`)
    }
    gate.feature = value.feature
  }
  if (value.anyPermissions !== undefined) {
    gate.anyPermissions = normalizeStringArray(value.anyPermissions, where, 'anyPermissions')
  }
  if (value.roles !== undefined) {
    gate.roles = normalizeStringArray(value.roles, where, 'roles')
  }
  if (value.always !== undefined) {
    if (typeof value.always !== 'boolean') throw new Error(`${where}: gate.always must be a boolean`)
    gate.always = value.always
  }
  return gate
}

function isWorkspaceRoutePath(path) {
  return path === '/workspaces/$workspaceId' || path.startsWith('/workspaces/$workspaceId/')
}

function normalizePage(raw, where, derivedPath) {
  if (!isObject(raw)) throw new Error(`${where}: settings metadata must be an object`)
  if (typeof raw.id !== 'string' || raw.id.trim() === '') throw new Error(`${where}: settings.id must be a non-empty string`)
  if (typeof raw.scope !== 'string' || raw.scope.trim() === '') throw new Error(`${where}: settings.scope must be a non-empty string`)
  if (typeof raw.path !== 'string' || raw.path.trim() === '') throw new Error(`${where}: settings.path must be a non-empty string`)
  if (!isWorkspaceRoutePath(raw.path)) {
    throw new Error(`${where}: settings.path "${raw.path}" must match /workspaces/$workspaceId`)
  }
  if (raw.path !== derivedPath) {
    throw new Error(`${where}: exported path "${raw.path}" differs from derived route path "${derivedPath}"`)
  }
  if (typeof raw.order !== 'number' || !Number.isFinite(raw.order)) throw new Error(`${where}: settings.order must be a finite number`)
  if (raw.icon !== undefined && (typeof raw.icon !== 'string' || raw.icon.trim() === '')) {
    throw new Error(`${where}: settings.icon must be a non-empty string`)
  }
  const page = {
    id: raw.id,
    scope: raw.scope,
    path: raw.path,
    label: normalizeLabel(raw.label, where),
    order: raw.order,
  }
  if (raw.icon !== undefined) page.icon = raw.icon
  const gate = normalizeGate(raw.gate, where)
  if (gate !== undefined) page.gate = gate
  if (raw.hidden !== undefined) {
    if (typeof raw.hidden !== 'boolean') throw new Error(`${where}: settings.hidden must be a boolean`)
    if (raw.hidden) page.hidden = true
  }
  return page
}

function normalizeScope(raw, where, derivedPath) {
  if (!isObject(raw)) throw new Error(`${where}: settingsScope metadata must be an object`)
  if (typeof raw.id !== 'string' || raw.id.trim() === '') throw new Error(`${where}: settingsScope.id must be a non-empty string`)
  if (typeof raw.order !== 'number' || !Number.isFinite(raw.order)) throw new Error(`${where}: settingsScope.order must be a finite number`)
  if (raw.icon !== undefined && (typeof raw.icon !== 'string' || raw.icon.trim() === '')) {
    throw new Error(`${where}: settingsScope.icon must be a non-empty string`)
  }
  if (raw.feature !== undefined && (typeof raw.feature !== 'string' || raw.feature.trim() === '')) {
    throw new Error(`${where}: settingsScope.feature must be a non-empty string`)
  }
  if (raw.path !== undefined && typeof raw.path !== 'string') throw new Error(`${where}: settingsScope.path must be a string`)
  if (raw.path !== undefined && !isWorkspaceRoutePath(raw.path)) {
    throw new Error(`${where}: settingsScope.path "${raw.path}" must match /workspaces/$workspaceId`)
  }
  if (derivedPath !== undefined && raw.path !== undefined && raw.path !== derivedPath) {
    throw new Error(`${where}: exported scope path "${raw.path}" differs from derived route path "${derivedPath}"`)
  }
  const scope = {
    id: raw.id,
    label: normalizeLabel(raw.label, where),
    order: raw.order,
  }
  if (raw.icon !== undefined) scope.icon = raw.icon
  if (raw.job !== undefined) scope.job = normalizeLabel(raw.job, where)
  if (raw.feature !== undefined) scope.feature = raw.feature
  const path = derivedPath ?? raw.path
  if (path !== undefined) {
    if (typeof path !== 'string' || !isWorkspaceRoutePath(path)) {
      throw new Error(`${where}: settingsScope.path "${path}" must match /workspaces/$workspaceId`)
    }
    scope.path = path
  }
  return scope
}

function deriveRoutePath(routesRoot, filePath) {
  const relativeFile = toPosix(relative(routesRoot, filePath))
  const withoutExt = relativeFile.replace(/\.tsx(?:\.tmpl)?$/, '')
  const parts = []
  for (const segment of withoutExt.split('/')) {
    for (const piece of segment.split('.')) {
      if (piece === 'index') continue
      const cleaned = piece.length > 1 && piece.endsWith('_') ? piece.slice(0, -1) : piece
      if (cleaned) parts.push(cleaned)
    }
  }
  return `/${parts.join('/')}`
}

function listSettingsRouteFiles(directory) {
  if (!existsSync(directory)) return []
  const files = []
  const walk = (current) => {
    for (const entry of readdirSync(current, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name))) {
      const path = join(current, entry.name)
      if (entry.isDirectory()) walk(path)
      else if (
        (entry.name.endsWith('.tsx') || entry.name.endsWith('.tsx.tmpl')) &&
        !/\.(?:test|spec)\.tsx(?:\.tmpl)?$/.test(entry.name)
      )
        files.push(path)
    }
  }
  walk(directory)
  return files.sort()
}

function readRouteTreePaths(root) {
  const path = join(root, routeTreeRelative)
  if (!existsSync(path)) return null
  const source = readFileSync(path, 'utf8')
  const block = /export\s+interface\s+FileRoutesByTo\s*\{([\s\S]*?)\n\}/.exec(source)
  if (!block) return null
  const paths = new Set()
  for (const line of block[1].split('\n')) {
    const match = /^\s*'([^']+)':/.exec(line)
    if (match) paths.add(match[1].replace(/\\/g, ''))
  }
  return paths
}

function byOrderThenId(a, b) {
  return a.order - b.order || a.id.localeCompare(b.id)
}

function sortPages(pages) {
  return [...pages].sort((a, b) => a.order - b.order || a.path.localeCompare(b.path) || a.id.localeCompare(b.id))
}

function renderManifest(pages, scopes) {
  const sortedScopes = [...scopes].sort(byOrderThenId)
  const sortedPages = sortPages(pages)
  const pageById = Object.fromEntries(sortedPages.map((page) => [page.id, page]))
  const scopeById = Object.fromEntries(sortedScopes.map((scope) => [scope.id, scope]))
  const pagesByScope = Object.fromEntries(
    sortedScopes.map((scope) => [scope.id, sortedPages.filter((page) => page.scope === scope.id)]),
  )
  const pageByPath = Object.fromEntries([...sortedPages].sort((a, b) => a.path.localeCompare(b.path)).map((page) => [page.path, page]))
  const scopeByPath = Object.fromEntries(
    sortedScopes.filter((scope) => scope.path).sort((a, b) => a.path.localeCompare(b.path)).map((scope) => [scope.path, scope]),
  )
  const json = (value) => JSON.stringify(value, null, 2)
  return [
    '// Generated by scripts/generate-settings-manifest.mjs. Do not edit.',
    "import type { SettingsPageMeta, SettingsScopeMeta } from './settings/types'",
    '',
    `export const settingsPages: readonly SettingsPageMeta[] = ${json(sortedPages)}`,
    '',
    `export const settingsScopes: readonly SettingsScopeMeta[] = ${json(sortedScopes)}`,
    '',
    `export const settingsPageById: Readonly<Record<string, SettingsPageMeta>> = ${json(pageById)}`,
    '',
    `export const settingsScopeById: Readonly<Record<string, SettingsScopeMeta>> = ${json(scopeById)}`,
    '',
    `export const settingsPagesByScope: Readonly<Record<string, readonly SettingsPageMeta[]>> = ${json(pagesByScope)}`,
    '',
    `export const settingsPageByPath: Readonly<Record<string, SettingsPageMeta>> = ${json(pageByPath)}`,
    '',
    `export const settingsScopeByPath: Readonly<Record<string, SettingsScopeMeta>> = ${json(scopeByPath)}`,
    '',
  ].join('\n')
}

function collect(root, check) {
  const errors = []
  const routesRoot = join(root, routesRelative)
  const settingsRoutesRoot = join(root, settingsRoutesRelative)
  const coreScopesPath = join(root, coreScopesRelative)
  const pages = []
  const routeScopes = []
  const routeFiles = listSettingsRouteFiles(settingsRoutesRoot)

  if (!existsSync(coreScopesPath)) {
    errors.push(`missing ${coreScopesRelative}`)
  } else {
    try {
      const source = readFileSync(coreScopesPath, 'utf8')
      for (const rawScope of extractCoreScopes(source, coreScopesRelative)) {
        try {
          routeScopes.push({ scope: normalizeScope(rawScope, coreScopesRelative), file: coreScopesRelative })
        } catch (error) {
          errors.push(error.message)
        }
      }
    } catch (error) {
      errors.push(error.message)
    }
  }

  for (const filePath of routeFiles) {
    const relativeFile = toPosix(relative(root, filePath))
    const routeFile = relativeFile.replace(/\.tmpl$/, '')
    if (routeFile.endsWith('/route.tsx')) continue
    // The settings root landing is navigation chrome, not a scope page.
    if (routeFile === `${settingsRoutesRelative}/index.tsx`) continue
    const source = readFileSync(filePath, 'utf8')
    const derivedPath = deriveRoutePath(routesRoot, filePath)
    let settingsRaw = null
    let scopeRaw = null
    try {
      settingsRaw = extractExportedMeta(source, 'settings', relativeFile)
    } catch (error) {
      errors.push(error.message)
    }
    try {
      scopeRaw = extractExportedMeta(source, 'settingsScope', relativeFile)
    } catch (error) {
      errors.push(error.message)
    }
    if (!settingsRaw && !scopeRaw) {
      if (check) errors.push(`${relativeFile}: unannotated settings route file; export settings or settingsScope metadata`)
      continue
    }
    if (settingsRaw) {
      try {
        pages.push({ page: normalizePage(settingsRaw, relativeFile, derivedPath), file: relativeFile })
      } catch (error) {
        errors.push(error.message)
      }
    }
    if (scopeRaw) {
      try {
        routeScopes.push({ scope: normalizeScope(scopeRaw, relativeFile, derivedPath), file: relativeFile })
      } catch (error) {
        errors.push(error.message)
      }
    }
  }

  const scopeById = new Map()
  for (const entry of routeScopes) {
    const existing = scopeById.get(entry.scope.id)
    if (existing) {
      errors.push(`duplicate scope id "${entry.scope.id}" in ${existing.file} and ${entry.file}`)
      continue
    }
    scopeById.set(entry.scope.id, entry)
  }

  const pageById = new Map()
  for (const entry of pages) {
    const existing = pageById.get(entry.page.id)
    if (existing) {
      errors.push(`duplicate page id "${entry.page.id}" in ${existing.file} and ${entry.file}`)
      continue
    }
    pageById.set(entry.page.id, entry)
    if (!scopeById.has(entry.page.scope)) {
      errors.push(`${entry.file}: page "${entry.page.id}" references undeclared scope "${entry.page.scope}"`)
    }
  }

  const scopes = [...scopeById.values()].map((entry) => entry.scope)
  const pageList = pages.filter((entry) => pageById.get(entry.page.id) === entry).map((entry) => entry.page)
  return { errors, pages: pageList, scopes }
}

function main() {
  let options
  try {
    options = parseArgs(process.argv.slice(2))
  } catch (error) {
    console.error(`generate-settings-manifest: ${error.message}`)
    console.error(usage())
    process.exit(2)
  }
  const { root, check, quiet } = options
  const { errors, pages, scopes } = collect(root, check)
  const manifestPath = join(root, manifestRelative)
  const expected = renderManifest(pages, scopes)

  if (check) {
    if (!existsSync(manifestPath)) {
      errors.push(`stale settings manifest: missing ${manifestRelative}; run npm run settings:generate`)
    } else if (readFileSync(manifestPath, 'utf8') !== expected) {
      errors.push(`stale settings manifest: ${manifestRelative} does not match settings route metadata; run npm run settings:generate`)
    }
    const routeTreePaths = readRouteTreePaths(root)
    if (!routeTreePaths) {
      errors.push(`cannot verify parity: missing or unreadable ${routeTreeRelative}`)
    } else {
      for (const page of sortPages(pages)) {
        if (!routeTreePaths.has(page.path)) {
          errors.push(`${page.id}: manifest page path "${page.path}" not found in ${routeTreeRelative}`)
        }
      }
      for (const scope of [...scopes].sort(byOrderThenId)) {
        if (scope.path && !routeTreePaths.has(scope.path)) {
          errors.push(`${scope.id}: manifest scope path "${scope.path}" not found in ${routeTreeRelative}`)
        }
      }
    }
  }

  if (errors.length > 0) {
    console.error(`generate-settings-manifest: ${errors.length} error(s)`)
    for (const error of errors) console.error(`  - ${error}`)
    process.exit(1)
  }

  if (!check) {
    mkdirSync(dirname(manifestPath), { recursive: true })
    if (!existsSync(manifestPath) || readFileSync(manifestPath, 'utf8') !== expected) {
      writeFileSync(manifestPath, expected)
    }
    if (!quiet) console.log(`generate-settings-manifest: wrote ${manifestRelative} (${pages.length} pages, ${scopes.length} scopes)`)
  } else if (!quiet) {
    console.log(`generate-settings-manifest: checked ${manifestRelative} (${pages.length} pages, ${scopes.length} scopes)`)
  }
}

main()
