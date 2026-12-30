import { createFileRoute, notFound } from '@tanstack/react-router'
import { useEffect, useRef, useState } from 'react'
import { z } from 'zod'
import { buttonVariants } from '../../../../components/ui/button'
import { loadOutboundMessageCompose, reconcileOutboundMessage, sendOutboundMessage, type OutboundMessageBlock, type OutboundMessageMutationResult } from '../../../../server/outbound-messages'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { useLocale } from '../../../../lib/locale'

export const Route = createFileRoute('/workspaces/$workspaceId/clients/$clientId_/messages/new')({
  validateSearch: z.object({ list: z.string().optional().catch(undefined) }),
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    const result = await loadOutboundMessageCompose({ data: { workspaceId, clientId: params.clientId } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/clients/${encodeURIComponent(params.clientId)}/messages/new` })
    if (result.status !== 'ok') throw notFound()
    return result
  },
  component: ComposeMessagePage,
})

const statusLabels = (locale: 'en' | 'es'): Record<string, string> => locale === 'es' ? {
  queued: 'En cola — aún no enviado', dispatching: 'Enviando — sin confirmar', accepted: 'Aceptado por el proveedor — aún no entregado',
  delivered: 'Entregado al servidor de correo — no confirma lectura', failed: 'Falló', unknown: 'Resultado desconocido',
  suppressed: 'No enviado — suprimido', canceled: 'Cancelado — no enviado', reconciliation: 'Requiere reconciliación',
} : {
  queued: 'Queued — not sent yet', dispatching: 'Dispatching — not confirmed', accepted: 'Provider accepted — not yet delivered',
  delivered: 'Delivered to mail server — does not confirm reading', failed: 'Failed', unknown: 'Outcome unknown',
  suppressed: 'Not sent — suppressed', canceled: 'Canceled — not sent', reconciliation: 'Needs reconciliation',
}

function reasonLabel(locale: 'en' | 'es', reason: string): string {
  const es = locale === 'es'
  const labels: Record<string, string> = es ? {
    'client-archived': 'El cliente está archivado.',
    'email-unverified': 'La dirección de correo electrónico no está verificada.',
    'consent-missing': 'No hay permiso vigente registrado para este propósito.',
    'consent-withdrawn': 'El permiso fue retirado.',
    'address-mismatch': 'La dirección cambió. Debe volver a verificarse y registrarse el permiso.',
    'address-changed-after-grant': 'La dirección cambió después de registrar el permiso.',
    'message-pending': 'Hay un mensaje anterior pendiente. Espera su resultado antes de enviar otro.',
    'reconciliation-required': 'Hay un resultado anterior ambiguo que requiere reconciliación manual antes de un nuevo mensaje.',
    'operational-basis-missing': 'El espacio de trabajo no tiene una base legal operativa aprobada para el correo operativo.',
    'operational-basis-withdrawn': 'La aprobación de correo operativo del espacio de trabajo fue retirada.',
    'operational-basis-changed': 'La política aprobada de correo operativo cambió o no cubre este propósito; un propietario o administrador debe aprobarla de nuevo.',
  } : {
    'client-archived': 'The client is archived.',
    'email-unverified': 'The email address is not verified.',
    'consent-missing': 'No current recorded permission supports this purpose.',
    'consent-withdrawn': 'The permission was withdrawn.',
    'address-mismatch': 'The address changed. Verify the new address and record permission again.',
    'address-changed-after-grant': 'The address changed after permission was recorded.',
    'message-pending': 'An earlier message is still pending. Wait for its outcome before sending another.',
    'reconciliation-required': 'An earlier ambiguous outcome needs manual reconciliation before a new message.',
    'operational-basis-missing': 'The workspace has no approved operational email lawful basis.',
    'operational-basis-withdrawn': 'The workspace operational email approval was withdrawn.',
    'operational-basis-changed': 'The approved operational email policy changed or does not cover this purpose; an owner or administrator must approve it again.',
  }
  return labels[reason] ?? reason
}

function problemLabel(locale: 'en' | 'es', code: string, detail: string): string {
  const es = locale === 'es'
  const labels: Record<string, string> = es ? {
    'message-consent-withdrawn': 'No se puso en cola: el permiso fue retirado. Revisa la decisión actual; tu borrador se conserva.',
    'message-consent-missing': 'No se puso en cola: no hay permiso vigente para este propósito. Tu borrador se conserva.',
    'message-email-unverified': 'No se puso en cola: la dirección de correo no está verificada. Verifícala y tu borrador se conserva.',
    'message-address-changed': 'No se puso en cola: la dirección cambió. Revisa el contacto actual; tu borrador se conserva.',
    'message-client-archived': 'No se puso en cola: el cliente está archivado. Tu borrador se conserva.',
    'message-pending': 'No se puso en cola: hay un mensaje anterior pendiente. Espera su resultado; tu borrador se conserva.',
    'message-reconciliation-required': 'No se puso en cola: un resultado ambiguo anterior requiere reconciliación manual. Tu borrador se conserva.',
    'message-operational-basis-missing': 'No se puso en cola: el espacio de trabajo no tiene una base legal operativa aprobada.',
    'message-operational-basis-withdrawn': 'No se puso en cola: la aprobación de correo operativo fue retirada.',
    'message-operational-basis-changed': 'No se puso en cola: la política operativa aprobada cambió y debe aprobarse de nuevo.',
    'message-request-conflict': 'No se puso en cola: esta solicitud ya corresponde a otro mensaje. Revisa el borrador y vuelve a intentarlo.',
    'message-invalid': 'Revisa el asunto, el texto y la confirmación explícita antes de reintentar.',
    'message-unavailable': 'El envío de mensajes no está disponible en este momento. Tu borrador se conserva.',
  } : {
    'message-consent-withdrawn': 'Not queued: the permission was withdrawn. Review the current decision; your draft is preserved.',
    'message-consent-missing': 'Not queued: no current permission supports this purpose. Your draft is preserved.',
    'message-email-unverified': 'Not queued: the email address is not verified. Verify it; your draft is preserved.',
    'message-address-changed': 'Not queued: the address changed. Review the current contact; your draft is preserved.',
    'message-client-archived': 'Not queued: the client is archived. Your draft is preserved.',
    'message-pending': 'Not queued: an earlier message is still pending. Wait for its outcome; your draft is preserved.',
    'message-reconciliation-required': 'Not queued: an earlier ambiguous outcome needs manual reconciliation. Your draft is preserved.',
    'message-operational-basis-missing': 'Not queued: the workspace has no approved operational email lawful basis. Your draft is preserved.',
    'message-operational-basis-withdrawn': 'Not queued: the workspace operational email approval was withdrawn. Your draft is preserved.',
    'message-operational-basis-changed': 'Not queued: the approved operational email policy changed and must be approved again. Your draft is preserved.',
    'message-request-conflict': 'Not queued: this request already belongs to a different message. Review the draft and try again.',
    'message-invalid': 'Check the subject, message text and explicit confirmation before retrying.',
    'message-unavailable': 'Message dispatch is unavailable right now. Your draft is preserved.',
  }
  return labels[code] ?? detail
}

function BlockingReconcile({ locale, csrf, workspaceId, clientId, items }: { locale: 'en' | 'es'; csrf: string; workspaceId: number; clientId: string; items: OutboundMessageBlock[] }) {
  const es = locale === 'es'
  const [notes, setNotes] = useState<Record<string, string>>({})
  const [confirmed, setConfirmed] = useState<Record<string, boolean>>({})
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  async function reconcile(item: OutboundMessageBlock) {
    setBusy(item.id)
    setError(null)
    try {
      const result = await reconcileOutboundMessage({ data: { workspaceId, clientId, messageId: item.id, csrf, note: notes[item.id] ?? '', confirmed: Boolean(confirmed[item.id]) } })
      if (result.status === 'signed-out') { window.location.assign(`/login?return_to=${encodeURIComponent(window.location.pathname)}`); return }
      if (result.status === 'ok') { window.location.reload(); return }
      setError(problemLabel(locale, result.code, result.detail))
    } catch {
      setError(es ? 'No se pudo reconciliar el mensaje. Inténtalo de nuevo.' : 'The message could not be reconciled. Try again.')
    } finally { setBusy(null) }
  }
  if (items.length === 0) return null
  return (
    <section aria-labelledby="message-reconcile-heading" className="flex flex-col gap-4 rounded-lg border border-border bg-card p-6">
      <h2 id="message-reconcile-heading" className="text-xl font-semibold">{es ? 'Reconciliar resultado ambiguo' : 'Reconcile ambiguous outcome'}</h2>
      <p>{es ? 'Revisa en el proveedor estos mensajes anteriores. Solo confirma que no se enviaron después de comprobarlo; se registra tu nota y se desbloquean nuevos mensajes.' : 'Check these earlier messages with the provider. Confirm they were not sent only after checking; your note is recorded and new messages are unblocked.'}</p>
      {error ? <div ref={errorRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive p-3 text-destructive outline-none">{error}</div> : null}
      {items.map((item) => (
        <div key={item.id} className="flex flex-col gap-3 border-t pt-3">
          <p className="font-medium break-words">{item.subject}</p>
          <p>{statusLabels(locale)[item.status] ?? item.status} · {item.recipientAddress} · {item.createdAt.replace('T', ' ').replace(/Z$/, ' UTC')}</p>
          {item.lastError ? <p>{es ? 'Motivo' : 'Reason'}: {reasonLabel(locale, item.lastError)}</p> : null}
          <label htmlFor={`reconcile-note-${item.id}`} className="flex flex-col gap-1">{es ? 'Nota de reconciliación' : 'Reconciliation note'}<textarea id={`reconcile-note-${item.id}`} className="min-h-11 rounded-md border border-input bg-background px-3 py-2" maxLength={1000} required value={notes[item.id] ?? ''} onChange={(event) => setNotes((current) => ({ ...current, [item.id]: event.target.value }))} /></label>
          <label className="flex min-h-11 items-center gap-2"><input type="checkbox" checked={Boolean(confirmed[item.id])} onChange={(event) => setConfirmed((current) => ({ ...current, [item.id]: event.target.checked }))} />{es ? 'Comprobé con el proveedor que este mensaje no se envió.' : 'I checked with the provider and confirmed this message was not sent.'}</label>
          <div><button type="button" disabled={busy !== null} aria-label={es ? `Marcar como no enviado: ${item.subject}` : `Mark as not sent: ${item.subject}`} className={buttonVariants({ variant: 'secondary', className: 'min-h-11' })} onClick={() => void reconcile(item)}>{es ? 'Marcar como no enviado' : 'Mark as not sent'}</button></div>
        </div>
      ))}
    </section>
  )
}

function ComposeMessagePage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const locale = useLocale()
  const es = locale === 'es'
  const { compose, csrf, requestKey } = loaderData
  const workspaceId = Number(params.workspaceId)
  const clientId = params.clientId
  const { list } = Route.useSearch()
  const clientURL = `/workspaces/${encodeURIComponent(params.workspaceId)}/clients/${encodeURIComponent(clientId)}`
  const clientPath = list ? `${clientURL}?${new URLSearchParams({ list })}` : clientURL

  const [step, setStep] = useState<'compose' | 'review' | 'queued'>('compose')
  const [purpose, setPurpose] = useState('')
  const [subject, setSubject] = useState('')
  const [body, setBody] = useState('')
  const [confirmed, setConfirmed] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<{ purpose?: string; subject?: string; body?: string; confirmed?: string }>({})
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<OutboundMessageMutationResult | null>(null)
  const headingRef = useRef<HTMLHeadingElement>(null)
  const reviewHeadingRef = useRef<HTMLHeadingElement>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  const resultRef = useRef<HTMLHeadingElement>(null)

  useEffect(() => {
    if (step === 'review') reviewHeadingRef.current?.focus()
    else if (step === 'compose') headingRef.current?.focus()
    else resultRef.current?.focus()
  }, [step])
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  const purposes = compose.purposes
  const selectedPurpose = purposes.find((item) => item.purpose === purpose)
  const purposeName = (value: string) => value === 'operational' ? (es ? 'Correo operativo' : 'Operational email') : (es ? 'Correo promocional' : 'Promotional email')
  const decisionText = (decision?: string) => decision === 'granted' ? (es ? 'Permiso registrado' : 'Permission recorded') : decision === 'withdrawn' ? (es ? 'Retirado' : 'Withdrawn') : (es ? 'Sin registrar' : 'Not recorded')
  const operationalBasisText = es ? 'Base legal operativa aprobada del espacio de trabajo; no se requiere permiso por cliente' : 'Workspace-approved operational lawful basis; no per-client grant is required'
  const currentPermissionText = (item: typeof purposes[number]) => {
    if (item.purpose === 'operational' && item.reason.startsWith('operational-basis-')) return reasonLabel(locale, item.reason)
    const recorded = item.current
      ? `${decisionText(item.current.decision)} — ${item.current.createdAt} — ${item.current.source} — ${es ? 'Política' : 'Policy'} ${item.current.policyVersion} — ${item.current.address}`
      : (item.purpose === 'operational' ? operationalBasisText : (es ? 'Sin decisión registrada' : 'No decision recorded'))
    return item.purpose === 'operational' && item.current ? `${recorded}${item.eligible ? ` — ${operationalBasisText}` : ''}` : recorded
  }
  const reconciliationItems = compose.blocking.filter((item) => item.canReconcile)

  function validateCompose(): boolean {
    const next: typeof fieldErrors = {}
    if (!purpose) next.purpose = es ? 'Elige el propósito.' : 'Choose the purpose.'
    else if (selectedPurpose && !selectedPurpose.eligible) next.purpose = reasonLabel(locale, selectedPurpose.reason)
    else if (selectedPurpose?.blocked) next.purpose = reasonLabel(locale, selectedPurpose.blockedReason)
    if (!subject.trim()) next.subject = es ? 'El asunto es obligatorio.' : 'Subject is required.'
    else if (subject.length > 200) next.subject = es ? 'El asunto debe tener 200 caracteres o menos.' : 'Subject must be 200 characters or fewer.'
    if (!body.trim()) next.body = es ? 'El mensaje es obligatorio.' : 'Message is required.'
    else if (body.length > 2000) next.body = es ? 'El mensaje debe tener 2.000 caracteres o menos.' : 'Message must be 2,000 characters or fewer.'
    setFieldErrors(next)
    if (Object.keys(next).length > 0) {
      setError(next.purpose ?? next.subject ?? next.body ?? null)
      return false
    }
    setError(null)
    return true
  }

  function goReview() {
    if (!validateCompose()) return
    setError(null)
    setConfirmed(false)
    setStep('review')
  }

  async function confirmSend() {
    if (busy || step !== 'review') return
    if (!confirmed) {
      const next = { confirmed: es ? 'Confirma explícitamente el envío.' : 'Confirm the send explicitly.' }
      setFieldErrors(next)
      setError(next.confirmed)
      return
    }
    setBusy(true)
    setError(null)
    try {
      const outcome = await sendOutboundMessage({ data: { workspaceId, clientId, csrf, requestKey, channel: compose.channel, purpose, subject, body, confirmed: true } })
      if (outcome.status === 'signed-out') {
        window.location.assign(`/login?return_to=${encodeURIComponent(window.location.pathname)}`)
        return
      }
      if (outcome.status === 'problem') {
        setError(problemLabel(locale, outcome.code, outcome.detail))
        return
      }
      setResult(outcome)
      setStep('queued')
    } catch {
      setError(es ? 'No se pudo confirmar el envío. Tu borrador se conserva; inténtalo de nuevo.' : 'The send could not be confirmed. Your draft is preserved; try again.')
    } finally {
      setBusy(false)
    }
  }

  if (!compose.canSend) {
    return (
      <div className="mx-auto flex max-w-3xl flex-col gap-4 p-4 sm:p-6">
        <p><a className="underline underline-offset-2" href={clientPath}>{es ? 'Volver al cliente' : 'Back to client'}</a></p>
        <h1 ref={headingRef} tabIndex={-1} className="text-2xl font-semibold outline-none">{es ? 'Redactar mensaje' : 'Compose message'}</h1>
        <p role="status">{es ? 'Acceso de solo lectura: puedes revisar el contacto y las preferencias, pero no tienes permiso para enviar mensajes.' : 'Read-only access: you can review the recipient and preferences, but you do not have permission to send messages.'}</p>
        <section aria-labelledby="compose-readonly-heading" className="flex flex-col gap-2 rounded-lg border border-border bg-card p-6">
          <h2 id="compose-readonly-heading" className="text-xl font-semibold">{es ? 'Destinatario y permisos' : 'Recipient and permissions'}</h2>
          <p>{compose.client.displayName} · {compose.client.email || (es ? 'Sin correo' : 'No email')}</p>
          <p>{es ? 'Canal' : 'Channel'}: {es ? 'Correo electrónico' : 'Email'}</p>
          {purposes.map((item) => <p key={item.purpose}>{purposeName(item.purpose)}: {currentPermissionText(item)}</p>)}
        </section>
      </div>
    )
  }

  if (step === 'queued' && result?.status === 'ok') {
    const message = result.message
    return (
      <div className="mx-auto flex max-w-3xl flex-col gap-4 p-4 sm:p-6">
        <h1 ref={resultRef} tabIndex={-1} className="text-2xl font-semibold outline-none">{es ? 'Mensaje en cola' : 'Message queued'}</h1>
        <p role="status">{statusLabels(locale)[message.status] ?? message.status}. {es ? 'El envío aún no está confirmado como entregado; el proveedor puede aceptarlo o fallar.' : 'The send is not confirmed as delivered; the provider may accept it or fail.'}</p>
        <dl className="grid grid-cols-1 gap-2">
          <div><dt className="font-medium">{es ? 'Destinatario' : 'Recipient'}</dt><dd>{compose.client.displayName} · {message.recipientAddress}</dd></div>
          <div><dt className="font-medium">{es ? 'Propósito' : 'Purpose'}</dt><dd>{purposeName(message.purpose)}</dd></div>
          <div><dt className="font-medium">{es ? 'Asunto' : 'Subject'}</dt><dd className="break-words">{message.subject}</dd></div>
          <div><dt className="font-medium">{es ? 'Mensaje' : 'Message'}</dt><dd className="whitespace-pre-wrap break-words">{message.body}</dd></div>
        </dl>
        <p>{es ? 'El historial del cliente mostrará el resultado real del proveedor. Un mensaje promocional incluye un enlace de retirada; un mensaje aceptado no se puede retirar.' : 'The client history will show the actual provider outcome. Promotional messages include a withdrawal link; an accepted message cannot be recalled.'}</p>
        <p><a className={buttonVariants({ className: 'min-h-11' })} href={clientPath}>{es ? 'Volver al historial del cliente' : 'Back to client history'}</a></p>
      </div>
    )
  }

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6 p-4 sm:p-6">
      <p><a className="underline underline-offset-2" href={clientPath}>{es ? 'Volver a' : 'Back to'} {compose.client.displayName}</a></p>
      <h1 ref={headingRef} tabIndex={-1} className="text-2xl font-semibold outline-none">{es ? 'Redactar mensaje' : 'Compose message'}</h1>
      {error ? <div ref={errorRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive p-3 text-destructive outline-none">{error}</div> : null}

      {step === 'compose' ? (
        <>
          <section aria-labelledby="compose-recipient-heading" className="flex flex-col gap-3 rounded-lg border border-border bg-card p-6">
            <h2 id="compose-recipient-heading" className="text-xl font-semibold">{es ? 'Destinatario y canal' : 'Recipient and channel'}</h2>
            <p><span className="font-medium">{es ? 'Cliente' : 'Client'}:</span> {compose.client.displayName}</p>
            <p><span className="font-medium">{es ? 'Dirección' : 'Address'}:</span> {compose.client.email || (es ? 'Sin correo' : 'No email')}</p>
            <p><span className="font-medium">{es ? 'Canal' : 'Channel'}:</span> {es ? 'Correo electrónico (Resend del espacio de trabajo)' : 'Email (workspace Resend)'}</p>
            <p role={compose.verified ? undefined : 'status'}>{compose.verified ? (es ? 'Dirección verificada.' : 'Address verified.') : (es ? 'La dirección debe verificarse antes de enviar.' : 'The address must be verified before sending.')}</p>
          </section>

          <form className="flex flex-col gap-4 rounded-lg border border-border bg-card p-6" onSubmit={(event) => { event.preventDefault(); goReview() }} noValidate>
            <fieldset className="flex flex-col gap-3">
              <legend className="text-xl font-semibold">{es ? 'Propósito y permiso actual' : 'Purpose and current permission'}</legend>
              {purposes.map((item) => (
                <label key={item.purpose} className="flex min-h-11 items-start gap-3 rounded-md border border-border p-3">
                  <input type="radio" name="message-purpose" value={item.purpose} checked={purpose === item.purpose} onChange={() => setPurpose(item.purpose)} aria-describedby={`purpose-${item.purpose}-status`} />
                  <span className="min-w-0 flex-1">
                    <span className="block font-medium">{purposeName(item.purpose)}</span>
                    <span id={`purpose-${item.purpose}-status`} className="block break-words text-sm">{currentPermissionText(item)}{!item.eligible ? ` — ${reasonLabel(locale, item.reason)}` : ''}{item.blocked ? ` — ${reasonLabel(locale, item.blockedReason)}` : ''}</span>
                  </span>
                </label>
              ))}
              {fieldErrors.purpose ? <p id="purpose-error" role="alert" className="text-destructive">{fieldErrors.purpose}</p> : null}
            </fieldset>

            <label className="flex flex-col gap-1" htmlFor="message-subject">
              {es ? 'Asunto' : 'Subject'}
              <input id="message-subject" name="subject" required maxLength={200} value={subject} onChange={(event) => setSubject(event.target.value)} aria-invalid={Boolean(fieldErrors.subject)} aria-describedby={fieldErrors.subject ? 'message-subject-error' : undefined} className="min-h-11 w-full rounded-md border border-input bg-background px-3 py-2" disabled={busy} />
            </label>
            {fieldErrors.subject ? <p id="message-subject-error" role="alert" className="text-destructive">{fieldErrors.subject}</p> : null}

            <label className="flex flex-col gap-1" htmlFor="message-body">
              {es ? 'Mensaje (texto plano)' : 'Message (plain text)'}
              <textarea id="message-body" name="body" required maxLength={2000} rows={8} value={body} onChange={(event) => setBody(event.target.value)} aria-invalid={Boolean(fieldErrors.body)} aria-describedby={fieldErrors.body ? 'message-body-error' : 'message-body-count'} className="min-h-11 w-full rounded-md border border-input bg-background px-3 py-2" disabled={busy} />
            </label>
            <p id="message-body-count">{body.length}/2000</p>
            {fieldErrors.body ? <p id="message-body-error" role="alert" className="text-destructive">{fieldErrors.body}</p> : null}

            <div className="flex flex-wrap gap-3">
              <button type="submit" className={buttonVariants({ className: 'min-h-11' })} disabled={busy}>{es ? 'Revisar mensaje' : 'Review message'}</button>
              <a href={clientPath} className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}>{es ? 'Cancelar' : 'Cancel'}</a>
            </div>
          </form>
          <BlockingReconcile locale={locale} csrf={csrf} workspaceId={workspaceId} clientId={clientId} items={reconciliationItems} />
        </>
      ) : (
        <form className="flex flex-col gap-4" onSubmit={(event) => { event.preventDefault(); void confirmSend() }} noValidate>
          <section aria-labelledby="review-details-heading" className="flex flex-col gap-3 rounded-lg border border-border bg-card p-6">
            <h2 id="review-details-heading" ref={reviewHeadingRef} tabIndex={-1} className="text-xl font-semibold outline-none">{es ? 'Revisar mensaje' : 'Review message'}</h2>
            <dl className="grid grid-cols-1 gap-3">
              <div><dt className="font-medium">{es ? 'Destinatario' : 'Recipient'}</dt><dd className="break-words">{compose.client.displayName} · {compose.client.email}</dd></div>
              <div><dt className="font-medium">{es ? 'Canal' : 'Channel'}</dt><dd>{es ? 'Correo electrónico' : 'Email'}</dd></div>
              <div><dt className="font-medium">{es ? 'Propósito' : 'Purpose'}</dt><dd>{purposeName(purpose)}</dd></div>
              <div><dt className="font-medium">{es ? 'Permiso actual' : 'Current permission'}</dt><dd className="break-words">{selectedPurpose ? currentPermissionText(selectedPurpose) : ''}</dd></div>
              <div><dt className="font-medium">{es ? 'Autorización' : 'Authorization'}</dt><dd>{es ? 'Personal autorizado del espacio de trabajo; la autoridad se vuelve a comprobar al despachar.' : 'Authorized workspace staff; authority is rechecked at dispatch.'}</dd></div>
              <div><dt className="font-medium">{es ? 'Asunto exacto' : 'Exact subject'}</dt><dd className="break-words">{subject}</dd></div>
              <div><dt className="font-medium">{es ? 'Mensaje exacto' : 'Exact message'}</dt><dd className="whitespace-pre-wrap break-words">{body}</dd></div>
            </dl>
            <p>{es ? 'Al confirmar se pondrá en cola un correo mediante el proveedor Resend del espacio de trabajo. La aceptación del proveedor no confirma la entrega. El correo promocional incluye un enlace de retirada; un mensaje aceptado no puede retirarse. Los reintentos usan una clave estable durante 24 horas; los resultados ambiguos antiguos requieren reconciliación.' : 'Confirming queues one email through the workspace Resend provider. Provider acceptance does not confirm delivery. Promotional email includes a withdrawal link; an accepted message cannot be recalled. Retries use one stable key for 24 hours; older ambiguous outcomes require reconciliation.'}</p>
          </section>
          <label className="flex min-h-11 items-start gap-2" htmlFor="message-confirm">
            <input id="message-confirm" type="checkbox" checked={confirmed} onChange={(event) => setConfirmed(event.target.checked)} aria-invalid={Boolean(fieldErrors.confirmed)} aria-describedby={fieldErrors.confirmed ? 'message-confirm-error' : undefined} disabled={busy} />
            <span>{es ? 'Confirmo explícitamente que este mensaje exacto debe enviarse a este destinatario por correo electrónico.' : 'I explicitly confirm this exact message should be sent to this recipient through email.'}</span>
          </label>
          {fieldErrors.confirmed ? <p id="message-confirm-error" role="alert" className="text-destructive">{fieldErrors.confirmed}</p> : null}
          <div className="flex flex-wrap gap-3">
            <button type="submit" className={buttonVariants({ className: 'min-h-11' })} disabled={busy}>{es ? 'Confirmar y enviar' : 'Confirm and send'}</button>
            <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} disabled={busy} onClick={() => { setError(null); setStep('compose') }}>{es ? 'Cancelar' : 'Cancel'}</button>
          </div>
        </form>
      )}
    </div>
  )
}
