import { createFileRoute, Link, notFound } from '@tanstack/react-router'
import { buttonVariants } from '../../../../../components/ui/button'
import { withCommonLabels, useLocale, useLabels } from '../../../../../lib/locale'
import { RoutePending, InvalidIdScreen } from '../../../../../lib/route-boundaries'
import { DeniedScreen } from '../../../../../lib/status-screen'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { pageStackClass } from '../../../../../lib/table-classes'
import { fileDetailOptions, type FileDetailLoadResult } from '../../../../../server/file-detail'
import { AskAIButton } from '../../../../../components/AskAIButton'


// File preview strings, kept word for word in both locales.
const LABELS = withCommonLabels({
  backToFiles: 'Back to files',
  download: 'Download',
  versions: 'Version history',
  preview: 'Preview',
  noPreview: 'No preview is available for this file type. Download it to view it.',
  type: 'Type',
  size: 'Size',
  bytes: 'bytes',
  notFound: 'File not found.',
  notFoundBody: 'The requested file was not found.',
}, {
  backToFiles: 'Volver a archivos',
  download: 'Descargar',
  versions: 'Historial de versiones',
  preview: 'Vista previa',
  noPreview: 'No hay vista previa disponible para este tipo de archivo. Descárgalo para verlo.',
  type: 'Tipo',
  size: 'Tamaño',
  bytes: 'bytes',
  notFound: 'Archivo no encontrado.',
  notFoundBody: 'No se encontró el archivo solicitado.',
})


// ROUTER-16 pattern (audit): outlet-local skeleton; the root AppShell
// chrome stays mounted while this route's loader settles.

export const Route = createFileRoute('/workspaces/$workspaceId/files/$fileId/')({
  pendingComponent: RoutePending,
  head: () => ({ meta: [{ title: 'File' }] }),
  loader: async ({ params, context }) => {
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/files/${encodeURIComponent(params.fileId)}`
    // QUERY-17: file detail is critical page data, so await (no .catch
    // noop); a failed load propagates to the error boundary as before.
    const result = await context.queryClient.query(
      fileDetailOptions({ workspaceId: Number(params.workspaceId), fileId: params.fileId }),
    )
    if (result.status === 'signed-out') {
      throwSignedOut({ returnTo })
    }
    if (result.status === 'not-found') throw notFound()
    return result
  },
  component: FileDetailPage,
  notFoundComponent: () => {
    const params = Route.useParams()
    const locale = useLocale()
    const labels = LABELS[locale]
    return (
      <DeniedScreen title={labels.notFound} body={labels.notFoundBody}>
        <p className="mt-4"><Link className="underline underline-offset-2" to="/workspaces/$workspaceId/files" params={{ workspaceId: params.workspaceId }}>{locale === 'es' ? 'Volver a archivos' : 'Back to files'}</Link></p>
      </DeniedScreen>
    )
  },
})

function FileDetailPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceIdNum = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case branches to the loader-provided denied view here
  // instead of querying. Valid ids render via FileDetailContent, whose
  // options the loader already prefetched through queryClient.query
  // (mandatory, awaited).
  if (!Number.isInteger(workspaceIdNum) || workspaceIdNum <= 0 || params.fileId.length === 0) {
    return loaderData.status === 'denied' ? <InvalidIdScreen title={labels.denied} body={labels.deniedBody} /> : null
  }
  return <FileDetailContent params={params} />
}

// Loader return type: signed-out/not-found throw in the loader, so the
// loader-provided fallback is only ever ok|denied here.
type FileDetailLoaderData = Extract<FileDetailLoadResult, { status: 'ok' | 'denied' }>

function FileDetailContent({ params }: { params: { workspaceId: string; fileId: string } }) {
  const loaderData: FileDetailLoaderData = Route.useLoaderData()
  const labels = useLabels(LABELS)

  if (loaderData.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }

  const context = loaderData.context
  const selfPath = `/workspaces/${encodeURIComponent(params.workspaceId)}/files/${encodeURIComponent(params.fileId)}`
  const downloadPath = `${selfPath}/download`
  // Inline serving is opt-in server-side (?preview=1) and restricted to
  // non-scriptable types there; mirror the same allowlist here so only
  // types the server will serve inline get a preview surface.
  const previewKind =
    context.mime.startsWith('image/') && context.mime !== 'image/svg+xml'
      ? 'image'
      : context.mime === 'application/pdf' || context.mime === 'text/plain'
        ? 'embed'
        : null

  return (
    <div className={pageStackClass}>
      <section className="relative overflow-hidden rounded-2xl bg-[oklch(16%_0.006_70)] p-6 text-[oklch(94%_0.006_80)] sm:p-8">
        <div aria-hidden className="absolute -right-20 -top-24 size-80 rounded-full bg-[radial-gradient(closest-side,oklch(76%_0.17_76/0.28),transparent)]" />
        <div className="relative flex flex-col gap-2">
          <p>
            <Link className="text-sm font-medium text-[oklch(76%_0.17_76)] underline underline-offset-2" to="/workspaces/$workspaceId/files" params={{ workspaceId: params.workspaceId }}>{labels.backToFiles}</Link>
          </p>
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="flex min-w-0 flex-col gap-2">
              <h1 tabIndex={-1} autoFocus className="text-[1.75rem] leading-tight font-semibold tracking-tight outline-none wrap-anywhere">{context.name}</h1>
              <p className="max-w-xl text-base opacity-80">{labels.type}: {context.mime} · {labels.size}: {context.size} {labels.bytes}</p>
            </div>
            <div className="flex flex-wrap gap-2">
              <AskAIButton
                reference={{ kind: 'record', type: 'file', id: params.fileId }}
                label={context.name}
              />
              <a className={buttonVariants({ className: 'min-h-11 content-center' })} href={downloadPath}>
                {labels.download}
              </a>
              <a className={buttonVariants({ variant: 'ghost', className: 'min-h-11 content-center' })} href={`${selfPath}/versions`}>
                {labels.versions}
              </a>
            </div>
          </div>
        </div>
      </section>

      <section aria-labelledby="file-preview-heading" className="flex flex-col gap-3 rounded-lg border border-border bg-card p-5 shadow-card">
        <h2 id="file-preview-heading" className="text-base font-semibold">{labels.preview}</h2>
        {previewKind === 'image' ? (
          <img src={`${downloadPath}?preview=1`} alt={context.name} className="max-h-[70vh] w-auto max-w-full" />
        ) : previewKind === 'embed' ? (
          <iframe src={`${downloadPath}?preview=1`} title={`${labels.preview}: ${context.name}`} className="h-[70vh] w-full" />
        ) : (
          <p>{labels.noPreview}</p>
        )}
      </section>
    </div>
  )
}
