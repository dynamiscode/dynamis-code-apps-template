import { settingsPages, settingsScopeById, settingsScopes } from '../settings-manifest.gen'
import type { SettingsFeature, SettingsGate, SettingsPageMeta, SettingsScopeId, SettingsScopeMeta, WorkspaceRoutePath } from './types'

export interface SettingsFacts {
  permissions: ReadonlySet<string>
  hasFeature: (feature: SettingsFeature) => boolean
  role: string
}

export interface WorkspaceSettingsSource {
  permissions?: readonly string[]
  features?: readonly string[] | Readonly<Record<string, boolean | undefined>>
  role?: string
}

function activeFeatures(features: WorkspaceSettingsSource['features']): ReadonlySet<string> {
  if (!features) return new Set()
  if (Array.isArray(features)) return new Set(features as readonly string[])
  return new Set(
    Object.entries(features as Readonly<Record<string, boolean | undefined>>)
      .filter(([, enabled]) => enabled)
      .map(([feature]) => feature),
  )
}

export function factsFromWorkspace(current: WorkspaceSettingsSource | null | undefined): SettingsFacts {
  const features = activeFeatures(current?.features)
  return {
    permissions: new Set(current?.permissions ?? []),
    hasFeature: (feature) => features.has(feature),
    role: current?.role ?? '',
  }
}

// Gate rule order: always, then feature, then roles, then any-of permissions.
// Missing gate or missing permissions list is visible. Pages still re-validate
// authorization on the server.
export function isGateVisible(gate: SettingsGate | undefined, facts: SettingsFacts): boolean {
  if (!gate) return true
  if (gate.always) return true
  if (gate.feature && !facts.hasFeature(gate.feature)) return false
  if (gate.roles && !gate.roles.includes(facts.role)) return false
  if (gate.anyPermissions) return gate.anyPermissions.some((permission) => facts.permissions.has(permission))
  return true
}

const SEPARATED_SCOPE_IDS: readonly SettingsScopeId[] = ['managed', 'danger']

function scopeAllowed(scopeId: SettingsScopeId, facts: SettingsFacts): boolean {
  const scope = settingsScopeById[scopeId]
  if (!scope) return false
  if (scope.feature && !facts.hasFeature(scope.feature)) return false
  return !(scopeId === 'danger' && facts.role !== 'owner')
}

export function visiblePages(facts: SettingsFacts, scope?: SettingsScopeId): SettingsPageMeta[] {
  return settingsPages.filter(
    (page) =>
      !page.hidden &&
      scopeAllowed(page.scope, facts) &&
      (!scope || page.scope === scope) &&
      isGateVisible(page.gate, facts),
  )
}

export function visibleScopes(facts: SettingsFacts): SettingsScopeMeta[] {
  const scopesWithPages = new Set(visiblePages(facts).map((page) => page.scope))
  return settingsScopes
    .filter((scope) => scopesWithPages.has(scope.id))
    .sort((a, b) => a.order - b.order || a.id.localeCompare(b.id))
}

export interface ScopeGroups {
  feature: SettingsScopeMeta[]
  admin: SettingsScopeMeta[]
  separated: SettingsScopeMeta[]
}

// Feature scopes come from scope metadata's feature field; admin scopes are
// the rest. Managed workspaces and danger render separated.
export function visibleScopeGroups(facts: SettingsFacts): ScopeGroups {
  const scopes = visibleScopes(facts)
  return {
    feature: scopes.filter((scope) => scope.feature !== undefined),
    admin: scopes.filter(
      (scope) => scope.feature === undefined && !SEPARATED_SCOPE_IDS.includes(scope.id),
    ),
    separated: scopes.filter((scope) => SEPARATED_SCOPE_IDS.includes(scope.id)),
  }
}

// Hub route when declared, else the first visible non-hidden page, else null.
export function scopeTarget(scopeId: SettingsScopeId, facts: SettingsFacts): WorkspaceRoutePath | null {
  const scope = settingsScopeById[scopeId]
  if (!scope) return null
  const pages = visiblePages(facts, scopeId)
  if (pages.length === 0) return null
  return scope.path ?? pages[0].path
}

function patternSegments(pattern: string): string[] {
  return pattern.split('/').filter(Boolean)
}

function pathnameSegments(pathname: string): string[] {
  return pathname.split('/').filter(Boolean)
}

function segmentsMatch(pattern: string[], path: string[], prefix: boolean): boolean {
  if (prefix ? path.length < pattern.length : path.length !== pattern.length) return false
  return pattern.every((segment, index) =>
    segment.startsWith('$') ? path[index].length > 0 : segment === path[index],
  )
}

export function matchesRoutePattern(pattern: string, pathname: string): boolean {
  return segmentsMatch(patternSegments(pattern), pathnameSegments(pathname), false)
}

export function matchesRoutePrefix(pattern: string, pathname: string): boolean {
  return segmentsMatch(patternSegments(pattern), pathnameSegments(pathname), true)
}

function longestMatch<T extends { path: string }>(candidates: readonly T[], pathname: string): T | undefined {
  let best: T | undefined
  let bestLength = -1
  for (const candidate of candidates) {
    if (!matchesRoutePrefix(candidate.path, pathname)) continue
    const length = patternSegments(candidate.path).length
    if (length > bestLength) {
      best = candidate
      bestLength = length
    }
  }
  return best
}

export interface ActiveSettings {
  scope: SettingsScopeId | null
  page: SettingsPageMeta | null
}

// Longest prefix over scope hub paths and every scope page path (including
// hidden detail pages) picks the active scope; visible pages pick the active
// nav/tab page.
export function activeSettings(pathname: string): ActiveSettings {
  const scopeCandidates: { path: string; scope: SettingsScopeId }[] = [
    ...settingsScopes.flatMap((scope) => (scope.path ? [{ path: scope.path, scope: scope.id }] : [])),
    ...settingsPages.map((page) => ({ path: page.path, scope: page.scope })),
  ]
  const scope = longestMatch(scopeCandidates, pathname)?.scope ?? null
  const visiblePage = longestMatch(settingsPages.filter((page) => !page.hidden), pathname) ?? null
  return { scope, page: visiblePage }
}

export function settingsPageForPath(pathname: string): SettingsPageMeta | undefined {
  return settingsPages.find((page) => matchesRoutePattern(page.path, pathname))
}

export function settingsScopeForPath(pathname: string): SettingsScopeMeta | undefined {
  return settingsScopes.find((scope) => scope.path && matchesRoutePattern(scope.path, pathname))
}
