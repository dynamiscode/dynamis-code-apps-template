import { Alert } from '../../../../components/ui/alert'
import { FilterPanel } from '../../../../components/FilterPanel'
import { FilterActions, FilterCondition } from '../../../../components/FilterCondition'
import { Combobox } from '../../../../components/ui/combobox'
import { Select } from '../../../../components/ui/select'
import { Panel } from '../../../../components/ui/panel'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { useEffect, useState, type FormEvent } from 'react'
import { DateField, useAppForm } from '../../../../lib/app-form'
import { parseRouteId } from '../../../../lib/route-id'
import { createFileRoute, useRouter } from '@tanstack/react-router'
import { z } from 'zod'
import { useSuspenseQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { mutateDueAction, workspaceDueActionsOptions, type DueActionsFilter, type WorkspaceDueActionsQuery } from '../../../../server/engagement-actions'
import { submitDueActionForm } from '../../../../server/engagement-actions-form'
import { createLabels, useLabels, useLocale } from '../../../../lib/locale'
import { applyWorkspaceTerms } from '../../../../lib/workspace-terms'
import { RoutePending, RouteError } from '../../../../lib/route-boundaries'
import { StatePage } from '../../../../lib/state-page'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { buildHref, type SearchParamsSerializer } from '../../../../lib/search-params'
import { PaginationFooter } from '../../../../lib/pagination-footer'
import { headingPageClass } from '../../../../lib/table-classes'
import { EmptyState } from '../../../../lib/empty-state'
import { actionQueueSource } from '../../../../lib/action-queue-return'


const FILTERS: DueActionsFilter[] = ['', 'overdue', 'today', 'upcoming', 'undated', 'completed']
type QueueCategory = '' | 'actions' | 'reviewCases' | 'bookings'
type QueueItem = { id: string; title: string; href: string }

const LABELS = createLabels({
  title: 'Action queue', back: 'Back to engagements',
  signedOut: 'Sign in to view the action queue.',
  denied: 'Action queue not available',
  deniedBody: 'You do not have access to the action queue in this workspace.',
  filterUrgent: 'Urgent (overdue and today)', filterOverdue: 'Overdue', filterToday: 'Due today',
  filterUpcoming: 'Upcoming', filterUndated: 'Undated', filterCompleted: 'Completed',
  owner: 'Owner', all: 'All', unassigned: 'Unassigned', apply: 'Apply filters',
  filters: 'Filters', field: 'Field', operator: 'Operator', value: 'Value', is: 'is', actionStatus: 'Due status', cancel: 'Cancel',
  client: 'Client', engagement: 'Engagement', stage: 'Stage', due: 'Due date',
  completedAt: 'Completed at', undated: 'Undated',
  rescheduleDate: 'Due date (optional)', reschedule: 'Reschedule',
  complete: 'Complete', reopen: 'Reopen',
  emptyUrgent: 'No urgent actions. Review upcoming or undated work.',
  empty: 'No due actions match these filters.', clearFilters: 'Clear filters',
  previous: 'Previous', next: 'Next', pagination: 'Action queue pages', currentPage: 'Page {page}',
  queueLabel: 'Action queue filters',
  savedCompleted: 'Action completed.', savedRescheduled: 'Action rescheduled.', savedReopened: 'Action reopened.',
  stale: 'This action changed or is no longer available. Refresh the queue and try again.',
  invalidDate: 'Enter a valid due date.',
  deniedAction: 'This action queue action is not available.',
  failure: 'The action could not be saved. Review the queue and try again.',
  notAvailable: 'This action is not available.',
  busy: 'Saving…',
  category: 'Category', actions: 'Due actions',
  categoryAll: 'All', categoryActions: 'Actions', categoryCases: 'Cases', categoryBookings: 'Bookings',
  reviewCases: 'Open review cases', bookings: "Today's upcoming bookings",
  supplementalFilters: 'Due status and owner filters apply to due actions only.',
  noneReviews: 'No open review cases are available.', noneBookings: 'No upcoming bookings are available today.',
  unavailableReviews: 'Review cases are not available.', unavailableBookings: 'Bookings are not available.',
}, {
  title: 'Cola de acciones', back: 'Volver a gestiones',
  signedOut: 'Inicia sesión para ver la cola de acciones.',
  denied: 'Cola de acciones no disponible',
  deniedBody: 'No tienes acceso a la cola de acciones en este espacio de trabajo.',
  filterUrgent: 'Urgentes (vencidas y de hoy)', filterOverdue: 'Vencidas', filterToday: 'Para hoy',
  filterUpcoming: 'Próximas', filterUndated: 'Sin fecha', filterCompleted: 'Completadas',
  owner: 'Responsable', all: 'Todo', unassigned: 'Sin asignar', apply: 'Aplicar filtros',
  filters: 'Filtros', field: 'Campo', operator: 'Operador', value: 'Valor', is: 'es', actionStatus: 'Estado de vencimiento', cancel: 'Cancelar',
  client: 'Cliente', engagement: 'Gestión', stage: 'Etapa', due: 'Fecha límite',
  completedAt: 'Completada el', undated: 'Sin fecha',
  rescheduleDate: 'Fecha límite (opcional)', reschedule: 'Reprogramar',
  complete: 'Completar', reopen: 'Reabrir',
  emptyUrgent: 'No hay acciones urgentes. Revisa las próximas o las que no tienen fecha.',
  empty: 'No hay acciones pendientes que coincidan con estos filtros.', clearFilters: 'Borrar filtros',
  previous: 'Anterior', next: 'Siguiente', pagination: 'Páginas de la cola de acciones', currentPage: 'Página {page}',
  queueLabel: 'Filtros de la cola de acciones',
  savedCompleted: 'Acción completada.', savedRescheduled: 'Acción reprogramada.', savedReopened: 'Acción reabierta.',
  stale: 'Esta acción cambió o ya no está disponible. Actualiza la cola e inténtalo de nuevo.',
  invalidDate: 'Introduce una fecha válida.',
  deniedAction: 'Esta acción de la cola no está disponible.',
  failure: 'No se pudo guardar la acción. Revisa la cola e inténtalo de nuevo.',
  notAvailable: 'Esta acción no está disponible.',
  busy: 'Guardando…',
  category: 'Categoría', actions: 'Acciones pendientes',
  categoryAll: 'Todas', categoryActions: 'Acciones', categoryCases: 'Casos', categoryBookings: 'Reservas',
  reviewCases: 'Casos de revisión abiertos', bookings: 'Próximas reservas de hoy',
  supplementalFilters: 'Los filtros de vencimiento y responsable solo se aplican a las acciones pendientes.',
  noneReviews: 'No hay casos de revisión abiertos disponibles.', noneBookings: 'No hay próximas reservas disponibles para hoy.',
  unavailableReviews: 'Los casos de revisión no están disponibles.', unavailableBookings: 'Las reservas no están disponibles.',
})

const FILTER_LABEL: Record<DueActionsFilter, string> = {
  '': 'filterUrgent',
  overdue: 'filterOverdue',
  today: 'filterToday',
  upcoming: 'filterUpcoming',
  undated: 'filterUndated',
  completed: 'filterCompleted',
}

// Missing or invalid search values fall back to the default queue.
const actionsSearchSchema = z.object({
  filter: z.enum(['', 'overdue', 'today', 'upcoming', 'undated', 'completed']).catch('').prefault(''),
  owner: z.string().catch('').prefault(''),
  page: z.coerce.number().int().positive().catch(1).prefault(1),
  category: z.enum(['', 'actions', 'reviewCases', 'bookings']).catch('').prefault(''),
  status: z.enum(['complete', 'reschedule', 'reopen']).optional().catch(undefined).prefault(undefined),
})

type ActionsSearch = z.infer<typeof actionsSearchSchema>

// Actions serialization divergence (kept per-route): filter/owner when
// non-empty, `page` only when > 1; `status` banner never serialized.
const serializeActions: SearchParamsSerializer<ActionsSearch> = (merged, params) => {
  if (merged.filter) params.set('filter', merged.filter)
  if (merged.owner) params.set('owner', merged.owner)
  if (merged.category) params.set('category', merged.category)
  if (merged.page > 1) params.set('page', String(merged.page))
}

// List identity for the query key: validated search fields only. `status`
// is a post-save banner, not data identity, so it stays out of the key.
function dueActionsQueryFor(workspaceId: number, search: ActionsSearch): WorkspaceDueActionsQuery {
  return { workspaceId, filter: search.filter, owner: search.owner, page: search.page }
}


// ROUTER-16 (board/transactions pattern): outlet-local skeleton; the root
// AppShell chrome stays mounted while this route's loader/suspense settles.


export const Route = createFileRoute('/workspaces/$workspaceId/engagements/actions')({
  server: {
    handlers: {
      POST: ({ request, params }) => submitDueActionForm(request, params.workspaceId),
    },
  },
  head: ({ matches }) => {
    const root: unknown = matches[0]?.loaderData
    const shell = root && typeof root === 'object' && 'shell' in root ? root.shell : null
    const user = shell && typeof shell === 'object' && 'user' in shell ? shell.user : null
    const locale = user && typeof user === 'object' && 'locale' in user && user.locale === 'es' ? 'es' : 'en'
    return { meta: [{ title: LABELS[locale].title }] }
  },
  validateSearch: actionsSearchSchema,

  loaderDeps: ({ search }: { search: ActionsSearch }) => search,
  loader: async ({ params, deps, context }: { params: { workspaceId: string }; deps: ActionsSearch; context: { queryClient: QueryClient } }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    const returnTo = buildHref(`/workspaces/${encodeURIComponent(params.workspaceId)}/engagements/actions`, deps, {}, serializeActions)
    // QUERY-10/17: mandatory awaited query() prefetch (no .catch noop);
    // the queue is critical page data and a failed load propagates to
    // the error boundary as before. The suspense read in the component
    // resolves synchronously from this entry on SSR and client nav alike.
    const result = await context.queryClient.query(workspaceDueActionsOptions(dueActionsQueryFor(workspaceId, deps)))
    if (result.status === 'signed-out') {
      throwSignedOut({ returnTo })
    }
    return result
  },
  pendingComponent: RoutePending,
  errorComponent: ({ error, reset }) => <RouteError title="Something went wrong" message={error instanceof Error && error.message ? error.message : 'Unable to load this page. Please try again.'} onReset={reset} />,
  component: DueActionsPage,
})

type DueActionLabels = (typeof LABELS)['en']

// One useAppForm instance per row: hooks cannot be called in the row map.
// JS submit goes through mutateDueAction and lands on the same
// `?status=reschedule` URL the native POST 303s to; no-JS still posts
// the native form below to the route handler unchanged.
function RescheduleForm({ engagementId, version, initialDueDate, actionText, csrf, workspaceId, filter, owner, page, category, labels, onSaved }: {
  engagementId: string
  version: number
  initialDueDate: string
  actionText: string
  csrf: string
  workspaceId: number
  filter: ActionsSearch['filter']
  owner: string
  page: number
  category: QueueCategory
  labels: DueActionLabels
  onSaved: () => void
}) {
  const queryClient = useQueryClient()
  const [error, setError] = useState<string | null>(null)
  const form = useAppForm({
    defaultValues: { dueDate: initialDueDate },
    onSubmit: async ({ value }) => {
      setError(null)
      try {
        const outcome = await mutateDueAction({
          data: { workspaceId, operation: 'reschedule', engagementId, version, dueDate: value.dueDate, csrf },
        })
        if (outcome.status === 200 && outcome.result) {
          onSaved()
          return
        }
        if (outcome.status === 409) { setError(labels.stale); void queryClient.invalidateQueries({ queryKey: ['workspace-due-actions', { workspaceId }] }); return }
        if (outcome.status === 422) { setError(labels.invalidDate); return }
        if (outcome.status === 403) { setError(labels.deniedAction); return }
        if (outcome.status === 404) { setError(labels.notAvailable); void queryClient.invalidateQueries({ queryKey: ['workspace-due-actions', { workspaceId }] }); return }
        setError(labels.failure)
      } catch {
        setError(labels.failure)
      }
    },
  })
  return (
    <form method="post" className="flex flex-wrap items-end gap-2" onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}><form.AppForm>
      <input type="hidden" name="csrf" value={csrf} />
      <input type="hidden" name="operation" value="reschedule" />
      <input type="hidden" name="engagementId" value={engagementId} />
      <input type="hidden" name="version" value={version} />
      <input type="hidden" name="filter" value={filter} />
      <input type="hidden" name="owner" value={owner} />
      <input type="hidden" name="page" value={page} />
      <input type="hidden" name="category" value={category} />
      <form.AppField name="dueDate">
        {() => (
          <DateField
            id={`reschedule-${engagementId}`}
            name="dueDate"
            label={`${labels.rescheduleDate}: ${actionText}`}
            labelClassName="flex min-w-0 flex-1 flex-col gap-1 text-sm font-medium sm:flex-none"
            className="min-h-11 w-full sm:w-48"
          />
        )}
      </form.AppField>
      <form.SubmitButton variant="outline" className="min-h-11" pendingChildren={labels.busy}>
        {labels.reschedule}
      </form.SubmitButton>
      {error ? (
        <p role="alert" className="w-full text-sm text-destructive">
          {error}
        </p>
      ) : null}
    </form.AppForm></form>
  )
}

function DueActionsPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceIdNum = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via DueActionsContent, whose options the loader already
  // prefetched through queryClient.query.
  if (!Number.isInteger(workspaceIdNum) || workspaceIdNum <= 0) {
    return loaderData.status === 'denied' ? (
      <StatePage headingId="due-actions-denied-heading" title={labels.denied} text={labels.deniedBody} sectionClassName="flex min-w-0 flex-col rounded-2xl bg-background p-5 shadow-card" innerClassName="">
        <a className="mt-4 underline underline-offset-2 w-fit" href={`/workspaces/${encodeURIComponent(params.workspaceId)}/engagements`}>{labels.back}</a>
      </StatePage>
    ) : null
  }
  return <DueActionsContent workspaceIdNum={workspaceIdNum} />
}

function DueActionsContent({ workspaceIdNum }: { workspaceIdNum: number }) {
  const search = Route.useSearch()
  const params = Route.useParams()
  const routeWorkspaceId = workspaceIdNum
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). Hydration-safe by
  // construction: on SSR the loader await fills the dehydrated entry before
  // hydration, and on client navigation the loader awaits the same key
  // before this component commits — so the suspense read resolves
  // synchronously in both paths and never suspends cold (no mismatch, no
  // loader-data fallback needed; the old useQuery + keepPreviousData
  // placeholder is dropped because the loader now blocks the commit on a
  // filter/page switch, with RoutePending inside the shell covering any
  // absent-entry suspend). signed-out/denied arrive as resolved values,
  // not throws, so the denied branch below renders them unchanged; only a
  // failed load throws, to RouteError/the loader await. Search params
  // stay the source of truth above, and QUERY-19 invalidations in
  // RescheduleForm are unchanged.
  const { data } = useSuspenseQuery(
    workspaceDueActionsOptions(dueActionsQueryFor(routeWorkspaceId, search)),
  )
  const baseLabels = useLabels(LABELS)
  const locale = useLocale()
  const router = useRouter()

  const queue = data.status === 'ok' ? data.queue : null
  const extra = queue as (typeof queue & { reviewCases?: QueueItem[] | null; bookings?: QueueItem[] | null })
  const labels = applyWorkspaceTerms(baseLabels, locale, queue?.workItemLabelSingular, queue?.workItemLabelPlural)
  const csrf = data.status === 'ok' ? data.csrf : null

  const [ownerDraft, setOwnerDraft] = useState(search.owner)
  const [filterDraft, setFilterDraft] = useState(search.filter)
  const [filterOpen, setFilterOpen] = useState(false)

  useEffect(() => {
    setOwnerDraft(search.owner)
  }, [search.owner])

  const basePath = `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements/actions`
  const engagementsHref = `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements`

  function hrefFor(overrides: Partial<ActionsSearch>): string {
    return buildHref(basePath, search, overrides, serializeActions)
  }


  function onApplyOwners(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setFilterOpen(false)
    void router.navigate({
      to: '/workspaces/$workspaceId/engagements/actions',
      params: { workspaceId: params.workspaceId },
      search: { filter: filterDraft, owner: ownerDraft, category: search.category, page: 1 },
    })
  }

  // 'signed-out' cannot arrive here from the loader (it redirects), but a
  // client refetch can surface it via suspense; fail closed to denied copy.
  if (data.status === 'denied' || data.status === 'signed-out') {
    return (
      <div className="flex flex-col gap-4">
        <a className="underline underline-offset-2 w-fit" href={engagementsHref}>
          {labels.back}
        </a>
        <Panel className="min-w-0" aria-labelledby="due-actions-denied-heading">
          <h1 id="due-actions-denied-heading" className={headingPageClass}>
            {labels.denied}
          </h1>
          <p className="mt-2">{labels.deniedBody}</p>
        </Panel>
      </div>
    )
  }


  return (
    <div className="flex flex-col gap-4">
      <a className="underline underline-offset-2 w-fit" href={engagementsHref}>
        {labels.back}
      </a>
      <header>
        <h1 className={headingPageClass}>{labels.title}</h1>
      </header>

      <form method="get" className="flex flex-wrap items-end gap-2">
        <input type="hidden" name="filter" value={search.filter} />
        <input type="hidden" name="owner" value={search.owner} />
        <input type="hidden" name="page" value={search.page} />
        <label className="flex min-w-0 flex-col gap-1 font-medium" htmlFor="queue-category">{labels.category}
          <select id="queue-category" name="category" defaultValue={search.category} className="min-h-11 max-w-full rounded border border-input bg-background px-3">
            <option value="">{labels.categoryAll}</option>
            <option value="actions">{labels.categoryActions}</option>
            <option value="reviewCases">{labels.categoryCases}</option>
            <option value="bookings">{labels.categoryBookings}</option>
          </select>
        </label>
        <Button type="submit" variant="outline" className="min-h-11">{labels.apply}</Button>
      </form>
      <noscript>
        <form method="get" aria-label={labels.queueLabel} className="flex flex-wrap items-end gap-2">
          <input type="hidden" name="category" value={search.category} />
          <label className="flex flex-col gap-1">{labels.actionStatus}
            <select name="filter" defaultValue={search.filter} className="min-h-11 rounded border border-input bg-background px-3">
              {FILTERS.map((filter) => <option key={filter} value={filter}>{labels[FILTER_LABEL[filter]]}</option>)}
            </select>
          </label>
          <label className="flex flex-col gap-1">{labels.owner}
            <select name="owner" defaultValue={search.owner} className="min-h-11 rounded border border-input bg-background px-3">
              <option value="">{labels.all}</option><option value="unassigned">{labels.unassigned}</option>
              {(queue?.members ?? []).map((member) => <option key={member.id} value={String(member.id)}>{member.email}</option>)}
            </select>
          </label>
          <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}>{labels.apply}</button>
        </form>
      </noscript>
      <p className="text-sm">{labels.supplementalFilters}</p>
      <FilterPanel count={Number(Boolean(search.filter)) + Number(Boolean(search.owner))} labels={{ filters: labels.filters }} open={filterOpen} onOpenChange={(open) => {
        if (open) { setFilterDraft(search.filter); setOwnerDraft(search.owner) }
        setFilterOpen(open)
      }}>
        <form method="get" aria-label={labels.queueLabel} className="flex flex-col gap-4 p-4" onSubmit={onApplyOwners}>
          <input type="hidden" name="category" value={search.category} />
          <FilterCondition
            field={<div><span className="block font-medium">{labels.field}</span><span className="flex min-h-11 items-center">{labels.actionStatus}</span></div>}
            operator={<div><span className="block font-medium">{labels.operator}</span><span className="flex min-h-11 items-center">{labels.is}</span></div>}
            value={<div className="min-w-0 font-medium">
              <label htmlFor="engagement-actions-filter" className="block">{labels.value}</label>
              <Select
                id="engagement-actions-filter"
                name="filter"
                aria-label={`${labels.actionStatus}: ${labels.value}`}
                value={filterDraft}
                onValueChange={(next) => setFilterDraft(FILTERS.find((f) => f === next) ?? '')}
                className="mt-1 min-h-11 w-full"
                items={FILTERS.map((f) => ({ value: f, label: labels[FILTER_LABEL[f]] }))}
              />
            </div>}
          />
          <FilterCondition
            field={<div><span className="block font-medium">{labels.field}</span><span className="flex min-h-11 items-center">{labels.owner}</span></div>}
            operator={<div><span className="block font-medium">{labels.operator}</span><span className="flex min-h-11 items-center">{labels.is}</span></div>}
            value={<label className="min-w-0 font-medium">{labels.value}
              <Combobox name="owner" aria-label={`${labels.owner}: ${labels.value}`} value={ownerDraft} onValueChange={(next) => setOwnerDraft(typeof next === 'string' ? next : '')} className="mt-1 min-h-11 w-full" items={[
                { value: '', label: labels.all },
                { value: 'unassigned', label: labels.unassigned },
                ...(queue?.members ?? []).map((member) => ({ value: String(member.id), label: member.email })),
              ]} />
            </label>}
          />
          <FilterActions applyLabel={labels.apply} cancelLabel={labels.cancel} onCancel={() => setFilterOpen(false)} />
        </form>
      </FilterPanel>
      {search.status ? (
        <Alert role="status" variant="success">
          <span>{search.status === 'complete' ? labels.savedCompleted : search.status === 'reopen' ? labels.savedReopened : labels.savedRescheduled}</span>
        </Alert>
      ) : null}


      {(search.category === '' || search.category === 'actions') && <Panel className="min-w-0" aria-label={labels.actions}>
        <h2 className="mb-3 text-xl font-bold">{labels.actions}</h2>
        {!queue || queue.entries.length === 0 ? (
          <EmptyState
            className="flex flex-col gap-3"
            description={search.filter === '' && search.owner === '' ? labels.emptyUrgent : labels.empty}
          >
            {search.filter === '' && search.owner === '' ? null : (
              <a className="underline underline-offset-2 w-fit" href={basePath}>
                {labels.clearFilters}
              </a>
            )}
            <div className="flex flex-wrap gap-2">
              <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={hrefFor({ filter: 'upcoming', page: 1 })}>
                {labels.filterUpcoming}
              </a>
              <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={hrefFor({ filter: 'undated', page: 1 })}>
                {labels.filterUndated}
              </a>
            </div>
          </EmptyState>

        ) : (
          <ul className="flex flex-col">
            {queue.entries.map((entry) => {
              const detailHref = actionQueueSource(
                `${engagementsHref}/${encodeURIComponent(entry.engagementId)}`,
                params.workspaceId,
                'actions',
                hrefFor({}),
              )
              const isCompleted = entry.historyId !== 0
              return (
                <li key={`${entry.engagementId}:${entry.historyId}`} className="border-b border-border py-4">
                  {detailHref ? (
                    <a className={buttonVariants({ variant: 'outline', className: 'h-auto min-h-11 whitespace-normal' })} href={detailHref}>
                      {entry.actionText}
                    </a>
                  ) : (
                    <span>{labels.notAvailable}</span>
                  )}
                  <p className="mt-2 text-sm">
                    {labels.client}: {entry.clientName || '—'} · {labels.engagement}:{' '}
                    {entry.engagementName}
                  </p>
                  <p className="text-sm">
                    {labels.stage}: {entry.stageName || '—'}
                  </p>
                  <p className="text-sm">
                    {labels.owner}: {entry.ownerEmail || labels.unassigned}
                  </p>
                  <p className="text-sm">
                    {labels.due}: {entry.dueDate || labels.undated}
                  </p>
                  {entry.completedAt ? (
                    <p className="text-sm">
                      {labels.completedAt}: {entry.completedAt}
                    </p>
                  ) : null}
                  {entry.canUpdate && csrf ? (
                    <div className="mt-3 flex flex-col gap-3">
                      {!isCompleted ? (
                        <RescheduleForm
                          engagementId={entry.engagementId}
                          version={entry.version}
                          initialDueDate={entry.dueDate}
                          actionText={entry.actionText}
                          csrf={csrf}
                          workspaceId={routeWorkspaceId}
                          filter={search.filter}
                          owner={search.owner}
                          page={search.page}
                          category={search.category}
                          labels={labels}
                          onSaved={() =>
                            void router.navigate({
                              to: '/workspaces/$workspaceId/engagements/actions',
                              params: { workspaceId: params.workspaceId },
                              search: { filter: search.filter, owner: search.owner, category: search.category, page: search.page, status: 'reschedule' },
                            })
                          }
                        />
                      ) : null}
                      <form method="post">
                        <input type="hidden" name="csrf" value={csrf} />
                        <input type="hidden" name="operation" value={isCompleted ? 'reopen' : 'complete'} />
                        <input type="hidden" name="engagementId" value={entry.engagementId} />
                        <input type="hidden" name="version" value={entry.version} />
                        <input type="hidden" name="historyId" value={entry.historyId} />
                        <input type="hidden" name="filter" value={search.filter} />
                        <input type="hidden" name="owner" value={search.owner} />
                        <input type="hidden" name="page" value={search.page} />
                        <input type="hidden" name="category" value={search.category} />
                        <Button
                          type="submit"
                          variant="outline" className="min-h-11"
                          aria-label={`${isCompleted ? labels.reopen : labels.complete}: ${entry.actionText}`}
                        >
                          {isCompleted ? labels.reopen : labels.complete}
                        </Button>
                      </form>
                    </div>
                  ) : null}
                </li>
              )
            })}
          </ul>
        )}
      </Panel>}

      {(search.category === '' || search.category === 'actions') && <PaginationFooter
        page={search.page}
        hasMore={Boolean(queue?.hasMore)}
        hrefFor={(nextPage) => hrefFor({ page: nextPage })}
        labels={labels}
        navLabel={labels.pagination}
        navClassName="flex flex-wrap gap-2"
        showDisabled={false}
      />}

      {(['reviewCases', 'bookings'] as const).filter((category) => !search.category || search.category === category).map((category) => {
        const items = extra?.[category]
        return <Panel key={category} className="min-w-0" aria-labelledby={`queue-${category}`}>
          <h2 id={`queue-${category}`} className="text-xl font-semibold">{labels[category]}</h2>
          {items == null ? <p>{category === 'reviewCases' ? labels.unavailableReviews : labels.unavailableBookings}</p>
            : items.length === 0 ? <p>{category === 'reviewCases' ? labels.noneReviews : labels.noneBookings}</p>
            : <ul>{items.map((item) => {
              const href = actionQueueSource(item.href, params.workspaceId, category, hrefFor({}))
              return <li key={item.id} className="border-b border-border py-3 break-words">{href ? <a className="underline underline-offset-2" href={href}>{item.title}</a> : <span>{labels.notAvailable}</span>}</li>
            })}</ul>}
        </Panel>
      })}
    </div>
  )
}
