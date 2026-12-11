import { Alert } from '../../../../components/ui/alert'
import { buttonVariants } from '../../../../components/ui/button'
import { useEffect, useRef, useState, type MouseEvent } from 'react'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { workspaceExportSettingsOptions, type WorkspaceExportSettingsView } from '../../../../server/workspace-export'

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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/export')({
  loader: async ({ params, context }: { params: { workspaceId: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-17: critical page data, await (no .catch noop); failure propagates to error boundary as before.
    return context.queryClient.query(workspaceExportSettingsOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  component: WorkspaceExportSettingsPage,
})

function WorkspaceExportSettingsPage() {
  const loaderData = Route.useLoaderData()
  const { workspaceId: workspaceIdParam } = Route.useParams()
  const routeWorkspaceId = Number(workspaceIdParam)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via WorkspaceExportSettingsContent, whose options the loader
  // already prefetched through queryClient.query (awaited, mandatory
  // above), so the suspense read resolves synchronously on SSR and on
  // client navigation alike. signed-out/denied/unavailable arrive as
  // resolved values, not throws, so their branches below render
  // unchanged; only a failed load throws, to the same boundary.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <WorkspaceExportSettingsStatusView data={loaderData} />
  }
  return <WorkspaceExportSettingsContent routeWorkspaceId={routeWorkspaceId} />
}

function WorkspaceExportSettingsStatusView({ data }: { data: WorkspaceExportSettingsView }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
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
  return null
}

function WorkspaceExportSettingsContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  const { data } = useSuspenseQuery(workspaceExportSettingsOptions({ workspaceId: routeWorkspaceId }))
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
