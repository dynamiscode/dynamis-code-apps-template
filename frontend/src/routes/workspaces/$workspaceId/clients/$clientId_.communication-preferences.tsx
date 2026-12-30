import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, notFound, useNavigate, useRouter } from '@tanstack/react-router'
import { z } from 'zod'
import { buttonVariants } from '../../../../components/ui/button'
import { Dialog } from '../../../../components/ui/dialog'
import { ReviewActions, ReviewDetails } from '../../../../components/TaskReview'
import type { RecordCommunicationPreferenceRequest } from '../../../../server/communication-preferences'
import { loadCommunicationPreferences, recordCommunicationPreference } from '../../../../server/communication-preferences'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { useLocale } from '../../../../lib/locale'

const searchSchema = z.object({
  purpose: z.enum(['operational', 'promotional']).optional(),
  decision: z.enum(['granted', 'withdrawn']).optional(),
  view: z.enum(['history', 'dispatches']).optional(),
  page: z.coerce.number().int().min(1).max(1000000).catch(1),
  dispatchPage: z.coerce.number().int().min(1).max(1000000).catch(1),
  list: z.string().optional().catch(undefined),
})

export const Route = createFileRoute('/workspaces/$workspaceId/clients/$clientId_/communication-preferences')({
  validateSearch: searchSchema,
  loaderDeps: ({ search }) => ({ page: search.page, dispatchPage: search.dispatchPage }),
  loader: async ({ params, deps }) => {
    const workspaceId = Number(params.workspaceId)
    const result = await loadCommunicationPreferences({ data: { workspaceId, clientId: params.clientId, page: deps.page, dispatchPage: deps.dispatchPage } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/clients/${encodeURIComponent(params.clientId)}` })
    if (result.status !== 'ok') throw notFound()
    return result
  },
  component: CommunicationPreferencesPage,
})

function CommunicationPreferencesPage() {
  const { preferences, csrf, dispatches, dispatchPage, dispatchesHasMore, dispatchesUnavailable } = Route.useLoaderData()
  const params = Route.useParams()
  const search = Route.useSearch()
  const spanish = useLocale() === 'es'
  const navigate = useNavigate()
  const router = useRouter()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const errorRef = useRef<HTMLParagraphElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  const dispatchStatusLabels: Record<string, string> = spanish ? {
    queued: 'En cola', dispatching: 'Enviando', accepted: 'Aceptado por el proveedor', delivered: 'Entregado al servidor de correo',
    failed: 'Falló', unknown: 'Resultado desconocido', suppressed: 'Suprimido', canceled: 'Cancelado', reconciliation: 'Requiere reconciliación',
  } : {
    queued: 'Queued', dispatching: 'Dispatching', accepted: 'Provider accepted', delivered: 'Delivered to mail server',
    failed: 'Failed', unknown: 'Outcome unknown', suppressed: 'Suppressed', canceled: 'Canceled', reconciliation: 'Needs reconciliation',
  }
  const dispatchReasonLabels: Record<string, string> = spanish ? {
    withdrawn: 'El permiso se retiró antes del envío.', 'consent-withdrawn': 'El permiso se retiró antes del envío.',
    'consent-missing': 'No hay permiso vigente registrado.', 'email-unverified': 'La dirección de correo no está verificada.',
    'address-mismatch': 'La dirección cambió antes del envío.', 'address-changed': 'La dirección cambió antes del envío.',
    'address-changed-after-grant': 'La dirección cambió después de registrar el permiso.', 'client-archived': 'El cliente está archivado.',
    'provider-unavailable': 'La configuración de Resend del espacio de trabajo no está disponible.',
    'provider-unsupported': 'El proveedor configurado no admite envíos idempotentes.',
    'provider-rejected': 'El proveedor rechazó el mensaje.', 'provider-outcome-unknown': 'El resultado del proveedor es desconocido. Solo se reintenta dentro de 24 horas.',
    'retry-window-expired': 'El resultado es ambiguo después de 24 horas; requiere reconciliación manual.',
    'request-changed': 'El contenido cambió respecto al envío pendiente; requiere reconciliación manual.',
    'template-unavailable': 'La plantilla aprobada no está disponible.', 'withdrawal-link-unavailable': 'No se pudo crear el enlace de retirada.',
    'attempts-exhausted': 'Se agotaron los intentos.', 'lease-lost': 'Otro proceso reclamó el trabajo.',
  } : {
    withdrawn: 'Permission was withdrawn before sending.', 'consent-withdrawn': 'Permission was withdrawn before sending.',
    'consent-missing': 'No current recorded permission.', 'email-unverified': 'The email address is not verified.',
    'address-mismatch': 'The address changed before sending.', 'address-changed': 'The address changed before sending.',
    'address-changed-after-grant': 'The address changed after permission was recorded.', 'client-archived': 'The client is archived.',
    'provider-unavailable': 'The workspace Resend configuration is unavailable.',
    'provider-unsupported': 'The configured provider does not support idempotent dispatch.',
    'provider-rejected': 'The provider rejected the message.', 'provider-outcome-unknown': 'The provider outcome is unknown. Retry is limited to 24 hours.',
    'retry-window-expired': 'The outcome is ambiguous after 24 hours; manual reconciliation is required.',
    'request-changed': 'The message content changed from the pending request; manual reconciliation is required.',
    'template-unavailable': 'The approved template is unavailable.', 'withdrawal-link-unavailable': 'The withdrawal link could not be created.',
    'attempts-exhausted': 'Attempts were exhausted.', 'lease-lost': 'Another worker claimed the job.',
  }

  const labels = spanish ? {
    back: 'Volver a', title: 'Preferencias de comunicación',
    note: 'Son declaraciones del personal, no pruebas de identidad ni de verificación del correo. El correo operativo usa la base legal aprobada del espacio de trabajo; una retirada registrada sigue suprimiendo el correo operativo. El correo promocional requiere permiso vigente.',
    grant: 'Registrar permiso', withdraw: 'Registrar retirada', current: 'Decisión guardada', unset: 'Sin registrar', granted: 'Permiso registrado', withdrawn: 'Retirado',
    withdrawalNote: 'Registra la retirada. No se puede recuperar un mensaje ya aceptado por el proveedor.',
    grantNote: 'Registra el texto exacto presentado. Esto no verifica la dirección ni envía un mensaje.',
    source: 'Fuente', policy: 'Versión de la política', wording: 'Texto exacto presentado', cancel: 'Cancelar',
    history: 'Historial de preferencias', none: 'No hay decisiones registradas.', address: 'Dirección al registrar', recordedBy: 'Registrado por',
    previous: 'Página anterior', next: 'Página siguiente', currentDecisions: 'Decisiones actuales', operational: 'Correo operativo', promotional: 'Correo promocional', viewHistory: 'Ver historial de preferencias', saving: 'Guardando…', conflict: 'La preferencia cambió. Revisa la decisión guardada antes de reintentar.', invalid: 'No se guardó la preferencia. Revisa los campos e inténtalo de nuevo.', forbidden: 'No se pudo guardar el cambio.',
    deliveryHistory: 'Historial de envíos de correo', deliveryEmpty: 'No hay envíos de correo registrados.', viewDeliveries: 'Ver historial de envíos de correo',
    deliveryUnavailable: 'El historial de envíos de correo no está disponible.', deliveryNote: 'Un envío aceptado por el proveedor no confirma la lectura. Entregado significa entregado al servidor de correo del destinatario.',
    previousDispatch: 'Página anterior', nextDispatch: 'Página siguiente', recipient: 'Destinatario', attempts: 'Intentos', reason: 'Motivo', updated: 'Actualizado',


  } : {
    back: 'Back to', title: 'Communication preferences',
    note: 'These are staff attestations, not proof of customer identity or email address verification. Operational email uses the workspace-approved lawful basis; a recorded withdrawal still suppresses operational email. Promotional email requires current permission.',
    grant: 'Record permission', withdraw: 'Record withdrawal', current: 'Current saved decision', unset: 'Not recorded', granted: 'Permission recorded', withdrawn: 'Withdrawn',
    withdrawalNote: 'Record the withdrawal. A message already accepted by a provider cannot be recalled.',
    grantNote: 'Record the exact wording presented. This does not verify the address or send a message.',
    source: 'Source', policy: 'Policy version', wording: 'Exact wording presented', cancel: 'Cancel',
    history: 'Preference history', none: 'No decisions recorded.', address: 'Address at recording', recordedBy: 'Recorded by',
    previous: 'Previous page', next: 'Next page', currentDecisions: 'Current decisions', operational: 'Operational email', promotional: 'Promotional email', viewHistory: 'View preference history', saving: 'Saving…', conflict: 'The preference changed. Review the current saved decision before retrying.', invalid: 'The preference was not saved. Check all fields and try again.', forbidden: 'The change could not be saved.',
    deliveryHistory: 'Email delivery history', deliveryEmpty: 'No email dispatches recorded.', viewDeliveries: 'View email delivery history',
    deliveryUnavailable: 'Email delivery history is unavailable.', deliveryNote: 'Provider acceptance does not confirm reading. Delivered means delivered to the recipient mail server.',
    previousDispatch: 'Previous page', nextDispatch: 'Next page', recipient: 'Recipient', attempts: 'Attempts', reason: 'Reason', updated: 'Updated',


  }
  const clientURL = `/workspaces/${encodeURIComponent(params.workspaceId)}/clients/${encodeURIComponent(params.clientId)}`
  const listQuery = search.list ? new URLSearchParams({ list: search.list }).toString() : ''
  const clientPath = listQuery ? `${clientURL}?${listQuery}` : clientURL
  const pageQuery = `${clientURL}/communication-preferences?${listQuery ? `${listQuery}&` : ''}`
  const current = search.purpose ? preferences.current[search.purpose] : undefined
  const action = search.purpose && search.decision && preferences.canRecord
  const csrfValue = csrf ?? ''
  const [withdrawal, setWithdrawal] = useState<RecordCommunicationPreferenceRequest | null>(null)
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy || !search.purpose || !search.decision) return
    const form = new FormData(event.currentTarget)
    const value = (key: string) => String(form.get(key) ?? '')
    const body = { purpose: search.purpose, decision: search.decision, source: value('source'), policyVersion: value('policyVersion'), wording: value('wording'), expectedVersion: current?.version ?? 0 }
    if (body.decision === 'withdrawn') {
      if (!event.currentTarget.reportValidity()) return
      setError(null)
      setWithdrawal(body)
      return
    }
    void save(body)
  }

  async function save(body: RecordCommunicationPreferenceRequest) {
    if (busy) return
    setWithdrawal(null)
    setError(null)
    setBusy(true)
    try {
      const outcome = await recordCommunicationPreference({ data: { workspaceId: Number(params.workspaceId), clientId: params.clientId, csrf: csrfValue, body } })
      if (outcome.status >= 200 && outcome.status < 300) { void navigate({ to: '/workspaces/$workspaceId/clients/$clientId', params: { workspaceId: params.workspaceId, clientId: params.clientId }, search: { list: search.list } }); return }
      if (outcome.status === 412) { setError(labels.conflict); await router.invalidate(); return }
      setError(outcome.status === 422 ? labels.invalid : outcome.status === 403 ? labels.forbidden : labels.invalid)
    } catch { setError(labels.invalid) } finally { setBusy(false) }
  }
  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6 p-4 sm:p-6">
      <p><a className="underline underline-offset-2" href={clientPath}>{labels.back} {preferences.client.displayName}</a></p>
      <h1 className="text-2xl font-semibold">{labels.title}</h1>
      <p>{labels.note}</p>
      {action ? (
        <section className="flex flex-col gap-4" aria-labelledby="preference-action">
          <h2 id="preference-action" className="text-xl font-semibold">{search.decision === 'granted' ? labels.grant : labels.withdraw}: {search.purpose === 'operational' ? labels.operational : labels.promotional}</h2>
          <p>{labels.current}: {current ? `${current.decision === 'granted' ? labels.granted : labels.withdrawn} — ${current.createdAt} — ${current.source}` : labels.unset}</p>
          <p>{search.decision === 'withdrawn' ? labels.withdrawalNote : labels.grantNote}</p>
          <form className="flex flex-col gap-4" noValidate onSubmit={(event) => void submit(event)}>
            {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
            <label className="flex flex-col gap-1" htmlFor="preference-source">{labels.source}<input className="rounded border px-3 py-2" id="preference-source" name="source" required maxLength={2000} /></label>
            <label className="flex flex-col gap-1" htmlFor="preference-policy">{labels.policy}<input className="rounded border px-3 py-2" id="preference-policy" name="policyVersion" required maxLength={2000} /></label>
            <label className="flex flex-col gap-1" htmlFor="preference-wording">{labels.wording}<textarea className="rounded border px-3 py-2" id="preference-wording" name="wording" required maxLength={2000} rows={5} /></label>
            <div className="flex flex-wrap gap-3"><button className={buttonVariants()} type="submit" disabled={busy}>{busy ? labels.saving : (search.decision === 'granted' ? labels.grant : labels.withdraw)}</button><a className={buttonVariants({ variant: 'outline' })} href={clientPath}>{labels.cancel}</a></div>
          </form>
          <Dialog open={!!withdrawal} onClose={() => setWithdrawal(null)} closeLabel={labels.cancel} title={spanish ? 'Confirmar retirada' : 'Confirm withdrawal'}>
            {withdrawal && <>
              <ReviewDetails rows={[
                [labels.recipient, `${preferences.client.displayName} · ${preferences.client.email}`],
                [spanish ? 'Se dejará de enviar' : 'Email to suppress', withdrawal.purpose === 'operational' ? labels.operational : labels.promotional],
                [labels.source, withdrawal.source], [labels.policy, withdrawal.policyVersion],
                [labels.wording, <span className="whitespace-pre-wrap">{withdrawal.wording}</span>],
              ]} />
              <p>{labels.withdrawalNote}</p>
              <ReviewActions busy={busy} confirmLabel={labels.withdraw} editLabel={labels.cancel}
                onEdit={() => setWithdrawal(null)} onConfirm={() => void save(withdrawal)} />
            </>}
          </Dialog>
        </section>
      ) : search.view === 'history' ? (
        <section className="flex flex-col gap-4" aria-labelledby="preference-history">
          <h2 id="preference-history" className="text-xl font-semibold">{labels.history}</h2>
          {preferences.history.length === 0 ? <p>{labels.none}</p> : <ol className="flex flex-col gap-4">{preferences.history.map((event) => <li key={event.version} className="border-b pb-4"><p className="font-medium">{event.purpose === 'operational' ? labels.operational : labels.promotional}: {event.decision === 'granted' ? labels.granted : labels.withdrawn}</p><p>{event.createdAt} — {event.source}{event.actorId ? ` — ${labels.recordedBy} ${event.actorId}` : ''}</p><p>{labels.address}: {event.address || labels.unset}</p><p>{labels.policy}: {event.policyVersion}</p><p className="whitespace-pre-wrap">{event.wording}</p></li>)}</ol>}
          <nav aria-label={labels.history} className="flex gap-4">{preferences.page > 1 ? <a className="underline" href={`${pageQuery}view=history&page=${preferences.page - 1}`}>{labels.previous}</a> : null}{preferences.hasMore ? <a className="underline" href={`${pageQuery}view=history&page=${preferences.page + 1}`}>{labels.next}</a> : null}</nav>
          <p><a className="underline" href={`${pageQuery}view=dispatches`}>{labels.viewDeliveries}</a></p>
        </section>
      ) : search.view === 'dispatches' ? (
        <section className="flex flex-col gap-4" aria-labelledby="dispatch-history">
          <h2 id="dispatch-history" className="text-xl font-semibold">{labels.deliveryHistory}</h2>
          <p>{labels.deliveryNote}</p>
          {dispatchesUnavailable ? <p role="status">{labels.deliveryUnavailable}</p> : null}
          {dispatches.length === 0 ? <p>{labels.deliveryEmpty}</p> : <ol className="flex flex-col gap-4">{dispatches.map((item) => <li key={item.id} className="border-b pb-4"><p className="font-medium">{item.purpose === 'operational' ? labels.operational : labels.promotional} — {dispatchStatusLabels[item.status] ?? item.status}</p><p>{labels.recipient}: {item.recipientAddress || labels.unset} — {labels.attempts}: {item.attemptCount}</p><p>{item.template} — {item.sourceType} {item.sourceId}</p><p>{labels.updated}: {item.updatedAt}</p>{item.lastError ? <p>{labels.reason}: {dispatchReasonLabels[item.lastError] ?? item.lastError}</p> : null}</li>)}</ol>}
          <nav aria-label={labels.deliveryHistory} className="flex flex-wrap gap-4">{dispatchPage > 1 ? <a className="underline" href={`${pageQuery}view=dispatches&dispatchPage=${dispatchPage - 1}`}>{labels.previousDispatch}</a> : null}{dispatchesHasMore ? <a className="underline" href={`${pageQuery}view=dispatches&dispatchPage=${dispatchPage + 1}`}>{labels.nextDispatch}</a> : null}</nav>
          <p><a className="underline" href={`${pageQuery}view=history`}>{labels.viewHistory}</a></p>
        </section>
      ) : (
        <section className="flex flex-col gap-4" aria-labelledby="preference-current">
          <h2 id="preference-current" className="text-xl font-semibold">{labels.currentDecisions}</h2>
          {(['operational', 'promotional'] as const).map((purpose) => { const event = preferences.current[purpose]; return <div key={purpose} className="border-b pb-4"><h3 className="font-semibold">{purpose === 'operational' ? labels.operational : labels.promotional}</h3><p>{event ? `${event.decision === 'granted' ? labels.granted : labels.withdrawn} — ${event.createdAt} — ${event.source}` : labels.unset}</p>{preferences.canRecord ? <p className="mt-2 flex flex-wrap gap-4"><a className="underline" href={`${pageQuery}purpose=${purpose}&decision=granted`}>{labels.grant}</a><a className="underline" href={`${pageQuery}purpose=${purpose}&decision=withdrawn`}>{labels.withdraw}</a></p> : null}</div> })}
          <p><a className="underline" href={`${pageQuery}view=history`}>{labels.viewHistory}</a> · <a className="underline" href={`${pageQuery}view=dispatches`}>{labels.viewDeliveries}</a></p>
        </section>
      )}
    </div>
  )
}
