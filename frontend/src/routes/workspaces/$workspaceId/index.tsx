import { Badge } from '../../../components/ui/badge'
import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import type { HomeActivity, WorkspaceHome } from '../../../server/private-ui-types'
import { loadWorkspaceHome } from '../../../server/workspace-home'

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

export const Route = createFileRoute('/workspaces/$workspaceId/')({
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadWorkspaceHome({ data: { workspaceId } })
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
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <a className="underline underline-offset-2" href="/">{labels.home}</a>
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
            {home.dueActions.map((action, index) => (
              <li
                key={`${action.engagementId}-${action.dueDate}-${index}`}
                className={`rounded-2xl border border-base-content/15 bg-background p-3 ${index === 0 ? 'border-l-4 border-l-[#F2B544]' : ''}`}
              >
                {index === 0 ? <span className="sr-only">{labels.highestPriority}</span> : null}
                <p className="font-medium">
                  <a className="no-underline hover:underline" href={`${base}/engagements/${action.engagementId}`}>{action.text}</a>
                </p>
                <p className="mt-1 text-sm">
                  <span className={action.overdue ? 'font-semibold text-destructive' : 'font-medium'}>
                    {action.overdue ? `${labels.overdue} · ${action.dueDate}` : `${labels.dueToday} · ${action.dueDate}`}
                  </span>
                  <span className="opacity-80"> — {action.engagementName} · {action.clientName}</span>
                </p>
              </li>
            ))}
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
                <a href={`${base}/engagements`}><Badge variant="outline" className="gap-2 p-3 tabular-nums">
                  {stage.name}
                  {stage.count !== null ? <strong>{stage.count}</strong> : null}
                  <span className="sr-only">{labels.engagementsCount}</span>
                </Badge></a>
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
                <a className="block rounded-lg px-4 py-2 hover:bg-muted focus-visible:bg-muted" href={item.href}>{item.label}</a>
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
                  <a className="no-underline hover:underline" href={href}>{text}</a>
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
