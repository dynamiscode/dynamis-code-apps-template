import { getRouteApi, useRouterState } from '@tanstack/react-router'
import { createLabels, useLabels, useLocale } from '../lib/locale'
import { navHeadingClass, navListClass, navSectionClass } from '../lib/table-classes'
import { ArrowLeft, Settings, TriangleAlert } from 'lucide-react'
import { cn } from '../lib/utils'
import { focusRingClass } from './ui/class-names'
import { activeSettings, factsFromWorkspace, scopeTarget, visiblePages, visibleScopeGroups } from '../settings/facts'
import { SettingsIcon } from '../settings/icons'
import { SettingsLink } from '../settings/SettingsLink'
import type { SettingsScopeMeta } from '../settings/types'

const rootApi = getRouteApi('__root__')

const LABELS = createLabels({
  settingsNav: 'Workspace settings navigation', settings: 'Settings', backToWorkspace: 'Back to workspace',
  dangerNote: 'Irreversible actions, owners only.',
}, {
  settingsNav: 'Navegación de configuración del espacio de trabajo', settings: 'Configuración', backToWorkspace: 'Volver al espacio de trabajo',
  dangerNote: 'Acciones irreversibles, solo para propietarios.',
})

const linkClass = (active: boolean, danger = false) =>
  cn(
    'flex min-h-11 items-center gap-2 rounded-md px-3 text-sm hover:bg-accent hover:text-accent-foreground focus-visible:outline-none',
    focusRingClass,
    danger && 'font-medium text-destructive hover:bg-destructive/10 hover:text-destructive',
    active && (danger ? 'bg-destructive/10 font-semibold text-destructive' : 'bg-accent font-semibold text-accent-foreground'),
  )

export function SettingsNav({ workspaceId, onSelect, variant = 'sidebar' }: { workspaceId: string; onSelect?: () => void; variant?: 'sidebar' | 'compact' }) {
  const labels = useLabels(LABELS)
  const locale = useLocale()
  const shell = rootApi.useLoaderData()?.shell
  const pathname = useRouterState({ select: (state) => state.location.pathname })
  const current = shell?.currentWorkspace
  if (!current || String(current.id) !== workspaceId) return null

  const facts = factsFromWorkspace(current)
  const settingsHref = `/workspaces/${workspaceId}/settings`
  const active = activeSettings(pathname)
  const groups = visibleScopeGroups(facts)
  const orderedScopes = [...groups.feature, ...groups.admin, ...groups.separated]
  const pagesByScope = new Map(orderedScopes.map((scope) => [scope.id, visiblePages(facts, scope.id)]))

  const backToWorkspace = (className?: string) => (
    <SettingsLink
      workspaceId={workspaceId}
      path="/workspaces/$workspaceId"
      activeOptions={{ exact: true }}
      onClick={onSelect}
      className={cn(linkClass(false), 'font-medium', className)}
    >
      <ArrowLeft size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />{labels.backToWorkspace}
    </SettingsLink>
  )

  const overview = () => (
    <SettingsLink
      workspaceId={workspaceId}
      path="/workspaces/$workspaceId/settings"
      activeOptions={{ exact: true }}
      onClick={onSelect}
      aria-current={pathname === settingsHref ? 'page' : undefined}
      className={linkClass(pathname === settingsHref)}
    >
      <Settings size={18} strokeWidth={2} aria-hidden="true" className="shrink-0" />{labels.settings}
    </SettingsLink>
  )

  const renderScope = (scope: SettingsScopeMeta) => {
    const danger = scope.id === 'danger'
    const headingId = `settings-nav-${scope.id}`
    const noteId = `${headingId}-note`
    const pages = pagesByScope.get(scope.id) ?? []
    const hubTarget = scope.path ? scopeTarget(scope.id, facts) : null
    return (
      <section
        key={scope.id}
        aria-labelledby={headingId}
        aria-describedby={danger ? noteId : undefined}
        className={cn(navSectionClass, danger && 'mt-8 border-t-2 border-destructive pt-5')}
      >
        <h2 id={headingId} className={cn(navHeadingClass, danger && 'text-destructive')}>
          {danger && <TriangleAlert size={16} strokeWidth={2} aria-hidden="true" className="mr-1.5 inline-block align-middle" />}
          {hubTarget ? (
            <SettingsLink
              workspaceId={workspaceId}
              path={hubTarget}
              activeOptions={{ exact: true }}
              onClick={onSelect}
              aria-current={active.scope === scope.id && !active.page ? 'page' : undefined}
              className={cn(linkClass(active.scope === scope.id && !active.page, danger), 'inline-flex px-0 hover:bg-transparent')}
            >
              {scope.label[locale]}
            </SettingsLink>
          ) : (
            scope.label[locale]
          )}
        </h2>
        {danger && (
          <p id={noteId} className="mt-1 px-3 text-xs text-muted-foreground">{labels.dangerNote}</p>
        )}
        <ul aria-labelledby={headingId} className={cn('w-full list-none p-0', navListClass)}>
          {pages.map((page) => (
            <li key={page.id}>
              <SettingsLink
                workspaceId={workspaceId}
                path={page.path}
                onClick={onSelect}
                aria-current={active.page?.id === page.id ? 'page' : undefined}
                className={linkClass(active.page?.id === page.id, danger)}
              >
                <SettingsIcon iconKey={page.icon ?? page.id} size={18} />
                {page.label[locale]}
              </SettingsLink>
            </li>
          ))}
        </ul>
      </section>
    )
  }

  // Compact (<lg) row above content: same links/active booleans, flat
  // (no scope headings, so no duplicate heading ids with the sidebar
  // copy). aria-current stays sidebar-only — on mobile the drawer
  // aside is display:none until opened, and when open two visible
  // copies would duplicate aria-current; compact carries visual
  // active styling only.
  if (variant === 'compact') {
    return (
      <nav aria-label={labels.settingsNav}>
        <ul className="flex list-none gap-1 overflow-x-auto p-0">
          <li className="shrink-0">{backToWorkspace()}</li>
          <li>
            <SettingsLink
              workspaceId={workspaceId}
              path="/workspaces/$workspaceId/settings"
              activeOptions={{ exact: true }}
              className={cn(linkClass(pathname === settingsHref), 'shrink-0 whitespace-nowrap')}
            >
              <Settings size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />{labels.settings}
            </SettingsLink>
          </li>
          {orderedScopes.flatMap((scope) => (pagesByScope.get(scope.id) ?? []).map((page) => (
            <li key={page.id}>
              <SettingsLink
                workspaceId={workspaceId}
                path={page.path}
                activeOptions={{ exact: true }}
                className={cn(linkClass(active.page?.id === page.id, scope.id === 'danger'), 'shrink-0 whitespace-nowrap')}
              >
                <SettingsIcon iconKey={page.icon ?? page.id} size={16} />
                {page.label[locale]}
              </SettingsLink>
            </li>
          )))}
        </ul>
      </nav>
    )
  }

  // Rendered inside the AppShell sidebar (/settings/** panel swap):
  // one nav, no second aside/details copy. The shell drawer is the
  // mobile surface.
  return (
    <nav aria-label={labels.settingsNav} className="p-3">
      {backToWorkspace('mb-1')}
      {overview()}
      {orderedScopes.map(renderScope)}
    </nav>
  )
}
