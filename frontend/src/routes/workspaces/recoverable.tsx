import { Alert } from '../../components/ui/alert'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, Link, redirect, useRouter } from '@tanstack/react-router'
import { useSuspenseQuery, useQueryClient } from '@tanstack/react-query'
import { recoverableWorkspacesOptions, restoreRecoverableWorkspace } from '../../server/recoverable-workspaces'
import type { RecoverableWorkspace } from '../../server/private-ui-types'
import { Button, buttonVariants } from '../../components/ui/button'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    eyebrow: 'Workspaces', title: 'Recover deleted workspaces',
    note: 'Restoration keeps promoted children with their new manager. It may put this workspace over a limit; existing data remains, but later growth can be blocked.',
    back: 'Back to workspaces', empty: 'No deleted workspaces are available for recovery.',
    manager: 'Manager', deadline: 'Recovery deadline',
    restore: 'Restore workspace', restoring: 'Restoring…',
    confirmTitle: 'Restore this workspace?', confirmBody: 'The workspace will become available again for its members.',
    confirm: 'Yes, restore', cancel: 'Cancel',
    restored: 'Workspace restored.', openWorkspace: 'Open workspace',
    unavailable: 'This workspace cannot currently be restored.',
    restoreUnavailable: 'The workspace cannot currently be restored. Review the current information and try again.',
    restoreFailed: 'The request could not be completed. Review the current information and try again.',
    reason_cleanup_started: 'Permanent cleanup has started. This workspace can no longer be restored.',
    reason_expired: 'The recovery period has ended.',
    reason_manager_removed: 'The original manager was permanently removed. This workspace cannot be restored elsewhere.',
    reason_manager_unavailable: 'The original manager is temporarily unavailable. Try again when it is available.',
  },
  es: {
    eyebrow: 'Espacios de trabajo', title: 'Recuperar espacios de trabajo eliminados',
    note: 'Los espacios secundarios promovidos permanecerán con su nuevo gestor si se restaura este espacio. La restauración puede superar un límite; los datos existentes se conservan, pero el crecimiento posterior puede bloquearse.',
    back: 'Volver a los espacios de trabajo', empty: 'No hay espacios eliminados disponibles para recuperar.',
    manager: 'Gestor', deadline: 'Fecha límite de recuperación',
    restore: 'Restaurar espacio de trabajo', restoring: 'Restaurando…',
    confirmTitle: '¿Restaurar este espacio?', confirmBody: 'El espacio volverá a estar disponible para sus miembros.',
    confirm: 'Sí, restaurar', cancel: 'Cancelar',
    restored: 'Espacio de trabajo restaurado.', openWorkspace: 'Abrir espacio de trabajo',
    unavailable: 'Este espacio no se puede restaurar actualmente.',
    restoreUnavailable: 'El espacio no se puede restaurar actualmente. Revisa la información actual e inténtalo de nuevo.',
    restoreFailed: 'No se pudo completar la solicitud. Revisa la información actual e inténtalo de nuevo.',
    reason_cleanup_started: 'Comenzó la limpieza permanente. Ya no se puede restaurar este espacio.',
    reason_expired: 'El plazo de recuperación terminó.',
    reason_manager_removed: 'El gestor original se eliminó permanentemente. Este espacio no se puede restaurar en otro lugar.',
    reason_manager_unavailable: 'El gestor original no está disponible temporalmente. Inténtalo de nuevo cuando esté disponible.',
  },
}

const LOGIN_RETURN = '/login?return_to=%2Fworkspaces%2Frecoverable'
const MFA_RETURN = '/mfa?return_to=%2Fworkspaces%2Frecoverable'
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

export const Route = createFileRoute('/workspaces/recoverable')({
  pendingComponent: RoutePending,
  head: () => ({ meta: [{ title: 'Recover deleted workspaces' }] }),
  // QUERY-17: critical page data, awaited via queryClient.query; a failed
  // load propagates to the error boundary as before.
  loader: async ({ context }) => {
    const result = await context.queryClient.query(recoverableWorkspacesOptions())
    if (result.status === 'signed-out') throw redirect({ href: LOGIN_RETURN })
    if (result.status === 'mfa-required') throw redirect({ href: MFA_RETURN })
    return result
  },
  component: RecoverablePage,
})

function formatDeadline(locale: Locale, iso: string): string {
  return new Intl.DateTimeFormat(locale === 'es' ? 'es-ES' : 'en-US', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'UTC' }).format(new Date(iso))
}

