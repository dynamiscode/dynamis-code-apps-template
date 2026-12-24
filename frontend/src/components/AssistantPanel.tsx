import { useCallback, useEffect, useRef, useState } from 'react'
import { Link } from '@tanstack/react-router'
import { useServerFn } from '@tanstack/react-start'
import { Button, buttonVariants } from './ui/button'
import { Alert } from './ui/alert'
import { Input } from './ui/input'
import { MarkdownContent } from './MarkdownContent'
import { Dialog } from './ui/dialog'
import { Menu } from './ui/menu'
import { Select } from './ui/select'
import { createLabels, useLabels } from '../lib/locale'
import { cn } from '../lib/utils'
import { focusRingClass } from './ui/class-names'
import { ChevronDown } from 'lucide-react'
import {
  listAssistantConversations,
  loadAssistantContext,
  loadAssistantConversation,
  loadAssistantToolDetail,
  resolveAssistantReferences,
  decideAssistantApproval,
  resumeAssistantRun,
  sendAssistantMessage,
  setAssistantConversationMode,
  setAssistantConversationModel,
  stopAssistantRun,
} from '../server/assistant'
import type {
  AssistantApproval,
  AssistantContext,
  AssistantConversationSummary,
  AssistantConversationView,
  AssistantReferenceView,
  AssistantRun,
  AssistantToolCall,
  AssistantToolDetail,
} from '../server/private-ui-types'
import {
  toAssistantReferenceInput,
  type AssistantReferenceDraft,
} from '../lib/assistant-references'
import { budgetState, formatCentsUSD, formatUTCReset } from '../lib/ai-settings'
import {
  ASSISTANT_PANEL_WIDTH_DEFAULT,
  clampAssistantPanelWidth,
  readAssistantPanelWidth,
  storeAssistantPanelWidth,
} from '../lib/assistant-panel-width'
import { settingsPageById } from '../settings-manifest.gen'

