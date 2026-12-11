import { NativeSelect } from '../../../../components/ui/native-select'
import { badgeVariants } from '../../../../components/ui/badge'
import { buttonVariants } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, Link, redirect } from '@tanstack/react-router'
import { useSuspenseQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import {
  type ColumnDef,
  type ColumnFilter,
  type PaginationState,
  type SortingState,
} from '@tanstack/react-table'
import { useServerTable, type ServerTableFeatures } from '../../../../lib/server-table'
import {
  loadWorkspaceClients,
  workspaceClientsOptions,
  type WorkspaceClientsQuery,
} from '../../../../server/clients'
import { loadWorkspaceListViews, resolveDefaultListView } from '../../../../server/list-views'
import type { ClientField, ClientItem, ListViewsContext } from '../../../../server/private-ui-types'
import { ListViewSwitcher } from '../../../../components/ListViewSwitcher'
import { formatClientFilterDate } from '../../../../components/client-date'
import { useAsyncThrottler } from '@tanstack/react-pacer'
import { useAppForm } from '../../../../lib/app-form'
import { z } from 'zod'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Clients',
    signedOut: 'You are signed out',
    home: 'Home',
    denied: 'Clients are not available',
    deniedBody: 'You do not have access to clients in this workspace.',
    search: 'Search',
    searchPlaceholder: 'Search clients by name',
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
    statusAll: 'All',
    archivedLegend: 'Archived',
    emptyTitle: 'Add your first client',
    emptyDescription: 'Clients hold your records with custom fields, filters, and saved views. Create one to get the list started.',
    noMatches: 'No clients match these filters.',
    noArchived: 'No archived clients.',
    clearFilters: 'Clear filters',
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
    emptyValue: '—',
    homeSignedOutBody: 'Sign in to view clients.',
  },
  es: {
    title: 'Clientes',
    signedOut: 'Tu sesión terminó',
    home: 'Inicio',
    denied: 'Los clientes no están disponibles',
    deniedBody: 'No tienes acceso a los clientes en este espacio de trabajo.',
    search: 'Buscar',
    searchPlaceholder: 'Buscar clientes por nombre',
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
    statusAll: 'Todas',
    archivedLegend: 'Archivados',
    emptyTitle: 'Agrega tu primer cliente',
    emptyDescription: 'Los clientes guardan tus registros con campos personalizados, filtros y vistas guardadas. Crea uno para empezar la lista.',
    noMatches: 'Ningún cliente coincide con estos filtros.',
    noArchived: 'No hay clientes archivados.',
    clearFilters: 'Borrar filtros',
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
    emptyValue: '—',
    homeSignedOutBody: 'Inicia sesión para ver los clientes.',
  },
}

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

const rootApi = getRouteApi('__root__')

