import { Badge } from '../../../../components/ui/badge'
import { Checkbox } from '../../../../components/ui/checkbox'
import { NativeSelect } from '../../../../components/ui/native-select'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import {
  bulkMoveWorkspaceEngagements,
  loadWorkspaceEngagements,
} from '../../../../server/engagements'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Engagements',
    context: 'Track work across your clients.',
    signedOut: 'You are signed out',
    home: 'Home',
    denied: 'Engagements are not available',
    deniedBody: 'You do not have access to engagements in this workspace.',
    homeSignedOutBody: 'Sign in to view engagements.',
    search: 'Search engagements',
    optional: '(optional)',
    searchButton: 'Search',
    clearFilters: 'Clear filters',
    filter: 'Filter',
    apply: 'Apply',
    stage: 'Stage',
    assignee: 'Assignee',
    all: 'All',
    unassigned: 'Unassigned',
    name: 'Name',
    client: 'Client',
    create: 'Create engagement',
    manageStages: 'Manage stages',
    emptyTitle: 'No engagements yet',
    emptyDescription: 'Create an engagement to track work for a client.',
    noMatches: 'No engagements match these filters.',
    rowsPastEnd: 'This page is empty. {total} rows match in total.',
    firstPage: 'First page',
    previous: 'Previous',
    next: 'Next',
    pages: 'Pages',
    pageOf: 'Page {page} of {pages}',
    open: 'Open',
    sortBy: 'Sort by {name}',
    moveStage: 'Move stage',
    selectStage: 'Select an open stage',
    bulkConfirm: 'I confirm this stage move.',
    bulkMoveSelected: 'Move selected',
    bulkSelected: '{count} selected',
    bulkSelectRow: 'Select {name}',
    invalidMove: 'This stage move is not valid. Review the selection and try again.',
    moveFailed: 'Unable to move the engagements.',
    activeFilters: 'Active filters',
    removeFilter: 'Remove',
  },
  es: {
    title: 'Gestiones',
    context: 'Da seguimiento al trabajo de tus clientes.',
    signedOut: 'Tu sesión terminó',
    home: 'Inicio',
    denied: 'Las gestiones no están disponibles',
    deniedBody: 'No tienes acceso a las gestiones en este espacio de trabajo.',
    homeSignedOutBody: 'Inicia sesión para ver las gestiones.',
    search: 'Buscar gestiones',
    optional: '(opcional)',
    searchButton: 'Buscar',
    clearFilters: 'Borrar filtros',
    filter: 'Filtrar',
    apply: 'Aplicar',
    stage: 'Etapa',
    assignee: 'Asignado a',
    all: 'Todas',
    unassigned: 'Sin asignar',
    name: 'Nombre',
    client: 'Cliente',
    create: 'Crear gestión',
    manageStages: 'Gestionar etapas',
    emptyTitle: 'Aún no hay gestiones',
    emptyDescription: 'Crea una gestión para dar seguimiento al trabajo de un cliente.',
    noMatches: 'No hay gestiones que coincidan con estos filtros.',
    rowsPastEnd: 'Esta página está vacía. Coinciden {total} filas en total.',
    firstPage: 'Primera página',
    previous: 'Anterior',
    next: 'Siguiente',
    pages: 'Páginas',
    pageOf: 'Página {page} de {pages}',
    open: 'Abrir',
    sortBy: 'Ordenar por {name}',
    moveStage: 'Mover etapa',
    selectStage: 'Selecciona una etapa abierta',
    bulkConfirm: 'Confirmo este cambio de etapa.',
    bulkMoveSelected: 'Mover seleccionadas',
    bulkSelected: '{count} seleccionados',
    bulkSelectRow: 'Seleccionar {name}',
    invalidMove: 'Este movimiento de etapa no es válido. Revisa las etapas y vuelve a intentarlo.',
    moveFailed: 'No se pudieron mover las gestiones.',
    activeFilters: 'Filtros activos',
    removeFilter: 'Quitar',
  },
}

type EngagementsSearch = {
  q?: string
  stage?: string
  assignee?: string
  sort?: string
  direction?: string
  page?: number
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/engagements/')({
  validateSearch: (search: Record<string, unknown>): EngagementsSearch => {
    const text = (value: unknown) => (typeof value === 'string' && value !== '' ? value : undefined)
    const pageRaw = Number(search.page)
    return {
      q: text(search.q),
      stage: text(search.stage),
      assignee: text(search.assignee),
      sort: text(search.sort),
      direction: search.direction === 'asc' || search.direction === 'desc' ? search.direction : undefined,
      page: Number.isInteger(pageRaw) && pageRaw > 0 ? pageRaw : undefined,
    }
  },
  loaderDeps: ({ search }: { search: EngagementsSearch }) => search,
  loader: ({ params, deps }: { params: { workspaceId: string }; deps: EngagementsSearch }) =>
    loadWorkspaceEngagements({ data: { workspaceId: Number(params.workspaceId), ...deps } }),
  component: WorkspaceEngagementsPage,
})

