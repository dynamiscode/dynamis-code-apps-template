import { cardClass } from '../../../../components/ui/card'
import { Checkbox } from '../../../../components/ui/checkbox'
import { alertVariants } from '../../../../components/ui/alert'
import { Input as ShadcnInput } from '../../../../components/ui/input'
import { buttonVariants } from '../../../../components/ui/button'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import {
  cancelWorkspaceDeletion,
  deleteWorkspace,
  handleWorkspaceDeletionNative,
  loadWorkspaceDeletion,
  scheduleWorkspaceDeletion,
} from '../../../../server/workspace-deletion'
import type { WorkspaceDeletionControl, WorkspaceDeletionPreview } from '../../../../server/private-ui-types'

type Locale = 'en' | 'es'

// Legacy lifecycle strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Delete workspace', home: 'Home',
    signedOut: 'Sign in to delete this workspace.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    preview: 'Review deletion', manager: 'Manager', children: 'Direct children moving to the new manager',
    noChildren: 'No direct children will be moved.', controls: 'Affected controls and connections',
    controlDetails: 'Details of affected controls', affectedWorkspace: 'Workspace', resource: 'Control',
    value: 'Current value', source: 'Source', effect: 'After deletion',
    deadline: 'Recovery deadline',
    deadlineNote: 'The deadline shown is an estimate until deletion occurs. Recovery lasts 30 days after deletion.',
    promotion: 'Promoted children remain with their new manager if this workspace is restored. Pending invitations are revoked.',
    scheduleNote: 'The requester must still be an owner when the scheduled deletion runs. Otherwise the schedule is canceled.',
    scheduled: 'Scheduled deletion', cancelScheduled: 'Cancel scheduled deletion',
    confirm: 'I understand the consequences shown above.',
    deleteNow: 'Delete now', deleting: 'Deleting…',
    date: 'Deletion date and time (UTC)', schedule: 'Schedule deletion', scheduling: 'Scheduling…',
    cancel: 'Cancel', canceling: 'Canceling…',
    root: 'Unmanaged root workspaces cannot be deleted. Contact an instance administrator for help.',
    changed: 'The consequences changed. Review the current preview before confirming again.',
    invalid: 'Check the confirmation and future deletion date, then try again.',
    failure: 'The request could not be completed. Review the current information and try again.',
    scheduledOk: 'Deletion scheduled.',
    control_limits: 'Limits', control_features: 'Features', control_connections: 'Connections', control_authority: 'Management authority',
    effect_removed: 'Removed', effect_retained: 'Retained', effect_transferred: 'Transferred',
    effect_unavailable: 'Unavailable while deleted',
    effect_fallback: 'An instance default may be needed; its availability is not known here.',
    instanceDefault: 'Instance default connection',
    right_none: 'None', right_exercise: 'Manage', right_exercise_delegate: 'Manage and delegate',
  },
  es: {
    title: 'Eliminar espacio de trabajo', home: 'Inicio',
    signedOut: 'Inicia sesión para eliminar este espacio de trabajo.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    preview: 'Revisar eliminación', manager: 'Gestor', children: 'Espacios secundarios directos que pasarán al nuevo gestor',
    noChildren: 'No se trasladarán espacios secundarios directos.', controls: 'Controles y conexiones afectados',
    controlDetails: 'Detalles de los controles afectados', affectedWorkspace: 'Espacio de trabajo', resource: 'Control',
    value: 'Valor actual', source: 'Origen', effect: 'Después de la eliminación',
    deadline: 'Fecha límite de recuperación',
    deadlineNote: 'La fecha es estimada hasta que se elimine el espacio. La recuperación dura 30 días después de la eliminación.',
    promotion: 'Los espacios secundarios promovidos permanecerán con su nuevo gestor si se restaura este espacio. Se revocarán las invitaciones pendientes.',
    scheduleNote: 'Quien programe la eliminación debe seguir siendo propietario cuando se ejecute. De lo contrario se cancelará.',
    scheduled: 'Eliminación programada', cancelScheduled: 'Cancelar eliminación programada',
    confirm: 'Entiendo las consecuencias indicadas arriba.',
    deleteNow: 'Eliminar ahora', deleting: 'Eliminando…',
    date: 'Fecha y hora de eliminación (UTC)', schedule: 'Programar eliminación', scheduling: 'Programando…',
    cancel: 'Cancelar', canceling: 'Cancelando…',
    root: 'Los espacios raíz no gestionados no se pueden eliminar. Contacta con un administrador de la instancia para obtener ayuda.',
    changed: 'Las consecuencias cambiaron. Revisa la vista actual antes de confirmar de nuevo.',
    invalid: 'Comprueba la confirmación y la fecha futura de eliminación e inténtalo de nuevo.',
    failure: 'No se pudo completar la solicitud. Revisa la información actual e inténtalo de nuevo.',
    scheduledOk: 'Eliminación programada.',
    control_limits: 'Límites', control_features: 'Funciones', control_connections: 'Conexiones', control_authority: 'Autoridad de gestión',
    effect_removed: 'Eliminado', effect_retained: 'Conservado', effect_transferred: 'Transferido',
    effect_unavailable: 'No disponible mientras esté eliminado',
    effect_fallback: 'Puede ser necesaria una conexión predeterminada de la instancia; su disponibilidad no se conoce aquí.',
    instanceDefault: 'Conexión predeterminada de la instancia',
    right_none: 'Ninguna', right_exercise: 'Gestionar', right_exercise_delegate: 'Gestionar y delegar',
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/settings/deletion')({
  head: () => ({ meta: [{ title: 'Delete workspace' }] }),
  server: { handlers: { POST: ({ request, params }) => handleWorkspaceDeletionNative(request, params.workspaceId) } },
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/deletion`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadWorkspaceDeletion({ data: { workspaceId } }).then((result) => {
      if (result.status === 'signed-out') {
        throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
      }
      return result
    })
  },
  component: WorkspaceDeletionPage,
})

function formatTime(locale: Locale, iso: string): string {
  return new Intl.DateTimeFormat(locale === 'es' ? 'es-ES' : 'en-US', {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false, timeZone: 'UTC',
  }).format(new Date(iso)) + ' UTC'
}

function controlResource(labels: Record<string, string>, detail: WorkspaceDeletionControl): string {
  if (detail.kind === 'authority') return labels[`control_${detail.resource}`] ?? detail.resource
  if (detail.kind === 'connections' && detail.resource === 'instance_default') return labels.instanceDefault
  return detail.resource
}

function controlValue(labels: Record<string, string>, detail: WorkspaceDeletionControl): string | null {
  if (detail.value === '') return null
  if (detail.kind === 'authority') return labels[`right_${detail.value.replaceAll(', ', '_')}`] ?? detail.value
  return detail.value
}

function WorkspaceDeletionPage() {
  const data = Route.useLoaderData()
  const params = Route.useParams()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const headingRef = useRef<HTMLHeadingElement>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  const successRef = useRef<HTMLDivElement>(null)
  const confirmRef = useRef<HTMLButtonElement>(null)

  const [confirmChecked, setConfirmChecked] = useState(false)
  const [date, setDate] = useState('')
  const [busy, setBusy] = useState<'delete' | 'schedule' | 'cancel' | null>(null)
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

  const workspaceId = data.status === 'ok' ? data.preview.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''

  function cancelConfirm() {
    setConfirmChecked(false)
    setError(null)
    headingRef.current?.focus()
  }

  async function applyOutcome(
    outcome: Promise<{ status: number; problem: { code?: string } | null }>,
    onSuccess: () => Promise<void> | void,
  ) {
    try {
      const result = await outcome
      if (result.status === 401) {
        const returnTo = `/workspaces/${workspaceId}/settings/deletion`
        window.location.href = `/login?return_to=${encodeURIComponent(returnTo)}`
        return
      }
      if (result.status === 200 || result.status === 204) {
        setError(null)
        await onSuccess()
        return
      }
      const code = result.problem?.code
      setNotice(null)
      if (code === 'workspace-deletion-changed') setError(labels.changed)
      else if (code === 'workspace-deletion-root') setError(labels.root)
      else if (code === 'invalid-deletion' || code === 'confirmation-required') setError(labels.invalid)
      else setError(labels.failure)
      setConfirmChecked(false)
      await router.invalidate()
    } catch {
      setNotice(null)
      setError(labels.failure)
    } finally {
      setBusy(null)
    }
  }

  async function onDelete() {
    if (busy !== null || data.status !== 'ok') return
    setBusy('delete')
    setNotice(null)
    await applyOutcome(
      deleteWorkspace({
        data: { workspaceId, confirm: confirmChecked, consequenceToken: data.preview.consequenceToken, csrf },
      }),
      () => { window.location.href = '/' },
    )
  }

  async function onSchedule() {
    if (busy !== null || data.status !== 'ok') return
    setBusy('schedule')
    setNotice(null)
    const at = date === '' ? '' : new Date(`${date}:00Z`).toISOString()
    await applyOutcome(
      scheduleWorkspaceDeletion({
        data: { workspaceId, confirm: confirmChecked, consequenceToken: data.preview.consequenceToken, at, csrf },
      }),
      async () => {
        setConfirmChecked(false)
        setNotice(labels.scheduledOk)
        await router.invalidate()
      },
    )
  }

  async function onCancelScheduled() {
    if (busy !== null) return
    setBusy('cancel')
    setNotice(null)
    await applyOutcome(cancelWorkspaceDeletion({ data: { workspaceId, csrf } }), async () => {
      await router.invalidate()
    })
  }

  return (
    <div className="flex flex-col gap-6">
      <h1 ref={headingRef} tabIndex={-1} className="text-2xl font-bold outline-none">{labels.title}</h1>

      {error ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{error}</span>
        </div>
      ) : null}
      {notice && !error ? (
        <div ref={successRef} tabIndex={-1} role="status" className={alertVariants({ variant: 'success', className: 'outline-none' })}>
          <span>{notice}</span>
        </div>
      ) : null}

      {data.status === 'blocked' ? (
        <div role="note" className={alertVariants({ variant: 'warning' })}>
          <span>{labels.root}</span>
        </div>
      ) : data.status === 'ok' ? (
        <DeletionPreview
          csrf={csrf}
          page={`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/deletion`}
          locale={locale}
          preview={data.preview}
          labels={labels}
          confirmChecked={confirmChecked}
          onConfirmChange={setConfirmChecked}
          confirmRef={confirmRef}
          date={date}
          onDateChange={setDate}
          busy={busy}
          onDelete={() => void onDelete()}
          onSchedule={() => void onSchedule()}
          onCancelScheduled={() => void onCancelScheduled()}
          onCancel={cancelConfirm}
        />
      ) : null}
    </div>
  )
}

interface DeletionPreviewProps {
  csrf: string
  page: string
  locale: Locale
  preview: WorkspaceDeletionPreview
  labels: Record<string, string>
  confirmChecked: boolean
  onConfirmChange: (checked: boolean) => void
  confirmRef: React.RefObject<HTMLButtonElement | null>
  date: string
  onDateChange: (value: string) => void
  busy: 'delete' | 'schedule' | 'cancel' | null
  onDelete: () => void
  onSchedule: () => void
  onCancelScheduled: () => void
  onCancel: () => void
}

function DeletionPreview(props: DeletionPreviewProps) {
  const { locale, preview, labels } = props
  return (
    <section className={`${cardClass} min-w-0 p-5`} aria-labelledby="deletion-preview">
      <h2 id="deletion-preview" className="text-lg font-semibold">
        {labels.preview}: {preview.workspaceName}
      </h2>
      <p className="mt-2">
        {labels.manager}: {preview.managerName}
      </p>

      <h3 className="mt-4 font-semibold">{labels.children}</h3>
      {preview.directChildren.length === 0 ? (
        <p className="mt-1">{labels.noChildren}</p>
      ) : (
        <ul className="mt-1 list-disc pl-6">
          {preview.directChildren.map((child) => (
            <li key={child.id} className="break-words">{child.name}</li>
          ))}
        </ul>
      )}

      <h3 className="mt-4 font-semibold">{labels.controls}</h3>
      {preview.affectedControls.length > 0 ? (
        <ul className="mt-1 list-disc pl-6">
          {preview.affectedControls.map((control) => (
            <li key={control}>{labels[`control_${control}`] ?? control}</li>
          ))}
        </ul>
      ) : null}

      {preview.controlDetails.length > 0 ? (
        <ul className="mt-4 grid list-none gap-4 p-0" aria-label={labels.controlDetails}>
          {preview.controlDetails.map((detail, index) => {
            const value = controlValue(labels, detail)
            return (
              <li key={`${detail.workspaceName}-${detail.kind}-${detail.resource}-${index}`} className={`${cardClass} min-w-0 bg-muted px-4 py-3`}>
                <h4 className="font-semibold">{labels[`control_${detail.kind}`] ?? detail.kind}</h4>
                <dl className="mt-2 grid gap-2">
                  <div>
                    <dt className="text-sm opacity-70">{labels.affectedWorkspace}</dt>
                    <dd className="break-words">{detail.workspaceName}</dd>
                  </div>
                  <div>
                    <dt className="text-sm opacity-70">{labels.resource}</dt>
                    <dd className="break-words">{controlResource(labels, detail)}</dd>
                  </div>
                  {value !== null ? (
                    <div>
                      <dt className="text-sm opacity-70">{labels.value}</dt>
                      <dd className="break-words">{value}</dd>
                    </div>
                  ) : null}
                  {detail.source !== '' ? (
                    <div>
                      <dt className="text-sm opacity-70">{labels.source}</dt>
                      <dd className="break-words">{detail.source}</dd>
                    </div>
                  ) : null}
                  <div>
                    <dt className="text-sm opacity-70">{labels.effect}</dt>
                    <dd>{labels[`effect_${detail.effect}`] ?? detail.effect}</dd>
                  </div>
                </dl>
              </li>
            )
          })}
        </ul>
      ) : null}

      <p className="mt-4">
        {labels.deadline}:{' '}
        <time dateTime={preview.recoveryDeadline}>{formatTime(locale, preview.recoveryDeadline)}</time>
      </p>
      <p className="mt-1 text-sm opacity-80">{labels.deadlineNote}</p>
      <p className="mt-2">{labels.promotion}</p>
      <p className="mt-2 text-sm opacity-80">{labels.scheduleNote}</p>

      {preview.scheduledAt ? (
        <div className="mt-4 flex flex-col gap-2">
          <p>
            {labels.scheduled}:{' '}
            <time dateTime={preview.scheduledAt}>{formatTime(locale, preview.scheduledAt)}</time>
          </p>
          <form
            method="post"
            action={props.page}
            onSubmit={(event) => {
              event.preventDefault()
              props.onCancelScheduled()
            }}
          >
            <input type="hidden" name="csrf" value={props.csrf} />
            <input type="hidden" name="locale" value={locale} />
            <input type="hidden" name="operation" value="cancel-scheduled" />
            <button
              type="submit"
              className={buttonVariants({ variant: 'outline', className: 'min-h-11 self-start' })}
              disabled={props.busy !== null}
            >
              {props.busy === 'cancel' ? labels.canceling : labels.cancelScheduled}
            </button>
          </form>
        </div>
      ) : null}

      <form
        className="mt-6 flex flex-col gap-4"
        method="post"
        action={props.page}
        onSubmit={(event) => {
          event.preventDefault()
          const submitter = (event.nativeEvent as SubmitEvent).submitter
          if (submitter instanceof HTMLElement && submitter.getAttribute('name') === 'operation' && submitter.getAttribute('value') === 'schedule') props.onSchedule()
          else props.onDelete()
        }}
      >
        <input type="hidden" name="csrf" value={props.csrf} />
        <input type="hidden" name="locale" value={locale} />
        <input type="hidden" name="consequenceToken" value={preview.consequenceToken} />
        <label className="flex min-w-0 items-start gap-2">
          <Checkbox
            ref={props.confirmRef}
            className="mt-0.5"
            name="confirm"
            value="yes"
            required
            checked={props.confirmChecked}
            onChange={(event) => props.onConfirmChange(event.target.checked)}
          />
          <span className="min-w-0 break-words">{labels.confirm}</span>
        </label>
        <div className="flex flex-wrap gap-2">
          <button type="submit" name="operation" value="delete" className={buttonVariants({ variant: 'destructive', className: 'min-h-11' })} disabled={props.busy !== null}>
            {props.busy === 'delete' ? labels.deleting : labels.deleteNow}
          </button>
          <button
            type="button"
            className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
            disabled={props.busy !== null}
            onClick={props.onCancel}
          >
            {labels.cancel}
          </button>
        </div>

        <label htmlFor="deletion-date" className="font-medium">{labels.date}</label>
        <ShadcnInput
          id="deletion-date"
          name="scheduled_at"
          type="datetime-local"
          className="max-w-full"
          value={props.date}
          onChange={(event) => props.onDateChange(event.target.value)}
        />
        <div>
          <button
            type="submit"
            name="operation"
            value="schedule"
            className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
            disabled={props.busy !== null}
          >
            {props.busy === 'schedule' ? labels.scheduling : labels.schedule}
          </button>
        </div>
      </form>
    </section>
  )
}
