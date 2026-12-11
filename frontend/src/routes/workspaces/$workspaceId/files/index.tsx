import { Alert } from '../../../../components/ui/alert'
import { NativeSelect } from '../../../../components/ui/native-select'
import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect } from '@tanstack/react-router'
import { z } from 'zod'
import { useSuspenseQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { uploadFile, workspaceFilesOptions, type FilesQuery, type FilesView } from '../../../../server/files'
import { acknowledgeFileUpload, cancelFileUpload } from '../../../../server/file-versions'
import { loadWorkspaceListViews, resolveDefaultListView } from '../../../../server/list-views'
import { ListViewSwitcher } from '../../../../components/ListViewSwitcher'
import {
  type ColumnDef,
  type ColumnFilter,
  type PaginationState,
  type SortingState,
} from '@tanstack/react-table'
import { useServerTable, type ServerTableFeatures } from '../../../../lib/server-table'
import type { FileItem, ListViewsContext } from '../../../../server/private-ui-types'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'

type Locale = 'en' | 'es'

// Legacy file-list strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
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
    filterLegend: 'Sort and filter files',
    matchAll: 'Match all filters',
    matchAny: 'Match any filter',
    apply: 'Search',
    clearFilters: 'Clear filters',
    name: 'File name',
    size: 'Size in bytes',
    createdAt: 'Created',
    actions: 'Actions',
    download: 'Download',
    versions: 'Version history',
    copy: 'Copy file',
    bytes: 'bytes',
    none: 'No files yet.',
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
    denied: 'Workspace not available',
    deniedBody: 'This workspace is not available with your current permissions.',
    notFound: 'Workspace not available',
    notFoundBody: 'The requested files are not available.',
    previous: 'Previous',
    next: 'Next',
    pageSize: 'Rows per page',
    pageOf: 'Page {page} of {pages}',
    rowsPastEnd: 'This page is empty. {total} rows match in total.',
    firstPage: 'First page',
    sortBy: 'Sort by {name}',
  },
  es: {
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
    filterLegend: 'Ordenar y filtrar archivos',
    matchAll: 'Coincidir con todos los filtros',
    matchAny: 'Coincidir con cualquier filtro',
    apply: 'Buscar',
    clearFilters: 'Borrar filtros',
    name: 'Nombre del archivo',
    size: 'Tamaño en bytes',
    createdAt: 'Creado',
    actions: 'Acciones',
    download: 'Descargar',
    versions: 'Historial de versiones',
    copy: 'Copiar archivo',
    bytes: 'bytes',
    none: 'Aún no hay archivos.',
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
    denied: 'Espacio de trabajo no disponible',
    deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    notFound: 'Espacio de trabajo no disponible',
    notFoundBody: 'Los archivos solicitados no están disponibles.',
    previous: 'Anterior',
    next: 'Siguiente',
    pageSize: 'Filas por página',
    pageOf: 'Página {page} de {pages}',
    rowsPastEnd: 'Esta página está vacía. Coinciden {total} filas en total.',
    firstPage: 'Primera página',
    sortBy: 'Ordenar por {name}',
  },
}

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

const rootApi = getRouteApi('__root__')

// ROUTER-16 (transactions/clients pattern): rendered inside the root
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

