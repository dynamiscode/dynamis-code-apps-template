import { Badge } from '../../../components/ui/badge'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import type { HomeActivity, WorkspaceHome } from '../../../server/private-ui-types'
import { workspaceHomeOptions, type WorkspaceHomeView } from '../../../server/workspace-home'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    dueTitle: 'Due actions', dueToday: 'Due today', overdue: 'Overdue',
    noDue: 'No due or overdue actions.', actionsUnavailable: 'Actions are not available with your permissions.',
    stagesTitle: 'Open stages', noStages: 'No open engagements.', stagesUnavailable: 'Stage counts are not available with your permissions.',
    activityTitle: 'Recent activity', noActivity: 'No recent activity.',
    activityUnavailable: 'Recent activity is not available with your permissions.',
    shortcuts: 'Shortcuts', clients: 'Clients', engagements: 'Engagements', actionQueue: 'Action queue',
    highestPriority: 'Highest priority', denied: 'Workspace not available',
    deniedBody: 'This workspace is not available with your current permissions.',
    signedOut: 'Sign in to view this workspace.', home: 'Home',
    moved: 'moved to', engagementsCount: 'open engagements',
  },
  es: {
    dueTitle: 'Acciones por vencer', dueToday: 'Por vencer hoy', overdue: 'Vencida',
    noDue: 'No hay acciones por vencer.', actionsUnavailable: 'Las acciones no están disponibles con tus permisos.',
    stagesTitle: 'Etapas abiertas', noStages: 'No hay compromisos abiertos.', stagesUnavailable: 'Los conteos por etapa no están disponibles con tus permisos.',
    activityTitle: 'Actividad reciente', noActivity: 'Sin actividad reciente.',
    activityUnavailable: 'La actividad reciente no está disponible con tus permisos.',
    shortcuts: 'Accesos directos', clients: 'Clientes', engagements: 'Compromisos', actionQueue: 'Cola de acciones',
    highestPriority: 'Mayor prioridad', denied: 'Espacio de trabajo no disponible',
    deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    signedOut: 'Inicia sesión para ver este espacio de trabajo.', home: 'Inicio',
    moved: 'se movió a', engagementsCount: 'compromisos abiertos',
  },
}

const rootApi = getRouteApi('__root__')

// ROUTER-16 pattern (audit/catalog/transactions): outlet-local skeleton;
// the root AppShell chrome stays mounted while this route settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/workspaces/$workspaceId/')({
  pendingComponent: RoutePending,
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-17: workspace home is critical page data, so await (no .catch
    // noop); a failed load propagates to the error boundary as before.
    return context.queryClient.query(workspaceHomeOptions({ workspaceId }))
  },
  component: WorkspaceHomePage,
})

function activityText(event: HomeActivity, labels: Record<string, string>): string {
  if (event.kind === 'engagement_move') {
    return `${event.engagementName} ${labels.moved!} ${event.toStageName}`
  }
  return event.text
}

function WorkspaceHomePage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  // QUERY-10: useSuspenseQuery has no `enabled`, so the invalid-id case
  // (never prefetched by the loader) branches to the loader-provided
  // denied view here instead of querying. Valid ids render via the
  // suspense child below, whose options the loader already prefetched
  // awaited through queryClient.query: on SSR the dehydrated cache entry
  // is present before hydration and on client navigation the loader
  // awaits the same entry before this component commits, so the suspense
  // read resolves synchronously in both paths (no hydration suspend, no
  // mismatch; select derives the identical view on server and client).
  // signed-out/denied arrive as resolved values, not thrown errors, so
  // they keep their existing fallback renders in WorkspaceHomeContent;
  // only a failed load throws, to the same error boundary as before.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <WorkspaceHomeContent data={loaderData} />
  }
  return <WorkspaceHomeSuspense workspaceId={routeWorkspaceId} />
}

function WorkspaceHomeSuspense({ workspaceId }: { workspaceId: number }) {
  const { data } = useSuspenseQuery(workspaceHomeOptions({ workspaceId }))
  return <WorkspaceHomeContent data={data} />
}

