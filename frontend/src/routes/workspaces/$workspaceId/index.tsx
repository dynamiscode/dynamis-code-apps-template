import { useState } from 'react'
import { Badge } from '../../../components/ui/badge'
import { createFileRoute, defer, getRouteApi, Link } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import type { WorkspaceHome } from '../../../server/private-ui-types'
import {
  loadWorkspaceHomeExtras,
  workspaceHomeOptions,
  type WorkspaceHomeExtrasResult,
  type WorkspaceHomeView,
} from '../../../server/workspace-home'
import { withCommonLabels, useLabels, useLocale } from '../../../lib/locale'
import { parseRouteId } from '../../../lib/route-id'
import { InvalidIdScreen } from '../../../lib/route-boundaries'
import { headingPageClass, headingSectionClass } from '../../../lib/table-classes'
import { formatNumber } from '../../../lib/format'
import { throwSignedOut } from '../../../lib/auth-redirects'
import { normalizeDeferredRedirect } from '../../../lib/deferred-redirect'
import { DeferredSection } from '../../../components/DeferredSection'
import { OnboardingChecklist } from '../../../components/OnboardingChecklist'
import {
  HomeExtrasSkeleton,
  HomeHero,
  HomePending,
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
  loadingHome: 'Loading home…', loadingExtras: 'Loading dashboard details…',
  extrasError: 'Dashboard details could not be loaded.', retry: 'Try again',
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
  loadingHome: 'Cargando inicio…', loadingExtras: 'Cargando detalles del panel…',
  extrasError: 'No se pudieron cargar los detalles del panel.', retry: 'Volver a intentar',
})

