import { buttonVariants } from '../../../../../components/ui/button'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { z } from 'zod'
import { useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { filesExportOptions, type FilesExportView } from '../../../../../server/files-export'

const labels = {
  en: { title: 'Export files', help: 'Download each retained file version separately.', empty: 'No files to export.', version: 'Version', previous: 'Previous', next: 'Next', paging: 'File export pages', denied: 'File export is not available with your current permissions.', signedOut: 'Sign in to export files.', invalid: 'This page number is invalid.', unavailable: 'File export is unavailable. Try again later.', home: 'Home', first: 'First page' },
  es: { title: 'Exportar archivos', help: 'Descarga cada versión conservada por separado.', empty: 'No hay archivos para exportar.', version: 'Versión', previous: 'Anterior', next: 'Siguiente', paging: 'Páginas de exportación de archivos', denied: 'La exportación de archivos no está disponible con tus permisos actuales.', signedOut: 'Inicia sesión para exportar archivos.', invalid: 'El número de página no es válido.', unavailable: 'La exportación de archivos no está disponible. Inténtalo más tarde.', home: 'Inicio', first: 'Primera página' },
}
const rootApi = getRouteApi('__root__')

// catch+prefault: missing -> '1' (key always present, as manual validator).
// unknown+String() mirrors manual String(search.page) for null/bool/array/object.
const filesExportSearchSchema = z.object({
  page: z.unknown().transform((value) => (value === undefined ? '1' : String(value))).catch('1').prefault('1'),
})

// ROUTER-16 pattern (audit/currencies): outlet-local skeleton; the root
// AppShell chrome stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/workspaces/$workspaceId/settings/files/export')({
  validateSearch: filesExportSearchSchema,
  loaderDeps: ({ search }) => search,
  loader: async ({ params, deps, context }: { params: { workspaceId: string }; deps: { page: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'unavailable' as const }
    // QUERY-17: critical page data, await (no .catch noop); failure propagates to error boundary as before.
    // Page identity (deps.page from validateSearch) is part of the query
    // key, so each page is its own cache entry.
    return context.queryClient.query(filesExportOptions({ workspaceId, page: deps.page }))
  },
  pendingComponent: RoutePending,
  component: FilesExportPage,
})

function FilesExportPage() {
  const loaderData = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const routeWorkspaceId = Number(workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided unavailable view here instead of querying. Valid ids
  // render via FilesExportContent, whose options (workspaceId + page
  // identity in the key) the loader already prefetched, so the suspense
  // read resolves synchronously on SSR and client navigation alike.
  // signed-out/denied/invalid/unavailable arrive as resolved values, not
  // throws, so they keep their existing fallback render in the view.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <FilesExportResultView data={loaderData} workspaceId={workspaceId} />
  }
  return <FilesExportContent routeWorkspaceId={routeWorkspaceId} page={search.page} workspaceId={workspaceId} />
}

function FilesExportContent({ routeWorkspaceId, page, workspaceId }: { routeWorkspaceId: number; page: string; workspaceId: string }) {
  const { data } = useSuspenseQuery(filesExportOptions({ workspaceId: routeWorkspaceId, page }))
  return <FilesExportResultView data={data} workspaceId={workspaceId} />
}

function FilesExportResultView({ data, workspaceId }: { data: FilesExportView; workspaceId: string }) {
  const root = rootApi.useLoaderData()
  const t = labels[root?.shell?.user.locale === 'es' ? 'es' : 'en']
  const path = `/workspaces/${encodeURIComponent(workspaceId)}/settings/files/export`
  if (data.status !== 'ok') {
    return <div><h1 className="text-2xl font-bold">{t.title}</h1><p role="alert" className="mt-4">{data.status === 'signed-out' ? t.signedOut : t[data.status]}</p>{data.status === 'signed-out' ? <Link className="cursor-pointer underline" to="/">{t.home}</Link> : <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/files/export" params={{ workspaceId }}>{t.first}</Link>}</div>
  }
  const { files, page, total } = data.page
  return <div className="flex flex-col gap-6">
    <header><h1 className="text-2xl font-bold">{t.title}</h1><p className="mt-2">{t.help}</p></header>
    {files.length === 0 ? <p>{t.empty}</p> : <ul className="flex flex-col gap-3">{files.map(file => <li key={file.id}><a className="cursor-pointer underline break-all" href={`${path}/${encodeURIComponent(file.id)}/download`}>{file.originalName} — {t.version} {file.versionNumber}</a></li>)}</ul>}
    {(page > 1 || page * 50 < total) && <nav aria-label={t.paging} className="flex flex-wrap gap-3">
      {page > 1 && <Link className={buttonVariants({ variant: 'outline',  })} to="/workspaces/$workspaceId/settings/files/export" params={{ workspaceId }} search={{ page: String(page - 1) }}>{t.previous}</Link>}
      {page * 50 < total && <Link className={buttonVariants({ variant: 'outline',  })} to="/workspaces/$workspaceId/settings/files/export" params={{ workspaceId }} search={{ page: String(page + 1) }}>{t.next}</Link>}
    </nav>}
  </div>
}
