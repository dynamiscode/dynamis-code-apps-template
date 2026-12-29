import { defineSettingsPage } from '../../../../settings/types'
import { Alert } from '../../../../components/ui/alert'
import { buttonVariants } from '../../../../components/ui/button'
import { useEffect, useRef, useState, type MouseEvent } from 'react'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { RoutePending, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { parseRouteId } from '../../../../lib/route-id'
import { createLabels, withCommonLabels, useLabels } from '../../../../lib/locale'
import { useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { workspaceExportSettingsOptions, type WorkspaceExportSettingsView } from '../../../../server/workspace-export'
import { PageHeader } from '../../../../components/PageHeader'
import { panelVariants } from '../../../../components/ui/panel'
import { headingPageClass, pageStackClass, textLinkClass } from '../../../../lib/table-classes'
import { HubTabs, type HubTab } from '../../../../components/HubTabs'
import { settingsPageById } from '../../../../settings-manifest.gen'
import { factsFromWorkspace, isGateVisible } from '../../../../settings/facts'
import { z } from 'zod'

const rootApi = getRouteApi('__root__')


const LABELS = withCommonLabels({
    title: 'Export',
    description: 'Download a bounded JSON copy of this workspace, including its members, items, and audit events.',
    slowGuidance: 'Large exports may take a while. Keep this page open until the download starts; if it fails, try again.',
    download: 'Download JSON', downloading: 'Preparing download…',
    downloadFailed: 'The export could not be downloaded. Please try again.',
    exportLimit: 'This workspace exceeds the export limit of 1,000 records or 4 MiB. Contact your administrator for a separate backup.',
    exportDenied: 'You do not have the access needed to export this workspace.',
    exclusions: 'File contents are not included. Back up files separately. Credentials, webhook secrets, and inaccessible data are excluded.',
    sessionEnded: 'Your session has ended. Sign in again to download the export.',
    signedOut: 'Sign in to view workspace export settings.',
    denied: 'Export not available',    unavailable: 'Export unavailable', unavailableBody: 'Workspace export is not available.',
    exportNav: 'Export', tabWorkspaceExport: 'Workspace export', tabFilesExport: 'Files export',
}, {
    title: 'Exportar',
    description: 'Descarga una copia JSON limitada de este espacio de trabajo, incluidos sus miembros, elementos y eventos de auditoría.',
    slowGuidance: 'Las exportaciones grandes pueden tardar. Mantén esta página abierta hasta que comience la descarga; si falla, inténtalo de nuevo.',
    download: 'Descargar JSON', downloading: 'Preparando la descarga…',
    downloadFailed: 'No se pudo descargar la exportación. Inténtalo de nuevo.',
    exportLimit: 'Este espacio de trabajo supera el límite de exportación de 1.000 registros o 4 MiB. Contacta con tu administrador para obtener una copia de seguridad por separado.',
    exportDenied: 'No tienes el acceso necesario para exportar este espacio de trabajo.',
    exclusions: 'El contenido de los archivos no está incluido. Haz una copia de seguridad de los archivos por separado. Se excluyen las credenciales, los secretos de webhooks y los datos inaccesibles.',
    sessionEnded: 'Tu sesión terminó. Inicia sesión de nuevo para descargar la exportación.',
    signedOut: 'Inicia sesión para ver los ajustes de exportación del espacio de trabajo.',
    denied: 'Exportación no disponible',    unavailable: 'Exportación no disponible', unavailableBody: 'La exportación del espacio de trabajo no está disponible.',
    exportNav: 'Exportación', tabWorkspaceExport: 'Exportación del espacio de trabajo', tabFilesExport: 'Exportación de archivos',
  })





export const settings = defineSettingsPage({ id: 'export', scope: 'data', path: '/workspaces/$workspaceId/settings/export', label: { en: 'Workspace export', es: 'Exportación del espacio' }, order: 1001, icon: 'export', gate: { anyPermissions: ['exports:create'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/export')({
  validateSearch: z.object({ exportError: z.literal('limit').optional().catch(undefined) }),
  loader: async ({ params, context }: { params: { workspaceId: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: critical page data, await (no .catch noop); failure propagates to error boundary as before.
    return context.queryClient.query(workspaceExportSettingsOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  component: WorkspaceExportSettingsPage,
})

function WorkspaceExportSettingsPage() {
  const { workspaceId: workspaceIdParam } = Route.useParams()
  const routeWorkspaceId = Number(workspaceIdParam)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids
  // render via WorkspaceExportSettingsContent, whose options the loader
  // already prefetched through queryClient.query (awaited, mandatory
  // above), so the suspense read resolves synchronously on SSR and on
  // client navigation alike. signed-out/denied/unavailable arrive as
  // resolved values, not throws, so their branches below render
  // unchanged; only a failed load throws, to the same boundary.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <WorkspaceExportSettingsContent routeWorkspaceId={routeWorkspaceId} />
}

function WorkspaceExportSettingsContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  const { data } = useSuspenseQuery(workspaceExportSettingsOptions({ workspaceId: routeWorkspaceId }))
  const labels = useLabels(LABELS)
  const { exportError } = Route.useSearch()
  const current = rootApi.useLoaderData()?.shell?.currentWorkspace
  const facts = current ? factsFromWorkspace(current) : null
  const workspaceId = String(routeWorkspaceId)
  const filesExportPage = settingsPageById.filesExport
  const tabs: HubTab[] = [
    { to: '/workspaces/$workspaceId/settings/export', label: labels.tabWorkspaceExport, active: true },
    ...(filesExportPage && facts && isGateVisible(filesExportPage.gate, facts)
      ? [{ to: filesExportPage.path, label: labels.tabFilesExport }]
      : []),
  ]
  const [downloadError, setDownloadError] = useState<string | null>(exportError === 'limit' ? labels.exportLimit : null)
  const [downloading, setDownloading] = useState(false)
  const downloadInFlight = useRef(false)
  const errorRef = useRef<HTMLDivElement>(null)

  useEffect(() => { if (downloadError) errorRef.current?.focus() }, [downloadError])

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className={textLinkClass} to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  if (data.status === 'unavailable') {
    return (
      <main role="alert">
        <h1 className={headingPageClass}>{labels.unavailable}</h1>
        <p className="mt-2">{labels.unavailableBody}</p>
      </main>
    )
  }

  const workspace = data.export
  const downloadHref = `/workspaces/${workspace.workspaceId}/settings/export/download`

  async function onDownload(event: MouseEvent<HTMLAnchorElement>) {
    event.preventDefault()
    if (downloadInFlight.current) return
    downloadInFlight.current = true
    setDownloadError(null)
    setDownloading(true)
    try {
      const response = await fetch(downloadHref, { credentials: 'same-origin' })
      if (!response.ok) {
        setDownloadError(response.status === 401 ? labels.sessionEnded : response.status === 403 ? labels.exportDenied : response.status === 409 ? labels.exportLimit : labels.downloadFailed)
        return
      }
      const blob = await response.blob()
      const url = URL.createObjectURL(blob)
      const anchor = document.createElement('a')
      anchor.href = url
      anchor.download = 'workspace-export.json'
      document.body.appendChild(anchor)
      anchor.click()
      anchor.remove()
      URL.revokeObjectURL(url)
    } catch {
      setDownloadError(labels.downloadFailed)
    } finally {
      downloadInFlight.current = false
      setDownloading(false)
    }
  }

  return (
    <div className={pageStackClass}>
      <PageHeader title={`${workspace.workspaceName} ${labels.title}`} />

      <HubTabs workspaceId={workspaceId} navLabel={labels.exportNav} tabs={tabs} />

      <p>{labels.description}</p>

      <section aria-label={labels.title} className={panelVariants({ className: 'p-0' })}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <p>{labels.slowGuidance}</p>
          <p>{labels.exclusions}</p>
          {downloadError ? (
            <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="mt-4">
              <span>{downloadError}</span>
            </Alert>
          ) : null}
          <div className="mt-4">
            <a
              href={downloadHref}
              className={buttonVariants({ className: 'min-h-11' })}
              data-webmcp-tool="workspace-export-v1"
              aria-disabled={downloading || undefined}
              onClick={onDownload}
            >
              {downloading ? labels.downloading : labels.download}
            </a>
          </div>
        </div>
      </section>
    </div>
  )
}
