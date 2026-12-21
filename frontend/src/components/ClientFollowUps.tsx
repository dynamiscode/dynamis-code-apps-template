import { useEffect, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { buttonVariants } from './ui/button'
import { cancelFollowUp, type FollowUp, type FollowUpContext } from '../server/follow-ups'

export const FOLLOW_UP_STATUS_LABELS = {
  en: {
    pending: 'Pending — scheduled, not sent yet',
    accepted: 'Provider accepted — not yet delivered',
    delivered: 'Delivered to mail server — does not confirm reading',
    failed: 'Failed',
    unknown: 'Delivery unknown',
    suppressed: 'Suppressed — not sent',
    canceled: 'Canceled — not sent',
    reconciliation: 'Needs reconciliation',
  },
  es: {
    pending: 'Pendiente — programado, aún no enviado',
    accepted: 'Aceptado por el proveedor — aún no entregado',
    delivered: 'Entregado al servidor de correo — no confirma lectura',
    failed: 'Falló',
    unknown: 'Resultado de entrega desconocido',
    suppressed: 'Suprimido — no enviado',
    canceled: 'Cancelado — no enviado',
    reconciliation: 'Requiere reconciliación',
  },
} as const

const REASONS = {
  en: {
    withdrawn: 'Promotional permission was withdrawn before sending.',
    'consent-withdrawn': 'Promotional permission was withdrawn before sending.',
    'consent-missing': 'No current promotional permission is recorded.',
    'email-unverified': 'The email address is not verified.',
    'address-mismatch': 'The recipient address changed before sending.',
    'address-changed': 'The recipient address changed before sending.',
    'address-changed-after-grant': 'The address changed after permission was recorded.',
    'client-archived': 'The client is archived.',
    'authority-revoked': 'The scheduling staff member no longer has authority to send.',
    'provider-unavailable': 'The workspace Resend configuration is unavailable.',
    'provider-unsupported': 'The configured provider does not support idempotent dispatch.',
    'provider-rejected': 'The provider rejected the message.',
    'provider-outcome-unknown': 'The provider outcome is unknown. Retry is limited to 24 hours.',
    'retry-window-expired': 'The outcome is ambiguous after 24 hours; manual reconciliation is required.',
    'request-changed': 'The approved content changed from the pending request; manual reconciliation is required.',
    'template-unavailable': 'The approved template is unavailable.',
    'withdrawal-link-unavailable': 'The withdrawal link could not be created.',
    'attempts-exhausted': 'Attempts were exhausted.',
    'lease-lost': 'Another worker claimed the job.',
    'follow-up-unavailable': 'The approved follow-up is unavailable.',
    'reconciled-not-sent': 'Staff confirmed with the provider that the message was not sent.',
    'follow-ups-disabled': 'Follow-up delivery was disabled.',
    'template-changed': 'The approved template changed before sending.',
    'attendance-changed': 'Attendance changed or was corrected.',
    'booking-canceled': 'The booking was canceled.',
    'booking-changed': 'The booking or session changed.',
    'source-unavailable': 'The related session record is unavailable.',
    'courtesy-ineligible': 'The complimentary attendance event is no longer eligible.',
    'canceled-by-staff': 'An authorized staff member canceled this follow-up.',
    'settings-missing': 'The workspace has no approved follow-up template.',
  },
  es: {
    withdrawn: 'El permiso promocional se retiró antes del envío.',
    'consent-withdrawn': 'El permiso promocional se retiró antes del envío.',
    'consent-missing': 'No hay permiso promocional vigente registrado.',
    'email-unverified': 'La dirección de correo no está verificada.',
    'address-mismatch': 'La dirección del destinatario cambió antes del envío.',
    'address-changed': 'La dirección del destinatario cambió antes del envío.',
    'address-changed-after-grant': 'La dirección cambió después de registrar el permiso.',
    'client-archived': 'El cliente está archivado.',
    'authority-revoked': 'El miembro del personal ya no tiene autoridad para enviar.',
    'provider-unavailable': 'La configuración de Resend del espacio de trabajo no está disponible.',
    'provider-unsupported': 'El proveedor configurado no admite envíos idempotentes.',
    'provider-rejected': 'El proveedor rechazó el mensaje.',
    'provider-outcome-unknown': 'El resultado del proveedor es desconocido. Solo se reintenta dentro de 24 horas.',
    'retry-window-expired': 'El resultado es ambiguo después de 24 horas; requiere reconciliación manual.',
    'request-changed': 'El contenido aprobado cambió respecto al envío pendiente; requiere reconciliación manual.',
    'template-unavailable': 'La plantilla aprobada no está disponible.',
    'withdrawal-link-unavailable': 'No se pudo crear el enlace de retirada.',
    'attempts-exhausted': 'Se agotaron los intentos.',
    'lease-lost': 'Otro proceso reclamó el trabajo.',
    'follow-up-unavailable': 'El seguimiento aprobado no está disponible.',
    'reconciled-not-sent': 'El personal confirmó con el proveedor que el mensaje no se envió.',
    'follow-ups-disabled': 'La entrega de seguimientos fue desactivada.',
    'template-changed': 'La plantilla aprobada cambió antes del envío.',
    'attendance-changed': 'La asistencia cambió o fue corregida.',
    'booking-canceled': 'La reserva fue cancelada.',
    'booking-changed': 'La reserva o la sesión cambió.',
    'source-unavailable': 'El registro de sesión relacionado no está disponible.',
    'courtesy-ineligible': 'El evento de asistencia de cortesía ya no es elegible.',
    'canceled-by-staff': 'Un miembro autorizado del personal canceló este seguimiento.',
    'settings-missing': 'El espacio de trabajo no tiene una plantilla aprobada de seguimiento.',
  },
} as const

export function followUpStatusLabel(locale: 'en' | 'es', status: string): string {
  return (FOLLOW_UP_STATUS_LABELS[locale] as Record<string, string>)[status] ?? status
}

export function followUpReasonLabel(locale: 'en' | 'es', reason: string): string {
  return (REASONS[locale] as Record<string, string>)[reason] ?? reason
}

export function formatFollowUpTime(value: string | null | undefined): string {
  if (!value) return ''
  return value.replace('T', ' ').replace(/\.\d+Z$/, ' UTC').replace(/Z$/, ' UTC')
}

export function FollowUpList({ workspaceId, clientId, csrf, locale, followUps, onUpdated }: {
  workspaceId: number; clientId: string; csrf: string; locale: 'en' | 'es'
  followUps: FollowUp[]; onUpdated?: (updated: FollowUp) => void
}) {
  const es = locale === 'es'
  const queryClient = useQueryClient()
  const [confirming, setConfirming] = useState<string | null>(null)
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  const confirmRef = useRef<HTMLButtonElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (confirming) confirmRef.current?.focus() }, [confirming])

  async function cancel(item: FollowUp) {
    setBusy(item.id)
    setError(null)
    try {
      const outcome = await cancelFollowUp({ data: { workspaceId, clientId, followUpId: item.id, csrf } })
      if (outcome.status === 'signed-out') {
        window.location.assign(`/login?return_to=${encodeURIComponent(window.location.pathname)}`)
        return
      }
      if (outcome.status === 'problem') {
        const labels: Record<string, string> = es ? {
          'followup-not-cancelable': 'Este seguimiento ya no se puede cancelar.',
          'followup-unavailable': 'La entrega de seguimientos no está disponible en este momento.',
          'followup-failed': 'No se pudo cancelar el seguimiento. Inténtalo de nuevo.',
        } : {
          'followup-not-cancelable': 'This follow-up can no longer be canceled.',
          'followup-unavailable': 'Follow-up delivery is unavailable right now.',
          'followup-failed': 'The follow-up could not be canceled. Try again.',
        }
        setError(labels[outcome.code] ?? outcome.detail)
        return
      }
      setConfirming(null)
      if (onUpdated) onUpdated(outcome.followUp)
      await queryClient.invalidateQueries({ queryKey: ['client-detail', { workspaceId, clientId }] })
    } catch {
      setError(es ? 'No se pudo cancelar el seguimiento. Inténtalo de nuevo.' : 'The follow-up could not be canceled. Try again.')
    } finally {
      setBusy(null)
    }
  }

  if (followUps.length === 0) {
    return <p>{es ? 'Aún no hay seguimientos registrados.' : 'No follow-ups recorded yet.'}</p>
  }
  const base = `/workspaces/${encodeURIComponent(String(workspaceId))}`
  return (
    <div className="flex flex-col gap-3">
      {error ? <div ref={errorRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive p-3 text-destructive outline-none">{error}</div> : null}
      <ol className="flex flex-col gap-4">
        {followUps.map((item) => (
          <li key={item.id} className="flex flex-col gap-2 border-t pt-3">
            <p className="font-medium break-words">{item.subject}</p>
            <p role={item.status === 'suppressed' || item.status === 'failed' || item.status === 'unknown' ? 'status' : undefined}>
              {followUpStatusLabel(locale, item.status)}
              {item.reason ? ` — ${followUpReasonLabel(locale, item.reason)}` : ''}
            </p>
            <p className="break-words text-sm">
              {es ? 'Propósito' : 'Purpose'}: {item.purpose === 'promotional' ? (es ? 'Promocional' : 'Promotional') : item.purpose}
              {' · '}{es ? 'Canal' : 'Channel'}: {es ? 'Correo electrónico' : 'Email'}
              {' · '}{es ? 'Programado' : 'Scheduled'}: {formatFollowUpTime(item.scheduledAt)}
            </p>
            <p className="break-words text-sm">
              {es ? 'Destinatario' : 'Recipient'}: {item.recipientAddress}
              {' · '}{es ? 'Plantilla' : 'Template'}: {item.template} (v{item.templateRevision})
            </p>
            <p className="break-words text-sm">
              <a className="underline underline-offset-2" href={`${base}/scheduling?booking=${encodeURIComponent(item.bookingId)}#booking-${encodeURIComponent(item.bookingId)}`}>
                {item.eventLabel || (es ? 'Reserva relacionada' : 'Related booking')}
              </a>
              {' · '}{es ? 'Intentos' : 'Attempts'}: {item.attemptCount}
            </p>
            <details>
              <summary className="min-h-11 cursor-pointer">{es ? 'Ver mensaje aprobado' : 'View approved message'}</summary>
              <p className="whitespace-pre-wrap break-words">{item.body}</p>
            </details>
            {item.canCancel && confirming !== item.id ? (
              <div>
                <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} disabled={busy !== null} onClick={() => setConfirming(item.id)}>
                  {es ? 'Cancelar seguimiento' : 'Cancel follow-up'}
                </button>
              </div>
            ) : null}
            {item.canCancel && confirming === item.id ? (
              <div role="alertdialog" aria-labelledby={`followup-cancel-${item.id}`} aria-describedby={`followup-cancel-body-${item.id}`} className="flex flex-col gap-2 rounded-md border border-border p-3">
                <p id={`followup-cancel-${item.id}`} className="font-semibold">{es ? '¿Cancelar este seguimiento pendiente?' : 'Cancel this pending follow-up?'}</p>
                <p id={`followup-cancel-body-${item.id}`}>{es ? 'No se enviará y no se puede reactivar para este evento.' : 'It will not be sent and cannot be revived for this event.'}</p>
                <div className="flex flex-wrap gap-2">
                  <button ref={confirmRef} type="button" className={buttonVariants({ variant: 'destructive', className: 'min-h-11' })} disabled={busy !== null} onClick={() => void cancel(item)}>
                    {es ? 'Confirmar cancelación' : 'Confirm cancellation'}
                  </button>
                  <button type="button" className={buttonVariants({ variant: 'secondary', className: 'min-h-11' })} disabled={busy !== null} onClick={() => setConfirming(null)}>
                    {es ? 'Conservar seguimiento' : 'Keep follow-up'}
                  </button>
                </div>
              </div>
            ) : null}
          </li>
        ))}
      </ol>
    </div>
  )
}

