import { Badge } from '../../../../components/ui/badge'
import { Checkbox } from '../../../../components/ui/checkbox'
import { NativeSelect } from '../../../../components/ui/native-select'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { useState } from 'react'
import { useAppForm } from '../../../../lib/app-form'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { z } from 'zod'
import { useSuspenseQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import {
  columnFilteringFeature,
  globalFilteringFeature,
  rowPaginationFeature,
  rowSelectionFeature,
  rowSortingFeature,
  tableFeatures,
  useTable,
  type ColumnDef,
  type ColumnFilter,
  type PaginationState,
  type RowSelectionState,
  type SortingState,
} from '@tanstack/react-table'
import { resolveUpdater } from '../../../../lib/server-table'
import type { EngagementItem } from '../../../../server/private-ui-types'
import {
  bulkMoveWorkspaceEngagements,
  workspaceEngagementsOptions,
  type WorkspaceEngagementsQuery,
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

// catch+prefault: missing/invalid -> undefined (key always present, as manual validator)
const textParam = z.string().min(1).optional().catch(undefined).prefault(undefined)
const engagementsSearchSchema = z.object({
  q: textParam,
  stage: textParam,
  assignee: textParam,
  sort: textParam,
  direction: z.enum(['asc', 'desc']).optional().catch(undefined).prefault(undefined),
  page: z.coerce.number().int().positive().optional().catch(undefined).prefault(undefined),
})

type EngagementsSearch = z.infer<typeof engagementsSearchSchema>

// List identity for the query key: validated search fields only.
function engagementsQueryFor(workspaceId: number, search: EngagementsSearch): WorkspaceEngagementsQuery {
  return {
    workspaceId,
    q: search.q,
    stage: search.stage,
    assignee: search.assignee,
    sort: search.sort,
    direction: search.direction,
    page: search.page,
  }
}

const rootApi = getRouteApi('__root__')

// ROUTER-16 (clients/transactions pattern): rendered inside the root
// shell/layout, so chrome survives while this leaf suspends on a
// search-key change or its loader fails — the root boundary would drop
// the shell.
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

export const Route = createFileRoute('/workspaces/$workspaceId/engagements/')({
  validateSearch: engagementsSearchSchema,
  loaderDeps: ({ search }: { search: EngagementsSearch }) => search,
  loader: async ({ params, deps, context }: { params: { workspaceId: string }; deps: EngagementsSearch; context: { queryClient: QueryClient } }) => {
    // QUERY-10/17: mandatory awaited query() prefetch (no .catch noop);
    // engagements is critical page data and a failed load propagates to
    // the error boundary as before. The suspense read in the component
    // resolves synchronously from this entry on SSR and client nav alike.
    return context.queryClient.query(
      workspaceEngagementsOptions(engagementsQueryFor(Number(params.workspaceId), deps)),
    )
  },
  pendingComponent: RoutePending,
  errorComponent: RouteError,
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

function searchFor(search: EngagementsSearch, overrides: Partial<EngagementsSearch>): EngagementsSearch {
  const merged = { ...search, ...overrides }
  return {
    q: merged.q || undefined,
    stage: merged.stage || undefined,
    assignee: merged.assignee || undefined,
    sort: merged.sort || undefined,
    direction: merged.direction || undefined,
    page: merged.page && merged.page > 1 ? merged.page : undefined,
  }
}

function sortSearch(search: EngagementsSearch, key: string): EngagementsSearch {
  const descending = search.sort === key && search.direction !== 'desc'
  return searchFor(search, { sort: key, direction: descending ? 'desc' : 'asc', page: 1 })
}

const SORTABLE_ENGAGEMENT_KEYS = ['name', 'client', 'stage', 'assignee']

function sortingFromSearch(search: EngagementsSearch): SortingState {
  // No sort param = Go default order, which is no sort field — never a fake
  // column. Unknown sort also seeds empty; the native <Link> header still
  // reflects search.
  if (!search.sort || !SORTABLE_ENGAGEMENT_KEYS.includes(search.sort)) return []
  return [{ id: search.sort, desc: search.direction === 'desc' }]
}

function columnFiltersFromSearch(search: EngagementsSearch): ColumnFilter[] {
  const filters: ColumnFilter[] = []
  if (search.stage) filters.push({ id: 'stage', value: search.stage })
  if (search.assignee) filters.push({ id: 'assignee', value: search.assignee })
  return filters
}

// lib/server-table's manual feature set plus row selection: TABLE-08 exists
// only on this route, so the selection feature is registered locally rather
// than widening the shared lib used by members/clients/files/transactions.
const engagementsTableFeatures = tableFeatures({
  rowSortingFeature,
  rowPaginationFeature,
  columnFilteringFeature,
  globalFilteringFeature,
  rowSelectionFeature,
})
type EngagementsTableFeatures = typeof engagementsTableFeatures

function WorkspaceEngagementsPage() {
  const search: EngagementsSearch = Route.useSearch()
  const rootData = rootApi.useLoaderData()
  const { workspaceId: routeWorkspaceId } = Route.useParams()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). Hydration-safe by
  // construction: on SSR the loader await fills the dehydrated entry before
  // hydration, and on client navigation the loader awaits the same key
  // before this component commits — so the suspense read resolves
  // synchronously in both paths and never suspends cold (no mismatch, no
  // loader-page fallback needed; the old useQuery + loaderData fallback
  // is dropped). Suspend-on-keychange can only occur if the cache entry
  // is absent at commit (e.g. evicted), which the route pendingComponent
  // above covers inside the shell. signed-out/denied arrive as resolved
  // values, not throws, so the branches below render them unchanged;
  // only a failed load throws, to RouteError/the loader await. Search
  // params stay the source of truth above.
  const { data } = useSuspenseQuery(
    workspaceEngagementsOptions(engagementsQueryFor(Number(routeWorkspaceId), search)),
  )
  const queryClient = useQueryClient()
  const locale: Locale = rootData?.shell?.user?.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const [rowSelection, setRowSelection] = useState<RowSelectionState>({})
  const [moveError, setMoveError] = useState<string | null>(null)
  const navigate = Route.useNavigate()
  const okContext = data.status === 'ok' ? data.context : null
  const stageName = (id: string) => okContext?.stages.find((s) => s.id === id)?.name ?? ''
  const assigneeName = (id: string) =>
    id === 'unassigned' ? labels.unassigned : (okContext?.members.find((m) => m.id === id)?.email ?? id)
  const itemAssignee = (id: string) =>
    okContext?.members.find((m) => m.id === id)?.email ?? labels.unassigned

  const tableColumns: ColumnDef<EngagementsTableFeatures, EngagementItem>[] = [
    {
      id: 'name',
      header: labels.name,
      accessorFn: (engagement) => engagement.name,
      enableGlobalFilter: true,
      cell: ({ row }) => {
        const engagementHref: string = `/workspaces/${routeWorkspaceId}/engagements/${row.original.id}`
        return (
          <Link className="underline underline-offset-2" to={engagementHref}>
            {row.original.name}
          </Link>
        )
      },
    },
    {
      id: 'client',
      header: labels.client,
      accessorFn: (engagement) => engagement.clientName,
      enableGlobalFilter: true,
      cell: ({ row }) => {
        const clientHref: string = `/workspaces/${routeWorkspaceId}/clients/${row.original.clientId}`
        return (
          <Link className="underline underline-offset-2" to={clientHref}>
            {row.original.clientName}
          </Link>
        )
      },
    },
    {
      id: 'stage',
      header: labels.stage,
      accessorFn: (engagement) => stageName(engagement.stageId),
      enableColumnFilter: true,
    },
    {
      id: 'assignee',
      header: labels.assignee,
      accessorFn: (engagement) => itemAssignee(engagement.assigneeId),
      enableColumnFilter: true,
    },
  ]

  const seededSorting = sortingFromSearch(search)
  const seededColumnFilters = columnFiltersFromSearch(search)
  const seededPagination: PaginationState = {
    pageIndex: okContext ? Math.max(0, okContext.page - 1) : Math.max(0, (search.page ?? 1) - 1),
    // No `limit` URL param on this route (Go rejects unknown keys and fixes
    // the page size); pageSize seeds from the loader-returned limit.
    pageSize: okContext && okContext.limit > 0 ? okContext.limit : 25,
  }
  // State is seeded from URL search and synced back to the same params.
  // Native <Link> sort/pagination links and the GET facet forms stay
  // primary (no-JS); these handlers are the programmatic sync-back path.
  const syncSearch = (patch: Partial<EngagementsSearch>) => {
    void navigate({ replace: true, search: (prev: EngagementsSearch) => ({ ...prev, ...patch }) })
  }
  const table = useTable({
    features: engagementsTableFeatures,
    columns: tableColumns,
    data: okContext ? okContext.engagements : [],
    rowCount: okContext ? okContext.total : 0,
    manualSorting: true,
    manualFiltering: true,
    manualPagination: true,
    // Row ids are engagement ids so selection keys survive paging exactly
    // like the hand-rolled id list did; only canUpdate rows can be selected,
    // which keeps select-all over movable rows only by construction.
    getRowId: (engagement) => engagement.id,
    enableRowSelection: (row) => row.original.canUpdate,
    state: {
      sorting: seededSorting,
      columnFilters: seededColumnFilters,
      globalFilter: search.q || undefined,
      pagination: seededPagination,
      rowSelection,
    },
    onSortingChange: (updater) => {
      const first = resolveUpdater(updater, seededSorting)[0]
      syncSearch({
        sort: first?.id,
        direction: first ? (first.desc ? 'desc' : 'asc') : undefined,
        page: undefined,
      })
    },
    onColumnFiltersChange: (updater) => {
      const next = resolveUpdater(updater, seededColumnFilters)
      const valueOf = (id: string) => {
        const value = next.find((filter) => filter.id === id)?.value
        return typeof value === 'string' && value !== '' ? value : undefined
      }
      syncSearch({ stage: valueOf('stage'), assignee: valueOf('assignee'), page: undefined })
    },
    onGlobalFilterChange: (updater) => {
      const next = resolveUpdater(updater, search.q || undefined)
      syncSearch({ q: typeof next === 'string' && next !== '' ? next : undefined, page: undefined })
    },
    onPaginationChange: (updater) => {
      const next = resolveUpdater(updater, seededPagination)
      // searchFor/buildParams omit page ≤ 1 natively; keep that byte-encoding.
      // No `limit` sync: this route has no limit param to write.
      syncSearch({ page: next.pageIndex > 0 ? next.pageIndex + 1 : undefined })
    },
    onRowSelectionChange: (updater) => setRowSelection(resolveUpdater(updater, rowSelection)),
  })
  const selectedIds = Object.keys(rowSelection)

  // Bulk move is a JS-enhanced serverFn submit (it never had a native POST
  // twin); stage/confirm keep name+required so native validation gates it,
  // row selection stays table state above, and QUERY-19 invalidation below
  // refreshes the list on success exactly as before.
  const bulkForm = useAppForm({
    defaultValues: { stage: '', confirm: false },
    onSubmit: async ({ value }) => {
      const csrf = data.status === 'ok' ? data.csrf : null
      const wsId = okContext?.workspaceId
      if (!csrf || wsId == null) {
        setMoveError(labels.moveFailed)
        return
      }
      setMoveError(null)
      try {
        const outcome = await bulkMoveWorkspaceEngagements({
          data: { workspaceId: wsId, engagementIds: selectedIds, stageId: value.stage, confirm: true, csrf },
        })
        if (outcome.problem) {
          setMoveError(
            outcome.status === 422
              ? labels.invalidMove
              : (outcome.problem.detail ?? labels.moveFailed),
          )
          return
        }
        setRowSelection({})
        await queryClient.invalidateQueries({ queryKey: ['workspace-engagements', { workspaceId: wsId }] })
      } catch {
        setMoveError(labels.moveFailed)
      }
    },
  })

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          {labels.homeSignedOutBody}{' '}
          <Link className="underline underline-offset-2" to="/">
            {labels.home}
          </Link>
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

  const context = data.context
  const csrfToken = data.csrf
  const workspaceId = context.workspaceId
  const base = `/workspaces/${workspaceId}`
  const pagePath = `${base}/engagements`
  const page = context.page
  const limit = context.limit
  const pageCount = limit > 0 ? Math.max(1, Math.ceil(context.total / limit)) : 1
  const isEmptyList = context.totalAll === 0
  const hasFilters = Boolean(search.q || search.stage || search.assignee)
  const movable = context.engagements.filter((e) => e.canUpdate)
  const openStages = context.stages.filter((s) => !s.archived)
  // Facets: Go degrades stages/members to empty lists (never an error)
  // without the matching read permission, so an empty list means no facet UI.
  // Counts are exclude-self: each dimension ignores only its own filter
  // (stage counts ignore stage, assignee counts ignore assignee), so they
  // reflect every other active filter. Absent dimension = values-only labels.
  const hasStageFacet = context.stages.length > 0
  const hasAssigneeFacet = context.members.length > 0
  const facetLabel = (label: string, dimension: string, value: string) => {
    const count = context.facets?.[dimension]?.find((entry) => entry.value === value)?.count
    return count == null ? label : `${label} (${count})`
  }

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold">{labels.title}</h1>
          <p className="mt-1 text-sm opacity-80">{labels.context}</p>
        </div>
        <div className="flex flex-wrap gap-2">
          {context.canReadStages ? (
            <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/settings/engagement-stages" params={{ workspaceId: String(workspaceId) }}>
              {labels.manageStages}
            </Link>
          ) : null}
          {!isEmptyList && context.canCreate ? (
            <Link className={buttonVariants({ className: 'min-h-11' })} to="/workspaces/$workspaceId/engagements/new" params={{ workspaceId: String(workspaceId) }}>
              {labels.create}
            </Link>
          ) : null}
        </div>
      </header>

      {isEmptyList ? (
        <section className="flex min-h-64 flex-col items-center justify-center gap-4 px-4 text-center">
          <h2 className="text-xl font-semibold">{labels.emptyTitle}</h2>
          <p>{labels.emptyDescription}</p>
          {context.canCreate ? (
            <Link className={buttonVariants({ className: 'min-h-11' })} to="/workspaces/$workspaceId/engagements/new" params={{ workspaceId: String(workspaceId) }}>
              {labels.create}
            </Link>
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
              <Link className="underline underline-offset-2 min-h-11 content-center" to="/workspaces/$workspaceId/engagements" params={{ workspaceId: String(workspaceId) }}>
                {labels.clearFilters}
              </Link>
            ) : null}
          </form>

          {hasStageFacet || hasAssigneeFacet ? (
          <form method="get" action={pagePath} className="flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end">
            {hasStageFacet ? (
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
                    {facetLabel(stage.name, 'stage', stage.id)}
                  </option>
                ))}
              </NativeSelect>
            </div>
            ) : search.stage ? (
              <input type="hidden" name="stage" value={search.stage} />
            ) : null}
            {hasAssigneeFacet ? (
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
                <option value="unassigned">{facetLabel(labels.unassigned, 'assignee', 'unassigned')}</option>
                {context.members.map((member) => (
                  <option key={member.id} value={member.id}>
                    {facetLabel(member.email, 'assignee', member.id)}
                  </option>
                ))}
              </NativeSelect>
            </div>
            ) : search.assignee ? (
              <input type="hidden" name="assignee" value={search.assignee} />
            ) : null}
            {search.q ? <input type="hidden" name="q" value={search.q} /> : null}
            {search.sort ? <input type="hidden" name="sort" value={search.sort} /> : null}
            {search.direction ? <input type="hidden" name="direction" value={search.direction} /> : null}
            <Button type="submit" variant="outline" className="min-h-11 w-full sm:w-auto">
              {labels.apply}
            </Button>
          </form>
          ) : null}

          {search.stage || search.assignee ? (
            <ul className="flex flex-wrap gap-2" aria-label={labels.activeFilters}>
              {search.stage ? (
                <li className="flex items-center gap-2">
                  <Badge variant="outline" className="gap-1 py-3">
                    {labels.stage} {stageName(search.stage)}
                    <Link
                      className="underline underline-offset-2"
                      to="/workspaces/$workspaceId/engagements"
                      params={{ workspaceId: String(workspaceId) }}
                      search={searchFor(search, { stage: undefined, page: 1 })}
                    >
                      ×
                    </Link>
                  </Badge>
                </li>
              ) : null}
              {search.assignee ? (
                <li className="flex items-center gap-2">
                  <Badge variant="outline" className="gap-1 py-3">
                    {labels.assignee} {assigneeName(search.assignee)}
                    <Link
                      className="underline underline-offset-2"
                      to="/workspaces/$workspaceId/engagements"
                      params={{ workspaceId: String(workspaceId) }}
                      search={searchFor(search, { assignee: undefined, page: 1 })}
                    >
                      ×
                    </Link>
                  </Badge>
                </li>
              ) : null}
            </ul>
          ) : null}

          {context.engagements.length === 0 ? (
            context.total > 0 ? (
              <p role="status" className="text-sm opacity-80">
                {labels.rowsPastEnd.replace('{total}', String(context.total))}{' '}
                <Link className="underline underline-offset-2" to="/workspaces/$workspaceId/engagements" params={{ workspaceId: String(workspaceId) }} search={searchFor(search, { page: 1 })}>
                  {labels.firstPage}
                </Link>
              </p>
            ) : hasFilters ? (
              <div role="status" className="text-sm opacity-80">
                <p>{labels.noMatches}</p>
                <Link className="underline underline-offset-2" to="/workspaces/$workspaceId/engagements" params={{ workspaceId: String(workspaceId) }}>
                  {labels.clearFilters}
                </Link>
              </div>
            ) : null
          ) : (
            <>
              {context.selectable ? (
                <form
                  onSubmit={(event) => { event.preventDefault(); void bulkForm.handleSubmit() }}
                  className="flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end"
                >
                  <span className="text-sm" role="status" aria-live="polite">
                    {labels.bulkSelected.replace('{count}', String(selectedIds.length))}
                  </span>
                  <div>
                    <bulkForm.AppField name="stage">
                      {(field) => (
                        <field.NativeSelectField
                          id="bulk-engagement-stage"
                          name="stage"
                          required
                          label={labels.moveStage}
                          labelClassName="block font-medium"
                          className="mt-1 min-h-11 w-full sm:w-auto"
                        >
                          <option value="">{labels.selectStage}</option>
                          {openStages.map((stage) => (
                            <option key={stage.id} value={stage.id}>
                              {stage.name}
                            </option>
                          ))}
                        </field.NativeSelectField>
                      )}
                    </bulkForm.AppField>
                  </div>
                  <bulkForm.AppField name="confirm">
                    {(field) => (
                      <field.CheckboxField name="confirm" value="yes" required label={labels.bulkConfirm} />
                    )}
                  </bulkForm.AppField>
                  <bulkForm.SubmitButton
                    disabled={selectedIds.length === 0}
                    variant="outline" className="min-h-11 w-full sm:w-auto"
                  >
                    {labels.bulkMoveSelected}
                  </bulkForm.SubmitButton>
                  {moveError ? (
                    <p role="alert" className="w-full text-destructive">
                      {moveError}
                    </p>
                  ) : null}
                </form>
              ) : null}

              <div className="overflow-x-auto rounded-2xl">
                <table className="w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr]:border-b [&_tr]:border-border" aria-label={labels.title}>
                  <thead>
                    <tr>
                      {context.selectable ? (
                        <th>
                          <Checkbox
                            aria-label={labels.bulkMoveSelected}
                            checked={movable.length > 0 && table.getIsAllPageRowsSelected()}
                            onChange={(event) => table.toggleAllPageRowsSelected(event.target.checked)}
                          />
                        </th>
                      ) : null}
                      {table.getHeaderGroups()[0]?.headers.map((header) => {
                        const active = search.sort === header.column.id
                        const direction = active
                          ? search.direction === 'desc'
                            ? 'descending'
                            : 'ascending'
                          : undefined
                        return (
                          <th key={header.id} aria-sort={direction}>
                            <Link
                              to="/workspaces/$workspaceId/engagements"
                              params={{ workspaceId: String(workspaceId) }}
                              search={sortSearch(search, header.column.id)}
                              aria-label={labels.sortBy.replace('{name}', String(header.column.columnDef.header ?? header.column.id))}
                            >
                              <table.FlexRender header={header} />
                              {active ? (search.direction === 'desc' ? ' ↓' : ' ↑') : ''}
                            </Link>
                          </th>
                        )
                      })}
                      <th>{labels.open}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {table.getRowModel().rows.map((row) => {
                      const engagement = row.original
                      const engagementHref: string = `${pagePath}/${engagement.id}`
                      return (
                      <tr key={engagement.id}>
                        {context.selectable ? (
                          <td>
                            {engagement.canUpdate ? (
                              <Checkbox
                                checked={row.getIsSelected()}
                                onChange={(event) => row.toggleSelected(event.target.checked)}
                                aria-label={labels.bulkSelectRow.replace('{name}', engagement.name)}
                              />
                            ) : null}
                          </td>
                        ) : null}
                        {row.getAllCells().map((cell) => (
                          <td key={cell.id}>
                            <table.FlexRender cell={cell} />
                          </td>
                        ))}
                        <td>
                          <Link className="underline underline-offset-2" to={engagementHref}>
                            {labels.open}
                          </Link>
                        </td>
                      </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            </>
          )}

          {context.total > 0 ? (
            <nav className="flex flex-wrap items-center gap-3" aria-label={labels.pages}>
              {page > 1 ? (
                <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/engagements" params={{ workspaceId: String(workspaceId) }} search={searchFor(search, { page: page - 1 })}>
                  {labels.previous}
                </Link>
              ) : (
                <span className={buttonVariants({ variant: 'outline', className: 'min-h-11 pointer-events-none opacity-50' })} aria-disabled="true">
                  {labels.previous}
                </span>
              )}
              <span role="status" className="text-sm">
                {labels.pageOf.replace('{page}', String(page)).replace('{pages}', String(pageCount))}
              </span>
              {page < pageCount ? (
                <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/engagements" params={{ workspaceId: String(workspaceId) }} search={searchFor(search, { page: page + 1 })}>
                  {labels.next}
                </Link>
              ) : (
                <span className={buttonVariants({ variant: 'outline', className: 'min-h-11 pointer-events-none opacity-50' })} aria-disabled="true">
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