// ROUTER-16 (transactions pattern): rendered inside the root shell/layout,
// so chrome survives while this leaf suspends on a search-key change or
// its loader fails — the root boundary would drop the shell.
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
    const page = await context.queryClient.query(clientsOpts)
    let builderError = false
    if (page.status === 'ok' && deps.filter_action === 'add') {
      const value = (deps.filter_value ?? '').trim()
      const valueTo = (deps.filter_value_to ?? '').trim()
      const field = deps.filter_field ?? ''
      const op = deps.filter_op ?? ''
      // The builder's "Not set" facet option submits equals:"" for a
      // choice/yes-no field; Go rejects that but accepts is_empty.
      const fieldDef = page.status === 'ok' ? page.context.fields.find((item) => item.id === field) : undefined
      const submittedOp =
        op === 'equals' && !value && (fieldDef?.type === 'single_choice' || fieldDef?.type === 'yes_no') ? 'is_empty' : op
      const timestamp = field === 'createdAt' || field === 'updatedAt'
      const from = timestamp && value ? `${value}T00:00:00Z` : value
      const to = timestamp && valueTo ? `${valueTo}T00:00:00Z` : valueTo
      const filterValue = submittedOp === 'is_empty' ? '' : submittedOp === 'between' ? `${from},${to}` : from
      if (!field || !submittedOp || (submittedOp !== 'is_empty' && !value) || (submittedOp === 'between' && !valueTo) || (deps.filter?.length ?? 0) >= 20) {
        builderError = true
      } else {
        const filters = [...(deps.filter ?? []), `${field}:${submittedOp}:${filterValue}`]
        const checked = await loadWorkspaceClients({ data: { workspaceId, ...deps, archived: undefined, page: 1, filters } }).catch((error: unknown) => {
          if (error instanceof Error && error.message === 'The client list selection is invalid.') return null
          throw error
        })
        if (checked?.status === 'ok') {
          throw redirect({ href: hrefFor(`/workspaces/${workspaceId}/clients`, deps, { filter: filters, archived: undefined, page: 1 }) })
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
    if (resolved.redirectQuery) throw redirect({ href: `/workspaces/${workspaceId}/clients?${resolved.redirectQuery}` })
    return { page, saved: resolved.result, builderError }
  },
  pendingComponent: RoutePending,
  errorComponent: RouteError,
  component: WorkspaceClientsPage,
})

type FilterFieldDef = {
  key: string
  label: string
  kind: string
  choices: { value: string; label: string }[]
}

function opsForKind(kind: string): string[] {
  const ops = ['equals']
  if (kind === 'number' || kind === 'date') ops.push('before', 'after', 'between')
  else if (kind === 'text') ops.push('contains')
  ops.push('is_empty')
  return ops
}

function buildParams(search: ClientsSearch, overrides: Partial<ClientsSearch>): URLSearchParams {
  const merged = { ...search, ...overrides }
  const params = new URLSearchParams()
  if (merged.q) params.set('q', merged.q)
  if (merged.sort) params.set('sort', merged.sort)
  if (merged.order) params.set('order', merged.order)
  if (merged.archived && merged.archived !== 'active') params.set('archived', merged.archived)
  if (merged.match && merged.match !== 'all') params.set('match', merged.match)
  for (const filter of merged.filter ?? []) params.append('filter', filter)
  if (merged.page && merged.page > 1) params.set('page', String(merged.page))
  if (merged.limit) params.set('limit', String(merged.limit))
  return params
}

