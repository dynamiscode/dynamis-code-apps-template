import { Alert } from '../../../../components/ui/alert'
import { NativeSelect } from '../../../../components/ui/native-select'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { useEffect, useState, type FormEvent } from 'react'
import { useAppForm } from '../../../../lib/app-form'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import { z } from 'zod'
import { useSuspenseQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { mutateDueAction, workspaceDueActionsOptions, type DueActionsFilter, type WorkspaceDueActionsQuery, type WorkspaceDueActionsView } from '../../../../server/engagement-actions'
import { submitDueActionForm } from '../../../../server/engagement-actions-form'

type Locale = 'en' | 'es'

const FILTERS: DueActionsFilter[] = ['', 'overdue', 'today', 'upcoming', 'undated', 'completed']

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Action queue', back: 'Back to engagements',
    signedOut: 'Sign in to view the action queue.',
    denied: 'Action queue not available',
    deniedBody: 'You do not have access to the action queue in this workspace.',
    filterUrgent: 'Urgent (overdue and today)', filterOverdue: 'Overdue', filterToday: 'Due today',
    filterUpcoming: 'Upcoming', filterUndated: 'Undated', filterCompleted: 'Completed',
    owner: 'Owner', all: 'All', unassigned: 'Unassigned', apply: 'Apply filters',
    client: 'Client', engagement: 'Engagement', stage: 'Stage', due: 'Due date',
    completedAt: 'Completed at', undated: 'Undated',
    rescheduleDate: 'Due date (optional)', reschedule: 'Reschedule',
    complete: 'Complete', reopen: 'Reopen',
    emptyUrgent: 'No urgent actions. Review upcoming or undated work.',
    empty: 'No actions match these filters.', clearFilters: 'Clear filters',
    previous: 'Previous', next: 'Next', pagination: 'Action queue pages',
    queueLabel: 'Action queue filters',
    savedCompleted: 'Action completed.', savedRescheduled: 'Action rescheduled.', savedReopened: 'Action reopened.',
    stale: 'This action changed or is no longer available. Refresh the queue and try again.',
    invalidDate: 'Enter a valid due date.',
    deniedAction: 'This action queue action is not available.',
    failure: 'The action could not be saved. Review the queue and try again.',
    notAvailable: 'This action is not available.',
    busy: 'Saving…',
  },
  es: {
    title: 'Cola de acciones', back: 'Volver a gestiones',
    signedOut: 'Inicia sesión para ver la cola de acciones.',
    denied: 'Cola de acciones no disponible',
    deniedBody: 'No tienes acceso a la cola de acciones en este espacio de trabajo.',
    filterUrgent: 'Urgentes (vencidas y de hoy)', filterOverdue: 'Vencidas', filterToday: 'Para hoy',
    filterUpcoming: 'Próximas', filterUndated: 'Sin fecha', filterCompleted: 'Completadas',
    owner: 'Responsable', all: 'Todo', unassigned: 'Sin asignar', apply: 'Aplicar filtros',
    client: 'Cliente', engagement: 'Gestión', stage: 'Etapa', due: 'Fecha límite',
    completedAt: 'Completada el', undated: 'Sin fecha',
    rescheduleDate: 'Fecha límite (opcional)', reschedule: 'Reprogramar',
    complete: 'Completar', reopen: 'Reabrir',
    emptyUrgent: 'No hay acciones urgentes. Revisa las próximas o las que no tienen fecha.',
    empty: 'No hay acciones que coincidan con estos filtros.', clearFilters: 'Borrar filtros',
    previous: 'Anterior', next: 'Siguiente', pagination: 'Páginas de la cola de acciones',
    queueLabel: 'Filtros de la cola de acciones',
    savedCompleted: 'Acción completada.', savedRescheduled: 'Acción reprogramada.', savedReopened: 'Acción reabierta.',
    stale: 'Esta acción cambió o ya no está disponible. Actualiza la cola e inténtalo de nuevo.',
    invalidDate: 'Introduce una fecha válida.',
    deniedAction: 'Esta acción de la cola no está disponible.',
    failure: 'No se pudo guardar la acción. Revisa la cola e inténtalo de nuevo.',
    notAvailable: 'Esta acción no está disponible.',
    busy: 'Guardando…',
  },
}

const FILTER_LABEL: Record<DueActionsFilter, string> = {
  '': 'filterUrgent',
  overdue: 'filterOverdue',
  today: 'filterToday',
  upcoming: 'filterUpcoming',
  undated: 'filterUndated',
  completed: 'filterCompleted',
}

// catch+prefault: missing/invalid -> default (key always present, as manual validator).
// page: manual guard accepted only typeof number (a string page fell back to 1), so no coerce.
const actionsSearchSchema = z.object({
  filter: z.enum(['', 'overdue', 'today', 'upcoming', 'undated', 'completed']).catch('').prefault(''),
  owner: z.string().catch('').prefault(''),
  page: z.number().int().positive().catch(1).prefault(1),
  status: z.enum(['complete', 'reschedule', 'reopen']).optional().catch(undefined).prefault(undefined),
})

