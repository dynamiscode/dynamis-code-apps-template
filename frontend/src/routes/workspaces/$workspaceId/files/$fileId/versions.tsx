import { Alert } from '../../../../../components/ui/alert'
import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { createFileRoute, getRouteApi, Link, notFound, redirect } from '@tanstack/react-router'
import { Button, buttonVariants } from '../../../../../components/ui/button'
import { handleFileNativePost } from '../../../../../server/file-native'
import { Input } from '../../../../../components/ui/input'
import { useSuspenseQuery, useQueryClient } from '@tanstack/react-query'
import {
  acknowledgeFileUpload,
  cancelFileUpload,
  fileVersionsOptions,
  uploadFileVersion,
  type FileVersionsLoadResult,
} from '../../../../../server/file-versions'

type Locale = 'en' | 'es'

// Legacy file-versions strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Version history',
    help: 'Each retained version counts toward storage limits. Older versions remain available to download.',
    version: 'Version',
    bytes: 'bytes',
    download: 'Download',
    addVersion: 'Add a version',
    choose: 'File',
    upload: 'Upload file',
    uploading: 'Uploading file…',
    success: 'Upload complete.',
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
    notFound: 'File not found.',
    notFoundBody: 'The requested file was not found.',
  },
  es: {
    title: 'Historial de versiones',
    help: 'Cada versión retenida cuenta para los límites de almacenamiento. Las versiones anteriores siguen disponibles para descargar.',
    version: 'Versión',
    bytes: 'bytes',
    download: 'Descargar',
    addVersion: 'Añadir una versión',
    choose: 'Archivo',
    upload: 'Cargar archivo',
    uploading: 'Subiendo archivo…',
    success: 'Carga completada.',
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
    notFound: 'Archivo no encontrado.',
    notFoundBody: 'No se encontró el archivo solicitado.',
  },
}

const rootApi = getRouteApi('__root__')