export const Route = createFileRoute('/workspaces/$workspaceId/files/')({
  head: () => ({ meta: [{ title: 'Files' }] }),
  validateSearch: filesSearchSchema,
  loaderDeps: ({ search }: { search: FilesSearch }) => search,
  loader: async ({ params, deps, location, context }: { params: { workspaceId: string }; deps: FilesSearch; location: { searchStr: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/files`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { page: { status: 'denied' as const }, saved: null }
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
      throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
    }
    const saved = page.status === 'ok' && page.context.canRead ? await savedPromise : null
    const resolved = resolveDefaultListView(saved, location.searchStr)
    if (resolved.redirectQuery) throw redirect({ href: `${returnTo}?${resolved.redirectQuery}` })
    return { page, saved: resolved.result }
  },
  pendingComponent: RoutePending,
  errorComponent: RouteError,
  component: FilesPage,
})

function buildParams(search: FilesSearch, overrides: Partial<FilesSearch>): URLSearchParams {
  const merged = { ...search, ...overrides }
  const params = new URLSearchParams()
  if (merged.q) params.set('q', merged.q)
  if (merged.mime) params.set('mime', merged.mime)
  if (merged.min_size !== undefined) params.set('min_size', String(merged.min_size))
  if (merged.max_size !== undefined) params.set('max_size', String(merged.max_size))
  if (merged.sort) params.set('sort', merged.sort)
  if (merged.match && merged.match !== 'all') params.set('match', merged.match)
  if (merged.page && merged.page > 1) params.set('page', String(merged.page))
  if (merged.limit) params.set('limit', String(merged.limit))
  return params
}

function hrefFor(path: string, search: FilesSearch, overrides: Partial<FilesSearch>): string {
  const params = buildParams(search, overrides)
  const suffix = params.toString() ? `?${params.toString()}` : ''
  return `${path}${suffix}`
}
// Table features/setup shared via lib/server-table (useServerTable).

// Files sortable keys are the SORTS whitelist field parts (`-` = desc).
const SORTABLE_FILE_KEYS = ['original_name', 'size', 'created_at']

function sortingFromSearch(search: FilesSearch): SortingState {
  // Go defaults an absent sort to `-created_at` (internal/uiapi/files_list.go).
  const raw = search.sort ?? '-created_at'
  const desc = raw.startsWith('-')
  const id = desc ? raw.slice(1) : raw
  return SORTABLE_FILE_KEYS.includes(id) ? [{ id, desc }] : [{ id: 'created_at', desc: true }]
}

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
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const notFound = data.status === 'not-found'
  return (
    <main role="alert">
      <h1 className="text-2xl font-bold">{notFound ? labels.notFound : labels.denied}</h1>
      <p className="mt-2">{notFound ? labels.notFoundBody : labels.deniedBody}</p>
    </main>
  )
}

function FilesPage() {
  const { page: loaderPage } = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceIdNum = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via FilesContent, whose options the loader already
  // prefetched through queryClient.query.
  if (!Number.isInteger(workspaceIdNum) || workspaceIdNum <= 0) {
    return <FilesStatusView data={loaderPage} />
  }
  return <FilesContent workspaceIdNum={workspaceIdNum} />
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
  const queryClient = useQueryClient()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  const errorRef = useRef<HTMLDivElement>(null)
  const successRef = useRef<HTMLDivElement>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [columnPrefs, setColumnPrefs] = useState<Pick<ListViewsContext, 'visible' | 'order'> | null>(
    saved?.status === 'ok' ? saved.views : null,
  )

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (notice) successRef.current?.focus() }, [notice])
  const navigate = Route.useNavigate()
  const dateFormat = new Intl.DateTimeFormat(locale === 'es' ? 'es' : 'en-US', { dateStyle: 'medium' })
  const formatDate = (value: string) => {
    const parsed = new Date(value)
    return Number.isNaN(parsed.getTime()) ? value : dateFormat.format(parsed)
  }
  const columns = [
    { key: 'original_name', label: labels.name },
    { key: 'id', label: 'ID' },
    { key: 'detected_mime', label: labels.type },
    { key: 'size', label: labels.size },
    { key: 'created_at', label: labels.createdAt },
  ]
  // Column visibility/order prefs are applied before the table (Go saved
  // views own them via ListViewSwitcher onColumns), so every column handed
  // to the table is visible — same pre-filter as the hand-built table.
  const visibleColumns = columns
    .filter((column) => columnPrefs?.visible?.[column.key] ?? true)
    .sort((a, b) => {
      const order = columnPrefs?.order ?? []
      const ai = order.indexOf(a.key)
      const bi = order.indexOf(b.key)
      return (ai < 0 ? order.length : ai) - (bi < 0 ? order.length : bi)
    })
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
    cell: ({ getValue }) =>
      column.key === 'size'
        ? `${getValue()} ${labels.bytes}`
        : column.key === 'created_at'
          ? formatDate(String(getValue()))
          : getValue(),
  }))
  const seededSorting = sortingFromSearch(search)
  const seededColumnFilters = columnFiltersFromSearch(search)
  const seededPagination: PaginationState = {
    pageIndex:
      data.status === 'ok' ? Math.max(0, data.page - 1) : Math.max(0, (search.page ?? 1) - 1),
    // Go limit is 1..100 (default 50); no Infinity/"all rows" spelling here.
    pageSize: search.limit ?? (data.status === 'ok' ? data.limit : 50),
  }
  // State is seeded from URL search and synced back to the same params.
  // Native <a> sort/pagination links and GET filter forms stay primary
  // (no-JS); these handlers are the programmatic sync-back path.
  const syncSearch = (patch: Partial<FilesSearch>) => {
    void navigate({ replace: true, search: (prev: FilesSearch) => ({ ...prev, ...patch }) })
  }
  const table = useServerTable({
    columns: tableColumns,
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
  const recoveryText = recovery
    ? recovery.state === 'pending'
      ? labels.recovered
      : recovery.state === 'completed'
        ? labels.completeConfirm
        : recovery.cleanupPending
          ? labels.cleanup
          : labels.stopped
    : null
  const hasFilters = Boolean(search.q || search.mime || search.min_size !== undefined || search.max_size !== undefined)
  const page = context.page
  const limit = context.limit
  const pageCount = limit > 0 ? Math.max(1, Math.ceil(context.total / limit)) : 1
  const sortHref = (key: string) => {
    const active = (context.sort ?? '').replace(/^-/, '') === key
    const descending = active ? !(context.sort ?? '').startsWith('-') : key !== 'original_name'
    return hrefFor(pagePath, search, { sort: descending ? `-${key}` : key, page: 1 })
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
    const input = form.elements.namedItem('file') as HTMLInputElement | null
    const file = input?.files?.[0]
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
        window.location.href = `/login?return_to=${encodeURIComponent(pagePath)}`
        return
      }
      if (outcome.status === 200 && outcome.result) {
        setNotice(labels.success)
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
        window.location.href = `/login?return_to=${encodeURIComponent(pagePath)}`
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
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-1">
        <h1 tabIndex={-1} autoFocus className="text-2xl font-bold outline-none">{labels.title}</h1>
        <p>{labels.description}</p>
      </div>
      {context.canRead ? (
        <ListViewSwitcher
          workspaceId={workspaceId}
          listKey="files"
          csrf={data.csrf}
          initialViews={saved?.status === 'ok' ? saved.views : null}
          columnLabels={Object.fromEntries(columns.map((column) => [column.key, column.label]))}
          currentQuery={(() => {
            const query = buildParams(search, {})
            query.delete('q')
            query.delete('page')
            query.delete('limit')
            return query.toString()
          })()}
          currentQ={search.q}
          locale={locale}
          onColumns={setColumnPrefs}
          onApplied={(query) => {
            const target = query || 'all=1'
            const parsed = filesSearchSchema.parse(Object.fromEntries(new URLSearchParams(target)))
            // Validated-empty (incl. the `all=1` clear sentinel) must stay in
            // the URL verbatim: typed search would serialize bare and the
            // loader's default-view redirect would bounce it back.
            if (Object.values(parsed).every((value) => value === undefined)) {
              window.location.href = `${pagePath}?${target}`
              return
            }
            void navigate({ search: parsed })
          }}
        />
      ) : null}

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
        <section aria-labelledby="file-upload-heading" className="flex flex-col gap-4 rounded-2xl p-4">
          <h2 id="file-upload-heading" className="text-xl font-bold">{labels.upload}</h2>

          {recovery && recoveryText ? (
            <div className="flex flex-col gap-3" aria-labelledby="file-recovery-heading">
              <h3 id="file-recovery-heading" className="font-bold">{labels.recoveryHeading}</h3>
              <p>{recoveryText}</p>
              {recovery.state === 'pending' ? (
                <div className="flex flex-wrap gap-3">
                  <a className={buttonVariants({ variant: 'secondary', className: 'min-h-11' })} href={pagePath}>{labels.checkUpload}</a>
                  <form method="post" action={`${pagePath}/actions`} onSubmit={(event) => { event.preventDefault(); void act('cancel') }}>
                    <input type="hidden" name="csrf" value={csrf} />
                    <input type="hidden" name="fileId" value={recovery.fileId} />
                    <input type="hidden" name="action" value="cancel" />
                    <Button type="submit" variant="secondary" className="min-h-11" disabled={busy}>{labels.cancelUpload}</Button>
                  </form>
                </div>
              ) : (
                <form method="post" action={`${pagePath}/actions`} onSubmit={(event) => { event.preventDefault(); void act('acknowledge') }}>
                  <input type="hidden" name="csrf" value={csrf} />
                  <input type="hidden" name="fileId" value={recovery.fileId} />
                  <input type="hidden" name="action" value="acknowledge" />
                  <Button type="submit" variant="secondary" className="min-h-11 self-start" disabled={busy}>{labels.done}</Button>
                </form>
              )}
            </div>
          ) : null}

          <form method="post" action={`${pagePath}/actions`} encType="multipart/form-data" onSubmit={(event) => void submit(event)} className="flex flex-col gap-3">
            <input type="hidden" name="csrf" value={csrf} />
            <input type="hidden" name="operationId" value={context.operationId ?? ''} />
            <label htmlFor="file-upload" className="font-bold">{labels.choose}</label>
            <Input id="file-upload" name="file" type="file" required className="h-auto min-h-11 w-full max-w-lg file:mr-3 file:rounded-md file:border-0 file:bg-muted file:px-3 file:py-1 file:font-medium" disabled={busy} />
            {busy ? (
              <>
                <progress className="h-2 overflow-hidden rounded-full accent-primary w-full max-w-lg" aria-label={labels.progress} />
                <p role="status" aria-live="polite">{labels.uploading}</p>
              </>
            ) : null}
            <Button type="submit" className="min-h-11 self-start" disabled={busy} aria-busy={busy}>
              {busy ? labels.uploading : labels.upload}
            </Button>
          </form>
        </section>
      ) : null}

      {context.canRead ? (
        <section aria-labelledby="files-list-heading" className="flex flex-col gap-4">
          <h2 id="files-list-heading" className="text-xl font-bold">{labels.recent}</h2>

          <form method="get" action={pagePath} className="flex flex-col gap-3" aria-label={labels.filterLegend}>
            <div>
              <label htmlFor="file-q" className="block font-medium">{labels.search}</label>
              <Input
                id="file-q"
                name="q"
                type="search"
                defaultValue={context.search}
                className="mt-1 min-h-11 w-full sm:w-auto"
              />
            </div>
            <div className="flex flex-wrap items-end gap-3">
              <div>
                <label htmlFor="file-mime" className="block font-medium">{labels.type}</label>
                <Input id="file-mime" name="mime" type="text" defaultValue={context.mime} className="mt-1 min-h-11 w-full sm:w-auto" />
              </div>
              <div>
                <label htmlFor="file-min-size" className="block font-medium">{labels.minSize}</label>
                <Input id="file-min-size" name="min_size" type="number" min={0} defaultValue={context.minSize ?? ''} className="mt-1 min-h-11 w-full sm:w-40" />
              </div>
              <div>
                <label htmlFor="file-max-size" className="block font-medium">{labels.maxSize}</label>
                <Input id="file-max-size" name="max_size" type="number" min={0} defaultValue={context.maxSize ?? ''} className="mt-1 min-h-11 w-full sm:w-40" />
              </div>
              <div>
                <label htmlFor="file-match" className="block font-medium">{labels.filterLegend}</label>
                <NativeSelect id="file-match" name="match" defaultValue={context.match} className="mt-1 min-h-11 w-full sm:w-auto">
                  <option value="all">{labels.matchAll}</option>
                  <option value="any">{labels.matchAny}</option>
                </NativeSelect>
              </div>
              <Button type="submit" variant="outline" className="min-h-11 w-full sm:w-auto">{labels.apply}</Button>
            </div>
            {hasFilters ? (
              <p>
                <a className="underline underline-offset-2" href={pagePath}>{labels.clearFilters}</a>
              </p>
            ) : null}
          </form>

          {context.files.length === 0 ? (
            context.total > 0 ? (
              <p role="status" className="text-sm opacity-80">
                {labels.rowsPastEnd.replace('{total}', String(context.total))}{' '}
                <a className="underline underline-offset-2" href={hrefFor(pagePath, search, { page: 1 })}>{labels.firstPage}</a>
              </p>
            ) : hasFilters ? (
              <div role="status" className="text-sm opacity-80">
                <p>{labels.none}</p>
                <a className="underline underline-offset-2" href={pagePath}>{labels.clearFilters}</a>
              </div>
            ) : (
              <div className="flex flex-col items-center gap-4 px-4 text-center">
                <h3 className="text-xl font-semibold">{labels.emptyTitle}</h3>
                <p>{labels.emptyDescription}</p>
                {context.canUpload ? (
                  <a className={buttonVariants({ className: 'min-h-11' })} href="#file-upload-heading">{labels.upload}</a>
                ) : null}
              </div>
            )
          ) : (
            <div className="overflow-x-auto rounded-2xl">
              <table className="w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr]:border-b [&_tr]:border-border" aria-label={labels.recent}>
                <thead>
                  <tr>
                    {table.getHeaderGroups()[0]?.headers.map((header) => {
                      const key = header.column.id
                      const label = String(header.column.columnDef.header ?? key)
                      const nonSortable = key === 'detected_mime' || key === 'id'
                      return (
                        <th key={header.id} aria-sort={nonSortable ? undefined : sortState(key)}>
                          {nonSortable ? (
                            <table.FlexRender header={header} />
                          ) : (
                            <a href={sortHref(key)} aria-label={labels.sortBy.replace('{name}', label)}>
                              <table.FlexRender header={header} />
                              {sortState(key) === 'ascending' ? ' ↑' : sortState(key) === 'descending' ? ' ↓' : ''}
                            </a>
                          )}
                        </th>
                      )
                    })}
                    <th>{labels.actions}</th>
                  </tr>
                </thead>
                <tbody>
                  {table.getRowModel().rows.map((row) => {
                    const file = row.original
                    return (
                      <tr key={file.id}>
                        {row.getAllCells().map((cell) => (
                          <td key={cell.id}>
                            <table.FlexRender cell={cell} />
                          </td>
                        ))}
                        <td>
                          <div className="flex flex-wrap gap-2">
                            <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={`${pagePath}/${encodeURIComponent(file.id)}/download`} aria-label={`${labels.download}: ${file.name}`}>
                              {labels.download}
                            </a>
                            <a className={buttonVariants({ variant: 'ghost', className: 'min-h-11 content-center' })} href={`${pagePath}/${encodeURIComponent(file.id)}/versions`}>
                              {labels.versions}
                            </a>
                            {context.canUpload ? (
                              <a className={buttonVariants({ variant: 'ghost', className: 'min-h-11 content-center' })} href={`${pagePath}/${encodeURIComponent(file.id)}/copy`}>
                                {labels.copy}
                              </a>
                            ) : null}
                          </div>
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          )}

          {context.total > 0 ? (
            <nav className="flex flex-wrap items-center gap-3" aria-label={labels.recent}>
              {page > 1 ? (
                <a className={buttonVariants({ variant: 'outline', className: 'min-h-11 content-center' })} href={hrefFor(pagePath, search, { page: page - 1 })}>{labels.previous}</a>
              ) : (
                <span className={buttonVariants({ variant: 'outline', className: 'pointer-events-none min-h-11 opacity-50' })} aria-disabled="true">{labels.previous}</span>
              )}
              <span role="status" className="text-sm">
                {labels.pageOf.replace('{page}', String(page)).replace('{pages}', String(pageCount))}
              </span>
              {page < pageCount ? (
                <a className={buttonVariants({ variant: 'outline', className: 'min-h-11 content-center' })} href={hrefFor(pagePath, search, { page: page + 1 })}>{labels.next}</a>
              ) : (
                <span className={buttonVariants({ variant: 'outline', className: 'pointer-events-none min-h-11 opacity-50' })} aria-disabled="true">{labels.next}</span>
              )}
              <form method="get" action={pagePath} className="ml-auto flex items-end gap-2">
                <div>
                  <label htmlFor="file-limit" className="block text-sm font-medium">{labels.pageSize}</label>
                  <NativeSelect id="file-limit" name="limit" defaultValue={String(limit)} className="mt-1 min-h-11">
                    {[10, 30, 50, 100].map((size) => (
                      <option key={size} value={size}>{size}</option>
                    ))}
                  </NativeSelect>
                </div>
                {search.q ? <input type="hidden" name="q" value={search.q} /> : null}
                {search.mime ? <input type="hidden" name="mime" value={search.mime} /> : null}
                {search.min_size !== undefined ? <input type="hidden" name="min_size" value={search.min_size} /> : null}
                {search.max_size !== undefined ? <input type="hidden" name="max_size" value={search.max_size} /> : null}
                {search.sort ? <input type="hidden" name="sort" value={search.sort} /> : null}
                {search.match ? <input type="hidden" name="match" value={search.match} /> : null}
                <Button type="submit" variant="outline" className="min-h-11">{labels.apply}</Button>
              </form>
            </nav>
          ) : null}
        </section>
      ) : null}
    </div>
  )
}
