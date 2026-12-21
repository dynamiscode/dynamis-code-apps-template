import { cardClass } from '../../../../components/ui/card'
import { alertVariants } from '../../../../components/ui/alert'
import { FilterPanel } from '../../../../components/FilterPanel'
import { FilterActions, FilterCondition } from '../../../../components/FilterCondition'
import { Combobox } from '../../../../components/ui/combobox'
import { Select } from '../../../../components/ui/select'
import { Input as ShadcnInput } from '../../../../components/ui/input'
import { DateInput } from '../../../../components/ui/date-input'
import { buttonVariants } from '../../../../components/ui/button'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import { loadDueActions, mutateDueAction, type DueActionsFilter } from '../../../../server/engagement-actions'
import { actionQueueSource } from '../../../../lib/action-queue-return'

type Locale = 'en' | 'es'

const FILTERS: DueActionsFilter[] = ['', 'overdue', 'today', 'upcoming', 'undated', 'completed']
type QueueItem = { id: string; title: string; href: string }
type QueueCategory = '' | 'actions' | 'reviewCases' | 'bookings'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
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
    previous: 'Previous', next: 'Next', pagination: 'Action queue pages',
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
  },
  es: {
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
    previous: 'Anterior', next: 'Siguiente', pagination: 'Páginas de la cola de acciones',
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

type ActionsSearch = { filter: DueActionsFilter; owner: string; page: number; category: QueueCategory; status?: 'complete' | 'reschedule' | 'reopen' }

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/engagements/actions')({
  head: ({ matches }) => {
    const root: unknown = matches[0]?.loaderData
    const shell = root && typeof root === 'object' && 'shell' in root ? root.shell : null
    const user = shell && typeof shell === 'object' && 'user' in shell ? shell.user : null
    const locale = user && typeof user === 'object' && 'locale' in user && user.locale === 'es' ? 'es' : 'en'
    return { meta: [{ title: LABELS[locale].title }] }
  },
  validateSearch: (search: Record<string, unknown>): ActionsSearch => ({
    filter:
      search.filter === 'overdue' ||
      search.filter === 'today' ||
      search.filter === 'upcoming' ||
      search.filter === 'undated' ||
      search.filter === 'completed'
        ? search.filter
        : '',
    owner: typeof search.owner === 'string' ? search.owner : '',
    category: search.category === 'actions' || search.category === 'reviewCases' || search.category === 'bookings' ? search.category : '',
    page: Number.isInteger(Number(search.page)) && Number(search.page) >= 1 ? Number(search.page) : 1,
    status: search.status === 'complete' || search.status === 'reschedule' || search.status === 'reopen' ? search.status : undefined,
  }),
  loaderDeps: ({ search }: { search: ActionsSearch }) => search,
  loader: ({ params, deps }: { params: { workspaceId: string }; deps: ActionsSearch }) => {
    const workspaceId = Number(params.workspaceId)
    const query = new URLSearchParams()
    if (deps.filter) query.set('filter', deps.filter)
    if (deps.owner) query.set('owner', deps.owner)
    if (deps.category) query.set('category', deps.category)
    if (deps.page > 1) query.set('page', String(deps.page))
    const suffix = query.toString() ? `?${query}` : ''
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements/actions${suffix}`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) {
      return Promise.resolve({ status: 'denied' as const })
    }
    return loadDueActions({
      data: { workspaceId, filter: deps.filter, owner: deps.owner, page: deps.page },
    }).then((result) => {
      if (result.status === 'signed-out') {
        throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
      }
      return result
    })
  },
  component: DueActionsPage,
})

function DueActionsPage() {
  const data = Route.useLoaderData()
  const search = Route.useSearch()
  const params = Route.useParams()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()

  const queue = data.status === 'ok' ? data.queue : null
  const extra = queue as (typeof queue & { reviewCases?: QueueItem[] | null; bookings?: QueueItem[] | null })
  const csrf = data.status === 'ok' ? data.csrf : null

  const [ownerDraft, setOwnerDraft] = useState(search.owner)
  const [filterDraft, setFilterDraft] = useState(search.filter)
  const [filterOpen, setFilterOpen] = useState(false)
  const [busyAction, setBusyAction] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const errorRef = useRef<HTMLParagraphElement>(null)
  useEffect(() => { if (actionError) errorRef.current?.focus() }, [actionError])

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
    if (merged.category) query.set('category', merged.category)
    if (merged.page > 1) query.set('page', String(merged.page))
    const suffix = query.toString() ? `?${query}` : ''
    return `${basePath}${suffix}`
  }


  async function runAction(operation: 'complete' | 'reschedule' | 'reopen', entry: { engagementId: string; version: number }, historyId?: number, dueDate?: string) {
    if (!csrf || busyAction) return
    setActionError(null)
    setBusyAction(`${entry.engagementId}:${operation}`)
    try {
      const outcome = await mutateDueAction({ data: { workspaceId: Number(params.workspaceId), operation, engagementId: entry.engagementId, version: entry.version, csrf, ...(dueDate !== undefined ? { dueDate } : {}), ...(historyId !== undefined ? { historyId } : {}) } })
      if (outcome.status === 200) {
        void router.navigate({ to: '/workspaces/$workspaceId/engagements/actions', params: { workspaceId: params.workspaceId }, search: { filter: search.filter, owner: search.owner, category: search.category, page: search.page, status: operation === 'reschedule' ? 'reschedule' : operation } })
        return
      }
      setActionError(outcome.status === 409 ? labels.stale : outcome.status === 422 ? labels.invalidDate : outcome.status === 403 ? labels.deniedAction : outcome.status === 404 ? labels.notAvailable : labels.failure)
    } catch { setActionError(labels.failure) } finally { setBusyAction(null) }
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

  if (data.status === 'denied') {
    return (
      <div className="flex flex-col gap-4">
        <a className="underline underline-offset-4 w-fit" href={engagementsHref}>
          {labels.back}
        </a>
        <section
          className={`${cardClass} min-w-0 p-5`}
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
      <a className="underline underline-offset-4 w-fit" href={engagementsHref}>
        {labels.back}
      </a>
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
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
        <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}>{labels.apply}</button>
      </form>
      <p className="text-sm">{labels.supplementalFilters}</p>
      <FilterPanel count={Number(Boolean(search.filter)) + Number(Boolean(search.owner))} labels={ { filters: labels.filters }} open={filterOpen} onOpenChange={(open) => {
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
        <div role="status" className={alertVariants({ variant: 'success' })}>
          <span>{search.status === 'complete' ? labels.savedCompleted : search.status === 'reopen' ? labels.savedReopened : labels.savedRescheduled}</span>
        </div>
      ) : null}
      {actionError ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none text-destructive">{actionError}</p> : null}


      {(search.category === '' || search.category === 'actions') && <section className={`${cardClass} min-w-0 p-5`} aria-label={labels.actions}>
        <h2 className="mb-3 text-xl font-bold">{labels.actions}</h2>
        {!queue || queue.entries.length === 0 ? (
          <div className="flex flex-col gap-3">
            {search.filter === '' && search.owner === '' ? (
              <p>{labels.emptyUrgent}</p>
            ) : (
              <>
                <p>{labels.empty}</p>
                <a className="underline underline-offset-4 w-fit" href={basePath}>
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
                        <form
                          className="flex flex-wrap items-end gap-2"
                          onSubmit={(event) => {
                            event.preventDefault()
                            const value = String(new FormData(event.currentTarget).get('dueDate') ?? '')
                            void runAction('reschedule', entry, undefined, value)
                          }}
                        >
                          <label
                            className="flex min-w-0 flex-1 flex-col gap-1 text-sm font-medium sm:flex-none"
                            id={`reschedule-${entry.engagementId}-label`}
                          >
                            {labels.rescheduleDate}: {entry.actionText}
                            <DateInput
                              id={`reschedule-${entry.engagementId}`}
                              aria-labelledby={`reschedule-${entry.engagementId}-label`}
                              name="dueDate"
                              defaultValue={entry.dueDate || null}
                              className="min-h-11 w-full sm:w-48"
                            />
                          </label>
                          <button
                            type="submit"
                            disabled={busyAction !== null}
                            className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
                          >
                            {labels.reschedule}
                          </button>
                        </form>
                      ) : null}
                      <form onSubmit={(event) => {
                        event.preventDefault()
                        void runAction(isCompleted ? 'reopen' : 'complete', entry, entry.historyId)
                      }}>
                        <button
                          type="submit"
                          disabled={busyAction !== null}
                          className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
                          aria-label={`${isCompleted ? labels.reopen : labels.complete}: ${entry.actionText}`}
                        >
                          {isCompleted ? labels.reopen : labels.complete}
                        </button>
                      </form>
                    </div>
                  ) : null}
                </li>
              )
            })}
          </ul>
        )}
      </section>}

      {(search.category === '' || search.category === 'actions') && <nav aria-label={labels.pagination} className="flex flex-wrap gap-2">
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
      </nav>}

      {(['reviewCases', 'bookings'] as const).filter((category) => !search.category || search.category === category).map((category) => {
        const items = extra?.[category]
        return <section key={category} className={`${cardClass} min-w-0 p-5`} aria-labelledby={`queue-${category}`}>
          <h2 id={`queue-${category}`} className="text-xl font-semibold">{labels[category]}</h2>
          {items == null ? <p>{category === 'reviewCases' ? labels.unavailableReviews : labels.unavailableBookings}</p>
            : items.length === 0 ? <p>{category === 'reviewCases' ? labels.noneReviews : labels.noneBookings}</p>
            : <ul>{items.map((item) => {
              const href = actionQueueSource(item.href, params.workspaceId, category, hrefFor({}))
              return <li key={item.id} className="border-b border-border py-3 break-words">{href ? <a className="underline underline-offset-4" href={href}>{item.title}</a> : <span>{labels.notAvailable}</span>}</li>
            })}</ul>}
        </section>
      })}
    </div>
  )
}
