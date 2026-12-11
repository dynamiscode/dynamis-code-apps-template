import { alertVariants } from '../../../../../components/ui/alert'
import { buttonVariants } from '../../../../../components/ui/button'
import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect } from '@tanstack/react-router'
import { copyFile, loadFileCopy } from '../../../../../server/file-copy'
import { handleFileNativePost } from '../../../../../server/file-native'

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

export const Route = createFileRoute('/workspaces/$workspaceId/files/$fileId/copy')({
  server: { handlers: { POST: ({ request, params }) => handleFileNativePost(request, params.workspaceId, params.fileId, 'copy') } },
  head: () => ({ meta: [{ title: 'Copy file' }] }),
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/files/${encodeURIComponent(params.fileId)}/copy`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadFileCopy({ data: { workspaceId, fileId: params.fileId } }).then((result) => {
      if (result.status === 'signed-out') {
        throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
      }
      return result
    })
  },
  component: FileCopyPage,
})

type Phase = 'idle' | 'pending' | 'ready' | 'terminal'

function FileCopyPage() {
  const data = Route.useLoaderData()
  const params = Route.useParams()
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
  if (data.status === 'not-found') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.notFound}</h1>
        <p className="mt-2">{labels.notFoundBody}</p>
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
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{error}</span>
        </div>
      ) : null}

      {phase === 'ready' ? (
        <>
          <div ref={successRef} tabIndex={-1} role="status" className={alertVariants({ variant: 'success', className: 'outline-none' })}>
            <span>{labels.success}</span>
          </div>
          <p>{labels.result}: {copiedName}</p>
          <p>
            <a className={buttonVariants({ variant: 'outline' })} href={filesPath}>{labels.ret}</a>
          </p>
        </>
      ) : (
        <>
          <p>{data.status === 'ok' ? data.context.name : ''}</p>
          <p>{labels.help}</p>
          {phase === 'pending' ? <p role="status">{labels.pending}</p> : null}
          <p>
            <a className={buttonVariants({ variant: 'outline' })} href={filesPath}>{labels.cancel}</a>
          </p>
          {phase !== 'terminal' ? (
            <form method="post" action={selfPath} onSubmit={(event) => void submit(event)}>
              <input type="hidden" name="csrf" value={csrf} />
              <input type="hidden" name="operationId" value={data.status === 'ok' ? data.context.operationId : ''} />
              <button className={buttonVariants({ variant: 'default' })} type="submit" disabled={busy} aria-busy={busy}>
                {phase === 'pending' ? labels.check : labels.copy}
              </button>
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
