import { Alert } from '../../../../components/ui/alert'
import { buttonVariants } from '../../../../components/ui/button'
import { useEffect, useRef, useState, type MouseEvent } from 'react'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { useQuery, type QueryClient } from '@tanstack/react-query'
import { workspaceExportSettingsOptions } from '../../../../server/workspace-export'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Export', subtitle: 'Data & activity',
    description: 'Download a bounded JSON copy of this workspace, including its members, items, and audit events.',
    slowGuidance: 'Large exports may take a while. Keep this page open until the download starts; if it fails, try again.',
    download: 'Download JSON', downloading: 'Preparing download…',
    downloadFailed: 'The export could not be downloaded. Please try again.',
    sessionEnded: 'Your session has ended. Sign in again to download the export.',
    signedOut: 'Sign in to view workspace export settings.',
    denied: 'Export not available', deniedBody: 'This workspace is not available with your current permissions.',
    unavailable: 'Export unavailable', unavailableBody: 'Workspace export is not available.',
    home: 'Home',
  },
  es: {
    title: 'Exportar', subtitle: 'Datos y actividad',
    description: 'Descarga una copia JSON limitada de este espacio de trabajo, incluidos sus miembros, elementos y eventos de auditoría.',
    slowGuidance: 'Las exportaciones grandes pueden tardar. Mantén esta página abierta hasta que comience la descarga; si falla, inténtalo de nuevo.',
    download: 'Descargar JSON', downloading: 'Preparando la descarga…',
    downloadFailed: 'No se pudo descargar la exportación. Inténtalo de nuevo.',
    sessionEnded: 'Tu sesión terminó. Inicia sesión de nuevo para descargar la exportación.',
    signedOut: 'Inicia sesión para ver los ajustes de exportación del espacio de trabajo.',
    denied: 'Exportación no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    unavailable: 'Exportación no disponible', unavailableBody: 'La exportación del espacio de trabajo no está disponible.',
    home: 'Inicio',
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/settings/export')({
  loader: async ({ params, context }: { params: { workspaceId: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-17: critical page data, await (no .catch noop); failure propagates to error boundary as before.
    return context.queryClient.query(workspaceExportSettingsOptions({ workspaceId }))
  },
  component: WorkspaceExportSettingsPage,
})

function WorkspaceExportSettingsPage() {
  const loaderData = Route.useLoaderData()
  const { workspaceId: workspaceIdParam } = Route.useParams()
  // QUERY-08 (this route): same options the loader prefetched; loader data is only pre-hydration fallback. Invalid ids never prefetched, never query them; loader-provided denied renders as before.
  const routeWorkspaceId = Number(workspaceIdParam)
  const { data: queryData } = useQuery({
    ...workspaceExportSettingsOptions({ workspaceId: routeWorkspaceId }),
    enabled: Number.isInteger(routeWorkspaceId) && routeWorkspaceId > 0,
  })
  const data = queryData ?? loaderData
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const [downloadError, setDownloadError] = useState<string | null>(null)
  const [downloading, setDownloading] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)

  useEffect(() => { if (downloadError) errorRef.current?.focus() }, [downloadError])

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="cursor-pointer underline" to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }
  if (data.status === 'unavailable') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.unavailable}</h1>
        <p className="mt-2">{labels.unavailableBody}</p>
      </main>
    )
  }

  const workspace = data.export
  const downloadHref = `/workspaces/${workspace.workspaceId}/settings/export/download`

  async function onDownload(event: MouseEvent<HTMLAnchorElement>) {
    event.preventDefault()
    setDownloadError(null)
    setDownloading(true)
    try {
      const response = await fetch(downloadHref, { credentials: 'same-origin' })
      if (!response.ok) {
        setDownloadError(response.status === 401 ? labels.sessionEnded : labels.downloadFailed)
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
      setDownloading(false)
    }
  }

  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-bold">{`${workspace.workspaceName} ${labels.title}`}</h1>
        <p className="mt-1 text-sm opacity-80">{labels.subtitle}</p>
      </header>

      <p>{labels.description}</p>

      <section aria-label={labels.title} className="flex flex-col rounded-2xl bg-background shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <p>{labels.slowGuidance}</p>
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
