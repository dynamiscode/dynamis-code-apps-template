import { createFileRoute, Link, notFound } from '@tanstack/react-router'
import { useEffect, useRef, useState } from 'react'
import { buttonVariants } from '../../../../components/ui/button'
import { DeniedScreen } from '../../../../lib/status-screen'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { useLocale } from '../../../../lib/locale'
import { FollowUpList, followUpReasonLabel, followUpStatusLabel, formatFollowUpTime } from '../../../../components/ClientFollowUps'
import { loadFollowUpPage, scheduleFollowUp, type FollowUp, type FollowUpContext } from '../../../../server/follow-ups'

export const Route = createFileRoute('/workspaces/$workspaceId/clients/$clientId_/follow-ups')({
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/clients/${encodeURIComponent(params.clientId)}/follow-ups`
    const result = await loadFollowUpPage({ data: { workspaceId, clientId: params.clientId } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo })
    if (result.status !== 'ok') throw notFound()
    return result
  },
  component: FollowUpPage,
  notFoundComponent: () => {
    const params = Route.useParams()
    const locale = useLocale()
    const es = locale === 'es'
    return (
      <DeniedScreen title={es ? 'Seguimiento no disponible' : 'Follow-up unavailable'} body={es ? 'El seguimiento solicitado no está disponible.' : 'The requested follow-up is not available.'}>
        <p className="mt-4"><Link className="underline underline-offset-2" to="/workspaces/$workspaceId/clients/$clientId" params={{ workspaceId: params.workspaceId, clientId: params.clientId }}>{es ? 'Volver al cliente' : 'Back to client'}</Link></p>
      </DeniedScreen>
    )
  },
})

const PROBLEM_LABELS = {
  en: {
    'followup-settings-missing': 'The workspace has no approved follow-up template yet.',
    'followup-disabled': 'Follow-up delivery is disabled for this workspace.',
    'followup-consent-missing': 'No current promotional permission supports this follow-up.',
    'followup-consent-withdrawn': 'Promotional permission is withdrawn.',
    'followup-email-unverified': 'The email address is not verified.',
    'followup-address-changed': 'The recipient address changed. Review the current contact.',
    'followup-client-archived': 'The client is archived.',
    'followup-template-invalid': 'The approved template is invalid for this recipient or session.',
    'followup-event-ineligible': 'This session event is no longer eligible for a follow-up.',
    'followup-invalid': 'Choose an eligible event and confirm the follow-up explicitly.',
    'followup-unavailable': 'Follow-up delivery is unavailable right now. Your selection is preserved.',
    'followup-not-cancelable': 'This follow-up can no longer be canceled.',
  },
  es: {
    'followup-settings-missing': 'El espacio de trabajo aún no tiene una plantilla aprobada de seguimiento.',
    'followup-disabled': 'La entrega de seguimientos está desactivada en este espacio de trabajo.',
    'followup-consent-missing': 'No hay permiso promocional vigente que respalde este seguimiento.',
    'followup-consent-withdrawn': 'El permiso promocional fue retirado.',
    'followup-email-unverified': 'La dirección de correo no está verificada.',
    'followup-address-changed': 'La dirección del destinatario cambió. Revisa el contacto actual.',
    'followup-client-archived': 'El cliente está archivado.',
    'followup-template-invalid': 'La plantilla aprobada no es válida para este destinatario o sesión.',
    'followup-event-ineligible': 'Este evento de sesión ya no es elegible para un seguimiento.',
    'followup-invalid': 'Elige un evento elegible y confirma el seguimiento explícitamente.',
    'followup-unavailable': 'La entrega de seguimientos no está disponible en este momento. Tu selección se conserva.',
    'followup-not-cancelable': 'Este seguimiento ya no se puede cancelar.',
  },
} as const

function FollowUpPage() {
  const loaderData = Route.useLoaderData()
  if (loaderData.status !== 'ok') return null
  return <FollowUpContent initial={loaderData.context} csrf={loaderData.csrf ?? ''} workspaceId={Number(Route.useParams().workspaceId)} clientId={Route.useParams().clientId} />
}

function FollowUpContent({ initial, csrf, workspaceId, clientId }: { initial: FollowUpContext; csrf: string; workspaceId: number; clientId: string }) {
  const locale = useLocale()
  const es = locale === 'es'
  const [context, setContext] = useState(initial)
  const [step, setStep] = useState<'select' | 'review' | 'done'>('select')
  const [selectedEventId, setSelectedEventId] = useState('')
  const [confirmed, setConfirmed] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [fieldError, setFieldError] = useState<string | null>(null)
  const [scheduled, setScheduled] = useState<FollowUp | null>(null)
  const headingRef = useRef<HTMLHeadingElement>(null)
  const reviewHeadingRef = useRef<HTMLHeadingElement>(null)
  const resultHeadingRef = useRef<HTMLHeadingElement>(null)
  const errorRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (step === 'review') reviewHeadingRef.current?.focus()
    else if (step === 'done') resultHeadingRef.current?.focus()
    else headingRef.current?.focus()
  }, [step])
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  const clientPath = `/workspaces/${encodeURIComponent(String(workspaceId))}/clients/${encodeURIComponent(clientId)}`
  const selectedEvent = context.events.find((event) => event.eventId === selectedEventId) ?? null
  const problemText = (code: string, detail: string) => (PROBLEM_LABELS[locale] as Record<string, string>)[code] ?? detail
  const consentText = context.consent
    ? `${context.consent.decision === 'granted' ? (es ? 'Permiso registrado' : 'Permission recorded') : (es ? 'Retirado' : 'Withdrawn')} — ${formatFollowUpTime(context.consent.createdAt)} — ${context.consent.source} — ${es ? 'Política' : 'Policy'} ${context.consent.policyVersion} — ${context.consent.address}`
    : (es ? 'Sin decisión registrada' : 'No decision recorded')
  const canSelect = context.canSchedule && context.eligible && context.settings.enabled

  function goReview() {
    setError(null)
    setFieldError(null)
    if (!selectedEvent || !selectedEvent.canSchedule) {
      setError(es ? 'Elige un evento de asistencia de cortesía elegible.' : 'Choose an eligible complimentary attendance event.')
      return
    }
    setConfirmed(false)
    setStep('review')
  }

  async function confirmSchedule() {
    if (!selectedEvent) return
    if (!confirmed) {
      setFieldError(es ? 'Confirma explícitamente el seguimiento.' : 'Confirm the follow-up explicitly.')
      setError(es ? 'Confirma explícitamente el seguimiento.' : 'Confirm the follow-up explicitly.')
      return
    }
    setBusy(true)
    setError(null)
    setFieldError(null)
    try {
      const outcome = await scheduleFollowUp({ data: {
        workspaceId, clientId, csrf, eventType: selectedEvent.eventType, eventId: selectedEvent.eventId,
        purpose: context.purpose, channel: context.channel, template: context.template, confirmed: true,
      } })
      if (outcome.status === 'signed-out') {
        window.location.assign(`/login?return_to=${encodeURIComponent(window.location.pathname)}`)
        return
      }
      if (outcome.status === 'problem') {
        setError(problemText(outcome.code, outcome.detail))
        return
      }
      const followUp = outcome.followUp
      setScheduled(followUp)
      setContext((current) => ({
        ...current,
        followUps: [followUp, ...current.followUps.filter((item) => item.id !== followUp.id)],
        events: current.events.map((event) => event.eventId === selectedEvent.eventId
          ? { ...event, canSchedule: false, reason: 'follow-up-exists', existingFollowUpId: followUp.id, existingFollowUpStatus: followUp.status, existingRecipientAddress: followUp.recipientAddress }
          : event),
      }))
      setStep('done')
    } catch {
      setError(es ? 'No se pudo programar el seguimiento. Tu selección se conserva; inténtalo de nuevo.' : 'The follow-up could not be scheduled. Your selection is preserved; try again.')
    } finally {
      setBusy(false)
    }
  }

  function updateFollowUp(updated: FollowUp) {
    setScheduled((current) => current?.id === updated.id ? updated : current)
    setContext((current) => ({
      ...current,
      followUps: current.followUps.map((item) => item.id === updated.id ? updated : item),
    }))
  }

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6 p-4 sm:p-6">
      <p><a className="underline underline-offset-2" href={clientPath}>{es ? 'Volver al cliente' : 'Back to client'}</a></p>
      {error ? <div ref={errorRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive p-3 text-destructive outline-none">{error}</div> : null}

      {step === 'select' ? (
        <>
          <h1 ref={headingRef} tabIndex={-1} className="text-2xl font-semibold outline-none">{es ? 'Seguimiento de cortesía' : 'Complimentary follow-up'}</h1>
          <section aria-labelledby="followup-context-heading" className="flex flex-col gap-2 rounded-lg border border-border bg-card p-4 sm:p-6">
            <h2 id="followup-context-heading" className="text-xl font-semibold">{es ? 'Destinatario y permiso actual' : 'Recipient and current permission'}</h2>
            <p className="break-words">{context.client.displayName} · {context.client.email || (es ? 'Sin correo' : 'No email')}</p>
            <p>{context.verified ? (es ? `Verificado (${context.verificationMethod}).` : `Verified (${context.verificationMethod}).`) : (es ? 'La dirección no está verificada; no se puede programar el seguimiento.' : 'The address is not verified; the follow-up cannot be scheduled.')}</p>
            <p className="break-words">{es ? 'Permiso promocional' : 'Promotional permission'}: {consentText}</p>
            <p>{es ? 'Propósito' : 'Purpose'}: {es ? 'Correo promocional aprobado' : 'Approved promotional email'} · {es ? 'Canal' : 'Channel'}: {es ? 'Correo electrónico (Resend del espacio de trabajo)' : 'Email (workspace Resend)'}</p>
            <p>{context.settings.configured ? (context.settings.enabled ? `${es ? 'Plantilla aprobada' : 'Approved template'}: ${context.settings.template} (v${context.settings.revision})` : (es ? 'El seguimiento está desactivado en este espacio de trabajo.' : 'Follow-ups are disabled in this workspace.')) : (es ? 'No hay plantilla aprobada configurada en el espacio de trabajo.' : 'No approved template is configured in this workspace.')}</p>
             {!context.canSchedule ? <p role="status">{es ? 'Acceso de solo lectura: puedes revisar el estado, pero no programar nuevos seguimientos.' : 'Read-only access: you can review the state, but cannot schedule new follow-ups.'}</p> : null}
          </section>

          <section aria-labelledby="followup-events-heading" className="flex flex-col gap-3 rounded-lg border border-border bg-card p-4 sm:p-6">
            <h2 id="followup-events-heading" className="text-xl font-semibold">{es ? 'Asistencia de cortesía elegible' : 'Eligible complimentary attendance'}</h2>
            {context.events.length === 0 ? <p>{es ? 'No hay eventos de asistencia de cortesía elegibles.' : 'No eligible complimentary attendance events.'}</p> : (
              <fieldset className="flex flex-col gap-3">
                <legend className="sr-only">{es ? 'Elige un evento' : 'Choose an event'}</legend>
                {context.events.map((event) => {
                  const selectable = canSelect && event.canSchedule
                  return (
                    <label key={event.eventId} className={`flex min-h-11 items-start gap-3 rounded-md border border-border p-3 ${selectable ? '' : 'opacity-80'}`}>
                      <input type="radio" name="followup-event" value={event.eventId} checked={selectedEventId === event.eventId} disabled={!selectable || busy} onChange={() => { setSelectedEventId(event.eventId); setError(null) }} aria-describedby={`followup-event-${event.eventId}`} />
                      <span className="min-w-0 flex-1">
                        <span className="block font-medium break-words">{event.eventLabel || (es ? 'Sesión' : 'Session')}</span>
                        <span id={`followup-event-${event.eventId}`} className="block break-words text-sm">
                          {es ? 'Asistencia registrada' : 'Attendance recorded'}: {formatFollowUpTime(event.attendanceRecordedAt)} · {es ? 'Programado' : 'Scheduled'}: {formatFollowUpTime(event.scheduledAt)}
                          {event.existingFollowUpId ? ` · ${es ? 'Seguimiento existente' : 'Existing follow-up'}: ${followUpStatusLabel(locale, event.existingFollowUpStatus ?? 'pending')}` : ''}
                          {!selectable && event.reason && event.reason !== 'follow-up-exists' ? ` · ${followUpReasonLabel(locale, event.reason)}` : ''}
                        </span>
                      </span>
                    </label>
                  )
                })}
              </fieldset>
            )}
            <div className="flex flex-wrap gap-3">
              <button type="button" className={buttonVariants({ className: 'min-h-11' })} disabled={busy || !canSelect || !selectedEvent || !selectedEvent.canSchedule} onClick={goReview}>{es ? 'Revisar seguimiento' : 'Review follow-up'}</button>
              <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={clientPath}>{es ? 'Cancelar' : 'Cancel'}</a>
            </div>
          </section>

          <section aria-labelledby="followup-history-heading" className="flex flex-col gap-3 rounded-lg border border-border bg-card p-4 sm:p-6">
            <h2 id="followup-history-heading" className="text-xl font-semibold">{es ? 'Seguimientos de este cliente' : 'Follow-ups for this client'}</h2>
            <FollowUpList workspaceId={workspaceId} clientId={clientId} csrf={csrf} locale={locale} followUps={context.followUps} onUpdated={updateFollowUp} />
          </section>
        </>
      ) : null}

      {step === 'review' && selectedEvent ? (
        <form method="post" className="flex flex-col gap-4" onSubmit={(event) => { event.preventDefault(); void confirmSchedule() }} noValidate>
          <section aria-labelledby="followup-review-heading" className="flex flex-col gap-3 rounded-lg border border-border bg-card p-4 sm:p-6">
            <h1 id="followup-review-heading" ref={reviewHeadingRef} tabIndex={-1} className="text-2xl font-semibold outline-none">{es ? 'Revisar seguimiento' : 'Review follow-up'}</h1>
            <dl className="grid grid-cols-1 gap-3">
              <div><dt className="font-medium">{es ? 'Destinatario y dirección' : 'Recipient and address'}</dt><dd className="break-words">{context.client.displayName} · {context.client.email}</dd></div>
              <div><dt className="font-medium">{es ? 'Evento y reserva' : 'Event and booking'}</dt><dd className="break-words">{selectedEvent.eventLabel} · <a className="underline underline-offset-2" href={`/workspaces/${encodeURIComponent(String(workspaceId))}/scheduling?booking=${encodeURIComponent(selectedEvent.bookingId)}#booking-${encodeURIComponent(selectedEvent.bookingId)}`}>{selectedEvent.bookingId}</a></dd></div>
              <div><dt className="font-medium">{es ? 'Propósito' : 'Purpose'}</dt><dd>{es ? 'Correo promocional aprobado' : 'Approved promotional email'}</dd></div>
              <div><dt className="font-medium">{es ? 'Canal' : 'Channel'}</dt><dd>{es ? 'Correo electrónico mediante Resend del espacio de trabajo' : 'Email through workspace Resend'}</dd></div>
              <div><dt className="font-medium">{es ? 'Momento' : 'Timing'}</dt><dd>{es ? '24 horas después de registrar la asistencia' : '24 hours after attendance is recorded'}: {formatFollowUpTime(selectedEvent.scheduledAt)}</dd></div>
              <div><dt className="font-medium">{es ? 'Permiso actual' : 'Current permission'}</dt><dd className="break-words">{consentText}</dd></div>
              <div><dt className="font-medium">{es ? 'Verificación' : 'Verification'}</dt><dd>{context.verified ? (es ? 'Dirección verificada' : 'Address verified') : (es ? 'Dirección sin verificar' : 'Address unverified')}</dd></div>
              <div><dt className="font-medium">{es ? 'Autorización' : 'Authorization'}</dt><dd>{es ? 'Personal autorizado del espacio de trabajo; la autoridad y elegibilidad se vuelven a comprobar al enviar.' : 'Authorized workspace staff; authority and eligibility are rechecked at dispatch.'}</dd></div>
              <div><dt className="font-medium">{es ? 'Asunto aprobado exacto' : 'Exact approved subject'}</dt><dd className="break-words">{selectedEvent.previewSubject}</dd></div>
              <div><dt className="font-medium">{es ? 'Mensaje aprobado exacto' : 'Exact approved message'}</dt><dd className="whitespace-pre-wrap break-words">{selectedEvent.previewBody}</dd></div>
            </dl>
            <p>{es ? 'Al confirmar se pondrá en cola un correo mediante el proveedor Resend del espacio de trabajo. La aceptación del proveedor no confirma la entrega. El correo promocional incluye un enlace de retirada en el fragmento de la URL. Un seguimiento cancelado no se reactiva.' : 'Confirming queues one email through the workspace Resend provider. Provider acceptance does not confirm delivery. Promotional email includes an unsubscribe link in the URL fragment. A canceled follow-up is not revived.'}</p>
          </section>
          <label className="flex min-h-11 items-start gap-2" htmlFor="followup-confirm">
            <input id="followup-confirm" type="checkbox" checked={confirmed} onChange={(event) => { setConfirmed(event.target.checked); setFieldError(null) }} aria-invalid={Boolean(fieldError)} aria-describedby={fieldError ? 'followup-confirm-error' : undefined} disabled={busy} />
            <span>{es ? 'Confirmo explícitamente que este seguimiento exacto debe programarse para este destinatario por correo electrónico.' : 'I explicitly confirm this exact follow-up should be scheduled for this recipient through email.'}</span>
          </label>
          {fieldError ? <p id="followup-confirm-error" role="alert" className="text-destructive">{fieldError}</p> : null}
          <div className="flex flex-wrap gap-3">
            <button type="submit" className={buttonVariants({ className: 'min-h-11' })} disabled={busy || !context.canSchedule}>{es ? 'Confirmar seguimiento' : 'Confirm follow-up'}</button>
            <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} disabled={busy} onClick={() => { setError(null); setFieldError(null); setStep('select') }}>{es ? 'Cancelar' : 'Cancel'}</button>
          </div>
        </form>
      ) : null}

      {step === 'done' && scheduled ? (
        <section aria-labelledby="followup-result-heading" className="flex flex-col gap-3 rounded-lg border border-border bg-card p-4 sm:p-6">
           <h1 id="followup-result-heading" ref={resultHeadingRef} tabIndex={-1} className="text-2xl font-semibold outline-none">{es ? 'Seguimiento programado' : 'Follow-up scheduled'}</h1>
           <p role="status">{scheduled.status === 'pending'
             ? (es ? 'El seguimiento está pendiente; aún no se ha enviado.' : 'The follow-up is pending; it has not been sent yet.')
             : `${es ? 'Estado actual' : 'Current state'}: ${followUpStatusLabel(locale, scheduled.status)}${scheduled.reason ? ` — ${followUpReasonLabel(locale, scheduled.reason)}` : ''}`}</p>
          <FollowUpList workspaceId={workspaceId} clientId={clientId} csrf={csrf} locale={locale} followUps={context.followUps} onUpdated={updateFollowUp} />
          <p><a className={buttonVariants({ variant: 'secondary', className: 'min-h-11' })} href={clientPath}>{es ? 'Volver al cliente' : 'Back to client'}</a></p>
        </section>
      ) : null}
    </div>
  )
}

