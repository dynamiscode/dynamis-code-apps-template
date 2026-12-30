import { useEffect, useRef, useState } from 'react'
import { Alert } from './ui/alert'
import { buttonVariants } from './ui/button'
import { Textarea } from './ui/textarea'
import { reconcileReceivableReminder, type ReceivableReminderView } from '../server/receivable-reminders'

const STATUS_LABELS: Record<string, { en: string; es: string }> = {
  pending: { en: 'Pending', es: 'Pendiente' },
  suppressed: { en: 'Suppressed', es: 'Suprimido' },
  accepted: { en: 'Accepted by the email provider (delivery is not confirmed)', es: 'Aceptado por el proveedor de correo (no se confirma la entrega)' },
  delivered: { en: 'Delivered to the recipient mail server (not proof of reading)', es: 'Entregado al servidor de correo del destinatario (no prueba de lectura)' },
  failed: { en: 'Failed', es: 'Fallido' },
  unknown: { en: 'Unknown outcome — reconciliation may be required', es: 'Resultado desconocido — puede requerir conciliación' },
}

const REASON_LABELS: Record<string, { en: string; es: string }> = {
  'receivable-paid': { en: 'The receivable is paid.', es: 'La cuenta por cobrar está pagada.' },
  'receivable-canceled': { en: 'The receivable was canceled.', es: 'La cuenta por cobrar fue cancelada.' },
  'receivable-unavailable': { en: 'The receivable is no longer available.', es: 'La cuenta por cobrar ya no está disponible.' },
  'consent-withdrawn': { en: 'An operational communication withdrawal is recorded.', es: 'Hay una retirada de comunicación operativa registrada.' },
  'consent-missing': { en: 'No approved operational lawful basis is recorded.', es: 'No hay base legal operativa aprobada registrada.' },
  'grant-unconfirmed': { en: 'Explicit permission is unconfirmed. Check operational settings.', es: 'Permiso explícito sin confirmar. Revisa la configuración operativa.' },
  'email-unverified': { en: 'The recipient address is not verified.', es: 'La dirección del destinatario no está verificada.' },
  'address-mismatch': { en: 'The recipient address changed.', es: 'La dirección del destinatario cambió.' },
  'address-changed': { en: 'The recipient address changed.', es: 'La dirección del destinatario cambió.' },
  'address-changed-after-grant': { en: 'The address changed after permission was recorded.', es: 'La dirección cambió después de registrar el permiso.' },
  'client-archived': { en: 'The client is archived.', es: 'El cliente está archivado.' },
  'provider-unavailable': { en: 'Workspace Resend delivery is unavailable.', es: 'La entrega de Resend del espacio no está disponible.' },
  'provider-rejected': { en: 'The provider rejected the message.', es: 'El proveedor rechazó el mensaje.' },
  'provider-outcome-unknown': { en: 'The provider outcome is unknown.', es: 'Se desconoce el resultado del proveedor.' },
  'reminders-disabled': { en: 'Automatic receivable reminders are disabled.', es: 'Los recordatorios automáticos están desactivados.' },
  'reminder-settings-required': { en: 'An owner or administrator must approve the template and lawful basis.', es: 'Un propietario o administrador debe aprobar la plantilla y la base legal.' },
  'no-due-date': { en: 'The receivable has no due date.', es: 'La cuenta por cobrar no tiene vencimiento.' },
  'balance-unavailable': { en: 'The current outstanding balance cannot be verified safely.', es: 'El saldo pendiente actual no se puede verificar con seguridad.' },
  'due-date-changed': { en: 'The due date changed after scheduling.', es: 'El vencimiento cambió después de programar el recordatorio.' },
  'due-date-missing': { en: 'The receivable has no due date.', es: 'La cuenta por cobrar no tiene vencimiento.' },
  'not-overdue': { en: 'The receivable is not overdue yet.', es: 'La cuenta por cobrar aún no está vencida.' },
  'authority-revoked': { en: 'The approving authority is no longer valid.', es: 'La autoridad aprobadora ya no es válida.' },
  'feature-unavailable': { en: 'Finance, transactions, or clients is unavailable.', es: 'Finanzas, transacciones o clientes no está disponible.' },
  'template-invalid': { en: 'The approved template cannot be rendered safely.', es: 'La plantilla aprobada no se puede renderizar con seguridad.' },
  'settings-invalid': { en: 'The approved template or lawful basis is incomplete.', es: 'La plantilla aprobada o la base legal está incompleta.' },
  'reconciled-not-sent': { en: 'Reconciled as not sent.', es: 'Conciliado como no enviado.' },
  'reconciliation-required': { en: 'The provider outcome is ambiguous and requires manual reconciliation.', es: 'El resultado del proveedor es ambiguo y requiere conciliación manual.' },
}