type ActionsSearch = z.infer<typeof actionsSearchSchema>

// List identity for the query key: validated search fields only. `status`
// is a post-save banner, not data identity, so it stays out of the key.
function dueActionsQueryFor(workspaceId: number, search: ActionsSearch): WorkspaceDueActionsQuery {
  return { workspaceId, filter: search.filter, owner: search.owner, page: search.page }
}

const rootApi = getRouteApi('__root__')

// ROUTER-16 (board/transactions pattern): outlet-local skeleton; the root
// AppShell chrome stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

function RouteError({ error, reset }: { error: unknown; reset?: () => void }) {
  const message = error instanceof Error && error.message ? error.message : 'Unable to load this page. Please try again.'
  return (
    <div role="alert" className="mx-auto max-w-xl p-6">
      <h1 className="text-2xl font-bold">Something went wrong</h1>
      <p className="mt-2">{message}</p>
      {reset ? (
        <button type="button" className={`mt-4 ${buttonVariants()}`} onClick={reset}>
          Try again
        </button>
      ) : null}
    </div>
  )
}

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
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    const query = new URLSearchParams()
    if (deps.filter) query.set('filter', deps.filter)
    if (deps.owner) query.set('owner', deps.owner)
    if (deps.page > 1) query.set('page', String(deps.page))
    const suffix = query.toString() ? `?${query}` : ''
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements/actions${suffix}`
    // QUERY-10/17: mandatory awaited query() prefetch (no .catch noop);
    // the queue is critical page data and a failed load propagates to
    // the error boundary as before. The suspense read in the component
    // resolves synchronously from this entry on SSR and client nav alike.
    const result = await context.queryClient.query(workspaceDueActionsOptions(dueActionsQueryFor(workspaceId, deps)))
    if (result.status === 'signed-out') {
      throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
    }
    return result
  },
  pendingComponent: RoutePending,
  errorComponent: RouteError,
  component: DueActionsPage,
})

type DueActionLabels = (typeof LABELS)['en']

// One useAppForm instance per row: hooks cannot be called in the row map.
// JS submit goes through mutateDueAction and lands on the same
// `?status=reschedule` URL the native POST 303s to; no-JS still posts
// the native form below to the route handler unchanged.
function RescheduleForm({ engagementId, version, initialDueDate, actionText, csrf, workspaceId, filter, owner, page, labels, onSaved }: {
  engagementId: string
  version: number
  initialDueDate: string
  actionText: string
  csrf: string
  workspaceId: number
  filter: ActionsSearch['filter']
  owner: string
  page: number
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
    <form method="post" className="flex flex-wrap items-end gap-2" onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}>
      <input type="hidden" name="csrf" value={csrf} />
      <input type="hidden" name="operation" value="reschedule" />
      <input type="hidden" name="engagementId" value={engagementId} />
      <input type="hidden" name="version" value={version} />
      <input type="hidden" name="filter" value={filter} />
      <input type="hidden" name="owner" value={owner} />
      <input type="hidden" name="page" value={page} />
      <form.AppField name="dueDate">
        {(field) => (
          <field.TextField
            id={`reschedule-${engagementId}`}
            name="dueDate"
            type="date"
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
    </form>
  )
}

function DueActionsStatusView({ data }: { data: WorkspaceDueActionsView }) {
  const params = Route.useParams()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  if (data.status !== 'denied') return null
  const engagementsHref = `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements`
  return (
    <div className="flex flex-col gap-4">
      <a className="underline underline-offset-2 w-fit" href={engagementsHref}>
        {labels.back}
      </a>
      <section
        className="flex min-w-0 flex-col rounded-2xl bg-background p-5 shadow-xl"
        aria-labelledby="due-actions-denied-heading"
      >
        <h1 id="due-actions-denied-heading" className="text-2xl font-bold">
          {labels.denied}
        </h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </section>
    </div>
  )
}

function DueActionsPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceIdNum = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via DueActionsContent, whose options the loader already
  // prefetched through queryClient.query.
  if (!Number.isInteger(workspaceIdNum) || workspaceIdNum <= 0) {
    return <DueActionsStatusView data={loaderData} />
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
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()

  const queue = data.status === 'ok' ? data.queue : null
  const csrf = data.status === 'ok' ? data.csrf : null

  const [ownerDraft, setOwnerDraft] = useState(search.owner)

  useEffect(() => {
    setOwnerDraft(search.owner)
  }, [search.owner])

  const basePath = `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements/actions`
  const engagementsHref = `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements`

  function hrefFor(overrides: Partial<ActionsSearch>): string {
    const merged = { ...search, ...overrides }
    const query = new URLSearchParams()
    if (merged.filter) query.set('filter', merged.filter)
    if (merged.owner) query.set('owner', merged.owner)
    if (merged.page > 1) query.set('page', String(merged.page))
    const suffix = query.toString() ? `?${query}` : ''
    return `${basePath}${suffix}`
  }


  function onApplyOwners(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    void router.navigate({
      to: '/workspaces/$workspaceId/engagements/actions',
      params: { workspaceId: params.workspaceId },
      search: { filter: search.filter, owner: ownerDraft, page: 1 },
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
        <section
          className="flex min-w-0 flex-col rounded-2xl bg-background p-5 shadow-xl"
          aria-labelledby="due-actions-denied-heading"
        >
          <h1 id="due-actions-denied-heading" className="text-2xl font-bold">
            {labels.denied}
          </h1>
          <p className="mt-2">{labels.deniedBody}</p>
        </section>
      </div>
    )
  }


  return (
    <div className="flex flex-col gap-4">
      <a className="underline underline-offset-2 w-fit" href={engagementsHref}>
        {labels.back}
      </a>
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
      </header>

      <nav aria-label={labels.queueLabel} className="flex flex-wrap gap-2">
        {FILTERS.map((f) => (
          <a
            key={f || 'urgent'}
            href={hrefFor({ filter: f, page: 1 })}
            aria-current={f === search.filter ? 'page' : undefined}
            className={f === search.filter ? buttonVariants({ className: 'min-h-11' }) : buttonVariants({ variant: 'outline', className: 'min-h-11' })}
          >
            {labels[FILTER_LABEL[f]]}
          </a>
        ))}
      </nav>

      <form
        method="get"
        className="flex flex-wrap items-end gap-3"
        onSubmit={onApplyOwners}
      >
        <input type="hidden" name="filter" value={search.filter} />
        <label className="flex min-w-0 flex-1 flex-col gap-1 text-sm font-medium sm:flex-none">
          {labels.owner}
          <NativeSelect
            name="owner"
            className="min-h-11 w-full sm:w-56"
            value={ownerDraft}
            onChange={(event) => setOwnerDraft(event.target.value)}
          >
            <option value="">{labels.all}</option>
            <option value="unassigned">{labels.unassigned}</option>
            {(queue?.members ?? []).map((member) => (
              <option key={member.id} value={member.id}>
                {member.email}
              </option>
            ))}
          </NativeSelect>
        </label>
        <Button type="submit" className="min-h-11">
          {labels.apply}
        </Button>
      </form>
      {search.status ? (
        <Alert role="status" variant="success">
          <span>{search.status === 'complete' ? labels.savedCompleted : search.status === 'reopen' ? labels.savedReopened : labels.savedRescheduled}</span>
        </Alert>
      ) : null}


      <section className="flex min-w-0 flex-col rounded-2xl bg-background p-5 shadow-xl" aria-label={labels.title}>
        {!queue || queue.entries.length === 0 ? (
          <div className="flex flex-col gap-3">
            {search.filter === '' && search.owner === '' ? (
              <p>{labels.emptyUrgent}</p>
            ) : (
              <>
                <p>{labels.empty}</p>
                <a className="underline underline-offset-2 w-fit" href={basePath}>
                  {labels.clearFilters}
                </a>
              </>
            )}
            <div className="flex flex-wrap gap-2">
              <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={hrefFor({ filter: 'upcoming', page: 1 })}>
                {labels.filterUpcoming}
              </a>
              <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={hrefFor({ filter: 'undated', page: 1 })}>
                {labels.filterUndated}
              </a>
            </div>
          </div>
        ) : (
          <ul className="flex flex-col">
            {queue.entries.map((entry) => {
              const detailHref = `${engagementsHref}/${encodeURIComponent(entry.engagementId)}`
              const isCompleted = entry.historyId !== 0
              return (
                <li key={`${entry.engagementId}:${entry.historyId}`} className="border-b border-border py-4">
                  <a className={buttonVariants({ variant: 'outline', className: 'h-auto min-h-11 whitespace-normal' })} href={detailHref}>
                    {entry.actionText}
                  </a>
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
                          labels={labels}
                          onSaved={() =>
                            void router.navigate({
                              to: '/workspaces/$workspaceId/engagements/actions',
                              params: { workspaceId: params.workspaceId },
                              search: { filter: search.filter, owner: search.owner, page: search.page, status: 'reschedule' },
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
      </section>

      <nav aria-label={labels.pagination} className="flex flex-wrap gap-2">
        {search.page > 1 ? (
          <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={hrefFor({ page: search.page - 1 })}>
            {labels.previous}
          </a>
        ) : null}
        {queue?.hasMore ? (
          <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={hrefFor({ page: search.page + 1 })}>
            {labels.next}
          </a>
        ) : null}
      </nav>
    </div>
  )
}
