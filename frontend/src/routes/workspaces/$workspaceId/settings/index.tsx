import { useState } from 'react'
import { createFileRoute, Link, useRouterState } from '@tanstack/react-router'
import { RoutePending, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { parseRouteId } from '../../../../lib/route-id'
import { withCommonLabels, useLabels, useLocale } from '../../../../lib/locale'
import { useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { workspaceSettingsOptions } from '../../../../server/workspace-settings'
import { headingPageClass, headingSectionClass, textLinkClass, MUTED_TEXT } from '../../../../lib/table-classes'
import { BrandMarkIcon } from '../../../../components/BrandMark'
import { Building2 } from 'lucide-react'
import { activeSettings, factsFromWorkspace, scopeTarget, visiblePages, visibleScopeGroups } from '../../../../settings/facts'
import { SettingsIcon } from '../../../../settings/icons'
import { SettingsLink } from '../../../../settings/SettingsLink'

const LABELS = withCommonLabels({
    findSetting: 'Find a setting', noMatches: 'No matching settings.', ai: 'AI', expenseCategories: 'Expense categories', paymentMethods: 'Payment methods', filesExport: 'File export', intakeEmailAuthority: 'Intake email permissions', reminderAuthority: 'Reminder permissions',
  title: 'Workspace settings', settings: 'Settings',    signedOut: 'Sign in to view workspace settings.',
    areaAvailable: 'settings area available', areasAvailable: 'settings areas available',
    empty: 'No settings sections are available with your current permissions.',
    owner: 'Owner', admin: 'Admin', member: 'Member', viewer: 'Viewer',
}, {
    findSetting: 'Buscar un ajuste', noMatches: 'Ningún ajuste coincide.', ai: 'Inteligencia artificial', expenseCategories: 'Categorías de gastos', paymentMethods: 'Métodos de pago', filesExport: 'Exportar archivos', intakeEmailAuthority: 'Permisos de correo de admisión', reminderAuthority: 'Permisos de recordatorios',
  title: 'Configuración del espacio de trabajo', settings: 'Configuración',    signedOut: 'Inicia sesión para ver la configuración del espacio de trabajo.',
    areaAvailable: 'área de configuración disponible', areasAvailable: 'áreas de configuración disponibles',
    empty: 'No hay secciones de configuración disponibles con tus permisos actuales.',
    owner: 'Propietario', admin: 'Administrador', member: 'Miembro', viewer: 'Visualizador',
  })

// Cards are peer scope choices linking to scopeTarget (hub when declared,
// else first visible page); managed workspaces and the danger zone render
// below as separated sections, not peer cards.

export const Route = createFileRoute('/workspaces/$workspaceId/settings/')({
  loader: async ({ params, context }: { params: { workspaceId: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: critical page data, await (no .catch noop); failure propagates to error boundary as before.
    return context.queryClient.query(workspaceSettingsOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  component: WorkspaceSettingsPage,
})

function WorkspaceSettingsPage() {
  const { workspaceId: workspaceIdParam } = Route.useParams()
  const routeWorkspaceId = Number(workspaceIdParam)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids
  // render via WorkspaceSettingsContent, whose options the loader already
  // prefetched through queryClient.query.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <WorkspaceSettingsContent workspaceIdNum={routeWorkspaceId} />
}

function WorkspaceSettingsContent({ workspaceIdNum }: { workspaceIdNum: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited), so SSR dehydrated entry /
  // client-nav loader await resolve synchronously at commit; any cold
  // suspend is covered by pendingComponent inside the shell.
  // signed-out arrives here as a resolved value (loader does not redirect
  // on this route) and keeps its render below, unchanged.
  const { data } = useSuspenseQuery(workspaceSettingsOptions({ workspaceId: workspaceIdNum }))
  const labels = useLabels(LABELS)
  const locale = useLocale()
  const [query, setQuery] = useState('')
  const normalize = (value: string) => value.toLocaleLowerCase(locale).normalize('NFD').replace(/\p{M}/gu, '')
  const term = normalize(query.trim())
  const pathname = useRouterState({ select: (state) => state.location.pathname })

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className={textLinkClass} to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }

  const landing = data
  const facts = factsFromWorkspace(landing)
  const workspaceId = String(landing.workspaceId)
  const groups = visibleScopeGroups(facts)
  const terminology = locale === 'es' ? 'Terminología' : 'Terminology'
  const showTerminology = term && facts.permissions.has('workspace:update') &&
    [terminology, locale === 'es' ? 'etiquetas de gestión' : 'work item labels'].some(alias => normalize(alias).includes(term))
  const pageMatches = (scope: (typeof groups.feature)[number]) =>
    visiblePages(facts, scope.id).filter(page =>
      normalize(page.label[locale]).includes(term) || (page.id === 'general' && showTerminology))
  const matches = (scope: (typeof groups.feature)[number]) =>
    !term || [scope.label[locale], scope.job?.[locale]].some(text => text && normalize(text).includes(term)) ||
    pageMatches(scope).length > 0
  const cards = [...groups.feature, ...groups.admin].filter(matches)
  const separated = groups.separated.filter(matches)
  const active = activeSettings(pathname)
  const roleLabel = labels[landing.role]
  const groupCount = cards.length + separated.length

  return (
    <div className="flex flex-col gap-8">
      <section>
        <div className="flex flex-col gap-1">
          <p className="flex items-center gap-2 text-sm font-medium text-muted-foreground">
            <Building2 size={16} aria-hidden />
            {landing.workspaceName}
          </p>
          <h1 className={headingPageClass}>
            {labels.title}
          </h1>
          <p className="max-w-xl text-sm text-muted-foreground">
            {groupCount} {groupCount === 1 ? labels.areaAvailable : labels.areasAvailable}
            {roleLabel ? ` · ${roleLabel}` : null}
          </p>
        </div>
      </section>

      <input type="search" value={query} onChange={(event) => setQuery(event.target.value)}
        aria-label={labels.findSetting} placeholder={labels.findSetting}
        className="min-h-11 w-full max-w-md rounded-md border border-input bg-background px-3" />
      {cards.length === 0 && separated.length === 0 ? (
        <p className={MUTED_TEXT} role="status">{term ? labels.noMatches : labels.empty}</p>
      ) : (
        <>
          <div className="grid gap-4 sm:grid-cols-2">
            {cards.map((scope) => {
              const target = scopeTarget(scope.id, facts)
              if (!target) return null
              const activeScope = active.scope === scope.id
              return (
                <section key={scope.id} aria-labelledby={`settings-${scope.id}`} className="rounded-2xl border bg-background p-4">
                  <div className="flex items-start gap-3">
                    <span aria-hidden="true" className="flex h-12 w-12 shrink-0 items-center justify-center rounded-lg bg-muted text-primary">
                      <SettingsIcon iconKey={scope.icon ?? scope.id} size={32} className="shrink-0" />
                    </span>
                    <div className="min-w-0">
                      <h2 id={`settings-${scope.id}`} className={headingSectionClass}>
                        <SettingsLink
                          workspaceId={workspaceId}
                          path={target}
                          activeOptions={{ exact: true }}
                          aria-current={activeScope ? 'page' : undefined}
                          className={activeScope ? 'font-semibold underline' : undefined}
                        >
                          {scope.label[locale]}
                        </SettingsLink>
                      </h2>
                      {scope.job ? <p className="mt-1 text-sm text-muted-foreground">{scope.job[locale]}</p> : null}
                      {term && pageMatches(scope).map(page => {
                        const terms = page.id === 'general' && showTerminology
                        return (
                          <SettingsLink key={page.id} workspaceId={workspaceId} path={page.path}
                            hash={terms ? 'terminology' : undefined} className="flex min-h-11 items-center underline underline-offset-4">
                            {terms ? terminology : page.label[locale]}
                          </SettingsLink>
                        )
                      })}
                    </div>
                  </div>
                </section>
              )
            })}
          </div>

          {separated.map((scope) => (
            <section key={scope.id} aria-labelledby={`settings-separated-${scope.id}`} className="border-t pt-4">
              <h2 id={`settings-separated-${scope.id}`} className={headingSectionClass}>{scope.label[locale]}</h2>
              <nav aria-label={scope.label[locale]} className="mt-2">
                <ul className="flex flex-col [&_a]:block [&_a]:rounded-lg [&_a]:px-4 [&_a]:py-2 [&_a:hover]:bg-muted [&_a:focus-visible]:outline [&_a:focus-visible]:outline-2 w-full max-w-md">
                  {visiblePages(facts, scope.id).map((page) => {
                    const activePage = active.page?.id === page.id
                    return (
                      <li key={page.id}>
                        <SettingsLink
                          workspaceId={workspaceId}
                          path={page.path}
                          activeOptions={{ exact: true }}
                          aria-current={activePage ? 'page' : undefined}
                          className={activePage ? 'font-semibold underline' : undefined}
                        >
                          {page.label[locale]}
                        </SettingsLink>
                      </li>
                    )
                  })}
                </ul>
              </nav>
            </section>
          ))}
        </>
      )}
    </div>
  )
}
