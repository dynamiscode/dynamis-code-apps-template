import { RecordViews } from '../../../../components/RecordViews'
import { Alert } from '../../../../components/ui/alert'
import { badgeVariants } from '../../../../components/ui/badge'
import { MUTED_TEXT, stickyTableHeadClass, headingPageClass, headingSectionClass, pageStackClass, tableDensityCellsClass, tableDensityClass, tableRowCellLinkClass, tableSelectionActionsClass, useTableDensity } from '../../../../lib/table-classes'
import { parseRouteId } from '../../../../lib/route-id'
import { Select } from '../../../../components/ui/select'
import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { createFileRoute, redirect } from '@tanstack/react-router'
import { z } from 'zod'
import { useSuspenseQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { uploadFile, workspaceFilesOptions, type FilesQuery, type FilesView } from '../../../../server/files'
import { acknowledgeFileUpload, cancelFileUpload } from '../../../../server/file-versions'
import { loadWorkspaceListViews, resolveDefaultListView } from '../../../../server/list-views'
import { ListViewSwitcher } from '../../../../components/ListViewSwitcher'
import { ServerColumnSelector, useSyncedListColumns, visibleColumnPrefs } from '../../../../components/ColumnSelector'
import { AskAIButton } from '../../../../components/AskAIButton'
import { RecordActionsMenu, RecordSelectionBar } from '../../../../components/RecordTableActions'
import { Checkbox } from '../../../../components/ui/checkbox'
import { listReferenceQuery } from '../../../../lib/assistant-references'
import { entityAction } from '../../../../lib/record-actions'
import { FilterPanel } from '../../../../components/FilterPanel'
import { FilterConditionEditor, FilterAddCondition, FilterActions } from '../../../../components/FilterCondition'
import {
  type ColumnDef,
  type ColumnFilter,
  type PaginationState,
} from '@tanstack/react-table'
import { useServerTable, type ServerTableFeatures } from '../../../../lib/server-table'
import type { FileItem } from '../../../../server/private-ui-types'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { Input, InputClear, InputGroup } from '../../../../components/ui/input'
import { Collapsible } from '../../../../components/ui/collapsible'
import { FileInput } from '../../../../components/ui/file-input'
import { Progress } from '../../../../components/ui/progress'
import { withCommonLabels, useLocale, formatDateMedium, useLabels } from '../../../../lib/locale'
import { formatNumber } from '../../../../lib/format'
import { RoutePending, TableRouteError, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { DeniedScreen } from '../../../../lib/status-screen'
import { throwSignedOut, throwRedirectQuery, goToLogin } from '../../../../lib/auth-redirects'
import { buildHref, clearedListHref, buildParams as buildSearchParams, type SearchParamsSerializer } from '../../../../lib/search-params'
import { SortHeaderCell } from '../../../../lib/sort-header'
import { PaginationFooter } from '../../../../lib/pagination-footer'
import { HiddenInputs } from '../../../../lib/search-hidden-inputs'
import { EmptyState } from '../../../../lib/empty-state'
import { sortingFromSearch, pageCount as pageCountFor, pageRecoveryHref, usePageRecovery } from '../../../../lib/table-helpers'
import { FeatureSettingsLink } from '../../../../settings/FeatureSettingsLink'

declare module '@tanstack/react-router' {
  interface HistoryState {
    filesFrom?: string
  }
}


// Legacy file-list strings, kept word for word in both locales.
const LABELS = withCommonLabels({
  title: 'Files',
  description: 'Upload private workspace files.',
  recent: 'Workspace files',
  upload: 'Upload file',
  choose: 'File',
  uploading: 'Uploading file…',
  progress: 'Upload progress',
  success: 'Upload complete.',
  search: 'Search file names',
  type: 'File type',
  minSize: 'Minimum size in bytes',
  maxSize: 'Maximum size in bytes',
  increase: 'Increase',
  decrease: 'Decrease',
  filterLegend: 'Sort and filter files',
  matchAll: 'Match all filters',
  matchAny: 'Match any filter',
  apply: 'Search',
  clearFilters: 'Clear filters',
  clearSearch: 'Clear search',
  filters: 'Filters',
  removeFilter: 'Remove',
  removeFile: 'Remove',
  sort: 'Sort',
  defaultSort: 'Default',
  ascending: 'Ascending',
  descending: 'Descending',
  name: 'File name',
  size: 'Size in bytes',
  createdAt: 'Created',
  actions: 'Actions',
  open: 'Open',
  selectRow: 'Select {name}',
  selectPage: 'Select all files on this page',
  download: 'Download',
  versions: 'Version history',
  copy: 'Copy file',
  bytes: 'bytes',
  none: 'No files yet.',
  noMatches: 'No files match these filters.',
  noResults: 'No results',
  emptyTitle: 'Upload your first file',
  emptyDescription: 'Files live here with their stored content. Use the upload panel to add the first one.',
  recoveryHeading: 'Previous upload',
  recovered: 'An earlier upload is still pending. Check it again or cancel it before starting another.',
  completeConfirm: 'Upload complete. Select Done to continue.',
  cleanup: 'The upload stopped. Temporary data may remain charged until cleanup finishes.',
  stopped: 'The upload stopped. You can start a new upload.',
  checkUpload: 'Check upload',
  cancelUpload: 'Cancel upload',
  done: 'Done',
  chooseFile: 'Choose a supported file to upload.',
  invalid: 'The selected file is invalid.',
  oversize: 'The file exceeds the per-file size limit.',
  workspaceLimit: 'The file storage limit was reached. Contact the workspace owner or manager. Cleanup may delay releasing space.',
  accounting: 'Storage accounting is unavailable. Ask the operator to check storage safety; cleanup may delay releasing space.',
  pending: 'We cannot confirm this retry. Check the previous upload below; acknowledge it before starting a new upload.',
  unknown: 'The upload outcome is unknown. Check your files before retrying; temporary data may remain charged.',
  notFound: 'Workspace not available',
  notFoundBody: 'The requested files are not available.',
  previous: 'Previous',
  next: 'Next',
  pageSize: 'Rows per page',
  pageOf: 'Page {page} of {pages}',
  rowsPastEnd: 'This page is empty. {total} rows match in total.',
  firstPage: 'First page',
  sortBy: 'Sort by {name}',
}, {
  title: 'Archivos',
  description: 'Carga archivos privados del espacio de trabajo.',
  recent: 'Archivos del espacio de trabajo',
  upload: 'Cargar archivo',
  choose: 'Archivo',
  uploading: 'Subiendo archivo…',
  progress: 'Progreso de carga',
  success: 'Carga completada.',
  search: 'Buscar nombres de archivo',
  type: 'Tipo de archivo',
  minSize: 'Tamaño mínimo en bytes',
  maxSize: 'Máximo tamaño en bytes',
  increase: 'Aumentar',
  decrease: 'Reducir',
  filterLegend: 'Ordenar y filtrar archivos',
  matchAll: 'Coincidir con todos los filtros',
  matchAny: 'Coincidir con cualquier filtro',
  apply: 'Buscar',
  clearFilters: 'Borrar filtros',
  clearSearch: 'Borrar búsqueda',
  filters: 'Filtros',
  removeFilter: 'Quitar',
  removeFile: 'Quitar',
  sort: 'Ordenar',
  defaultSort: 'Predeterminado',
  ascending: 'Ascendente',
  descending: 'Descendente',

  name: 'Nombre del archivo',
  size: 'Tamaño en bytes',
  createdAt: 'Creado',
  actions: 'Acciones',
  open: 'Abrir',
  selectRow: 'Seleccionar {name}',
  selectPage: 'Seleccionar todos los archivos de esta página',
  download: 'Descargar',
  versions: 'Historial de versiones',
  copy: 'Copiar archivo',
  bytes: 'bytes',
  none: 'Aún no hay archivos.',
  noMatches: 'Ningún archivo coincide con estos filtros.',
  noResults: 'Sin resultados',
  emptyTitle: 'Sube tu primer archivo',
  emptyDescription: 'Los archivos viven aquí con su contenido guardado. Usa el panel de subida para agregar el primero.',
  recoveryHeading: 'Carga anterior',
  recovered: 'Una carga anterior sigue pendiente. Compruébala de nuevo o cancélala antes de iniciar otra.',
  completeConfirm: 'Carga completada. Selecciona Listo para continuar.',
  cleanup: 'La carga se detuvo. Los datos temporales pueden seguir contando hasta que termine la limpieza.',
  stopped: 'La carga se detuvo. Puedes iniciar una carga nueva.',
  checkUpload: 'Comprobar carga',
  cancelUpload: 'Cancelar carga',
  done: 'Listo',
  chooseFile: 'Elige un archivo compatible para cargar.',
  invalid: 'El archivo seleccionado no es válido.',
  oversize: 'El archivo supera el límite de tamaño por archivo.',
  workspaceLimit: 'Se alcanzó el límite de almacenamiento de archivos. Consulta al propietario o gestor del espacio. La limpieza puede retrasar la liberación de espacio.',
  accounting: 'La contabilidad de almacenamiento no está disponible. Pide al operador que compruebe la seguridad del almacenamiento; la limpieza puede retrasar la liberación de espacio.',
  pending: 'No podemos confirmar este reintento. Revisa la carga anterior abajo y confírmala antes de iniciar otra.',
  unknown: 'Se desconoce el resultado de la carga. Revisa tus archivos antes de volver a intentarlo; los datos temporales pueden seguir contando.',
  notFound: 'Espacio de trabajo no disponible',
  notFoundBody: 'Los archivos solicitados no están disponibles.',
  previous: 'Anterior',
  next: 'Siguiente',
  pageSize: 'Filas por página',
  pageOf: 'Página {page} de {pages}',
  rowsPastEnd: 'Esta página está vacía. Coinciden {total} filas en total.',
  firstPage: 'Primera página',
  sortBy: 'Ordenar por {name}',
})

const SORTS = ['original_name', '-original_name', 'size', '-size', 'created_at', '-created_at']

// catch+prefault: missing/invalid -> undefined (key always present, as manual validator).
// min_size/max_size: '' rejected explicitly — Number('') is 0, but the manual validator mapped '' -> undefined.
const textParam = z.string().min(1).optional().catch(undefined).prefault(undefined)
const nonnegParam = z.union([z.literal(''), z.coerce.number().int().nonnegative()]).transform((value) => (value === '' ? undefined : value)).optional().catch(undefined).prefault(undefined)
const filesSearchSchema = z.object({
  q: textParam,
  mime: textParam,
  min_size: nonnegParam,
  max_size: nonnegParam,
  sort: z.enum(SORTS as [string, ...string[]]).optional().catch(undefined).prefault(undefined),
  match: z.enum(['all', 'any']).optional().catch(undefined).prefault(undefined),
  page: z.coerce.number().int().positive().optional().catch(undefined).prefault(undefined),
  limit: z.coerce.number().int().positive().max(100).optional().catch(undefined).prefault(undefined),
})

type FilesSearch = z.infer<typeof filesSearchSchema>

// List identity for the query key: validated search fields only; every
// search field is list identity here, so the whole validated search maps.
function filesQueryFor(workspaceId: number, search: FilesSearch): FilesQuery {
  return {
    workspaceId,
    q: search.q,
    mime: search.mime,
    min_size: search.min_size,
    max_size: search.max_size,
    sort: search.sort,
    match: search.match,
    page: search.page,
    limit: search.limit,
  }
}


// ROUTER-16 (transactions/clients pattern): rendered inside the root
// shell/layout, so chrome survives while this leaf suspends on a
// search-key change or its loader fails — the root boundary would drop
// the shell.


export const Route = createFileRoute('/workspaces/$workspaceId/files/')({
  head: () => ({ meta: [{ title: 'Files' }] }),
  validateSearch: filesSearchSchema,
  loaderDeps: ({ search }: { search: FilesSearch }) => search,
  loader: async ({ params, deps, location, context }: { params: { workspaceId: string }; deps: FilesSearch; location: { searchStr: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/files`
    if (workspaceId === null) return { page: { status: 'denied' as const }, saved: null }
    // QUERY-10/17: mandatory awaited query() prefetch (no .catch noop);
    // files is critical page data and a failed load propagates to the
    // error boundary as before. The suspense read in the component
    // resolves synchronously from this entry on SSR and client nav alike.
    // ROUTER-43: start independent ListViews alongside page query; gates
    // below (signed-out, ok/canRead) discard it.
    const savedPromise = loadWorkspaceListViews({ data: { workspaceId, list: 'files' } })
    savedPromise.catch(() => {})
    const page = await context.queryClient.query(workspaceFilesOptions(filesQueryFor(workspaceId, deps)))
    if (page.status === 'signed-out') {
      throwSignedOut({ returnTo })
    }
    const saved = page.status === 'ok' && page.context.canRead ? await savedPromise : null
    const resolved = resolveDefaultListView(saved, location.searchStr)
    throwRedirectQuery({ baseHref: returnTo, redirectQuery: resolved.redirectQuery })
    if (page.status === 'ok' && page.context.canRead) {
      const href = pageRecoveryHref(returnTo, location.searchStr, deps.page, page.total, page.limit)
      if (href) throw redirect({ href })
    }
    return { page, saved: resolved.result }
  },
  pendingComponent: RoutePending,
  errorComponent: TableRouteError,
  component: FilesPage,
})

// Files serialization divergence (kept per-route): param order
// q/mime/min_size/max_size/sort/match, `match=all` elided, `page` only > 1.
const serializeFiles: SearchParamsSerializer<FilesSearch> = (merged, params) => {
  if (merged.q) params.set('q', merged.q)
  if (merged.mime) params.set('mime', merged.mime)
  if (merged.min_size !== undefined) params.set('min_size', String(merged.min_size))
  if (merged.max_size !== undefined) params.set('max_size', String(merged.max_size))
  if (merged.sort) params.set('sort', merged.sort)
  if (merged.match && merged.match !== 'all') params.set('match', merged.match)
  if (merged.page && merged.page > 1) params.set('page', String(merged.page))
  if (merged.limit) params.set('limit', String(merged.limit))
}

function buildParams(search: FilesSearch, overrides: Partial<FilesSearch>): URLSearchParams {
  return buildSearchParams(search, overrides, serializeFiles)
}

function hrefFor(path: string, search: FilesSearch, overrides: Partial<FilesSearch>): string {
  return buildHref(path, search, overrides, serializeFiles)
}
// Table features/setup shared via lib/server-table (useServerTable).

// Files sortable keys are the SORTS whitelist field parts (`-` = desc).
const SORTABLE_FILE_KEYS = ['original_name', 'size', 'created_at']


// Files filters are separate params, not one value per column: `mime` maps
// to the detected_mime column; the size bounds ride together as the size
// column's `[min_size, max_size]` value. `q` is the global filter; `match`
// (all/any) is not a column filter and is preserved untouched by sync.
function columnFiltersFromSearch(search: FilesSearch): ColumnFilter[] {
  const filters: ColumnFilter[] = []
  if (search.mime) filters.push({ id: 'detected_mime', value: search.mime })
  if (search.min_size !== undefined || search.max_size !== undefined) {
    filters.push({ id: 'size', value: [search.min_size, search.max_size] })
  }
  return filters
}




function FilesStatusView({ data }: { data: FilesView }) {
  const labels = useLabels(LABELS)
  const notFound = data.status === 'not-found'
  return <DeniedScreen title={notFound ? labels.notFound : labels.denied} body={notFound ? labels.notFoundBody : labels.deniedBody} />
}

function FilesPage() {
  const params = Route.useParams()
  const workspaceIdNum = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' page for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids render via FilesContent,
  // whose options the loader already prefetched through
  // queryClient.query (server call still happens in the loader).
  if (!Number.isInteger(workspaceIdNum) || workspaceIdNum <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <FilesContent key={workspaceIdNum} workspaceIdNum={workspaceIdNum} />
}

function FilesContent({ workspaceIdNum }: { workspaceIdNum: number }) {
  const search: FilesSearch = Route.useSearch()
  const { saved } = Route.useLoaderData()
  const params = Route.useParams()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). Hydration-safe by
  // construction: on SSR the loader await fills the dehydrated entry before
  // hydration, and on client navigation the loader awaits the same key
  // before this component commits — so the suspense read resolves
  // synchronously in both paths and never suspends cold (no mismatch, no
  // loader-page fallback needed; the old useQuery + loaderPage fallback
  // is dropped). Suspend-on-keychange can only occur if the cache entry
  // is absent at commit (e.g. evicted), which the route pendingComponent
  // above covers inside the shell. signed-out/denied/not-found arrive as
  // resolved values, not throws, so the branches below render them
  // unchanged; only a failed load throws, to RouteError/the loader await.
  // Search params stay the source of truth above.
  const { data } = useSuspenseQuery(
    workspaceFilesOptions(filesQueryFor(workspaceIdNum, search)),
  )
  usePageRecovery(search.page, data.status === 'ok' && data.context.canRead ? data.total : undefined, data.status === 'ok' ? data.limit : undefined)
  const queryClient = useQueryClient()
  const locale = useLocale()
  const labels = LABELS[locale]
  const density = useTableDensity()

  const limitFormRef = useRef<HTMLFormElement>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  const successRef = useRef<HTMLDivElement>(null)
  const [filterOpen, setFilterOpen] = useState(false)
  const [filterFields, setFilterFields] = useState<Array<'mime' | 'min_size' | 'max_size'>>([])
  const [busy, setBusy] = useState(false)
  const [uploadOverride, setUploadOverride] = useState<boolean | null>(null)
  const [uploadFiles, setUploadFiles] = useState<File[]>([])
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [columnPrefs, setColumnPrefs] = useSyncedListColumns(
    workspaceIdNum,
    'files',
    saved?.status === 'ok' ? saved.views : null,
  )
  const [selectedIds, setSelectedIds] = useState<Record<string, boolean>>({})
  const actorId = Route.useRouteContext().shell?.user.id
  const restoredKey = useRef<string | null>(null)
  useEffect(() => {
    const origin = history.state?.filesOrigin
    if (!origin?.key || origin.key !== history.state.__TSR_key || !actorId || origin.actorId !== actorId ||
      origin.workspaceId !== params.workspaceId || data.status !== 'ok' || !data.context.canRead) return
    if (restoredKey.current === origin.key) {
      const ids = data.context.files.filter(file => selectedIds[file.id]).map(file => file.id)
      history.replaceState({ ...history.state, filesOrigin: { ...origin, ids } }, '')
      return
    }
    restoredKey.current = origin.key
    const ids = new Set(Array.isArray(origin.ids) ? origin.ids : [])
    const visible = data.context.files.filter(file => ids.has(file.id))
    setSelectedIds(Object.fromEntries(visible.map(file => [file.id, true])))
    const actions = document.querySelectorAll<HTMLElement>('[data-file-actions] button, a[data-file-actions]')
    const target = Array.from(actions).find(el => el.closest<HTMLElement>('[data-file-actions]')?.dataset.fileActions === origin.fileId && el.offsetWidth)
    const focus = target ?? document.getElementById('file-q')
    focus?.focus()
  }, [actorId, data, params.workspaceId, selectedIds])

  useEffect(() => { if (error) { setUploadOverride(null); errorRef.current?.focus() } }, [error])
  useEffect(() => { if (notice) successRef.current?.focus() }, [notice])
  const navigate = Route.useNavigate()
  const formatDate = (value: string) => formatDateMedium(locale, value)
  const columns = [
    { key: 'original_name', label: labels.name },
    { key: 'id', label: 'ID' },
    { key: 'detected_mime', label: labels.type },
    { key: 'size', label: labels.size },
    { key: 'created_at', label: labels.createdAt },
  ]
  // Server-backed column prefs are applied before the table; original_name
  // is the fixed identifier and stays pinned first.
  const visibleColumns = visibleColumnPrefs(columns, columnPrefs, ['original_name'])
  // Go `q` searches original_name only (internal/files/service.go:875).
  const tableColumns: ColumnDef<ServerTableFeatures, FileItem>[] = visibleColumns.map((column) => ({
    id: column.key,
    header: column.label,
    accessorFn: (file: FileItem) =>
      column.key === 'original_name'
        ? file.name
        : column.key === 'id'
          ? file.id
          : column.key === 'detected_mime'
            ? file.mime
            : column.key === 'size'
              ? file.size
              : file.createdAt,
    enableSorting: column.key !== 'id' && column.key !== 'detected_mime',
    enableColumnFilter: column.key === 'detected_mime' || column.key === 'size',
    enableGlobalFilter: column.key === 'original_name',
    cell: ({ getValue, row }) =>
      column.key === 'size'
        ? `${formatNumber(row.original.size, locale)} ${labels.bytes}`
        : column.key === 'created_at'
          ? formatDate(String(getValue()))
          : column.key === 'original_name'
            ? <a className={tableRowCellLinkClass} href={`/workspaces/${encodeURIComponent(params.workspaceId)}/files/${encodeURIComponent(row.original.id)}`}>{String(getValue())}</a>
            : getValue(),
  }))
  const seededSorting = sortingFromSearch(search, SORTABLE_FILE_KEYS, { prefixed: true, defaultSort: '-created_at', fallbackId: 'created_at' })
  const seededColumnFilters = columnFiltersFromSearch(search)
  const seededPagination: PaginationState = {
    pageIndex:
      data.status === 'ok' ? Math.max(0, data.page - 1) : Math.max(0, (search.page ?? 1) - 1),
    // Go limit is 1..100 (default 50); no Infinity/"all rows" spelling here.
    pageSize: search.limit ?? (data.status === 'ok' ? data.limit : 50),
  }
  // State is seeded from URL search and synced back to the same params.
  // Anchor sort/pagination links and GET filter forms stay primary; these
  // handlers are the programmatic sync-back path.
  const syncSearch = (patch: Partial<FilesSearch>) => {
    void navigate({ replace: true, search: (prev: FilesSearch) => ({ ...prev, ...patch }) })
  }
  const table = useServerTable({
    columns: tableColumns,
    getRowId: (row) => row.id,
    data: data.status === 'ok' ? data.files : [],
    rowCount: data.status === 'ok' ? data.total : 0,
    sorting: seededSorting,
    columnFilters: seededColumnFilters,
    globalFilter: search.q || undefined,
    pagination: seededPagination,
    onSortingChange: (next) => {
      const first = next[0]
      syncSearch({
        // `-` prefix = descending; clearing the sort drops the param and
        // Go re-applies its `-created_at` default.
        sort: first ? `${first.desc ? '-' : ''}${first.id}` : undefined,
        page: undefined,
      })
    },
    onColumnFiltersChange: (next) => {
      const mimeValue = next.find((filter) => filter.id === 'detected_mime')?.value
      const sizeValue = next.find((filter) => filter.id === 'size')?.value
      const sizeBounds = Array.isArray(sizeValue) ? sizeValue : []
      const bound = (value: unknown) =>
        typeof value === 'number' && Number.isInteger(value) && value >= 0 ? value : undefined
      syncSearch({
        mime: typeof mimeValue === 'string' && mimeValue !== '' ? mimeValue : undefined,
        min_size: bound(sizeBounds[0]),
        max_size: bound(sizeBounds[1]),
        page: undefined,
      })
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


  // 'signed-out' cannot arrive here from the loader (it redirects), but a
  // client refetch can surface it; fail closed to denied copy.
  if (data.status !== 'ok') {
    return <FilesStatusView data={data} />
  }

  const context = data.context
  const workspaceId = context.workspaceId
  const csrf = data.csrf ?? ''
  const pagePath = `/workspaces/${encodeURIComponent(params.workspaceId)}/files`
  const recovery = context.recovery ?? null
  const selectedFiles = context.files.filter((file) => selectedIds[file.id])
  const pageSelected = selectedFiles.length
  const fileSelection = (file: FileItem) => (
    <Checkbox
      data-record-select
      aria-label={labels.selectRow.replace('{name}', file.name)}
      checked={Boolean(selectedIds[file.id])}
      onChange={(event) => {
        const checked = event.target.checked
        setSelectedIds((current) => {
          const next = { ...current }
          if (checked) next[file.id] = true
          else delete next[file.id]
          return next
        })
      }}
    />
  )
  function openVersions(event: React.MouseEvent<HTMLAnchorElement>, fileId: string) {
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) return
    event.preventDefault()
    const filesOrigin = {
      key: history.state?.__TSR_key, actorId, workspaceId: params.workspaceId, fileId,
      ids: selectedFiles.map(file => file.id),
    }
    history.replaceState({ ...history.state, filesOrigin }, '')
    void navigate({
      to: '/workspaces/$workspaceId/files/$fileId/versions',
      params: { workspaceId: params.workspaceId, fileId },
      state: { filesFrom: pagePath },
    })
  }
  const fileActions = (file: FileItem) => (
    <div data-file-actions={file.id}>
    <RecordActionsMenu
      label={file.name}
      items={[
        entityAction('file', 'open', { label: labels.open, href: `${pagePath}/${encodeURIComponent(file.id)}` }),
        entityAction('file', 'download', { label: labels.download, href: `${pagePath}/${encodeURIComponent(file.id)}/download` }),
      {
        ...entityAction('file', 'versions', { label: labels.versions, href: pagePath + '/' + encodeURIComponent(file.id) + '/versions' }),
        render: <a href={pagePath + '/' + encodeURIComponent(file.id) + '/versions'} onClick={event => openVersions(event, file.id)} />,
      },
        ...(context.canUpload ? [entityAction('file', 'copy', { label: labels.copy, href: `${pagePath}/${encodeURIComponent(file.id)}/copy` })] : []),
      ]}
      askAI={{ reference: { kind: 'record', type: 'file', id: file.id }, label: file.name, summary: file.mime }}
    />
    </div>
  )
  const recoveryText = recovery
    ? recovery.state === 'pending'
      ? labels.recovered
      : recovery.state === 'completed'
        ? labels.completeConfirm
        : recovery.cleanupPending
          ? labels.cleanup
          : labels.stopped
    : null
  const uploadOpen = uploadOverride ?? Boolean(error || recovery || busy)
  const clearHref = clearedListHref(pagePath, buildParams(search, { q: undefined, mime: undefined, min_size: undefined, max_size: undefined, match: undefined, page: 1 }))
  const hasFilters = Boolean(search.q || search.mime || search.min_size !== undefined || search.max_size !== undefined)
  const filterCount = [search.mime, search.min_size, search.max_size].filter((value) => value !== undefined && value !== '').length
  const listQueryValue = listReferenceQuery(search as Record<string, unknown>, ['q', 'mime', 'min_size', 'max_size', 'sort', 'match', 'page', 'limit'])
  const listReferenceLabel = [
    labels.title,
    search.q ? `${labels.search}: ${search.q}` : null,
    search.mime ? `${labels.type}: ${search.mime}` : null,
    search.min_size !== undefined ? `${labels.minSize}: ${search.min_size}` : null,
    search.max_size !== undefined ? `${labels.maxSize}: ${search.max_size}` : null,
    search.match === 'any' ? labels.matchAny : null,
  ].filter(Boolean).join(' · ')
  const fileFilterFields = ['mime', 'min_size', 'max_size'] as const
  const filterFieldLabels = { mime: labels.type, min_size: labels.minSize, max_size: labels.maxSize }
  const setFilterPanelOpen = (open: boolean) => {
    if (open) setFilterFields(fileFilterFields.filter((field) => search[field] !== undefined && search[field] !== ''))
    setFilterOpen(open)
  }
  const page = context.page
  const limit = context.limit
  const pageCount = pageCountFor(context.total, limit)
  const sortHref = (key: string) => {
    const active = (context.sort ?? '').replace(/^-/, '') === key
    const descending = active ? !(context.sort ?? '').startsWith('-') : key !== 'original_name'
    return `${hrefFor(pagePath, search, { sort: descending ? `-${key}` : key, page: 1 })}#files-table`
  }
  const sortState = (key: string) =>
    (context.sort ?? '').replace(/^-/, '') === key
      ? (context.sort ?? '').startsWith('-') ? 'descending' as const : 'ascending' as const
      : undefined

  function uploadError(code: string | undefined): string {
    switch (code) {
      case 'file-choose': return labels.chooseFile
      case 'file-invalid': return labels.invalid
      case 'file-oversize': return labels.oversize
      case 'file-workspace-limit': return labels.workspaceLimit
      case 'file-accounting': return labels.accounting
      case 'file-pending': return labels.pending
      default: return labels.unknown
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    const form = event.currentTarget
    const file = uploadFiles[0]
    if (!file) {
      setError(labels.chooseFile)
      return
    }
    setBusy(true)
    setError(null)
    setNotice(null)
    try {
      const formData = new FormData()
      formData.set('workspaceId', String(workspaceId))
      formData.set('csrf', csrf)
      if (context.operationId) formData.set('operationId', context.operationId)
      formData.set('file', file)
      const outcome = await uploadFile({ data: formData })
      if (outcome.status === 401) {
        goToLogin(pagePath)
        return
      }
      if (outcome.status === 200 && outcome.result) {
        setNotice(labels.success)
        setUploadFiles([])
        form.reset()
        await queryClient.invalidateQueries({ queryKey: ['workspace-files', { workspaceId }] })
        return
      }
      setError(uploadError(outcome.problem?.code))
      await queryClient.invalidateQueries({ queryKey: ['workspace-files', { workspaceId }] })
    } catch {
      setError(labels.unknown)
    } finally {
      setBusy(false)
    }
  }

  async function act(kind: 'cancel' | 'acknowledge') {
    if (busy || !recovery) return
    setBusy(true)
    setError(null)
    try {
      const outcome = kind === 'cancel'
        ? await cancelFileUpload({ data: { workspaceId, fileId: recovery.fileId, csrf } })
        : await acknowledgeFileUpload({ data: { workspaceId, fileId: recovery.fileId, csrf } })
      if (outcome.status === 401) {
        goToLogin(pagePath)
        return
      }
      if (outcome.status !== 200) {
        setError(uploadError(outcome.problem?.code))
        return
      }
      await queryClient.invalidateQueries({ queryKey: ['workspace-files', { workspaceId }] })
    } catch {
      setError(labels.unknown)
    } finally {
      setBusy(false)
    }
  }



  return (
    <div data-record-list className={pageStackClass}>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h1 tabIndex={-1} autoFocus className={`${headingPageClass} outline-none`}>{labels.title}</h1>
          {context.canRead && <p className="text-sm text-muted-foreground">{labels.recent} · {context.total}</p>}
        </div>
        <FeatureSettingsLink workspaceId={String(workspaceIdNum)} scope="files" />
      </div>
      {error ? (
        <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="outline-none">
          <span>{error}</span>
        </Alert>
      ) : null}
      {notice ? (
        <Alert ref={successRef} tabIndex={-1} role="status" variant="success" className="outline-none">
          <span>{notice}</span>
        </Alert>
      ) : null}

      {context.canUpload ? (
        <section aria-labelledby="file-upload-heading" className="flex flex-col gap-3">
          <Collapsible
            open={uploadOpen}
            onOpenChange={setUploadOverride}
            className="flex flex-col gap-4"
            trigger={<span id="file-upload-heading">{labels.upload}</span>}
            // shortcut: [&>svg:last-child]:hidden hides the wrapper's chevron (no chevron in the old summary); drop when ui/collapsible gains a chevron opt-out.
            triggerClassName={buttonVariants({ variant: 'default', className: 'min-h-11 w-full cursor-pointer self-start sm:w-auto [&>svg:last-child]:hidden' })}
          >

          {recovery && recoveryText ? (
            <div className="flex flex-col gap-3" aria-labelledby="file-recovery-heading">
              <h3 id="file-recovery-heading" className="font-bold">{labels.recoveryHeading}</h3>
              <p>{recoveryText}</p>
              {recovery.state === 'pending' ? (
                <div className="flex flex-wrap gap-3">
                  <a className={buttonVariants({ variant: 'secondary', className: 'min-h-11' })} href={pagePath}>{labels.checkUpload}</a>
                  <form onSubmit={(event) => { event.preventDefault(); void act('cancel') }}>
                    <Button type="submit" variant="secondary" className="min-h-11" disabled={busy}>{labels.cancelUpload}</Button>
                  </form>
                </div>
              ) : (
                <form onSubmit={(event) => { event.preventDefault(); void act('acknowledge') }}>
                  <Button type="submit" variant="secondary" className="min-h-11 self-start" disabled={busy}>{labels.done}</Button>
                </form>
              )}
            </div>
          ) : null}

          <form onSubmit={(event) => void submit(event)} className="flex flex-col gap-3">
            <label htmlFor="file-upload" className="font-bold">{labels.choose}</label>
            <FileInput id="file-upload" name="file" required disabled={busy} value={uploadFiles} onValueChange={setUploadFiles} trigger={labels.choose} removeLabel={(fileName) => `${labels.removeFile}: ${fileName}`} className="max-w-lg" />
            {busy ? (
              <>
                <Progress value={null} className="max-w-lg" aria-label={labels.progress} />
                <p role="status" aria-live="polite">{labels.uploading}</p>
              </>
            ) : null}
            <Button type="submit" className="min-h-11 self-start" disabled={busy} aria-busy={busy}>
              {busy ? labels.uploading : labels.upload}
            </Button>
          </form>
          </Collapsible>
        </section>
      ) : null}

      {context.canRead ? (
        <section aria-labelledby="files-list-heading" className="flex flex-col gap-4">
          <h2 id="files-list-heading" className="sr-only">{labels.recent}</h2>

          {[search.mime, search.min_size, search.max_size].filter((value) => value !== undefined && value !== '').length > 0 ? (
            <ul className="flex flex-wrap gap-2" aria-label={labels.filters}>
              {search.mime ? (
                <li className="flex items-center gap-2">
                  <span className={badgeVariants({ variant: 'outline', className: 'gap-1 py-3' })}>
                    {`${labels.type}: ${search.mime}`}
                    <a className="text-primary underline underline-offset-4 hover:text-primary/80" href={`${hrefFor(pagePath, search, { mime: undefined, page: 1 })}${buildParams(search, { mime: undefined, page: 1 }).toString() ? '&' : '?'}all=1`} aria-label={`${labels.removeFilter}: ${labels.type}`}>
                      ×
                    </a>
                  </span>
                </li>
              ) : null}
              {search.min_size !== undefined ? (
                <li className="flex items-center gap-2">
                  <span className={badgeVariants({ variant: 'outline', className: 'gap-1 py-3' })}>
                    {`${labels.minSize}: ${search.min_size}`}
                    <a className="text-primary underline underline-offset-4 hover:text-primary/80" href={`${hrefFor(pagePath, search, { min_size: undefined, page: 1 })}${buildParams(search, { min_size: undefined, page: 1 }).toString() ? '&' : '?'}all=1`} aria-label={`${labels.removeFilter}: ${labels.minSize}`}>
                      ×
                    </a>
                  </span>
                </li>
              ) : null}
              {search.max_size !== undefined ? (
                <li className="flex items-center gap-2">
                  <span className={badgeVariants({ variant: 'outline', className: 'gap-1 py-3' })}>
                    {`${labels.maxSize}: ${search.max_size}`}
                    <a className="text-primary underline underline-offset-4 hover:text-primary/80" href={`${hrefFor(pagePath, search, { max_size: undefined, page: 1 })}${buildParams(search, { max_size: undefined, page: 1 }).toString() ? '&' : '?'}all=1`} aria-label={`${labels.removeFilter}: ${labels.maxSize}`}>
                      ×
                    </a>
                  </span>
                </li>
              ) : null}
            </ul>
          ) : null}

          <div className="flex flex-wrap items-end gap-3">
            <form method="get" action={pagePath} className="flex w-full flex-wrap items-end gap-2 sm:w-auto">
              <div className="min-w-0 flex-1 sm:flex-none">
                <label htmlFor="file-q" className="block font-medium">{labels.search}</label>
                <InputGroup className="mt-1 sm:w-56">
                  <Input id="file-q" name="q" type="search" defaultValue={context.search} />
                  <InputClear aria-label={labels.clearSearch} />
                </InputGroup>
              </div>
              <HiddenInputs fields={[['mime', search.mime], ['min_size', search.min_size?.toString()], ['max_size', search.max_size?.toString()], ['match', search.match], ['sort', search.sort], ['limit', search.limit], ['all', '1']]} />
              <Button type="submit" variant="outline" className="min-h-11">{labels.search}</Button>
            </form>
            <AskAIButton
              reference={{ kind: 'list', type: 'files', query: listQueryValue }}
              label={listReferenceLabel}
            />
            <FilterPanel count={filterCount} labels={{ filters: labels.filters }} open={filterOpen} onOpenChange={setFilterPanelOpen}>
              <form key={String(filterOpen)} method="get" action={pagePath} className="flex flex-col gap-3 p-4" aria-label={labels.filterLegend}>
                <HiddenInputs fields={[['q', search.q], ['sort', search.sort], ['limit', search.limit], ['all', '1']]} />
                {filterFields.map((field, index) => (
                  <FilterConditionEditor key={field}
                    field={field}
                    fields={fileFilterFields.map((item) => ({ value: item, label: filterFieldLabels[item], disabled: item !== field && filterFields.includes(item) }))}
                    onFieldChange={(next) => setFilterFields(filterFields.map((item, i) => i === index ? next : item))}
                    operator={field === 'mime' ? (locale === 'es' ? 'es' : 'is') : field === 'min_size' ? '≥' : '≤'}
                    value={{ kind: 'input', name: field, type: field === 'mime' ? 'text' : 'number', min: field === 'mime' ? undefined : 0, step: field === 'mime' ? undefined : 1, defaultValue: String(search[field] ?? '') }}
                    labels={{ field: locale === 'es' ? 'Campo' : 'Field', operator: locale === 'es' ? 'Operador' : 'Operator', value: locale === 'es' ? 'Valor' : 'Value', remove: `${labels.removeFilter}: ${filterFieldLabels[field]}` }}
                    onRemove={() => setFilterFields(filterFields.filter((item) => item !== field))}
                  />
                ))}
                {filterFields.length < fileFilterFields.length ? <FilterAddCondition label={locale === 'es' ? 'Agregar condición' : 'Add condition'} onClick={() => {
                  const next = fileFilterFields.find((field) => !filterFields.includes(field))
                  if (next) setFilterFields([...filterFields, next])
                }} /> : null}
                <label className="flex flex-col gap-1">{locale === 'es' ? 'Coincidencia' : 'Match'}
                  <Select name="match" defaultValue={search.match ?? 'all'} items={[{ value: 'all', label: labels.matchAll }, { value: 'any', label: labels.matchAny }]} />
                </label>
                <p className="text-sm text-muted-foreground">{locale === 'es' ? 'Los límites mínimo y máximo forman una sola condición de tamaño.' : 'Minimum and maximum bounds form one size condition.'}</p>
                <FilterActions cancelLabel={locale === 'es' ? 'Cancelar' : 'Cancel'} applyLabel={locale === 'es' ? 'Aplicar' : 'Apply'} onCancel={() => setFilterPanelOpen(false)} />
              </form>
            </FilterPanel>
            <ListViewSwitcher
              workspaceId={workspaceId}
              listKey="files"
              csrf={data.csrf}
              initialViews={saved?.status === 'ok' ? saved.views : null}
              currentQuery={(() => {
                const query = buildParams(search, {})
                query.delete('q')
                query.delete('page')
                query.delete('limit')
                return query.toString()
              })()}
              currentQ={search.q}
              locale={locale}
              onApplied={(query) => {
                const target = query || 'all=1'
                const parsed = filesSearchSchema.parse(Object.fromEntries(new URLSearchParams(target)))
                if (Object.values(parsed).every((value) => value === undefined)) {
                  window.location.href = `${pagePath}?${target}`
                  return
                }
                void navigate({ search: parsed })
              }}
            />
            {hasFilters ? <a className="underline min-h-11 content-center" href={clearHref}>{labels.clearFilters}</a> : null}
          </div>

          {context.files.length === 0 ? (
            context.total > 0 ? (
              <EmptyState as="p" role="status" className={MUTED_TEXT} description={<>{labels.rowsPastEnd.replace('{total}', String(context.total))}{' '}</>}>
                <a className="underline underline-offset-2" href={hrefFor(pagePath, search, { page: 1 })}>{labels.firstPage}</a>
              </EmptyState>
            ) : hasFilters ? (
              <EmptyState role="status" className={MUTED_TEXT} title={labels.noResults} description={labels.noMatches}>
                <a className={buttonVariants({ variant: 'outline', className: 'min-h-11 content-center' })} href={clearHref}>{search.q && !search.mime && search.min_size === undefined && search.max_size === undefined ? labels.clearSearch : labels.clearFilters}</a>
              </EmptyState>
            ) : (
              <div className="flex flex-col items-center gap-4 px-4 text-center">
                <h3 className={headingSectionClass}>{labels.emptyTitle}</h3>
                <p>{labels.emptyDescription}</p>
                {context.canUpload ? (
                  <Button type="button" className="min-h-11" disabled={busy} onClick={() => {
                    setUploadOverride(true)
                    requestAnimationFrame(() => document.getElementById('file-upload')?.focus())
                  }}>{labels.upload}</Button>
                ) : null}
              </div>
            )
           ) : (
             <>
            <RecordSelectionBar
              count={selectedFiles.length}
              onClear={() => setSelectedIds({})}
              askAI={selectedFiles.map((file) => ({
                reference: { kind: 'record', type: 'file', id: file.id },
                label: file.name,
                summary: file.mime,
              }))}
            />
            <RecordViews locale={locale} records={table.getRowModel().rows.map(({ original: item }) => ({
                  href: pagePath + '/' + encodeURIComponent(item.id), name: item.name,
                  selection: fileSelection(item), actions: fileActions(item),
                  context: [formatDate(item.createdAt), item.mime].filter(Boolean).join(' · '),
                  value: formatNumber(item.size, locale) + ' ' + labels.bytes,
                }))}>
            <ServerColumnSelector
              workspaceId={workspaceId}
              listKey="files"
              csrf={data.csrf}
              columns={columnPrefs}
              options={columns}
              fixedKeys={['original_name']}
              locale={locale}
              panelId="files-columns"
              onColumnsChange={setColumnPrefs}
            />
                <p id="files-table-scroll" className="sr-only">{labels.tableScroll}</p>
            <div id="files-table" className="max-w-full overflow-x-auto border-y border-border focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring" role="region" aria-label={labels.recent} aria-describedby="files-table-scroll" tabIndex={0}>
              <table className={`w-full text-left text-sm [&_tr]:border-b [&_tr]:border-border ${tableDensityCellsClass} ${tableDensityClass(density)} ${stickyTableHeadClass} ${tableSelectionActionsClass}`} aria-label={labels.recent}>
                 <thead>
                   <tr>
                     <th scope="col">
                       <Checkbox
                         aria-label={labels.selectPage}
                         checked={pageSelected === 0 ? false : pageSelected === context.files.length ? true : 'indeterminate'}
                         onChange={(event) => {
                           const checked = event.target.checked
                           setSelectedIds((current) => {
                             const next = { ...current }
                             for (const file of context.files) {
                               if (checked) next[file.id] = true
                               else delete next[file.id]
                             }
                             return next
                           })
                         }}
                       />
                     </th>
                     {table.getHeaderGroups()[0]?.headers.map((header) => {
                      const key = header.column.id
                      const label = String(header.column.columnDef.header ?? key)
                      const nonSortable = key === 'detected_mime' || key === 'id'
                      const sortDir = sortState(key)
                      return (
                        <SortHeaderCell
                          key={header.id}
                          active={sortDir !== undefined}
                          descending={sortDir === 'descending'}
                          sortable={!nonSortable}
                          className={key === 'size' ? 'text-right tabular-nums' : undefined}
                          href={nonSortable ? undefined : sortHref(key)}
                          ariaLabel={nonSortable ? undefined : labels.sortBy.replace('{name}', label)}
                        >
                          <table.FlexRender header={header} />
                        </SortHeaderCell>
                      )
                    })}
                    <th scope="col"><span className="sr-only">{labels.actions}</span></th>
                  </tr>
                </thead>
                <tbody>
                  {table.getRowModel().rows.map((row) => {
                    const file = row.original
                     return (
                       <tr key={file.id}>
                         <td>
                           {fileSelection(file)}
                         </td>
                         {row.getAllCells().map((cell) => cell.column.id === 'original_name' ? (
                           <th key={cell.id} scope="row" className="relative [overflow-wrap:anywhere]">
                            <table.FlexRender cell={cell} />
                          </th>
                         ) : (
                           <td key={cell.id} className={`${cell.column.id === 'size' ? 'text-right tabular-nums [overflow-wrap:anywhere]' : '[overflow-wrap:anywhere]'}`}>
                             <table.FlexRender cell={cell} />
                           </td>
                         ))}
                         <td>
                           {fileActions(file)}
                         </td>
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
              hrefFor={(nextPage) => hrefFor(pagePath, search, { page: nextPage })}
              labels={labels}
              navLabel={labels.recent}
              linkClassName="min-h-11 content-center"
              disabledClassName="pointer-events-none min-h-11 text-muted-foreground"
            >
              <form ref={limitFormRef} method="get" action={pagePath} className="ml-auto flex items-end gap-2">
                <div>
                  <label htmlFor="file-limit" className="block text-sm font-medium">{labels.pageSize}</label>
                  <Select id="file-limit" name="limit" defaultValue={String(limit)} items={[10, 30, 50, 100].map((size) => ({ value: String(size), label: String(size) }))} className="mt-1 min-h-11" onValueChange={() => { window.setTimeout(() => limitFormRef.current?.requestSubmit(), 0) }} />
                </div>
                <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}>{labels.apply}</button>
                <HiddenInputs fields={[['q', search.q], ['mime', search.mime], ['min_size', search.min_size !== undefined ? String(search.min_size) : undefined], ['max_size', search.max_size !== undefined ? String(search.max_size) : undefined], ['sort', search.sort], ['match', search.match]]} />
              </form>
            </PaginationFooter>
          ) : null}
        </section>
      ) : null}
    </div>
  )
}
