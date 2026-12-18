import { Badge } from '../../../components/ui/badge'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import type { WorkspaceHome } from '../../../server/private-ui-types'
import { workspaceHomeOptions, type WorkspaceHomeView } from '../../../server/workspace-home'
import { withCommonLabels, useLabels, useLocale } from '../../../lib/locale'
import { parseRouteId } from '../../../lib/route-id'
import { RoutePending, InvalidIdScreen } from '../../../lib/route-boundaries'
import { headingPageClass, headingSectionClass } from '../../../lib/table-classes'
import { formatNumber } from '../../../lib/format'
import { OnboardingChecklist } from '../../../components/OnboardingChecklist'
import {
  HomeHero,
  HomeStats,
  NextUpCard,
  StoryRows,
  type HomeDashboardLabels,
} from '../../../components/dashboard/HomeDashboard'
import { cn } from '../../../lib/utils'

const rootApi = getRouteApi('__root__')


const LABELS = withCommonLabels({
  dueTitle: 'Due actions', dueToday: 'Due today', overdue: 'Overdue',
  noDue: 'No due or overdue actions.', actionsUnavailable: 'Actions are not available with your permissions.',
  stagesTitle: 'Open stages', noStages: 'No open engagements.', stagesUnavailable: 'Stage counts are not available with your permissions.',
  activityTitle: 'Recent activity', noActivity: 'No recent activity.',
  activityUnavailable: 'Recent activity is not available with your permissions.',
  shortcuts: 'Shortcuts', clients: 'Clients', engagements: 'Engagements', actionQueue: 'Action queue',
  highestPriority: 'Highest priority',  signedOut: 'Sign in to view this workspace.',  moved: 'moved to', engagementsCount: 'open engagements',
  onboardingTitle: 'Get started', onboardingDescription: 'New here? Set up your workspace in three steps.',
  onboardingCreateClient: 'Create your first client', onboardingCreateEngagement: 'Create your first engagement',
  onboardingRecordEntry: 'Record your first entry', onboardingProgress: '{done} of {total} done', onboardingDismiss: 'Dismiss',
  greetingMorning: 'Good morning', greetingAfternoon: 'Good afternoon', greetingEvening: 'Good evening',
  glanceTitle: 'Today at a glance', openEngagements: 'Open engagements', moneyThisMonth: 'Money this month',
  files: 'Files', notAvailable: 'Not available', viewSchedule: 'View schedule', viewMoney: 'View money',
  nextUpTitle: 'Next up', createEngagementCta: 'Create engagement',
  nextUpEmptyDesc: 'Start by creating an engagement to track your work.',
  actionAddClient: 'Add your first client', actionAddClientDesc: 'Clients hold your engagements and history.',
  actionRecordEntryDesc: 'Income and expenses in one place.',
  actionUploadFile: 'Upload your first file', actionUploadFileDesc: 'Keep documents next to your work.',
}, {
  dueTitle: 'Acciones por vencer', dueToday: 'Por vencer hoy', overdue: 'Vencida',
  noDue: 'No hay acciones por vencer.', actionsUnavailable: 'Las acciones no están disponibles con tus permisos.',
  stagesTitle: 'Etapas abiertas', noStages: 'No hay compromisos abiertos.', stagesUnavailable: 'Los conteos por etapa no están disponibles con tus permisos.',
  activityTitle: 'Actividad reciente', noActivity: 'Sin actividad reciente.',
  activityUnavailable: 'La actividad reciente no está disponible con tus permisos.',
  shortcuts: 'Accesos directos', clients: 'Clientes', engagements: 'Compromisos', actionQueue: 'Cola de acciones',
  highestPriority: 'Mayor prioridad',  signedOut: 'Inicia sesión para ver este espacio de trabajo.',  moved: 'se movió a', engagementsCount: 'compromisos abiertos',
  onboardingTitle: 'Primeros pasos', onboardingDescription: '¿Eres nuevo aquí? Configura tu espacio de trabajo en tres pasos.',
  onboardingCreateClient: 'Crea tu primer cliente', onboardingCreateEngagement: 'Crea tu primer compromiso',
  onboardingRecordEntry: 'Registra tu primera entrada', onboardingProgress: '{done} de {total} listo', onboardingDismiss: 'Descartar',
  greetingMorning: 'Buenos días', greetingAfternoon: 'Buenas tardes', greetingEvening: 'Buenas noches',
  glanceTitle: 'Hoy de un vistazo', openEngagements: 'Compromisos abiertos', moneyThisMonth: 'Dinero este mes',
  files: 'Archivos', notAvailable: 'No disponible', viewSchedule: 'Ver agenda', viewMoney: 'Ver dinero',
  nextUpTitle: 'A continuación', createEngagementCta: 'Crear compromiso',
  nextUpEmptyDesc: 'Empieza creando un compromiso para seguir tu trabajo.',
  actionAddClient: 'Agrega tu primer cliente', actionAddClientDesc: 'Los clientes guardan tus compromisos e historial.',
  actionRecordEntryDesc: 'Ingresos y gastos en un solo lugar.',
  actionUploadFile: 'Sube tu primer archivo', actionUploadFileDesc: 'Guarda documentos junto a tu trabajo.',
})


