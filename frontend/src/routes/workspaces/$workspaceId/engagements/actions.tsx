import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import {
  loadDueActions,
  mutateDueAction,
  type DueActionOperation,
  type DueActionsFilter,
} from '../../../../server/engagement-actions'
import type { DueActionEntry } from '../../../../server/private-ui-types'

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

type ActionsSearch = { filter: DueActionsFilter; owner: string; page: number }

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/engagements/actions')({
  head: () => ({ meta: [{ title: 'Action queue' }] }),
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
    page:
      typeof search.page === 'number' && Number.isInteger(search.page) && search.page >= 1
        ? search.page
        : 1,
  }),
  loaderDeps: ({ search }: { search: ActionsSearch }) => search,
  loader: ({ params, deps }: { params: { workspaceId: string }; deps: ActionsSearch }) => {
    const workspaceId = Number(params.workspaceId)
    const query = new URLSearchParams()
    if (deps.filter) query.set('filter', deps.filter)
    if (deps.owner) query.set('owner', deps.owner)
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
  const errorRef = useRef<HTMLDivElement>(null)
  const workspaceId = Number(params.workspaceId)

  const queue = data.status === 'ok' ? data.queue : null
  const csrf = data.status === 'ok' ? data.csrf : null

  const [busy, setBusy] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [saved, setSaved] = useState<DueActionOperation | null>(null)
  const [ownerDraft, setOwnerDraft] = useState(search.owner)

  useEffect(() => {
    setOwnerDraft(search.owner)
  }, [search.owner])
  useEffect(() => {
    if (error) errorRef.current?.focus()
  }, [error])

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

  function showProblem(code: string | undefined, status: number) {
    if (status === 409 || code === 'due-actions-stale') {
      setError(labels.stale)
      void router.invalidate()
      return
    }
    if (status === 422 || code === 'due-actions-invalid-date') {
      setError(labels.invalidDate)
      return
    }
    if (status === 403 || code === 'due-actions-denied') {
      setError(labels.deniedAction)
      return
    }
    if (status === 404 || code === 'due-actions-not-found') {
      setError(labels.notAvailable)
      void router.invalidate()
      return
    }
    setError(labels.failure)
  }

  async function runOperation(
    entry: DueActionEntry,
    operation: DueActionOperation,
    dueDate?: string,
  ) {
    if (!csrf) return
    setBusy(`${operation}:${entry.engagementId}`)
    setError(null)
    setSaved(null)
    try {
      const outcome = await mutateDueAction({
        data: {
          workspaceId,
          operation,
          engagementId: entry.engagementId,
          version: entry.version,
          dueDate,
          historyId: entry.historyId || undefined,
          csrf,
        },
      })
      if (outcome.status === 200 && outcome.result) {
        setSaved(operation)
        await router.invalidate()
      } else if (outcome.problem) {
        showProblem(outcome.problem.code, outcome.status)
      } else {
        setError(labels.failure)
      }
    } catch {
      setError(labels.failure)
    } finally {
      setBusy('')
    }
  }

  function onReschedule(entry: DueActionEntry, event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const value = new FormData(event.currentTarget).get('dueDate')
    void runOperation(entry, 'reschedule', typeof value === 'string' ? value : '')
  }

  function onApplyOwners(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    void router.navigate({
      to: '/workspaces/$workspaceId/engagements/actions',
      params: { workspaceId: params.workspaceId },
      search: { filter: search.filter, owner: ownerDraft, page: 1 },
    })
  }

  if (data.status === 'denied') {
    return (
      <div className="flex flex-col gap-4">
        <a className="link w-fit" href={engagementsHref}>
          {labels.back}
        </a>
        <section
          className="card min-w-0 bg-base-100 p-5 shadow-xl"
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

  const savedText =
    saved === 'complete'
      ? labels.savedCompleted
      : saved === 'reschedule'
        ? labels.savedRescheduled
        : saved === 'reopen'
          ? labels.savedReopened
          : null

  return (
    <div className="flex flex-col gap-4">
      <a className="link w-fit" href={engagementsHref}>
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
            className={f === search.filter ? 'btn btn-primary min-h-11' : 'btn btn-outline min-h-11'}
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
        <label className="flex min-w-0 flex-1 flex-col gap-1 text-sm font-medium sm:flex-none">
          {labels.owner}
          <select
            name="owner"
            className="select select-bordered min-h-11 w-full sm:w-56"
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
          </select>
        </label>
        <button type="submit" className="btn btn-primary min-h-11">
          {labels.apply}
        </button>
      </form>

      {savedText ? (
        <div role="status" className="alert alert-success">
          <span>{savedText}</span>
        </div>
      ) : null}

      {error ? (
        <div
          ref={errorRef}
          tabIndex={-1}
          role="alert"
          className="alert alert-error outline-none"
        >
          <span>{error}</span>
        </div>
      ) : null}

      <section className="card min-w-0 bg-base-100 p-5 shadow-xl" aria-label={labels.title}>
        {!queue || queue.entries.length === 0 ? (
          <div className="flex flex-col gap-3">
            {search.filter === '' && search.owner === '' ? (
              <p>{labels.emptyUrgent}</p>
            ) : (
              <>
                <p>{labels.empty}</p>
                <a className="link w-fit" href={basePath}>
                  {labels.clearFilters}
                </a>
              </>
            )}
            <div className="flex flex-wrap gap-2">
              <a className="btn btn-outline min-h-11" href={hrefFor({ filter: 'upcoming', page: 1 })}>
                {labels.filterUpcoming}
              </a>
              <a className="btn btn-outline min-h-11" href={hrefFor({ filter: 'undated', page: 1 })}>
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
                <li key={`${entry.engagementId}:${entry.historyId}`} className="border-b border-base-300 py-4">
                  <a className="btn btn-outline h-auto min-h-11 whitespace-normal" href={detailHref}>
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
                        <form
                          method="post"
                          className="flex flex-wrap items-end gap-2"
                          onSubmit={(event) => onReschedule(entry, event)}
                        >
                          <label
                            className="flex min-w-0 flex-1 flex-col gap-1 text-sm font-medium sm:flex-none"
                            htmlFor={`reschedule-${entry.engagementId}`}
                          >
                            {labels.rescheduleDate}: {entry.actionText}
                            <input
                              id={`reschedule-${entry.engagementId}`}
                              name="dueDate"
                              type="date"
                              defaultValue={entry.dueDate}
                              className="input input-bordered min-h-11 w-full sm:w-48"
                            />
                          </label>
                          <button
                            type="submit"
                            className="btn btn-outline min-h-11"
                            disabled={busy !== ''}
                          >
                            {busy === `reschedule:${entry.engagementId}` ? labels.busy : labels.reschedule}
                          </button>
                        </form>
                      ) : null}
                      <form
                        method="post"
                        onSubmit={(event) => {
                          event.preventDefault()
                          void runOperation(entry, isCompleted ? 'reopen' : 'complete')
                        }}
                      >
                        <button
                          type="submit"
                          className="btn btn-outline min-h-11"
                          disabled={busy !== ''}
                          aria-label={`${isCompleted ? labels.reopen : labels.complete}: ${entry.actionText}`}
                        >
                          {busy.startsWith(`${isCompleted ? 'reopen' : 'complete'}:${entry.engagementId}`)
                            ? labels.busy
                            : isCompleted
                              ? labels.reopen
                              : labels.complete}
                        </button>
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
          <a className="btn btn-outline min-h-11" href={hrefFor({ page: search.page - 1 })}>
            {labels.previous}
          </a>
        ) : null}
        {queue?.hasMore ? (
          <a className="btn btn-outline min-h-11" href={hrefFor({ page: search.page + 1 })}>
            {labels.next}
          </a>
        ) : null}
      </nav>
    </div>
  )
}