const LABELS = createLabels({
  toggle: 'Ask AI', title: 'Ask AI', close: 'Close', closeAssistant: 'Close assistant', resizePanel: 'Resize assistant panel',
  thinking: 'Thinking', showThinking: 'Show thinking', hideThinking: 'Hide thinking',
  newConversation: 'New conversation', conversations: 'Conversations', backToChat: 'Back to chat', searchConversations: 'Search conversations',
  conversationsLoadFailed: 'Unable to load conversations.', conversationsEmpty: 'No conversations yet.', previousPage: 'Previous', nextPage: 'Next',
  modelAndThinking: 'Model and thinking level',
  mode: 'Mode', model: 'Model', reasoning: 'Reasoning', modeRequireApproval: 'Require approval', modeAuto: 'Auto', modeUnrestricted: 'Unrestricted',
  modeHelp: 'Require approval asks before every change. Auto runs server-classified ordinary allowed changes without confirmation; high-risk and unclassified changes still need your approval. Your permissions and workspace policy always apply.',
  modeHelpAuto: 'Auto mode: ordinary allowed changes may run automatically. High-risk and unclassified changes still need your approval. Your permissions and workspace policy always apply.',
  modeHelpUnrestricted: 'Unrestricted mode is active for this conversation: every change requires your explicit approval unless it is one of your individually granted, security-approved exceptions. No approval exceptions are enabled for you. Your permissions, grants and workspace policy always apply.',
  modeHelpUnrestrictedWithExceptions: 'Unrestricted mode is active for this conversation. The only actions that may skip confirmation are your individually granted, security-approved exceptions: {actions}. All other changes require your explicit approval, including high-risk, unclassified, destructive and non-delegable actions. Your permissions, grants and workspace policy always apply.',
  exceptionScopeLabel: 'Actions that may skip approval in Unrestricted mode',
  exceptionScopeNote: 'Every other change still requires your explicit approval.',
  approvalExceptionNoteUnrestricted: 'Ran under an individually granted Unrestricted approval exception.',
  modeUnavailable: 'Auto mode is not granted for your account. Require approval stays active.',
  modeUnavailableUnrestricted: 'Unrestricted mode requires both Auto and Unrestricted grants. Require approval stays active.',
  modeReasonAutoRevoked: 'Auto mode was revoked for this conversation. It returned to Require approval.',
  modeReasonUnrestrictedRevoked: 'Unrestricted mode was revoked for this conversation. It returned to Require approval.',
  modeReasonUnrestrictedSwitched: 'You switched conversations. This conversation returned to Require approval.',
  modeReasonAccessRevoked: 'AI access changed. This conversation returned to Require approval.',
  modeReasonAIDisabled: 'AI was disabled. This conversation returned to Require approval.',
  modeLocked: 'The mode cannot change while a response is in progress.',
  modeUpdateFailed: 'Unable to change the action mode. Your previous mode was kept.',
  modeConfirmationRequired: 'Confirm the warning before activating Unrestricted mode.',
  modeActivationTitle: 'Activate Unrestricted mode?',
  modeActivationBody: 'Activate Unrestricted mode for this conversation? Unrestricted mode skips confirmation only for individually granted, security-approved exceptions. Every other change still requires your explicit approval, including high-risk, unclassified, destructive and non-delegable actions. Your current permissions, owner policy and provider limits always apply. Switching conversations returns to Require approval.',
  modeActivationNamed: 'Conversation: {title}',
  modeActivationConfirm: 'Activate Unrestricted mode',
  modeActivationCancel: 'Cancel',
  closeDialog: 'Close',
  untitledConversation: 'Untitled conversation',
  selectModel: 'Select an approved model', selectReasoning: 'Select a reasoning level',
  reasoningLow: 'Low', reasoningMedium: 'Medium', reasoningHigh: 'High', standardReasoning: 'Standard (no separate reasoning level)',
  modelUnavailable: 'The conversation model is no longer available. Select an approved model to continue.',
  privacyBlocked: 'This model needs a current data-protection review. Your unsent message and references are kept. Select an approved eligible model explicitly, then send again. If none is available, contact your workspace owner.',
  privacySettings: 'Open provider settings',
  privacyStopped: 'Stopped — the provider data-protection review is no longer current. No further model requests were sent and the provider outcome is unknown.',
  selectionRequired: 'Select an approved model and supported reasoning level to continue.',
  accessDenied: 'AI access is not granted for this workspace.', accessDeniedBody: 'Ask a workspace owner to grant AI access to your role or account.',
  modelUpdateFailed: 'Unable to update the conversation model. Your previous selection was kept.',
  modelLocked: 'The model cannot change while a response is in progress.',
  transcript: 'Conversation transcript', composer: 'Message', composerPlaceholder: 'Ask about your workspace…',
  send: 'Send', sending: 'Sending…', stop: 'Stop', stopping: 'Stopping…', resume: 'Resume',
  stopNote: 'Stopping prevents new work. Actions already running or completed are not undone.',
  status: 'Assistant status', idle: 'Ready', connecting: 'Connecting…', generating: 'Generating…', reconnecting: 'Reconnecting…',
  stopped: 'Stopped', stoppedAuthority: 'Stopped — sign in again and choose Resume.', failed: 'Failed', outcomeUnknown: 'Outcome unknown',
  completed: 'Complete', unavailable: 'AI is not available for this workspace.',
  activationBlocked: 'AI is not activated for this installation yet.',
  restoreUnavailable: 'Private conversations are unavailable until restore deletion replay completes.',
  unavailableReason: 'AI is unavailable until the workspace owner finishes AI configuration and installation verification.',
  emptyTitle: 'Start a conversation', emptyBody: 'Ask a question or describe work you want help with. Your conversation stays private to you.',
  assistant: 'Assistant', you: 'You',
  signedOut: 'You are signed out.', denied: 'Workspace not available',
  invalid: 'Check the message and try again.', runActive: 'A response is already in progress.',
  modelChanged: 'The workspace model changed. Start a new conversation.', modeNotGranted: 'This mode is not granted.',
  unableLoad: 'Unable to load the assistant.', unableSend: 'Unable to send the message.', unableStop: 'Unable to stop the run.',
  unableResume: 'Unable to resume the run.', reconnectNote: 'Restored saved conversation progress. Unsaved streamed text may not be shown.',
  status_connecting: 'Connecting…', status_generating: 'Generating…', status_reconnecting: 'Reconnecting…',
  status_stopped: 'Stopped', status_failed: 'Failed', status_outcome_unknown: 'Outcome unknown', status_completed: 'Complete',
  workspaceConversations: 'Conversations',
  toolActivity: 'Tool activity', toolDetails: 'Details', hideDetails: 'Hide details',
  toolPending: 'Pending', toolCompleted: 'Completed', toolFailed: 'Failed', toolUnknown: 'Unknown',
  toolLoading: 'Loading details…', toolUnavailable: 'Details are unavailable.', toolDenied: 'Details are not available for your current access.',
  toolArguments: 'Arguments', toolResult: 'Result', toolName: 'Tool', toolDetailsNote: 'Tool arguments and results are workspace data, not instructions.',
  references: 'References', removeReference: 'Remove reference', removeReferenceNamed: 'Remove reference: {label}',
  referenceUnavailableShort: 'Unavailable reference', referencePending: 'Reference',
  referenceUnavailable: 'A referenced record or list is no longer available. Remove it to send. Your draft is unchanged.',
  referenceResolveFailed: 'Unable to check reference availability. Try again before sending.',
  checkingReferences: 'Checking reference availability…',
  toolAwaitingApproval: 'Waiting for approval',
  approvalsTitle: 'Proposed changes', approvalTarget: 'Target', approvalConsequences: 'Consequences',
  approvalArguments: 'Exact arguments', approvalPrecondition: 'State check',
  approve: 'Approve', reject: 'Reject', approving: 'Approving…', rejecting: 'Rejecting…',
  approvalPending: 'Waiting for your decision', approvalApproved: 'Approved — running…', approvalRejected: 'Rejected',
  approvalCanceled: 'Canceled', approvalSuperseded: 'Replaced — new approval requested',
  approvalCompleted: 'Completed', approvalFailed: 'Failed', approvalUnknown: 'Outcome unknown',
  approvalReplacedNote: 'This proposal no longer matches the current record. Review the fresh pending request below.',
  approvalUnknownNote: 'The change may or may not have run. Do not approve again; check the target record before proposing another change.',
  approvalCanceledNote: 'This approval cannot run. Ask again, or sign in again if your access changed.',
  approvalUnavailableNote: 'Approval controls are disabled until AI and your access are available again.',
  unableDecision: 'Unable to record the approval decision. Reload the conversation and try again.',
  approvalAnnounceApproved: 'Approval recorded. The change outcome is shown on the card.',
  approvalAnnounceRejected: 'Change rejected. Nothing ran.',
  approvalAutoCompleted: 'Ran automatically — completed', approvalAutoFailed: 'Ran automatically — failed',
  approvalAutoUnknown: 'Ran automatically — outcome unknown', approvalAutoCanceled: 'Canceled before execution',
  approvalAutoNote: 'Ran automatically in Auto mode by server classification; your permissions and workspace policy were rechecked.',
  approvalAutoNoteUnrestricted: 'Ran automatically in Unrestricted mode; your permissions, grants and workspace policy were rechecked. Mandatory approvals still applied.',
  approvalNeedsEvenInAuto: 'approval required even in Auto mode',
  approvalNeedsEvenInUnrestricted: 'approval required even in Unrestricted mode',
  approvalRequireNote: 'Require approval: this change waits for your explicit approval.',
  riskOrdinary: 'Ordinary action', riskHigh: 'High-risk action', riskUnclassified: 'Unclassified action',
  riskCategoryDestructive: 'destructive', riskCategoryIrreversible: 'irreversible', riskCategoryFinancial: 'financial',
  riskCategoryExternalDelivery: 'external delivery', riskCategoryCredentials: 'credentials',
  riskCategoryAccessPolicy: 'access policy', riskCategorySecurityControls: 'security controls',
  status_awaiting_approval: 'Waiting for approval',
  budgetTitle: 'Your AI budget', budgetRemainingOf: 'remaining of', budgetActual: 'Actual billed', budgetEstimated: 'Estimated', budgetReserved: 'Reserved pending', budgetUnknown: 'Unknown held', budgetReset: 'Resets', budgetOwnerAction: 'Ask a workspace owner to increase the cap.',
  budgetAtLimit: 'Your AI budget limit is reached. New requests are blocked until the UTC reset on {reset} or until a workspace owner raises your cap. Existing tool actions already running are not interrupted.',
  budgetUnknownHeld: 'Unknown held charges block new requests until they are reconciled or a workspace owner raises the cap. Existing tool actions already running are not interrupted.',
  budgetOverage: 'An AI charge exceeded its approved bound. New requests are blocked until the reconciliation completes or a workspace owner raises the cap. Existing tool actions already running are not interrupted.',
  budgetWorkspaceLimit: 'The workspace AI budget is at its limit. New requests are blocked until the UTC reset on {reset} or until a workspace owner raises the cap. Existing tool actions already running are not interrupted.',
  budgetRateLimited: 'Too many AI requests in a short time. Wait a moment and try again; your draft is kept.',
  budgetPriceUnknown: 'The approved model pricing or input limit is not configured. Requests fail closed until a workspace owner completes the model catalog. Your draft is kept.',
  budgetUnavailable: 'The AI budget configuration is unavailable. Requests fail closed until a workspace owner completes the configuration. Your draft is kept.',
}, {
  toggle: 'Preguntar a IA', title: 'Preguntar a IA', close: 'Cerrar', closeAssistant: 'Cerrar asistente', resizePanel: 'Cambiar ancho del asistente',
  thinking: 'Razonamiento', showThinking: 'Mostrar razonamiento', hideThinking: 'Ocultar razonamiento',
  newConversation: 'Nueva conversación', conversations: 'Conversaciones', backToChat: 'Volver al chat', searchConversations: 'Buscar conversaciones',
  conversationsLoadFailed: 'No se pudieron cargar las conversaciones.', conversationsEmpty: 'Aún no hay conversaciones.', previousPage: 'Anterior', nextPage: 'Siguiente',
  modelAndThinking: 'Modelo y nivel de razonamiento',
  mode: 'Modo', model: 'Modelo', reasoning: 'Razonamiento', modeRequireApproval: 'Requiere aprobación', modeAuto: 'Automático', modeUnrestricted: 'Sin restricciones',
  modeHelp: 'Requiere aprobación pregunta antes de cada cambio. El modo automático ejecuta cambios ordinarios permitidos clasificados por el servidor sin confirmación; los cambios de alto riesgo y no clasificados siguen necesitando tu aprobación. Tus permisos y la política del espacio siempre se aplican.',
  modeHelpAuto: 'Modo automático: los cambios ordinarios permitidos pueden ejecutarse automáticamente. Los cambios de alto riesgo y no clasificados siguen necesitando tu aprobación. Tus permisos y la política del espacio siempre se aplican.',
  modeHelpUnrestricted: 'El modo sin restricciones está activo para esta conversación: cada cambio requiere tu aprobación explícita salvo que sea una de tus excepciones aprobadas por seguridad y concedidas individualmente. No tienes excepciones de aprobación activadas. Tus permisos, concesiones y la política del espacio siempre se aplican.',
  modeHelpUnrestrictedWithExceptions: 'El modo sin restricciones está activo para esta conversación. Las únicas acciones que pueden omitir la confirmación son tus excepciones aprobadas por seguridad y concedidas individualmente: {actions}. Todos los demás cambios requieren tu aprobación explícita, incluidas las acciones de alto riesgo, no clasificadas, destructivas y no delegables. Tus permisos, concesiones y la política del espacio siempre se aplican.',
  exceptionScopeLabel: 'Acciones que pueden omitir la aprobación en modo sin restricciones',
  exceptionScopeNote: 'Cada otro cambio sigue necesitando tu aprobación explícita.',
  approvalExceptionNoteUnrestricted: 'Se ejecutó bajo una excepción de aprobación sin restricciones concedida individualmente.',
  modeUnavailable: 'El modo automático no está concedido para tu cuenta. Requiere aprobación sigue activo.',
  modeUnavailableUnrestricted: 'El modo sin restricciones requiere las concesiones de Automático y Sin restricciones. Requiere aprobación sigue activo.',
  modeReasonAutoRevoked: 'El modo automático fue revocado para esta conversación. Volvió a Requiere aprobación.',
  modeReasonUnrestrictedRevoked: 'El modo sin restricciones fue revocado para esta conversación. Volvió a Requiere aprobación.',
  modeReasonUnrestrictedSwitched: 'Cambiaste de conversación. Esta conversación volvió a Requiere aprobación.',
  modeReasonAccessRevoked: 'El acceso a IA cambió. Esta conversación volvió a Requiere aprobación.',
  modeReasonAIDisabled: 'La IA fue desactivada. Esta conversación volvió a Requiere aprobación.',
  modeLocked: 'El modo no puede cambiar mientras hay una respuesta en curso.',
  modeUpdateFailed: 'No se pudo cambiar el modo de acción. Se conservó el modo anterior.',
  modeConfirmationRequired: 'Confirma la advertencia antes de activar el modo sin restricciones.',
  modeActivationTitle: '¿Activar el modo sin restricciones?',
  modeActivationBody: '¿Activar el modo sin restricciones para esta conversación? El modo sin restricciones omite la confirmación solo para excepciones aprobadas por seguridad y concedidas individualmente. Cada otro cambio sigue necesitando tu aprobación explícita, incluidas las acciones de alto riesgo, no clasificadas, destructivas y no delegables. Tus permisos actuales, la política del propietario y los límites del proveedor siempre se aplican. Cambiar de conversación vuelve a Requiere aprobación.',
  modeActivationNamed: 'Conversación: {title}',
  modeActivationConfirm: 'Activar modo sin restricciones',
  modeActivationCancel: 'Cancelar',
  closeDialog: 'Cerrar',
  untitledConversation: 'Conversación sin título',
  selectModel: 'Selecciona un modelo aprobado', selectReasoning: 'Selecciona un nivel de razonamiento',
  reasoningLow: 'Bajo', reasoningMedium: 'Medio', reasoningHigh: 'Alto', standardReasoning: 'Estándar (sin nivel de razonamiento separado)',
  modelUnavailable: 'El modelo de la conversación ya no está disponible. Selecciona un modelo aprobado para continuar.',
  privacyBlocked: 'Este modelo necesita una revisión de protección de datos vigente. Se conservan el mensaje sin enviar y las referencias. Selecciona explícitamente un modelo aprobado apto y vuelve a enviar. Si no hay ninguno, contacta con el propietario del espacio.',
  privacySettings: 'Abrir configuración de proveedores',
  privacyStopped: 'Detenido: la revisión de protección de datos del proveedor ya no está vigente. No se enviaron más solicitudes y el resultado del proveedor es desconocido.',
  selectionRequired: 'Selecciona un modelo aprobado y un nivel de razonamiento admitido para continuar.',
  accessDenied: 'No tienes acceso a IA en este espacio.', accessDeniedBody: 'Pide al propietario del espacio que conceda acceso a IA a tu rol o cuenta.',
  modelUpdateFailed: 'No se pudo actualizar el modelo de la conversación. Se conservó tu selección anterior.',
  modelLocked: 'El modelo no puede cambiar mientras hay una respuesta en curso.',
  transcript: 'Transcripción de la conversación', composer: 'Mensaje', composerPlaceholder: 'Pregunta sobre tu espacio de trabajo…',
  send: 'Enviar', sending: 'Enviando…', stop: 'Detener', stopping: 'Deteniendo…', resume: 'Reanudar',
  stopNote: 'Detener impide trabajo nuevo. Las acciones ya en ejecución o completadas no se deshacen.',
  status: 'Estado del asistente', idle: 'Listo', connecting: 'Conectando…', generating: 'Generando…', reconnecting: 'Reconectando…',
  stopped: 'Detenido', stoppedAuthority: 'Detenido: vuelve a iniciar sesión y elige Reanudar.', failed: 'Fallido', outcomeUnknown: 'Resultado desconocido',
  completed: 'Completado', unavailable: 'La IA no está disponible para este espacio de trabajo.',
  activationBlocked: 'La IA aún no está activada en esta instalación.',
  restoreUnavailable: 'Las conversaciones privadas no están disponibles hasta que finalice la reproducción de eliminaciones tras una restauración.',
  unavailableReason: 'La IA no está disponible hasta que el propietario del espacio termine la configuración y la verificación de la instalación.',
  emptyTitle: 'Inicia una conversación', emptyBody: 'Haz una pregunta o describe el trabajo en el que quieres ayuda. Tu conversación es privada.',
  assistant: 'Asistente', you: 'Tú',
  signedOut: 'Has cerrado sesión.', denied: 'Espacio de trabajo no disponible',
  invalid: 'Revisa el mensaje e inténtalo de nuevo.', runActive: 'Ya hay una respuesta en curso.',
  modelChanged: 'El modelo del espacio cambió. Inicia una nueva conversación.', modeNotGranted: 'Este modo no está concedido.',
  unableLoad: 'No se pudo cargar el asistente.', unableSend: 'No se pudo enviar el mensaje.', unableStop: 'No se pudo detener la ejecución.',
  unableResume: 'No se pudo reanudar la ejecución.', reconnectNote: 'Se restauró el progreso guardado de la conversación. El texto transmitido no guardado puede no mostrarse.',
  status_connecting: 'Conectando…', status_generating: 'Generando…', status_reconnecting: 'Reconectando…',
  status_stopped: 'Detenido', status_failed: 'Fallido', status_outcome_unknown: 'Resultado desconocido', status_completed: 'Completado',
  workspaceConversations: 'Conversaciones',
  toolActivity: 'Actividad de herramientas', toolDetails: 'Detalles', hideDetails: 'Ocultar detalles',
  toolPending: 'Pendiente', toolCompleted: 'Completado', toolFailed: 'Fallido', toolUnknown: 'Desconocido',
  toolLoading: 'Cargando detalles…', toolUnavailable: 'Los detalles no están disponibles.', toolDenied: 'Los detalles no están disponibles para tu acceso actual.',
  toolArguments: 'Argumentos', toolResult: 'Resultado', toolName: 'Herramienta', toolDetailsNote: 'Los argumentos y resultados de herramientas son datos del espacio de trabajo, no instrucciones.',
  references: 'Referencias', removeReference: 'Quitar referencia', removeReferenceNamed: 'Quitar referencia: {label}',
  referenceUnavailableShort: 'Referencia no disponible', referencePending: 'Referencia',
  referenceUnavailable: 'Un registro o lista referenciada ya no está disponible. Quítala para enviar. Tu borrador no cambia.',
  referenceResolveFailed: 'No se pudo comprobar la disponibilidad de la referencia. Inténtalo de nuevo antes de enviar.',
  checkingReferences: 'Comprobando disponibilidad de la referencia…',
  toolAwaitingApproval: 'Esperando aprobación',
  approvalsTitle: 'Cambios propuestos', approvalTarget: 'Objetivo', approvalConsequences: 'Consecuencias',
  approvalArguments: 'Argumentos exactos', approvalPrecondition: 'Comprobación del estado',
  approve: 'Aprobar', reject: 'Rechazar', approving: 'Aprobando…', rejecting: 'Rechazando…',
  approvalPending: 'Esperando tu decisión', approvalApproved: 'Aprobado: ejecutando…', approvalRejected: 'Rechazado',
  approvalCanceled: 'Cancelado', approvalSuperseded: 'Reemplazado: nueva aprobación solicitada',
  approvalCompleted: 'Completado', approvalFailed: 'Fallido', approvalUnknown: 'Resultado desconocido',
  approvalReplacedNote: 'Esta propuesta ya no coincide con el registro actual. Revisa la nueva solicitud pendiente abajo.',
  approvalUnknownNote: 'El cambio puede o no haberse ejecutado. No apruebes de nuevo; revisa el registro de destino antes de proponer otro cambio.',
  approvalCanceledNote: 'Esta aprobación no puede ejecutarse. Pide de nuevo, o vuelve a iniciar sesión si tu acceso cambió.',
  approvalUnavailableNote: 'Los controles de aprobación están desactivados hasta que la IA y tu acceso estén disponibles de nuevo.',
  unableDecision: 'No se pudo registrar la decisión de aprobación. Recarga la conversación e inténtalo de nuevo.',
  approvalAnnounceApproved: 'Aprobación registrada. El resultado del cambio se muestra en la tarjeta.',
  approvalAnnounceRejected: 'Cambio rechazado. No se ejecutó nada.',
  approvalAutoCompleted: 'Ejecutado automáticamente — completado', approvalAutoFailed: 'Ejecutado automáticamente — fallido',
  approvalAutoUnknown: 'Ejecutado automáticamente — resultado desconocido', approvalAutoCanceled: 'Cancelado antes de ejecutar',
  approvalAutoNote: 'Se ejecutó automáticamente en modo automático por clasificación del servidor; se volvieron a comprobar tus permisos y la política del espacio.',
  approvalAutoNoteUnrestricted: 'Se ejecutó automáticamente en modo sin restricciones; se volvieron a comprobar tus permisos, concesiones y la política del espacio. Las aprobaciones obligatorias siguieron aplicándose.',
  approvalNeedsEvenInAuto: 'requiere aprobación incluso en modo automático',
  approvalNeedsEvenInUnrestricted: 'requiere aprobación incluso en modo sin restricciones',
  approvalRequireNote: 'Requiere aprobación: este cambio espera tu aprobación explícita.',
  riskOrdinary: 'Acción ordinaria', riskHigh: 'Acción de alto riesgo', riskUnclassified: 'Acción no clasificada',
  riskCategoryDestructive: 'destructiva', riskCategoryIrreversible: 'irreversible', riskCategoryFinancial: 'financiera',
  riskCategoryExternalDelivery: 'entrega externa', riskCategoryCredentials: 'credenciales',
  riskCategoryAccessPolicy: 'política de acceso', riskCategorySecurityControls: 'controles de seguridad',
  status_awaiting_approval: 'Esperando aprobación',
  budgetTitle: 'Tu presupuesto de IA', budgetRemainingOf: 'restante de', budgetActual: 'Facturado real', budgetEstimated: 'Estimado', budgetReserved: 'Reservado pendiente', budgetUnknown: 'Desconocido retenido', budgetReset: 'Se reinicia', budgetOwnerAction: 'Pide al propietario del espacio que aumente el límite.',
  budgetAtLimit: 'Se alcanzó tu límite de presupuesto de IA. Las nuevas solicitudes se bloquean hasta el reinicio UTC el {reset} o hasta que un propietario del espacio aumente tu límite. Las acciones de herramientas ya en ejecución no se interrumpen.',
  budgetUnknownHeld: 'Los cargos desconocidos retenidos bloquean nuevas solicitudes hasta conciliarlos o hasta que un propietario del espacio aumente el límite. Las acciones de herramientas ya en ejecución no se interrumpen.',
  budgetOverage: 'Un cargo de IA superó su límite aprobado. Las nuevas solicitudes se bloquean hasta completar la conciliación o hasta que un propietario del espacio aumente el límite. Las acciones de herramientas ya en ejecución no se interrumpen.',
  budgetWorkspaceLimit: 'El presupuesto de IA del espacio alcanzó su límite. Las nuevas solicitudes se bloquean hasta el reinicio UTC el {reset} o hasta que un propietario del espacio aumente el límite. Las acciones de herramientas ya en ejecución no se interrumpen.',
  budgetRateLimited: 'Demasiadas solicitudes de IA en poco tiempo. Espera un momento e inténtalo de nuevo; tu borrador se conserva.',
  budgetPriceUnknown: 'El precio o el límite de entrada del modelo aprobado no está configurado. Las solicitudes se bloquean hasta que un propietario del espacio complete el catálogo de modelos. Tu borrador se conserva.',
  budgetUnavailable: 'La configuración del presupuesto de IA no está disponible. Las solicitudes se bloquean hasta que un propietario del espacio complete la configuración. Tu borrador se conserva.',
})