export function ClientFollowUpsSection({ workspaceId, clientId, csrf, locale, context, unavailable, onUpdated }: {
  workspaceId: number; clientId: string; csrf: string; locale: 'en' | 'es'
  context: FollowUpContext | null; unavailable: boolean; onUpdated?: (updated: FollowUp) => void
}) {
  const es = locale === 'es'
  const pagePath = `/workspaces/${encodeURIComponent(String(workspaceId))}/clients/${encodeURIComponent(clientId)}/follow-ups`
  return (
    <section aria-labelledby="follow-ups-heading" className="flex flex-col gap-3 rounded-lg border border-border bg-card p-6 shadow-card">
      <h2 id="follow-ups-heading" className="text-xl font-bold">{es ? 'Seguimiento de cortesía' : 'Complimentary follow-up'}</h2>
      {unavailable || !context ? (
        <p role="status">{es ? 'El seguimiento de cortesía no está disponible.' : 'Complimentary follow-up is unavailable.'}</p>
      ) : (
        <>
          <p>
            {es
              ? 'Un correo promocional aprobado, 24 horas después de registrar la asistencia de cortesía, solo con destinatario verificado y permiso promocional vigente.'
              : 'One approved promotional email 24 hours after complimentary attendance is recorded, only with a verified address and current promotional permission.'}
          </p>
          <dl className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            <div><dt className="font-medium">{es ? 'Correo y verificación' : 'Email and verification'}</dt><dd>{context.client.email || (es ? 'Sin correo' : 'No email')} · {context.verified ? (es ? 'Verificado' : 'Verified') : (es ? 'Sin verificar' : 'Unverified')}</dd></div>
            <div><dt className="font-medium">{es ? 'Permiso promocional' : 'Promotional permission'}</dt><dd>{context.consent ? (context.consent.decision === 'granted' ? (es ? 'Permiso registrado' : 'Permission recorded') : (es ? 'Retirado' : 'Withdrawn')) : (es ? 'Sin registrar' : 'Not recorded')}</dd></div>
            <div><dt className="font-medium">{es ? 'Plantilla aprobada' : 'Approved template'}</dt><dd>{context.settings.configured ? (context.settings.enabled ? `${context.settings.template} (v${context.settings.revision})` : (es ? 'Desactivada' : 'Disabled')) : (es ? 'No configurada' : 'Not configured')}</dd></div>
            <div><dt className="font-medium">{es ? 'Estado actual' : 'Current state'}</dt><dd>{context.eligible ? (es ? 'Elegible' : 'Eligible') : (es ? 'No elegible' : 'Not eligible')}{context.eligibilityReason ? ` — ${followUpReasonLabel(locale, context.eligibilityReason)}` : ''}</dd></div>
          </dl>
          <FollowUpList workspaceId={workspaceId} clientId={clientId} csrf={csrf} locale={locale} followUps={context.followUps} onUpdated={onUpdated} />
          <p><a className={buttonVariants({ variant: 'secondary', className: 'min-h-11' })} href={pagePath}>{context.canSchedule ? (es ? 'Revisar y programar seguimiento' : 'Review and schedule follow-up') : (es ? 'Ver seguimientos' : 'View follow-ups')}</a></p>
        </>
      )}
    </section>
  )
}
