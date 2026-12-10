import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import { downloadFile, loadFiles, uploadFile } from '../../../../server/files'
import { acknowledgeFileUpload, cancelFileUpload } from '../../../../server/file-versions'
import { loadWorkspaceListViews, resolveDefaultListView } from '../../../../server/list-views'
import { ListViewSwitcher } from '../../../../components/ListViewSwitcher'
import type { ListViewsContext } from '../../../../server/private-ui-types'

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

type FilesSearch = {
  q?: string
  mime?: string
  min_size?: number
  max_size?: number
  sort?: string
  match?: string
  page?: number
  limit?: number
}

const SORTS = ['original_name', '-original_name', 'size', '-size', 'created_at', '-created_at']

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/files/')({
  head: () => ({ meta: [{ title: 'Files' }] }),
  validateSearch: (search: Record<string, unknown>): FilesSearch => {
    const text = (value: unknown) => (typeof value === 'string' && value !== '' ? value : undefined)
    const num = (value: unknown) => {
      const parsed = Number(value)
      return value !== undefined && value !== '' && Number.isInteger(parsed) && parsed >= 0 ? parsed : undefined
    }
    const pageRaw = Number(search.page)
    const limitRaw = Number(search.limit)
    return {
      q: text(search.q),
      mime: text(search.mime),
      min_size: num(search.min_size),
      max_size: num(search.max_size),
      sort: SORTS.includes(String(search.sort)) ? String(search.sort) : undefined,
      match: search.match === 'all' || search.match === 'any' ? String(search.match) : undefined,
      page: Number.isInteger(pageRaw) && pageRaw > 0 ? pageRaw : undefined,
      limit: Number.isInteger(limitRaw) && limitRaw >= 1 && limitRaw <= 100 ? limitRaw : undefined,
    }
  },
  loaderDeps: ({ search }: { search: FilesSearch }) => search,
  loader: async ({ params, deps, location }: { params: { workspaceId: string }; deps: FilesSearch; location: { searchStr: string } }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/files`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { page: { status: 'denied' as const }, saved: null }
    const page = await loadFiles({ data: { workspaceId, ...deps } })
    if (page.status === 'signed-out') {
      throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
    }
    const saved = page.status === 'ok' && page.context.canRead
      ? await loadWorkspaceListViews({ data: { workspaceId, list: 'files' } })
      : null
    const resolved = resolveDefaultListView(saved, location.searchStr)
    if (resolved.redirectQuery) throw redirect({ href: `${returnTo}?${resolved.redirectQuery}` })
    return { page, saved: resolved.result }
  },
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

function FilesPage() {
  const search: FilesSearch = Route.useSearch()
  const { page: data, saved } = Route.useLoaderData()
  const params = Route.useParams()
  const router = useRouter()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  const errorRef = useRef<HTMLDivElement>(null)
  const successRef = useRef<HTMLDivElement>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [downloading, setDownloading] = useState<string | null>(null)
  const [columnPrefs, setColumnPrefs] = useState<Pick<ListViewsContext, 'visible' | 'order'> | null>(
    saved?.status === 'ok' ? saved.views : null,
  )

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (notice) successRef.current?.focus() }, [notice])

  if (data.status === 'denied' || data.status === 'not-found') {
    const notFound = data.status === 'not-found'
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{notFound ? labels.notFound : labels.denied}</h1>
        <p className="mt-2">{notFound ? labels.notFoundBody : labels.deniedBody}</p>
      </main>
    )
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
  const dateFormat = new Intl.DateTimeFormat(locale === 'es' ? 'es' : 'en-US', { dateStyle: 'medium' })
  const formatDate = (value: string) => {
    const parsed = new Date(value)
    return Number.isNaN(parsed.getTime()) ? value : dateFormat.format(parsed)
  }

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
        await router.invalidate()
        return
      }
      setError(uploadError(outcome.problem?.code))
      await router.invalidate()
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
      await router.invalidate()
    } catch {
      setError(labels.unknown)
    } finally {
      setBusy(false)
    }
  }

  async function download(fileId: string, fallbackName: string) {
    if (downloading) return
    setDownloading(fileId)
    setError(null)
    try {
      const response = await downloadFile({ data: { workspaceId, fileId } })
      if (response.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(pagePath)}`
        return
      }
      if (!response.ok) {
        setError(labels.unknown)
        return
      }
      const disposition = response.headers.get('content-disposition') ?? ''
      const match = /filename="?([^"]+)"?/.exec(disposition)
      const blob = await response.blob()
      const url = URL.createObjectURL(blob)
      const anchor = document.createElement('a')
      anchor.href = url
      anchor.download = match?.[1] ?? fallbackName
      document.body.appendChild(anchor)
      anchor.click()
      anchor.remove()
      URL.revokeObjectURL(url)
    } catch {
      setError(labels.unknown)
    } finally {
      setDownloading(null)
    }
  }

  const columns = [
    { key: 'original_name', label: labels.name },
    { key: 'id', label: 'ID' },
    { key: 'detected_mime', label: labels.type },
    { key: 'size', label: labels.size },
    { key: 'created_at', label: labels.createdAt },
  ]
  const visibleColumns = columns
    .filter((column) => columnPrefs?.visible?.[column.key] ?? true)
    .sort((a, b) => {
      const order = columnPrefs?.order ?? []
      const ai = order.indexOf(a.key)
      const bi = order.indexOf(b.key)
      return (ai < 0 ? order.length : ai) - (bi < 0 ? order.length : bi)
    })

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
            window.location.href = `${pagePath}?${query || 'all=1'}`
          }}
        />
      ) : null}

      {error ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className="alert alert-error outline-none">
          <span>{error}</span>
        </div>
      ) : null}
      {notice ? (
        <div ref={successRef} tabIndex={-1} role="status" className="alert alert-success outline-none">
          <span>{notice}</span>
        </div>
      ) : null}

      {context.canUpload ? (
        <section aria-labelledby="file-upload-heading" className="card flex flex-col gap-4 p-4">
          <h2 id="file-upload-heading" className="text-xl font-bold">{labels.upload}</h2>

          {recovery && recoveryText ? (
            <div className="flex flex-col gap-3" aria-labelledby="file-recovery-heading">
              <h3 id="file-recovery-heading" className="font-bold">{labels.recoveryHeading}</h3>
              <p>{recoveryText}</p>
              {recovery.state === 'pending' ? (
                <div className="flex flex-wrap gap-3">
                  <button type="button" className="btn min-h-11" disabled={busy} onClick={() => void router.invalidate()}>
                    {labels.checkUpload}
                  </button>
                  <button type="button" className="btn min-h-11" disabled={busy} onClick={() => void act('cancel')}>
                    {labels.cancelUpload}
                  </button>
                </div>
              ) : (
                <button type="button" className="btn min-h-11 self-start" disabled={busy} onClick={() => void act('acknowledge')}>
                  {labels.done}
                </button>
              )}
            </div>
          ) : null}

          <form onSubmit={(event) => void submit(event)} className="flex flex-col gap-3">
            <label htmlFor="file-upload" className="font-bold">{labels.choose}</label>
            <input id="file-upload" name="file" type="file" required className="file-input file-input-bordered w-full max-w-lg" disabled={busy} />
            {busy ? (
              <>
                <progress className="progress progress-primary w-full max-w-lg" aria-label={labels.progress} />
                <p role="status" aria-live="polite">{labels.uploading}</p>
              </>
            ) : null}
            <button type="submit" className="btn btn-primary min-h-11 self-start" disabled={busy} aria-busy={busy}>
              {busy ? labels.uploading : labels.upload}
            </button>
          </form>
        </section>
      ) : null}

      {context.canRead ? (
        <section aria-labelledby="files-list-heading" className="flex flex-col gap-4">
          <h2 id="files-list-heading" className="text-xl font-bold">{labels.recent}</h2>

          <form method="get" action={pagePath} className="flex flex-col gap-3" aria-label={labels.filterLegend}>
            <div>
              <label htmlFor="file-q" className="block font-medium">{labels.search}</label>
              <input
                id="file-q"
                name="q"
                type="search"
                defaultValue={context.search}
                className="input input-bordered mt-1 min-h-11 w-full sm:w-auto"
              />
            </div>
            <div className="flex flex-wrap items-end gap-3">
              <div>
                <label htmlFor="file-mime" className="block font-medium">{labels.type}</label>
                <input id="file-mime" name="mime" type="text" defaultValue={context.mime} className="input input-bordered mt-1 min-h-11 w-full sm:w-auto" />
              </div>
              <div>
                <label htmlFor="file-min-size" className="block font-medium">{labels.minSize}</label>
                <input id="file-min-size" name="min_size" type="number" min={0} defaultValue={context.minSize ?? ''} className="input input-bordered mt-1 min-h-11 w-full sm:w-40" />
              </div>
              <div>
                <label htmlFor="file-max-size" className="block font-medium">{labels.maxSize}</label>
                <input id="file-max-size" name="max_size" type="number" min={0} defaultValue={context.maxSize ?? ''} className="input input-bordered mt-1 min-h-11 w-full sm:w-40" />
              </div>
              <div>
                <label htmlFor="file-match" className="block font-medium">{labels.filterLegend}</label>
                <select id="file-match" name="match" defaultValue={context.match} className="select select-bordered mt-1 min-h-11 w-full sm:w-auto">
                  <option value="all">{labels.matchAll}</option>
                  <option value="any">{labels.matchAny}</option>
                </select>
              </div>
              <button type="submit" className="btn btn-outline min-h-11 w-full sm:w-auto">{labels.apply}</button>
            </div>
            {hasFilters ? (
              <p>
                <a className="link" href={pagePath}>{labels.clearFilters}</a>
              </p>
            ) : null}
          </form>

          {context.files.length === 0 ? (
            context.total > 0 ? (
              <p role="status" className="text-sm opacity-80">
                {labels.rowsPastEnd.replace('{total}', String(context.total))}{' '}
                <a className="link" href={hrefFor(pagePath, search, { page: 1 })}>{labels.firstPage}</a>
              </p>
            ) : hasFilters ? (
              <div role="status" className="text-sm opacity-80">
                <p>{labels.none}</p>
                <a className="link" href={pagePath}>{labels.clearFilters}</a>
              </div>
            ) : (
              <div className="flex flex-col items-center gap-4 px-4 text-center">
                <h3 className="text-xl font-semibold">{labels.emptyTitle}</h3>
                <p>{labels.emptyDescription}</p>
                {context.canUpload ? (
                  <a className="btn btn-primary min-h-11" href="#file-upload-heading">{labels.upload}</a>
                ) : null}
              </div>
            )
          ) : (
            <div className="overflow-x-auto rounded-box">
              <table className="table w-full" aria-label={labels.recent}>
                <thead>
                  <tr>
                    {visibleColumns.map((column) => (
                      <th key={column.key} aria-sort={column.key === 'detected_mime' || column.key === 'id' ? undefined : sortState(column.key)}>
                        {column.key === 'detected_mime' || column.key === 'id' ? (
                          column.label
                        ) : (
                          <a href={sortHref(column.key)} aria-label={labels.sortBy.replace('{name}', column.label)}>
                            {column.label}
                            {sortState(column.key) === 'ascending' ? ' ↑' : sortState(column.key) === 'descending' ? ' ↓' : ''}
                          </a>
                        )}
                      </th>
                    ))}
                    <th>{labels.actions}</th>
                  </tr>
                </thead>
                <tbody>
                  {context.files.map((file) => (
                    <tr key={file.id}>
                      {visibleColumns.map((column) => (
                        <td key={column.key}>
                          {column.key === 'original_name' ? file.name
                            : column.key === 'id' ? file.id
                            : column.key === 'detected_mime' ? file.mime
                              : column.key === 'size' ? `${file.size} ${labels.bytes}`
                                : formatDate(file.createdAt)}
                        </td>
                      ))}
                      <td>
                        <div className="flex flex-wrap gap-2">
                          <button
                            type="button"
                            className="btn btn-outline min-h-11"
                            disabled={downloading !== null}
                            aria-label={`${labels.download}: ${file.name}`}
                            onClick={() => void download(file.id, file.name)}
                          >
                            {labels.download}
                          </button>
                          <a className="btn btn-ghost min-h-11 content-center" href={`${pagePath}/${encodeURIComponent(file.id)}/versions`}>
                            {labels.versions}
                          </a>
                          {context.canUpload ? (
                            <a className="btn btn-ghost min-h-11 content-center" href={`${pagePath}/${encodeURIComponent(file.id)}/copy`}>
                              {labels.copy}
                            </a>
                          ) : null}
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {context.total > 0 ? (
            <nav className="flex flex-wrap items-center gap-3" aria-label={labels.recent}>
              {page > 1 ? (
                <a className="btn btn-outline min-h-11 content-center" href={hrefFor(pagePath, search, { page: page - 1 })}>{labels.previous}</a>
              ) : (
                <span className="btn btn-outline min-h-11 btn-disabled" aria-disabled="true">{labels.previous}</span>
              )}
              <span role="status" className="text-sm">
                {labels.pageOf.replace('{page}', String(page)).replace('{pages}', String(pageCount))}
              </span>
              {page < pageCount ? (
                <a className="btn btn-outline min-h-11 content-center" href={hrefFor(pagePath, search, { page: page + 1 })}>{labels.next}</a>
              ) : (
                <span className="btn btn-outline min-h-11 btn-disabled" aria-disabled="true">{labels.next}</span>
              )}
              <form method="get" action={pagePath} className="ml-auto flex items-end gap-2">
                <div>
                  <label htmlFor="file-limit" className="block text-sm font-medium">{labels.pageSize}</label>
                  <select id="file-limit" name="limit" defaultValue={String(limit)} className="select select-bordered mt-1 min-h-11">
                    {[10, 30, 50, 100].map((size) => (
                      <option key={size} value={size}>{size}</option>
                    ))}
                  </select>
                </div>
                {search.q ? <input type="hidden" name="q" value={search.q} /> : null}
                {search.mime ? <input type="hidden" name="mime" value={search.mime} /> : null}
                {search.min_size !== undefined ? <input type="hidden" name="min_size" value={search.min_size} /> : null}
                {search.max_size !== undefined ? <input type="hidden" name="max_size" value={search.max_size} /> : null}
                {search.sort ? <input type="hidden" name="sort" value={search.sort} /> : null}
                {search.match ? <input type="hidden" name="match" value={search.match} /> : null}
                <button type="submit" className="btn btn-outline min-h-11">{labels.apply}</button>
              </form>
            </nav>
          ) : null}
        </section>
      ) : null}
    </div>
  )
}
