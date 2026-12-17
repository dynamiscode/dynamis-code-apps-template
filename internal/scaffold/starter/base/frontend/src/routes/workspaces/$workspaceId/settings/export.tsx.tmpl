import { cardClass } from '../../../../components/ui/card'
import { alertVariants } from '../../../../components/ui/alert'
import { buttonVariants } from '../../../../components/ui/button'
import { useEffect, useRef, useState, type MouseEvent } from 'react'
import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import { loadWorkspaceExportSettings } from '../../../../server/workspace-export'
import { z } from 'zod'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Export', subtitle: 'Data & activity',
    description: 'Download a bounded JSON copy of this workspace, including its members, items, and audit events.',
    slowGuidance: 'Large exports may take a while. Keep this page open until the download starts; if it fails, try again.',
    download: 'Download JSON', downloading: 'Preparing download…',
    downloadFailed: 'The export could not be downloaded. Please try again.',
    exportLimit: 'This workspace exceeds the export limit of 1,000 records or 4 MiB. Contact your administrator for a separate backup.',
    exportDenied: 'You do not have the access needed to export this workspace.',
    exclusions: 'File contents are not included. Back up files separately. Credentials, webhook secrets, and inaccessible data are excluded.',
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
    exportLimit: 'Este espacio de trabajo supera el límite de exportación de 1.000 registros o 4 MiB. Contacta con tu administrador para obtener una copia de seguridad por separado.',
    exportDenied: 'No tienes el acceso necesario para exportar este espacio de trabajo.',
    exclusions: 'El contenido de los archivos no está incluido. Haz una copia de seguridad de los archivos por separado. Se excluyen las credenciales, los secretos de webhooks y los datos inaccesibles.',
    sessionEnded: 'Tu sesión terminó. Inicia sesión de nuevo para descargar la exportación.',
    signedOut: 'Inicia sesión para ver los ajustes de exportación del espacio de trabajo.',
    denied: 'Exportación no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    unavailable: 'Exportación no disponible', unavailableBody: 'La exportación del espacio de trabajo no está disponible.',
    home: 'Inicio',
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/settings/export')({
  validateSearch: z.object({ exportError: z.literal('limit').optional().catch(undefined) }),
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadWorkspaceExportSettings({ data: { workspaceId } })
  },
  component: WorkspaceExportSettingsPage,
})

function WorkspaceExportSettingsPage() {
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const { exportError } = Route.useSearch()
  const [downloadError, setDownloadError] = useState<string | null>(exportError === 'limit' ? labels.exportLimit : null)
  const [downloading, setDownloading] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)

  useEffect(() => { if (downloadError) errorRef.current?.focus() }, [downloadError])

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <a className="underline underline-offset-4" href="/">{labels.home}</a>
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

      <section aria-label={labels.title} className={cardClass}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <p>{labels.slowGuidance}</p>
          <p>{labels.exclusions}</p>
          {downloadError ? (
            <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'mt-4' })}>
              <span>{downloadError}</span>
            </div>
          ) : null}
          <div className="mt-4">
            <a
              href={downloadHref}
              className={buttonVariants({ variant: 'default', className: 'min-h-11' })}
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
