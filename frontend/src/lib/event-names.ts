const eventNames = new Map<string, { en: string; es: string }>([
  ['webhooks_list', { en: 'View webhooks', es: 'Consultar webhooks' }],
  ['webhook_deliveries_list', { en: 'View delivery history', es: 'Consultar historial de entregas' }],
  ['workspace_audit_list', { en: 'View audit history', es: 'Consultar historial de auditoría' }],
  ['client.created', { en: 'Create client', es: 'Crear cliente' }],
  ['client.updated', { en: 'Update client', es: 'Actualizar cliente' }],
  ['engagement.created', { en: 'Create engagement', es: 'Crear gestión' }],
  ['engagement.assignee_updated', { en: 'Change assignee', es: 'Cambiar responsable' }],
  ['file.uploaded', { en: 'Upload file', es: 'Subir archivo' }],
  ['invitation.created', { en: 'Create invitation', es: 'Crear invitación' }],
  ['session.created', { en: 'Start session', es: 'Iniciar sesión' }],
  ['transactions.entry.created', { en: 'Record transaction', es: 'Registrar movimiento' }],
])

export function eventName(code: string, locale: 'en' | 'es') {
  return eventNames.get(code)?.[locale]
}