// ROUTER-16 pattern (audit/catalog/transactions): outlet-local skeleton;
// the root AppShell chrome stays mounted while this route settles.

export const Route = createFileRoute('/workspaces/$workspaceId/')({
  pendingComponent: RoutePending,
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: workspace home is critical page data, so await (no .catch
    // noop); a failed load propagates to the error boundary as before.
    return context.queryClient.query(workspaceHomeOptions({ workspaceId }))
  },
  component: WorkspaceHomePage,
})

function WorkspaceHomePage() {
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10: useSuspenseQuery has no `enabled`, so the invalid-id guard
  // renders here, before any loader-dependent render, instead of querying.
  // The loader still early-returns the same 'denied' for invalid ids
  // (untouched), so InvalidIdScreen shows exactly today's denied screen.
  // Valid ids render via the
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
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <WorkspaceHomeSuspense workspaceId={routeWorkspaceId} />
}

function WorkspaceHomeSuspense({ workspaceId }: { workspaceId: number }) {
  const { data } = useSuspenseQuery(workspaceHomeOptions({ workspaceId }))
  return <WorkspaceHomeContent data={data} />
}

function WorkspaceHomeContent({ data }: { data: WorkspaceHomeView }) {
  const labels = useLabels(LABELS)
  const locale = useLocale()
  const rootData = rootApi.useLoaderData()

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="underline underline-offset-2" to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }

  const home: WorkspaceHome = data.home
  const permissions = new Set(home.permissions)
  const base = `/workspaces/${home.workspaceId}`
  const shortcuts = [
    permissions.has('clients:read') ? { href: `${base}/clients`, label: labels.clients! } : null,
    permissions.has('engagements:read') ? { href: `${base}/engagements`, label: labels.engagements! } : null,
    permissions.has('engagements:read') ? { href: `${base}/engagements/actions`, label: labels.actionQueue! } : null,
  ].filter((item): item is { href: string; label: string } => item !== null)

  const dashLabels: HomeDashboardLabels = {
    greetingMorning: labels.greetingMorning!,
    greetingAfternoon: labels.greetingAfternoon!,
    greetingEvening: labels.greetingEvening!,
    glanceTitle: labels.glanceTitle!,
    clients: labels.clients!,
    openEngagements: labels.openEngagements!,
    moneyThisMonth: labels.moneyThisMonth!,
    files: labels.files!,
    notAvailable: labels.notAvailable!,
    viewSchedule: labels.viewSchedule!,
    viewMoney: labels.viewMoney!,
    nextUpTitle: labels.nextUpTitle!,
    createFirstEngagement: labels.onboardingCreateEngagement!,
    createEngagementCta: labels.createEngagementCta!,
    nextUpEmptyDesc: labels.nextUpEmptyDesc!,
    overdue: labels.overdue!,
    dueToday: labels.dueToday!,
    moved: labels.moved!,
    activityTitle: labels.activityTitle!,
    noActivity: labels.noActivity!,
    actionAddClient: labels.actionAddClient!,
    actionAddClientDesc: labels.actionAddClientDesc!,
    actionRecordEntry: labels.onboardingRecordEntry!,
    actionRecordEntryDesc: labels.actionRecordEntryDesc!,
    actionUploadFile: labels.actionUploadFile!,
    actionUploadFileDesc: labels.actionUploadFileDesc!,
  }
  // Open count: home stages are open-kind only; their counts are non-null
  // exactly when both reads were granted. Any null/missing stage = unknown.
  const openEngagementCount =
    home.stagesAvailable && home.stages.length > 0 && home.stages.every((stage) => stage.count !== null)
      ? home.stages.reduce((sum, stage) => sum + (stage.count ?? 0), 0)
      : null
  const displayName = rootData?.shell?.user.displayName?.trim() ?? ''
  const firstName = displayName ? displayName.split(/\s+/)[0]! : home.workspaceName || labels.home!
  const summaryParts = [
    data.clientCount !== null
      ? `${formatNumber(data.clientCount, locale)} ${labels.clients!.toLowerCase()}`
      : null,
    openEngagementCount !== null
      ? `${formatNumber(openEngagementCount, locale)} ${labels.openEngagements!.toLowerCase()}`
      : null,
    home.actionsAvailable && home.overdueCount > 0
      ? `${formatNumber(home.overdueCount, locale)} ${labels.overdue!.toLowerCase()}`
      : null,
  ].filter((part): part is string => part !== null)
  const showStoryActions =
    home.activity.length === 0 &&
    (data.clientCount === 0 || data.engagementCount === 0 || data.fileCount === 0)

  return (
    <div className="flex flex-col gap-8">
      <HomeHero
        workspaceName={home.workspaceName || labels.home!}
        firstName={firstName}
        summaryParts={summaryParts}
        base={base}
        locale={locale}
        labels={dashLabels}
      />

      <section aria-labelledby="home-glance">
        <div className="flex items-baseline justify-between gap-4">
          <h2 id="home-glance" className={headingSectionClass}>{labels.glanceTitle}</h2>
          {data.moneyMonth ? (
            <p className="shrink-0 text-sm text-muted-foreground">{data.moneyMonth.currency}</p>
          ) : null}
        </div>
        <div className="mt-3">
          <HomeStats
            clientCount={data.clientCount}
            openEngagementCount={openEngagementCount}
            moneyMonth={data.moneyMonth}
            fileCount={data.fileCount}
            locale={locale}
            labels={dashLabels}
          />
        </div>
      </section>

      <NextUpCard
        booking={data.nextBooking}
        dueAction={data.nextBooking ? null : (home.dueActions[0] ?? null)}
        base={base}
        labels={dashLabels}
      />

      <StoryRows
        activity={home.activity}
        activityAvailable={home.activityAvailable}
        base={base}
        locale={locale}
        showActions={showStoryActions}
        labels={dashLabels}
      />

      <section aria-labelledby="home-due-actions">
        <h2 id="home-due-actions" className={headingSectionClass}>{labels.dueTitle}</h2>
        {!home.actionsAvailable ? (
          <p className="mt-2 text-sm text-muted-foreground">{labels.actionsUnavailable}</p>
        ) : home.dueActions.length === 0 ? (
          <p className="mt-2 text-sm text-muted-foreground">{labels.noDue}</p>
        ) : (
          <ul className="mt-3 flex flex-col gap-2">
            {home.dueActions.map((action, index) => {
              const engagementHref: string = `${base}/engagements/${action.engagementId}`
              return (
              <li
                key={`${action.engagementId}-${action.dueDate}-${index}`}
                className={cn('rounded-2xl border border-border bg-background p-3', index === 0 && 'border-l-4 border-l-warning')}

              >
                {index === 0 ? <span className="sr-only">{labels.highestPriority}</span> : null}
                <p className="font-medium">
                  <Link className="no-underline hover:underline" to={engagementHref}>{action.text}</Link>
                </p>
                <p className="mt-1 text-sm">
                  <span className={action.overdue ? 'font-semibold text-destructive' : 'font-medium'}>
                    {action.overdue ? `${labels.overdue} · ${action.dueDate}` : `${labels.dueToday} · ${action.dueDate}`}
                  </span>
                  <span className="text-muted-foreground"> — {action.engagementName} · {action.clientName}</span>
                </p>
              </li>
              )
            })}
          </ul>
        )}
      </section>

      <section aria-labelledby="home-stages">
        <h2 id="home-stages" className={headingSectionClass}>{labels.stagesTitle}</h2>
        {!home.stagesAvailable ? (
          <p className="mt-2 text-sm text-muted-foreground">{labels.stagesUnavailable}</p>
        ) : home.stages.length === 0 ? (
          <p className="mt-2 text-sm text-muted-foreground">{labels.noStages}</p>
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
          <h2 className={headingSectionClass}>{labels.shortcuts}</h2>
          <ul className="mt-2 flex w-full max-w-xs flex-col rounded-2xl bg-background p-2">
            {shortcuts.map((item) => (
              <li key={item.href}>
                <Link className="block rounded-lg px-4 py-2 hover:bg-muted focus-visible:bg-muted" to={item.href}>{item.label}</Link>
              </li>
            ))}
          </ul>
        </nav>
      ) : null}

      {data.clientCount === 0 && data.engagementCount === 0 ? (
        <OnboardingChecklist
          workspaceId={home.workspaceId}
          labels={{
            title: labels.onboardingTitle!,
            description: labels.onboardingDescription!,
            createClient: labels.onboardingCreateClient!,
            createEngagement: labels.onboardingCreateEngagement!,
            recordEntry: labels.onboardingRecordEntry!,
            progress: labels.onboardingProgress!,
            dismiss: labels.onboardingDismiss!,
          }}
        />
      ) : null}
    </div>
  )
}
