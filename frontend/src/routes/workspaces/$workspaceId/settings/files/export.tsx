import { buttonVariants } from '../../../../../components/ui/button'
import { createFileRoute, Link } from '@tanstack/react-router'
import { RoutePending } from '../../../../../lib/route-boundaries'
import { parseRouteId } from '../../../../../lib/route-id'
import { createLabels, withCommonLabels, useLocale } from '../../../../../lib/locale'
import { z } from 'zod'
import { useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { filesExportOptions, type FilesExportView } from '../../../../../server/files-export'
import { PageHeader } from '../../../../../components/PageHeader'
import { headingPageClass, pageStackClass, textLinkClass } from '../../../../../lib/table-classes'
import { HubTabs, type HubTab } from '../../../../../components/HubTabs'
import { settingsPageHref } from '../../../../../settings/hrefs'
import { defineSettingsScope, defineSettingsPage } from '../../../../../settings/types'

const labels = withCommonLabels(
  { title: 'Export files', help: 'Download each retained file version separately.', empty: 'No files to export.', version: 'Version', previous: 'Previous', next: 'Next', paging: 'File export pages', denied: 'File export is not available with your current permissions.', signedOut: 'Sign in to export files.', invalid: 'This page number is invalid.', unavailable: 'File export is unavailable. Try again later.',first: 'First page', exportNav: 'Export', tabWorkspaceExport: 'Workspace export', tabFilesExport: 'Files export' },
  { title: 'Exportar archivos', help: 'Descarga cada versión conservada por separado.', empty: 'No hay archivos para exportar.', version: 'Versión', previous: 'Anterior', next: 'Siguiente', paging: 'Páginas de exportación de archivos', denied: 'La exportación de archivos no está disponible con tus permisos actuales.', signedOut: 'Inicia sesión para exportar archivos.', invalid: 'El número de página no es válido.', unavailable: 'La exportación de archivos no está disponible. Inténtalo más tarde.',first: 'Primera página', exportNav: 'Exportación', tabWorkspaceExport: 'Exportación del espacio de trabajo', tabFilesExport: 'Exportación de archivos' },
)


// catch+prefault: missing -> '1' (key always present, as manual validator).
// unknown+String() mirrors manual String(search.page) for null/bool/array/object.
const filesExportSearchSchema = z.object({
  page: z.unknown().transform((value) => (value === undefined ? '1' : String(value))).catch('1').prefault('1'),
})


export const settings = defineSettingsPage({ id: 'filesExport', scope: 'files', path: '/workspaces/$workspaceId/settings/files/export', label: { en: 'Export files', es: 'Exportar archivos' }, order: 501, gate: { feature: 'files', anyPermissions: ['exports:create'] } })
export const settingsScope = defineSettingsScope({
  id: 'files',
  path: '/workspaces/$workspaceId/settings/files/export',
  label: { en: 'Files', es: 'Archivos' },
  job: { en: 'Export workspace files.', es: 'Exporta archivos del espacio de trabajo.' },
  order: 50,
  icon: 'files',
  feature: 'files',
})
export const Route = createFileRoute('/workspaces/$workspaceId/settings/files/export')({
  validateSearch: filesExportSearchSchema,
  loaderDeps: ({ search }) => search,
  loader: async ({ params, deps, context }: { params: { workspaceId: string }; deps: { page: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'unavailable' as const }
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
  const locale = useLocale()
  const t = labels[locale]
  const path = settingsPageHref(workspaceId, 'filesExport')
  const tabs: HubTab[] = [
    { to: '/workspaces/$workspaceId/settings/export', label: t.tabWorkspaceExport },
    { to: '/workspaces/$workspaceId/settings/files/export', label: t.tabFilesExport, active: true },
  ]
  if (data.status !== 'ok') {
    return <div><h1 className={headingPageClass}>{t.title}</h1><HubTabs workspaceId={workspaceId} navLabel={t.exportNav} tabs={tabs} /><p role="alert" className="mt-4">{data.status === 'signed-out' ? t.signedOut : t[data.status]}</p>{data.status === 'signed-out' ? <Link className={textLinkClass} to="/">{t.home}</Link> : <Link className={textLinkClass} to="/workspaces/$workspaceId/settings/files/export" params={{ workspaceId }}>{t.first}</Link>}</div>
  }
  const { files, page, total } = data.page
  return <div className={pageStackClass}>
    <PageHeader title={t.title} description={t.help} />
    <HubTabs workspaceId={workspaceId} navLabel={t.exportNav} tabs={tabs} />
    {files.length === 0 ? <p>{t.empty}</p> : path ? <ul className="flex flex-col gap-3">{files.map(file => <li key={file.id}><a className="cursor-pointer underline break-all" href={`${path}/${encodeURIComponent(file.id)}/download`}>{file.originalName} — {t.version} {file.versionNumber}</a></li>)}</ul> : null}
    {(page > 1 || page * 50 < total) && <nav aria-label={t.paging} className="flex flex-wrap gap-3">
      {page > 1 && <Link className={buttonVariants({ variant: 'outline',  })} to="/workspaces/$workspaceId/settings/files/export" params={{ workspaceId }} search={{ page: String(page - 1) }}>{t.previous}</Link>}
      {page * 50 < total && <Link className={buttonVariants({ variant: 'outline',  })} to="/workspaces/$workspaceId/settings/files/export" params={{ workspaceId }} search={{ page: String(page + 1) }}>{t.next}</Link>}
    </nav>}
  </div>
}