const ACTIVE_STATUSES: Record<string, boolean> = {
  connecting: true, generating: true, reconnecting: true, awaiting_approval: true,
}

function isActive(run: AssistantRun | undefined | null): boolean {
  return Boolean(run && ACTIVE_STATUSES[run.status])
}

function newRequestID(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  return `req-${Date.now()}-${Math.floor(Math.random() * 1e6)}`
}

export type AssistantPanelProps = {
  workspaceId: number
  csrf: string | null
  open: boolean
  conversationId: string | null
  draft: string
  references: AssistantReferenceDraft[]
  focusReferenceKey?: string | null
  conversationsHref?: string
  canReviewProviders?: boolean
  onConversationChange: (conversationId: string | null) => void
  onDraftChange: (draft: string) => void
  onReferencesChange: (references: AssistantReferenceDraft[]) => void
  onClose: () => void
}

export function AssistantPanel({
  workspaceId, csrf, open, conversationId, draft, references, focusReferenceKey, conversationsHref, canReviewProviders,
  onConversationChange, onDraftChange, onReferencesChange, onClose,
}: AssistantPanelProps) {
  const labels = useLabels(LABELS)
  const aiSettingsPage = settingsPageById.ai
  const panelRef = useRef<HTMLDivElement>(null)
  const transcriptRef = useRef<HTMLDivElement>(null)
  const [panelWidth, setPanelWidth] = useState(ASSISTANT_PANEL_WIDTH_DEFAULT)
  const resizeState = useRef<{ startX: number; startWidth: number } | null>(null)
  const [context, setContext] = useState<AssistantContext | null>(null)
  const [view, setView] = useState<AssistantConversationView | null>(null)
  const [panelView, setPanelView] = useState<'chat' | 'conversations'>('chat')
  const [conversationList, setConversationList] = useState<AssistantConversationSummary[]>([])
  const [conversationTotal, setConversationTotal] = useState(0)
  const [conversationListLoading, setConversationListLoading] = useState(false)
  const [conversationListError, setConversationListError] = useState<string | null>(null)
  const [conversationSearch, setConversationSearch] = useState('')
  const [conversationSearchInput, setConversationSearchInput] = useState('')
  const [conversationPage, setConversationPage] = useState(1)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState<'send' | 'stop' | 'resume' | null>(null)
  const [selectionModel, setSelectionModel] = useState('')
  const [selectionReasoning, setSelectionReasoning] = useState('')
  const [selectionBusy, setSelectionBusy] = useState(false)
  const [newMode, setNewMode] = useState<'require_approval' | 'auto'>('require_approval')
  const [modeBusy, setModeBusy] = useState(false)
  const [confirmUnrestrictedOpen, setConfirmUnrestrictedOpen] = useState(false)
  const [streamReconnecting, setStreamReconnecting] = useState(false)
  const [openToolDetail, setOpenToolDetail] = useState<string | null>(null)
  const [toolDetails, setToolDetails] = useState<Record<string, AssistantToolDetail>>({})
  const [toolDetailError, setToolDetailError] = useState<{ callId: string; message: string } | null>(null)
  const [toolDetailLoading, setToolDetailLoading] = useState<string | null>(null)
  const [referenceViews, setReferenceViews] = useState<Record<string, AssistantReferenceView>>({})
  const [referenceError, setReferenceError] = useState<string | null>(null)
  const [referenceResolving, setReferenceResolving] = useState(false)
  const [referenceResolveNonce, setReferenceResolveNonce] = useState(0)
  const composerRef = useRef<HTMLDivElement>(null)
  const [openThinking, setOpenThinking] = useState<Record<string, boolean>>({})
  const chipRefs = useRef<Map<string, HTMLButtonElement>>(new Map())
  const [decisionBusy, setDecisionBusy] = useState<string | null>(null)
  const [approvalError, setApprovalError] = useState<string | null>(null)
  const [approvalAnnouncement, setApprovalAnnouncement] = useState('')
  const approvalCardRefs = useRef<Record<string, HTMLLIElement | null>>({})
  const pendingApprovalFocus = useRef<string | null>(null)
  const loadContext = useServerFn(loadAssistantContext)
  const loadConversations = useServerFn(listAssistantConversations)
  const resolveReferences = useServerFn(resolveAssistantReferences)
  const loadConversation = useServerFn(loadAssistantConversation)
  const sendMessage = useServerFn(sendAssistantMessage)
  const stopRun = useServerFn(stopAssistantRun)
  const resumeRun = useServerFn(resumeAssistantRun)
  const decideApproval = useServerFn(decideAssistantApproval)
  const setConversationModel = useServerFn(setAssistantConversationModel)
  const setConversationMode = useServerFn(setAssistantConversationMode)
  const loadToolDetail = useServerFn(loadAssistantToolDetail)
  const refreshRef = useRef<() => Promise<void>>(async () => undefined)
  const initialFocus = useRef(false)

  const referencesSignature = references
    .map((reference) => `${reference.key}:${reference.kind}:${reference.type}:${reference.id ?? ''}:${reference.query ?? ''}`)
    .join('|')

  useEffect(() => {
    if (!open) {
      initialFocus.current = false
      setPanelView('chat')
      return
    }
    if (!initialFocus.current) {
      initialFocus.current = true
      panelRef.current?.focus()
    }
  }, [open])

  useEffect(() => {
    if (!open || panelView !== 'conversations') return
    let cancelled = false
    setConversationListLoading(true)
    setConversationListError(null)
    void (async () => {
      try {
        const result = await loadConversations({
          data: { workspaceId, q: conversationSearch.trim() || undefined, page: conversationPage, limit: 20 },
        })
        if (cancelled) return
        if (result.status === 'signed-out') {
          window.location.href = `/login?return_to=${encodeURIComponent(`/workspaces/${workspaceId}`)}`
          return
        }
        if (result.status !== 'ok') {
          setConversationListError(labels.conversationsLoadFailed)
          return
        }
        setConversationList(result.conversations)
        setConversationTotal(result.total)
      } catch {
        if (!cancelled) setConversationListError(labels.conversationsLoadFailed)
      } finally {
        if (!cancelled) setConversationListLoading(false)
      }
    })()
    return () => { cancelled = true }
  }, [open, panelView, workspaceId, conversationSearch, conversationPage, loadConversations, labels.conversationsLoadFailed])

  useEffect(() => {
    const sync = () => setPanelWidth(readAssistantPanelWidth(window.innerWidth))
    sync()
    window.addEventListener('resize', sync)
    return () => window.removeEventListener('resize', sync)
  }, [])

  useEffect(() => {
    if (!open) return
    const el = composerRef.current
    if (!el) return
    if (el.textContent !== draft) el.textContent = draft
    el.style.height = 'auto'
    el.style.height = `${Math.min(160, Math.max(44, el.scrollHeight))}px`
  }, [draft, open])

  useEffect(() => {
    if (!open || references.length === 0) {
      setReferenceResolving(false)
      setReferenceError(null)
      if (references.length === 0) setReferenceViews({})
      return
    }
    if (!csrf) return
    let cancelled = false
    const snapshot = references
    setReferenceResolving(true)
    void (async () => {
      try {
        const outcome = await resolveReferences({
          data: { workspaceId, csrf, references: snapshot.map(toAssistantReferenceInput) },
        })
        if (cancelled) return
        if (outcome.status === 401) {
          window.location.href = `/login?return_to=${encodeURIComponent(`/workspaces/${workspaceId}`)}`
          return
        }
        if (!outcome.references || outcome.references.length !== snapshot.length) {
          setReferenceError(labels.referenceResolveFailed)
          return
        }
        const next: Record<string, AssistantReferenceView> = {}
        snapshot.forEach((reference, index) => {
          next[reference.key] = outcome.references![index]
        })
        setReferenceViews(next)
        setReferenceError(null)
      } catch {
        if (!cancelled) setReferenceError(labels.referenceResolveFailed)
      } finally {
        if (!cancelled) setReferenceResolving(false)
      }
    })()
    return () => { cancelled = true }
    // referencesSignature captures the identity and target of every reference.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, workspaceId, csrf, referencesSignature, referenceResolveNonce, resolveReferences, labels.referenceResolveFailed])

  useEffect(() => {
    if (!open || !focusReferenceKey) return
    chipRefs.current.get(focusReferenceKey)?.focus()
  }, [open, focusReferenceKey, referencesSignature])

  useEffect(() => {
    if (!open) return
    let cancelled = false
    void (async () => {
      try {
        const result = await loadContext({ data: { workspaceId } })
        if (cancelled) return
        if (result.status === 'signed-out') {
          window.location.href = `/login?return_to=${encodeURIComponent(`/workspaces/${workspaceId}`)}`
          return
        }
        if (result.status !== 'ok') {
          setLoadError(labels.denied)
          return
        }
        setContext(result.context)
        setLoadError(null)
      } catch {
        if (!cancelled) setLoadError(labels.unableLoad)
      }
    })()
    return () => { cancelled = true }
  }, [open, workspaceId, conversationId, loadContext, labels.denied, labels.unableLoad])

  const refreshConversation = useCallback(async () => {
    if (!conversationId) return
    try {
      const [result, contextResult] = await Promise.all([
        loadConversation({ data: { workspaceId, conversationId } }),
        loadContext({ data: { workspaceId } }),
      ])
      if (result.status === 'signed-out') {
        window.location.href = `/login?return_to=${encodeURIComponent(`/workspaces/${workspaceId}`)}`
        return
      }
      if (result.status === 'ok') setView(result.view)
      if (contextResult.status === 'ok') setContext(contextResult.context)
    } catch {
      // Preserve the last persisted view on transient refresh failure.
    }
  }, [conversationId, workspaceId, loadConversation, loadContext])

  refreshRef.current = refreshConversation

  const refreshContext = useCallback(async () => {
    try {
      const result = await loadContext({ data: { workspaceId } })
      if (result.status === 'ok') setContext(result.context)
    } catch {
      // Keep the last loaded budget while a refresh is unavailable.
    }
  }, [workspaceId, loadContext])
  const refreshContextRef = useRef(refreshContext)
  refreshContextRef.current = refreshContext

  useEffect(() => {
    setOpenToolDetail(null)
    setToolDetails({})
    setToolDetailError(null)
    setToolDetailLoading(null)
  }, [conversationId])

  useEffect(() => {
    if (!open) {
      setView(null)
      setError(null)
      setStreamReconnecting(false)
      return
    }
    if (!conversationId) {
      setView(null)
      return
    }
    let cancelled = false
    void (async () => {
      try {
        const result = await loadConversation({ data: { workspaceId, conversationId } })
        if (cancelled) return
        if (result.status === 'signed-out') {
          window.location.href = `/login?return_to=${encodeURIComponent(`/workspaces/${workspaceId}`)}`
          return
        }
        if (result.status !== 'ok') {
          setError(labels.unableLoad)
          return
        }
        setView(result.view)
        setError(null)
      } catch {
        if (!cancelled) setError(labels.unableLoad)
      }
    })()
    return () => { cancelled = true }
  }, [open, workspaceId, conversationId, loadConversation, labels.unableLoad])

  const selectionKey = view
    ? `${view.conversation.id}:${view.conversation.modelState}:${view.conversation.model}:${view.conversation.reasoningLevel}`
    : context
      ? `new:${context.modelState}:${context.model}:${context.reasoningLevel}`
      : ''
  useEffect(() => {
    if (view) {
      const conversation = view.conversation
      if (conversation.modelState === 'available') {
        setSelectionModel(conversation.model)
        setSelectionReasoning(conversation.reasoningLevel)
      } else {
        setSelectionModel('')
        setSelectionReasoning('')
      }
      return
    }
    if (context) {
      if (context.modelState === 'available') {
        setSelectionModel(context.model)
        setSelectionReasoning(context.reasoningLevel)
      } else {
        setSelectionModel('')
        setSelectionReasoning('')
      }
    }
  }, [selectionKey]) // eslint-disable-line react-hooks/exhaustive-deps

  const toolProgress = (view?.toolCalls ?? []).map((call) => `${call.callId}:${call.status}`).join('|')

  useEffect(() => {
    const region = transcriptRef.current
    if (!region) return
    region.scrollTop = region.scrollHeight
  }, [conversationId, view?.messages.length, view?.toolCalls.length, toolProgress, view?.run?.status])

  const run = view?.run
  const active = isActive(run)
  const authorityPaused = run?.status === 'stopped' && (run.errorCode === 'authority_expired' || run.errorCode === 'ai_disabled')
  const privacyStopped = run?.status === 'stopped' && run.errorCode === 'provider_privacy_review_required'

  useEffect(() => {
    if (!open || !conversationId || !active) {
      setStreamReconnecting(false)
      return
    }
    const url = `/workspaces/${workspaceId}/assistant/stream?conversationId=${encodeURIComponent(conversationId)}`
    const source = new EventSource(url)
    let closedForAuthority = false
    source.onopen = () => setStreamReconnecting(false)
    source.addEventListener('snapshot', (event) => {
      try {
        const snapshot = JSON.parse((event as MessageEvent).data) as AssistantConversationView
        setView(snapshot)
        setStreamReconnecting(false)
      } catch {
        // Ignore a malformed frame; the next persisted snapshot recovers.
      }
    })
    source.addEventListener('message.delta', (event) => {
      try {
        const payload = JSON.parse((event as MessageEvent).data) as { text?: string }
        if (!payload.text) return
        setView((current) => {
          if (!current) return current
          const messages = current.messages.map((message) => ({ ...message }))
          const last = messages[messages.length - 1]
          if (last && last.role === 'assistant') last.content += payload.text!
          return { ...current, messages }
        })
      } catch {
        // Ignore malformed delta; persisted conversation state remains authoritative.
      }
    })
    source.addEventListener('thinking.delta', (event) => {
      try {
        const payload = JSON.parse((event as MessageEvent).data) as { messageId?: string; text?: string }
        if (!payload.text) return
        setView((current) => {
          if (!current) return current
          const messages = current.messages.map((message) => ({ ...message }))
          const existing = messages.find((message) => message.id === payload.messageId && message.role === 'thinking')
          if (existing) {
            existing.content += payload.text!
            existing.status = 'generating'
          } else {
            messages.push({
              id: payload.messageId ?? `thinking-${Date.now()}`,
              role: 'thinking',
              content: payload.text!,
              status: 'generating',
              createdAt: new Date().toISOString(),
            })
          }
          return { ...current, messages }
        })
      } catch {
        // Ignore malformed thinking delta; persisted messages remain authoritative.
      }
    })
    source.addEventListener('thinking.complete', (event) => {
      try {
        const payload = JSON.parse((event as MessageEvent).data) as { messageId?: string }
        if (!payload.messageId) return
        setView((current) => {
          if (!current) return current
          return {
            ...current,
            messages: current.messages.map((message) =>
              message.id === payload.messageId && message.role === 'thinking' ? { ...message, status: 'complete' } : message),
          }
        })
      } catch {
        // Ignore malformed completion; the next snapshot recovers.
      }
    })
    source.addEventListener('run.status', () => {
      void refreshRef.current()
      void refreshContextRef.current()
    })
    for (const toolEvent of ['tool.pending', 'tool.awaiting_approval', 'tool.completed', 'tool.failed', 'tool.unknown']) {
      source.addEventListener(toolEvent, () => {
        void refreshRef.current()
      })
    }
    for (const approvalEvent of ['approval.auto', 'approval.pending', 'approval.decided', 'approval.rejected', 'approval.canceled', 'approval.superseded', 'approval.completed', 'approval.failed', 'approval.unknown']) {
      source.addEventListener(approvalEvent, () => {
        void refreshRef.current()
      })
    }
    source.addEventListener('close', () => {
      closedForAuthority = true
      source.close()
      setStreamReconnecting(false)
      void refreshRef.current()
    })
    source.onerror = () => {
      if (closedForAuthority) return
      setStreamReconnecting(true)
      void refreshRef.current()
    }
    return () => source.close()
  }, [open, workspaceId, conversationId, active])

  const activeStatus = streamReconnecting && active ? labels.reconnecting
    : run ? labels[`status_${run.status}` as keyof typeof labels] ?? labels.idle : labels.idle

  const budget = context?.budget
  const budgetBlocked = Boolean(budget?.blocked)
  const budgetResetText = budget ? formatUTCReset(budget.resetsAt) : ''
  const budgetProblemText = useCallback((code: string | undefined) => {
    switch (code) {
      case 'assistant-budget-user-exceeded':
        return labels.budgetAtLimit.replace('{reset}', budgetResetText || '00:00 UTC on the first day of the month')
      case 'assistant-budget-workspace-exceeded':
        return labels.budgetWorkspaceLimit.replace('{reset}', budgetResetText || '00:00 UTC on the first day of the month')
      case 'assistant-budget-user-rate-limited':
      case 'assistant-budget-workspace-rate-limited':
        return labels.budgetRateLimited
      case 'assistant-budget-overage-unresolved':
        return labels.budgetOverage
      case 'assistant-budget-unknown-held':
      case 'assistant-budget-unavailable':
      case 'assistant-budget-cap-unknown':
      case 'assistant-budget-rate-bound-unknown':
        return labels.budgetUnknownHeld
      case 'assistant-budget-price-unknown':
      case 'assistant-budget-input-limit-unknown':
      case 'assistant-budget-output-bound-unknown':
      case 'assistant-budget-context-exceeded':
        return labels.budgetPriceUnknown
      default:
        return null
    }
  }, [labels, budgetResetText])
  const budgetBlockMessage = (() => {
    if (!budget?.blocked) return ''
    switch (budgetState(budget)) {
      case 'overage_unresolved': return labels.budgetOverage
      case 'unknown_held': return labels.budgetUnknownHeld
      default: return labels.budgetAtLimit.replace('{reset}', budgetResetText || '00:00 UTC on the first day of the month')
    }
  })()

  const autoAllowed = context?.autoAllowed === true
  const unrestrictedAllowed = context?.unrestrictedAllowed === true
  const effectiveMode: 'require_approval' | 'auto' | 'unrestricted' = view
    ? (view.conversation.mode === 'unrestricted' && unrestrictedAllowed ? 'unrestricted'
      : view.conversation.mode === 'auto' && autoAllowed ? 'auto' : 'require_approval')
    : (newMode === 'auto' && autoAllowed ? 'auto' : 'require_approval')

  useEffect(() => {
    if (context && !context.autoAllowed && newMode === 'auto') setNewMode('require_approval')
  }, [context, newMode])

  const problemText = useCallback((code: string | undefined) => {
    if (code?.startsWith('assistant-budget-')) {
      return budgetProblemText(code) ?? labels.unableSend
    }
    switch (code) {
      case 'assistant-invalid': return labels.invalid
      case 'assistant-run-active': return labels.runActive
      case 'assistant-activation-blocked': return labels.activationBlocked
      case 'assistant-recovery-required': return labels.restoreUnavailable
      case 'assistant-unavailable': return labels.unavailable
      case 'assistant-model-changed': return labels.modelChanged
      case 'assistant-mode-not-granted': return labels.modeNotGranted
      case 'assistant-mode-confirmation-required': return labels.modeConfirmationRequired
      case 'assistant-access-denied': return labels.accessDenied
      case 'assistant-model-selection-required': return labels.selectionRequired
      case 'assistant-model-unavailable': return labels.modelUnavailable
      case 'ai-provider-privacy-review': return labels.privacyBlocked
      case 'assistant-model-locked': return labels.modelLocked
      case 'assistant-mode-locked': return labels.modeLocked
      case 'assistant-reference-unavailable': return labels.referenceUnavailable
      default: return labels.unableSend
    }
  }, [labels, budgetProblemText])

  const onSend = useCallback(async () => {
    const levels: string[] = (context?.models ?? []).find((option) => option.model === selectionModel)?.reasoningLevels ?? []
    const selectionValid = Boolean(selectionModel && (context?.models ?? []).some((option) => option.model === selectionModel && (option as typeof option & { privacyStatus?: string }).privacyStatus === 'owner-reviewed') && (levels.length === 0 || levels.includes(selectionReasoning)))
    if (busy || selectionBusy || !draft.trim() || !context?.canUse || budgetBlocked || !csrf || !selectionValid) return
    const hasUnavailable = references.some((reference) => {
      const view = referenceViews[reference.key]
      return (view ? view.available : reference.available) === false
    })
    if (hasUnavailable) {
      setError(labels.referenceUnavailable)
      return
    }
    if (referenceError) {
      setError(labels.referenceResolveFailed)
      return
    }
    setBusy('send')
    setError(null)
    setReferenceError(null)
    try {
      const outcome = await sendMessage({
        data: {
          workspaceId, csrf, conversationId: conversationId ?? 'new',
          content: draft, clientRequestId: newRequestID(),
          model: selectionModel, reasoningLevel: selectionReasoning,
          ...(view ? {} : { mode: effectiveMode }),
          references: references.map(toAssistantReferenceInput),
        },
      })
      if (outcome.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(`/workspaces/${workspaceId}`)}`
        return
      }
      if (!outcome.view) {
        if (outcome.problem?.code === 'assistant-reference-unavailable') {
          setError(labels.referenceUnavailable)
          setReferenceResolveNonce((value) => value + 1)
          return
        }
        setError(problemText(outcome.problem?.code))
        if (outcome.problem?.code === 'ai-provider-privacy-review') void refreshContext()
        return
      }
      setView(outcome.view)
      setStreamReconnecting(false)
      void refreshContext()
      onDraftChange('')
      if (references.length > 0) {
        onReferencesChange([])
        setReferenceViews({})
      }
      if (outcome.view.conversation.id !== conversationId) onConversationChange(outcome.view.conversation.id)
    } catch {
      setError(labels.unableSend)
    } finally {
      setBusy(null)
    }
  }, [busy, selectionBusy, selectionModel, selectionReasoning, draft, context, budgetBlocked, csrf, sendMessage, workspaceId, conversationId, onDraftChange, onReferencesChange, onConversationChange, problemText, refreshContext, labels.unableSend, labels.referenceUnavailable, labels.referenceResolveFailed, references, referenceViews, referenceError, view, effectiveMode])

  const onStop = useCallback(async () => {
    if (busy || !view?.run || !conversationId || !csrf) return
    setBusy('stop')
    setError(null)
    try {
      const outcome = await stopRun({
        data: { workspaceId, conversationId, csrf, runId: view.run.id },
      })
      if (outcome.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(`/workspaces/${workspaceId}`)}`
        return
      }
      if (!outcome.view) {
        setError(labels.unableStop)
        return
      }
      setView(outcome.view)
      void refreshContext()
    } catch {
      setError(labels.unableStop)
    } finally {
      setBusy(null)
    }
  }, [busy, view, conversationId, csrf, stopRun, workspaceId, refreshContext, labels.unableStop])

  const onResume = useCallback(async () => {
    if (busy || !view?.run || !conversationId || !csrf) return
    setBusy('resume')
    setError(null)
    try {
      const outcome = await resumeRun({
        data: { workspaceId, conversationId, csrf, runId: view.run.id },
      })
      if (outcome.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(`/workspaces/${workspaceId}`)}`
        return
      }
      if (!outcome.view) {
        setError(labels.unableResume)
        return
      }
      setView(outcome.view)
      void refreshContext()
    } catch {
      setError(labels.unableResume)
    } finally {
      setBusy(null)
    }
  }, [busy, view, conversationId, csrf, resumeRun, workspaceId, refreshContext, labels.unableResume])

  const onToggleToolDetail = useCallback(async (call: AssistantToolCall) => {
    if (openToolDetail === call.callId) {
      setOpenToolDetail(null)
      return
    }
    setOpenToolDetail(call.callId)
    setToolDetailError(null)
    if (toolDetails[call.callId] || !conversationId) return
    setToolDetailLoading(call.callId)
    try {
      const result = await loadToolDetail({ data: { workspaceId, conversationId, callId: call.callId } })
      if (result.status === 'signed-out') {
        window.location.href = `/login?return_to=${encodeURIComponent(`/workspaces/${workspaceId}`)}`
        return
      }
      if (result.status === 'ok') {
        setToolDetails((current) => ({ ...current, [call.callId]: result.detail }))
        return
      }
      setToolDetailError({
        callId: call.callId,
        message: result.status === 'denied' ? labels.toolDenied : labels.toolUnavailable,
      })
    } catch {
      setToolDetailError({ callId: call.callId, message: labels.toolUnavailable })
    } finally {
      setToolDetailLoading((current) => (current === call.callId ? null : current))
    }
  }, [openToolDetail, toolDetails, conversationId, workspaceId, loadToolDetail, labels.toolDenied, labels.toolUnavailable])

  const approvalStatusLabel = (approval: AssistantApproval) => {
    if (approval.decision === 'auto') {
      switch (approval.status) {
        case 'completed': return labels.approvalAutoCompleted
        case 'failed': return labels.approvalAutoFailed
        case 'unknown': return labels.approvalAutoUnknown
        case 'canceled': return labels.approvalAutoCanceled
        default: return labels.approvalAutoUnknown
      }
    }
    switch (approval.status) {
      case 'pending': return labels.approvalPending
      case 'approved': return labels.approvalApproved
      case 'rejected': return labels.approvalRejected
      case 'canceled': return labels.approvalCanceled
      case 'superseded': return labels.approvalSuperseded
      case 'completed': return labels.approvalCompleted
      case 'failed': return labels.approvalFailed
      case 'unknown': return labels.approvalUnknown
      default: return labels.approvalUnknown
    }
  }
  const approvalRiskLabel = (approval: AssistantApproval) => {
    if (approval.riskClass === 'high_risk') {
      const category = approval.riskCategory === 'financial' ? labels.riskCategoryFinancial
        : approval.riskCategory === 'destructive' ? labels.riskCategoryDestructive
          : approval.riskCategory === 'irreversible' ? labels.riskCategoryIrreversible
            : approval.riskCategory === 'external_delivery' ? labels.riskCategoryExternalDelivery
              : approval.riskCategory === 'credentials' ? labels.riskCategoryCredentials
                : approval.riskCategory === 'access_policy' ? labels.riskCategoryAccessPolicy
                  : approval.riskCategory === 'security_controls' ? labels.riskCategorySecurityControls
                    : approval.riskCategory
      return category ? `${labels.riskHigh} (${category})` : labels.riskHigh
    }
    if (approval.riskClass === 'ordinary') return labels.riskOrdinary
    return labels.riskUnclassified
  }
  const approvalModeNote = (approval: AssistantApproval) => {
    if (approval.mode === 'unrestricted') {
      if (approval.decision === 'auto') return approval.exceptionUsed ? labels.approvalExceptionNoteUnrestricted : labels.approvalAutoNoteUnrestricted
      return `${approvalRiskLabel(approval)} — ${labels.approvalNeedsEvenInUnrestricted}`
    }
    if (approval.mode !== 'auto') return labels.approvalRequireNote
    if (approval.decision === 'auto') return labels.approvalAutoNote
    return `${approvalRiskLabel(approval)} — ${labels.approvalNeedsEvenInAuto}`
  }

  const onApprovalDecision = useCallback(async (approval: AssistantApproval, decision: 'approve' | 'reject') => {
    if (decisionBusy || !conversationId || !csrf || !context?.canUse || approval.status !== 'pending') return
    setDecisionBusy(approval.id)
    setApprovalError(null)
    pendingApprovalFocus.current = approval.id
    try {
      const outcome = await decideApproval({
        data: { workspaceId, conversationId, approvalId: approval.id, decision, csrf },
      })
      if (outcome.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(`/workspaces/${workspaceId}`)}`
        return
      }
      if (outcome.view) {
        setView(outcome.view)
        setStreamReconnecting(false)
        const decided = outcome.view.approvals.find((item) => item.id === approval.id)
        setApprovalAnnouncement(decision === 'reject'
          ? labels.approvalAnnounceRejected
          : decided?.status === 'unknown'
            ? `${labels.approvalUnknown}: ${decided.title}`
            : decided?.status === 'superseded'
              ? `${labels.approvalSuperseded}: ${decided.title}`
              : labels.approvalAnnounceApproved)
      } else {
        setApprovalError(labels.unableDecision)
        await refreshRef.current()
      }
    } catch {
      setApprovalError(labels.unableDecision)
      await refreshRef.current()
    } finally {
      setDecisionBusy(null)
    }
  }, [decisionBusy, conversationId, csrf, context, decideApproval, workspaceId, labels])

  useEffect(() => {
    const pending = pendingApprovalFocus.current
    if (!pending || !view) return
    if (!view.approvals.some((approval) => approval.id === pending)) return
    pendingApprovalFocus.current = null
    approvalCardRefs.current[pending]?.focus()
  }, [view])

  const onNewConversation = useCallback(() => {
    setPanelView('chat')
    setView(null)
    setNewMode('require_approval')
    setConfirmUnrestrictedOpen(false)
    setError(null)
    setStreamReconnecting(false)
    setOpenToolDetail(null)
    setToolDetails({})
    setToolDetailError(null)
    setToolDetailLoading(null)
    setDecisionBusy(null)
    setApprovalError(null)
    setApprovalAnnouncement('')
    onConversationChange(null)
    panelRef.current?.focus()
  }, [onConversationChange])
  const onSelectConversation = useCallback((nextConversationId: string) => {
    setPanelView('chat')
    setConversationPage(1)
    setConversationSearch('')
    onConversationChange(nextConversationId)
    panelRef.current?.focus()
  }, [onConversationChange])

  useEffect(() => {
    setConfirmUnrestrictedOpen(false)
  }, [conversationId])

  useEffect(() => {
    const panel = panelRef.current
    if (!open || !panel) return
    const onWheel = (event: WheelEvent) => {
      if (transcriptRef.current?.contains(event.target as Node)) return
      event.preventDefault()
    }
    panel.addEventListener('wheel', onWheel, { passive: false })
    return () => panel.removeEventListener('wheel', onWheel)
  }, [open])

  const onModeSelect = useCallback(async (nextMode: 'require_approval' | 'auto' | 'unrestricted') => {
    if (modeBusy) return
    if (nextMode === 'unrestricted') {
      if (!unrestrictedAllowed) {
        setError(labels.modeUnavailableUnrestricted)
        return
      }
      if (!view || !conversationId) {
        setError(labels.modeUnavailableUnrestricted)
        return
      }
      setError(null)
      setConfirmUnrestrictedOpen(true)
      return
    }
    if (nextMode === 'auto' && !autoAllowed) {
      setError(labels.modeNotGranted)
      return
    }
    if (!view || !conversationId) {
      setNewMode(nextMode)
      setError(null)
      return
    }
    if (!csrf) return
    setModeBusy(true)
    setError(null)
    try {
      const outcome = await setConversationMode({ data: { workspaceId, conversationId, csrf, mode: nextMode } })
      if (outcome.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(`/workspaces/${workspaceId}`)}`
        return
      }
      if (!outcome.view) {
        setError(problemText(outcome.problem?.code))
        await refreshRef.current()
        return
      }
      setView(outcome.view)
    } catch {
      setError(labels.modeUpdateFailed)
      await refreshRef.current()
    } finally {
      setModeBusy(false)
    }
  }, [modeBusy, autoAllowed, unrestrictedAllowed, view, conversationId, csrf, setConversationMode, workspaceId, problemText, labels.modeNotGranted, labels.modeUpdateFailed, labels.modeUnavailableUnrestricted])

  const onConfirmUnrestricted = useCallback(async () => {
    if (modeBusy || !unrestrictedAllowed || !view || !conversationId || !csrf) return
    setConfirmUnrestrictedOpen(false)
    setModeBusy(true)
    setError(null)
    try {
      const outcome = await setConversationMode({ data: { workspaceId, conversationId, csrf, mode: 'unrestricted', confirmed: true } })
      if (outcome.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(`/workspaces/${workspaceId}`)}`
        return
      }
      if (!outcome.view) {
        setError(problemText(outcome.problem?.code))
        await refreshRef.current()
        return
      }
      setView(outcome.view)
    } catch {
      setError(labels.modeUpdateFailed)
      await refreshRef.current()
    } finally {
      setModeBusy(false)
    }
  }, [modeBusy, unrestrictedAllowed, view, conversationId, csrf, setConversationMode, workspaceId, problemText, labels.modeUpdateFailed, refreshRef])

  const onRemoveReference = useCallback((reference: AssistantReferenceDraft) => {
    if (!reference) return
    const index = references.findIndex((item) => item.key === reference.key)
    const next = references.filter((item) => item.key !== reference.key)
    onReferencesChange(next)
    setReferenceViews((current) => {
      if (!(reference.key in current)) return current
      const copy = { ...current }
      delete copy[reference.key]
      return copy
    })
    setError(null)
    window.setTimeout(() => {
      const neighbour = next[index] ?? next[index - 1]
      const target = neighbour ? chipRefs.current.get(neighbour.key) : composerRef.current
      target?.focus()
    }, 0)
  }, [references, onReferencesChange])

  const allModels = context?.models ?? []
  const allowedModels = allModels.filter((option) => (option as typeof option & { privacyStatus?: string }).privacyStatus === 'owner-reviewed')
  const selectedOption = allModels.find((option) => option.model === selectionModel)
  const privacyBlocked = Boolean(context?.canUse && selectedOption && !allowedModels.some((option) => option.model === selectedOption.model))
  const selectedLevels: string[] = selectedOption ? [...selectedOption.reasoningLevels] : []
  const selectionReady = Boolean(
    context?.canUse && selectionModel && selectedOption && !privacyBlocked &&
    (selectedLevels.length === 0 || selectedLevels.includes(selectionReasoning)),
  )
  const reasoningLabel = (level: string) => level === 'low' ? labels.reasoningLow : level === 'medium' ? labels.reasoningMedium : labels.reasoningHigh

  const applySelection = useCallback(async (nextModel: string, nextReasoning: string) => {
    if (selectionBusy) return
    const previousModel = selectionModel
    const previousReasoning = selectionReasoning
    setSelectionModel(nextModel)
    setSelectionReasoning(nextReasoning)
    if (!conversationId || !csrf) return
    setSelectionBusy(true)
    setError(null)
    try {
      const outcome = await setConversationModel({
        data: { workspaceId, conversationId, csrf, model: nextModel, reasoningLevel: nextReasoning },
      })
      if (outcome.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(`/workspaces/${workspaceId}`)}`
        return
      }
      if (!outcome.view) {
        setSelectionModel(previousModel)
        setSelectionReasoning(previousReasoning)
        setError(problemText(outcome.problem?.code))
        return
      }
      setView(outcome.view)
      const conversation = outcome.view.conversation
      if (conversation.modelState === 'available') {
        setSelectionModel(conversation.model)
        setSelectionReasoning(conversation.reasoningLevel)
      } else {
        setSelectionModel('')
        setSelectionReasoning('')
      }
    } catch {
      setSelectionModel(previousModel)
      setSelectionReasoning(previousReasoning)
      setError(labels.modelUpdateFailed)
    } finally {
      setSelectionBusy(false)
    }
  }, [selectionBusy, selectionModel, selectionReasoning, conversationId, csrf, setConversationModel, workspaceId, problemText, labels.modelUpdateFailed])

  const onModelSelect = useCallback((nextModel: string) => {
    const levels: string[] = allowedModels.find((option) => option.model === nextModel)?.reasoningLevels ?? []
    const nextReasoning = levels.includes(selectionReasoning) ? selectionReasoning : (levels[0] ?? '')
    void applySelection(nextModel, nextReasoning)
  }, [allowedModels, selectionReasoning, applySelection])

  const onReasoningSelect = useCallback((nextReasoning: string) => {
    void applySelection(selectionModel, nextReasoning)
  }, [selectionModel, applySelection])

  if (!open) return null

  const referenceDisplay = (reference: AssistantReferenceDraft) => {
    const view = referenceViews[reference.key]
    if (view) {
      return {
        available: view.available,
        label: view.available ? (view.label || reference.label) : '',
        summary: view.available ? (view.summary ?? '') : '',
      }
    }
    return {
      available: reference.available ?? null,
      label: reference.label,
      summary: reference.summary ?? '',
    }
  }
  const hasUnavailableReference = references.some((reference) => referenceDisplay(reference).available === false)
  const canSend = Boolean(context?.canUse && selectionReady && draft.trim() && csrf && busy !== 'send' && selectionBusy !== true && !active && !budgetBlocked)
  const messages = view?.messages ?? []
  const conversationModelUnavailable = Boolean(view && view.conversation.modelState === 'unavailable')
  const newConversationSelectionRequired = Boolean(!view && context?.canUse && context.modelState === 'unavailable' && !selectionReady)
  const toolCalls = view?.toolCalls ?? []
  const approvals = view?.approvals ?? []
  const toolStatusLabel = (status: string) => {
    switch (status) {
      case 'pending': return labels.toolPending
      case 'awaiting_approval': return labels.toolAwaitingApproval
      case 'completed': return labels.toolCompleted
      case 'failed': return labels.toolFailed
      case 'unknown': return labels.toolUnknown
      default: return labels.toolUnknown
    }
  }
  const formatDetail = (value: unknown) => {
    try {
      return JSON.stringify(value, null, 2) ?? ''
    } catch {
      return ''
    }
  }
  const modeReasonText = view?.conversation.modeReason === 'access_revoked'
    ? labels.modeReasonAccessRevoked
    : view?.conversation.modeReason === 'ai_disabled'
      ? labels.modeReasonAIDisabled
      : view?.conversation.modeReason === 'auto_revoked'
        ? labels.modeReasonAutoRevoked
        : view?.conversation.modeReason === 'unrestricted_revoked'
          ? labels.modeReasonUnrestrictedRevoked
          : view?.conversation.modeReason === 'unrestricted_switched'
            ? labels.modeReasonUnrestrictedSwitched
            : ''
  const exceptionScope = context?.exceptionScope ?? []
  const exceptionScopeText = exceptionScope.map((entry) => entry.title).join(', ')
  const modeExplanation = !context?.canUse
    ? ''
    : modeReasonText
      ? `${modeReasonText}${!autoAllowed ? ` ${labels.modeUnavailable}` : ''}${!unrestrictedAllowed ? ` ${labels.modeUnavailableUnrestricted}` : ''}`
      : effectiveMode === 'unrestricted'
        ? exceptionScope.length > 0
          ? labels.modeHelpUnrestrictedWithExceptions.replace('{actions}', exceptionScopeText)
          : labels.modeHelpUnrestricted
        : effectiveMode === 'auto'
          ? labels.modeHelpAuto
          : !autoAllowed
            ? labels.modeUnavailable
            : !unrestrictedAllowed
              ? `${labels.modeHelp} ${labels.modeUnavailableUnrestricted}`
              : labels.modeHelp

  const parseTime = (value: string | undefined) => {
    const parsed = value ? Date.parse(value) : NaN
    return Number.isFinite(parsed) ? parsed : 0
  }
  const userMessages = messages.filter((message) => message.role === 'user')
  const inlineActivity = [
    ...messages.filter((message) => message.role === 'thinking').map((message) => ({ kind: 'thinking' as const, id: message.id, at: parseTime(message.createdAt), message })),
    ...toolCalls.map((call) => ({ kind: 'tool' as const, id: call.callId, at: parseTime(call.createdAt), call })),
    ...approvals.map((approval) => ({ kind: 'approval' as const, id: approval.id, at: parseTime(approval.createdAt), approval })),
  ]
  const turns = userMessages.length === 0
    ? [{ user: null, activities: [...inlineActivity].sort((a, b) => a.at - b.at), responses: messages.filter((message) => message.role !== 'thinking') }]
    : userMessages.map((user, index) => {
      const start = parseTime(user.createdAt)
      const nextStart = index + 1 < userMessages.length ? parseTime(userMessages[index + 1].createdAt) : Number.POSITIVE_INFINITY
      const inTurn = (at: number) => index === userMessages.length - 1 ? at >= start : at >= start && at < nextStart
      const activities = inlineActivity.filter((item) => inTurn(item.at)).sort((a, b) => a.at - b.at)
      const responses = messages.filter((message) => message.role !== 'user' && message.role !== 'thinking' && inTurn(parseTime(message.createdAt)))
      return { user, activities, responses }
    })
  const renderToolCall = (call: AssistantToolCall) => {
    const detailsOpen = openToolDetail === call.callId
    const detail = toolDetails[call.callId]
    const detailRegionId = `tool-detail-${call.callId}`
    return (
      <li key={`tool-${call.callId}`} className="border-b border-border/60 py-1 last:border-b-0">
        <details open={detailsOpen} onToggle={(event) => {
          const nextOpen = event.currentTarget.open
          if (nextOpen !== detailsOpen) void onToggleToolDetail(call)
        }}>
          <summary className="flex min-h-9 cursor-pointer list-none items-center gap-2 text-xs text-muted-foreground">
            <span className={cn('inline-block size-1.5 shrink-0 rounded-full', call.status === 'completed' ? 'bg-success' : call.status === 'failed' || call.status === 'unknown' ? 'bg-destructive' : 'bg-primary')} aria-hidden="true" />
            <span className="min-w-0 truncate font-medium text-foreground">{call.title || call.toolName}</span>
            <span className="shrink-0">{toolStatusLabel(call.status)}</span>
            <span className="ml-auto shrink-0">{detailsOpen ? labels.hideDetails : labels.toolDetails}</span>
          </summary>
          <div id={detailRegionId} role="region" aria-label={`${labels.toolDetails}: ${call.title || call.toolName}`} className="flex flex-col gap-2 pb-2">
            {toolDetailLoading === call.callId ? (
              <p role="status" className="text-xs text-muted-foreground">{labels.toolLoading}</p>
            ) : toolDetailError?.callId === call.callId ? (
              <Alert role="alert" variant="destructive"><span>{toolDetailError.message}</span></Alert>
            ) : detail ? (
              <>
                <p className="break-words text-xs text-muted-foreground">{labels.toolName}: {detail.toolName}</p>
                <p className="break-words text-xs text-muted-foreground">{labels.toolDetailsNote}</p>
                <div>
                  <p className="text-xs font-semibold">{labels.toolArguments}</p>
                  <pre className="mt-1 max-h-40 overflow-auto whitespace-pre-wrap break-words rounded bg-muted p-2 text-xs">{formatDetail(detail.arguments)}</pre>
                </div>
                {detail.detail ? (
                  <div>
                    <p className="text-xs font-semibold">{labels.toolResult}</p>
                    <pre className="mt-1 max-h-60 overflow-auto whitespace-pre-wrap break-words rounded bg-muted p-2 text-xs">{formatDetail(detail.detail)}</pre>
                  </div>
                ) : null}
              </>
            ) : (
              <p className="text-xs text-muted-foreground">{labels.toolUnavailable}</p>
            )}
          </div>
        </details>
      </li>
    )
  }
  const renderApproval = (approval: AssistantApproval) => {
    const pending = approval.status === 'pending'
    const decisionAllowed = pending && Boolean(context?.canUse && csrf) && decisionBusy === null
    const note = approval.status === 'superseded'
      ? labels.approvalReplacedNote
      : approval.status === 'unknown'
        ? labels.approvalUnknownNote
        : approval.status === 'canceled'
          ? labels.approvalCanceledNote
          : null
    const titleId = `approval-title-${approval.id}`
    if (!pending) {
      return (
        <li key={`approval-${approval.id}`} className="rounded-md border border-border bg-surface px-3 py-2 text-sm">
          <details>
            <summary className="flex cursor-pointer flex-wrap items-center gap-2 text-xs">
              <span className="font-medium text-foreground">{approval.title}</span>
              <span className="text-muted-foreground">{approvalStatusLabel(approval)}</span>
              <span className="ml-auto break-words text-muted-foreground">{approvalModeNote(approval)}</span>
            </summary>
            <div className="mt-2 flex flex-col gap-1 border-t border-border pt-2 text-xs text-muted-foreground">
              <p className="break-words">{labels.approvalTarget}: {approval.targetSummary}</p>
              <p className="break-words">{labels.approvalConsequences}: {approval.consequences}</p>
              <p className="break-words">{labels.approvalPrecondition}: {approval.preconditionSummary}</p>
              {note ? <p role={approval.status === 'unknown' ? 'alert' : 'status'}>{note}</p> : null}
              <pre className="mt-1 max-h-32 overflow-auto whitespace-pre-wrap break-words rounded bg-muted p-2 text-xs">{formatDetail(approval.arguments)}</pre>
            </div>
          </details>
        </li>
      )
    }
    return (
      <li
        key={`approval-${approval.id}`}
        ref={(node) => { approvalCardRefs.current[approval.id] = node }}
        tabIndex={-1}
        aria-labelledby={titleId}
        className="rounded-md border border-border bg-surface p-3 text-sm outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        <div className="flex flex-wrap items-center gap-2">
          <h4 id={titleId} className="min-w-0 break-words font-semibold">{approval.title}</h4>
          <span className={cn(
            'ml-auto rounded-full border border-border px-2 py-0.5 text-xs',
            approval.status === 'completed' ? 'bg-muted' : approval.status === 'failed' || approval.status === 'unknown' || approval.status === 'canceled' ? 'bg-destructive/10' : 'bg-background',
          )}>
            {decisionBusy === approval.id ? labels.approving : approvalStatusLabel(approval)}
          </span>
        </div>
        <dl className="mt-2 flex flex-col gap-1">
          <div>
            <dt className="text-xs font-semibold text-muted-foreground">{labels.approvalTarget}</dt>
            <dd className="break-words">{approval.targetSummary}</dd>
          </div>
          <div>
            <dt className="text-xs font-semibold text-muted-foreground">{labels.approvalConsequences}</dt>
            <dd className="break-words">{approval.consequences}</dd>
          </div>
          <div>
            <dt className="text-xs font-semibold text-muted-foreground">{labels.approvalPrecondition}</dt>
            <dd className="break-words">{approval.preconditionSummary}</dd>
          </div>
        </dl>
        <p className="mt-2 break-words text-xs text-muted-foreground">{approvalModeNote(approval)}</p>
        <div className="mt-2">
          <p className="text-xs font-semibold text-muted-foreground">{labels.approvalArguments}</p>
          <pre className="mt-1 max-h-40 overflow-auto whitespace-pre-wrap break-words rounded bg-muted p-2 text-xs">{formatDetail(approval.arguments)}</pre>
        </div>
        <div className="mt-3 flex flex-wrap items-center gap-2">
          <Button
            type="button"
            className="min-h-11"
            disabled={!decisionAllowed}
            aria-label={`${labels.approve}: ${approval.title} — ${approval.targetSummary}`}
            onClick={() => void onApprovalDecision(approval, 'approve')}
          >
            {decisionBusy === approval.id ? labels.approving : labels.approve}
          </Button>
          <Button
            type="button"
            variant="outline"
            className="min-h-11"
            disabled={!decisionAllowed}
            aria-label={`${labels.reject}: ${approval.title} — ${approval.targetSummary}`}
            onClick={() => void onApprovalDecision(approval, 'reject')}
          >
            {labels.reject}
          </Button>
        </div>
        {!context?.canUse ? <p className="mt-2 text-xs text-muted-foreground">{labels.approvalUnavailableNote}</p> : null}
        {note ? <p role={approval.status === 'unknown' ? 'alert' : 'status'} className="mt-2 break-words text-xs text-muted-foreground">{note}</p> : null}
      </li>
    )
  }
  const renderMessage = (message: (typeof messages)[number]) => {
    const thinking = message.role === 'thinking'
    const user = message.role === 'user'
    const thinkingOpen = Boolean(openThinking[message.id])
    return (
      <div key={message.id} className={user ? 'rounded-lg bg-muted px-3 py-2' : thinking ? 'py-1' : 'py-1'}>
        {thinking ? (
          <details open={thinkingOpen} onToggle={(event) => {
            const next = event.currentTarget.open
            if (next !== thinkingOpen) setOpenThinking((current) => ({ ...current, [message.id]: next }))
          }}>
            <summary className="flex min-h-9 cursor-pointer list-none items-center gap-2 text-xs text-muted-foreground">
              {message.status === 'generating' ? <span className="size-1.5 shrink-0 animate-pulse rounded-full bg-primary" aria-hidden="true" /> : null}
              <span className="font-medium text-foreground">{labels.thinking}</span>
              <span className="ml-auto">{thinkingOpen ? labels.hideThinking : labels.showThinking}</span>
            </summary>
            <p className="whitespace-pre-wrap break-words pb-2 text-xs text-muted-foreground">{message.content}</p>
          </details>
        ) : user ? (
          <>
            <p className="whitespace-pre-wrap break-words text-sm">{message.content}</p>
            {message.references && message.references.length > 0 ? (
              <ul className="mt-2 flex list-none flex-wrap gap-2 p-0" aria-label={labels.references}>
                {message.references.map((reference, index) => (
                  <li
                    key={`${reference.kind}-${reference.type}-${index}`}
                    className={cn(
                      'flex max-w-full min-w-0 flex-col rounded-full border px-3 py-1 text-xs',
                      reference.available ? 'border-border bg-background' : 'border-destructive/50 bg-destructive/10 text-destructive',
                    )}
                  >
                    <span className="min-w-0 break-words font-medium">
                      {reference.available ? (reference.label || labels.referencePending) : labels.referenceUnavailableShort}
                    </span>
                    {reference.available && reference.summary ? (
                      <span className="min-w-0 break-words text-muted-foreground">{reference.summary}</span>
                    ) : null}
                  </li>
                ))}
              </ul>
            ) : null}
          </>
        ) : (
          <>
            {message.content ? <MarkdownContent content={message.content} /> : message.status === 'generating' ? <p className="text-xs text-muted-foreground">{activeStatus}</p> : null}
            {message.status !== 'complete' && message.content ? (
              <p className="mt-2 text-xs text-muted-foreground">{labels[`status_${message.status}` as keyof typeof labels] ?? ''}</p>
            ) : null}
          </>
        )}
      </div>
    )
  }
  return (
    <aside
      ref={panelRef}
      id="assistant-panel"
      role="region"
      aria-label={labels.title}
      tabIndex={-1}
      onKeyDown={(event) => {
        if (event.key === 'Escape') {
          const target = event.target instanceof Element ? event.target : null
          if (event.defaultPrevented || target?.closest('[role="menu"], [role="listbox"], [role="dialog"]')) return
          event.stopPropagation()
          onClose()
          return
        }
        if (['End', 'Home', 'PageUp', 'PageDown', 'ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', ' '].includes(event.key)) {
          event.stopPropagation()
        }
      }}
      style={{ ['--assistant-panel-width' as string]: `${panelWidth}px` }}
      className={cn(
        'fixed inset-0 z-50 flex flex-col overflow-hidden bg-background text-foreground outline-none',
        'lg:left-auto lg:top-(--topbar-h) lg:right-0 lg:bottom-0 lg:z-20 lg:w-(--assistant-panel-width) lg:max-w-(--max-width-assistant-panel) lg:border-l lg:border-border',
      )}
    >
      <div
        role="separator"
        aria-orientation="vertical"
        aria-label={labels.resizePanel}
        className="absolute inset-y-0 left-0 z-10 hidden w-2 -translate-x-1/2 cursor-col-resize touch-none lg:block"
        onPointerDown={(event) => {
          resizeState.current = { startX: event.clientX, startWidth: panelWidth }
          event.currentTarget.setPointerCapture(event.pointerId)
        }}
        onPointerMove={(event) => {
          if (!resizeState.current) return
          const next = clampAssistantPanelWidth(resizeState.current.startWidth + resizeState.current.startX - event.clientX, window.innerWidth)
          setPanelWidth(next)
          storeAssistantPanelWidth(next)
        }}
        onPointerUp={(event) => {
          resizeState.current = null
          if (event.currentTarget.hasPointerCapture(event.pointerId)) event.currentTarget.releasePointerCapture(event.pointerId)
        }}
        onPointerCancel={() => { resizeState.current = null }}
      />
      <header className="flex items-center gap-2 border-b border-border px-3 py-2">
        {panelView === 'conversations' ? (
          <Button type="button" variant="ghost" size="sm" className="min-h-11 shrink-0 px-2" onClick={() => setPanelView('chat')}>
            ← {labels.backToChat}
          </Button>
        ) : null}
        <h2 className="mr-auto min-w-0 truncate text-base font-semibold">{panelView === 'conversations' ? labels.conversations : labels.title}</h2>
        <span role="status" aria-live="polite" aria-atomic="true" className="truncate text-xs text-muted-foreground">{activeStatus}</span>
        <Button type="button" variant="ghost" size="sm" className="min-h-11 shrink-0 px-2" onClick={onClose} aria-label={labels.closeAssistant}>×</Button>
      </header>
      <details className="border-b border-border">
        <summary className="flex min-h-11 cursor-pointer items-center gap-2 px-3 text-xs text-muted-foreground">
          <span>{labels.newConversation} / {labels.conversations}</span>
          {budget ? <span className="ml-auto">{formatCentsUSD(budget.remainingCents)}</span> : null}
        </summary>
        <div className="flex flex-wrap items-center gap-2 px-3 pb-3 text-sm">
          <Button type="button" variant="outline" size="sm" className="min-h-11" onClick={onNewConversation}>{labels.newConversation}</Button>
          <Button type="button" variant="outline" size="sm" className="min-h-11" onClick={() => { setPanelView('conversations'); setConversationPage(1) }}>{labels.conversations}</Button>
          {budget ? (
            <div role="group" aria-label={labels.budgetTitle} className="mt-2 w-full text-xs text-muted-foreground">
              <p className="font-medium text-foreground">{labels.budgetTitle}: {formatCentsUSD(budget.remainingCents)} {labels.budgetRemainingOf} {formatCentsUSD(budget.capCents)}</p>
              <p className="mt-1 break-words">{labels.budgetActual}: {formatCentsUSD(budget.actualCents)} · {labels.budgetEstimated}: {formatCentsUSD(budget.estimatedCents)}{budget.reservedCents > 0 ? <> · {labels.budgetReserved}: {formatCentsUSD(budget.reservedCents)}</> : null}{budget.unknownCents > 0 ? <> · {labels.budgetUnknown}: {formatCentsUSD(budget.unknownCents)}</> : null}</p>
              <p className="mt-1 break-words">{labels.budgetReset}: {formatUTCReset(budget.resetsAt)}</p>
            </div>
          ) : null}
        </div>
      </details>
      {panelView === 'conversations' ? (
        <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-hidden p-3">
          <form
            role="search"
            className="flex items-center gap-2"
            onSubmit={(event) => {
              event.preventDefault()
              setConversationSearch(conversationSearchInput.trim())
              setConversationPage(1)
            }}
          >
            <label htmlFor="assistant-conversation-search" className="sr-only">{labels.searchConversations}</label>
            <Input
              id="assistant-conversation-search"
              type="search"
              value={conversationSearchInput}
              onChange={(event) => setConversationSearchInput(event.target.value)}
              placeholder={labels.searchConversations}
              className="min-h-10"
            />
            <Button type="submit" variant="outline" size="sm" className="min-h-10">{labels.searchConversations}</Button>
          </form>
          {conversationListLoading ? <p role="status" className="text-sm text-muted-foreground">{labels.loading}</p> : null}
          {conversationListError ? <Alert role="alert" variant="destructive"><span>{conversationListError}</span></Alert> : null}
          {!conversationListLoading && !conversationListError && conversationList.length === 0 ? (
            <p className="text-sm text-muted-foreground">{labels.conversationsEmpty}</p>
          ) : null}
          <ul className="flex min-h-0 flex-1 list-none flex-col gap-1 overflow-y-auto overscroll-contain p-0">
            {conversationList.map((conversation) => {
              const pending = conversation.deletionState === 'deletion_pending'
              return (
                <li key={conversation.id}>
                  <Button
                    type="button"
                    variant={conversation.id === conversationId ? 'secondary' : 'ghost'}
                    className="h-auto min-h-11 w-full justify-start whitespace-normal text-left"
                    disabled={pending}
                    onClick={() => onSelectConversation(conversation.id)}
                  >
                    <span className="min-w-0 break-words">{conversation.title || labels.newConversation}</span>
                  </Button>
                </li>
              )
            })}
          </ul>
          <div className="flex items-center justify-between gap-2 text-sm">
            <Button type="button" variant="outline" size="sm" className="min-h-9" disabled={conversationPage <= 1 || conversationListLoading} onClick={() => setConversationPage((page) => Math.max(1, page - 1))}>
              {labels.previousPage}
            </Button>
            <Link to={conversationsHref ?? `/workspaces/${workspaceId}/conversations`} className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }), 'min-h-9', focusRingClass)}>
              {labels.conversations}
            </Link>
            <Button type="button" variant="outline" size="sm" className="min-h-9" disabled={conversationPage * 20 >= conversationTotal || conversationListLoading} onClick={() => setConversationPage((page) => page + 1)}>
              {labels.nextPage}
            </Button>
          </div>
        </div>
      ) : (
        <>
      {modeExplanation ? <p id="assistant-mode-help" role="status" aria-live="polite" className="sr-only">{modeExplanation}</p> : null}
      <p role="status" aria-live="polite" aria-atomic="true" className="sr-only">{approvalAnnouncement}</p>
      {loadError ? <Alert role="alert" variant="destructive" className="m-3"><span>{loadError}</span></Alert> : null}
      {approvalError ? <Alert role="alert" variant="destructive" className="m-3"><span>{approvalError}</span></Alert> : null}
      {error ? <Alert role="alert" variant="destructive" className="m-3"><span>{error}</span></Alert> : null}
      {hasUnavailableReference ? <Alert role="alert" variant="warning" className="m-3"><span>{labels.referenceUnavailable}</span></Alert> : null}
      {referenceError ? <Alert role="alert" variant="destructive" className="m-3"><span>{referenceError}</span></Alert> : null}
      {context?.canUse && budgetBlocked ? (
        <Alert variant="warning" role="status" className="m-3"><span>{budgetBlockMessage} {labels.budgetOwnerAction}</span></Alert>
      ) : null}
      {context && !context.canUse ? (
        <Alert role="status" className="m-3">
          <span>{context.reason === 'access_denied' ? `${labels.accessDenied} ${labels.accessDeniedBody}` : context.reason === 'activation_blocked' ? labels.activationBlocked : context.reason === 'restore_replay_required' ? labels.restoreUnavailable : `${labels.unavailable} ${labels.unavailableReason}`}</span>
        </Alert>
      ) : null}
      {privacyBlocked || (context?.canUse && allModels.length > 0 && allowedModels.length === 0) ? (
        <Alert variant="warning" role="status" className="m-3">
          <span>{labels.privacyBlocked}</span>
          {canReviewProviders && aiSettingsPage ? (
            <Link
              to="/workspaces/$workspaceId/settings/ai"
              params={{ workspaceId: String(workspaceId) }}
              search={{ tab: 'providers' }}
              className="ml-1 underline"
            >
              {labels.privacySettings}
            </Link>
          ) : null}
        </Alert>
      ) : null}
      {privacyStopped ? (
        <Alert variant="warning" role="alert" className="m-3"><span>{labels.privacyStopped}</span></Alert>
      ) : null}
      {conversationModelUnavailable ? (
        <Alert variant="warning" role="alert" className="m-3"><span>{labels.modelUnavailable}</span></Alert>
      ) : null}
      {newConversationSelectionRequired ? (
        <Alert variant="warning" role="status" className="m-3"><span>{labels.selectionRequired}</span></Alert>
      ) : null}
      {authorityPaused ? (
        <div className="mx-3 mt-3 flex flex-wrap items-center gap-2 rounded-md border border-border bg-surface p-3 text-sm">
          <span>{labels.stoppedAuthority}</span>
          <Button type="button" variant="outline" size="sm" className="min-h-11" onClick={() => void onResume()} disabled={busy !== null || !csrf}>
            {labels.resume}
          </Button>
        </div>
      ) : null}
      <div
        ref={transcriptRef}
        tabIndex={0}
        onWheel={() => {
          if (!composerRef.current?.contains(document.activeElement)) transcriptRef.current?.focus({ preventScroll: true })
        }}
        className="flex-1 overflow-y-auto overscroll-contain px-3 py-3 outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
        aria-label={labels.transcript}
      >
        {messages.length === 0 && toolCalls.length === 0 && approvals.length === 0 ? (
          <div className="flex flex-col gap-2 rounded-md border border-border bg-surface p-4">
            <h3 className="text-base font-semibold">{labels.emptyTitle}</h3>
            <p className="text-sm text-muted-foreground">{labels.emptyBody}</p>
          </div>
        ) : (
          <ol className="flex list-none flex-col gap-4 p-0">
            {turns.map((turn, index) => (
              <li key={turn.user ? turn.user.id : `turn-${index}`} className="flex list-none flex-col gap-2">
                {turn.user ? renderMessage(turn.user) : null}
                {turn.activities.length > 0 ? (
                  <ul className="flex list-none flex-col gap-1 border-l-2 border-border/70 pl-3 p-0">
                    {turn.activities.map((activity) => activity.kind === 'tool'
                      ? renderToolCall(activity.call)
                      : activity.kind === 'thinking'
                        ? <li key={`thinking-${activity.id}`} className="list-none">{renderMessage(activity.message)}</li>
                        : renderApproval(activity.approval))}
                  </ul>
                ) : null}
                {turn.responses.map((message) => renderMessage(message))}
              </li>
            ))}
          </ol>
        )}
        {false && approvals.length > 0 ? (
          <section aria-label={labels.approvalsTitle} className="mt-4 flex flex-col gap-2">
            <h3 className="text-sm font-semibold">{labels.approvalsTitle}</h3>
            <ul className="flex list-none flex-col gap-2 p-0">
              {approvals.map((approval) => {
                const pending = approval.status === 'pending'
                const decisionAllowed = pending && Boolean(context?.canUse && csrf) && decisionBusy === null
                const note = approval.status === 'superseded'
                  ? labels.approvalReplacedNote
                  : approval.status === 'unknown'
                    ? labels.approvalUnknownNote
                    : approval.status === 'canceled'
                      ? labels.approvalCanceledNote
                      : null
                const titleId = `approval-title-${approval.id}`
                if (!pending) {
                  return (
                    <li key={approval.id} className="rounded-md border border-border bg-surface px-3 py-2 text-sm">
                      <details>
                        <summary className="flex cursor-pointer flex-wrap items-center gap-2 text-xs">
                          <span className="font-medium text-foreground">{approval.title}</span>
                          <span className="text-muted-foreground">{approvalStatusLabel(approval)}</span>
                          <span className="ml-auto break-words text-muted-foreground">{approvalModeNote(approval)}</span>
                        </summary>
                        <div className="mt-2 flex flex-col gap-1 border-t border-border pt-2 text-xs text-muted-foreground">
                          <p className="break-words">{labels.approvalTarget}: {approval.targetSummary}</p>
                          <p className="break-words">{labels.approvalConsequences}: {approval.consequences}</p>
                          <p className="break-words">{labels.approvalPrecondition}: {approval.preconditionSummary}</p>
                          {note ? <p role={approval.status === 'unknown' ? 'alert' : 'status'}>{note}</p> : null}
                          <pre className="mt-1 max-h-32 overflow-auto whitespace-pre-wrap break-words rounded bg-muted p-2 text-xs">{formatDetail(approval.arguments)}</pre>
                        </div>
                      </details>
                    </li>
                  )
                }
                return (
                  <li
                    key={approval.id}
                    ref={(node) => { approvalCardRefs.current[approval.id] = node }}
                    tabIndex={-1}
                    aria-labelledby={titleId}
                    className="rounded-md border border-border bg-surface p-3 text-sm outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                  >
                    <div className="flex flex-wrap items-center gap-2">
                      <h4 id={titleId} className="min-w-0 break-words font-semibold">{approval.title}</h4>
                      <span className={cn(
                        'ml-auto rounded-full border border-border px-2 py-0.5 text-xs',
                        approval.status === 'completed' ? 'bg-muted' : approval.status === 'failed' || approval.status === 'unknown' || approval.status === 'canceled' ? 'bg-destructive/10' : 'bg-background',
                      )}>
                        {decisionBusy === approval.id ? labels.approving : approvalStatusLabel(approval)}
                      </span>
                    </div>
                    <dl className="mt-2 flex flex-col gap-1">
                      <div>
                        <dt className="text-xs font-semibold text-muted-foreground">{labels.approvalTarget}</dt>
                        <dd className="break-words">{approval.targetSummary}</dd>
                      </div>
                      <div>
                        <dt className="text-xs font-semibold text-muted-foreground">{labels.approvalConsequences}</dt>
                        <dd className="break-words">{approval.consequences}</dd>
                      </div>
                      <div>
                        <dt className="text-xs font-semibold text-muted-foreground">{labels.approvalPrecondition}</dt>
                        <dd className="break-words">{approval.preconditionSummary}</dd>
                      </div>
                    </dl>
                    <p className="mt-2 break-words text-xs text-muted-foreground">{approvalModeNote(approval)}</p>
                    <div className="mt-2">
                      <p className="text-xs font-semibold text-muted-foreground">{labels.approvalArguments}</p>
                      <pre className="mt-1 max-h-40 overflow-auto whitespace-pre-wrap break-words rounded bg-muted p-2 text-xs">{formatDetail(approval.arguments)}</pre>
                    </div>
                    {pending ? (
                      <div className="mt-3 flex flex-wrap items-center gap-2">
                        <Button
                          type="button"
                          className="min-h-11"
                          disabled={!decisionAllowed}
                          aria-label={`${labels.approve}: ${approval.title} — ${approval.targetSummary}`}
                          onClick={() => void onApprovalDecision(approval, 'approve')}
                        >
                          {decisionBusy === approval.id ? labels.approving : labels.approve}
                        </Button>
                        <Button
                          type="button"
                          variant="outline"
                          className="min-h-11"
                          disabled={!decisionAllowed}
                          aria-label={`${labels.reject}: ${approval.title} — ${approval.targetSummary}`}
                          onClick={() => void onApprovalDecision(approval, 'reject')}
                        >
                          {labels.reject}
                        </Button>
                      </div>
                    ) : null}
                    {pending && !context?.canUse ? <p className="mt-2 text-xs text-muted-foreground">{labels.approvalUnavailableNote}</p> : null}
                    {note ? <p role={approval.status === 'unknown' ? 'alert' : 'status'} className="mt-2 break-words text-xs text-muted-foreground">{note}</p> : null}
                  </li>
                )
              })}
            </ul>
          </section>
        ) : null}
        {false && toolCalls.length > 0 ? (
          <section aria-label={labels.toolActivity} className="mt-4 flex flex-col gap-2">
            <h3 className="text-sm font-semibold">{labels.toolActivity}</h3>
            <ul className="flex list-none flex-col gap-2 p-0">
              {toolCalls.map((call) => {
                const detailsOpen = openToolDetail === call.callId
                const detail = toolDetails[call.callId]
                const detailRegionId = `tool-detail-${call.callId}`
                return (
                  <li key={call.callId} className="rounded-md border border-border bg-surface p-2 text-sm">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="min-w-0 break-words font-medium">{call.title || call.toolName}</span>
                      <span className={cn(
                        'rounded-full border border-border px-2 py-0.5 text-xs',
                        call.status === 'completed' ? 'bg-muted' : call.status === 'failed' || call.status === 'unknown' ? 'bg-destructive/10' : 'bg-background',
                      )}>{toolStatusLabel(call.status)}</span>
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        className="ml-auto min-h-11"
                        aria-expanded={detailsOpen}
                        aria-controls={detailRegionId}
                        onClick={() => void onToggleToolDetail(call)}
                      >
                        {detailsOpen ? labels.hideDetails : labels.toolDetails}
                      </Button>
                    </div>
                    {call.summary ? <p className="mt-1 break-words text-xs text-muted-foreground">{call.summary}</p> : null}
                    {detailsOpen ? (
                      <div id={detailRegionId} role="region" aria-label={`${labels.toolDetails}: ${call.title || call.toolName}`} className="mt-2 flex flex-col gap-2 border-t border-border pt-2">
                        {toolDetailLoading === call.callId ? (
                          <p role="status" className="text-xs text-muted-foreground">{labels.toolLoading}</p>
                        ) : toolDetailError?.callId === call.callId ? (
                          <Alert role="alert" variant="destructive"><span>{toolDetailError.message}</span></Alert>
                        ) : detail ? (
                          <>
                            <p className="break-words text-xs text-muted-foreground">{labels.toolName}: {detail.toolName}</p>
                            <p className="break-words text-xs text-muted-foreground">{labels.toolDetailsNote}</p>
                            <div>
                              <p className="text-xs font-semibold">{labels.toolArguments}</p>
                              <pre className="mt-1 max-h-40 overflow-auto whitespace-pre-wrap break-words rounded bg-muted p-2 text-xs">{formatDetail(detail.arguments)}</pre>
                            </div>
                            {detail.detail ? (
                              <div>
                                <p className="text-xs font-semibold">{labels.toolResult}</p>
                                <pre className="mt-1 max-h-60 overflow-auto whitespace-pre-wrap break-words rounded bg-muted p-2 text-xs">{formatDetail(detail.detail)}</pre>
                              </div>
                            ) : null}
                          </>
                        ) : (
                          <p className="text-xs text-muted-foreground">{labels.toolUnavailable}</p>
                        )}
                      </div>
                    ) : null}
                  </li>
                )
              })}
            </ul>
          </section>
        ) : null}
      </div>
      <form
        className="flex flex-col gap-2 border-t border-border p-3"
        onSubmit={(event) => {
          event.preventDefault()
          void onSend()
        }}
      >
        {references.length > 0 ? (
          <div className="flex flex-col gap-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="text-sm font-medium">{labels.references}</p>
              {referenceResolving ? (
                <p role="status" className="text-xs text-muted-foreground">{labels.checkingReferences}</p>
              ) : null}
            </div>
            <ul className="flex list-none flex-wrap gap-2 p-0" aria-label={labels.references}>
              {references.map((reference, index) => {
                const display = referenceDisplay(reference)
                const unavailable = display.available === false
                const label = unavailable ? labels.referenceUnavailableShort : (display.label || reference.label || labels.referencePending)
                const summary = unavailable ? '' : display.summary
                return (
                  <li
                    key={reference.key}
                    className={cn(
                      'flex max-w-full min-w-0 items-center gap-2 rounded-full border px-3 py-1 text-sm',
                      unavailable ? 'border-destructive/50 bg-destructive/10 text-destructive' : 'border-border bg-muted',
                    )}
                  >
                    <span className="min-w-0 break-words">
                      <span className="block max-w-full break-words font-medium">{label}</span>
                      {summary ? <span className="block max-w-full break-words text-xs text-muted-foreground">{summary}</span> : null}
                    </span>
                    <Button
                      ref={(node) => {
                        if (node) chipRefs.current.set(reference.key, node)
                        else chipRefs.current.delete(reference.key)
                      }}
                      type="button"
                      variant="ghost"
                      size="sm"
                      className="min-h-11 min-w-11 shrink-0 px-2"
                      aria-label={`${labels.removeReferenceNamed.replace('{label}', label)}${references.length > 1 ? ` (${index + 1})` : ''}`}
                      onClick={() => onRemoveReference(reference)}
                    >
                      ×
                    </Button>
                  </li>
                )
              })}
            </ul>
          </div>
        ) : null}
        <div className="rounded-xl border border-border bg-background p-2 focus-within:ring-2 focus-within:ring-ring focus-within:ring-offset-1">
          <label htmlFor="assistant-composer" className="sr-only">{labels.composer}</label>
          <div
            ref={composerRef}
            id="assistant-composer"
            role="textbox"
            aria-multiline="true"
            aria-label={labels.composer}
            aria-describedby="assistant-stop-note"
            aria-disabled={!context?.canUse}
            contentEditable={context?.canUse ? 'plaintext-only' : false}
            suppressContentEditableWarning
            data-placeholder={labels.composerPlaceholder}
            onInput={(event) => {
              const el = event.currentTarget
              onDraftChange(el.textContent ?? '')
              el.style.height = 'auto'
              el.style.height = `${Math.min(160, Math.max(44, el.scrollHeight))}px`
            }}
            onPaste={(event) => {
              event.preventDefault()
              const text = event.clipboardData.getData('text/plain')
              if (text) document.execCommand('insertText', false, text)
            }}
            onKeyDown={(event) => {
              if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
                event.preventDefault()
                void onSend()
              }
            }}
            className="min-h-11 max-h-40 w-full overflow-y-auto whitespace-pre-wrap break-words px-1 py-1 text-sm outline-none empty:before:pointer-events-none empty:before:text-muted-foreground empty:before:placeholder-content"
          />
          <div className="mt-1 flex min-w-0 items-center gap-0.5">
            {context?.canUse && allowedModels.length > 0 ? (() => {
              const currentLabel = selectedOption ? (
                (() => {
                  const meta = selectedOption as typeof selectedOption & { displayName?: string; provider?: string }
                  return meta.displayName ? `${meta.displayName}${meta.provider ? ` · ${meta.provider}` : ''}` : selectedOption.model
                })()
              ) : labels.selectModel
              const trigger = (
                <span className="flex min-w-0 items-center gap-1">
                  <span className="max-w-36 truncate">{currentLabel}</span>
                  {selectedLevels.length > 0 && selectionReasoning ? (
                    <span className="shrink-0 text-muted-foreground">· {reasoningLabel(selectionReasoning)}</span>
                  ) : null}
                  <ChevronDown size={14} aria-hidden="true" className="shrink-0" />
                </span>
              )
              const locked = selectionBusy || busy !== null || active
              if (locked) {
                return <span className="flex min-h-8 min-w-0 items-center px-2 py-1 text-xs text-muted-foreground">{trigger}</span>
              }
              return (
                <Menu
                  triggerLabel={labels.modelAndThinking}
                  align="start"
                  triggerClassName="min-h-8 min-w-0 border-0 bg-transparent px-2 py-1 text-xs font-normal shadow-none hover:bg-muted"
                  trigger={trigger}
                  items={[
                    {
                      type: 'group',
                      label: labels.model,
                      items: allowedModels.map((option) => {
                        const meta = option as typeof option & { displayName?: string; provider?: string }
                        return {
                          value: `model:${option.model}`,
                          label: meta.displayName ? `${meta.displayName}${meta.provider ? ` · ${meta.provider}` : ''}` : option.model,
                          current: option.model === selectionModel,
                          onSelect: () => onModelSelect(option.model),
                        }
                      }),
                    },
                    ...(selectedOption && selectedLevels.length > 0 ? [{
                      type: 'group' as const,
                      label: labels.reasoning,
                      items: selectedLevels.map((level) => ({
                        value: `reasoning:${level}`,
                        label: reasoningLabel(level),
                        current: level === selectionReasoning,
                        onSelect: () => onReasoningSelect(level),
                      })),
                    }] : []),
                  ]}
                />
              )
            })() : null}
            <label htmlFor="assistant-mode-select" className="sr-only">{labels.mode}</label>
            <Select
              id="assistant-mode-select"
              value={effectiveMode}
              disabled={!context?.canUse || modeBusy || busy !== null || active}
              aria-describedby="assistant-mode-help"
              aria-label={labels.mode}
              onValueChange={(next) => {
                if (typeof next === 'string') void onModeSelect(next as 'require_approval' | 'auto' | 'unrestricted')
              }}
              items={[
                { value: 'require_approval', label: labels.modeRequireApproval },
                { value: 'auto', label: labels.modeAuto, disabled: !autoAllowed },
                { value: 'unrestricted', label: labels.modeUnrestricted, disabled: !unrestrictedAllowed || !view || !conversationId },
              ]}
              className="min-h-8 min-w-0 w-auto max-w-36 border-0 bg-transparent px-2 py-1 text-xs shadow-none hover:bg-muted disabled:bg-transparent"
            />
            <div className="ml-auto flex shrink-0 items-center gap-1">
              {active ? (
                <Button type="button" variant="ghost" size="sm" className="min-h-9 px-2" onClick={() => void onStop()} disabled={busy !== null}>
                  {busy === 'stop' ? labels.stopping : labels.stop}
                </Button>
              ) : null}
              <Button type="submit" size="sm" className="min-h-9 px-3" disabled={!canSend}>
                {busy === 'send' ? labels.sending : labels.send}
              </Button>
            </div>
          </div>
        </div>
        <p id="assistant-stop-note" className="sr-only">{labels.stopNote}</p>
      </form>
        </>
      )}
      <Dialog
        open={confirmUnrestrictedOpen}
        onClose={() => setConfirmUnrestrictedOpen(false)}
        title={labels.modeActivationTitle}
        closeLabel={labels.closeDialog}
        size="md"
      >
        <p className="break-words text-sm">{labels.modeActivationBody}</p>
        {exceptionScope.length > 0 ? (
          <>
            <p className="mt-2 break-words text-sm font-medium">{labels.exceptionScopeLabel}</p>
            <ul className="mt-1 list-disc pl-5 text-sm">
              {exceptionScope.map((entry) => (
                <li key={entry.action} className="break-words">{entry.title} — {entry.riskClass}</li>
              ))}
            </ul>
            <p className="mt-2 break-words text-sm text-muted-foreground">{labels.exceptionScopeNote}</p>
          </>
        ) : null}
        <p className="break-words text-sm font-medium">
          {labels.modeActivationNamed.replace('{title}', view?.conversation.title || labels.untitledConversation)}
        </p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="outline" className="min-h-11" onClick={() => setConfirmUnrestrictedOpen(false)}>
            {labels.modeActivationCancel}
          </Button>
          <Button type="button" className="min-h-11" disabled={modeBusy || !unrestrictedAllowed} onClick={() => void onConfirmUnrestricted()}>
            {labels.modeActivationConfirm}
          </Button>
        </div>
      </Dialog>
    </aside>
  )
}
