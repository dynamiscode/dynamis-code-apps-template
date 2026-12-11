import { buttonVariants } from '../../../../../components/ui/button'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { z } from 'zod'
import { useQuery, type QueryClient } from '@tanstack/react-query'
import { filesExportOptions } from '../../../../../server/files-export'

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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/files/export')({
  validateSearch: filesExportSearchSchema,
  loaderDeps: ({ search }) => search,
  loader: async ({ params, deps, context }: { params: { workspaceId: string }; deps: { page: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'unavailable' as const }
    // QUERY-17: critical page data, await (no .catch noop); failure propagates to error boundary as before.
    return context.queryClient.query(filesExportOptions({ workspaceId, page: deps.page }))
  },
  component: FilesExportPage,
})

function FilesExportPage() {
  const loaderData = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  // QUERY-08 (this route): same options the loader prefetched; loader data is only pre-hydration fallback. Invalid ids never prefetched, never query them.
  const routeWorkspaceId = Number(workspaceId)
  const { data: queryData } = useQuery({
    ...filesExportOptions({ workspaceId: routeWorkspaceId, page: search.page }),
    enabled: Number.isInteger(routeWorkspaceId) && routeWorkspaceId > 0,
  })
  const data = queryData ?? loaderData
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