function hrefFor(path: string, search: ClientsSearch, overrides: Partial<ClientsSearch>): string {
  const params = buildParams(search, overrides)
  const suffix = params.toString() ? `?${params.toString()}` : ''
  return `${path}${suffix}`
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

function sortingFromSearch(search: ClientsSearch, sortableKeys: string[]): SortingState {
  // No sort param = Go default (id DESC, internal/clients/query.go), which
  // is no sort field — never a fake column. Unknown sort (custom field since
  // deleted) also seeds empty; the native <a> header still reflects search.
  if (!search.sort || !sortableKeys.includes(search.sort)) return []
  return [{ id: search.sort, desc: search.order === 'desc' }]
}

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
  const rootData = rootApi.useLoaderData()
  const { workspaceId: routeWorkspaceId } = Route.useParams()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). Hydration-safe by
  // construction: on SSR the loader await fills the dehydrated entry before
  // hydration, and on client navigation the loader awaits the same key
  // before this component commits — so the suspense read resolves
  // synchronously in both paths and never suspends cold (no mismatch, no
  // loader-page fallback needed). Suspend-on-keychange can only occur if
  // the cache entry is absent at commit (e.g. evicted), which the route
  // pendingComponent above covers inside the shell. placeholderData/
  // keepPreviousData is dropped (QUERY-12's previous-page painting is
  // superseded here by the pending skeleton). signed-out/denied arrive as
  // resolved values, not throws, so the branches below render them
  // unchanged; only a failed load throws, to RouteError/the loader await.
  // Search params stay the source of truth above.
  const { data } = useSuspenseQuery(
    workspaceClientsOptions(clientsQueryFor(Number(routeWorkspaceId), search)),
  )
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
  const locale: Locale = rootData?.shell?.user?.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const [builderField, setBuilderField] = useState(search.filter_field ?? 'displayName')
  const [builderOp, setBuilderOp] = useState(search.filter_op ?? 'equals')
  const [builderError, setBuilderError] = useState<string | null>(null)
  const fieldRef = useRef<HTMLSelectElement>(null)
  const opRef = useRef<HTMLSelectElement>(null)
  useEffect(() => {
    if (fieldRef.current) setBuilderField(fieldRef.current.value)
    if (opRef.current) setBuilderOp(opRef.current.value)
  }, [data.status])
  const [columns, setColumns] = useState<Pick<ListViewsContext, 'visible' | 'order'> | null>(
    saved?.status === 'ok' ? saved.views : null,
  )
  const navigate = Route.useNavigate()
  const dateFormat = new Intl.DateTimeFormat(locale === 'es' ? 'es' : 'en-US', {
    dateStyle: 'medium',
  })
  const formatDate = (value: string) => {
    if (!value) return labels.emptyValue
    const parsed = new Date(value)
    return Number.isNaN(parsed.getTime()) ? value : dateFormat.format(parsed)
  }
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
  // Column visibility/order prefs are applied before the table (Go saved
  // views own them via ListViewSwitcher onColumns), so every column handed
  // to the table is visible — same pre-filter as the hand-built table.
  const shownColumns = columnDefs
    .filter((column) => columns?.visible?.[column.key] ?? true)
    .sort((a, b) => {
      const order = columns?.order ?? []
      const ai = order.indexOf(a.key)
      const bi = order.indexOf(b.key)
      return (ai < 0 ? order.length : ai) - (bi < 0 ? order.length : bi)
    })
  const globalFilterKeys = new Set([
    'displayName',
    'email',
    'phone',
    'notes',
    ...customFields.filter((field) => field.kind === 'text').map((field) => field.key),
  ])
  const tableColumns: ColumnDef<ServerTableFeatures, ClientItem>[] = shownColumns.map((column) => ({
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
  // (no-JS); these handlers are the programmatic sync-back path.
  const syncSearch = (patch: Partial<ClientsSearch>) => {
    void navigate({ replace: true, search: (prev: ClientsSearch) => ({ ...prev, ...patch }) })
  }
  // FORM-29 pilot (UNBLOCK-R10): the q search GET form is JS-enhanced with
  // react-form, but keeps method="get" action={pagePath} + hidden carry-over
  // inputs, so no-JS submit still navigates natively. With JS, handleSubmit
  // writes the same state to URL search via navigate() (push, like a native
  // GET): q set/emptied, page reset. Back/forward then restores filters from
  // the URL, and the effect below re-seeds the field from search.q.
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
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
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
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const context = data.context
  const workspaceId = context.workspaceId
  const base = `/workspaces/${workspaceId}`
  const pagePath = `${base}/clients`
  const page = context.page
  const limit = context.limit
  const pageCount = limit > 0 ? Math.max(1, Math.ceil(context.total / limit)) : 1
  const isEmptyList = context.totalAll === 0
  const filters = context.filters
  const hasFilters = filters.length > 0
  const archived = context.archived

  const builtinFields: FilterFieldDef[] = [
    { key: 'displayName', label: labels.displayName, kind: 'text', choices: [] },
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


  function onAddFilter(event: FormEvent<HTMLFormElement>) {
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
    // "Not set" facet option: equals:"" means is_empty for choice/yes-no.
    const unsetSelection =
      op === 'equals' && !value && (field.kind === 'single_choice' || field.kind === 'yes_no')
    const submittedOp = unsetSelection ? 'is_empty' : op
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
    if (filterValue && (field.key === 'createdAt' || field.key === 'updatedAt')) {
      filterValue = filterValue.split(',').map((date) => `${date}T00:00:00Z`).join(',')
    }
    const next = [...(search.filter ?? []), `${field.key}:${submittedOp}:${filterValue}`]
    if (next.length > 20) {
      setBuilderError(labels.value)
      return
    }
    setBuilderError(null)
    window.location.href = hrefFor(pagePath, search, { filter: next, page: 1, archived: undefined })
  }

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <div className="ml-auto flex flex-wrap items-center gap-2">
            <ListViewSwitcher
              workspaceId={workspaceId}
              listKey="clients"
              csrf={data.csrf}
              initialViews={saved?.status === 'ok' ? saved.views : null}
              columnLabels={Object.fromEntries(columnDefs.map((column) => [column.key, column.label]))}
              currentQuery={(() => {
                const params = buildParams(search, {})
                params.delete('q')
                params.delete('page')
                params.delete('limit')
                params.delete('archived')
                return params.toString()
              })()}
              currentQ={search.q}
              canSave={archived === 'active'}
              locale={locale}
              onColumns={setColumns}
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
          {!isEmptyList && context.canCreate ? (
            <a className={buttonVariants({ variant: 'default', className: 'min-h-11' })} href={`${pagePath}/new`}>
              {labels.newClient}
            </a>
          ) : null}
        </div>
      </header>

      {!isEmptyList && !context.canUpdate ? (
        <p className="text-sm opacity-80">{labels.readOnly}</p>
      ) : null}

      {isEmptyList ? (
        <section className="flex min-h-64 flex-col items-center justify-center gap-4 px-4 text-center">
          <h2 className="text-xl font-semibold">{labels.emptyTitle}</h2>
          <p>{labels.emptyDescription}</p>
          {context.canCreate ? (
            <a className={buttonVariants({ variant: 'default', className: 'min-h-11' })} href={`${pagePath}/new`}>
              {labels.newClient}
            </a>
          ) : null}
        </section>
      ) : (
        <>
          <form
            method="get"
            action={pagePath}
            onSubmit={onSearchSubmit}
            className="flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end"
          >
            <searchForm.AppForm>
            <div>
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
            <div>
              <span id="client-archived-label" className="block font-medium">
                {labels.archivedLegend}
              </span>
              <div role="group" aria-labelledby="client-archived-label" className="mt-1 inline-flex flex-wrap gap-1">
                {(
                  [
                    ['active', labels.statusActive],
                    ['archived', labels.statusArchived],
                    ['all', labels.statusAll],
                  ] as const
                ).map(([value, label]) => (
                  <a
                    key={value}
                    className={buttonVariants({ variant: archived === value ? 'default' : 'outline', className: 'min-h-11' })}
                    href={hrefFor(pagePath, search, { archived: value, page: 1, filter: search.filter?.filter((f) => !f.startsWith('archiveStatus:')) })}
                    aria-current={archived === value ? 'true' : undefined}
                  >
                    {label}
                    {facetEntries('archived')
                      ? ` (${value === 'all' ? (facetEntries('archived')?.reduce((sum, entry) => sum + entry.count, 0) ?? 0) : (facetCount('archived', value) ?? 0)})`
                      : value === 'archived' && context.archivedCount > 0
                        ? ` (${context.archivedCount})`
                        : ''}
                  </a>
                ))}
              </div>
            </div>
            {search.sort ? <input type="hidden" name="sort" value={search.sort} /> : null}
            {search.order ? <input type="hidden" name="order" value={search.order} /> : null}
            {archived !== 'active' ? <input type="hidden" name="archived" value={archived} /> : null}
            {search.match ? <input type="hidden" name="match" value={search.match} /> : null}
            {(search.filter ?? []).map((filter) => (
              <input key={filter} type="hidden" name="filter" value={filter} />
            ))}
            {search.limit ? <input type="hidden" name="limit" value={String(search.limit)} /> : null}
            <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full sm:w-auto' })}>
              {labels.search}
            </button>
            {search.q || hasFilters || archived !== 'active' ? (
              <a className="text-primary underline underline-offset-4 hover:text-primary/80 min-h-11 content-center" href={pagePath} onClick={() => undefined}>
                {labels.clearFilters}
              </a>
            ) : null}
            </searchForm.AppForm>
          </form>

          {archived === 'archived' ? <p className="text-sm opacity-80">{labels.viewingArchived}</p> : null}

          {hasFilters ? (
            <div className="flex flex-col gap-3">
              <ul className="flex flex-wrap gap-2" aria-label={labels.addFilter}>
                {filters.map((filter, index) => {
                  const remaining = (search.filter ?? []).filter((_, i) => i !== index)
                  return (
                    <li key={`${filter.field}:${filter.op}:${filter.value}:${index}`} className="flex items-center gap-2">
                      <span className={badgeVariants({ variant: 'outline', className: 'gap-1 py-3' })}>
                        {fieldLabel(filter.field)} {opLabel(filter.op)} {filterValueLabel(filter)}
                        <a
                          className="text-primary underline underline-offset-4 hover:text-primary/80"
                          href={hrefFor(pagePath, search, { filter: remaining.length > 0 ? remaining : undefined, page: 1 })}
                          aria-label={`${labels.removeFilter}: ${fieldLabel(filter.field)}`}
                        >
                          ×
                        </a>
                      </span>
                    </li>
                  )
                })}
              </ul>
              {filters.length > 1 ? (
                <form method="get" action={pagePath} className="flex items-end gap-2">
                  <div>
                    <label htmlFor="client-match" className="block font-medium">
                      {labels.operator}
                    </label>
                    <NativeSelect
                      id="client-match"
                      name="match"
                      defaultValue={context.match}
                      className="mt-1 min-h-11"
                    >
                      <option value="all">{labels.matchAll}</option>
                      <option value="any">{labels.matchAny}</option>
                    </NativeSelect>
                  </div>
                  {search.q ? <input type="hidden" name="q" value={search.q} /> : null}
                  {search.sort ? <input type="hidden" name="sort" value={search.sort} /> : null}
                  {search.order ? <input type="hidden" name="order" value={search.order} /> : null}
                  {archived !== 'active' ? <input type="hidden" name="archived" value={archived} /> : null}
                  {(search.filter ?? []).map((filter) => (
                    <input key={filter} type="hidden" name="filter" value={filter} />
                  ))}
                  {search.limit ? <input type="hidden" name="limit" value={String(search.limit)} /> : null}
                  <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}>
                    {labels.search}
                  </button>
                </form>
              ) : null}
            </div>
          ) : null}

          <form method="get" action={pagePath} onSubmit={onAddFilter} className="flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end">
            {search.q ? <input type="hidden" name="q" value={search.q} /> : null}
            {search.sort ? <input type="hidden" name="sort" value={search.sort} /> : null}
            {search.order ? <input type="hidden" name="order" value={search.order} /> : null}
            {archived !== 'active' ? <input type="hidden" name="archived" value={archived} /> : null}
            {search.match ? <input type="hidden" name="match" value={search.match} /> : null}
            {(search.filter ?? []).map((filter, index) => <input key={index} type="hidden" name="filter" value={filter} />)}
            {search.limit ? <input type="hidden" name="limit" value={String(search.limit)} /> : null}
            <noscript><p>{labels.configureHelp}</p></noscript>
            <div>
              <label htmlFor="filter-field" className="block font-medium">
                {labels.field}
              </label>
              <NativeSelect
                id="filter-field"
                ref={fieldRef}
                name="filter_field"
                className="mt-1 min-h-11 w-full sm:w-auto"
                defaultValue={selectedField.key}
                onChange={(event) => {
                  const next = filterFields.find((field) => field.key === event.target.value)
                  setBuilderField(event.target.value)
                  setBuilderOp(next ? opsForKind(next.kind)[0] : 'equals')
                }}
              >
                {filterFields.map((field) => (
                  <option key={field.key} value={field.key}>
                    {field.label}
                  </option>
                ))}
              </NativeSelect>
            </div>
            <div>
              <label htmlFor="filter-op" className="block font-medium">
                {labels.operator}
              </label>
              <NativeSelect
                ref={opRef}
                key={selectedField.key}
                id="filter-op"
                name="filter_op"
                className="mt-1 min-h-11 w-full sm:w-auto"
                defaultValue={effectiveOp}
                onChange={(event) => setBuilderOp(event.target.value)}
              >
                {selectedOps.map((op) => (
                  <option key={op} value={op}>
                    {opLabel(op)}
                  </option>
                ))}
              </NativeSelect>
            </div>
            {effectiveOp !== 'is_empty' ? (
              <div>
                <label htmlFor="filter-value" className="block font-medium">
                  {labels.value}
                </label>
                {selectedField.kind === 'yes_no' && effectiveOp === 'equals' ? (
                  <NativeSelect id="filter-value" name="filter_value" className="mt-1 min-h-11 w-full sm:w-auto" defaultValue={search.filter_value ?? 'true'}>
                    <option value="true">{withFacetCount(selectedField.key, 'true', labels.yes)}</option>
                    <option value="false">{withFacetCount(selectedField.key, 'false', labels.no)}</option>
                    {selectedUnsetCount !== undefined ? (
                      <option value="">{`${labels.notSet} (${selectedUnsetCount})`}</option>
                    ) : null}
                  </NativeSelect>
                ) : selectedField.kind === 'single_choice' && effectiveOp === 'equals' && selectedField.choices.length > 0 ? (
                  <NativeSelect id="filter-value" name="filter_value" className="mt-1 min-h-11 w-full sm:w-auto" defaultValue={search.filter_value ?? selectedField.choices[0]?.value ?? ''}>
                    {selectedField.choices.map((choice) => (
                      <option key={choice.value} value={choice.value}>
                        {withFacetCount(selectedField.key, choice.value, choice.label)}
                      </option>
                    ))}
                    {selectedUnsetCount !== undefined ? (
                      <option value="">{`${labels.notSet} (${selectedUnsetCount})`}</option>
                    ) : null}
                  </NativeSelect>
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
            <noscript><button type="submit" name="filter_action" value="configure" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full sm:w-auto' })}>{labels.configureFilter}</button></noscript>
            <button type="submit" name="filter_action" value="add" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full sm:w-auto' })}>
              {labels.addFilter}
            </button>
            {builderError || nativeBuilderError ? (
              <p role="alert" className="text-destructive">
                {nativeBuilderError ? labels.invalidFilter : builderError}
              </p>
            ) : null}
          </form>

          {context.clients.length === 0 ? (
            context.total > 0 ? (
              <p role="status" className="text-sm opacity-80">
                {labels.rowsPastEnd.replace('{total}', String(context.total))}{' '}
                <a className="text-primary underline underline-offset-4 hover:text-primary/80" href={hrefFor(pagePath, search, { page: 1 })}>
                  {labels.firstPage}
                </a>
              </p>
            ) : hasFilters || search.q ? (
              <div role="status" className="text-sm opacity-80">
                <p>{labels.noMatches}</p>
                <a className="text-primary underline underline-offset-4 hover:text-primary/80" href={pagePath}>
                  {labels.clearFilters}
                </a>
              </div>
            ) : archived === 'archived' ? (
              <p role="status" className="text-sm opacity-80">
                {labels.noArchived}
              </p>
            ) : (
              <div className="flex flex-col items-center gap-4 px-4 text-center">
                <h2 className="text-xl font-semibold">{labels.emptyTitle}</h2>
                <p>{labels.emptyDescription}</p>
                {context.canCreate ? (
                  <a className={buttonVariants({ variant: 'default', className: 'min-h-11' })} href={`${pagePath}/new`}>
                    {labels.newClient}
                  </a>
                ) : null}
              </div>
            )
          ) : (
            <div className="overflow-x-auto rounded-lg">
              <table className="w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr:not(:last-child)]:border-b [&_tr]:border-border" aria-label={labels.title}>
                <thead>
                  <tr>
                    {table.getHeaderGroups()[0]?.headers.map((header) => {
                      const active = search.sort === header.column.id
                      const direction = active ? (search.order === 'desc' ? 'descending' : 'ascending') : undefined
                      const label = String(header.column.columnDef.header ?? header.column.id)
                      return (
                        <th key={header.id} aria-sort={direction}>
                          {header.column.id === 'id' ? (
                            <table.FlexRender header={header} />
                          ) : (
                            <a href={sortHref(pagePath, search, header.column.id)} aria-label={labels.sortBy.replace('{name}', label)}>
                              <table.FlexRender header={header} />
                              {active ? (search.order === 'desc' ? ' ↓' : ' ↑') : ''}
                            </a>
                          )}
                        </th>
                      )
                    })}
                  </tr>
                </thead>
                <tbody>
                  {table.getRowModel().rows.map((row) => {
                    const client = row.original
                    return (
                      <tr key={client.id}>
                        {row.getAllCells().map((cell, index) => (
                          <td key={cell.id}>
                            {index === 0 ? (
                              <a className="text-primary underline underline-offset-4 hover:text-primary/80" href={`${base}/clients/${client.id}`}>
                                <table.FlexRender cell={cell} />
                              </a>
                            ) : (
                              <table.FlexRender cell={cell} />
                            )}
                            {index === 0 && client.archivedAt ? (
                              <span className={badgeVariants({ variant: 'outline', className: 'ml-2' })}>{labels.archived}</span>
                            ) : null}
                          </td>
                        ))}
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          )}

          {context.total > 0 ? (
            <nav className="flex flex-wrap items-center gap-3" aria-label={labels.title}>
              {page > 1 ? (
                <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={hrefFor(pagePath, search, { page: page - 1 })}>
                  {labels.previous}
                </a>
              ) : (
                <span className={buttonVariants({ variant: 'outline', className: 'min-h-11 pointer-events-none opacity-50' })} aria-disabled="true">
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
                <span className={buttonVariants({ variant: 'outline', className: 'min-h-11 pointer-events-none opacity-50' })} aria-disabled="true">
                  {labels.next}
                </span>
              )}
              <form method="get" action={pagePath} className="ml-auto flex items-end gap-2">
                <div>
                  <label htmlFor="client-limit" className="block text-sm font-medium">
                    {labels.pageSize}
                  </label>
                  <NativeSelect id="client-limit" name="limit" defaultValue={String(limit)} className="mt-1 min-h-11">
                    {[10, 25, 50, 100].map((size) => (
                      <option key={size} value={size}>
                        {size}
                      </option>
                    ))}
                  </NativeSelect>
                </div>
                {search.q ? <input type="hidden" name="q" value={search.q} /> : null}
                {search.sort ? <input type="hidden" name="sort" value={search.sort} /> : null}
                {search.order ? <input type="hidden" name="order" value={search.order} /> : null}
                {archived !== 'active' ? <input type="hidden" name="archived" value={archived} /> : null}
                {search.match ? <input type="hidden" name="match" value={search.match} /> : null}
                {(search.filter ?? []).map((filter) => (
                  <input key={filter} type="hidden" name="filter" value={filter} />
                ))}
                <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}>
                  {labels.search}
                </button>
              </form>
            </nav>
          ) : null}
        </>
      )}
    </div>
  )
}