// ROUTER-16 pattern (audit): outlet-local skeleton; the root AppShell
// chrome stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/workspaces/$workspaceId/files/$fileId/versions')({
  pendingComponent: RoutePending,
  server: { handlers: { POST: ({ request, params }) => handleFileNativePost(request, params.workspaceId, params.fileId, 'versions') } },
  head: () => ({ meta: [{ title: 'File versions' }] }),
  loader: async ({ params, context }) => {
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/files/${encodeURIComponent(params.fileId)}/versions`
    // QUERY-17: file versions are critical page data, so await (no .catch
    // noop); a failed load propagates to the error boundary as before.
    const result = await context.queryClient.query(
      fileVersionsOptions({ workspaceId: Number(params.workspaceId), fileId: params.fileId }),
    )
    if (result.status === 'signed-out') {
      throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
    }
    if (result.status === 'not-found') throw notFound()
    return result
  },
  component: FileVersionsPage,
  notFoundComponent: FileVersionsNotFound,
})

function FileVersionsNotFound() {
  const params = Route.useParams()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  return (
    <main role="alert">
      <h1 className="text-2xl font-bold">{labels.notFound}</h1>
      <p className="mt-2">{labels.notFoundBody}</p>
      <p className="mt-4"><Link className="underline underline-offset-2" to="/workspaces/$workspaceId/files" params={{ workspaceId: params.workspaceId }}>{locale === 'es' ? 'Volver a archivos' : 'Back to files'}</Link></p>
    </main>
  )
}

function FileVersionsPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceIdNum = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case branches to the loader-provided denied view here
  // instead of querying. Valid ids render via FileVersionsContent,
  // whose options the loader already prefetched through
  // queryClient.query (mandatory, awaited).
  if (!Number.isInteger(workspaceIdNum) || workspaceIdNum <= 0 || params.fileId.length === 0) {
    return <FileVersionsStatusView data={loaderData} />
  }
  return <FileVersionsContent workspaceIdNum={workspaceIdNum} loaderData={loaderData} />
}

function FileVersionsStatusView({ data }: { data: FileVersionsLoadResult }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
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

// Loader return type: signed-out/not-found throw in the loader, so the
// loader-provided fallback is only ever ok|denied here.
type FileVersionsLoaderData = Extract<FileVersionsLoadResult, { status: 'ok' | 'denied' }>

function FileVersionsContent({ workspaceIdNum, loaderData }: { workspaceIdNum: number; loaderData: FileVersionsLoaderData }) {
  const params = Route.useParams()
  // QUERY-10: useSuspenseQuery over the same options the loader
  // prefetched via queryClient.query (mandatory, awaited). Hydration-safe
  // by construction: on SSR the loader await fills the dehydrated entry
  // before hydration, and on client navigation the loader awaits the
  // same key before this component commits — so the suspense read
  // resolves synchronously in both paths and never suspends cold (no
  // mismatch). Suspend-on-keychange can only occur if the cache entry
  // is absent at commit (e.g. evicted), which the route
  // pendingComponent above covers inside the shell. Params stay the
  // source of truth above.
  const { data: queryData } = useSuspenseQuery(
    fileVersionsOptions({ workspaceId: workspaceIdNum, fileId: params.fileId }),
  )
  // Loader already throws on signed-out/not-found (ROUTER-14 unchanged);
  // a client refetch that returns either keeps the loader page instead
  // of widening past it, as before.
  const data = queryData.status !== 'signed-out' && queryData.status !== 'not-found' ? queryData : loaderData
  const queryClient = useQueryClient()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  const errorRef = useRef<HTMLDivElement>(null)
  const successRef = useRef<HTMLDivElement>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (notice) successRef.current?.focus() }, [notice])

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const workspaceId = data.context.workspaceId
  const csrf = data.csrf ?? ''
  const selfPath = `/workspaces/${encodeURIComponent(params.workspaceId)}/files/${encodeURIComponent(params.fileId)}/versions`
  const recovery = data.context.recovery ?? null
  const recoveryText = recovery
    ? recovery.state === 'pending'
      ? labels.recovered
      : recovery.state === 'completed'
        ? labels.completeConfirm
        : recovery.cleanupPending
          ? labels.cleanup
          : labels.stopped
    : null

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
      const operationId = data.status === 'ok' ? (data.context.operationId ?? '') : ''
      const formData = new FormData()
      formData.set('workspaceId', String(workspaceId))
      formData.set('fileId', params.fileId)
      formData.set('csrf', csrf)
      if (operationId) formData.set('operationId', operationId)
      formData.set('file', file)
      const outcome = await uploadFileVersion({ data: formData })
      if (outcome.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(selfPath)}`
        return
      }
      if (outcome.status === 200 && outcome.result) {
        setNotice(labels.success)
        form.reset()
        await queryClient.invalidateQueries({ queryKey: ['file-versions', { workspaceId: workspaceIdNum, fileId: params.fileId }] })
        return
      }
      setError(uploadError(outcome.problem?.code))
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
        window.location.href = `/login?return_to=${encodeURIComponent(selfPath)}`
        return
      }
      if (outcome.status !== 200) {
        setError(uploadError(outcome.problem?.code))
        return
      }
      await queryClient.invalidateQueries({ queryKey: ['file-versions', { workspaceId: workspaceIdNum, fileId: params.fileId }] })
    } catch {
      setError(labels.unknown)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <h1 tabIndex={-1} autoFocus className="text-2xl font-bold outline-none">{labels.title}</h1>

      {error ? (
        <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="outline-none">
          <span>{error}</span>
        </Alert>
      ) : null}
      {notice ? (
        <Alert ref={successRef} tabIndex={-1} role="status" variant="success" className="outline-none">
          <span>{notice}</span>
        </Alert>
      ) : null}

      <p>{data.context.name}</p>
      <p>{labels.help}</p>

      {data.context.versions.length > 0 ? (
        <ul className="flex flex-col gap-2">
          {data.context.versions.map((version) => (
            <li key={version.id} className="flex flex-wrap items-center gap-3">
              <a
                href={`${selfPath}/${encodeURIComponent(version.id)}/download`}
                className={buttonVariants({ variant: 'ghost', className: 'underline underline-offset-2 min-h-11 content-center px-0 font-normal' })}
              >
                {labels.version} {version.versionNumber}
              </a>
              <span aria-label={labels.download}>{version.size} {labels.bytes}</span>
            </li>
          ))}
        </ul>
      ) : null}

      {data.context.canUpload ? (
        <section aria-labelledby="file-upload-heading" className="flex flex-col gap-4">
          <h2 id="file-upload-heading" className="text-xl font-bold">{labels.addVersion}</h2>

          {recovery && recoveryText ? (
            <div className="flex flex-col gap-3" aria-labelledby="file-recovery-heading">
              <h3 id="file-recovery-heading" className="font-bold">{labels.recoveryHeading}</h3>
              <p>{recoveryText}</p>
              {recovery.state === 'pending' ? (
                <div className="flex flex-wrap gap-3">
                  <a href={selfPath} className={buttonVariants({ variant: 'secondary', className: 'min-h-11' })}>{labels.checkUpload}</a>
                  <form method="post" action={selfPath} onSubmit={(event) => { event.preventDefault(); void act('cancel') }}>
                    <input type="hidden" name="csrf" value={csrf} />
                    <input type="hidden" name="action" value="cancel" />
                    <input type="hidden" name="recoveryId" value={recovery.fileId} />
                    <Button type="submit" variant="secondary" className="min-h-11" disabled={busy}>{labels.cancelUpload}</Button>
                  </form>
                </div>
              ) : (
                <form method="post" action={selfPath} onSubmit={(event) => { event.preventDefault(); void act('acknowledge') }}>
                  <input type="hidden" name="csrf" value={csrf} />
                  <input type="hidden" name="action" value="acknowledge" />
                  <input type="hidden" name="recoveryId" value={recovery.fileId} />
                  <Button type="submit" variant="secondary" className="min-h-11 self-start" disabled={busy}>{labels.done}</Button>
                </form>
              )}
            </div>
          ) : null}

          <form method="post" action={selfPath} encType="multipart/form-data" onSubmit={(event) => void submit(event)} className="flex flex-col gap-3">
            <input type="hidden" name="csrf" value={csrf} />
            {data.context.operationId ? <input type="hidden" name="operationId" value={data.context.operationId} /> : null}
            <label htmlFor="file-upload" className="font-bold">{labels.choose}</label>
            <Input id="file-upload" name="file" type="file" required className="h-auto min-h-11 w-full max-w-lg file:mr-3 file:rounded-md file:border-0 file:bg-muted file:px-3 file:py-1 file:font-medium" disabled={busy} />
            <Button type="submit" className="min-h-11 self-start" disabled={busy} aria-busy={busy}>
              {busy ? labels.uploading : labels.upload}
            </Button>
          </form>
        </section>
      ) : null}
    </div>
  )
}