function loadDeferredExtras(workspaceId: number): Promise<WorkspaceHomeExtrasResult> {
  return normalizeDeferredRedirect(
    loadWorkspaceHomeExtras({ data: { workspaceId } }).then((result): WorkspaceHomeExtrasResult => {
      if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${workspaceId}` })
      return result
    }),
  )
}

// Outlet-local home-shaped skeleton; the root AppShell chrome stays mounted
// while this route settles.
export function WorkspaceHomePending() {
  const labels = useLabels(LABELS)
  return <HomePending label={labels.loadingHome!} />
}

export const Route = createFileRoute('/workspaces/$workspaceId/')({
  pendingComponent: WorkspaceHomePending,
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) {
      return { status: 'denied' as const, extras: defer(Promise.resolve<WorkspaceHomeExtrasResult>({ status: 'denied' })) }
    }
    // QUERY-17: workspace home is critical page data, so await (no .catch
    // noop); a failed load propagates to the error boundary as before.
    const result = await context.queryClient.query(workspaceHomeOptions({ workspaceId }))
    if (result.status !== 'ok') {
      return { ...result, extras: defer(Promise.resolve<WorkspaceHomeExtrasResult>({ status: 'denied' })) }
    }
    // Extras start only after core succeeds and stream independently; their
    // failure is handled locally by DeferredSection and never hides core home.
    return { ...result, extras: defer(loadDeferredExtras(workspaceId)) }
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
  const loaderData = Route.useLoaderData()
  return <WorkspaceHomeContent data={data} extras={loaderData.extras} />
}

function WorkspaceHomeSummary({
  promise,
  retry,
  coreParts,
  clientsLabel,
  loadingLabel,
  errorMessage,
  retryLabel,
  locale,
}: {
  promise: Promise<WorkspaceHomeExtrasResult>
  retry: () => Promise<WorkspaceHomeExtrasResult>
  coreParts: string[]
  clientsLabel: string
  loadingLabel: string
  errorMessage: string
  retryLabel: string
  locale: string
}) {
  const coreSummary = coreParts.join(' · ')
  return (
    <DeferredSection
      promise={promise}
      retry={retry}
      loadingLabel={loadingLabel}
      errorMessage={errorMessage}
      retryLabel={retryLabel}
      fallback={
        <span>
          {' — '}
          <span role="status" aria-busy="true">
            <span className="sr-only">{loadingLabel}</span>
            <span aria-hidden="true" className="inline-block h-4 w-24 animate-pulse rounded-md bg-white/15 align-middle" />
          </span>
          {coreSummary ? ` · ${coreSummary}` : null}
        </span>
      }
      errorFallback={coreSummary ? <span>{` — ${coreSummary}`}</span> : null}
    >
      {(extrasResult) => {
        const clientCount = extrasResult.status === 'ok' ? extrasResult.data.clientCount : null
        const parts = clientCount !== null
          ? [`${formatNumber(clientCount, locale)} ${clientsLabel.toLowerCase()}`, ...coreParts]
          : coreParts
        return parts.length > 0 ? <span>{` — ${parts.join(' · ')}`}</span> : null
      }}
    </DeferredSection>
  )
}

export function WorkspaceHomeContent({
  data,
  extras,
}: {
  data: WorkspaceHomeView
  extras: Promise<WorkspaceHomeExtrasResult>
}) {
  const labels = useLabels(LABELS)
  const locale = useLocale()
  const rootData = rootApi.useLoaderData()
  const [extrasRetry, setExtrasRetry] = useState<{
    source: Promise<WorkspaceHomeExtrasResult>
    promise: Promise<WorkspaceHomeExtrasResult>
  } | null>(null)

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
    openEngagementCount !== null
      ? `${formatNumber(openEngagementCount, locale)} ${labels.openEngagements!.toLowerCase()}`
      : null,
    home.actionsAvailable && home.overdueCount > 0
      ? `${formatNumber(home.overdueCount, locale)} ${labels.overdue!.toLowerCase()}`
      : null,
  ].filter((part): part is string => part !== null)
  const currentExtras = extrasRetry && extrasRetry.source === extras ? extrasRetry.promise : extras
  const retryExtras = () => {
    const next = loadDeferredExtras(home.workspaceId)
    setExtrasRetry({ source: extras, promise: next })
    return next
  }
  const summary = (
    <WorkspaceHomeSummary
      promise={currentExtras}
      retry={retryExtras}
      coreParts={summaryParts}
      clientsLabel={labels.clients!}
      loadingLabel={labels.loadingExtras!}
      errorMessage={labels.extrasError!}
      retryLabel={labels.retry!}
      locale={locale}
    />
  )
  const storyRows = (showActions: boolean) => (
    <StoryRows
      activity={home.activity}
      activityAvailable={home.activityAvailable}
      base={base}
      locale={locale}
      showActions={showActions}
      labels={dashLabels}
    />
  )

  return (
    <div className="flex flex-col gap-8">
      <HomeHero
        workspaceName={home.workspaceName || labels.home!}
        firstName={firstName}
        summary={summary}
        base={base}
        locale={locale}
        labels={dashLabels}
      />

      <DeferredSection
        promise={currentExtras}
        retry={retryExtras}
        loadingLabel={labels.loadingExtras!}
        errorMessage={labels.extrasError!}
        retryLabel={labels.retry!}
        fallback={<HomeExtrasSkeleton label={labels.loadingExtras!} />}
      >
        {(extrasResult) => {
          const extrasData = extrasResult.status === 'ok' ? extrasResult.data : null
          const clientCount = extrasData?.clientCount ?? null
          const moneyMonth = extrasData?.moneyMonth ?? null
          const fileCount = extrasData?.fileCount ?? null
          const nextBooking = extrasData?.nextBooking ?? null
          return (
            <>
              <section aria-labelledby="home-glance">
                <div className="flex items-baseline justify-between gap-4">
                  <h2 id="home-glance" className={headingSectionClass}>{labels.glanceTitle}</h2>
                  {moneyMonth ? (
                    <p className="shrink-0 text-sm text-muted-foreground">{moneyMonth.currency}</p>
                  ) : null}
                </div>
                <div className="mt-3">
                  <HomeStats
                    clientCount={clientCount}
                    openEngagementCount={openEngagementCount}
                    moneyMonth={moneyMonth}
                    fileCount={fileCount}
                    locale={locale}
                    labels={dashLabels}
                  />
                </div>
              </section>

              <NextUpCard
                booking={nextBooking}
                dueAction={nextBooking ? null : (home.dueActions[0] ?? null)}
                base={base}
                labels={dashLabels}
              />
            </>
          )
        }}
      </DeferredSection>

      {home.activityAvailable && home.activity.length === 0 ? (
        <DeferredSection
          promise={currentExtras}
          retry={retryExtras}
          loadingLabel={labels.loadingExtras!}
          errorMessage={labels.extrasError!}
          retryLabel={labels.retry!}
          fallback={storyRows(false)}
          errorFallback={storyRows(false)}
        >
          {(extrasResult) => {
            const extrasData = extrasResult.status === 'ok' ? extrasResult.data : null
            return storyRows(
              extrasData !== null &&
                (extrasData.clientCount === 0 ||
                  extrasData.engagementCount === 0 ||
                  extrasData.fileCount === 0),
            )
          }}
        </DeferredSection>
      ) : (
        storyRows(false)
      )}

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

      <DeferredSection
        promise={currentExtras}
        retry={retryExtras}
        loadingLabel={labels.loadingExtras!}
        errorMessage={labels.extrasError!}
        retryLabel={labels.retry!}
        fallback={null}
        errorFallback={null}
      >
        {(extrasResult) => {
          if (extrasResult.status !== 'ok') return null
          const { clientCount, engagementCount } = extrasResult.data
          return clientCount === 0 && engagementCount === 0 ? (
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
          ) : null
        }}
      </DeferredSection>
    </div>
  )
}