function WorkspaceHomeContent({ data }: { data: WorkspaceHomeView }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="underline underline-offset-2" to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const home: WorkspaceHome = data.home
  const permissions = new Set(home.permissions)
  const base = `/workspaces/${home.workspaceId}`
  const shortcuts = [
    permissions.has('clients:read') ? { href: `${base}/clients`, label: labels.clients! } : null,
    permissions.has('engagements:read') ? { href: `${base}/engagements`, label: labels.engagements! } : null,
    permissions.has('engagements:read') ? { href: `${base}/engagements/actions`, label: labels.actionQueue! } : null,
  ].filter((item): item is { href: string; label: string } => item !== null)

  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-bold">{home.workspaceName || labels.home}</h1>
        {home.actionsAvailable ? (
          <p className="mt-1 text-sm tabular-nums">
            {home.overdueCount} {labels.overdue!.toLowerCase()} · {home.todayCount} {labels.dueToday!.toLowerCase()}
          </p>
        ) : null}
      </header>

      <section aria-labelledby="home-due-actions">
        <h2 id="home-due-actions" className="text-lg font-semibold">{labels.dueTitle}</h2>
        {!home.actionsAvailable ? (
          <p className="mt-2 text-sm opacity-80">{labels.actionsUnavailable}</p>
        ) : home.dueActions.length === 0 ? (
          <p className="mt-2 text-sm opacity-80">{labels.noDue}</p>
        ) : (
          <ul className="mt-3 flex flex-col gap-2">
            {home.dueActions.map((action, index) => {
              const engagementHref: string = `${base}/engagements/${action.engagementId}`
              return (
              <li
                key={`${action.engagementId}-${action.dueDate}-${index}`}
                className={`rounded-2xl border border-border bg-background p-3 ${index === 0 ? 'border-l-4 border-l-warning' : ''}`}
              >
                {index === 0 ? <span className="sr-only">{labels.highestPriority}</span> : null}
                <p className="font-medium">
                  <Link className="no-underline hover:underline" to={engagementHref}>{action.text}</Link>
                </p>
                <p className="mt-1 text-sm">
                  <span className={action.overdue ? 'font-semibold text-destructive' : 'font-medium'}>
                    {action.overdue ? `${labels.overdue} · ${action.dueDate}` : `${labels.dueToday} · ${action.dueDate}`}
                  </span>
                  <span className="opacity-80"> — {action.engagementName} · {action.clientName}</span>
                </p>
              </li>
              )
            })}
          </ul>
        )}
      </section>

      <section aria-labelledby="home-stages">
        <h2 id="home-stages" className="text-lg font-semibold">{labels.stagesTitle}</h2>
        {!home.stagesAvailable ? (
          <p className="mt-2 text-sm opacity-80">{labels.stagesUnavailable}</p>
        ) : home.stages.length === 0 ? (
          <p className="mt-2 text-sm opacity-80">{labels.noStages}</p>
        ) : (
          <ul className="mt-3 flex flex-wrap gap-2">
            {home.stages.map((stage) => (
              <li key={stage.id}>
                <Link to="/workspaces/$workspaceId/engagements" params={{ workspaceId: String(home.workspaceId) }}><Badge variant="outline" className="gap-2 p-3 tabular-nums">
                  {stage.name}
                  {stage.count !== null ? <strong>{stage.count}</strong> : null}
                  <span className="sr-only">{labels.engagementsCount}</span>
                </Badge></Link>
              </li>
            ))}
          </ul>
        )}
      </section>

      {shortcuts.length > 0 ? (
        <nav aria-label={labels.shortcuts}>
          <h2 className="text-lg font-semibold">{labels.shortcuts}</h2>
          <ul className="mt-2 flex w-full max-w-xs flex-col rounded-2xl bg-background p-2">
            {shortcuts.map((item) => (
              <li key={item.href}>
                <Link className="block rounded-lg px-4 py-2 hover:bg-muted focus-visible:bg-muted" to={item.href}>{item.label}</Link>
              </li>
            ))}
          </ul>
        </nav>
      ) : null}

      <section aria-labelledby="home-activity">
        <h2 id="home-activity" className="text-lg font-semibold">{labels.activityTitle}</h2>
        {!home.activityAvailable ? (
          <p className="mt-2 text-sm opacity-80">{labels.activityUnavailable}</p>
        ) : home.activity.length === 0 ? (
          <p className="mt-2 text-sm opacity-80">{labels.noActivity}</p>
        ) : (
          <ul className="mt-3 flex flex-col gap-2">
            {home.activity.map((event, index) => {
              const text = activityText(event, labels)
              const href = event.engagementId
                ? `${base}/engagements/${event.engagementId}`
                : event.clientId
                  ? `${base}/clients/${event.clientId}`
                  : base
              return (
                <li key={`${event.kind}-${event.createdAt}-${index}`} className="text-sm">
                  <Link className="no-underline hover:underline" to={href}>{text}</Link>
                  <span className="opacity-80"> — {event.clientName}</span>{' '}
                  <time className="opacity-70 tabular-nums" dateTime={event.createdAt}>{event.createdAt.slice(0, 10)}</time>
                </li>
              )
            })}
          </ul>
        )}
      </section>
    </div>
  )
}
