export type AuditLocale = 'en' | 'es'

export type AuditOutcomeKey =
  | 'success'
  | 'failed'
  | 'denied'
  | 'pending'
  | 'unknown'
  | 'canceled'
  | 'stopped'

export type AuditDecisionKey =
  | 'approved'
  | 'rejected'
  | 'auto'
  | 'pending'
  | 'canceled'
  | 'superseded'

export type AuditModeKey = 'requireApproval' | 'auto' | 'unrestricted'

export const AUDIT_OUTCOME_LABELS: Record<AuditLocale, Record<AuditOutcomeKey, string>> = {
  en: {
    success: 'Successful',
    failed: 'Failed',
    denied: 'Denied',
    pending: 'Pending',
    unknown: 'Unknown',
    canceled: 'Canceled',
    stopped: 'Stopped',
  },
  es: {
    success: 'Correcto',
    failed: 'Fallido',
    denied: 'Denegado',
    pending: 'Pendiente',
    unknown: 'Desconocido',
    canceled: 'Cancelado',
    stopped: 'Detenido',
  },
}

export const AUDIT_DECISION_LABELS: Record<AuditLocale, Record<AuditDecisionKey, string>> = {
  en: {
    approved: 'Approved',
    rejected: 'Rejected',
    auto: 'Automatic',
    pending: 'Pending',
    canceled: 'Canceled',
    superseded: 'Superseded',
  },
  es: {
    approved: 'Aprobado',
    rejected: 'Rechazado',
    auto: 'Automático',
    pending: 'Pendiente',
    canceled: 'Cancelado',
    superseded: 'Reemplazado',
  },
}

export const AUDIT_MODE_LABELS: Record<AuditLocale, Record<AuditModeKey, string>> = {
  en: {
    requireApproval: 'Require approval',
    auto: 'Auto',
    unrestricted: 'Unrestricted',
  },
  es: {
    requireApproval: 'Requiere aprobación',
    auto: 'Automático',
    unrestricted: 'Sin restricciones',
  },
}

export function auditOutcomeKey(value: string): AuditOutcomeKey {
  switch (value.trim().toLowerCase()) {
    case 'success':
    case 'successful':
    case 'succeeded':
      return 'success'
    case 'failure':
    case 'failed':
      return 'failed'
    case 'denied':
      return 'denied'
    case 'pending':
    case 'awaiting_approval':
      return 'pending'
    case 'canceled':
    case 'cancelled':
      return 'canceled'
    case 'stopped':
      return 'stopped'
    case 'unknown':
    default:
      return 'unknown'
  }
}

export function auditOutcomeLabel(value: string, locale: AuditLocale): string {
  return AUDIT_OUTCOME_LABELS[locale][auditOutcomeKey(value)]
}

export function auditApprovalDecisionKey(value: string): AuditDecisionKey | '' {
  switch (value.trim().toLowerCase()) {
    case 'approve':
    case 'approved':
      return 'approved'
    case 'reject':
    case 'rejected':
      return 'rejected'
    case 'auto':
      return 'auto'
    case 'pending':
      return 'pending'
    case 'cancel':
    case 'canceled':
    case 'cancelled':
      return 'canceled'
    case 'supersede':
    case 'superseded':
      return 'superseded'
    default:
      return ''
  }
}

export function auditApprovalDecisionLabel(value: string, locale: AuditLocale): string {
  const key = auditApprovalDecisionKey(value)
  return key === '' ? '' : AUDIT_DECISION_LABELS[locale][key]
}

export function auditModeKey(value: string): AuditModeKey | '' {
  switch (value.trim().toLowerCase()) {
    case 'require_approval':
      return 'requireApproval'
    case 'auto':
      return 'auto'
    case 'unrestricted':
      return 'unrestricted'
    default:
      return ''
  }
}

export function auditModeLabel(value: string, locale: AuditLocale): string {
  const key = auditModeKey(value)
  return key === '' ? '' : AUDIT_MODE_LABELS[locale][key]
}

export function isAIAuditEvent(event: { aiAction?: boolean; eventType: string }): boolean {
  return event.aiAction === true || event.eventType.startsWith('assistant.')
}

export function auditOperation(event: { operation?: string; action: string }): string {
  const operation = event.operation?.trim() ?? ''
  return operation !== '' ? operation : event.action
}
