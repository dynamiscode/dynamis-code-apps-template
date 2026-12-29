export type AssistantRetentionLocale = 'en' | 'es'

export type AssistantRetentionCopy = {
  descriptionSuffix: string
  pendingTitle: string
  pendingHint: string
  deleteBody: string
  deleteActiveRun: string
  deleteInactiveRun: string
  deletePendingBody: string
  deleteStorageNote: string
  deletePendingNotice: string
}

const COPY: Record<AssistantRetentionLocale, AssistantRetentionCopy> = {
  en: {
    descriptionSuffix: 'Conversations are deleted after 90 days without user or assistant activity; a pending approval alone does not reset that clock.',
    pendingTitle: 'Conversation pending deletion',
    pendingHint: 'Inaccessible while deletion awaits cancellation or reconciliation.',
    deleteBody: 'Delete "{title}"? It becomes inaccessible immediately and cannot be undone. Conversations expire after 90 days without user or assistant activity; a pending approval alone does not reset that clock.',
    deleteActiveRun: 'Active work is canceled first. Removing conversation content from the active database waits until cancellation is confirmed or reconciled; until then the conversation stays Deletion pending.',
    deleteInactiveRun: 'Removing conversation content from the active database may wait until any active run is canceled or reconciled; until then the conversation stays Deletion pending.',
    deletePendingBody: 'Deletion for this conversation is still pending reconciliation. The conversation remains inaccessible. Retry to finish removing it once cancellation and unresolved outcomes are confirmed.',
    deleteStorageNote: 'Deleting a conversation does not immediately erase encrypted backups, provider logs, or legal-hold copies. Those follow the deployment retention policy.',
    deletePendingNotice: 'Deletion pending. The conversation is inaccessible and stays listed for retry until cancellation and unresolved outcomes are reconciled.',
  },
  es: {
    descriptionSuffix: 'Las conversaciones se eliminan tras 90 días sin actividad del usuario o del asistente; una aprobación pendiente por sí sola no reinicia ese plazo.',
    pendingTitle: 'Conversación con eliminación pendiente',
    pendingHint: 'Inaccesible mientras la eliminación espera la cancelación o reconciliación.',
    deleteBody: '¿Eliminar "{title}"? Queda inaccesible de inmediato y no se puede deshacer. Las conversaciones caducan tras 90 días sin actividad del usuario o del asistente; una aprobación pendiente por sí sola no reinicia ese plazo.',
    deleteActiveRun: 'El trabajo activo se cancela primero. Quitar el contenido de la conversación de la base de datos activa espera a que se confirme o reconcilie la cancelación; hasta entonces la conversación sigue con eliminación pendiente.',
    deleteInactiveRun: 'Quitar el contenido de la conversación de la base de datos activa puede esperar a que se cancele o reconcilie cualquier ejecución activa; hasta entonces la conversación sigue con eliminación pendiente.',
    deletePendingBody: 'La eliminación de esta conversación sigue pendiente de reconciliación. La conversación permanece inaccesible. Reintenta para terminar de quitarla cuando se confirmen la cancelación y los resultados pendientes.',
    deleteStorageNote: 'Eliminar una conversación no borra de inmediato las copias de seguridad cifradas, los registros del proveedor ni las copias conservadas por obligación legal. Siguen la política de retención del despliegue.',
    deletePendingNotice: 'Eliminación pendiente. La conversación es inaccesible y sigue listada para reintentar hasta que se reconcilien la cancelación y los resultados pendientes.',
  },
}

export function assistantRetentionCopy(locale: AssistantRetentionLocale): AssistantRetentionCopy {
  return COPY[locale]
}

export function assistantDeletionDialogCopy(
  locale: AssistantRetentionLocale,
  title: string,
  pending: boolean,
  activeRun: boolean,
): { body: string; behavior: string; storageNote: string } {
  const copy = assistantRetentionCopy(locale)
  return {
    body: pending ? copy.deletePendingBody : copy.deleteBody.replace('{title}', () => title),
    behavior: activeRun ? copy.deleteActiveRun : copy.deleteInactiveRun,
    storageNote: copy.deleteStorageNote,
  }
}