function RecoverablePage() {
  const loaderData = Route.useLoaderData()
  // QUERY-10: useSuspenseQuery over the same options the loader
  // prefetched via queryClient.query (mandatory, awaited). Hydration-safe
  // by construction: on SSR the loader await fills the dehydrated entry
  // before hydration, and on client navigation the loader awaits the
  // same key before this component commits — so the suspense read
  // resolves synchronously in both paths and never suspends cold (no
  // mismatch). Suspend can only occur if the cache entry is absent at
  // commit (e.g. evicted), which the route pendingComponent above
  // covers inside the shell. signed-out/mfa-required never reach this
  // component (the loader redirects first), so a non-ok refetch keeps
  // the loader-provided ok data, as before.
  const { data: queryData } = useSuspenseQuery(recoverableWorkspacesOptions())
  const data = queryData.status === 'ok' ? queryData : loaderData
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const queryClient = useQueryClient()
  const csrf = data.csrf ?? ''

  const [confirmingID, setConfirmingID] = useState<number | null>(null)
  const [restoringID, setRestoringID] = useState<number | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [restored, setRestored] = useState<{ id: number; name: string } | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  const successRef = useRef<HTMLDivElement>(null)
  const confirmRef = useRef<HTMLParagraphElement>(null)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (restored) successRef.current?.focus() }, [restored])
  useEffect(() => { if (confirmingID !== null) confirmRef.current?.focus() }, [confirmingID])

  function cancelConfirm(workspaceId: number) {
    setConfirmingID(null)
    document.getElementById(`restore-trigger-${workspaceId}`)?.focus()
  }

  async function onRestore(workspace: RecoverableWorkspace) {
    if (restoringID !== null) return
    setError(null)
    setRestored(null)
    setRestoringID(workspace.workspaceId)
    try {
      const result = await restoreRecoverableWorkspace({ data: { workspaceId: workspace.workspaceId, confirm: true, csrf } })
      if (result.status === 401) { window.location.href = LOGIN_RETURN; return }
      if (result.result) {
        setConfirmingID(null)
        setRestored({ id: workspace.workspaceId, name: workspace.workspaceName })
        await queryClient.invalidateQueries({ queryKey: ['recoverable-workspaces'] })
        await router.invalidate()
        return
      }
      setError(result.problem?.code === 'workspace-recovery-unavailable' ? labels.restoreUnavailable : labels.restoreFailed)
      setConfirmingID(null)
      await queryClient.invalidateQueries({ queryKey: ['recoverable-workspaces'] })
    } catch {
      setError(labels.restoreFailed)
      setConfirmingID(null)
    } finally {
      setRestoringID(null)
    }
  }

  const { workspaces } = data.context

  return (
    <div className="flex flex-col gap-8">
      <header>
        <p className="text-sm font-semibold tracking-wide uppercase opacity-70">{labels.eyebrow}</p>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1">{labels.note}</p>
        <Link className={buttonVariants({ variant: 'outline', className: 'mt-4 min-h-11' })} to="/">{labels.back}</Link>
      </header>

      {error ? (
        <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="outline-none">
          <span>{error}</span>
        </Alert>
      ) : null}
      {restored && !error ? (
        <Alert ref={successRef} tabIndex={-1} role="status" variant="success" className="outline-none">
          <span>{labels.restored} </span>
          <Link className="underline underline-offset-2 font-semibold" to="/workspaces/$workspaceId" params={{ workspaceId: String(restored.id) }}>{labels.openWorkspace}: {restored.name}</Link>
        </Alert>
      ) : null}

      {workspaces.length === 0 ? (
        <p>{labels.empty}</p>
      ) : (
        <ul className="flex flex-col gap-4">
          {workspaces.map((workspace) => {
            const unavailable = workspace.unavailableReason !== ''
            const reasonLabel = unavailable
              ? (labels[`reason_${workspace.unavailableReason}`] ?? labels.unavailable)
              : null
            const isConfirming = confirmingID === workspace.workspaceId
            return (
              <li key={workspace.workspaceId} className="flex min-w-0 flex-col rounded-2xl bg-background p-5 shadow-sm" aria-label={workspace.workspaceName}>
                <h2 className="text-lg font-semibold">{workspace.workspaceName}</h2>
                <dl className="my-4 grid gap-3 [grid-template-columns:repeat(auto-fit,minmax(min(100%,13rem),1fr))]">
                  <div>
                    <dt className="text-sm opacity-70">{labels.manager}</dt>
                    <dd>{workspace.managerName}</dd>
                  </div>
                  <div>
                    <dt className="text-sm opacity-70">{labels.deadline}</dt>
                    <dd><time dateTime={workspace.recoveryDeadline}>{formatDeadline(locale, workspace.recoveryDeadline)}</time></dd>
                  </div>
                </dl>
                {unavailable ? (
                  <p role="note">{reasonLabel}</p>
                ) : isConfirming ? (
                  <div className="flex flex-col gap-3">
                    <p ref={confirmRef} tabIndex={-1} className="font-semibold outline-none">{labels.confirmTitle} {labels.confirmBody}</p>
                    <div className="flex flex-wrap gap-2">
                      <Button
                        type="button"
                        className="min-h-11"
                        disabled={restoringID !== null}
                        aria-label={`${labels.confirm}: ${workspace.workspaceName}`}
                        onClick={() => void onRestore(workspace)}
                      >
                        {restoringID === workspace.workspaceId ? labels.restoring : labels.confirm}
                      </Button>
                      <Button
                        type="button"
                        variant="outline" className="min-h-11"
                        disabled={restoringID !== null}
                        onClick={() => cancelConfirm(workspace.workspaceId)}
                        onKeyDown={(event) => { if (event.key === 'Escape') cancelConfirm(workspace.workspaceId) }}
                      >
                        {labels.cancel}
                      </Button>
                    </div>
                  </div>
                ) : (
                  <Button
                    type="button"
                    id={`restore-trigger-${workspace.workspaceId}`}
                    className="secondary min-h-11 self-start"
                    aria-haspopup="dialog"
                    aria-expanded="false"
                    aria-label={`${labels.restore}: ${workspace.workspaceName}`}
                    onClick={() => { setError(null); setConfirmingID(workspace.workspaceId) }}
                  >
                    {labels.restore}
                  </Button>
                )}
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
