import { Select } from '../../../../components/ui/select'
import { badgeVariants } from '../../../../components/ui/badge'
import { buttonVariants } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { useEffect, useRef, useState, type FormEvent, type MouseEvent } from 'react'
import { createFileRoute, Link, redirect } from '@tanstack/react-router'
import { useSuspenseQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import {
  type ColumnDef,
  type ColumnFilter,
  type PaginationState,
} from '@tanstack/react-table'
import { useServerTable, type ServerTableFeatures } from '../../../../lib/server-table'
import {
  loadWorkspaceClients,
  workspaceClientsOptions,
  type WorkspaceClientsQuery,
} from '../../../../server/clients'
import { loadWorkspaceListViews, resolveDefaultListView } from '../../../../server/list-views'
import type { ClientField, ClientItem } from '../../../../server/private-ui-types'
import { ListViewSwitcher } from '../../../../components/ListViewSwitcher'
import { ServerColumnSelector, useSyncedListColumns, visibleColumnPrefs } from '../../../../components/ColumnSelector'
import { FilterPanel } from '../../../../components/FilterPanel'
import { FilterActions, FilterCondition } from '../../../../components/FilterCondition'
import { formatClientFilterDate } from '../../../../components/client-date'
import { useAsyncThrottler } from '@tanstack/react-pacer'
import { useAppForm } from '../../../../lib/app-form'
import { withCommonLabels, useLocale, formatDateMedium } from '../../../../lib/locale'
import { TableRouteError, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { sortingFromSearch, pageCount as pageCountFor, pageRecoveryHref, usePageRecovery } from '../../../../lib/table-helpers'
import { buildHref, clearedListHref, buildParams as buildSearchParams, type SearchParamsSerializer } from '../../../../lib/search-params'
import { throwRedirectQuery } from '../../../../lib/auth-redirects'
import { SortHeaderCell } from '../../../../lib/sort-header'
import { PaginationFooter } from '../../../../lib/pagination-footer'
import {tableClassName, headingPageClass, MUTED_TEXT, pageStackClass, toolbarRowClass, tableSkeletonRowClass, tableSkeletonCellClass, tableDensityClass, tableRowCellLinkClass, tableRowLinkClass, tableSelectionActionsClass, useTableDensity} from '../../../../lib/table-classes'
import { PageHeader } from '../../../../components/PageHeader'
import { FeatureSettingsLink } from '../../../../settings/FeatureSettingsLink'
import { AskAIButton } from '../../../../components/AskAIButton'
import { RecordActionsMenu, RecordSelectionBar } from '../../../../components/RecordTableActions'
import { usePageSelection } from '../../../../lib/use-page-selection'
import { Checkbox } from '../../../../components/ui/checkbox'
import { listReferenceQuery } from '../../../../lib/assistant-references'
import { entityAction } from '../../../../lib/record-actions'
import { useAssistantLauncher } from '../../../../lib/assistant-launcher'
import { StatCard } from '../../../../components/charts'
import { Archive, Users } from 'lucide-react'
import { HiddenInputs } from '../../../../lib/search-hidden-inputs'
import { EmptyState } from '../../../../lib/empty-state'
import { NewClientDialog } from './-new-client-dialog'
import { z } from 'zod'


const LABELS = withCommonLabels({
  title: 'Clients',
  actions: 'Actions',
  open: 'Open',
  selectRow: 'Select {name}',
  selectPage: 'Select all clients on this page',
  signedOut: 'You are signed out',
  denied: 'Clients are not available',
  deniedBody: 'You do not have access to clients in this workspace.',
  search: 'Search',
  searchPlaceholder: 'Search client details',
  newClient: 'New client',
  readOnly: 'You can view clients you have access to.',
  viewingArchived: 'Viewing archived clients. Only restore or delete them from here.',
  displayName: 'Display name',
  email: 'Email',
  phone: 'Phone',
  notes: 'Notes',
  createdAt: 'Created',
  updatedAt: 'Updated',
  archived: 'Archived',
  statusActive: 'Active',
  statusArchived: 'Archived',
  statusAll: 'All records',
  archivedLegend: 'Archive status',
  emptyTitle: 'Add your first client',
  emptyReadOnly: 'No clients to show',
  noMatches: 'No clients match these filters.',
  noResults: 'No results',
  noArchived: 'No archived clients.',
  clearFilters: 'Clear filters',
  filters: 'Filters',
  addCondition: 'Add condition',
  filterLimit: 'You can use up to 20 conditions. Remove one before adding another.',
  sort: 'Sort',
  defaultSort: 'Default',
  order: 'Direction',
  orderAsc: 'Ascending',
  orderDesc: 'Descending',
  apply: 'Apply',
  cancelFilters: 'Cancel',
  clearSearch: 'Clear search',
  addFilter: 'Add filter',
  configureFilter: 'Update field or operator',
  configureHelp: 'After changing the field or operator, update the controls before entering a value.',
  invalidFilter: 'Check the field, operator and value, then try again.',
  removeFilter: 'Remove',
  field: 'Field',
  operator: 'Operator',
  value: 'Value',
  valueTo: 'To',
  matchAll: 'Match all filters',
  matchAny: 'Match any filter',
  opEquals: 'equals',
  opContains: 'contains',
  opBefore: 'before',
  opAfter: 'after',
  opBetween: 'between',
  opIsEmpty: 'is empty',
  yes: 'Yes',
  no: 'No',
  previous: 'Previous',
  next: 'Next',
  pageSize: 'Rows per page',
  pageOf: 'Page {page} of {pages}',
  rowsPastEnd: 'This page is empty. {total} rows match in total.',
  sortBy: 'Sort by {name}',
  firstPage: 'First page',
  notSet: 'Not set',
  emptyValue: 'Not provided',
  homeSignedOutBody: 'Sign in to view clients.',
}, {
  title: 'Clientes',
  actions: 'Acciones',
  open: 'Abrir',
  selectRow: 'Seleccionar {name}',
  selectPage: 'Seleccionar todos los clientes de esta página',
  signedOut: 'Tu sesión terminó',
  denied: 'Los clientes no están disponibles',
  deniedBody: 'No tienes acceso a los clientes en este espacio de trabajo.',
  search: 'Buscar',
  searchPlaceholder: 'Buscar datos de clientes',
  newClient: 'Nuevo cliente',
  readOnly: 'Puedes ver los clientes a los que tienes acceso.',
  viewingArchived: 'Viendo clientes archivados. Desde aquí solo puedes restaurarlos o eliminarlos.',
  displayName: 'Nombre para mostrar',
  email: 'Correo electrónico',
  phone: 'Teléfono',
  notes: 'Notas',
  createdAt: 'Creado',
  updatedAt: 'Actualizado',
  archived: 'Archivados',
  statusActive: 'Activos',
  statusArchived: 'Archivados',
  statusAll: 'Todos los registros',
  archivedLegend: 'Estado de archivo',
  emptyTitle: 'Agrega tu primer cliente',
  emptyReadOnly: 'No hay clientes para mostrar',
  noMatches: 'Ningún cliente coincide con estos filtros.',
  noResults: 'Sin resultados',
  noArchived: 'No hay clientes archivados.',
  clearFilters: 'Borrar filtros',
  filters: 'Filtros',
  addCondition: 'Agregar condición',
  filterLimit: 'Puedes usar hasta 20 condiciones. Quita una antes de agregar otra.',
  sort: 'Ordenar',
  defaultSort: 'Predeterminado',
  order: 'Dirección',
  orderAsc: 'Ascendente',
  orderDesc: 'Descendente',
  apply: 'Aplicar',
  cancelFilters: 'Cancelar',
  clearSearch: 'Borrar búsqueda',

  addFilter: 'Agregar filtro',
  configureFilter: 'Actualizar campo u operador',
  configureHelp: 'Después de cambiar el campo u operador, actualiza los controles antes de introducir un valor.',
  invalidFilter: 'Comprueba el campo, el operador y el valor e inténtalo de nuevo.',
  removeFilter: 'Quitar',
  field: 'Campo',
  operator: 'Operador',
  value: 'Valor',
  valueTo: 'Hasta',
  matchAll: 'Coincidir con todos los filtros',
  matchAny: 'Coincidir con cualquier filtro',
  opEquals: 'es igual a',
  opContains: 'contiene',
  opBefore: 'antes de',
  opAfter: 'después de',
  opBetween: 'entre',
  opIsEmpty: 'está vacío',
  yes: 'Sí',
  no: 'No',
  previous: 'Anterior',
  next: 'Siguiente',
  pageSize: 'Filas por página',
  pageOf: 'Página {page} de {pages}',
  rowsPastEnd: 'Esta página está vacía. Coinciden {total} filas en total.',
  sortBy: 'Ordenar por {name}',
  firstPage: 'Primera página',
  notSet: 'Sin establecer',
  emptyValue: 'No proporcionado',
  homeSignedOutBody: 'Inicia sesión para ver los clientes.',
})

// catch+prefault: missing/invalid -> undefined (key always present, as manual validator).
// filter: repeatable param — single truthy value wrapped, array kept, non-strings/'' dropped.
// filter_value(_to): String() of string/number(/boolean) as manual; z.custom<number> keeps
// NaN/Infinity -> 'NaN'/'Infinity' (z.number() rejects both).
const clientsTextParam = z.string().min(1).optional().catch(undefined).prefault(undefined)
const clientsSearchSchema = z.object({
  q: clientsTextParam,
  sort: clientsTextParam,
  order: z.enum(['asc', 'desc']).optional().catch(undefined).prefault(undefined),
  archived: z.enum(['active', 'archived', 'all']).optional().catch(undefined).prefault(undefined),
  match: z.enum(['all', 'any']).optional().catch(undefined).prefault(undefined),
  filter: z
    .unknown()
    .transform((value) => {
      const raw = Array.isArray(value) ? value : value ? [value] : []
      const filters = raw.filter((entry): entry is string => typeof entry === 'string' && entry !== '')
      return filters.length > 0 ? filters : undefined
    })
    .optional()
    .catch(undefined)
    .prefault(undefined),
  page: z.coerce.number().int().positive().optional().catch(undefined).prefault(undefined),
  limit: z.coerce.number().int().positive().max(100).optional().catch(undefined).prefault(undefined),
  filter_field: clientsTextParam,
  filter_op: clientsTextParam,
  filter_value: z
    .union([z.string(), z.custom<number>((value) => typeof value === 'number'), z.boolean()])
    .transform((value) => String(value))
    .optional()
    .catch(undefined)
    .prefault(undefined),
  filter_value_to: z
    .union([z.string(), z.custom<number>((value) => typeof value === 'number')])
    .transform((value) => String(value))
    .optional()
    .catch(undefined)
    .prefault(undefined),
  filter_action: clientsTextParam,
})

type ClientsSearch = z.infer<typeof clientsSearchSchema>

// List identity for the query key: validated search fields only. Filter-builder
// fields (filter_field/op/value/...) are form inputs, not data identity.
function clientsQueryFor(workspaceId: number, search: ClientsSearch): WorkspaceClientsQuery {
  return {
    workspaceId,
    q: search.q,
    sort: search.sort,
    order: search.order,
    archived: search.archived,
    match: search.match,
    filters: search.filter,
    page: search.page,
    limit: search.limit,
  }
}


// ROUTER-16 (transactions pattern): rendered inside the root shell/layout,
// so chrome survives while this leaf suspends on a search-key change or
// its loader fails — the root boundary would drop the shell.


function ClientsPending() {
  const density = useTableDensity()
  const locale = useLocale()
  return (
    <div role="status" aria-busy="true" className="overflow-hidden border-y border-border">
      <table className={`${tableClassName} ${tableDensityClass(density)}`} aria-hidden="true"><tbody>
        {[0, 1, 2].map((row) => (
          <tr key={row} className={tableSkeletonRowClass}>
            <td><span className={tableSkeletonCellClass} /></td>
            <td><span className={tableSkeletonCellClass} /></td>
            <td><span className={tableSkeletonCellClass} /></td>
          </tr>
        ))}
      </tbody></table>
      <span className="sr-only">{locale === 'es' ? 'Cargando clientes…' : 'Loading clients…'}</span>
    </div>
  )
}

export const Route = createFileRoute('/workspaces/$workspaceId/clients/')({
  validateSearch: clientsSearchSchema,
  loaderDeps: ({ search }: { search: ClientsSearch }) => search,
  loader: async ({ params, deps, location, context }: { params: { workspaceId: string }; deps: ClientsSearch; location: { searchStr: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = Number(params.workspaceId)
    // QUERY-17: clients is critical page data, so await (no .catch noop);
    // a failed load propagates to the error boundary as before.
    const clientsOpts = workspaceClientsOptions(clientsQueryFor(workspaceId, deps))
    // ROUTER-43: start independent ListViews alongside page query; builder
    // probe below stays sequential on page. Gate(s) below discard it.
    const savedPromise = loadWorkspaceListViews({ data: { workspaceId, list: 'clients' } })
    savedPromise.catch(() => {})
    const page = await context.queryClient.query(clientsOpts).catch(async (error: unknown) => {
      if (!(error instanceof Error) || error.message !== 'The client list selection is invalid.' || (!deps.sort && deps.order !== 'desc')) throw error
      const fallback = await loadWorkspaceClients({
        data: { ...clientsQueryFor(workspaceId, deps), sort: undefined, order: undefined },
      }).catch(() => null)
      if (fallback?.status === 'ok' && (!deps.sort || (!SORTABLE_CLIENT_KEYS.includes(deps.sort) && !fallback.clients.fields.some((field) => field.id === deps.sort)))) {
        const params = new URLSearchParams(location.searchStr)
        params.delete('sort')
        params.delete('order')
        const query = params.toString()
        throw redirect({ href: `/workspaces/${workspaceId}/clients${query ? `?${query}` : ''}` })
      }
      throw error
    })
    let builderError = false
    if (page.status === 'ok' && deps.filter_action === 'add') {
      const value = (deps.filter_value ?? '').trim()
      const valueTo = (deps.filter_value_to ?? '').trim()
      const field = deps.filter_field ?? ''
      const op = deps.filter_op ?? ''
      if (field === 'archiveStatus' && op === 'equals' && (value === 'active' || value === 'archived' || value === 'all')) {
        throw redirect({ href: hrefFor(`/workspaces/${workspaceId}/clients`, deps, { archived: value, filter: (deps.filter ?? []).filter((entry) => !entry.startsWith('archiveStatus:')), page: 1 }) })
      }
      // The builder's "Not set" facet option submits equals:"" for a
      // choice/yes-no field; Go rejects that but accepts is_empty.
      const fieldDef = page.status === 'ok' ? page.context.fields.find((item) => item.id === field) : undefined
      const selectedOp =
        op === 'equals' && !value && (fieldDef?.type === 'single_choice' || fieldDef?.type === 'yes_no') ? 'is_empty' : op
      const timestamp = field === 'createdAt' || field === 'updatedAt'
      const submittedOp = timestamp && selectedOp === 'equals' ? 'between' : selectedOp
      const from = timestamp && value ? `${value}T${selectedOp === 'after' ? '23:59:59.999999999' : '00:00:00'}Z` : value
      const endValue = selectedOp === 'equals' ? value : valueTo
      const to = timestamp && endValue ? `${endValue}T23:59:59.999999999Z` : endValue
      const filterValue = submittedOp === 'is_empty' ? '' : submittedOp === 'between' ? `${from},${to}` : from
      if (!field || !submittedOp || (submittedOp !== 'is_empty' && !value) || (selectedOp === 'between' && !valueTo) || (deps.filter?.length ?? 0) >= 20) {
        builderError = true
      } else {
        const filters = [...(deps.filter ?? []), `${field}:${submittedOp}:${filterValue}`]
        const checked = await loadWorkspaceClients({ data: { workspaceId, ...deps, page: 1, filters } }).catch((error: unknown) => {
          if (error instanceof Error && error.message === 'The client list selection is invalid.') return null
          throw error
        })
        if (checked?.status === 'ok') {
          throw redirect({ href: hrefFor(`/workspaces/${workspaceId}/clients`, deps, { filter: filters, page: 1 }) })
        }
        if (checked) {
          // Probe result replaces the shown page; keep the cache entry
          // identical to the loader return the component falls back to.
          context.queryClient.setQueryData(clientsOpts.queryKey, checked)
          return { page: checked, saved: null, builderError: false }
        }
        builderError = true
      }
    }
    const saved = page.status === 'ok' ? await savedPromise : null
    const resolved = resolveDefaultListView(saved, location.searchStr)
    throwRedirectQuery({ baseHref: `/workspaces/${workspaceId}/clients`, redirectQuery: resolved.redirectQuery })
    if (page.status === 'ok') {
      const href = pageRecoveryHref(`/workspaces/${params.workspaceId}/clients`, location.searchStr, deps.page, page.total, page.limit)
      if (href) throw redirect({ href })
    }
    return { page, saved: resolved.result, builderError }
  },
  pendingComponent: ClientsPending,
  errorComponent: TableRouteError,
  component: WorkspaceClientsPage,
})

type FilterFieldDef = {
  key: string
  label: string
  kind: string
  choices: { value: string; label: string }[]
}

function opsForKind(kind: string): string[] {
  if (kind === 'archive') return ['equals']
  const ops = ['equals']
  if (kind === 'number' || kind === 'date') ops.push('before', 'after', 'between')
  else if (kind === 'text') ops.push('contains')
  ops.push('is_empty')
  return ops
}

// Clients serialization divergence (kept per-route): param order
// q/sort/order/archived/match, repeatable `filter`, `archived=active` and
// `match=all` elided, `page` only when > 1.
const serializeClients: SearchParamsSerializer<ClientsSearch> = (merged, params) => {
  if (merged.q) params.set('q', merged.q)
  if (merged.sort) params.set('sort', merged.sort)
  if (merged.order) params.set('order', merged.order)
  if (merged.archived && merged.archived !== 'active') params.set('archived', merged.archived)
  if (merged.match && merged.match !== 'all') params.set('match', merged.match)
  for (const filter of merged.filter ?? []) params.append('filter', filter)
  if (merged.page && merged.page > 1) params.set('page', String(merged.page))
  if (merged.limit) params.set('limit', String(merged.limit))
}

function buildParams(search: ClientsSearch, overrides: Partial<ClientsSearch>): URLSearchParams {
  return buildSearchParams(search, overrides, serializeClients)
}

function hrefFor(path: string, search: ClientsSearch, overrides: Partial<ClientsSearch>): string {
  return buildHref(path, search, overrides, serializeClients)
}

function sortHref(path: string, search: ClientsSearch, key: string): string {
  const descending = search.sort === key && search.order !== 'desc'
  return hrefFor(path, search, {
    sort: key,
    order: descending ? 'desc' : 'asc',
    page: 1,
  })
}
// Table features/setup shared via lib/server-table (useServerTable).

const SORTABLE_CLIENT_KEYS = ['displayName', 'email', 'phone', 'notes', 'createdAt', 'updatedAt']


// Clients filters are repeatable `field:op:value` params (≤20, Go-enforced),
// not one value per column. ColumnFilter value carries `op:value` (value may
// itself contain `:`); `${id}:${value}` reproduces the raw param byte-for-byte.
function columnFiltersFromSearch(search: ClientsSearch): ColumnFilter[] {
  const filters: ColumnFilter[] = []
  for (const raw of search.filter ?? []) {
    const first = raw.indexOf(':')
    const second = first < 0 ? -1 : raw.indexOf(':', first + 1)
    if (first <= 0 || second < 0) continue
    filters.push({ id: raw.slice(0, first), value: raw.slice(first + 1) })
  }
  return filters
}



function WorkspaceClientsPage() {
  const search: ClientsSearch = Route.useSearch()
  const { saved, builderError: nativeBuilderError } = Route.useLoaderData()
  const { workspaceId: routeWorkspaceId } = Route.useParams()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited), so the read resolves
  // synchronously on SSR and client navigation — no cold suspend, no
  // loader-data fallback. An evicted cache entry may suspend to the route
  // pendingComponent. placeholderData is dropped: the pending skeleton
  // supersedes QUERY-12 previous-page painting. signed-out/denied arrive
  // as resolved values (an invalid workspaceId arrives as denied), so the
  // branches below render them unchanged; only a failed load throws, to
  // RouteError/the loader await. Search params stay the source of truth.
  const { data } = useSuspenseQuery(
    workspaceClientsOptions(clientsQueryFor(Number(routeWorkspaceId), search)),
  )
  usePageRecovery(search.page, data.status === 'ok' ? data.total : undefined, data.status === 'ok' ? data.limit : undefined)
  const queryClient = useQueryClient()
  // PACER-03: trailing-only throttle (500ms, no leading) collapses an SSE burst
  // to one invalidateQueries; a single event refreshes after <=500ms. The hook
  // cancels/aborts a pending trailing run on unmount.
  const { maybeExecute: throttledRefresh } = useAsyncThrottler(
    async () => {
      await queryClient.invalidateQueries({
        queryKey: ['workspace-clients', { workspaceId: Number(routeWorkspaceId) }],
      })
    },
    { wait: 500, leading: false, trailing: true, onError: () => undefined },
  )
  useEffect(() => {
    if (data.status !== 'ok') return
    const events = new EventSource(`/workspaces/${encodeURIComponent(routeWorkspaceId)}/clients/events`)
    // QUERY-28 (UNBLOCK-D3): SSE refreshes only this workspace's clients query
    // (object-subset prefix match in query-core 5.108.7 partialMatchKey: every
    // key in the filter object must match, extra key fields ignored). Loader,
    // shell and router-owned data untouched; transport unchanged.
    const refresh = () => { void throttledRefresh() }
    events.addEventListener('client.changed', refresh)
    events.addEventListener('resync', refresh)
    return () => events.close()
  }, [data.status, throttledRefresh, routeWorkspaceId])
  const locale = useLocale()
  const labels = LABELS[locale]
  const density = useTableDensity()
  const showRowActions = useAssistantLauncher().available
  const [createOpen, setCreateOpen] = useState(false)
  const [selectedIds, setSelectedIds] = usePageSelection(clientsQueryFor(Number(routeWorkspaceId), search))
  const [builderField, setBuilderField] = useState(search.filter_field ?? 'displayName')
  const [builderOp, setBuilderOp] = useState(search.filter_op ?? 'equals')
  const [builderError, setBuilderError] = useState<string | null>(null)
  const [filterOpen, setFilterOpen] = useState(false)
  const [addingCondition, setAddingCondition] = useState(false)
  const [draftFilters, setDraftFilters] = useState<string[]>([])
  const [draftArchived, setDraftArchived] = useState<'active' | 'archived' | 'all'>('active')
  const changeFilterOpen = (open: boolean) => {
    if (open) {
      setDraftFilters((search.filter ?? []).filter((entry) => !entry.startsWith('archiveStatus:')))
      setDraftArchived(data.status === 'ok' && (data.context.archived === 'archived' || data.context.archived === 'all') ? data.context.archived : 'active')
      setBuilderError(null)
      setAddingCondition(false)
    }
    setFilterOpen(open)
  }
  const limitFormRef = useRef<HTMLFormElement>(null)
  // SDK Selects are controlled from builder state; re-sync from search on navigation (the former DOM-ref sync).
  useEffect(() => {
    setBuilderField(search.filter_field ?? 'displayName')
    setBuilderOp(search.filter_op ?? 'equals')
  }, [search.filter_field, search.filter_op])
  const [columns, setColumns] = useSyncedListColumns(
    routeWorkspaceId,
    'clients',
    saved?.status === 'ok' ? saved.views : null,
  )
  const navigate = Route.useNavigate()
  const formatDate = (value: string) => (!value ? labels.emptyValue : formatDateMedium(locale, value))
  const blank = (value: string) => (value.trim() === '' ? labels.emptyValue : value)
  // Facets are values-only: without the matching read permission Go degrades
  // custom fields/choices to empty (never an error), so the builder falls
  // back to builtin fields and a plain value input — no empty facet dropdown.
  const customFields: FilterFieldDef[] = (data.status === 'ok' ? data.fields : []).map((field: ClientField) => ({
    key: field.id,
    label: field.label,
    kind: field.type,
    choices: field.choices.map((choice) => ({ value: choice.value, label: choice.label })),
  }))
  const columnDefs: { key: string; label: string; render: (client: ClientItem) => string }[] = [
    { key: 'displayName', label: labels.displayName, render: (client) => client.displayName },
    { key: 'id', label: 'ID', render: (client) => client.id },
    { key: 'email', label: labels.email, render: (client) => blank(client.email) },
    { key: 'phone', label: labels.phone, render: (client) => blank(client.phone) },
    { key: 'notes', label: labels.notes, render: (client) => blank(client.notes) },
    { key: 'createdAt', label: labels.createdAt, render: (client) => formatDate(client.createdAt) },
    { key: 'updatedAt', label: labels.updatedAt, render: (client) => formatDate(client.updatedAt) },
    ...customFields.map((field) => ({
      key: field.key,
      label: field.label,
      render: (client: ClientItem) => {
        const raw = client.customValues[field.key] ?? ''
        if (field.kind === 'yes_no' && raw !== '') return raw === 'true' ? labels.yes : labels.no
        return blank(raw)
      },
    })),
  ]
  // Server-backed column prefs are applied before the table; displayName is a
  // fixed identifier and stays pinned first.
  const shownColumns = visibleColumnPrefs(
    columnDefs.map(({ key, label }) => ({ key, label })),
    columns,
    ['displayName'],
  ).map((option) => columnDefs.find((column) => column.key === option.key)).filter((column): column is (typeof columnDefs)[number] => Boolean(column))
  const desktopColumns = shownColumns
  const globalFilterKeys = new Set([
    'displayName',
    'email',
    'phone',
    'notes',
    ...customFields.filter((field) => field.kind === 'text').map((field) => field.key),
  ])
  const tableColumns: ColumnDef<ServerTableFeatures, ClientItem>[] = desktopColumns.map((column) => ({
    id: column.key,
    header: column.label,
    accessorFn: (client: ClientItem) =>
      column.key === 'displayName'
        ? client.displayName
        : column.key === 'email'
          ? client.email
          : column.key === 'phone'
            ? client.phone
            : column.key === 'notes'
              ? client.notes
              : column.key === 'createdAt'
                ? client.createdAt
                : column.key === 'updatedAt'
                  ? client.updatedAt
                  : column.key === 'id'
                    ? client.id
                    : (client.customValues[column.key] ?? ''),
    enableSorting: column.key !== 'id',
    enableColumnFilter: column.key !== 'id',
    enableGlobalFilter: globalFilterKeys.has(column.key),
    cell: ({ row }) => column.render(row.original),
  }))
  const seededSorting = sortingFromSearch(search, [...SORTABLE_CLIENT_KEYS, ...customFields.map((field) => field.key)])
  const seededColumnFilters = columnFiltersFromSearch(search)
  const seededPagination: PaginationState = {
    pageIndex: data.status === 'ok' ? Math.max(0, data.page - 1) : Math.max(0, (search.page ?? 1) - 1),
    // Go limit is 1..100 (default 50); no Infinity/"all rows" spelling here.
    pageSize: search.limit ?? (data.status === 'ok' ? data.limit : 50),
  }
  // State is seeded from URL search and synced back to the same params.
  // Native <a> sort/pagination links and GET filter forms stay primary
  // navigation; these handlers are the programmatic sync-back path.
  const syncSearch = (patch: Partial<ClientsSearch>) => {
    void navigate({ replace: true, search: (prev: ClientsSearch) => ({ ...prev, ...patch }) })
  }
  // FORM-29 pilot (UNBLOCK-R10): the q search GET form is JS-enhanced with
  // react-form and keeps method="get" action={pagePath} + hidden carry-over
  // inputs. handleSubmit writes the same state to URL search via navigate()
  // (push, like a native GET): q set/emptied, page reset. Back/forward then
  // restores filters from the URL, and the effect below re-seeds the field
  // from search.q.
  const searchForm = useAppForm({
    defaultValues: { q: search.q ?? '' },
    onSubmit: async ({ value }) => {
      void navigate({
        search: (prev: ClientsSearch) => ({
          ...prev,
          q: value.q !== '' ? value.q : undefined,
          page: undefined,
        }),
      })
    },
  })
  useEffect(() => {
    // Only URL-driven q changes (back/forward, links, submit) land here;
    // typing changes form state alone, so this never clobbers typing.
    searchForm.setFieldValue('q', search.q ?? '')
    // eslint-disable-next-line react-hooks/exhaustive-deps -- searchForm identity is stable; q is the trigger
  }, [search.q])
  const onSearchSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    void searchForm.handleSubmit()
  }
  const table = useServerTable({
    columns: tableColumns,
    getRowId: (row) => row.id,
    data: data.status === 'ok' ? data.rows : [],
    rowCount: data.status === 'ok' ? data.total : 0,
    sorting: seededSorting,
    columnFilters: seededColumnFilters,
    globalFilter: search.q || undefined,
    pagination: seededPagination,
    onSortingChange: (next) => {
      const first = next[0]
      syncSearch({
        sort: first ? first.id : undefined,
        order: first ? (first.desc ? 'desc' : 'asc') : undefined,
        page: undefined,
      })
    },
    onColumnFiltersChange: (next) => {
      const raws = next
        .filter((filter) => typeof filter.value === 'string' && filter.value !== '')
        .map((filter) => `${filter.id}:${filter.value as string}`)
        .slice(0, 20)
      syncSearch({ filter: raws.length > 0 ? raws : undefined, page: undefined })
    },
    onGlobalFilterChange: (next) => {
      syncSearch({ q: typeof next === 'string' && next !== '' ? next : undefined, page: undefined })
    },
    onPaginationChange: (next) => {
      syncSearch({
        // buildParams omits page ≤ 1 natively; keep that byte-encoding.
        page: next.pageIndex > 0 ? next.pageIndex + 1 : undefined,
        limit: Number.isFinite(next.pageSize) ? next.pageSize : undefined,
      })
    },
  })

  // Reachable despite the layout beforeLoad redirect: the shell check runs
  // before this page's own query, so a session that expires or is revoked
  // in between (or a denied workspace for the branch below) lands here.
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2">
          {labels.homeSignedOutBody}{' '}
          <Link className="text-primary underline underline-offset-4 hover:text-primary/80" to="/">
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
  const workspaceId = context.workspaceId
  const base = `/workspaces/${workspaceId}`
  const pagePath = `${base}/clients`
  const detailParams = new URLSearchParams({ list: buildParams(search, {}).toString() || 'all=1' })
  const clientHref = (client: ClientItem) => `${pagePath}/${client.id}?${detailParams}`
  const page = context.page
  const limit = context.limit
  const pageCount = pageCountFor(context.total, limit)
  const isEmptyList = context.totalAll === 0
  const filters = context.filters
  const archived = context.archived === 'archived' || context.archived === 'all' ? context.archived : 'active'
  const hasFilters = filters.length > 0 || archived !== 'active'
  const filterCount = filters.length + (archived !== 'active' ? 1 : 0)
  const selectedClients = context.clients.filter((client) => selectedIds[client.id])
  const pageSelected = context.clients.filter((client) => selectedIds[client.id]).length

  const builtinFields: FilterFieldDef[] = [
    { key: 'displayName', label: labels.displayName, kind: 'text', choices: [] },
    { key: 'archiveStatus', label: labels.archivedLegend, kind: 'archive', choices: [] },
    { key: 'email', label: labels.email, kind: 'text', choices: [] },
    { key: 'phone', label: labels.phone, kind: 'text', choices: [] },
    { key: 'notes', label: labels.notes, kind: 'text', choices: [] },
    { key: 'createdAt', label: labels.createdAt, kind: 'date', choices: [] },
    { key: 'updatedAt', label: labels.updatedAt, kind: 'date', choices: [] },
  ]
  const filterFields = [...builtinFields, ...customFields]
  const selectedField = filterFields.find((field) => field.key === builderField) ?? builtinFields[0]
  const selectedOps = opsForKind(selectedField.kind)
  const effectiveOp = selectedOps.includes(builderOp) ? builderOp : selectedOps[0]
  // Facet counts (exclude-self-filter over the full filtered set): a
  // present dimension suffixes its options with ` (count)`; an absent
  // dimension (degraded response) keeps today's values-only options.
  // The custom-field "" bucket is the unset count for that field.
  const facetEntries = (dim: string) => context.facets?.[dim]
  const facetCount = (dim: string, value: string) => facetEntries(dim)?.find((entry) => entry.value === value)?.count
  const withFacetCount = (dim: string, value: string, label: string) =>
    facetEntries(dim) ? `${label} (${facetCount(dim, value) ?? 0})` : label
  const selectedUnsetCount = facetCount(selectedField.key, '')
  const opLabel = (op: string) =>
    op === 'contains'
      ? labels.opContains
      : op === 'before'
        ? labels.opBefore
        : op === 'after'
          ? labels.opAfter
          : op === 'between'
            ? labels.opBetween
            : op === 'is_empty'
              ? labels.opIsEmpty
              : labels.opEquals
  const fieldLabel = (key: string) =>
    filterFields.find((field) => field.key === key)?.label ?? key
  const filterValueLabel = (filter: { field: string; op: string; value: string }) => {
    if (filter.op === 'is_empty') return labels.opIsEmpty
    const def = filterFields.find((field) => field.key === filter.field)
    if (def?.kind === 'yes_no') return filter.value === 'true' ? labels.yes : filter.value === 'false' ? labels.no : filter.value
    if (def?.kind === 'single_choice') {
      return filter.value
        .split(',')
        .map((part) => def.choices.find((choice) => choice.value === part)?.label ?? part)
        .join(', ')
    }
    if (def?.kind === 'date' && filter.op === 'between') {
      const [from = '', to = ''] = filter.value.split(',')
      return `${formatClientFilterDate(from, locale, labels.emptyValue)} ${labels.opBetween} ${formatClientFilterDate(to, locale, labels.emptyValue)}`
    }
    return filter.value
  }


  const listQueryValue = listReferenceQuery(search as Record<string, unknown>, ['q', 'sort', 'order', 'archived', 'match', 'filter', 'page', 'limit'])
  const listReferenceLabel = [
    labels.title,
    search.q ? `${labels.search}: ${search.q}` : null,
    filters.length > 0 ? `${labels.filters}: ${filters.length}` : null,
    archived !== 'active' ? `${labels.archivedLegend}: ${archived === 'all' ? labels.statusAll : labels.statusArchived}` : null,
    search.match === 'any' ? labels.matchAny : null,
    search.sort ? `${labels.sort}: ${fieldLabel(search.sort)}` : null,
  ].filter(Boolean).join(' · ')

  function onAddFilter(event: FormEvent<HTMLFormElement>, apply = false) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    const field = filterFields.find((item) => item.key === form.get('filter_field'))
    const op = String(form.get('filter_op') ?? '')
    if (!field || !opsForKind(field.kind).includes(op)) {
      setBuilderError(labels.invalidFilter)
      return
    }
    const value = String(form.get('filter_value') ?? '').trim()
    const valueTo = String(form.get('filter_value_to') ?? '').trim()
    if (field.kind === 'archive') {
      if (value !== 'active' && value !== 'archived' && value !== 'all') {
        setBuilderError(labels.invalidFilter)
        return
      }
      setBuilderError(null)
      if (apply) {
        const match = String(form.get('match') ?? '')
        const params = buildParams(search, { filter: draftFilters, archived: value, page: 1, match: match === 'any' ? 'any' : undefined })
        window.location.href = `${pagePath}?${params.toString()}`
      } else {
        setDraftArchived(value)
        setAddingCondition(false)
      }
      return
    }
    // "Not set" facet option: equals:"" means is_empty for choice/yes-no.
    const unsetSelection =
      op === 'equals' && !value && (field.kind === 'single_choice' || field.kind === 'yes_no')
    const timestamp = field.key === 'createdAt' || field.key === 'updatedAt'
    const submittedOp = unsetSelection ? 'is_empty' : timestamp && op === 'equals' ? 'between' : op
    let filterValue = value
    if (op === 'between') {
      if (!value || !valueTo) {
        setBuilderError(labels.value)
        return
      }
      filterValue = `${value},${valueTo}`
    } else if (op !== 'is_empty' && !value && !unsetSelection) {
      setBuilderError(labels.value)
      return
    }
    if (submittedOp === 'is_empty') filterValue = ''
    if (filterValue && timestamp) {
      const [from, to] = filterValue.split(',')
      const start = `${from}T${op === 'after' ? '23:59:59.999999999' : '00:00:00'}Z`
      filterValue = op === 'equals' || op === 'between'
        ? `${start},${op === 'equals' ? from : to}T23:59:59.999999999Z`
        : start
    }
    const next = [...draftFilters, `${field.key}:${submittedOp}:${filterValue}`]
    if (next.length > 20) {
      setBuilderError(labels.filterLimit)
      return
    }
    setBuilderError(null)
    if (apply) {
      const match = String(form.get('match') ?? '')
      const params = buildParams(search, { filter: next, archived: draftArchived, page: 1, match: match === 'any' ? 'any' : undefined })
      window.location.href = `${pagePath}?${params.toString()}`
      return
    }
    setDraftFilters(next)
    setAddingCondition(false)
  }

  function onPanelSubmit(event: FormEvent<HTMLFormElement>) {
    const submitter = (event.nativeEvent as SubmitEvent).submitter as HTMLButtonElement | null
    if (submitter?.name === 'filter_action' && submitter.value === 'add') onAddFilter(event)
    else if (addingCondition) onAddFilter(event, true)
  }

  // The New client anchors keep href={.../new}; the click handler opens the same
  // create in the SDK Dialog (NewClientDialog owns trap/Esc/focus-restore via ui/dialog).
  // No key handling here: Enter on an anchor fires click natively.
  // shortcut: modified/non-primary clicks keep native new-tab behavior; drop guard if anchors become buttons.
  const openNewClientDialog = (event: MouseEvent<HTMLAnchorElement>) => {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    event.preventDefault()
    setCreateOpen(true)
  }

  return (
    <div data-record-list className={pageStackClass}>
      <PageHeader
        actions={<>
          <FeatureSettingsLink workspaceId={String(workspaceId)} scope="clients" />
        {!isEmptyList && context.canCreate ? (
            <a className={buttonVariants({ variant: 'default', className: 'min-h-11 sm:ml-auto' })} href={`${pagePath}/new`} aria-haspopup="dialog" onClick={openNewClientDialog}>
              {labels.newClient}
            </a>
          ) : null}
        </>}
        title={labels.title}
        stats={context.totalAll > 0 ? (
          <div className="flex flex-wrap gap-x-5 gap-y-1">
            <StatCard inline className="min-w-0" label={labels.title} value={context.totalAll} icon={Users} tone="success" />
            {context.archivedCount > 0 ? (
              <StatCard inline className="min-w-0" label={labels.archived} value={context.archivedCount} icon={Archive} tone="muted" />
            ) : null}
          </div>
        ) : undefined}

      />

      {!isEmptyList && !context.canUpdate ? (
        <p className={MUTED_TEXT}>{labels.readOnly}</p>
      ) : null}

      {isEmptyList && !hasFilters && !search.q ? (
        <EmptyState as="section" className="flex flex-col items-center gap-4 px-4 py-6 text-center" title={context.canCreate ? labels.emptyTitle : labels.emptyReadOnly}>
          {context.canCreate ? (
            <a className={buttonVariants({ variant: 'default', className: 'min-h-11' })} href={`${pagePath}/new`} aria-haspopup="dialog" onClick={openNewClientDialog}>
              {labels.newClient}
            </a>
          ) : null}
        </EmptyState>
      ) : (
        <>
          <div className={toolbarRowClass}>
          <form
            method="get"
            action={pagePath}
            onSubmit={onSearchSubmit}
            className="flex w-full flex-wrap items-end gap-2 sm:w-auto max-sm:[&>div:first-child]:min-w-0 max-sm:[&>div:first-child]:flex-1 max-sm:[&>button]:w-auto"
          >
            <searchForm.AppForm>
            <div>
              {/* SDK-050 eval: no InputClear — landed ui/input exports no InputGroup/InputClear, and TanStack TextField owns the value; native type="search" clear suffices. */}
              <searchForm.AppField name="q">
                {(field) => (
                  <field.TextField
                    id="client-search"
                    name="q"
                    type="search"
                    placeholder={labels.searchPlaceholder}
                    label={labels.search}
                    labelClassName="block font-medium"
                    className="mt-1 min-h-11 w-full sm:w-auto"
                  />
                )}
              </searchForm.AppField>
            </div>
            <HiddenInputs fields={[['sort', search.sort], ['order', search.order], ['archived', archived === 'active' ? undefined : archived], ['match', search.match], ['filter', (search.filter ?? []).filter((entry) => !entry.startsWith('archiveStatus:'))], ['limit', search.limit]]} />
            <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full sm:w-auto' })}>
              {labels.search}
            </button>
            </searchForm.AppForm>
          </form>
          <ServerColumnSelector
            workspaceId={workspaceId}
            listKey="clients"
            csrf={data.csrf}
            columns={columns}
            options={columnDefs.map(({ key, label }) => ({ key, label }))}
            fixedKeys={['displayName']}
            locale={locale}
            panelId="clients-columns"
            onColumnsChange={setColumns}
          />
          <AskAIButton
            reference={{ kind: 'list', type: 'clients', query: listQueryValue }}
            label={listReferenceLabel}
          />
          <FilterPanel count={filterCount} labels={{ filters: labels.filters }} open={filterOpen} onOpenChange={changeFilterOpen}>
          <form method="get" action={pagePath} onSubmit={onPanelSubmit} className="flex flex-col gap-4 p-4">
            <HiddenInputs fields={[['q', search.q], ['sort', search.sort], ['order', search.order], ['filter', draftFilters], ['limit', search.limit], ['match', draftFilters.length > 1 ? undefined : search.match]]} />
            <FilterCondition
              field={labels.archivedLegend}
              operator={labels.opEquals}
              value={<Select aria-label={labels.archivedLegend} name="archived" value={draftArchived} onValueChange={(value) => {
                if (value === 'active' || value === 'archived' || value === 'all') setDraftArchived(value)
              }} items={[
                { value: 'active', label: labels.statusActive },
                { value: 'archived', label: labels.statusArchived },
                { value: 'all', label: labels.statusAll },
              ]} />}
            />


          {draftFilters.length >= 20 && !builderError ? <p role="status" className="text-sm">{labels.filterLimit}</p> : null}
          {draftFilters.length > 0 ? (
            <ul className="flex flex-wrap gap-2" aria-label={labels.filters}>
              {draftFilters.map((raw, index) => {
                const [field, op, ...value] = raw.split(':')
                return <li key={index}><FilterCondition
                  field={fieldLabel(field)}
                  operator={opLabel(op)}
                  value={filterValueLabel({ field, op, value: value.join(':') })}
                  removeLabel={`${labels.removeFilter}: ${fieldLabel(field)}`}
                  onRemove={() => setDraftFilters((current) => current.filter((_, i) => i !== index))}
                /></li>
              })}
            </ul>
          ) : null}
          {addingCondition ? <div className="grid gap-2 sm:grid-cols-condition-editor sm:items-end">
            <noscript><p>{labels.configureHelp}</p></noscript>
            <div>
              <label htmlFor="filter-field" className="block font-medium">
                {labels.field}
              </label>
              <Select
                id="filter-field"
                name="filter_field"
                className="mt-1 min-h-11 w-full sm:w-auto"
                value={selectedField.key}
                items={filterFields.map((field) => ({ value: field.key, label: field.label }))}
                onValueChange={(next) => {
                  const value = typeof next === 'string' ? next : ''
                  const found = filterFields.find((field) => field.key === value)
                  setBuilderField(value)
                  setBuilderOp(found ? opsForKind(found.kind)[0] : 'equals')
                }}
              />
            </div>
            <div>
              <label htmlFor="filter-op" className="block font-medium">
                {labels.operator}
              </label>
              <Select
                id="filter-op"
                name="filter_op"
                className="mt-1 min-h-11 w-full sm:w-auto"
                value={effectiveOp}
                items={selectedOps.map((op) => ({ value: op, label: opLabel(op) }))}
                onValueChange={(next) => setBuilderOp(typeof next === 'string' ? next : '')}
              />
            </div>
            {effectiveOp !== 'is_empty' ? (
              <div>
                <label htmlFor="filter-value" className="block font-medium">
                  {labels.value}
                </label>
                {selectedField.kind === 'archive' ? (
                  <Select id="filter-value" name="filter_value" className="mt-1 min-h-11 w-full sm:w-auto" defaultValue={draftArchived} items={[{ value: 'active', label: labels.statusActive }, { value: 'archived', label: labels.statusArchived }, { value: 'all', label: labels.statusAll }]} />
                ) : selectedField.kind === 'yes_no' && effectiveOp === 'equals' ? (
                  <Select id="filter-value" name="filter_value" className="mt-1 min-h-11 w-full sm:w-auto" defaultValue={search.filter_value ?? 'true'} items={[{ value: 'true', label: withFacetCount(selectedField.key, 'true', labels.yes) }, { value: 'false', label: withFacetCount(selectedField.key, 'false', labels.no) }, ...(selectedUnsetCount !== undefined ? [{ value: '', label: `${labels.notSet} (${selectedUnsetCount})` }] : [])]} />
                ) : selectedField.kind === 'single_choice' && effectiveOp === 'equals' && selectedField.choices.length > 0 ? (
                  <Select id="filter-value" name="filter_value" className="mt-1 min-h-11 w-full sm:w-auto" defaultValue={search.filter_value ?? selectedField.choices[0]?.value ?? ''} items={[...selectedField.choices.map((choice) => ({ value: choice.value, label: withFacetCount(selectedField.key, choice.value, choice.label) })), ...(selectedUnsetCount !== undefined ? [{ value: '', label: `${labels.notSet} (${selectedUnsetCount})` }] : [])]} />
                ) : (
                  <Input
                    id="filter-value"
                    name="filter_value"
                    defaultValue={search.filter_value}
                    type={selectedField.kind === 'date' ? 'date' : selectedField.kind === 'number' ? 'number' : 'text'}
                    step={selectedField.kind === 'number' ? 'any' : undefined}
                    className="mt-1 min-h-11 w-full sm:w-auto"
                  />
                )}
              </div>
            ) : null}
            {effectiveOp === 'between' ? (
              <div>
                <label htmlFor="filter-value-to" className="block font-medium">
                  {labels.valueTo}
                </label>
                <Input
                  id="filter-value-to"
                  name="filter_value_to"
                  defaultValue={search.filter_value_to}
                  type={selectedField.kind === 'date' ? 'date' : selectedField.kind === 'number' ? 'number' : 'text'}
                  step={selectedField.kind === 'number' ? 'any' : undefined}
                  className="mt-1 min-h-11 w-full sm:w-auto"
                />
              </div>
            ) : null}

            {builderError || nativeBuilderError ? (
              <p role="alert" className="text-destructive">
                {nativeBuilderError ? labels.invalidFilter : builderError}
              </p>
            ) : null}
          </div> : null}
          <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11 self-start' })} onClick={() => { if (addingCondition) document.getElementById('client-add-condition')?.click(); else setAddingCondition(true) }}> {labels.addCondition}</button>
          <button id="client-add-condition" type="submit" name="filter_action" value="add" hidden />
          {draftFilters.length > 1 ? (
            <div>
              <label htmlFor="client-match" className="block font-medium">
                {labels.operator}
              </label>
              <Select
                id="client-match"
                name="match"
                defaultValue={context.match}
                items={[{ value: 'all', label: labels.matchAll }, { value: 'any', label: labels.matchAny }]}
                className="mt-1 min-h-11"
              />
            </div>
          ) : null}
            <FilterActions applyLabel={labels.apply} cancelLabel={labels.cancelFilters} onCancel={() => changeFilterOpen(false)} clearLabel={labels.clearFilters} onClear={() => { setDraftFilters([]); setDraftArchived('active'); setAddingCondition(false) }} />
          </form>
          </FilterPanel>
            <ListViewSwitcher
              workspaceId={workspaceId}
              listKey="clients"
              csrf={data.csrf}
              initialViews={saved?.status === 'ok' ? saved.views : null}
              currentQuery={(() => {
                const params = buildParams(search, {})
                params.delete('q')
                params.delete('page')
                params.delete('limit')
                return params.toString()
              })()}
              currentQ={search.q}
              locale={locale}
              onApplied={(query) => {
                const target = query || 'all=1'
                const params = new URLSearchParams(target)
                const raw: Record<string, string | string[]> = {}
                for (const key of new Set(params.keys())) {
                  const values = params.getAll(key)
                  raw[key] = values.length > 1 ? values : values[0]
                }
                const parsed = clientsSearchSchema.parse(raw)
                // Validated-empty (incl. the `all=1` clear sentinel) must stay
                // in the URL verbatim: typed search would serialize bare and
                // the loader's default-view redirect would bounce it back.
                if (Object.values(parsed).every((value) => value === undefined)) {
                  window.location.href = `${pagePath}?${target}`
                  return
                }
                void navigate({ search: parsed })
              }}
            />
          </div>

          {archived === 'archived' ? <p className={MUTED_TEXT}>{labels.viewingArchived}</p> : null}

          {hasFilters ? (
            <div className="flex flex-col gap-3">
              <ul className="flex flex-wrap gap-2" aria-label={labels.filters}>
                {archived !== 'active' ? (
                  <li>
                    <span className={badgeVariants({ variant: 'outline', className: 'gap-1 py-3' })}>
                      {labels.archivedLegend}: {archived === 'archived' ? labels.statusArchived : labels.statusAll}
                      <a
                        className="text-primary underline underline-offset-4 hover:text-primary/80"
                        href={clearedListHref(pagePath, buildParams(search, { archived: undefined, filter: (search.filter ?? []).filter((entry) => !entry.startsWith('archiveStatus:')), page: 1 }))}
                        aria-label={`${labels.removeFilter}: ${labels.archivedLegend}`}
                      >×</a>
                    </span>
                  </li>
                ) : null}
                {filters.map((filter, index) => {
                  const ordinaryFilters = (search.filter ?? []).filter((entry) => !entry.startsWith('archiveStatus:'))
                  const remaining = ordinaryFilters.filter((_, i) => i !== index)
                  return (
                    <li key={`${filter.field}:${filter.op}:${filter.value}:${index}`} className="flex items-center gap-2">
                      <span className={badgeVariants({ variant: 'outline', className: 'gap-1 py-3' })}>
                        {fieldLabel(filter.field)} {opLabel(filter.op)} {filterValueLabel(filter)}
                        <a
                          className="text-primary underline underline-offset-4 hover:text-primary/80"
                          href={clearedListHref(pagePath, buildParams(search, { archived: archived === 'active' ? undefined : archived, filter: remaining.length > 0 ? remaining : undefined, page: 1 }))}
                          aria-label={`${labels.removeFilter}: ${fieldLabel(filter.field)}`}
                        >
                          ×
                        </a>
                      </span>
                    </li>
                  )
                })}
              </ul>
            </div>
          ) : null}

          <div className="overflow-hidden border-y border-border">
          {context.clients.length === 0 ? (
            context.total > 0 ? (
              <EmptyState as="p" role="status" className={MUTED_TEXT} description={<>{labels.rowsPastEnd.replace('{total}', String(context.total))}{' '}</>}>
                <a className="text-primary underline underline-offset-4 hover:text-primary/80" href={hrefFor(pagePath, search, { page: 1 })}>
                  {labels.firstPage}
                </a>
              </EmptyState>
            ) : archived === 'archived' && filters.length === 0 && !search.q ? (
              <EmptyState as="p" role="status" className={MUTED_TEXT} description={labels.noArchived} />
            ) : hasFilters || search.q ? (
              <EmptyState role="status" className={MUTED_TEXT} title={labels.noResults} description={labels.noMatches}>
                <a className={buttonVariants({ variant: 'outline', className: 'min-h-11 content-center' })} href={clearedListHref(pagePath, buildParams(search, { q: undefined, filter: undefined, archived: undefined, match: undefined, page: 1 }))}>
                  {search.q && !hasFilters ? labels.clearSearch : labels.clearFilters}
                </a>
              </EmptyState>
            ) : (
              <EmptyState title={context.canCreate ? labels.emptyTitle : labels.emptyReadOnly}>
                {context.canCreate ? (
                  <a className={buttonVariants({ variant: 'default', className: 'min-h-11' })} href={`${pagePath}/new`} aria-haspopup="dialog" onClick={openNewClientDialog}>
                    {labels.newClient}
                  </a>
                ) : null}
              </EmptyState>
            )
           ) : (
             <>
            <RecordSelectionBar
              count={selectedClients.length}
              onClear={() => setSelectedIds({})}
              askAI={selectedClients.map((client) => ({
                reference: { kind: 'record', type: 'client', id: client.id },
                label: client.displayName,
                summary: client.email || undefined,
              }))}
            />
            <p id="clients-table-scroll" className="sr-only">{labels.tableScroll}</p>
            <div className="hidden max-w-full overflow-x-auto focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring sm:block" role="region" aria-label={labels.title} aria-describedby="clients-table-scroll" tabIndex={0}>
              <table className={`${tableClassName} ${tableDensityClass(density)} ${tableSelectionActionsClass}`} aria-label={labels.title}>
                 <thead>
                   <tr>
                     <th scope="col">
                       <Checkbox
                         aria-label={labels.selectPage}
                         checked={pageSelected === 0 ? false : pageSelected === context.clients.length ? true : 'indeterminate'}
                         onChange={(event) => {
                           const checked = event.target.checked
                           setSelectedIds((current) => {
                             const next = { ...current }
                             for (const client of context.clients) {
                               if (checked) next[client.id] = true
                               else delete next[client.id]
                             }
                             return next
                           })
                         }}
                       />
                     </th>
                     {table.getHeaderGroups()[0]?.headers.map((header) => {
                      const active = search.sort === header.column.id
                      const label = String(header.column.columnDef.header ?? header.column.id)
                      return (
                        <SortHeaderCell
                          key={header.id}
                          active={active}
                          descending={search.order === 'desc'}
                          sortable={header.column.id !== 'id'}
                          href={header.column.id === 'id' ? undefined : sortHref(pagePath, search, header.column.id)}
                          ariaLabel={header.column.id === 'id' ? undefined : labels.sortBy.replace('{name}', label)}
                        >
                          <table.FlexRender header={header} />
                         </SortHeaderCell>
                       )
                     })}
                     {showRowActions ? <th scope="col"><span className="sr-only">{labels.actions}</span></th> : null}
                   </tr>
                 </thead>
                <tbody>
                  {table.getRowModel().rows.map((row) => {
                    const client = row.original
                     return (
                       <tr key={client.id}>
                         <td>
                           <Checkbox
                             data-record-select
                             aria-label={labels.selectRow.replace('{name}', client.displayName)}
                             checked={Boolean(selectedIds[client.id])}
                             onChange={(event) => {
                               const checked = event.target.checked
                               setSelectedIds((current) => {
                                 const next = { ...current }
                                 if (checked) next[client.id] = true
                                 else delete next[client.id]
                                 return next
                               })
                             }}
                           />
                         </td>
                         {row.getAllCells().map((cell) => cell.column.id === 'displayName' ? (
                          <th key={cell.id} scope="row" className="relative">
                            <a className={tableRowCellLinkClass} href={clientHref(client)}><table.FlexRender cell={cell} /></a>
                             {client.archivedAt ? <span className={badgeVariants({ variant: 'outline', className: 'ml-2' })}>{labels.archived}</span> : null}
                           </th>
                         ) : (
                           <td key={cell.id}>
                             <table.FlexRender cell={cell} />
                           </td>
                         ))}
                         {showRowActions ? (
                           <td>
                             <RecordActionsMenu
                               label={client.displayName}
                               items={[entityAction('client', 'open', { label: labels.open, href: clientHref(client) })]}
                               askAI={{ reference: { kind: 'record', type: 'client', id: client.id }, label: client.displayName, summary: client.email || undefined }}
                             />
                           </td>
                         ) : null}
                       </tr>
                     )
                   })}
                </tbody>
              </table>
            </div>
            <ul className="divide-y divide-border sm:hidden" aria-label={labels.title}>
              {table.getRowModel().rows.map((row) => {
                const client = row.original
                return (
                  <li key={client.id} className="space-y-2 p-3 odd:bg-muted [overflow-wrap:anywhere] focus-within:bg-accent/50">
                    <div className="flex items-start gap-2">
                      <Checkbox
                        data-record-select
                        aria-label={labels.selectRow.replace('{name}', client.displayName)}
                        checked={Boolean(selectedIds[client.id])}
                        onChange={(event) => {
                          const checked = event.target.checked
                          setSelectedIds((current) => {
                            const next = { ...current }
                            if (checked) next[client.id] = true
                            else delete next[client.id]
                            return next
                          })
                        }}
                      />
                      <a className={`flex min-h-11 min-w-0 flex-1 items-center ${tableRowLinkClass}`} href={clientHref(client)}>
                        {client.displayName}
                        {client.archivedAt ? <span className={badgeVariants({ variant: 'outline', className: 'ml-2' })}>{labels.archived}</span> : null}
                      </a>
                       {showRowActions ? (
                         <RecordActionsMenu
                           label={client.displayName}
                           items={[entityAction('client', 'open', { label: labels.open, href: clientHref(client) })]}
                           askAI={{ reference: { kind: 'record', type: 'client', id: client.id }, label: client.displayName, summary: client.email || undefined }}
                         />
                       ) : null}
                    </div>
                    <dl className="space-y-2">
                      {shownColumns.filter((column) => column.key !== 'displayName').map((column) => (
                        <div key={column.key} className="flex flex-wrap justify-between gap-x-4 gap-y-1 text-sm">
                          <dt className="text-muted-foreground">{column.label}</dt>
                          <dd className="min-w-0 break-words text-right">{column.render(client)}</dd>
                        </div>
                      ))}
                    </dl>
                  </li>
                )
              })}
            </ul>
            </>
          )}

          {context.total > 0 ? (
            <PaginationFooter
              page={page}
              pageCount={pageCount}
              hrefFor={(nextPage) => hrefFor(pagePath, search, { page: nextPage })}
              labels={labels}
              navLabel={labels.title}
              navClassName="flex flex-wrap items-center gap-3 border-t border-border px-4 py-3"
            >
              <form ref={limitFormRef} method="get" action={pagePath} className="ml-auto flex items-end gap-2">
                <div>
                  <label htmlFor="client-limit" className="block text-sm font-medium">
                    {labels.pageSize}
                  </label>
                  <Select id="client-limit" name="limit" defaultValue={String(limit)} items={[10, 25, 50, 100].map((size) => ({ value: String(size), label: String(size) }))} className="mt-1 min-h-11" onValueChange={() => { window.setTimeout(() => limitFormRef.current?.requestSubmit(), 0) }} />
                </div>
                <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}>{labels.apply}</button>
                <HiddenInputs fields={[['q', search.q], ['sort', search.sort], ['order', search.order], ['archived', archived === 'active' ? undefined : archived], ['match', search.match], ['filter', search.filter ?? []]]} />
              </form>
            </PaginationFooter>
          ) : null}
          </div>
        </>
      )}
      <NewClientDialog
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        workspaceId={workspaceId}
        csrf={data.csrf ?? ''}
        onCreated={() => {
          void queryClient.invalidateQueries({
            queryKey: ['workspace-clients', { workspaceId }],
          })
        }}
      />
    </div>
  )
}
