const STATUS_LABELS: Record<string, { en: string; es: string }> = {
  pending: { en: 'Pending', es: 'Pendiente' },
  suppressed: { en: 'Suppressed', es: 'Suprimido' },
  accepted: { en: 'Accepted by provider (delivery not confirmed)', es: 'Aceptado por el proveedor (entrega no confirmada)' },
  delivered: { en: 'Delivered (not proof of reading)', es: 'Entregado (no prueba de lectura)' },
  failed: { en: 'Failed', es: 'Fallido' },
  unknown: { en: 'Unknown outcome', es: 'Resultado desconocido' },
}

const REASON_LABELS: Record<string, { en: string; es: string }> = {
  'receivable-paid': { en: 'Receivable paid', es: 'Cuenta pagada' },
  'receivable-canceled': { en: 'Receivable canceled', es: 'Cuenta cancelada' },
  'consent-withdrawn': { en: 'Operational communication withdrawal recorded', es: 'Retirada de comunicación operativa registrada' },
  'consent-missing': { en: 'No approved operational lawful basis', es: 'Sin base legal operativa aprobada' },
  'email-unverified': { en: 'Email address not verified', es: 'Correo no verificado' },
  'address-mismatch': { en: 'Address changed', es: 'Dirección cambiada' },
  'address-changed': { en: 'Address changed', es: 'Dirección cambiada' },
  'address-changed-after-grant': { en: 'Address changed after permission', es: 'Dirección cambiada tras el permiso' },
  'client-archived': { en: 'Client archived', es: 'Cliente archivado' },
  'reminders-disabled': { en: 'Reminders disabled', es: 'Recordatorios desactivados' },
  'reminder-settings-required': { en: 'Template and lawful basis not approved', es: 'Plantilla y base legal no aprobadas' },
  'no-due-date': { en: 'No due date', es: 'Sin vencimiento' },
  'balance-unavailable': { en: 'Outstanding balance unavailable', es: 'Saldo pendiente no disponible' },
  'due-date-changed': { en: 'Due date changed', es: 'Vencimiento cambiado' },
  'not-overdue': { en: 'Not overdue', es: 'No vencida' },
  'provider-unavailable': { en: 'Resend delivery unavailable', es: 'Entrega de Resend no disponible' },
  'provider-rejected': { en: 'Provider rejected', es: 'Rechazado por el proveedor' },
  'provider-outcome-unknown': { en: 'Provider outcome unknown', es: 'Resultado del proveedor desconocido' },
  'reconciled-not-sent': { en: 'Reconciled as not sent', es: 'Conciliado como no enviado' },
  'reconciliation-required': { en: 'Manual reconciliation required', es: 'Requiere conciliación manual' },
}

export interface ClientReceivableReminder {
  receivableId: string
  status: string
  reason: string
  eligible: boolean
  eligibilityReason: string
  dueOn: string
  scheduledFor?: string | null
  attemptCount: number
  reconciliationRequired: boolean
}

export function ClientReceivableReminders({ workspaceId, reminders, locale, clientList }: {
  clientList?: string
  workspaceId: number | string
  reminders: ClientReceivableReminder[]
  locale: string
}) {
  if (reminders.length === 0) return null
  const t = (en: string, es: string) => locale === 'es' ? es : en
  const label = (labels: Record<string, { en: string; es: string }>, code: string) => {
    const entry = labels[code]
    return entry ? (locale === 'es' ? entry.es : entry.en) : code
  }
  return (
    <section aria-labelledby="receivable-reminders-heading" className="flex flex-col gap-3 rounded-lg border border-border bg-card p-4 shadow-card sm:p-6">
      <h2 id="receivable-reminders-heading" className="text-xl font-bold">{t('Receivable reminders', 'Recordatorios de cuentas por cobrar')}</h2>
      <p className="text-sm text-muted-foreground">{t('Automatic overdue reminders use the approved template and lawful basis. Accepted does not confirm delivery or reading.', 'Los recordatorios automáticos de vencimiento usan la plantilla y base legal aprobadas. Aceptado no confirma entrega ni lectura.')}</p>
      <ul className="flex flex-col gap-3">
        {reminders.map((reminder) => (
          <li key={reminder.receivableId} className="border-t pt-3 text-sm">
            <a className="font-medium underline underline-offset-2" href={`/workspaces/${encodeURIComponent(String(workspaceId))}/finance/receivables/${encodeURIComponent(reminder.receivableId)}${clientList ? `?${new URLSearchParams({ clientList })}` : ''}`}>
              {t('Receivable', 'Cuenta por cobrar')} {reminder.receivableId}
            </a>
            <p>{t('Due date', 'Vencimiento')}: {reminder.dueOn || t('None', 'Sin fecha')} · {label(STATUS_LABELS, reminder.status || 'not-scheduled')}</p>
            {reminder.reason ? <p>{t('Reason', 'Motivo')}: {label(REASON_LABELS, reminder.reason)}</p> : null}
            {reminder.reconciliationRequired ? <p role="status">{t('Manual reconciliation is required on the receivable.', 'Se requiere conciliación manual en la cuenta por cobrar.')}</p> : null}
          </li>
        ))}
      </ul>
    </section>
  )
}
