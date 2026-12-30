import { RecordViews } from '../../../../components/RecordViews'
import { Badge } from '../../../../components/ui/badge'
import { FilterPanel } from '../../../../components/FilterPanel'
import { FilterActions, FilterAddCondition, FilterConditionEditor } from '../../../../components/FilterCondition'
import { Checkbox } from '../../../../components/ui/checkbox'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { Input, InputClear, InputGroup } from '../../../../components/ui/input'
import { useEffect, useRef, useState, type MouseEvent } from 'react'
import { SelectField, useAppForm } from '../../../../lib/app-form'
import { createFileRoute, getRouteApi, Link, redirect } from '@tanstack/react-router'
import { z } from 'zod'
import { useQuery, useSuspenseQuery, useQueryClient } from '@tanstack/react-query'
import { Dialog } from '../../../../components/ui/dialog'
import { newEngagementOptions } from '../../../../server/engagement-new'
import { loginReturnTo, safeReturnTo, throwSignedOut } from '../../../../lib/auth-redirects'
import { NewEngagementContent } from './new'
import { loginForPanel, usePanelReturn } from './-engagement-draft'
import { StageSetup } from './-stage-setup'
import { StageEditorNotice } from '../../../../components/stage-editor'
import {
  columnFilteringFeature,
  globalFilteringFeature,
  rowPaginationFeature,
  rowSelectionFeature,
  rowSortingFeature,
  tableFeatures,
  type ColumnDef,
  type ColumnFilter,
  type PaginationState,
} from '@tanstack/react-table'
import { useServerTable } from '../../../../lib/server-table'
import { withCommonLabels, useLabels, useLocale } from '../../../../lib/locale'
import { applyWorkspaceTerms } from '../../../../lib/workspace-terms'
import { RoutePending, TableRouteError, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { sortingFromSearch, pageCount as pageCountFor, pageRecoveryHref, usePageRecovery } from '../../../../lib/table-helpers'
import {headingPageClass, MUTED_TEXT, stickyTableHeadClass, pageStackClass, toolbarRowClass, tableCellHitClass, tableDensityCellsClass, tableDensityClass, tableRowCellLinkClass, tableSelectionActionsClass, tableStickyActionsClass, useTableDensity} from '../../../../lib/table-classes'
import { PageHeader } from '../../../../components/PageHeader'
import { FeatureSettingsLink } from '../../../../settings/FeatureSettingsLink'
import { settingsPageById } from '../../../../settings-manifest.gen'
import { SettingsLink } from '../../../../settings/SettingsLink'
import { AskAIButton } from '../../../../components/AskAIButton'
import { RecordActionsMenu, RecordSelectionBar } from '../../../../components/RecordTableActions'
import { usePageSelection } from '../../../../lib/use-page-selection'
import { listReferenceQuery } from '../../../../lib/assistant-references'
import { entityAction } from '../../../../lib/record-actions'
import { ArrowDown, ArrowUp, Briefcase, ChevronsUpDown, Layers, Pencil, Plus } from 'lucide-react'
import { StatCard } from '../../../../components/charts'
import { HiddenInputs } from '../../../../lib/search-hidden-inputs'
import { PaginationFooter } from '../../../../lib/pagination-footer'
import { EmptyState } from '../../../../lib/empty-state'
import { ServerColumnSelector, useSyncedListColumns, visibleColumnPrefs } from '../../../../components/ColumnSelector'
import { loadWorkspaceListColumns } from '../../../../server/list-views'
import { assigneeLabel } from '../../../../lib/engagement-assignee'
import type { EngagementItem } from '../../../../server/private-ui-types'
import {
  bulkMoveWorkspaceEngagements,
  workspaceEngagementsOptions,
  type WorkspaceEngagementsQuery,
} from '../../../../server/engagements'


const LABELS = withCommonLabels({
  title: 'Engagements',
  context: 'Track work across your clients.',
  signedOut: 'You are signed out',
  denied: 'Engagements are not available',
  deniedBody: 'You do not have access to engagements in this workspace.',
  homeSignedOutBody: 'Sign in to view engagements.',
  search: 'Search engagements',
  optional: '(optional)',
  searchButton: 'Search',
  clearSearch: 'Clear search',
  clearFilters: 'Clear filters',
  filters: 'Filters',
  filter: 'Filter',
  apply: 'Apply',
  cancel: 'Cancel',
  addCondition: 'Add condition',
  field: 'Field',
  operator: 'Operator',
  is: 'is',
  value: 'Value',
  removeCondition: 'Remove condition',
  stage: 'Stage',
  assignee: 'Assignee',
  all: 'All',
  unassigned: 'Unassigned',
  assigneeUnavailable: 'Assignee unavailable',
  name: 'Name',
  client: 'Client',
  create: 'Create engagement',
  close: 'Close',
  loading: 'Loading…',
  loadFailed: 'Unable to load the form. Try again.',
  sessionExpired: 'Your session expired. Reopen the form after signing in.',
  signIn: 'Sign in',
  retry: 'Try again',
  manageStages: 'Manage stages',
  addOpenStage: 'Add an open stage',
  addOpenStageBody: 'Engagements need an active Open stage. Add one in Manage stages.',
  emptyTitle: 'No engagements yet',
  terminologyLink: 'Prefer another word for engagements? Change terminology',
  noMatches: 'No engagements match these filters.',
  rowsPastEnd: 'This page is empty. {total} rows match in total.',
  firstPage: 'First page',
  previous: 'Previous',
  next: 'Next',
  pages: 'Pages',
  pageOf: 'Page {page} of {pages}',
  open: 'Open',
  actions: 'Actions',
  sortBy: 'Sort by {name}',
  sort: 'Sort',
  defaultSort: 'Default',
  direction: 'Direction',
  orderAsc: 'Ascending',
  orderDesc: 'Descending',
  moveStage: 'Move stage',
  selectStage: 'Select an open stage',
  bulkConfirm: 'I confirm this stage move.',
  bulkMoveSelected: 'Move selected',
  bulkEdit: 'Edit',
  bulkSelected: '{count} selected on this page',
  bulkSelectedOne: '1 selected on this page',
  bulkSelectPage: 'Select all eligible engagements on this page',
  bulkSelectRow: 'Select {name} for a stage move',
  bulkClear: 'Clear selection',
  bulkMoved: '{count} engagements moved.',
  bulkMovedOne: '1 engagement moved.',
  bulkRequiresJs: 'JavaScript is required to select and move engagements.',
  invalidMove: 'No engagements moved. Review the selected engagements and stage, then try again.',
  moveFailed: 'No engagements moved. Refresh the table and review the selected engagements before trying again.',
  moveUnknown: 'The result is unknown. Refresh the table and check each engagement before selecting it again.',
  activeFilters: 'Active filters',
  removeFilter: 'Remove',
}, {
  title: 'Gestiones',
  context: 'Da seguimiento al trabajo de tus clientes.',
  signedOut: 'Tu sesión terminó',
  denied: 'Las gestiones no están disponibles',
  deniedBody: 'No tienes acceso a las gestiones en este espacio de trabajo.',
  homeSignedOutBody: 'Inicia sesión para ver las gestiones.',
  search: 'Buscar gestiones',
  optional: '(opcional)',
  searchButton: 'Buscar',
  clearSearch: 'Borrar búsqueda',
  clearFilters: 'Borrar filtros',
  filters: 'Filtros',
  filter: 'Filtrar',
  apply: 'Aplicar',
  cancel: 'Cancelar',
  addCondition: 'Agregar condición',
  field: 'Campo',
  operator: 'Operador',
  is: 'es',
  value: 'Valor',
  removeCondition: 'Quitar condición',
  stage: 'Etapa',
  assignee: 'Asignado a',
  all: 'Todas',
  unassigned: 'Sin asignar',
  assigneeUnavailable: 'Asignado no disponible',
  name: 'Nombre',
  client: 'Cliente',
  create: 'Crear gestión',
  close: 'Cerrar',
  loading: 'Cargando…',
  loadFailed: 'No se pudo cargar el formulario. Vuelve a intentarlo.',
  sessionExpired: 'Tu sesión caducó. Vuelve a abrir el formulario después de iniciar sesión.',
  signIn: 'Iniciar sesión',
  retry: 'Volver a intentar',
  manageStages: 'Gestionar etapas',
  addOpenStage: 'Añadir una etapa abierta',
  addOpenStageBody: 'Las gestiones necesitan una etapa abierta activa. Añade una en Gestionar etapas.',
  emptyTitle: 'Aún no hay gestiones',
  terminologyLink: '¿Prefieres otra palabra para las gestiones? Cambia la terminología',
  noMatches: 'No hay gestiones que coincidan con estos filtros.',
  rowsPastEnd: 'Esta página está vacía. Coinciden {total} filas en total.',
  firstPage: 'Primera página',
  previous: 'Anterior',
  next: 'Siguiente',
  pages: 'Páginas',
  pageOf: 'Página {page} de {pages}',
  open: 'Abrir',
  actions: 'Acciones',
  sortBy: 'Ordenar por {name}',
  sort: 'Ordenar',
  defaultSort: 'Predeterminado',
  direction: 'Dirección',
  orderAsc: 'Ascendente',
  orderDesc: 'Descendente',
  moveStage: 'Mover etapa',
  selectStage: 'Selecciona una etapa abierta',
  bulkConfirm: 'Confirmo este cambio de etapa.',
  bulkMoveSelected: 'Mover seleccionadas',
  bulkEdit: 'Editar',
  bulkSelected: '{count} seleccionadas en esta página',
  bulkSelectedOne: '1 seleccionada en esta página',
  bulkSelectPage: 'Seleccionar todas las gestiones elegibles de esta página',
  bulkSelectRow: 'Seleccionar {name} para cambiar de etapa',
  bulkClear: 'Borrar selección',
  bulkMoved: '{count} gestiones cambiaron de etapa.',
  bulkMovedOne: '1 gestión cambió de etapa.',
  bulkRequiresJs: 'Se necesita JavaScript para seleccionar y mover gestiones.',
  invalidMove: 'No se movió ninguna gestión. Revisa las gestiones seleccionadas y la etapa, y vuelve a intentarlo.',
  moveFailed: 'No se movió ninguna gestión. Actualiza la tabla y revisa las gestiones seleccionadas antes de intentarlo de nuevo.',
  moveUnknown: 'El resultado es desconocido. Actualiza la tabla y revisa cada gestión antes de seleccionarla de nuevo.',
  activeFilters: 'Filtros activos',
  removeFilter: 'Quitar',
})

// catch+prefault: missing/invalid -> undefined (key always present, as manual validator)
const textParam = z.string().min(1).optional().catch(undefined).prefault(undefined)
const engagementsSearchSchema = z.object({
  q: textParam,
  stage: textParam,
  assignee: textParam,
  sort: textParam,
  direction: z.enum(['asc', 'desc']).optional().catch(undefined).prefault(undefined),
  page: z.coerce.number().int().positive().optional().catch(undefined).prefault(undefined),
}).transform((search) => ({ ...search, direction: search.sort ? search.direction ?? 'asc' : undefined }))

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


// ROUTER-16 (clients/transactions pattern): rendered inside the root
// shell/layout, so chrome survives while this leaf suspends on a
// search-key change or its loader fails — the root boundary would drop
// the shell.


export const Route = createFileRoute('/workspaces/$workspaceId/engagements/')({
  validateSearch: engagementsSearchSchema,
  loaderDeps: ({ search }: { search: EngagementsSearch }) => search,
  loader: async ({ params, deps, location, context }) => {
    const workspace = context.shell?.currentWorkspace
    if (workspace && String(workspace.id) === params.workspaceId && !workspace.permissions.includes('engagements:read')) {
      return { status: 'denied' as const }
    }
    // QUERY-10/17: mandatory awaited query() prefetch (no .catch noop);
    // engagements is critical page data and a failed load propagates to
    // the error boundary as before. The suspense read in the component
    // resolves synchronously from this entry on SSR and client nav alike.
    const page = await context.queryClient.query(
      workspaceEngagementsOptions(engagementsQueryFor(Number(params.workspaceId), deps)),
    )
    if (page.status === 'ok') {
      const href = pageRecoveryHref(`/workspaces/${params.workspaceId}/engagements`, location.searchStr, deps.page, page.total, page.limit)
      if (href) throw redirect({ href })
      const columnsResult = await loadWorkspaceListColumns({ data: { workspaceId: Number(params.workspaceId), list: 'engagements' } })
      if (columnsResult.status === 'signed-out') {
        throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements` })
      }
      if (columnsResult.status !== 'ok') throw new Error('Unable to load column preferences')
      return { ...page, columns: columnsResult.columns }
    }
    return page
  },
  pendingComponent: RoutePending,
  errorComponent: TableRouteError,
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


function columnFiltersFromSearch(search: EngagementsSearch): ColumnFilter[] {
  const filters: ColumnFilter[] = []
  if (search.stage) filters.push({ id: 'stage', value: search.stage })
  if (search.assignee) filters.push({ id: 'assignee', value: search.assignee })
  return filters
}

// lib/server-table's manual feature set plus row selection (TABLE-08 exists
// only on this route): features are registered locally and handed to the
// shared useServerTable, which owns the manual-mode wiring.
const engagementsTableFeatures = tableFeatures({
  rowSortingFeature,
  rowPaginationFeature,
  columnFilteringFeature,
  globalFilteringFeature,
  rowSelectionFeature,
})
type EngagementsTableFeatures = typeof engagementsTableFeatures

function NewEngagementDialog({ workspaceId, panelKey, panelTarget, onClose, onCreated }: {
  panelKey: string | null
  panelTarget: string
  workspaceId: number
  onClose: () => void
  onCreated: () => void
}) {
  const labels = useLabels(LABELS)
  const [busy, setBusy] = useState(false)
  const cancelRef = useRef<(() => void) | null>(null)
  const query = useQuery({ ...newEngagementOptions({ workspaceId }), retry: false })
  useEffect(() => {
    if (query.data?.status === 'signed-out') loginForPanel(panelKey, panelTarget)
  }, [query.data, panelKey, panelTarget])

  return (
    <Dialog surface="panel" open closeOnBackdropClick onClose={() => (cancelRef.current ?? onClose)()} title={labels.create} closeLabel={labels.close} size="form" preventClose={busy}>
      {query.isPending ? <p role="status">{labels.loading}</p> : query.data?.status === 'signed-out' ? (
        <div role="alert">
          <p>{labels.sessionExpired}</p>
          <a className={buttonVariants({ className: 'mt-4 min-h-11' })} href={loginReturnTo(safeReturnTo(panelTarget))}>{labels.signIn}</a>
        </div>
      ) : query.isError ? (
        <div role="alert">
          <p>{labels.loadFailed}</p>
          <Button type="button" variant="outline" onClick={() => void query.refetch()}>{labels.retry}</Button>
        </div>
      ) : query.data.status === 'ok' ? (
        <NewEngagementContent
          workspaceIdNum={workspaceId}
          panelTarget={panelTarget}
          loaderData={query.data}
          params={{ workspaceId: String(workspaceId) }}
          search={{}}
          onClose={onClose}
          onCreated={onCreated}
          cancelRef={cancelRef} onBusyChange={setBusy}
        />
      ) : query.data.status === 'denied' ? <p role="alert">{labels.deniedBody}</p> : null}
    </Dialog>
  )
}

function WorkspaceEngagementsPage() {
  const labels = useLabels(LABELS)
  const result = Route.useLoaderData()
  const search: EngagementsSearch = Route.useSearch()
  const { workspaceId } = Route.useParams()
  if (result.status === 'denied') return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  return <WorkspaceEngagementsContent key={JSON.stringify([workspaceId, search.q, search.stage, search.assignee, search.sort, search.direction, search.page ?? 1])} />
}

function WorkspaceEngagementsContent() {
  const search: EngagementsSearch = Route.useSearch()
  const { workspaceId: routeWorkspaceId } = Route.useParams()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited), so the read resolves
  // synchronously on SSR and client navigation — no cold suspend, no
  // loader-data fallback (the old useQuery + loaderData fallback is
  // dropped). An evicted cache entry may suspend to the route
  // pendingComponent. signed-out/denied arrive as resolved values (an
  // invalid workspaceId arrives as denied), so the branches below render
  // them unchanged; only a failed load throws, to RouteError/the loader
  // await. Search params stay the source of truth.
  const { data } = useSuspenseQuery(
    workspaceEngagementsOptions(engagementsQueryFor(Number(routeWorkspaceId), search)),
  )
  usePageRecovery(search.page, data.status === 'ok' ? data.total : undefined, data.status === 'ok' ? data.limit : undefined)
  const queryClient = useQueryClient()
  const rawLabels = useLabels(LABELS)
  const locale = useLocale()
  const density = useTableDensity()
  const loaderData = Route.useLoaderData()
  const [columns, setColumns] = useSyncedListColumns(
    Number(routeWorkspaceId),
    'engagements',
    loaderData.status === 'ok' ? loaderData.columns : null,
  )
  const [rowSelection, setRowSelection] = usePageSelection<true>(engagementsQueryFor(Number(routeWorkspaceId), search))
  const [moveError, setMoveError] = useState<string | null>(null)
  const [moveSuccess, setMoveSuccess] = useState<string | null>(null)
  const [moving, setMoving] = useState(false)
  const rootData = getRouteApi('__root__').useLoaderData()
  const okContext = data.status === 'ok' ? data.context : null
  const panelTarget = okContext ? hrefFor(`/workspaces/${okContext.workspaceId}/engagements`, search, {}) : ''
  const panelAllowed = Boolean(okContext?.canCreate && okContext.stages.some(stage => !stage.archived && stage.kind === 'open'))
  const { open: createOpen, setOpen: setCreateOpen, key: panelKey } = usePanelReturn(
    rootData?.shell?.user.id, okContext?.workspaceId ?? 0, panelTarget, panelAllowed,
  )
  const [setupSaved, setSetupSaved] = useState(false)
  const [filterOpen, setFilterOpen] = useState(false)
  const [filterFields, setFilterFields] = useState<('stage' | 'assignee')[]>([])
  const [filterValues, setFilterValues] = useState({ stage: '', assignee: '' })
  const openCreate = (event: MouseEvent<HTMLAnchorElement>) => {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    event.preventDefault()
    setCreateOpen(true)
  }
  // Panel defaults open so SSR render keeps the stage fields visible
  // exactly as before; the Edit toggle only collapses/re-expands them.
  const [bulkEditOpen, setBulkEditOpen] = useState(true)
  const navigate = Route.useNavigate()
  const labels = applyWorkspaceTerms(rawLabels, locale, okContext?.workItemLabelSingular, okContext?.workItemLabelPlural)
  const eligibleRows = okContext?.selectable ? okContext.engagements.filter((item) => item.canUpdate) : []
  const selectedIds = eligibleRows.filter((item) => rowSelection[item.id]).map((item) => item.id)
  const selectedEngagements = okContext ? okContext.engagements.filter((item) => selectedIds.includes(item.id)) : []
  useEffect(() => {
    const eligible = new Set(eligibleRows.map((item) => item.id))
    setRowSelection((current) => {
      const retained = Object.fromEntries(Object.entries(current).filter(([id, selected]) => selected && eligible.has(id)))
      return Object.keys(retained).length === Object.keys(current).length ? current : retained
    })
  }, [okContext])
  const stageName = (id: string) => okContext?.stages.find((s) => s.id === id)?.name ?? ''
  const assigneeName = (id: string) =>
    assigneeLabel(id, okContext?.members ?? [], labels)

  const tableColumns: ColumnDef<EngagementsTableFeatures, EngagementItem>[] = [
    {
      id: 'name',
      header: labels.name,
      accessorFn: (engagement) => engagement.name,
      enableGlobalFilter: true,
      cell: ({ row }) => <a className={tableRowCellLinkClass} href={`/workspaces/${encodeURIComponent(routeWorkspaceId)}/engagements/${row.original.id}`}>{row.original.name}</a>,
    },
    {
      id: 'client',
      header: labels.client,
      accessorFn: (engagement) => engagement.clientName,
      enableGlobalFilter: true,
      cell: ({ row }) => <span>{row.original.clientName}</span>,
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
      accessorFn: (engagement) => assigneeName(engagement.assigneeId),
      enableColumnFilter: true,
    },
  ]

  const seededSorting = sortingFromSearch(search, SORTABLE_ENGAGEMENT_KEYS, { orderKey: 'direction' })
  const seededColumnFilters = columnFiltersFromSearch(search)
  const seededPagination: PaginationState = {
    pageIndex: okContext ? Math.max(0, okContext.page - 1) : Math.max(0, (search.page ?? 1) - 1),
    // No `limit` URL param on this route (Go rejects unknown keys and fixes
    // the page size); pageSize seeds from the loader-returned limit.
    pageSize: okContext && okContext.limit > 0 ? okContext.limit : 25,
  }
  // State is seeded from URL search and synced back to the same params.
  // Native sort/pagination links and the GET facet forms remain primary
  // navigation; these handlers are the programmatic sync-back path.
  const syncSearch = (patch: Partial<EngagementsSearch>) => {
    void navigate({ replace: true, search: (prev: EngagementsSearch) => ({ ...prev, ...patch }) })
  }
  const columnOptions = [
    { key: 'name', label: labels.name },
    { key: 'client', label: labels.client },
    { key: 'stage', label: labels.stage },
    { key: 'assignee', label: labels.assignee },
  ]
  const visibleColumns = visibleColumnPrefs(columnOptions, columns, ['name'])
  const table = useServerTable({
    features: engagementsTableFeatures,
    columns: tableColumns,
    data: okContext ? okContext.engagements : [],
    rowCount: okContext ? okContext.total : 0,
    sorting: seededSorting,
    columnFilters: seededColumnFilters,
    globalFilter: search.q || undefined,
    pagination: seededPagination,
    rowSelection,
    // Row ids are engagement ids so selection keys survive paging exactly
    // like the hand-rolled id list did; only canUpdate rows can be selected,
    // which keeps select-all over movable rows only by construction.
    getRowId: (engagement) => engagement.id,
    enableRowSelection: (row) => row.original.canUpdate,
    onSortingChange: (next) => {
      const first = next[0]
      syncSearch({
        sort: first?.id,
        direction: first ? (first.desc ? 'desc' : 'asc') : undefined,
        page: undefined,
      })
    },
    onColumnFiltersChange: (next) => {
      const valueOf = (id: string) => {
        const value = next.find((filter) => filter.id === id)?.value
        return typeof value === 'string' && value !== '' ? value : undefined
      }
      syncSearch({ stage: valueOf('stage'), assignee: valueOf('assignee'), page: undefined })
    },
    onGlobalFilterChange: (next) => {
      syncSearch({ q: typeof next === 'string' && next !== '' ? next : undefined, page: undefined })
    },
    onPaginationChange: (next) => {
      // searchFor/buildParams omit page ≤ 1 natively; keep that byte-encoding.
      // No `limit` sync: this route has no limit param to write.
      syncSearch({ page: next.pageIndex > 0 ? next.pageIndex + 1 : undefined })
    },
    onRowSelectionChange: setRowSelection,
  })
 
  // Bulk move is a JS-enhanced serverFn submit (it never had a native POST
  // twin); stage/confirm keep name+required so native validation gates it,
  // row selection stays table state above, and QUERY-19 invalidation below
  // refreshes the list on success exactly as before.
  const moveTargets = JSON.stringify(selectedIds)
  const bulkForm = useAppForm({
    defaultValues: { stage: '', confirm: false },
    onSubmit: async ({ value }) => {
      const csrf = data.status === 'ok' ? data.csrf : null
      const wsId = okContext?.workspaceId
      if (!csrf || wsId == null || !value.confirm || !value.stage || selectedIds.length === 0 || moving) {
        setMoveError(labels.moveFailed)
        return
      }
      setMoveError(null)
      setMoveSuccess(null)
      setMoving(true)
      try {
        const outcome = await bulkMoveWorkspaceEngagements({
          data: { workspaceId: wsId, engagementIds: selectedIds, stageId: value.stage, confirm: true, csrf },
        })
        if (outcome.problem) {
          if (outcome.status >= 500) {
            setRowSelection({})
            setMoveError(labels.moveUnknown)
          } else {
            setMoveError(outcome.status === 422 ? labels.invalidMove : labels.moveFailed)
          }
        } else if (outcome.result) {
          setRowSelection({})
          setMoveSuccess(outcome.result.moved === 1 ? labels.bulkMovedOne : labels.bulkMoved.replace('{count}', String(outcome.result.moved)))
        } else {
          setRowSelection({})
          setMoveError(labels.moveUnknown)
        }
      } catch {
        setRowSelection({})
        setMoveError(labels.moveUnknown)
      } finally {
        await queryClient.invalidateQueries({ queryKey: ['workspace-engagements', { workspaceId: wsId }] })
        setMoving(false)
      }
    },
  })
  useEffect(() => {
    bulkForm.setFieldValue('confirm', false)
  }, [bulkForm, moveTargets])

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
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
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }

  const context = data.context
  const csrfToken = data.csrf
  const workspaceId = context.workspaceId
  const engagementStagesPage = settingsPageById.engagementStages
  const base = `/workspaces/${workspaceId}`
  const pagePath = `${base}/engagements`
  const page = context.page
  const limit = context.limit
  const pageCount = pageCountFor(context.total, limit)
  const isEmptyList = context.totalAll === 0
  const hasFilters = Boolean(search.q || search.stage || search.assignee)
  const movable = eligibleRows
  const engagementSelection = (row: ReturnType<typeof table.getRowModel>['rows'][number]) => (
    <Checkbox
      checked={row.getIsSelected()}
      disabled={moving || !row.getCanSelect()}
      onChange={(event) => { bulkForm.setFieldValue('confirm', false); row.toggleSelected(event.target.checked) }}
      data-record-select
      aria-label={labels.bulkSelectRow.replace('{name}', row.original.name)}
    />
  )
  const engagementActions = (engagement: EngagementItem) => (
    <RecordActionsMenu
      label={engagement.name}
      items={[entityAction('engagement', 'open', { label: labels.open, href: pagePath + '/' + engagement.id })]}
      askAI={{ reference: { kind: 'record', type: 'engagement', id: engagement.id }, label: engagement.name, summary: engagement.clientName }}
    />
  )
  const activeStages = context.stages.filter((s) => !s.archived)
  const openStages = activeStages.filter((s) => s.kind === 'open')
  const needsOpenStage = openStages.length === 0
  const showSetup = activeStages.length === 0 || (setupSaved && openStages.length > 0)
  // Facets: Go degrades stages/members to empty lists (never an error)
  // without the matching read permission, so an empty list means no facet UI.
  // Counts are exclude-self: each dimension ignores only its own filter
  // (stage counts ignore stage, assignee counts ignore assignee), so they
  // reflect every other active filter. Absent dimension = values-only labels.
  const hasStageFacet = context.stages.length > 0
  const hasAssigneeFacet = context.members.length > 0
  const filterCount = [search.stage, search.assignee].filter(Boolean).length
  const availableFields = (['stage', 'assignee'] as const).filter((field) =>
    field === 'stage' ? hasStageFacet : hasAssigneeFacet,
  )
  const setFiltersOpen = (open: boolean) => {
    if (open) {
      setFilterFields(availableFields.filter((field) => Boolean(search[field])))
      setFilterValues({ stage: search.stage ?? '', assignee: search.assignee ?? '' })
    }
    setFilterOpen(open)
  }
  const facetLabel = (label: string, dimension: string, value: string) => {
    const facet = context.facets?.[dimension]
    return facet ? `${label} (${facet.find((entry) => entry.value === value)?.count ?? 0})` : label
  }
  const listQueryValue = listReferenceQuery(search as Record<string, unknown>, ['q', 'stage', 'assignee', 'sort', 'direction', 'page'])
  const listReferenceLabel = [
    labels.title,
    search.q ? `${labels.search}: ${search.q}` : null,
    search.stage ? `${labels.stage}: ${stageName(search.stage) || labels.stage}` : null,
    search.assignee ? `${labels.assignee}: ${assigneeName(search.assignee)}` : null,
    search.sort ? `${labels.sort}: ${search.sort}` : null,
  ].filter(Boolean).join(' · ')

  return (
    <div data-record-list className={pageStackClass}>
      <PageHeader
        title={labels.title}
        description={labels.context}
        stats={context.totalAll > 0 ? (
          <div className="flex flex-wrap gap-x-5 gap-y-1">
            <StatCard inline className="min-w-0" label={labels.title} value={context.totalAll} icon={Briefcase} tone="primary" />
            {openStages.length > 0 ? (
              <StatCard inline className="min-w-0" label={labels.stage} value={openStages.length} icon={Layers} tone="warning" />
            ) : null}
          </div>
        ) : undefined}
        actions={<>
          <FeatureSettingsLink workspaceId={String(workspaceId)} scope="clients" />
          {context.canReadStages && engagementStagesPage ? (
            <SettingsLink workspaceId={String(workspaceId)} path={engagementStagesPage.path} className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}>
              {labels.manageStages}
            </SettingsLink>
          ) : null}
          {!isEmptyList && context.canCreate && openStages.length > 0 ? (
            <a className={buttonVariants({ className: 'min-h-11 w-full sm:w-auto sm:ml-auto' })} href={`${pagePath}/new`} aria-haspopup="dialog" onClick={openCreate}>
              {labels.create}
            </a>
          ) : null}
</>}
      />

      {isEmptyList ? (
        <>
          {showSetup ? (
            <StageSetup
              workspaceId={workspaceId}
              locale={locale}
              canReadStages={context.canReadStages}
              onSaved={() => {
                setSetupSaved(true)
                void queryClient.invalidateQueries({ queryKey: ['workspace-engagements', { workspaceId }] })
                void queryClient.invalidateQueries({ queryKey: ['new-engagement', { workspaceId }] })
              }}
              onCreate={() => setCreateOpen(true)}
            />
          ) : needsOpenStage ? (
            <section aria-labelledby="add-open-stage-title" className="rounded-md border border-border bg-card p-6 text-card-foreground">
              <h2 id="add-open-stage-title" className="text-lg font-semibold">{labels.addOpenStage}</h2>
              <p className="mt-1 text-sm text-muted-foreground">{labels.addOpenStageBody}</p>
              {engagementStagesPage ? (
                <SettingsLink
                  workspaceId={String(workspaceId)}
                  path={engagementStagesPage.path}
                  className={buttonVariants({ variant: 'outline', className: 'mt-4 min-h-11' })}
                >
                  {labels.manageStages}
                </SettingsLink>
              ) : null}
            </section>
          ) : (
            <EmptyState as="section" className="flex flex-col items-center gap-4 px-4 py-6 text-center" title={labels.emptyTitle}>
              {context.canCreate ? (
                <a className={buttonVariants({ className: 'min-h-11' })} href={`${pagePath}/new`} aria-haspopup="dialog" onClick={openCreate}>
                  <Plus size={16} aria-hidden /> {labels.create}
                </a>
              ) : null}
            </EmptyState>
          )}
          {context.canManageLabel ? (
            <p className="mt-4 text-sm">
              <a className="underline underline-offset-2" href={`${base}/settings/general#terminology`}>
                {labels.terminologyLink}
              </a>
            </p>
          ) : null}
        </>
      ) : (
        <>
          {needsOpenStage ? (
            <StageEditorNotice
              variant="warning"
              action={engagementStagesPage ? (
                <SettingsLink
                  workspaceId={String(workspaceId)}
                  path={engagementStagesPage.path}
                  className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
                >
                  {labels.manageStages}
                </SettingsLink>
              ) : null}
            >
              <p className="font-medium">{labels.addOpenStage}</p>
              <p className="text-sm text-muted-foreground">{labels.addOpenStageBody}</p>
            </StageEditorNotice>
          ) : null}
          <div className={toolbarRowClass}>
          <form
            method="get"
            action={pagePath}
            className="flex w-full flex-wrap items-end gap-2 sm:w-auto max-sm:[&>div:first-child]:min-w-0 max-sm:[&>div:first-child]:flex-1 max-sm:[&>button]:w-auto"
            role="search"
          >
            <div>
              <label htmlFor="engagement-search" className="block font-medium">
                {labels.search}
              </label>
              <InputGroup className="mt-1 min-h-11 w-full sm:w-auto">
                <Input
                  id="engagement-search"
                  name="q"
                  type="search"
                  maxLength={200}
                  defaultValue={search.q ?? ''}
                  placeholder={labels.search}
                />
                <InputClear aria-label={labels.clearSearch} />
              </InputGroup>
            </div>
            <HiddenInputs fields={[['stage', search.stage], ['assignee', search.assignee], ['sort', search.sort], ['direction', search.direction]]} />
            <Button type="submit" variant="outline" className="min-h-11 w-full sm:w-auto">
              {labels.searchButton}
            </Button>
            {hasFilters ? (
              <Link className="underline underline-offset-2 min-h-11 content-center" to="/workspaces/$workspaceId/engagements" params={{ workspaceId: String(workspaceId) }} search={searchFor(search, { q: undefined, stage: undefined, assignee: undefined, page: 1 })}>
                {labels.clearFilters}
              </Link>
            ) : null}
          </form>
          <ServerColumnSelector
            workspaceId={workspaceId}
            listKey="engagements"
            csrf={csrfToken}
            columns={columns}
            options={columnOptions}
            fixedKeys={['name']}
            locale={locale}
            panelId="engagements-columns"
            onColumnsChange={setColumns}
          />

          <AskAIButton
            reference={{ kind: 'list', type: 'engagements', query: listQueryValue }}
            label={listReferenceLabel}
          />
          <FilterPanel count={filterCount} labels={{ filters: labels.filters }} open={filterOpen} onOpenChange={setFiltersOpen}>
            <form method="get" action={pagePath} className="flex flex-col gap-4 p-4">
              <HiddenInputs fields={[['q', search.q], ['sort', search.sort], ['direction', search.direction], ...(!hasStageFacet ? [['stage', search.stage] as const] : []), ...(!hasAssigneeFacet ? [['assignee', search.assignee] as const] : [])]} />
              {filterFields.map((field) => (
                <FilterConditionEditor key={field}
                  field={field}
                  fields={availableFields.filter((item) => item === field || !filterFields.includes(item)).map((item) => ({ value: item, label: labels[item] }))}
                  onFieldChange={(next) => setFilterFields((current) => current.map((item) => item === field ? next : item))}
                  operator={labels.is}
                  value={{ kind: 'select', name: field, value: filterValues[field], onChange: (value) => setFilterValues((current) => ({ ...current, [field]: value })), options: field === 'stage'
                    ? [{ value: '', label: labels.all }, ...context.stages.map((stage) => ({ value: String(stage.id), label: facetLabel(stage.name, 'stage', stage.id) }))]
                    : [{ value: '', label: labels.all }, { value: 'unassigned', label: facetLabel(labels.unassigned, 'assignee', 'unassigned') }, ...context.members.map((member) => ({ value: String(member.id), label: facetLabel(member.email, 'assignee', member.id) }))] }}
                  labels={{ field: labels.field, operator: labels.operator, value: labels.value, remove: `${labels.removeCondition}: ${labels[field]}` }}
                  onRemove={() => setFilterFields((current) => current.filter((item) => item !== field))}
                />
              ))}
              {filterFields.length < availableFields.length ? (
                <FilterAddCondition label={labels.addCondition} onClick={() => {
                  const next = availableFields.find((field) => !filterFields.includes(field))
                  if (next) setFilterFields((current) => [...current, next])
                }} />
              ) : null}
              <FilterActions applyLabel={labels.apply} cancelLabel={labels.cancel} onCancel={() => setFiltersOpen(false)} />
            </form>
          </FilterPanel>
          </div>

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
                      aria-label={`${labels.removeFilter}: ${labels.stage} ${stageName(search.stage)}`}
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
                      aria-label={`${labels.removeFilter}: ${labels.assignee} ${assigneeName(search.assignee)}`}
                    >
                      ×
                    </Link>
                  </Badge>
                </li>
              ) : null}
            </ul>
          ) : null}

          {moveSuccess ? <p role="status">{moveSuccess}</p> : null}
          {moveError ? <p role="alert" className="text-destructive">{moveError}</p> : null}
          {context.selectable ? <noscript><p>{labels.bulkRequiresJs}</p></noscript> : null}

          {context.engagements.length === 0 ? (
            context.total > 0 ? (
              <EmptyState as="p" role="status" className={MUTED_TEXT} description={<>{labels.rowsPastEnd.replace('{total}', String(context.total))}{' '}</>}>
                <Link className="underline underline-offset-2" to="/workspaces/$workspaceId/engagements" params={{ workspaceId: String(workspaceId) }} search={searchFor(search, { page: 1 })}>
                  {labels.firstPage}
                </Link>
              </EmptyState>
            ) : hasFilters ? (
              <EmptyState role="status" className={MUTED_TEXT} description={labels.noMatches}>
                <Link className="underline underline-offset-2" to="/workspaces/$workspaceId/engagements" params={{ workspaceId: String(workspaceId) }} search={searchFor(search, { q: undefined, stage: undefined, assignee: undefined, page: 1 })}>
                  {labels.clearFilters}
                </Link>
              </EmptyState>
            ) : null
          ) : (
            <>
              {context.selectable && selectedIds.length > 0 ? (
                <form onSubmit={(event) => { event.preventDefault(); void bulkForm.handleSubmit() }}>
                  <bulkForm.AppForm>
                    <RecordSelectionBar
                      count={selectedIds.length}
                      summary={selectedIds.length === 1 ? labels.bulkSelectedOne : labels.bulkSelected.replace('{count}', String(selectedIds.length))}
                      onClear={() => { setRowSelection({}); bulkForm.setFieldValue('confirm', false); setMoveError(null) }}
                      askAI={selectedEngagements.map((item) => ({
                        reference: { kind: 'record', type: 'engagement', id: item.id },
                        label: item.name,
                        summary: item.clientName,
                      }))}
                      disabled={moving}
                      actions={
                        <>
                          <button
                            type="button"
                            aria-expanded={bulkEditOpen}
                            aria-controls="bulk-edit-panel"
                            onClick={() => setBulkEditOpen((open) => !open)}
                            className="inline-flex min-h-11 items-center gap-2 text-sm font-medium underline underline-offset-2"
                          >
                            <Pencil size={16} aria-hidden="true" />
                            {labels.bulkEdit}
                          </button>
                          {bulkEditOpen ? (
                            <div
                              id="bulk-edit-panel"
                              className="order-first flex w-full basis-full flex-wrap items-end gap-3 border-b border-border pb-3"
                            >
                              <div>
                                <bulkForm.AppField name="stage" listeners={{ onChange: () => bulkForm.setFieldValue('confirm', false) }}>
                                  {(field) => (
                                    <SelectField id="bulk-engagement-stage" name="stage" required label={labels.moveStage} labelClassName="block font-medium" className="mt-1 min-h-11 w-full sm:w-auto" items={[{ value: '', label: labels.selectStage }, ...openStages.map((stage) => (
                                        ({ value: String(stage.id), label: stage.name })
                                      ))]} />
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
                                {labels.apply}
                              </bulkForm.SubmitButton>
                            </div>
                          ) : null}
                        </>
                      }
                    />
                  </bulkForm.AppForm>
                </form>
              ) : null}

              <RecordViews locale={locale} records={table.getRowModel().rows.map(row => ({
                href: pagePath + '/' + row.original.id, name: row.original.name,
                context: [row.original.clientName, assigneeName(row.original.assigneeId)].filter(Boolean).join(' · '),
                value: stageName(row.original.stageId),
                selection: context.selectable && engagementSelection(row),
                actions: engagementActions(row.original),
              }))}>
                <p id="engagements-table-scroll" className="sr-only">{labels.tableScroll}</p>
              <div id="engagements-table" className="max-w-full overflow-x-auto border-y border-border focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring" role="region" aria-label={labels.title} aria-describedby="engagements-table-scroll" tabIndex={0}>
                <table className={`w-full text-left text-sm [&_tr]:border-b [&_tr]:border-border ${tableDensityCellsClass} ${tableDensityClass(density)} ${stickyTableHeadClass} ${context.selectable ? tableSelectionActionsClass : tableStickyActionsClass}`} aria-label={labels.title}>
                  <thead>
                    <tr>
                      {context.selectable ? (
                        <th scope="col">
                          <Checkbox
                            aria-label={labels.bulkSelectPage}
                            checked={selectedIds.length > 0 && selectedIds.length < movable.length ? 'indeterminate' : movable.length > 0 && selectedIds.length === movable.length}
                            disabled={moving || movable.length === 0}
                            onChange={(event) => { bulkForm.setFieldValue('confirm', false); table.toggleAllPageRowsSelected(event.target.checked) }}
                          />
                        </th>
                      ) : null}
                      {visibleColumns.map((option) => {
                        const header = table.getHeaderGroups()[0]?.headers.find((candidate) => candidate.column.id === option.key)
                        if (!header) return null
                        const active = search.sort === header.column.id
                        const direction = active
                          ? search.direction === 'desc'
                            ? 'descending'
                            : 'ascending'
                          : undefined
                        return (
                          <th key={header.id} scope="col" aria-sort={direction} className="relative">
                            <a
                              href={`${hrefFor(pagePath, search, sortSearch(search, header.column.id))}#engagements-table`}
                              aria-label={labels.sortBy.replace('{name}', String(header.column.columnDef.header ?? header.column.id))}
                              className={`inline-flex min-h-8 items-center gap-1 rounded-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${tableCellHitClass}`}
                            >
                              <table.FlexRender header={header} />
                              {active ? (
                                search.direction === 'desc' ? (
                                  <ArrowDown size={12} aria-hidden="true" />
                                ) : (
                                  <ArrowUp size={12} aria-hidden="true" />
                                )
                              ) : (
                                <ChevronsUpDown size={12} aria-hidden="true" className="text-muted-foreground" />
                              )}
                            </a>
                          </th>
                        )
                      })}
                      <th scope="col"><span className="sr-only">{labels.actions}</span></th>
                    </tr>
                  </thead>
                  <tbody>
                    {table.getRowModel().rows.map((row) => {
                      const engagement = row.original
                      return (
                      <tr key={engagement.id}>
                        {context.selectable && <td>{engagementSelection(row)}</td>}
                        {visibleColumns.map((option) => {
                          const cell = row.getAllCells().find((candidate) => candidate.column.id === option.key)
                          if (!cell) return null
                          return cell.column.id === 'name' ? (
                            <th key={cell.id} scope="row" className="relative">
                              <table.FlexRender cell={cell} />
                            </th>
                          ) : (
                            <td key={cell.id}>
                              <table.FlexRender cell={cell} />
                            </td>
                          )
                        })}
                        <td>{engagementActions(engagement)}</td>
                      </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
              </RecordViews>
            </>
          )}

          {context.total > 0 ? (
            <PaginationFooter
              page={page}
              pageCount={pageCount}
              hrefFor={(targetPage) => {
                const query = new URLSearchParams()
                for (const [key, value] of Object.entries(searchFor(search, { page: targetPage }))) {
                  if (value !== undefined && value !== null && value !== '') query.set(key, String(value))
                }
                const qs = query.toString()
                return `/workspaces/${encodeURIComponent(String(workspaceId))}/engagements${qs ? `?${qs}` : ''}`
              }}
              labels={{ previous: labels.previous, next: labels.next, pageOf: labels.pageOf }}
              navLabel={labels.pages}
            />
          ) : null}
        </>
      )}
      {createOpen && context.canCreate ? (
        <NewEngagementDialog
          panelKey={panelKey}
          panelTarget={panelTarget}
          workspaceId={workspaceId}
          onClose={() => setCreateOpen(false)}
          onCreated={() => {
            setSetupSaved(false)
            setCreateOpen(false)
            void queryClient.invalidateQueries({ queryKey: ['workspace-engagements', { workspaceId }] })
            void queryClient.invalidateQueries({ queryKey: ['new-engagement', { workspaceId }] })
          }}
        />
      ) : null}
    </div>
  )
}
