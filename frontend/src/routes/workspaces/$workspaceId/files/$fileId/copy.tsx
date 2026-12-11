import { Alert } from '../../../../../components/ui/alert'
import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { createFileRoute, getRouteApi, Link, notFound, redirect } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { copyFile, fileCopyOptions, type FileCopyLoadResult } from '../../../../../server/file-copy'
import { handleFileNativePost } from '../../../../../server/file-native'
import { Button, buttonVariants } from '../../../../../components/ui/button'

type Locale = 'en' | 'es'

// Legacy file-copy strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Copy file',
    help: 'A separate copy counts toward retained file storage limits.',
    cancel: 'Cancel',
    copy: 'Copy file',
    check: 'Check copy',
    pending: 'The copy outcome is not yet known. Check again using this operation; it will not create another copy.',
    unknown: 'The copy outcome is unknown. Check this operation before starting another copy.',
    success: 'File copied successfully.',
    result: 'Copied file',
    ret: 'Return to files',
    limit: 'The file storage limit was reached. Contact the workspace owner or manager. Cleanup may delay releasing space.',
    failed: 'The copy did not complete. Temporary data may remain charged until cleanup finishes.',
    conflict: 'This operation belongs to a different copy request. Start a new copy.',
    newCopy: 'Start a new copy',
    failure: 'The copy could not be completed. Try again.',
    denied: 'Workspace not available',
    deniedBody: 'This workspace is not available with your current permissions.',
    notFound: 'File not found.',
    notFoundBody: 'The requested file was not found.',
  },
  es: {
    title: 'Copiar archivo',
    help: 'Una copia independiente cuenta para los límites de almacenamiento de archivos retenidos.',
    cancel: 'Cancelar',
    copy: 'Copiar archivo',
    check: 'Comprobar copia',
    pending: 'Aún no se conoce el resultado de la copia. Comprueba de nuevo esta operación; no creará otra copia.',
    unknown: 'Se desconoce el resultado de la copia. Comprueba esta operación antes de iniciar otra copia.',
    success: 'Archivo copiado correctamente.',
    result: 'Archivo copiado',
    ret: 'Volver a archivos',
    limit: 'Se alcanzó el límite de almacenamiento de archivos. Consulta al propietario o gestor del espacio. La limpieza puede retrasar la liberación de espacio.',
    failed: 'La copia no se completó. Los datos temporales pueden seguir contando hasta que termine la limpieza.',
    conflict: 'Esta operación pertenece a una solicitud de copia distinta. Inicia una copia nueva.',
    newCopy: 'Iniciar una copia nueva',
    failure: 'La copia no se pudo completar. Inténtalo de nuevo.',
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

export const Route = createFileRoute('/workspaces/$workspaceId/files/$fileId/copy')({
  pendingComponent: RoutePending,
  server: { handlers: { POST: ({ request, params }) => handleFileNativePost(request, params.workspaceId, params.fileId, 'copy') } },
  head: () => ({ meta: [{ title: 'Copy file' }] }),
  loader: async ({ params, context }) => {
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/files/${encodeURIComponent(params.fileId)}/copy`
    // QUERY-17: file copy context is critical page data, so await (no
    // .catch noop); a failed load propagates to the error boundary as before.
    const result = await context.queryClient.query(
      fileCopyOptions({ workspaceId: Number(params.workspaceId), fileId: params.fileId }),
    )
    if (result.status === 'signed-out') {
      throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
    }
    if (result.status === 'not-found') throw notFound()
    return result
  },
  component: FileCopyPage,
  notFoundComponent: FileCopyNotFound,
})

function FileCopyNotFound() {
  const params = Route.useParams()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  return (
    <main role="alert">
      <h1 className="text-2xl font-bold">{labels.notFound}</h1>
      <p className="mt-2">{labels.notFoundBody}</p>
      <p className="mt-4"><Link className="underline underline-offset-2" to="/workspaces/$workspaceId/files" params={{ workspaceId: params.workspaceId }}>{labels.ret}</Link></p>
    </main>
  )
}

type Phase = 'idle' | 'pending' | 'ready' | 'terminal'

function FileCopyPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceIdNum = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case branches to the loader-provided denied view here
  // instead of querying. Valid ids render via FileCopyContent, whose
  // options the loader already prefetched through queryClient.query
  // (mandatory, awaited).
  if (!Number.isInteger(workspaceIdNum) || workspaceIdNum <= 0 || params.fileId.length === 0) {
    return <FileCopyStatusView data={loaderData} />
  }
  return <FileCopyContent workspaceIdNum={workspaceIdNum} loaderData={loaderData} />
}

function FileCopyStatusView({ data }: { data: FileCopyLoadResult }) {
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

function FileCopyContent({ workspaceIdNum, loaderData }: { workspaceIdNum: number; loaderData: FileCopyLoadResult }) {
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
    fileCopyOptions({ workspaceId: workspaceIdNum, fileId: params.fileId }),
  )
  // Loader already throws on signed-out/not-found (ROUTER-14 unchanged);
  // a client refetch that returns either keeps the loader page instead
  // of widening past it, as before.
  const data = queryData.status !== 'signed-out' && queryData.status !== 'not-found' ? queryData : loaderData
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  const errorRef = useRef<HTMLDivElement>(null)
  const successRef = useRef<HTMLDivElement>(null)
  const [phase, setPhase] = useState<Phase>('idle')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [copiedName, setCopiedName] = useState('')

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (phase === 'ready') successRef.current?.focus() }, [phase])

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const workspaceId = data.status === 'ok' ? data.context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const selfPath = `/workspaces/${encodeURIComponent(params.workspaceId)}/files/${encodeURIComponent(params.fileId)}/copy`
  const filesPath = `/workspaces/${encodeURIComponent(params.workspaceId)}/files`

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (busy || data.status !== 'ok') return
    setBusy(true)
    setError(null)
    try {
      const outcome = await copyFile({
        data: { workspaceId, fileId: params.fileId, operationId: data.context.operationId, csrf },
      })
      if (outcome.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(selfPath)}`
        return
      }
      if (outcome.status === 200 && outcome.result) {
        if (outcome.result.status === 'ready') {
          setCopiedName(outcome.result.name)
          setPhase('ready')
        } else {
          setPhase('pending')
        }
        return
      }
      const code = outcome.problem?.code
      if (code === 'copy-unknown') {
        setPhase('pending')
        setError(labels.unknown)
      } else if (code === 'workspace-limit') {
        setPhase('terminal')
        setError(labels.limit)
      } else if (code === 'copy-failed') {
        setPhase('terminal')
        setError(labels.failed)
      } else if (code === 'operation-conflict') {
        setPhase('terminal')
        setError(labels.conflict)
      } else if (code === 'invalid-operation' || code === 'file-not-found') {
        setPhase('terminal')
        setError(labels.failure)
      } else {
        setPhase('idle')
        setError(labels.failure)
      }
    } catch {
      setPhase('pending')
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

      {phase === 'ready' ? (
        <>
          <Alert ref={successRef} tabIndex={-1} role="status" variant="success" className="outline-none">
            <span>{labels.success}</span>
          </Alert>
          <p>{labels.result}: {copiedName}</p>
          <p>
            <a className={buttonVariants({ variant: 'secondary' })} href={filesPath}>{labels.ret}</a>
          </p>
        </>
      ) : (
        <>
          <p>{data.status === 'ok' ? data.context.name : ''}</p>
          <p>{labels.help}</p>
          {phase === 'pending' ? <p role="status">{labels.pending}</p> : null}
          <p>
            <a className={buttonVariants({ variant: 'secondary' })} href={filesPath}>{labels.cancel}</a>
          </p>
          {phase !== 'terminal' ? (
            <form method="post" action={selfPath} onSubmit={(event) => void submit(event)}>
              <input type="hidden" name="csrf" value={csrf} />
              <input type="hidden" name="operationId" value={data.status === 'ok' ? data.context.operationId : ''} />
              <Button type="submit" disabled={busy} aria-busy={busy}>
                {phase === 'pending' ? labels.check : labels.copy}
              </Button>
            </form>
          ) : (
            <p>
              <a href={selfPath}>{labels.newCopy}</a>
            </p>
          )}
        </>
      )}
    </div>
  )
}
