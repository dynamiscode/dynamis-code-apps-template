import { buttonVariants } from '../../../../../components/ui/button'
import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import { loadFilesExport } from '../../../../../server/files-export'
import { defineSettingsScope, defineSettingsPage } from '../../../../../settings/types'

const labels = {
  en: { title: 'Export files', help: 'Download each retained file version separately.', empty: 'No files to export.', version: 'Version', previous: 'Previous', next: 'Next', paging: 'File export pages', denied: 'File export is not available with your current permissions.', signedOut: 'Sign in to export files.', invalid: 'This page number is invalid.', unavailable: 'File export is unavailable. Try again later.', home: 'Home', first: 'First page' },
  es: { title: 'Exportar archivos', help: 'Descarga cada versión conservada por separado.', empty: 'No hay archivos para exportar.', version: 'Versión', previous: 'Anterior', next: 'Siguiente', paging: 'Páginas de exportación de archivos', denied: 'La exportación de archivos no está disponible con tus permisos actuales.', signedOut: 'Inicia sesión para exportar archivos.', invalid: 'El número de página no es válido.', unavailable: 'La exportación de archivos no está disponible. Inténtalo más tarde.', home: 'Inicio', first: 'Primera página' },
}
const rootApi = getRouteApi('__root__')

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
  validateSearch: (search: Record<string, unknown>) => ({ page: search.page === undefined ? '1' : String(search.page) }),
  loaderDeps: ({ search }) => search,
  loader: ({ params, deps }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'unavailable' as const })
    return loadFilesExport({ data: { workspaceId, page: deps.page } })
  },
  component: FilesExportPage,
})

function FilesExportPage() {
  const data = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const root = rootApi.useLoaderData()
  const t = labels[root?.shell?.user.locale === 'es' ? 'es' : 'en']
  const path = `/workspaces/${encodeURIComponent(workspaceId)}/settings/files/export`
  if (data.status !== 'ok') {
    return <div><h1 className="text-2xl font-bold">{t.title}</h1><p role="alert" className="mt-4">{data.status === 'signed-out' ? t.signedOut : t[data.status]}</p><a className="underline underline-offset-4" href={data.status === 'signed-out' ? '/' : path}>{data.status === 'signed-out' ? t.home : t.first}</a></div>
  }
  const { files, page, total } = data.page
  return <div className="flex flex-col gap-6">
    <header><h1 className="text-2xl font-bold">{t.title}</h1><p className="mt-2">{t.help}</p></header>
    {files.length === 0 ? <p>{t.empty}</p> : <ul className="flex flex-col gap-3">{files.map(file => <li key={file.id}><a className="underline underline-offset-4 break-all" href={`${path}/${encodeURIComponent(file.id)}/download`}>{file.originalName} — {t.version} {file.versionNumber}</a></li>)}</ul>}
    {(page > 1 || page * 50 < total) && <nav aria-label={t.paging} className="flex flex-wrap gap-3">
      {page > 1 && <a className={buttonVariants({ variant: 'outline' })} href={`${path}?page=${page - 1}`}>{t.previous}</a>}
      {page * 50 < total && <a className={buttonVariants({ variant: 'outline' })} href={`${path}?page=${page + 1}`}>{t.next}</a>}
    </nav>}
  </div>
}