function buildParams(search: EngagementsSearch, overrides: Partial<EngagementsSearch>): URLSearchParams {
  const merged = { ...search, ...overrides }
  const params = new URLSearchParams()
  if (merged.q) params.set('q', merged.q)
  if (merged.stage) params.set('stage', merged.stage)
  if (merged.assignee) params.set('assignee', merged.assignee)
  if (merged.sort) params.set('sort', merged.sort)
  if (merged.direction) params.set('direction', merged.direction)
  if (merged.page && merged.page > 1) params.set('page', String(merged.page))
  return params
}

function hrefFor(path: string, search: EngagementsSearch, overrides: Partial<EngagementsSearch>): string {
  const params = buildParams(search, overrides)
  const suffix = params.toString() ? `?${params.toString()}` : ''
  return `${path}${suffix}`
}

function sortHref(path: string, search: EngagementsSearch, key: string): string {
  const descending = search.sort === key && search.direction !== 'desc'
  return hrefFor(path, search, { sort: key, direction: descending ? 'desc' : 'asc', page: 1 })
}

function WorkspaceEngagementsPage() {
  const search: EngagementsSearch = Route.useSearch()
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user?.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const [selected, setSelected] = useState<string[]>([])
  const [moveError, setMoveError] = useState<string | null>(null)
  const [moveBusy, setMoveBusy] = useState(false)

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          {labels.homeSignedOutBody}{' '}
          <a className="underline underline-offset-2" href="/">
            {labels.home}
          </a>
        </p>
      </main>
    )
  }
  if (data.status !== 'ok') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const context = data.engagements
  const csrfToken = data.csrf
  const workspaceId = context.workspaceId
  const base = `/workspaces/${workspaceId}`
  const pagePath = `${base}/engagements`
  const page = context.page
  const limit = context.limit
  const pageCount = limit > 0 ? Math.max(1, Math.ceil(context.total / limit)) : 1
  const isEmptyList = context.totalAll === 0
  const hasFilters = Boolean(search.q || search.stage || search.assignee)
  const stageName = (id: string) => context.stages.find((s) => s.id === id)?.name ?? ''
  const assigneeName = (id: string) =>
    id === 'unassigned' ? labels.unassigned : (context.members.find((m) => m.id === id)?.email ?? id)
  const itemStage = (id: string) => stageName(id)
  const itemAssignee = (id: string) =>
    context.members.find((m) => m.id === id)?.email ?? labels.unassigned
  const movable = context.engagements.filter((e) => e.canUpdate)
  const openStages = context.stages.filter((s) => !s.archived)

  async function onBulkMove(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!csrfToken) {
      setMoveError(labels.moveFailed)
      return
    }
    const form = new FormData(event.currentTarget)
    const stageId = String(form.get('stage') ?? '')
    setMoveBusy(true)
    setMoveError(null)
    const outcome = await bulkMoveWorkspaceEngagements({
      data: { workspaceId, engagementIds: selected, stageId, confirm: true, csrf: csrfToken },
    })
    setMoveBusy(false)
    if (outcome.problem) {
      setMoveError(
        outcome.status === 422
          ? labels.invalidMove
          : (outcome.problem.detail ?? labels.moveFailed),
      )
      return
    }
    window.location.href = hrefFor(pagePath, search, {})
  }

  const columns: { key: string; label: string }[] = [
    { key: 'name', label: labels.name },
    { key: 'client', label: labels.client },
    { key: 'stage', label: labels.stage },
    { key: 'assignee', label: labels.assignee },
  ]

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold">{labels.title}</h1>
          <p className="mt-1 text-sm opacity-80">{labels.context}</p>
        </div>
        <div className="flex flex-wrap gap-2">
          {context.canReadStages ? (
            <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={`${base}/settings/engagement-stages`}>
              {labels.manageStages}
            </a>
          ) : null}
          {!isEmptyList && context.canCreate ? (
            <a className={buttonVariants({ className: 'min-h-11' })} href={`${pagePath}/new`}>
              {labels.create}
            </a>
          ) : null}
        </div>
      </header>

      {isEmptyList ? (
        <section className="flex min-h-64 flex-col items-center justify-center gap-4 px-4 text-center">
          <h2 className="text-xl font-semibold">{labels.emptyTitle}</h2>
          <p>{labels.emptyDescription}</p>
          {context.canCreate ? (
            <a className={buttonVariants({ className: 'min-h-11' })} href={`${pagePath}/new`}>
              {labels.create}
            </a>
          ) : null}
        </section>
      ) : (
        <>
          <form
            method="get"
            action={pagePath}
            className="flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end"
            role="search"
          >
            <div>
              <label htmlFor="engagement-search" className="block font-medium">
                {labels.search} {labels.optional}
              </label>
              <Input
                id="engagement-search"
                name="q"
                type="search"
                maxLength={200}
                defaultValue={search.q ?? ''}
                placeholder={labels.search}
                className="mt-1 min-h-11 w-full sm:w-auto"
              />
            </div>
            {search.stage ? <input type="hidden" name="stage" value={search.stage} /> : null}
            {search.assignee ? <input type="hidden" name="assignee" value={search.assignee} /> : null}
            {search.sort ? <input type="hidden" name="sort" value={search.sort} /> : null}
            {search.direction ? <input type="hidden" name="direction" value={search.direction} /> : null}
            <Button type="submit" variant="outline" className="min-h-11 w-full sm:w-auto">
              {labels.searchButton}
            </Button>
            {hasFilters ? (
              <a className="underline underline-offset-2 min-h-11 content-center" href={pagePath}>
                {labels.clearFilters}
              </a>
            ) : null}
          </form>

          <form method="get" action={pagePath} className="flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end">
            <div>
              <label htmlFor="engagement-stage-filter" className="block font-medium">
                {labels.stage}
              </label>
              <NativeSelect
                id="engagement-stage-filter"
                name="stage"
                defaultValue={search.stage ?? ''}
                className="mt-1 min-h-11 w-full sm:w-auto"
              >
                <option value="">{labels.all}</option>
                {context.stages.map((stage) => (
                  <option key={stage.id} value={stage.id}>
                    {stage.name}
                  </option>
                ))}
              </NativeSelect>
            </div>
            <div>
              <label htmlFor="engagement-assignee-filter" className="block font-medium">
                {labels.assignee}
              </label>
              <NativeSelect
                id="engagement-assignee-filter"
                name="assignee"
                defaultValue={search.assignee ?? ''}
                className="mt-1 min-h-11 w-full sm:w-auto"
              >
                <option value="">{labels.all}</option>
                <option value="unassigned">{labels.unassigned}</option>
                {context.members.map((member) => (
                  <option key={member.id} value={member.id}>
                    {member.email}
                  </option>
                ))}
              </NativeSelect>
            </div>
            {search.q ? <input type="hidden" name="q" value={search.q} /> : null}
            {search.sort ? <input type="hidden" name="sort" value={search.sort} /> : null}
            {search.direction ? <input type="hidden" name="direction" value={search.direction} /> : null}
            <Button type="submit" variant="outline" className="min-h-11 w-full sm:w-auto">
              {labels.apply}
            </Button>
          </form>

          {search.stage || search.assignee ? (
            <ul className="flex flex-wrap gap-2" aria-label={labels.activeFilters}>
              {search.stage ? (
                <li className="flex items-center gap-2">
                  <Badge variant="outline" className="gap-1 py-3">
                    {labels.stage} {stageName(search.stage)}
                    <a
                      className="underline underline-offset-2"
                      href={hrefFor(pagePath, search, { stage: undefined, page: 1 })}
                      aria-label={`${labels.removeFilter}: ${labels.stage}`}
                    >
                      ×
                    </a>
                  </Badge>
                </li>
              ) : null}
              {search.assignee ? (
                <li className="flex items-center gap-2">
                  <Badge variant="outline" className="gap-1 py-3">
                    {labels.assignee} {assigneeName(search.assignee)}
                    <a
                      className="underline underline-offset-2"
                      href={hrefFor(pagePath, search, { assignee: undefined, page: 1 })}
                      aria-label={`${labels.removeFilter}: ${labels.assignee}`}
                    >
                      ×
                    </a>
                  </Badge>
                </li>
              ) : null}
            </ul>
          ) : null}

          {context.engagements.length === 0 ? (
            context.total > 0 ? (
              <p role="status" className="text-sm opacity-80">
                {labels.rowsPastEnd.replace('{total}', String(context.total))}{' '}
                <a className="underline underline-offset-2" href={hrefFor(pagePath, search, { page: 1 })}>
                  {labels.firstPage}
                </a>
              </p>
            ) : hasFilters ? (
              <div role="status" className="text-sm opacity-80">
                <p>{labels.noMatches}</p>
                <a className="underline underline-offset-2" href={pagePath}>
                  {labels.clearFilters}
                </a>
              </div>
            ) : null
          ) : (
            <>
              {context.selectable ? (
                <form
                  onSubmit={onBulkMove}
                  className="flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end"
                >
                  <span className="text-sm" role="status" aria-live="polite">
                    {labels.bulkSelected.replace('{count}', String(selected.length))}
                  </span>
                  <div>
                    <label htmlFor="bulk-engagement-stage" className="block font-medium">
                      {labels.moveStage}
                    </label>
                    <NativeSelect
                      id="bulk-engagement-stage"
                      name="stage"
                      required
                      defaultValue=""
                      className="mt-1 min-h-11 w-full sm:w-auto"
                    >
                      <option value="">{labels.selectStage}</option>
                      {openStages.map((stage) => (
                        <option key={stage.id} value={stage.id}>
                          {stage.name}
                        </option>
                      ))}
                    </NativeSelect>
                  </div>
                  <label className="flex min-h-11 items-center gap-2">
                    <Checkbox type="checkbox" name="confirm" value="yes" required />
                    {labels.bulkConfirm}
                  </label>
                  <Button
                    type="submit"
                    disabled={moveBusy || selected.length === 0}
                    variant="outline" className="min-h-11 w-full sm:w-auto"
                  >
                    {labels.bulkMoveSelected}
                  </Button>
                  {moveError ? (
                    <p role="alert" className="w-full text-error">
                      {moveError}
                    </p>
                  ) : null}
                </form>
              ) : null}

              <div className="overflow-x-auto rounded-2xl">
                <table className="w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr]:border-b [&_tr]:border-base-300" aria-label={labels.title}>
                  <thead>
                    <tr>
                      {context.selectable ? (
                        <th>
                          <Checkbox
                            type="checkbox"
                            aria-label={labels.bulkMoveSelected}
                            checked={movable.length > 0 && movable.every((e) => selected.includes(e.id))}
                            onChange={(event) =>
                              setSelected(event.target.checked ? movable.map((e) => e.id) : [])
                            }
                          />
                        </th>
                      ) : null}
                      {columns.map((column) => {
                        const active = search.sort === column.key
                        const direction = active
                          ? search.direction === 'desc'
                            ? 'descending'
                            : 'ascending'
                          : undefined
                        return (
                          <th key={column.key} aria-sort={direction}>
                            <a
                              href={sortHref(pagePath, search, column.key)}
                              aria-label={labels.sortBy.replace('{name}', column.label)}
                            >
                              {column.label}
                              {active ? (search.direction === 'desc' ? ' ↓' : ' ↑') : ''}
                            </a>
                          </th>
                        )
                      })}
                      <th>{labels.open}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {context.engagements.map((engagement) => (
                      <tr key={engagement.id}>
                        {context.selectable ? (
                          <td>
                            {engagement.canUpdate ? (
                              <Checkbox
                                type="checkbox"
                                checked={selected.includes(engagement.id)}
                                onChange={(event) =>
                                  setSelected((prev) =>
                                    event.target.checked
                                      ? [...prev, engagement.id]
                                      : prev.filter((id) => id !== engagement.id),
                                  )
                                }
                                aria-label={labels.bulkSelectRow.replace('{name}', engagement.name)}
                              />
                            ) : null}
                          </td>
                        ) : null}
                        <td>
                          <a className="underline underline-offset-2" href={`${pagePath}/${engagement.id}`}>
                            {engagement.name}
                          </a>
                        </td>
                        <td>
                          <a className="underline underline-offset-2" href={`${base}/clients/${engagement.clientId}`}>
                            {engagement.clientName}
                          </a>
                        </td>
                        <td>{itemStage(engagement.stageId)}</td>
                        <td>{itemAssignee(engagement.assigneeId)}</td>
                        <td>
                          <a className="underline underline-offset-2" href={`${pagePath}/${engagement.id}`}>
                            {labels.open}
                          </a>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </>
          )}

          {context.total > 0 ? (
            <nav className="flex flex-wrap items-center gap-3" aria-label={labels.pages}>
              {page > 1 ? (
                <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={hrefFor(pagePath, search, { page: page - 1 })}>
                  {labels.previous}
                </a>
              ) : (
                <span className={buttonVariants({ variant: 'outline', className: 'min-h-11 btn-disabled' })} aria-disabled="true">
                  {labels.previous}
                </span>
              )}
              <span role="status" className="text-sm">
                {labels.pageOf.replace('{page}', String(page)).replace('{pages}', String(pageCount))}
              </span>
              {page < pageCount ? (
                <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={hrefFor(pagePath, search, { page: page + 1 })}>
                  {labels.next}
                </a>
              ) : (
                <span className={buttonVariants({ variant: 'outline', className: 'min-h-11 btn-disabled' })} aria-disabled="true">
                  {labels.next}
                </span>
              )}
            </nav>
          ) : null}
        </>
      )}
    </div>
  )
}