function labelFor(labels: Record<string, { en: string; es: string }>, code: string, locale: string, fallback: string) {
  const entry = labels[code]
  if (entry) return locale === 'es' ? entry.es : entry.en
  return code || fallback
}

export function ReceivableReminderSection({ clientQuery, workspaceId, receivableId, reminder: initial, csrf, locale }: {
  clientQuery: string
  workspaceId: string
  receivableId: string
  reminder: ReceivableReminderView | null | undefined
  csrf: string | undefined
  locale: string
}) {
  const t = (en: string, es: string) => locale === 'es' ? es : en
  const [reminder, setReminder] = useState<ReceivableReminderView | null>(initial ?? null)
  const [note, setNote] = useState('')
  const [confirmed, setConfirmed] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  if (!reminder) return null
  const statusText = reminder.status ? labelFor(STATUS_LABELS, reminder.status, locale, t('Status unavailable', 'Estado no disponible')) : t('Not scheduled', 'No programado')
  const reasonText = reminder.reason ? labelFor(REASON_LABELS, reminder.reason, locale, reminder.reason) : ''
  const eligibilityText = reminder.eligible ? t('Document eligible', 'Documento elegible') : labelFor(REASON_LABELS, reminder.eligibilityReason, locale, t('Not eligible', 'No elegible'))
  const timeZone = reminder.status === 'pending' && reminder.scheduledFor ? `${reminder.scheduledFor.replace('T', ' ').replace(/Z$/, ' UTC')}` : ''
  async function reconcile() {
    setError(null)
    setSaved(false)
    if (!confirmed || !note.trim()) {
      setError(t('Confirm that you checked the provider and enter a short note.', 'Confirma que revisaste el proveedor y escribe una nota breve.'))
      return
    }
    if (!csrf) {
      setError(t('Your session could not be verified. Refresh and sign in again.', 'No se pudo verificar tu sesión. Actualiza e inicia sesión de nuevo.'))
      return
    }
    setBusy(true)
    try {
      const result = await reconcileReceivableReminder({
        data: { workspaceId: Number(workspaceId), receivableId, csrf, note: note.trim(), confirmed },
      })
      if (result.status >= 200 && result.status < 300 && result.reminder) {
        setReminder(result.reminder)
        setSaved(true)
        setNote('')
        setConfirmed(false)
        return
      }
      if (result.status === 409) setError(t('This reminder cannot be reconciled now. Reload the receivable and check its status.', 'Este recordatorio no se puede conciliar ahora. Recarga la cuenta por cobrar y revisa su estado.'))
      else if (result.status === 403) setError(t('You do not have permission to reconcile this reminder.', 'No tienes permiso para conciliar este recordatorio.'))
      else if (result.status === 422) setError(t('Enter a note of up to 1,000 characters and confirm the reconciliation.', 'Escribe una nota de hasta 1.000 caracteres y confirma la conciliación.'))
      else setError(result.problem?.detail ?? t('Unable to reconcile this reminder.', 'No se pudo conciliar este recordatorio.'))
    } catch {
      setError(t('Unable to reconcile this reminder. Try again.', 'No se pudo conciliar este recordatorio. Inténtalo de nuevo.'))
    } finally {
      setBusy(false)
    }
  }
  return (
    <section aria-labelledby="receivable-reminder-heading" className="flex flex-col gap-3 rounded-lg border border-border bg-card p-4 shadow-card sm:p-6">
      <h2 id="receivable-reminder-heading" className="text-xl font-bold">{t('Overdue reminder', 'Recordatorio de vencimiento')}</h2>
      <a className="underline" href={`/workspaces/${encodeURIComponent(workspaceId)}/settings/receivable-reminders`}>{t('Reminder settings','Configurar recordatorios')}</a>
      <a className="underline" href={`/workspaces/${encodeURIComponent(workspaceId)}/clients/${reminder.clientId}${clientQuery}`}>{t('Review recipient and permission in client profile','Revisar destinatario y permiso en la ficha del cliente')}</a>
      <p>{t('One operational email can remind the client after the due date using the approved template and lawful basis. It is not a payment request or a charge.', 'Un correo operativo puede recordar al cliente después del vencimiento usando la plantilla y base legal aprobadas. No es una solicitud de pago ni un cargo.')}</p>
      <dl className="grid grid-cols-1 gap-2 text-sm sm:grid-cols-2">
        <div><dt className="text-muted-foreground">{t('Reminder status', 'Estado del recordatorio')}</dt><dd>{statusText}</dd></div>
        <div><dt className="text-muted-foreground">{t('Eligibility', 'Elegibilidad')}</dt><dd>{eligibilityText}</dd></div>
        {reminder.dueOn ? <div><dt className="text-muted-foreground">{t('Due date', 'Vencimiento')}</dt><dd>{reminder.dueOn}</dd></div> : null}
        {reminder.eligible && reminder.status === 'pending' && <div><dt>{t('Recipient','Destinatario')}</dt><dd>{reminder.recipient || labelFor(REASON_LABELS,reminder.recipientReason||'',locale,t('Recipient unavailable','Destinatario no disponible'))}</dd></div>}
        {timeZone ? <div><dt className="text-muted-foreground">{t('Scheduled check', 'Comprobación programada')}</dt><dd>{timeZone}</dd></div> : null}
        {reminder.attemptCount > 0 ? <div><dt className="text-muted-foreground">{t('Attempts', 'Intentos')}</dt><dd>{reminder.attemptCount}</dd></div> : null}
        {reminder.lastAttemptAt&&<div><dt>{t('Last attempt','Último intento')}</dt><dd>{reminder.lastAttemptAt}</dd></div>}
        {reminder.completedAt&&<div><dt>{t('Completed','Finalizado')}</dt><dd>{reminder.completedAt}</dd></div>}
      </dl>
      {reasonText ? <p role="status">{t('Reason', 'Motivo')}: {reasonText}</p> : null}
      {reminder.reconciliationNote ? <p>{t('Reconciliation note', 'Nota de conciliación')}: {reminder.reconciliationNote}</p> : null}
      {reminder.status === 'unknown' ? <p role="status">{t('An ambiguous provider outcome needs manual reconciliation before being treated as sent or not sent.', 'Un resultado ambiguo del proveedor requiere conciliación manual antes de considerarlo enviado o no enviado.')}</p> : null}
      {saved ? <Alert variant="success" role="status"><span>{t('Reconciliation recorded as not sent.', 'Conciliación registrada como no enviada.')}</span></Alert> : null}
      {error ? <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="outline-none"><span>{error}</span></Alert> : null}
      {reminder.reconciliationRequired && reminder.canReconcile && csrf ? (
        <form className="flex max-w-xl flex-col gap-3" onSubmit={(event) => { event.preventDefault(); void reconcile() }} aria-busy={busy}>
          <div>
            <label htmlFor="reminder-reconcile-note" className="block font-medium">{t('Reconciliation note', 'Nota de conciliación')}</label>
            <Textarea
              id="reminder-reconcile-note"
              name="note"
              rows={3}
              maxLength={1000}
              value={note}
              disabled={busy}
              aria-describedby="reminder-reconcile-help"
              onChange={(event) => setNote(event.target.value)}
              className="mt-1"
            />
            <p id="reminder-reconcile-help" className="mt-1 text-sm text-muted-foreground">{t('Record what you checked with the provider. The note is audited and exported without credentials.', 'Registra lo que comprobaste con el proveedor. La nota se audita y exporta sin credenciales.')}</p>
          </div>
          <label className="flex min-h-11 items-center gap-2 text-sm" htmlFor="reminder-reconcile-confirm">
            <input id="reminder-reconcile-confirm" type="checkbox" checked={confirmed} disabled={busy} onChange={(event) => setConfirmed(event.target.checked)} />
            <span>{t('I checked the provider and confirm this ambiguous reminder was not sent.', 'Comprobé el proveedor y confirmo que este recordatorio ambiguo no se envió.')}</span>
          </label>
          <button type="submit" disabled={busy} className={buttonVariants({ variant: 'secondary', className: 'min-h-11 w-full sm:w-auto' })}>
            {busy ? t('Saving…', 'Guardando…') : t('Record reconciliation', 'Registrar conciliación')}
          </button>
        </form>
      ) : null}
      {reminder.reconciliationRequired && !reminder.canReconcile ? <p role="status">{t('Only an owner or administrator can record manual reconciliation.', 'Solo un propietario o administrador puede registrar la conciliación manual.')}</p> : null}
    </section>
  )
}
