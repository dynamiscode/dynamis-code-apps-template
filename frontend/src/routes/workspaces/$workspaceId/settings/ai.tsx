import { Alert } from '../../../../components/ui/alert'
import { Badge } from '../../../../components/ui/badge'
import { Button } from '../../../../components/ui/button'
import { Checkbox } from '../../../../components/ui/checkbox'
import { Collapsible } from '../../../../components/ui/collapsible'
import { Dialog } from '../../../../components/ui/dialog'
import { Input } from '../../../../components/ui/input'
import { Select } from '../../../../components/ui/select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '../../../../components/ui/tabs'
import { FIELD_CLASS, PasswordField, busyFormOptions, useAppForm } from '../../../../lib/app-form'
import { parseRouteId } from '../../../../lib/route-id'
import { RoutePending, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { createLabels, withCommonLabels, useLabels, useLocale } from '../../../../lib/locale'
import { PageHeader } from '../../../../components/PageHeader'
import { AIModelsPanel, AIProvidersPanel } from '../../../../components/AIProviderModels'
import { ServerColumnSelector, loadRouteListColumns, visibleColumnPrefs, type ListColumnsState } from '../../../../components/ColumnSelector'
import { panelVariants } from '../../../../components/ui/panel'
import { headingPageClass, headingSectionClass, pageStackClass, textLinkClass } from '../../../../lib/table-classes'
import { useErrorNotice } from '../../../../lib/use-error-notice'
import { AI_REASONING_LEVELS, aiDraftStatus, type AIDraftStatus, autoAccessChanges, budgetState, effectiveMemberAccess, effectiveMemberAutoAccess, effectiveMemberUnrestrictedAccess, formatCentsAsUSD, formatCentsUSD, formatUTCReset, formatUSDPerMillionFromMicros, parseLimitInteger, parseUSDPerMillionToMicros, parseUSDToCents, reconcileAIPreference, reconcileAISave, revokedMembers, unrestrictedAccessChanges, type AIReconcileResult, type AIModelChoice, type AIReasoningLevel, type AIRoleGrant, type AISaveDraft } from '../../../../lib/ai-settings'
import {
  disableWorkspaceAISettings,
  enableWorkspaceAISettings,
  saveWorkspaceAISettings,
  updateWorkspaceAISkills,
  updateWorkspaceAIExceptions,
  workspaceAISettingsOptions,
  workspaceAISkillsOptions,
  workspaceAIExceptionsOptions,
} from '../../../../server/ai-settings'
import type { WorkspaceAIExceptions, WorkspaceAIMemberAccess, WorkspaceAISettings, WorkspaceAISkills } from '../../../../server/private-ui-types'
import { useQueryClient, useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { useSelector } from '@tanstack/react-form'
import { createFileRoute, Link, useBlocker, useNavigate } from '@tanstack/react-router'
import { useCallback, useEffect, useRef, useState } from 'react'
import { z } from 'zod'
import { defineSettingsScope, defineSettingsPage } from '../../../../settings/types'

const LABELS = withCommonLabels({
    title: 'AI assistant', subtitle: 'Workspace setup',
    signedOut: 'Sign in to view AI settings.',
    intro: 'Configure optional AI for this workspace. Saving stores this workspace configuration only; it does not contact OpenAI or verify the provider, model, credentials, or deployment. AI stays unavailable to members until installation verification is complete.',
    statusTitle: 'AI status',
    statusDisabled: 'Disabled', statusDisabledExplain: 'No AI configuration is saved for this workspace.',
    statusConfigurationIncomplete: 'Configuration incomplete', statusConfigurationIncompleteExplain: 'Some provider, credential, model, or spending configuration is missing. Complete it before enabling AI.',
    statusReady: 'Ready', statusReadyExplain: 'The provider, credential, model, and spending limits are saved. Review them and enable AI when ready.',
    statusUnavailable: 'Unavailable', statusUnavailableExplain: 'The saved provider credential cannot be read with the configured encryption keys. Replace the key or restore the deployment encryption key.',
    statusActivationBlocked: 'Activation blocked', statusActivationBlockedExplain: 'Your saved preference is enabled, but installation verification has not opened AI for real users. No AI requests are sent.',
    statusEnabled: 'Enabled', statusEnabledExplain: 'Your saved preference is enabled and installation verification is open.',
    savedPreference: 'Saved preference', preferenceEnabled: 'Enabled', preferenceDisabled: 'Disabled',
    activationGate: 'Installation activation', gateClosed: 'Closed — activation blocked until release verification', gateOpen: 'Open',
    connectionSection: 'Connection', provider: 'Provider', providerOpenAI: 'OpenAI',
    providerHelp: 'OpenAI is the first approved provider. Saving stores the workspace configuration without contacting OpenAI.',
    apiKey: 'Provider API key', apiKeySaved: 'A provider key is saved.', apiKeyNotSaved: 'No provider key is saved.',
    apiKeyHelp: 'Stored encrypted and never shown again. Leave blank to keep the saved key. Replacing the key rotates the workspace credential.',
    showKey: 'Show API key',
    modelSection: 'Model', model: 'Model identifier', modelHelp: 'Enter the workspace-approved model identifier. Saving does not verify that the model exists or is available.',
    spendingSection: 'Spending', workspaceBudget: 'Workspace monthly budget (USD)', userBudget: 'User monthly budget (USD)',
    budgetHelp: 'Enter a USD amount with up to two decimals, or 0 to leave unset. Proposed defaults are 50 per workspace and 10 per user. Caps reset at 00:00 UTC on the first day of each month.',
    invalidBudget: 'Enter a USD amount with up to two decimals.',
    reviewSection: 'Review and enable', providerLabel: 'Provider', modelLabel: 'Model', limitsLabel: 'Limits', notSet: 'Not set',
    retentionNotice: 'Data sent to OpenAI is subject to the provider account and retention terms. Setting store: false does not guarantee zero retention; OpenAI may retain abuse-monitoring data for up to 30 days. Review provider terms, data handling, region, and retention before activation.',
    skillsSection: 'Assistant skills', skillsIntro: 'Platform-maintained skills provide guidance for future assistant calls. You can enable or disable each skill. Skills never grant permissions, approve actions, or change workspace policy.', skillsFutureNote: 'Changes are saved only when you choose Save skills, and apply to future assistant calls. Existing conversations and past tool activity are unchanged. Managing skills does not give you access to any member conversation.', skillEnabled: 'Enabled', skillDisabled: 'Disabled', saveSkills: 'Save skills', savingSkills: 'Saving…', skillsSaved: 'Skill settings saved. Future assistant calls use the updated guidance.', skillsStale: 'Skill settings changed while you were saving. Review the current skills and try again.', skillsDenied: 'Only the workspace owner can manage skills.', skillsUnableSave: 'Unable to save skill settings.', skillsUnavailable: 'Unable to load platform-maintained skills.',
    save: 'Save configuration', saving: 'Saving…', saved: 'AI settings saved.',
    enable: 'Enable AI', enabling: 'Enabling…', enabledSaved: 'Enable preference saved. AI remains blocked until installation verification is complete.', enabledActive: 'AI enabled.',
    disable: 'Disable AI', disabling: 'Disabling…', disabledSaved: 'AI disabled. New requests cannot proceed and pending approvals cannot proceed.',
    enableBlocked: 'Configure the provider key, model, and both spending limits before enabling AI.',
    disableTitle: 'Disable AI?', closeDialog: 'Close',
    disableExplain: 'Disabling takes effect immediately without a deployment. New AI requests are blocked, and pending approvals cannot proceed and are canceled when access is revoked. Existing completed actions are not undone.',
    disableConfirm: 'Disable AI', disableCancel: 'Keep enabled',
    invalid: 'Check the highlighted fields, then try again.',
    stale: 'AI settings changed while you were saving. Review the current settings and try again.',
    secretKey: 'Secret encryption is not configured. Set ENCRYPTION_KEY and restart the server.',
    incomplete: 'Configure the provider key, model, and spending limits before enabling AI.',
    unavailable: 'The saved provider credential cannot be read with the configured encryption keys.',
    confirmationRequired: 'Confirm that you want to disable AI.',
    deniedSave: 'Only the workspace owner can manage AI settings.',
    unableSave: 'Unable to save workspace AI settings.',
    unableRefresh: 'Unable to refresh AI settings. Reload after saving your changes.',
    ambiguousSaved: 'The save response was interrupted. Re-reading the saved settings confirmed the change was stored.',
    ambiguousNotSaved: 'The save response was interrupted and the change was not stored. Your entries are still here to try again.',
    ambiguousElsewhere: 'The save response was interrupted and the saved settings changed elsewhere. Your entries are still here; review the current saved settings.',
    modelsSection: 'Allowed models',
    modelsHelp: 'Choose the model identifiers the workspace approves and which reasoning levels each supports. Members can only choose models and reasoning levels listed here. Removing a model stops active runs that use it; their conversations then require explicit reselection.',
    addModel: 'Add model', newModel: 'Model identifier', addModelAction: 'Add to allowlist', removeModel: 'Remove', noModels: 'No models are approved yet.',
    modelIdentifierInvalid: 'Enter a unique model identifier with 100 characters or fewer and no spaces.',
    reasoningLevels: 'Supported reasoning levels', reasoningLow: 'Low', reasoningMedium: 'Medium', reasoningHigh: 'High',
    defaultModel: 'Default model', defaultModelHelp: 'Members follow this model until they choose their own default. It must be on the allowlist.', selectDefaultModel: 'Select a default model',
    accessSection: 'AI access', accessHelp: 'The workspace owner always has access. Grant AI access by role or to individual members. Changes take effect immediately; revoking access stops active work and cancels pending approvals.',
    roleGrants: 'Role grants', ownerAlways: 'Workspace owner — always has access', roleAdmin: 'Admin', roleMember: 'Member', roleViewer: 'Viewer', roleOwner: 'Owner',
    memberGrants: 'Individual member grants', members: 'Workspace members', noMembers: 'No workspace members.',
    currentAccess: 'Current', afterSaving: 'After saving', accessGranted: 'Granted', accessRevoked: 'No access',
    sourceOwner: 'Owner role', sourceRole: 'Role grant', sourceMember: 'Individual grant', sourceRoleAndMember: 'Role and individual grant', sourceNone: 'No grant',
    reviewModels: 'Approved models', reviewAccess: 'Effective access', reasoningNone: 'No separate reasoning level',
    revokeTitle: 'Revoke AI access?', revokeConfirm: 'Revoke access and save', revokeCancel: 'Cancel',
    revokeExplain: 'Saving this change revokes AI access for the members below. New work is blocked immediately, active runs stop, and pending approvals are canceled in the same transaction. Restoring access later does not bring back canceled approvals or stopped runs.',
    revokedMembersLabel: 'Members losing access', revocationConfirmation: 'Confirm the access revocation before saving.',
    limitsSection: 'Request limits', limitsHelp: 'Server-enforced defaults are 20 model requests per user per minute, 100 per workspace per minute, and at most 4,096 output tokens per model request. Owners may lower these bounds; values above the defaults are rejected.',
    userRateLimit: 'Requests per user per minute', workspaceRateLimit: 'Requests per workspace per minute', maxOutputTokens: 'Maximum output tokens per request',
    invalidLimit: 'Enter a whole number within the server bound shown in the help text.',
    modelBillingHelp: 'Enter the approved model input/context token limit and current verified prices in USD per million tokens. Leaving pricing or the input limit at 0 fails closed until an owner completes the catalog.',
    modelInputLimit: 'Max input tokens', modelInputPrice: 'Input USD per 1M tokens', modelOutputPrice: 'Output USD per 1M tokens',
    usageSection: 'Usage this month', usageIntro: 'Server-calculated usage for the current UTC calendar month. Actual billed costs, token-usage estimates, reserved worst-case charges and unknown held charges are shown separately. An unknown charge stays held across month rollover until a provider outcome or authorized reconciliation establishes it.',
    workspaceUsageLabel: 'Workspace usage', capLabel: 'Monthly cap', resetLabel: 'UTC monthly reset', periodStartLabel: 'Period start', remainingLabel: 'Remaining',
    actualLabel: 'Actual billed', estimatedLabel: 'Estimated (usage before bill)', reservedLabel: 'Reserved for pending requests', unknownLabel: 'Unknown held', overageLabel: 'Recorded overage', committedLabel: 'Committed against cap',
    usageBlocked: 'New model requests are blocked', usageAllowed: 'New model requests are allowed while budget remains',
    blockCapExceeded: 'The monthly cap is reached or reserved. New model requests are blocked until the next UTC reset or an owner raises the cap. Already executing tool actions continue.',
    blockUnknownHeld: 'Unknown held charges block new model requests until reconciled or the cap is increased. They do not reset on a timer; already executing tool actions continue.',
    blockOverage: 'An unavoidable overage was recorded. New model requests are blocked until the overage is reconciled or the cap is increased. Already executing tool actions continue.',
    blockOther: 'New model requests are blocked by budget state until the condition is resolved or the cap is increased.',
    memberUsageTitle: 'Member usage', memberUsageHelp: 'Each member can see only their own allowance and usage. Owners see workspace and member totals here.',
    pendingChargesTitle: 'Held and unknown charges', pendingChargesHelp: 'Held worst-case reservations remain charged against caps until authoritative usage or authorized reconciliation establishes the outcome. Unknown charges stay held across restarts and month rollover.',
    pendingHeld: 'Held pending', pendingUnknown: 'Unknown — reconciliation required', pendingEmpty: 'No held or unknown charges.', memberLabel: 'Member',
    autoSection: 'Auto mode', autoHelp: 'Require approval is the default: every change needs explicit approval. Auto mode lets granted members run only server-classified ordinary, low-risk permitted actions without per-action confirmation. High-risk, destructive, financial, external-delivery, credential, access-policy and unclassified actions still require approval. Current role, AI access and workspace policy always apply.',
    autoRoleGrants: 'Auto mode role grants', autoMemberGrants: 'Individual Auto mode grants',
    autoGranted: 'Auto granted', autoNotGranted: 'No Auto',
    autoSourceRole: 'Role Auto grant', autoSourceMember: 'Individual Auto grant', autoSourceRoleAndMember: 'Role and individual Auto grant', autoSourceNone: 'No Auto grant',
    autoReviewTitle: 'Review Auto mode changes?', autoReviewConfirm: 'Confirm Auto mode changes and save', autoReviewCancel: 'Cancel',
    autoReviewExplain: 'Review the members whose effective Auto mode access changes. Require approval remains the default for everyone else.',
    autoReviewGained: 'Gains Auto mode', autoReviewLost: 'Loses Auto mode',
    autoReviewNote: 'Saving applies this immediately. Members who lose Auto mode return to Require approval; active Auto runs stop and pending approvals for them are canceled. Restoring access later does not revive stopped runs or canceled approvals.',
    autoChangedLabel: 'Auto mode access changes', autoConfirmation: 'Review and confirm the Auto mode changes before saving.',
    autoAccess: 'Auto', autoUnavailableForMember: 'Requires AI access',
    unrestrictedSection: 'Unrestricted mode',     unrestrictedHelp: 'Unrestricted mode requires both a live Auto grant and a separate Unrestricted grant. Members explicitly activate it per conversation after a confirmation warning naming the conversation and consequences. Switching conversations, losing Auto or Unrestricted access, demotion, membership loss or disabling AI returns to Require approval. Unrestricted mode alone grants no approval exceptions: only actions you enable below and individually grant to a named member, and that the server has approved for activation, may skip confirmation. Every other action, including high-risk, unclassified and non-delegable controls, still requires human approval.',
    unrestrictedRoleGrants: 'Unrestricted mode role grants', unrestrictedMemberGrants: 'Individual Unrestricted mode grants',
    unrestrictedGranted: 'Unrestricted granted', unrestrictedNotGranted: 'No Unrestricted',
    unrestrictedSourceRole: 'Role Unrestricted grant', unrestrictedSourceMember: 'Individual Unrestricted grant', unrestrictedSourceRoleAndMember: 'Role and individual Unrestricted grant', unrestrictedSourceNone: 'No Unrestricted grant',
    unrestrictedRequiresAuto: 'Requires Auto mode for this grant',
    unrestrictedReviewTitle: 'Review Unrestricted mode changes?', unrestrictedReviewConfirm: 'Confirm Unrestricted mode changes and save', unrestrictedReviewCancel: 'Cancel',
    unrestrictedReviewExplain: 'Review the members whose effective Unrestricted mode access changes. Unrestricted requires both Auto and Unrestricted grants and explicit per-conversation activation. Unrestricted mode itself grants no approval exceptions; only separately enabled and individually granted approved actions may skip confirmation, and all other mandatory approvals remain binding.',
    unrestrictedReviewGained: 'Gains Unrestricted mode', unrestrictedReviewLost: 'Loses Unrestricted mode',
    unrestrictedReviewNote: 'Saving applies this immediately. Losing Unrestricted mode (including by losing Auto) returns affected conversations to Require approval, stops active runs and cancels pending approvals. Restoring access later does not revive stopped runs or canceled approvals.',
    unrestrictedChangedLabel: 'Unrestricted mode access changes', unrestrictedConfirmation: 'Review and confirm the Unrestricted mode changes before saving.',
    unrestrictedAccess: 'Unrestricted',
    exceptionsSection: 'Approval exceptions',
    exceptionsIntro: 'Choose a subset of the server-owned modification-action catalog for this workspace, then grant individual actions to named members. Actions remain off by default. An action marked pending security review cannot be enabled or executed for real users, and Unrestricted mode never grants an exception by itself. All other actions still require human approval.',
    exceptionsCatalogVersion: 'Catalog version',
    exceptionsPending: 'Pending security review — not activatable',
    exceptionsApproved: 'Approved for exceptions',
    exceptionsEnabled: 'Enabled for this workspace',
    exceptionsDisabled: 'Not enabled',
    exceptionsStale: 'Stale catalog entry — review and save again',
    exceptionsRisk: 'Risk',
    exceptionsAudit: 'Audit action',
    exceptionsRecovery: 'Recovery',
    exceptionsSave: 'Review exception changes',
    exceptionsSaving: 'Saving…',
    exceptionsSaved: 'Approval exception settings saved. Existing pending work affected by a revocation was canceled and cannot revive.',
    exceptionsNoActions: 'No modification actions are eligible for exceptions.',
    exceptionsGrantsTitle: 'Named member grants',
    exceptionsGrantsHelp: 'Each grant names one current workspace member and one action enabled for this workspace. Wildcard and role-only grants are not allowed.',
    exceptionsNoGrants: 'No member grants are saved.',
    exceptionsMember: 'Member',
    exceptionsAction: 'Action',
    exceptionsAddGrant: 'Add grant',
    exceptionsRevokeGrant: 'Revoke',
    exceptionsGrantActive: 'Active',
    exceptionsGrantStale: 'Inactive — catalog or enablement changed',
    exceptionsReviewTitle: 'Review approval exception changes?',
    exceptionsReviewExplain: 'Review the exact workspace enablement and named member grants before saving. Members can use these actions automatically only in an active Unrestricted conversation, and only while their grant, membership, role, permissions and the record state remain valid.',
    exceptionsReviewEnabledAdded: 'Actions to enable',
    exceptionsReviewEnabledRemoved: 'Actions to disable and revoke all their grants',
    exceptionsReviewGrantsAdded: 'Member grants to add',
    exceptionsReviewGrantsRemoved: 'Member grants to revoke',
    exceptionsReviewNote: 'Saving applies immediately. Deferred automatic actions for a revoked grant or disabled action are canceled and never revive when access returns. Audit failures roll the change back. Pending security review actions cannot be enabled.',
    exceptionsReviewConfirm: 'Confirm and save exceptions',
    exceptionsReviewCancel: 'Cancel',
    exceptionsConfirmation: 'Review and confirm the approval exception changes before saving.',
    exceptionsStaleError: 'Approval exception settings changed while you were saving. Your unsaved selections are kept; reload the settings to review the current state.',
    exceptionsCatalogStaleError: 'The approval exception catalog changed. Your unsaved selections are kept; reload the settings and review the actions again.',
    exceptionsNotApproved: 'The selected action is not approved for activation.',
    exceptionsNotEnabled: 'Enable the selected action for this workspace before granting it to a member.',
    exceptionsInvalid: 'Choose a valid current member and an enabled action.',
    exceptionsDenied: 'Only the workspace owner can manage approval exceptions.',
    exceptionsUnable: 'Unable to save approval exception settings.',
    exceptionsUnavailable: 'Approval exception settings are unavailable right now.',
    exceptionsRequiresConfirmation: 'Confirm the approval exception changes before saving.',
    exceptionsMembersEmpty: 'No workspace members are available for grants.',
    exceptionsSelectMember: 'Select a member',
    exceptionsSelectAction: 'Select an enabled action',
    exceptionsChooseActionFirst: 'Enable an approved action before adding member grants.',
}, {
    title: 'Asistente de IA', subtitle: 'Configuración del espacio de trabajo',
    signedOut: 'Inicia sesión para ver la configuración de IA.',
    intro: 'Configura la IA opcional para este espacio. Al guardar solo se almacena la configuración del espacio; no se contacta a OpenAI ni se verifican el proveedor, el modelo, las credenciales o el despliegue. La IA sigue no disponible para los miembros hasta que termine la verificación de la instalación.',
    statusTitle: 'Estado de la IA',
    statusDisabled: 'Desactivada', statusDisabledExplain: 'No hay configuración de IA guardada para este espacio.',
    statusConfigurationIncomplete: 'Configuración incompleta', statusConfigurationIncompleteExplain: 'Falta parte de la configuración del proveedor, la credencial, el modelo o el gasto. Complétala antes de activar la IA.',
    statusReady: 'Lista', statusReadyExplain: 'El proveedor, la credencial, el modelo y los límites de gasto están guardados. Revísalos y activa la IA cuando quieras.',
    statusUnavailable: 'No disponible', statusUnavailableExplain: 'La credencial guardada del proveedor no se puede leer con las claves de cifrado configuradas. Sustituye la clave o restaura la clave de cifrado del despliegue.',
    statusActivationBlocked: 'Activación bloqueada', statusActivationBlockedExplain: 'Tu preferencia guardada está activada, pero la verificación de la instalación no ha abierto la IA para usuarios reales. No se envía ninguna solicitud de IA.',
    statusEnabled: 'Activada', statusEnabledExplain: 'Tu preferencia guardada está activada y la verificación de la instalación está abierta.',
    savedPreference: 'Preferencia guardada', preferenceEnabled: 'Activada', preferenceDisabled: 'Desactivada',
    activationGate: 'Activación de la instalación', gateClosed: 'Cerrada — activación bloqueada hasta la verificación de la versión', gateOpen: 'Abierta',
    connectionSection: 'Conexión', provider: 'Proveedor', providerOpenAI: 'OpenAI',
    providerHelp: 'OpenAI es el primer proveedor aprobado. Al guardar se almacena la configuración del espacio sin contactar a OpenAI.',
    apiKey: 'Clave de API del proveedor', apiKeySaved: 'Hay una clave del proveedor guardada.', apiKeyNotSaved: 'No hay ninguna clave del proveedor guardada.',
    apiKeyHelp: 'Se guarda cifrada y no se vuelve a mostrar. Déjala en blanco para conservar la clave guardada. Sustituir la clave rota la credencial del espacio.',
    showKey: 'Mostrar clave de API',
    modelSection: 'Modelo', model: 'Identificador de modelo', modelHelp: 'Escribe el identificador de modelo aprobado para el espacio. Guardar no verifica que el modelo exista o esté disponible.',
    spendingSection: 'Gasto', workspaceBudget: 'Presupuesto mensual del espacio (USD)', userBudget: 'Presupuesto mensual por usuario (USD)',
    budgetHelp: 'Escribe un importe en USD con hasta dos decimales, o 0 para dejarlo sin definir. Los valores propuestos son 50 por espacio y 10 por usuario. Los límites se reinician a las 00:00 UTC del primer día de cada mes.',
    invalidBudget: 'Escribe un importe en USD con hasta dos decimales.',
    reviewSection: 'Revisar y activar', providerLabel: 'Proveedor', modelLabel: 'Modelo', limitsLabel: 'Límites', notSet: 'Sin definir',
    retentionNotice: 'Los datos enviados a OpenAI están sujetos a la cuenta del proveedor y a sus condiciones de retención. Configurar store: false no garantiza retención cero; OpenAI puede retener datos de supervisión de abuso hasta 30 días. Revisa las condiciones del proveedor, el tratamiento de datos, la región y la retención antes de activar.',
    skillsSection: 'Habilidades del asistente', skillsIntro: 'Las habilidades mantenidas por la plataforma orientan las futuras llamadas del asistente. Puedes activar o desactivar cada habilidad. Las habilidades nunca conceden permisos, aprueban acciones ni cambian la política del espacio.', skillsFutureNote: 'Los cambios solo se guardan cuando eliges Guardar habilidades y se aplican a futuras llamadas del asistente. Las conversaciones existentes y la actividad pasada no cambian. Gestionar habilidades no te da acceso a ninguna conversación de miembros.', skillEnabled: 'Activada', skillDisabled: 'Desactivada', saveSkills: 'Guardar habilidades', savingSkills: 'Guardando…', skillsSaved: 'Configuración de habilidades guardada. Las futuras llamadas del asistente usan la orientación actualizada.', skillsStale: 'La configuración de habilidades cambió mientras guardabas. Revisa las habilidades actuales e inténtalo de nuevo.', skillsDenied: 'Solo el propietario del espacio puede gestionar las habilidades.', skillsUnableSave: 'No se pudo guardar la configuración de habilidades.', skillsUnavailable: 'No se pudieron cargar las habilidades mantenidas por la plataforma.',
    save: 'Guardar configuración', saving: 'Guardando…', saved: 'Configuración de IA guardada.',
    enable: 'Activar IA', enabling: 'Activando…', enabledSaved: 'Preferencia de activación guardada. La IA sigue bloqueada hasta que termine la verificación de la instalación.', enabledActive: 'IA activada.',
    disable: 'Desactivar IA', disabling: 'Desactivando…', disabledSaved: 'IA desactivada. Las nuevas solicitudes no pueden continuar y las aprobaciones pendientes no pueden continuar.',
    enableBlocked: 'Configura la clave del proveedor, el modelo y ambos límites de gasto antes de activar la IA.',
    disableTitle: '¿Desactivar la IA?', closeDialog: 'Cerrar',
    disableExplain: 'Desactivar surte efecto de inmediato sin desplegar cambios. Las nuevas solicitudes de IA se bloquean y las aprobaciones pendientes no pueden continuar y se cancelan al revocar el acceso. Las acciones ya completadas no se deshacen.',
    disableConfirm: 'Desactivar IA', disableCancel: 'Mantener activada',
    invalid: 'Revisa los campos marcados e inténtalo de nuevo.',
    stale: 'La configuración de IA cambió mientras guardabas. Revisa la configuración actual e inténtalo de nuevo.',
    secretKey: 'El cifrado de secretos no está configurado. Define ENCRYPTION_KEY y reinicia el servidor.',
    incomplete: 'Configura la clave del proveedor, el modelo y los límites de gasto antes de activar la IA.',
    unavailable: 'La credencial guardada del proveedor no se puede leer con las claves de cifrado configuradas.',
    confirmationRequired: 'Confirma que quieres desactivar la IA.',
    deniedSave: 'Solo el propietario del espacio puede gestionar la configuración de IA.',
    unableSave: 'No se pudo guardar la configuración de IA del espacio.',
    unableRefresh: 'No se pudo actualizar la configuración de IA. Recarga la página después de guardar los cambios.',
    ambiguousSaved: 'La respuesta del guardado se interrumpió. Releer la configuración guardada confirmó que el cambio se almacenó.',
    ambiguousNotSaved: 'La respuesta del guardado se interrumpió y el cambio no se almacenó. Tus datos siguen aquí para intentarlo de nuevo.',
    ambiguousElsewhere: 'La respuesta del guardado se interrumpió y la configuración guardada cambió en otro lugar. Tus datos siguen aquí; revisa la configuración guardada actual.',
    modelsSection: 'Modelos permitidos',
    modelsHelp: 'Elige los identificadores de modelo aprobados por el espacio y qué niveles de razonamiento admite cada uno. Los miembros solo pueden elegir modelos y niveles listados aquí. Eliminar un modelo detiene las ejecuciones activas que lo usan; sus conversaciones requerirán una nueva selección explícita.',
    addModel: 'Añadir modelo', newModel: 'Identificador de modelo', addModelAction: 'Añadir a la lista', removeModel: 'Quitar', noModels: 'Aún no hay modelos aprobados.',
    modelIdentifierInvalid: 'Escribe un identificador de modelo único de 100 caracteres o menos y sin espacios.',
    reasoningLevels: 'Niveles de razonamiento admitidos', reasoningLow: 'Bajo', reasoningMedium: 'Medio', reasoningHigh: 'Alto',
    defaultModel: 'Modelo predeterminado', defaultModelHelp: 'Los miembros siguen este modelo hasta que elijan su propio valor predeterminado. Debe estar en la lista permitida.', selectDefaultModel: 'Selecciona un modelo predeterminado',
    accessSection: 'Acceso a IA', accessHelp: 'El propietario del espacio siempre tiene acceso. Concede acceso a IA por rol o a miembros individuales. Los cambios surten efecto de inmediato; revocar el acceso detiene el trabajo activo y cancela las aprobaciones pendientes.',
    roleGrants: 'Concesiones por rol', ownerAlways: 'Propietario del espacio — siempre tiene acceso', roleAdmin: 'Administrador', roleMember: 'Miembro', roleViewer: 'Lector', roleOwner: 'Propietario',
    memberGrants: 'Concesiones individuales a miembros', members: 'Miembros del espacio', noMembers: 'No hay miembros en el espacio.',
    currentAccess: 'Actual', afterSaving: 'Tras guardar', accessGranted: 'Concedido', accessRevoked: 'Sin acceso',
    sourceOwner: 'Rol de propietario', sourceRole: 'Concesión por rol', sourceMember: 'Concesión individual', sourceRoleAndMember: 'Concesión por rol e individual', sourceNone: 'Sin concesión',
    reviewModels: 'Modelos aprobados', reviewAccess: 'Acceso efectivo', reasoningNone: 'Sin nivel de razonamiento separado',
    revokeTitle: '¿Revocar el acceso a IA?', revokeConfirm: 'Revocar acceso y guardar', revokeCancel: 'Cancelar',
    revokeExplain: 'Guardar este cambio revoca el acceso a IA de los miembros indicados. El trabajo nuevo se bloquea de inmediato, las ejecuciones activas se detienen y las aprobaciones pendientes se cancelan en la misma transacción. Restaurar el acceso después no recupera aprobaciones canceladas ni ejecuciones detenidas.',
    revokedMembersLabel: 'Miembros que pierden el acceso', revocationConfirmation: 'Confirma la revocación de acceso antes de guardar.',
    limitsSection: 'Límites de solicitudes', limitsHelp: 'Los valores predeterminados del servidor son 20 solicitudes de modelo por usuario por minuto, 100 por espacio por minuto y como máximo 4,096 tokens de salida por solicitud de modelo. Los propietarios pueden reducir estos límites; los valores superiores a los predeterminados se rechazan.',
    userRateLimit: 'Solicitudes por usuario por minuto', workspaceRateLimit: 'Solicitudes por espacio por minuto', maxOutputTokens: 'Máximo de tokens de salida por solicitud',
    invalidLimit: 'Escribe un número entero dentro del límite del servidor indicado en la ayuda.',
    modelBillingHelp: 'Escribe el límite de tokens de entrada/contexto aprobado y los precios verificados actuales en USD por millón de tokens. Dejar el precio o el límite de entrada en 0 bloquea las solicitudes hasta que un propietario complete el catálogo.',
    modelInputLimit: 'Máximo de tokens de entrada', modelInputPrice: 'Entrada USD por 1M de tokens', modelOutputPrice: 'Salida USD por 1M de tokens',
    usageSection: 'Uso de este mes', usageIntro: 'Uso calculado por el servidor para el mes calendario UTC actual. Los costes facturados reales, las estimaciones por tokens, las reservas máximas y los cargos desconocidos retenidos se muestran por separado. Un cargo desconocido sigue retenido al cambiar de mes hasta que un resultado del proveedor o una conciliación autorizada lo establezca.',
    workspaceUsageLabel: 'Uso del espacio', capLabel: 'Límite mensual', resetLabel: 'Reinicio mensual UTC', periodStartLabel: 'Inicio del período', remainingLabel: 'Restante',
    actualLabel: 'Facturado real', estimatedLabel: 'Estimado (uso antes de la factura)', reservedLabel: 'Reservado para solicitudes pendientes', unknownLabel: 'Desconocido retenido', overageLabel: 'Exceso registrado', committedLabel: 'Comprometido frente al límite',
    usageBlocked: 'Las nuevas solicitudes de modelo están bloqueadas', usageAllowed: 'Se permiten nuevas solicitudes de modelo mientras quede presupuesto',
    blockCapExceeded: 'Se alcanzó o reservó el límite mensual. Las nuevas solicitudes de modelo se bloquean hasta el próximo reinicio UTC o hasta que un propietario aumente el límite. Las acciones de herramientas ya en ejecución continúan.',
    blockUnknownHeld: 'Los cargos desconocidos retenidos bloquean nuevas solicitudes de modelo hasta conciliarlos o aumentar el límite. No se liberan con el tiempo; las acciones de herramientas ya en ejecución continúan.',
    blockOverage: 'Se registró un exceso inevitable. Las nuevas solicitudes de modelo se bloquean hasta conciliar el exceso o aumentar el límite. Las acciones de herramientas ya en ejecución continúan.',
    blockOther: 'El estado del presupuesto bloquea nuevas solicitudes de modelo hasta resolver la condición o aumentar el límite.',
    memberUsageTitle: 'Uso por miembro', memberUsageHelp: 'Cada miembro solo puede ver su propia asignación y uso. Los propietarios ven aquí los totales del espacio y de los miembros.',
    pendingChargesTitle: 'Cargos retenidos y desconocidos', pendingChargesHelp: 'Las reservas máximas retenidas siguen descontándose de los límites hasta que el uso autoritativo o una conciliación autorizada establezca el resultado. Los cargos desconocidos siguen retenidos entre reinicios y cambios de mes.',
    pendingHeld: 'Retenido pendiente', pendingUnknown: 'Desconocido: requiere conciliación', pendingEmpty: 'No hay cargos retenidos ni desconocidos.', memberLabel: 'Miembro',
    autoSection: 'Modo automático', autoHelp: 'Requiere aprobación es el valor predeterminado: cada cambio necesita aprobación explícita. El modo automático permite a los miembros autorizados ejecutar solo acciones ordinarias de bajo riesgo clasificadas por el servidor y permitidas sin confirmación por acción. Las acciones de alto riesgo, destructivas, financieras, de entrega externa, de credenciales, de política de acceso y no clasificadas siguen requiriendo aprobación. El rol actual, el acceso a IA y la política del espacio siempre se aplican.',
    autoRoleGrants: 'Concesiones de modo automático por rol', autoMemberGrants: 'Concesiones individuales de modo automático',
    autoGranted: 'Automático concedido', autoNotGranted: 'Sin automático',
    autoSourceRole: 'Concesión automática por rol', autoSourceMember: 'Concesión automática individual', autoSourceRoleAndMember: 'Concesión automática por rol e individual', autoSourceNone: 'Sin concesión automática',
    autoReviewTitle: '¿Revisar cambios del modo automático?', autoReviewConfirm: 'Confirmar cambios del modo automático y guardar', autoReviewCancel: 'Cancelar',
    autoReviewExplain: 'Revisa los miembros cuyo acceso efectivo al modo automático cambia. Requiere aprobación sigue siendo el valor predeterminado para todos los demás.',
    autoReviewGained: 'Obtiene modo automático', autoReviewLost: 'Pierde modo automático',
    autoReviewNote: 'Al guardar se aplica de inmediato. Los miembros que pierden el modo automático vuelven a Requiere aprobación; las ejecuciones automáticas activas se detienen y sus aprobaciones pendientes se cancelan. Restaurar el acceso después no recupera ejecuciones detenidas ni aprobaciones canceladas.',
    autoChangedLabel: 'Cambios de acceso al modo automático', autoConfirmation: 'Revisa y confirma los cambios del modo automático antes de guardar.',
    autoAccess: 'Automático', autoUnavailableForMember: 'Requiere acceso a IA',
    unrestrictedSection: 'Modo sin restricciones',     unrestrictedHelp: 'El modo sin restricciones requiere una concesión activa de Automático y una concesión separada de Sin restricciones. Los miembros lo activan explícitamente por conversación tras una advertencia que nombra la conversación y sus consecuencias. Cambiar de conversación, perder el acceso a Automático o Sin restricciones, la degradación, la pérdida de membresía o desactivar la IA vuelve a Requiere aprobación. El modo sin restricciones por sí solo no concede excepciones de aprobación: solo las acciones que actives abajo y concedas individualmente a un miembro nombrado, y que el servidor haya aprobado para activación, pueden omitir la confirmación. Todas las demás acciones, incluidas las de alto riesgo, no clasificadas y los controles no delegables, siguen necesitando aprobación humana.',
    unrestrictedRoleGrants: 'Concesiones de modo sin restricciones por rol', unrestrictedMemberGrants: 'Concesiones individuales de modo sin restricciones',
    unrestrictedGranted: 'Sin restricciones concedido', unrestrictedNotGranted: 'Sin sin restricciones',
    unrestrictedSourceRole: 'Concesión sin restricciones por rol', unrestrictedSourceMember: 'Concesión sin restricciones individual', unrestrictedSourceRoleAndMember: 'Concesión sin restricciones por rol e individual', unrestrictedSourceNone: 'Sin concesión sin restricciones',
    unrestrictedRequiresAuto: 'Requiere modo automático para esta concesión',
    unrestrictedReviewTitle: '¿Revisar cambios del modo sin restricciones?', unrestrictedReviewConfirm: 'Confirmar cambios del modo sin restricciones y guardar', unrestrictedReviewCancel: 'Cancelar',
    unrestrictedReviewExplain: 'Revisa los miembros cuyo acceso efectivo al modo sin restricciones cambia. Sin restricciones requiere las concesiones de Automático y Sin restricciones y la activación explícita por conversación. El modo sin restricciones por sí solo no concede excepciones de aprobación; solo las acciones aprobadas activadas y concedidas individualmente pueden omitir la confirmación, y todas las demás aprobaciones obligatorias siguen siendo vinculantes.',
    unrestrictedReviewGained: 'Obtiene modo sin restricciones', unrestrictedReviewLost: 'Pierde modo sin restricciones',
    unrestrictedReviewNote: 'Al guardar se aplica de inmediato. Perder el modo sin restricciones (incluido perder Automático) devuelve las conversaciones afectadas a Requiere aprobación, detiene las ejecuciones activas y cancela las aprobaciones pendientes. Restaurar el acceso después no recupera ejecuciones detenidas ni aprobaciones canceladas.',
    unrestrictedChangedLabel: 'Cambios de acceso al modo sin restricciones', unrestrictedConfirmation: 'Revisa y confirma los cambios del modo sin restricciones antes de guardar.',
    unrestrictedAccess: 'Sin restricciones',
    exceptionsSection: 'Excepciones de aprobación',
    exceptionsIntro: 'Elige un subconjunto del catálogo de acciones de modificación propiedad del servidor para este espacio y luego concede acciones individuales a miembros nombrados. Las acciones permanecen desactivadas de forma predeterminada. Una acción pendiente de revisión de seguridad no se puede activar ni ejecutar para usuarios reales, y el modo sin restricciones nunca concede una excepción por sí solo. Todas las demás acciones siguen necesitando aprobación humana.',
    exceptionsCatalogVersion: 'Versión del catálogo',
    exceptionsPending: 'Pendiente de revisión de seguridad — no activable',
    exceptionsApproved: 'Aprobada para excepciones',
    exceptionsEnabled: 'Activada para este espacio',
    exceptionsDisabled: 'No activada',
    exceptionsStale: 'Entrada de catálogo obsoleta — revisa y guarda de nuevo',
    exceptionsRisk: 'Riesgo',
    exceptionsAudit: 'Acción de auditoría',
    exceptionsRecovery: 'Recuperación',
    exceptionsSave: 'Revisar cambios de excepciones',
    exceptionsSaving: 'Guardando…',
    exceptionsSaved: 'Configuración de excepciones de aprobación guardada. El trabajo pendiente afectado por una revocación se canceló y no puede revivir.',
    exceptionsNoActions: 'No hay acciones de modificación elegibles para excepciones.',
    exceptionsGrantsTitle: 'Concesiones a miembros nombrados',
    exceptionsGrantsHelp: 'Cada concesión nombra a un miembro actual del espacio y una acción activada para este espacio. No se permiten concesiones comodín ni solo por rol.',
    exceptionsNoGrants: 'No hay concesiones a miembros guardadas.',
    exceptionsMember: 'Miembro',
    exceptionsAction: 'Acción',
    exceptionsAddGrant: 'Añadir concesión',
    exceptionsRevokeGrant: 'Revocar',
    exceptionsGrantActive: 'Activa',
    exceptionsGrantStale: 'Inactiva — el catálogo o la activación cambiaron',
    exceptionsReviewTitle: '¿Revisar cambios de excepciones de aprobación?',
    exceptionsReviewExplain: 'Revisa la activación exacta del espacio y las concesiones a miembros nombrados antes de guardar. Los miembros pueden usar estas acciones automáticamente solo en una conversación con modo sin restricciones activo, y solo mientras su concesión, membresía, rol, permisos y el estado del registro sigan siendo válidos.',
    exceptionsReviewEnabledAdded: 'Acciones a activar',
    exceptionsReviewEnabledRemoved: 'Acciones a desactivar y revocar todas sus concesiones',
    exceptionsReviewGrantsAdded: 'Concesiones a miembros a añadir',
    exceptionsReviewGrantsRemoved: 'Concesiones a miembros a revocar',
    exceptionsReviewNote: 'Al guardar se aplica de inmediato. Las acciones automáticas diferidas de una concesión revocada o acción desactivada se cancelan y nunca reviven cuando vuelve el acceso. Los fallos de auditoría revierten el cambio. Las acciones pendientes de revisión de seguridad no se pueden activar.',
    exceptionsReviewConfirm: 'Confirmar y guardar excepciones',
    exceptionsReviewCancel: 'Cancelar',
    exceptionsConfirmation: 'Revisa y confirma los cambios de excepciones de aprobación antes de guardar.',
    exceptionsStaleError: 'La configuración de excepciones de aprobación cambió mientras guardabas. Tus selecciones sin guardar se conservan; recarga la configuración para revisar el estado actual.',
    exceptionsCatalogStaleError: 'El catálogo de excepciones de aprobación cambió. Tus selecciones sin guardar se conservan; recarga la configuración y revisa las acciones de nuevo.',
    exceptionsNotApproved: 'La acción seleccionada no está aprobada para activación.',
    exceptionsNotEnabled: 'Activa la acción seleccionada para este espacio antes de concederla a un miembro.',
    exceptionsInvalid: 'Elige un miembro actual válido y una acción activada.',
    exceptionsDenied: 'Solo el propietario del espacio puede gestionar las excepciones de aprobación.',
    exceptionsUnable: 'No se pudo guardar la configuración de excepciones de aprobación.',
    exceptionsUnavailable: 'La configuración de excepciones de aprobación no está disponible ahora.',
    exceptionsRequiresConfirmation: 'Confirma los cambios de excepciones de aprobación antes de guardar.',
    exceptionsMembersEmpty: 'No hay miembros del espacio disponibles para concesiones.',
    exceptionsSelectMember: 'Selecciona un miembro',
    exceptionsSelectAction: 'Selecciona una acción activada',
    exceptionsChooseActionFirst: 'Activa una acción aprobada antes de añadir concesiones a miembros.',
})

const EXTRA_EN = {
    cancel: 'Cancel',
    tabsLabel: 'AI settings sections', tabProviders: 'Providers', tabModels: 'Models',
    tabOverview: 'Overview', tabConnection: 'Connection & models', tabAccess: 'Access & modes', tabBudget: 'Budget & usage', tabSkills: 'Skills', tabExceptions: 'Exceptions',
    overviewTitle: 'Overview', setupChecklist: 'Setup checklist', setupProviderKey: 'Save a provider API key', setupModels: 'Add at least one allowed model',
    setupDefaultModel: 'Choose a default model', setupModelPricing: 'Complete the default model input limit and pricing', setupBudgets: 'Set workspace and user monthly budgets', setupComplete: 'Core configuration is complete.',
    pricingIncomplete: 'Incomplete pricing',
    goToTab: 'Go to', overviewUnsaved: 'You have unsaved configuration changes.', saveChanges: 'Save changes', saveAndEnable: 'Save and enable',
    completeSetup: 'Complete setup', manageAccess: 'Manage access', discardChanges: 'Discard changes', unsavedBadge: 'Unsaved changes',
    discardTitle: 'Discard changes?', discardBody: 'Discard the unsaved configuration changes on this page?', discardConfirm: 'Discard changes', discardCancel: 'Keep editing',
    leaveTitle: 'Leave with unsaved changes?', leaveBody: 'Your configuration changes are not saved. Leaving will discard them.', leaveStay: 'Stay on this page', leaveConfirm: 'Discard and leave',
    apiKeySavedShort: 'Saved', apiKeyReplace: 'Replace key', apiKeyCancelReplace: 'Cancel replace', providerStatic: 'OpenAI is the approved provider.',
    modelsTableLabel: 'Allowed models', modelColumn: 'Model', inputLimitColumn: 'Max input', inputPriceColumn: 'Input / 1M', outputPriceColumn: 'Output / 1M',
    defaultColumn: 'Default', actionsColumn: 'Actions', defaultBadge: 'Default', makeDefault: 'Make default', editModel: 'Edit',
    addModelTitle: 'Add model', editModelTitle: 'Edit model', saveModel: 'Save model', removeModelTitle: 'Remove model?',
    removeModelExplain: 'Removing this model stops active runs that use it. Conversations will require model reselection.', removeModelConfirm: 'Remove model',
    modelReasoningHelp: 'Choose supported reasoning levels.', modelPricingHelp: 'Enter max input tokens and USD prices per million tokens. Zero keeps pricing incomplete and fails closed.',
    defaultModelRequired: 'Choose a default model from the table.',
    accessTableLabel: 'AI access and modes', principalColumn: 'Principal', aiAccessColumn: 'AI access', autoColumn: 'Auto', unrestrictedColumn: 'Unrestricted',
    searchMembers: 'Search members', noMemberMatches: 'No members match your search.', includedVia: 'Included via', effectiveLabel: 'Effective',
    howModesWork: 'How modes work', autoModesHelp: 'Auto lets granted members run server-classified ordinary actions without approval. Unrestricted requires Auto and a separate grant, activates per conversation, and skips approval only for separately enabled and granted exceptions.',
    advancedRequestLimits: 'Advanced request limits', budgetHint: 'Enter USD with up to two decimals, or 0 to leave unset. Caps reset at 00:00 UTC on the first day of each month.',
    heldUnknownLabel: 'Held / unknown', usageDetails: 'Usage details', searchMemberUsage: 'Search usage', noUsageMatches: 'No members match your search.',
    usageCardActual: 'Actual spend', usageCardRemaining: 'Remaining', usageCardReset: 'Resets',
    skillColumn: 'Skill', skillPurposeColumn: 'Guidance', skillStatusColumn: 'Enabled',
    eligibleActionsTitle: 'Eligible actions', pendingActionsGroup: 'Pending security review', actionColumn: 'Action', riskColumn: 'Risk', enabledColumn: 'Enabled',
    statusColumn: 'Status', detailsLabel: 'Details', grantDialogTitle: 'Add member grant', grantDialogAdd: 'Add grant', grantDialogCancel: 'Cancel',
    grantDialogMember: 'Member', grantDialogAction: 'Action', revokeGrantTitle: 'Revoke member grant?', revokeGrantBody: 'This removes the grant for this member. Save exceptions to apply it.',
    revokeGrantConfirm: 'Revoke grant', revokeGrantCancel: 'Cancel',
    autoDialogLead: 'Auto mode changes take effect on save. Members who lose Auto return to Require approval; active Auto runs stop and pending approvals are canceled.',
    unrestrictedDialogLead: 'Unrestricted changes take effect on save. It still requires Auto and per-conversation activation; any non-granted change still asks for approval.',
    revokeDialogLead: 'Saving revokes AI access for these members. Active runs stop and pending approvals are canceled.',
    exceptionsDialogLead: 'Review these exact exception changes. Saving applies them immediately; deferred automatic actions for revoked grants or disabled actions are canceled and cannot revive.',
} as const

const EXTRA_ES: Partial<Record<keyof typeof EXTRA_EN, string>> = {
    cancel: 'Cancelar',
    tabsLabel: 'Secciones de configuración de IA', tabProviders: 'Proveedores', tabModels: 'Modelos', tabOverview: 'Resumen', tabConnection: 'Conexión y modelos', tabAccess: 'Acceso y modos', tabBudget: 'Presupuesto y uso', tabSkills: 'Habilidades', tabExceptions: 'Excepciones',
    overviewTitle: 'Resumen', setupChecklist: 'Lista de configuración', setupProviderKey: 'Guarda una clave de API del proveedor', setupModels: 'Añade al menos un modelo permitido',
    setupDefaultModel: 'Elige un modelo predeterminado', setupModelPricing: 'Completa el límite de entrada y los precios del modelo predeterminado', setupBudgets: 'Define presupuestos mensuales del espacio y por usuario', setupComplete: 'La configuración principal está completa.',
    pricingIncomplete: 'Precios incompletos',
    goToTab: 'Ir a', overviewUnsaved: 'Tienes cambios de configuración sin guardar.', saveChanges: 'Guardar cambios', saveAndEnable: 'Guardar y activar',
    completeSetup: 'Completar configuración', manageAccess: 'Gestionar acceso', discardChanges: 'Descartar cambios', unsavedBadge: 'Cambios sin guardar',
    discardTitle: '¿Descartar cambios?', discardBody: '¿Descartar los cambios de configuración sin guardar de esta página?', discardConfirm: 'Descartar cambios', discardCancel: 'Seguir editando',
    leaveTitle: '¿Salir con cambios sin guardar?', leaveBody: 'Los cambios de configuración no están guardados. Salir los descartará.', leaveStay: 'Quedarme en esta página', leaveConfirm: 'Descartar y salir',
    apiKeySavedShort: 'Guardada', apiKeyReplace: 'Sustituir clave', apiKeyCancelReplace: 'Cancelar sustitución', providerStatic: 'OpenAI es el proveedor aprobado.',
    modelsTableLabel: 'Modelos permitidos', modelColumn: 'Modelo', inputLimitColumn: 'Entrada máx.', inputPriceColumn: 'Entrada / 1M', outputPriceColumn: 'Salida / 1M',
    defaultColumn: 'Predeterminado', actionsColumn: 'Acciones', defaultBadge: 'Predeterminado', makeDefault: 'Hacer predeterminado', editModel: 'Editar',
    addModelTitle: 'Añadir modelo', editModelTitle: 'Editar modelo', saveModel: 'Guardar modelo', removeModelTitle: '¿Quitar modelo?',
    removeModelExplain: 'Quitar este modelo detiene las ejecuciones activas que lo usan. Las conversaciones requerirán elegir otro modelo.', removeModelConfirm: 'Quitar modelo',
    modelReasoningHelp: 'Elige los niveles de razonamiento compatibles.', modelPricingHelp: 'Introduce el máximo de tokens de entrada y precios en USD por millón de tokens. Cero deja los precios incompletos y bloquea el uso.',
    defaultModelRequired: 'Elige un modelo predeterminado en la tabla.',
    accessTableLabel: 'Acceso a IA y modos', principalColumn: 'Principal', aiAccessColumn: 'Acceso a IA', autoColumn: 'Automático', unrestrictedColumn: 'Sin restricciones',
    searchMembers: 'Buscar miembros', noMemberMatches: 'Ningún miembro coincide con la búsqueda.', includedVia: 'Incluido por', effectiveLabel: 'Efectivo',
    howModesWork: 'Cómo funcionan los modos', autoModesHelp: 'Automático permite a miembros autorizados ejecutar acciones ordinarias clasificadas por el servidor sin aprobación. Sin restricciones requiere Automático y una concesión separada, se activa por conversación y omite la aprobación solo para excepciones habilitadas y concedidas por separado.',
    advancedRequestLimits: 'Límites de solicitudes avanzados', budgetHint: 'Introduce USD con hasta dos decimales, o 0 para dejarlo sin definir. Los límites se reinician a las 00:00 UTC del primer día de cada mes.',
    heldUnknownLabel: 'Retenido / desconocido', usageDetails: 'Detalle de uso', searchMemberUsage: 'Buscar uso', noUsageMatches: 'Ningún miembro coincide con la búsqueda.',
    usageCardActual: 'Gasto real', usageCardRemaining: 'Restante', usageCardReset: 'Se reinicia',
    skillColumn: 'Habilidad', skillPurposeColumn: 'Orientación', skillStatusColumn: 'Activada',
    eligibleActionsTitle: 'Acciones elegibles', pendingActionsGroup: 'Pendiente de revisión de seguridad', actionColumn: 'Acción', riskColumn: 'Riesgo', enabledColumn: 'Activada',
    statusColumn: 'Estado', detailsLabel: 'Detalles', grantDialogTitle: 'Añadir concesión a miembro', grantDialogAdd: 'Añadir concesión', grantDialogCancel: 'Cancelar',
    grantDialogMember: 'Miembro', grantDialogAction: 'Acción', revokeGrantTitle: '¿Revocar concesión a miembro?', revokeGrantBody: 'Esto elimina la concesión de este miembro. Guarda las excepciones para aplicarlo.',
    revokeGrantConfirm: 'Revocar concesión', revokeGrantCancel: 'Cancelar',
    autoDialogLead: 'Los cambios de modo automático se aplican al guardar. Quienes pierdan Automático vuelven a Requiere aprobación; sus ejecuciones automáticas activas se detienen y las aprobaciones pendientes se cancelan.',
    unrestrictedDialogLead: 'Los cambios sin restricciones se aplican al guardar. Sigue requiriendo Automático y activación por conversación; cualquier cambio no concedido seguirá pidiendo aprobación.',
    revokeDialogLead: 'Al guardar se revoca el acceso a IA a estos miembros. Las ejecuciones activas se detienen y las aprobaciones pendientes se cancelan.',
    exceptionsDialogLead: 'Revisa estos cambios exactos de excepciones. Al guardar se aplican de inmediato; las acciones automáticas diferidas de concesiones revocadas o acciones desactivadas se cancelan y no pueden revivir.',
}

const ALL_LABELS = {
  en: { ...LABELS.en, ...EXTRA_EN },
  es: { ...LABELS.en, ...LABELS.es, ...EXTRA_EN, ...EXTRA_ES },
} as Record<'en' | 'es', typeof LABELS.en & typeof EXTRA_EN & Record<string, string>>

const STATUS_LABEL_KEYS: Record<string, string> = {
  disabled: 'statusDisabled',
  configuration_incomplete: 'statusConfigurationIncomplete',
  ready: 'statusReady',
  unavailable: 'statusUnavailable',
  activation_blocked: 'statusActivationBlocked',
  enabled: 'statusEnabled',
}

const STATUS_EXPLAIN_KEYS: Record<string, string> = {
  disabled: 'statusDisabledExplain',
  configuration_incomplete: 'statusConfigurationIncompleteExplain',
  ready: 'statusReadyExplain',
  unavailable: 'statusUnavailableExplain',
  activation_blocked: 'statusActivationBlockedExplain',
  enabled: 'statusEnabledExplain',
}

const AI_COLUMN_LISTS = [
  'ai.models', 'ai.access', 'ai.member_usage', 'ai.skills',
  'ai.eligible_actions', 'ai.grants',
  'ai.provider_privacy', 'ai.provider_models', 'ai.provider_catalog',
] as const
type AIColumnPrefs = Record<string, ListColumnsState | null>
const AI_SETTINGS_TABS = ['overview', 'providers', 'models', 'access', 'budget', 'skills', 'exceptions'] as const
type AISettingsTab = (typeof AI_SETTINGS_TABS)[number]
const aiSettingsSearchSchema = z.object({
  tab: z.enum(AI_SETTINGS_TABS).optional().catch(undefined).prefault(undefined),
})
type AISettingsSearch = z.infer<typeof aiSettingsSearchSchema>

export const settings = defineSettingsPage({ id: 'ai', scope: 'ai', path: '/workspaces/$workspaceId/settings/ai', label: { en: 'AI assistant', es: 'Asistente de IA' }, order: 601, icon: 'ai', gate: { feature: 'ai', roles: ['owner'] } })
export const settingsScope = defineSettingsScope({
  id: 'ai',
  path: '/workspaces/$workspaceId/settings/ai',
  label: { en: 'AI assistant', es: 'Asistente de IA' },
  job: {
    en: 'AI provider, access and approval settings.',
    es: 'Configuración del proveedor de IA, acceso y aprobaciones.',
  },
  order: 60,
  icon: 'ai',
  feature: 'ai',
})
export const Route = createFileRoute('/workspaces/$workspaceId/settings/ai')({
  head: () => ({ meta: [{ title: 'AI settings' }] }),
  validateSearch: aiSettingsSearchSchema,
  loader: async ({ params, context }: { params: { workspaceId: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const, columns: {} as AIColumnPrefs }
    const [settings] = await Promise.all([
      context.queryClient.query(workspaceAISettingsOptions({ workspaceId })),
      context.queryClient.ensureQueryData(workspaceAISkillsOptions({ workspaceId })),
      context.queryClient.ensureQueryData(workspaceAIExceptionsOptions({ workspaceId })),
    ])
    if (settings.status !== 'ok') return { ...settings, columns: {} as AIColumnPrefs }
    const loaded = await Promise.all(AI_COLUMN_LISTS.map(async (list) => [list, await loadRouteListColumns(workspaceId, list)] as const))
    return { ...settings, columns: Object.fromEntries(loaded) as AIColumnPrefs }
  },
  pendingComponent: RoutePending,
  component: WorkspaceAISettingsPage,
})

function WorkspaceAISettingsPage() {
  const loaderData = Route.useLoaderData()
  const { workspaceId: workspaceIdParam } = Route.useParams()
  const search = Route.useSearch()
  const navigate = useNavigate()
  const routeWorkspaceId = Number(workspaceIdParam)
  const labels = useLabels(ALL_LABELS)
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  const activeTab: AISettingsTab = search.tab ?? 'overview'
  const selectTab = (tab: AISettingsTab) => {
    void navigate({ to: '/workspaces/$workspaceId/settings/ai', params: { workspaceId: workspaceIdParam }, search: (prev: Partial<AISettingsSearch>) => ({ ...prev, tab: tab === 'overview' ? undefined : tab }) })
  }
  return <WorkspaceAISettingsContent routeWorkspaceId={routeWorkspaceId} activeTab={activeTab} onTabChange={selectTab} initialColumns={loaderData.columns} />
}

function WorkspaceAISettingsContent({ routeWorkspaceId, activeTab, onTabChange, initialColumns }: { routeWorkspaceId: number; activeTab: AISettingsTab; onTabChange: (tab: AISettingsTab) => void; initialColumns: AIColumnPrefs }) {
  const { data } = useSuspenseQuery(workspaceAISettingsOptions({ workspaceId: routeWorkspaceId }))
  const labels = useLabels(ALL_LABELS)
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className={textLinkClass} to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status !== 'ok') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  const { data: skillsData } = useSuspenseQuery(workspaceAISkillsOptions({ workspaceId: routeWorkspaceId }))
  const { data: exceptionsData } = useSuspenseQuery(workspaceAIExceptionsOptions({ workspaceId: routeWorkspaceId }))
  return (
    <WorkspaceAISettingsEditor
      key={routeWorkspaceId}
      routeWorkspaceId={routeWorkspaceId}
      initialSettings={data.settings}
      initialSkills={skillsData.status === 'ok' ? skillsData.skills : null}
      initialExceptions={exceptionsData.status === 'ok' ? exceptionsData.exceptions : null}
      initialColumns={initialColumns}
      csrf={data.csrf ?? ''}
      activeTab={activeTab}
      onTabChange={onTabChange}
    />
  )
}

function normalizeModelChoices(settings: WorkspaceAISettings): AIModelChoice[] {
  const rows: AIModelChoice[] = (settings.models ?? []).map((option) => ({
    model: option.model,
    reasoningLevels: (option.reasoningLevels ?? []).filter((level): level is AIReasoningLevel => (AI_REASONING_LEVELS as readonly string[]).includes(level)),
    maxInputTokens: option.maxInputTokens ?? 0,
    inputPriceMicrosPerMillion: option.inputPriceMicrosPerMillion ?? 0,
    outputPriceMicrosPerMillion: option.outputPriceMicrosPerMillion ?? 0,
  }))
  if (rows.length === 0 && settings.model) return [{ model: settings.model, reasoningLevels: [], maxInputTokens: 0, inputPriceMicrosPerMillion: 0, outputPriceMicrosPerMillion: 0 }]
  return rows
}

function normalizeRoleGrants(settings: WorkspaceAISettings): AIRoleGrant[] {
  return normalizeGrantRows(settings.roleGrants)
}

function normalizeGrantRows(grants: Array<{ role: string; granted: boolean }> | undefined): AIRoleGrant[] {
  const roles: Array<'admin' | 'member' | 'viewer'> = ['admin', 'member', 'viewer']
  return roles.map((role) => ({
    role,
    granted: Boolean((grants ?? []).find((grant) => grant.role === role)?.granted),
  }))
}

const FIELD_ERROR_TABS: Record<string, AISettingsTab> = {
  apiKey: 'providers', provider: 'providers', model: 'models', models: 'models',
  workspaceMonthlyBudgetCents: 'budget', userMonthlyBudgetCents: 'budget', userRequestsPerMinute: 'budget', workspaceRequestsPerMinute: 'budget', maxOutputTokens: 'budget',
  roleGrants: 'access', memberGrants: 'access', autoRoleGrants: 'access', autoMemberGrants: 'access', unrestrictedRoleGrants: 'access', unrestrictedMemberGrants: 'access',
}
const FIELD_ERROR_IDS: Record<string, string> = {
  apiKey: 'ai-provider-errors', provider: 'ai-provider-errors', model: 'ai-model-errors', models: 'ai-model-errors',
  workspaceMonthlyBudgetCents: 'ai-workspace-budget', userMonthlyBudgetCents: 'ai-user-budget',
  userRequestsPerMinute: 'ai-user-rate', workspaceRequestsPerMinute: 'ai-workspace-rate', maxOutputTokens: 'ai-max-output',
}

const RESPONSIVE_TABLE = 'block w-full text-left text-sm md:table'
const RESPONSIVE_THEAD = 'hidden md:table-header-group'
const RESPONSIVE_TBODY = 'block md:table-row-group'
const RESPONSIVE_ROW = 'mb-3 block rounded-lg border border-border bg-surface p-3 last:mb-0 md:mb-0 md:table-row md:rounded-none md:border-0 md:border-b md:border-border md:p-0'
const RESPONSIVE_CELL = 'block py-1 md:table-cell md:px-3 md:py-3 md:align-top'
const RESPONSIVE_HEAD_CELL = 'block text-xs font-medium text-muted-foreground md:table-cell md:px-3 md:py-3 md:font-semibold'
const RESPONSIVE_ROW_HEADER = 'block font-medium md:table-cell md:px-3 md:py-3 md:align-top'
const MOBILE_LABEL = 'block text-xs font-medium text-muted-foreground md:hidden'

function equivalentSet(values: Set<number>, expected: number[]) {
  if (values.size !== expected.length) return false
  return expected.every((value) => values.has(value))
}

function equivalentRoleGrants(left: AIRoleGrant[], right: AIRoleGrant[]) {
  return left.length === right.length && left.every((grant, index) => grant.role === right[index]?.role && grant.granted === right[index]?.granted)
}

function WorkspaceAISettingsEditor({ routeWorkspaceId, initialSettings, initialSkills, initialExceptions, initialColumns, csrf, activeTab, onTabChange }: { routeWorkspaceId: number; initialSettings: WorkspaceAISettings; initialSkills: WorkspaceAISkills | null; initialExceptions: WorkspaceAIExceptions | null; initialColumns: AIColumnPrefs; csrf: string; activeTab: AISettingsTab; onTabChange: (tab: AISettingsTab) => void }) {
  const labels = useLabels(ALL_LABELS)
  const locale = useLocale()
  const queryClient = useQueryClient()
  const [saved, setSaved] = useState<WorkspaceAISettings>(initialSettings)
  const [models, setModels] = useState<AIModelChoice[]>(() => normalizeModelChoices(initialSettings))
  const [roleGrants, setRoleGrants] = useState<AIRoleGrant[]>(() => normalizeRoleGrants(initialSettings))
  const [memberGrants, setMemberGrants] = useState<Set<number>>(() => new Set(
    (initialSettings.members ?? []).filter((member) => member.explicitGrant && member.role !== 'owner').map((member) => member.userId),
  ))
  const [autoRoleGrants, setAutoRoleGrants] = useState<AIRoleGrant[]>(() => normalizeGrantRows(initialSettings.autoRoleGrants))
  const [autoMemberGrants, setAutoMemberGrants] = useState<Set<number>>(() => new Set(
    (initialSettings.members ?? []).filter((member) => member.explicitAutoGrant).map((member) => member.userId),
  ))
  const [unrestrictedRoleGrants, setUnrestrictedRoleGrants] = useState<AIRoleGrant[]>(() => normalizeGrantRows(initialSettings.unrestrictedRoleGrants))
  const [unrestrictedMemberGrants, setUnrestrictedMemberGrants] = useState<Set<number>>(() => new Set(
    (initialSettings.members ?? []).filter((member) => member.explicitUnrestrictedGrant).map((member) => member.userId),
  ))
  const [modelError, setModelError] = useState<string | null>(null)
  const [modelDialogOpen, setModelDialogOpen] = useState(false)
  const [editingModel, setEditingModel] = useState<string | null>(null)
  const [modelDraft, setModelDraft] = useState({ model: '', maxInputTokens: '', inputPrice: '', outputPrice: '', reasoningLevels: [] as AIReasoningLevel[] })
  const [modelDialogError, setModelDialogError] = useState<string | null>(null)
  const [removeModelTarget, setRemoveModelTarget] = useState<string | null>(null)
  const [apiKeyEditing, setApiKeyEditing] = useState(false)
  const [accessSearch, setAccessSearch] = useState('')
  const [usageSearch, setUsageSearch] = useState('')
  const [busy, setBusy] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({})
  const [confirmDisableOpen, setConfirmDisableOpen] = useState(false)
  const [confirmRevokeOpen, setConfirmRevokeOpen] = useState(false)
  const [confirmAutoOpen, setConfirmAutoOpen] = useState(false)
  const [confirmUnrestrictedOpen, setConfirmUnrestrictedOpen] = useState(false)
  const [skillsStatus, setSkillsStatus] = useState<AIDraftStatus>('clean')
  const [exceptionsStatus, setExceptionsStatus] = useState<AIDraftStatus>('clean')
  const [refreshRequested, setRefreshRequested] = useState(false)
  const [pendingDraft, setPendingDraft] = useState<AISaveDraft | null>(null)
  const [pendingFlags, setPendingFlags] = useState({ revoke: false, auto: false, unrestricted: false })
  const [pendingEnableAfter, setPendingEnableAfter] = useState(false)
  const { error, notice, setError, setNotice, clear, errorRef, noticeRef } = useErrorNotice()
  const loginReturnTo = `/workspaces/${routeWorkspaceId}/settings/ai`
  const [modelColumns, setModelColumns] = useState<ListColumnsState | null>(initialColumns['ai.models'] ?? null)
  const [accessColumns, setAccessColumns] = useState<ListColumnsState | null>(initialColumns['ai.access'] ?? null)
  const [usageColumns, setUsageColumns] = useState<ListColumnsState | null>(initialColumns['ai.member_usage'] ?? null)
  useEffect(() => {
    setModelColumns(initialColumns['ai.models'] ?? null)
    setAccessColumns(initialColumns['ai.access'] ?? null)
    setUsageColumns(initialColumns['ai.member_usage'] ?? null)
  }, [routeWorkspaceId, initialColumns])
  const modelColumnOptions = [
    { key: 'model', label: labels.modelColumn },
    { key: 'inputLimit', label: labels.inputLimitColumn },
    { key: 'inputPrice', label: labels.inputPriceColumn },
    { key: 'outputPrice', label: labels.outputPriceColumn },
    { key: 'default', label: labels.defaultColumn },
  ]
  const visibleModelColumns = visibleColumnPrefs(modelColumnOptions, modelColumns, modelColumns?.fixed ?? ['model'])
  const accessColumnOptions = [
    { key: 'principal', label: labels.principalColumn },
    { key: 'aiAccess', label: labels.aiAccessColumn },
    { key: 'auto', label: labels.autoColumn },
    { key: 'unrestricted', label: labels.unrestrictedColumn },
  ]
  const visibleAccessColumns = visibleColumnPrefs(accessColumnOptions, accessColumns, accessColumns?.fixed ?? ['principal'])
  const memberUsageColumnOptions = [
    { key: 'member', label: labels.memberLabel },
    { key: 'actual', label: labels.actualLabel },
    { key: 'remaining', label: labels.remainingLabel },
    { key: 'cap', label: labels.capLabel },
    { key: 'reset', label: labels.resetLabel },
  ]
  const visibleMemberUsageColumns = visibleColumnPrefs(memberUsageColumnOptions, usageColumns, usageColumns?.fixed ?? ['member'])

  function resetFormTo(next: WorkspaceAISettings) {
    setModels(normalizeModelChoices(next))
    setRoleGrants(normalizeRoleGrants(next))
    setMemberGrants(new Set((next.members ?? []).filter((member) => member.explicitGrant && member.role !== 'owner').map((member) => member.userId)))
    setAutoRoleGrants(normalizeGrantRows(next.autoRoleGrants))
    setAutoMemberGrants(new Set((next.members ?? []).filter((member) => member.explicitAutoGrant).map((member) => member.userId)))
    setUnrestrictedRoleGrants(normalizeGrantRows(next.unrestrictedRoleGrants))
    setUnrestrictedMemberGrants(new Set((next.members ?? []).filter((member) => member.explicitUnrestrictedGrant).map((member) => member.userId)))
    setModelError(null)
    setApiKeyEditing(false)
    form.setFieldValue('provider', next.provider || 'openai')
    form.setFieldValue('model', next.model || '')
    form.setFieldValue('workspaceBudget', formatCentsAsUSD(next.workspaceMonthlyBudgetCents))
    form.setFieldValue('userBudget', formatCentsAsUSD(next.userMonthlyBudgetCents))
    form.setFieldValue('userRate', String(next.userRequestsPerMinute ?? 20))
    form.setFieldValue('workspaceRate', String(next.workspaceRequestsPerMinute ?? 100))
    form.setFieldValue('maxOutput', String(next.maxOutputTokens ?? 4096))
    form.setFieldValue('apiKey', '')
  }

  function applySettings(next: WorkspaceAISettings, resetForm: boolean) {
    setSaved(next)
    if (resetForm) resetFormTo(next)
    void queryClient.invalidateQueries({ queryKey: ['workspace-ai-settings', { workspaceId: routeWorkspaceId }] })
  }

  function problemText(problem: { code?: string } | null) {
    switch (problem?.code) {
      case 'ai-settings-invalid': return labels.invalid
      case 'ai-settings-stale': return labels.stale
      case 'ai-settings-secret-key': return labels.secretKey
      case 'ai-settings-incomplete': return labels.incomplete
      case 'ai-settings-unavailable': return labels.unavailable
      case 'ai-settings-confirmation-required': return labels.confirmationRequired
      case 'ai-settings-revocation-confirmation': return labels.revocationConfirmation
      case 'ai-settings-auto-confirmation': return labels.autoConfirmation
      case 'ai-settings-unrestricted-confirmation': return labels.unrestrictedConfirmation
      case 'ai-settings-denied': return labels.deniedSave
      default: return labels.unableSave
    }
  }

  async function refreshSaved() {
    try {
      const fresh = await queryClient.fetchQuery(workspaceAISettingsOptions({ workspaceId: routeWorkspaceId }))
      if (fresh.status === 'ok') setSaved(fresh.settings)
    } catch {
      // Keep the last loaded display when the refresh also fails.
    }
  }

  function jumpToFieldErrors(fields: Record<string, string>) {
    const firstKey = Object.keys(fields).find((key) => key in FIELD_ERROR_TABS)
    if (!firstKey) return
    onTabChange(FIELD_ERROR_TABS[firstKey])
    const targetId = FIELD_ERROR_IDS[firstKey]
    if (!targetId) return
    requestAnimationFrame(() => requestAnimationFrame(() => document.getElementById(targetId)?.focus()))
  }

  async function handleOutcome(
    outcome: { status: number; settings: WorkspaceAISettings | null; problem: { code?: string; fields?: Record<string, string> } | null },
    action: 'save' | 'enable' | 'disable',
  ): Promise<boolean> {
    if (outcome.status === 401) {
      window.location.href = `/login?return_to=${encodeURIComponent(loginReturnTo)}`
      return false
    }
    if (!outcome.problem && outcome.settings) {
      clear()
      setFieldErrors({})
      if (action === 'save') {
        applySettings(outcome.settings, true)
        setNotice(labels.saved)
      } else if (action === 'enable') {
        applySettings(outcome.settings, false)
        setNotice(outcome.settings.status === 'activation_blocked' ? labels.enabledSaved : labels.enabledActive)
      } else {
        applySettings(outcome.settings, false)
        setNotice(labels.disabledSaved)
      }
      return true
    }
    setNotice(null)
    const nextFields = outcome.problem?.fields ?? {}
    setFieldErrors(nextFields)
    jumpToFieldErrors(nextFields)
    setError(problemText(outcome.problem))
    if (outcome.problem?.code === 'ai-settings-stale') await refreshSaved()
    return false
  }

  async function reconcileAmbiguous(action: 'save' | 'enable' | 'disable', before: WorkspaceAISettings, draft?: AISaveDraft): Promise<AIReconcileResult> {
    try {
      const fresh = await queryClient.fetchQuery(workspaceAISettingsOptions({ workspaceId: routeWorkspaceId }))
      if (fresh.status !== 'ok') {
        setNotice(null)
        setError(labels.unableSave)
        return 'not_saved'
      }
      const after = fresh.settings
      const result = action === 'save' && draft ? reconcileAISave(draft, before, after) : reconcileAIPreference(action as 'enable' | 'disable', before, after)
      if (result === 'saved') {
        clear()
        setFieldErrors({})
        if (action === 'save') {
          applySettings(after, true)
          setNotice(labels.ambiguousSaved)
        } else if (action === 'enable') {
          applySettings(after, false)
          setNotice(after.status === 'activation_blocked' ? labels.enabledSaved : labels.enabledActive)
        } else {
          applySettings(after, false)
          setNotice(labels.disabledSaved)
        }
      } else if (result === 'changed_elsewhere') {
        setSaved(after)
        setNotice(null)
        setError(labels.ambiguousElsewhere)
      } else {
        setNotice(null)
        setError(labels.ambiguousNotSaved)
      }
      return result
    } catch {
      setNotice(null)
      setError(labels.unableSave)
      return 'not_saved'
    }
  }

  async function continueSave(draft: AISaveDraft, confirmed: { revoke: boolean; auto: boolean; unrestricted: boolean }, enableAfter = false) {
    const next = revokedList.length > 0 && !confirmed.revoke
      ? 'revoke'
      : autoChanges.length > 0 && !confirmed.auto
        ? 'auto'
        : unrestrictedChanges.length > 0 && !confirmed.unrestricted
          ? 'unrestricted'
          : null
    setPendingEnableAfter(enableAfter)
    if (next !== null) {
      setPendingDraft(draft)
      setPendingFlags(confirmed)
      setConfirmRevokeOpen(next === 'revoke')
      setConfirmAutoOpen(next === 'auto')
      setConfirmUnrestrictedOpen(next === 'unrestricted')
      return false
    }
    return submitSave(draft, confirmed, enableAfter)
  }

  async function enableSettings(previous: WorkspaceAISettings) {
    clear()
    setFieldErrors({})
    setBusy('enable')
    try {
      const outcome = await enableWorkspaceAISettings({ data: { workspaceId: routeWorkspaceId, csrf, revision: previous.revision } })
      await handleOutcome(outcome, 'enable')
    } catch {
      await reconcileAmbiguous('enable', previous)
    } finally {
      setBusy(null)
    }
  }

  async function submitSave(draft: AISaveDraft, confirmed: { revoke: boolean; auto: boolean; unrestricted: boolean }, enableAfter = false): Promise<boolean> {
    setConfirmRevokeOpen(false)
    setConfirmAutoOpen(false)
    setConfirmUnrestrictedOpen(false)
    setPendingDraft(null)
    setBusy('save')
    const before = saved
    let ok = false
    try {
      const outcome = await saveWorkspaceAISettings({
        data: {
          workspaceId: routeWorkspaceId, csrf, revision: before.revision,
          provider: draft.provider as 'openai', model: draft.model,
          workspaceMonthlyBudgetCents: draft.workspaceMonthlyBudgetCents,
          userMonthlyBudgetCents: draft.userMonthlyBudgetCents,
          userRequestsPerMinute: draft.userRequestsPerMinute,
          workspaceRequestsPerMinute: draft.workspaceRequestsPerMinute,
          maxOutputTokens: draft.maxOutputTokens,
          apiKey: draft.apiKey,
          roleGrants: draft.roleGrants,
          memberGrants: draft.memberGrants,
          confirmRevocation: confirmed.revoke,
          autoRoleGrants: draft.autoRoleGrants,
          autoMemberGrants: draft.autoMemberGrants,
          confirmAutoChange: confirmed.auto,
          unrestrictedRoleGrants: draft.unrestrictedRoleGrants,
          unrestrictedMemberGrants: draft.unrestrictedMemberGrants,
          confirmUnrestrictedChange: confirmed.unrestricted,
        },
      })
      ok = await handleOutcome(outcome, 'save')
      if (!ok && outcome.problem?.code === 'ai-settings-revocation-confirmation') {
        setPendingDraft(draft)
        setPendingFlags({ ...confirmed, revoke: false })
        setConfirmRevokeOpen(true)
      }
      if (!ok && outcome.problem?.code === 'ai-settings-auto-confirmation') {
        setPendingDraft(draft)
        setPendingFlags({ ...confirmed, auto: false })
        setConfirmAutoOpen(true)
      }
      if (!ok && outcome.problem?.code === 'ai-settings-unrestricted-confirmation') {
        setPendingDraft(draft)
        setPendingFlags({ ...confirmed, unrestricted: false })
        setConfirmUnrestrictedOpen(true)
      }
      if (ok && enableAfter && outcome.settings) await enableSettings(outcome.settings)
    } catch {
      const result = await reconcileAmbiguous('save', before, draft)
      ok = result === 'saved'
      if (ok) setPendingEnableAfter(false)
    } finally {
      setBusy(null)
      setPendingEnableAfter(false)
    }
    return ok
  }

  function buildDraft(value: { model: string; workspaceBudget: string; userBudget: string; userRate: string; workspaceRate: string; maxOutput: string; apiKey: string }) {
    const workspaceCents = parseUSDToCents(value.workspaceBudget)
    const userCents = parseUSDToCents(value.userBudget)
    const userRate = parseLimitInteger(value.userRate, 1, 20)
    const workspaceRate = parseLimitInteger(value.workspaceRate, 1, 100)
    const maxOutput = parseLimitInteger(value.maxOutput, 1, 4096)
    const errors: Record<string, string> = {}
    if (workspaceCents === null) errors.workspaceMonthlyBudgetCents = labels.invalidBudget
    if (userCents === null) errors.userMonthlyBudgetCents = labels.invalidBudget
    if (userRate === null) errors.userRequestsPerMinute = labels.invalidLimit
    if (workspaceRate === null) errors.workspaceRequestsPerMinute = labels.invalidLimit
    if (maxOutput === null) errors.maxOutputTokens = labels.invalidLimit
    if (workspaceCents === null || userCents === null || userRate === null || workspaceRate === null || maxOutput === null) {
      return { draft: null, errors }
    }
    if (models.length > 50) {
      errors.models = labels.modelIdentifierInvalid
      setModelError(labels.modelIdentifierInvalid)
      return { draft: null, errors }
    }
    return {
      draft: {
        provider: saved.provider || 'openai',
        model: value.model,
        workspaceMonthlyBudgetCents: workspaceCents,
        userMonthlyBudgetCents: userCents,
        userRequestsPerMinute: userRate,
        workspaceRequestsPerMinute: workspaceRate,
        maxOutputTokens: maxOutput,
        apiKey: value.apiKey,
        roleGrants: roleGrants.map((grant) => ({ role: grant.role, granted: grant.granted })),
        memberGrants: [...memberGrants].sort((a, b) => a - b),
        autoRoleGrants: autoRoleGrants.map((grant) => ({ role: grant.role, granted: grant.granted })),
        autoMemberGrants: [...autoMemberGrants].sort((a, b) => a - b),
        unrestrictedRoleGrants: unrestrictedRoleGrants.map((grant) => ({ role: grant.role, granted: grant.granted })),
        unrestrictedMemberGrants: [...unrestrictedMemberGrants].sort((a, b) => a - b),
      } satisfies AISaveDraft,
      errors: {},
    }
  }

  function applyDraftFailure(errors: Record<string, string>) {
    setFieldErrors(errors)
    jumpToFieldErrors(errors)
    setError(labels.invalid)
  }

  async function onSave(value: { model: string; workspaceBudget: string; userBudget: string; userRate: string; workspaceRate: string; maxOutput: string; apiKey: string }) {
    clear()
    setFieldErrors({})
    setModelError(null)
    const { draft, errors } = buildDraft(value)
    if (!draft) {
      applyDraftFailure(errors)
      return
    }
    await continueSave(draft, { revoke: false, auto: false, unrestricted: false })
  }

  async function onSaveAndEnable() {
    if (busy !== null) return
    clear()
    setFieldErrors({})
    setModelError(null)
    const { draft, errors } = buildDraft(form.state.values)
    if (!draft) {
      applyDraftFailure(errors)
      return
    }
    await continueSave(draft, { revoke: false, auto: false, unrestricted: false }, true)
  }

  function openAddModel() {
    setEditingModel(null)
    setModelDraft({ model: '', maxInputTokens: '', inputPrice: '', outputPrice: '', reasoningLevels: [...AI_REASONING_LEVELS] })
    setModelDialogError(null)
    setModelDialogOpen(true)
  }

  function openEditModel(option: AIModelChoice) {
    setEditingModel(option.model)
    setModelDraft({
      model: option.model,
      maxInputTokens: option.maxInputTokens > 0 ? String(option.maxInputTokens) : '',
      inputPrice: formatUSDPerMillionFromMicros(option.inputPriceMicrosPerMillion),
      outputPrice: formatUSDPerMillionFromMicros(option.outputPriceMicrosPerMillion),
      reasoningLevels: [...option.reasoningLevels],
    })
    setModelDialogError(null)
    setModelDialogOpen(true)
  }

  function saveModelDialog() {
    setModelDialogError(null)
    const candidate = modelDraft.model.trim()
    if (!editingModel && (!candidate || candidate.length > 100 || /\s/.test(candidate) || models.some((option) => option.model === candidate))) {
      setModelDialogError(labels.modelIdentifierInvalid)
      return
    }
    if (!editingModel && models.length >= 50) {
      setModelDialogError(labels.modelIdentifierInvalid)
      return
    }
    let maxInput: number | null = null
    if (modelDraft.maxInputTokens.trim() === '') maxInput = 0
    else if (/^\d+$/.test(modelDraft.maxInputTokens.trim())) {
      const parsed = Number(modelDraft.maxInputTokens.trim())
      maxInput = Number.isSafeInteger(parsed) && parsed >= 0 && parsed <= 10_000_000 ? parsed : null
    }
    let input = parseUSDPerMillionToMicros(modelDraft.inputPrice)
    let output = parseUSDPerMillionToMicros(modelDraft.outputPrice)
    if (input !== null && input > 100_000_000_000) input = null
    if (output !== null && output > 100_000_000_000) output = null
    if (maxInput === null || input === null || output === null) {
      setModelDialogError(labels.invalidLimit)
      return
    }
    const nextOption: AIModelChoice = {
      model: editingModel ?? candidate,
      maxInputTokens: maxInput,
      inputPriceMicrosPerMillion: input,
      outputPriceMicrosPerMillion: output,
      reasoningLevels: AI_REASONING_LEVELS.filter((level) => modelDraft.reasoningLevels.includes(level)),
    }
    if (editingModel) {
      setModels((current) => current.map((option) => option.model === editingModel ? nextOption : option))
    } else {
      setModels((current) => [...current, nextOption])
      if (!form.state.values.model) form.setFieldValue('model', candidate)
    }
    setModelError(null)
    setModelDialogOpen(false)
    setEditingModel(null)
  }

  function confirmRemoveModel() {
    const model = removeModelTarget
    if (!model) return
    setRemoveModelTarget(null)
    setModelError(null)
    setModels((current) => {
      const next = current.filter((option) => option.model !== model)
      if (form.state.values.model === model) form.setFieldValue('model', next[0]?.model ?? '')
      return next
    })
  }

  function toggleRoleGrant(role: AIRoleGrant['role'], checked: boolean) {
    setRoleGrants((current) => current.map((grant) => (grant.role === role ? { ...grant, granted: checked } : grant)))
  }

  function toggleMemberGrant(userId: number, checked: boolean) {
    setMemberGrants((current) => {
      const next = new Set(current)
      if (checked) next.add(userId)
      else next.delete(userId)
      return next
    })
  }

  function toggleAutoRoleGrant(role: AIRoleGrant['role'], checked: boolean) {
    setAutoRoleGrants((current) => current.map((grant) => (grant.role === role ? { ...grant, granted: checked } : grant)))
  }

  function toggleAutoMemberGrant(userId: number, checked: boolean) {
    setAutoMemberGrants((current) => {
      const next = new Set(current)
      if (checked) next.add(userId)
      else next.delete(userId)
      return next
    })
  }

  function toggleUnrestrictedRoleGrant(role: AIRoleGrant['role'], checked: boolean) {
    setUnrestrictedRoleGrants((current) => current.map((grant) => (grant.role === role ? { ...grant, granted: checked } : grant)))
  }

  function toggleUnrestrictedMemberGrant(userId: number, checked: boolean) {
    setUnrestrictedMemberGrants((current) => {
      const next = new Set(current)
      if (checked) next.add(userId)
      else next.delete(userId)
      return next
    })
  }

  async function onEnable() {
    if (busy !== null) return
    await enableSettings(saved)
  }

  async function onDisable() {
    if (busy !== null) return
    setConfirmDisableOpen(false)
    clear()
    setFieldErrors({})
    const before = saved
    setBusy('disable')
    try {
      const outcome = await disableWorkspaceAISettings({ data: { workspaceId: routeWorkspaceId, csrf, revision: before.revision, confirmed: true } })
      await handleOutcome(outcome, 'disable')
    } catch {
      await reconcileAmbiguous('disable', before)
    } finally {
      setBusy(null)
    }
  }

  const form = useAppForm(busyFormOptions({
    busyKey: 'save', setBusy,
    defaultValues: {
      provider: initialSettings.provider || 'openai',
      model: initialSettings.model || '',
      workspaceBudget: formatCentsAsUSD(initialSettings.workspaceMonthlyBudgetCents),
      userBudget: formatCentsAsUSD(initialSettings.userMonthlyBudgetCents),
      userRate: String(initialSettings.userRequestsPerMinute ?? 20),
      workspaceRate: String(initialSettings.workspaceRequestsPerMinute ?? 100),
      maxOutput: String(initialSettings.maxOutputTokens ?? 4096),
      apiKey: '',
    },
    onSubmit: onSave,
  }))
  const formValues = useSelector(form.store, (state) => state.values)
  const saving = busy !== null
  const statusLabel = labels[STATUS_LABEL_KEYS[saved.status] ?? ''] ?? saved.status
  const statusExplanation = labels[STATUS_EXPLAIN_KEYS[saved.status] ?? ''] ?? ''
  const savedProviderLabel = saved.provider === 'openai' || saved.provider === '' ? labels.providerOpenAI : saved.provider
  const savedModelLabel = saved.model || labels.notSet
  const savedLimitsLabel = saved.workspaceMonthlyBudgetCents > 0 && saved.userMonthlyBudgetCents > 0
    ? `$${formatCentsAsUSD(saved.workspaceMonthlyBudgetCents)} / $${formatCentsAsUSD(saved.userMonthlyBudgetCents)}`
    : labels.notSet
  const fieldError = (key: string) => fieldErrors[key] ?? null
  const members: WorkspaceAIMemberAccess[] = saved.members ?? []
  const revokedList = revokedMembers(members, roleGrants, memberGrants)
  const autoChanges = autoAccessChanges(
    members,
    {
      roleGrants: normalizeGrantRows(saved.roleGrants),
      memberGrants: new Set(members.filter((member) => member.explicitGrant && member.role !== 'owner').map((member) => member.userId)),
      autoRoleGrants: normalizeGrantRows(saved.autoRoleGrants),
      autoMemberGrants: new Set(members.filter((member) => member.explicitAutoGrant).map((member) => member.userId)),
    },
    { roleGrants, memberGrants, autoRoleGrants, autoMemberGrants },
  )
  const unrestrictedChanges = unrestrictedAccessChanges(
    members,
    {
      roleGrants: normalizeGrantRows(saved.roleGrants),
      memberGrants: new Set(members.filter((member) => member.explicitGrant && member.role !== 'owner').map((member) => member.userId)),
      autoRoleGrants: normalizeGrantRows(saved.autoRoleGrants),
      autoMemberGrants: new Set(members.filter((member) => member.explicitAutoGrant).map((member) => member.userId)),
      unrestrictedRoleGrants: normalizeGrantRows(saved.unrestrictedRoleGrants),
      unrestrictedMemberGrants: new Set(members.filter((member) => member.explicitUnrestrictedGrant).map((member) => member.userId)),
    },
    { roleGrants, memberGrants, autoRoleGrants, autoMemberGrants, unrestrictedRoleGrants, unrestrictedMemberGrants },
  )
  const sourceLabel = (source: string) => {
    switch (source) {
      case 'owner': return labels.sourceOwner
      case 'role': return labels.sourceRole
      case 'member': return labels.sourceMember
      case 'role_and_member': return labels.sourceRoleAndMember
      default: return labels.sourceNone
    }
  }
  const autoSourceLabel = (source: string) => {
    switch (source) {
      case 'role': return labels.autoSourceRole
      case 'member': return labels.autoSourceMember
      case 'role_and_member': return labels.autoSourceRoleAndMember
      default: return labels.autoSourceNone
    }
  }
  const unrestrictedSourceLabel = (source: string) => {
    switch (source) {
      case 'role': return labels.unrestrictedSourceRole
      case 'member': return labels.unrestrictedSourceMember
      case 'role_and_member': return labels.unrestrictedSourceRoleAndMember
      default: return labels.unrestrictedSourceNone
    }
  }
  const roleLabel = (role: string) => {
    switch (role) {
      case 'owner': return labels.roleOwner
      case 'admin': return labels.roleAdmin
      case 'member': return labels.roleMember
      default: return labels.roleViewer
    }
  }
  const reasoningLabel = (level: string) => {
    switch (level) {
      case 'low': return labels.reasoningLow
      case 'medium': return labels.reasoningMedium
      default: return labels.reasoningHigh
    }
  }
  const usageBlockText = (usage: NonNullable<WorkspaceAISettings['usage']>) => {
    switch (budgetState(usage)) {
      case 'overage_unresolved': return labels.blockOverage
      case 'unknown_held': return labels.blockUnknownHeld
      case 'cap_exceeded': return `${labels.blockCapExceeded} ${labels.resetLabel}: ${formatUTCReset(usage.resetsAt)}.`
      default: return labels.blockOther
    }
  }

  const savedMembers = saved.members ?? []
  const savedModels = normalizeModelChoices(saved)
  const savedMemberGrants = savedMembers.filter((member) => member.explicitGrant && member.role !== 'owner').map((member) => member.userId)
  const savedAutoMemberGrants = savedMembers.filter((member) => member.explicitAutoGrant).map((member) => member.userId)
  const savedUnrestrictedMemberGrants = savedMembers.filter((member) => member.explicitUnrestrictedGrant).map((member) => member.userId)
  const parsedWorkspaceBudget = parseUSDToCents(formValues.workspaceBudget)
  const parsedUserBudget = parseUSDToCents(formValues.userBudget)
  const parsedUserRate = parseLimitInteger(formValues.userRate, 1, 20)
  const parsedWorkspaceRate = parseLimitInteger(formValues.workspaceRate, 1, 100)
  const parsedMaxOutput = parseLimitInteger(formValues.maxOutput, 1, 4096)
  const dirty =
    formValues.apiKey.trim() !== '' ||
    formValues.model !== (saved.model || '') ||
    parsedWorkspaceBudget !== saved.workspaceMonthlyBudgetCents ||
    parsedUserBudget !== saved.userMonthlyBudgetCents ||
    parsedUserRate !== (saved.userRequestsPerMinute ?? 20) ||
    parsedWorkspaceRate !== (saved.workspaceRequestsPerMinute ?? 100) ||
    parsedMaxOutput !== (saved.maxOutputTokens ?? 4096) ||
    JSON.stringify(models) !== JSON.stringify(savedModels) ||
    !equivalentRoleGrants(roleGrants, normalizeRoleGrants(saved)) ||
    !equivalentSet(memberGrants, savedMemberGrants) ||
    !equivalentRoleGrants(autoRoleGrants, normalizeGrantRows(saved.autoRoleGrants)) ||
    !equivalentSet(autoMemberGrants, savedAutoMemberGrants) ||
    !equivalentRoleGrants(unrestrictedRoleGrants, normalizeGrantRows(saved.unrestrictedRoleGrants)) ||
    !equivalentSet(unrestrictedMemberGrants, savedUnrestrictedMemberGrants)
  const setupMissing: Array<{ tab: AISettingsTab; label: string }> = []
  if (!saved.apiKeySet && formValues.apiKey.trim() === '') setupMissing.push({ tab: 'providers', label: labels.setupProviderKey })
  if (models.length === 0) setupMissing.push({ tab: 'models', label: labels.setupModels })
  const defaultModelOption = models.find((option) => option.model === formValues.model)
  if (!formValues.model || !defaultModelOption) setupMissing.push({ tab: 'models', label: labels.setupDefaultModel })
  else if (defaultModelOption.maxInputTokens <= 0 || defaultModelOption.inputPriceMicrosPerMillion <= 0 || defaultModelOption.outputPriceMicrosPerMillion <= 0) setupMissing.push({ tab: 'models', label: labels.setupModelPricing })
  if (parsedWorkspaceBudget === null || parsedWorkspaceBudget <= 0 || parsedUserBudget === null || parsedUserBudget <= 0) setupMissing.push({ tab: 'budget', label: labels.setupBudgets })
  const stagedComplete = setupMissing.length === 0 && parsedUserRate !== null && parsedWorkspaceRate !== null && parsedMaxOutput !== null
  const effectiveMemberCount = savedMembers.filter((member) => member.effective).length
  const activeConfigTab = activeTab === 'overview' || activeTab === 'access' || activeTab === 'budget'
  const tabErrorCounts = Object.keys(fieldErrors).reduce<Partial<Record<AISettingsTab, number>>>((counts, key) => {
    const tab = FIELD_ERROR_TABS[key]
    if (tab) counts[tab] = (counts[tab] ?? 0) + 1
    return counts
  }, {})
  const statusTone = saved.status === 'enabled' ? 'success' : saved.status === 'ready' ? 'info' : saved.status === 'unavailable' ? 'destructive' : saved.status === 'disabled' ? 'secondary' : 'warning'
  const resetStagedChanges = () => {
    resetFormTo(saved)
    setFieldErrors({})
    setModelError(null)
    setModelDialogOpen(false)
    setEditingModel(null)
    setRemoveModelTarget(null)
    clear()
  }
  const shouldBlockNav = useCallback(({ current, next }: { current: { pathname: string }; next: { pathname: string } }) => current.pathname !== next.pathname, [])
  const draftStatus = aiDraftStatus(saving ? 'saving' : dirty || modelDialogOpen ? 'dirty' : 'clean', skillsStatus, exceptionsStatus)
  const blocker = useBlocker({
    shouldBlockFn: shouldBlockNav,
    disabled: draftStatus === 'clean',
    enableBeforeUnload: true,
    withResolver: true,
  })
  useEffect(() => {
    if (blocker.status === 'blocked' && draftStatus === 'clean') blocker.proceed()
  }, [blocker, draftStatus])
  useEffect(() => {
    if (!refreshRequested || draftStatus !== 'clean') return
    let cancelled = false
    const options = workspaceAISettingsOptions({ workspaceId: routeWorkspaceId })
    // A settings read started before the provider write may still be in flight.
    void queryClient.cancelQueries({ queryKey: options.queryKey, exact: true }).then(async () => {
      if (cancelled) return
      const fresh = await queryClient.fetchQuery({ ...options, staleTime: 0 })
      if (cancelled) return
      if (fresh.status !== 'ok') return setError(labels.unableRefresh)
      setSaved(fresh.settings)
      resetFormTo(fresh.settings)
    }).catch(() => {
      if (!cancelled) setError(labels.unableRefresh)
    }).finally(() => {
      if (!cancelled) setRefreshRequested(false)
    })
    return () => { cancelled = true }
  }, [refreshRequested, draftStatus, routeWorkspaceId, queryClient])

  return (
    <div className={pageStackClass}>
      <PageHeader title={labels.title} eyebrow={labels.subtitle} description={labels.intro} />

      {error ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">
          <span>{error}</span>
        </Alert>
      ) : null}
      {notice && !error ? (
        <Alert variant="success" ref={noticeRef} tabIndex={-1} role="status" className="outline-none">
          <span>{notice}</span>
        </Alert>
      ) : null}

      <section className={panelVariants({ className: 'min-w-0' })} aria-labelledby="ai-status-heading">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            <h2 id="ai-status-heading" className={headingSectionClass}>{labels.statusTitle}</h2>
            <p className="mt-2 max-w-3xl text-sm" role="status" aria-live="polite">
              <Badge variant={statusTone}>{statusLabel}</Badge>{statusExplanation ? <span className="ml-2 text-muted-foreground">{statusExplanation}</span> : null}
            </p>
          </div>
          {dirty ? <Badge variant="warning">{labels.unsavedBadge}</Badge> : null}
        </div>
        <dl className="mt-3 grid gap-3 sm:grid-cols-2">
          <div className="min-w-0">
            <dt className="text-sm text-muted-foreground">{labels.savedPreference}</dt>
            <dd className="break-words font-medium">{saved.savedEnabled ? labels.preferenceEnabled : labels.preferenceDisabled}</dd>
          </div>
          <div className="min-w-0">
            <dt className="text-sm text-muted-foreground">{labels.activationGate}</dt>
            <dd className="break-words font-medium">{saved.activationGateOpen ? labels.gateOpen : labels.gateClosed}</dd>
          </div>
        </dl>
      </section>

      <Tabs value={activeTab} onValueChange={(value) => onTabChange(value as AISettingsTab)} className="min-w-0">
        <div className="pb-1">
          <TabsList aria-label={labels.tabsLabel}>
            {([
              ['overview', labels.tabOverview],
              ['providers', labels.tabProviders],
              ['models', labels.tabModels],
              ['access', labels.tabAccess],
              ['budget', labels.tabBudget],
              ['skills', labels.tabSkills],
              ['exceptions', labels.tabExceptions],
            ] as Array<[AISettingsTab, string]>).map(([value, text]) => (
              <TabsTrigger key={value} value={value} className="px-2 sm:px-3">
                {text}
                {value !== 'overview' && tabErrorCounts[value] ? <Badge variant="destructive">{tabErrorCounts[value]}</Badge> : null}
              </TabsTrigger>
            ))}
          </TabsList>
        </div>

        <form onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} aria-busy={saving} noValidate>
          <form.AppForm>
            <fieldset disabled={saving}>
              <TabsContent value="overview" keepMounted className="pt-4">
                <section className={panelVariants({ className: 'min-w-0' })} aria-labelledby="ai-overview-heading">
                  <h2 id="ai-overview-heading" className={headingSectionClass}>{labels.overviewTitle}</h2>
                  {dirty ? (
                    <Alert variant="warning" role="status" className="mt-3"><span>{labels.overviewUnsaved}</span></Alert>
                  ) : null}
                  <dl className="mt-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                    <div className="min-w-0 rounded-md border border-border bg-surface p-3">
                      <dt className="text-sm text-muted-foreground">{labels.tabConnection}</dt>
                      <dd className="mt-1 break-words font-medium">{savedProviderLabel}</dd>
                      <dd className="mt-1 break-words text-sm text-muted-foreground">{savedModelLabel}</dd>
                    </div>
                    <div className="min-w-0 rounded-md border border-border bg-surface p-3">
                      <dt className="text-sm text-muted-foreground">{labels.accessSection}</dt>
                      <dd className="mt-1 break-words font-medium">{effectiveMemberCount} / {members.length} {labels.members}</dd>
                      <dd className="mt-1 text-sm text-muted-foreground">
                        <button type="button" className={textLinkClass} onClick={() => onTabChange('access')}>{labels.manageAccess}</button>
                      </dd>
                    </div>
                    <div className="min-w-0 rounded-md border border-border bg-surface p-3">
                      <dt className="text-sm text-muted-foreground">{labels.spendingSection}</dt>
                      <dd className="mt-1 break-words font-medium">{savedLimitsLabel}</dd>
                      {saved.usage ? <dd className="mt-1 text-sm text-muted-foreground">{labels.actualLabel}: {formatCentsUSD(saved.usage.actualCents)} · {labels.remainingLabel}: {formatCentsUSD(saved.usage.remainingCents)}</dd> : null}
                    </div>
                  </dl>
                  <div className="mt-5">
                    <h3 className="font-semibold">{labels.setupChecklist}</h3>
                    {setupMissing.length === 0 ? (
                      <p className="mt-2 text-sm text-muted-foreground">{labels.setupComplete}</p>
                    ) : (
                      <ul className="mt-2 flex list-none flex-col gap-2 p-0 text-sm">
                        {setupMissing.map((item) => (
                          <li key={`${item.tab}-${item.label}`} className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-border bg-surface px-3 py-2">
                            <span className="min-w-0 break-words">{item.label}</span>
                            <Button type="button" variant="outline" size="sm" className="min-h-11" onClick={() => onTabChange(item.tab)}>{labels.goToTab}</Button>
                          </li>
                        ))}
                      </ul>
                    )}
                  </div>
                  <Alert variant="warning" role="note" className="mt-4">
                    <span className="break-words">{labels.retentionNotice}</span>
                  </Alert>
                  <div className="mt-4 flex flex-wrap gap-2">
                    {saved.savedEnabled ? (
                      <>
                        <Button type="button" className="min-h-11" onClick={() => onTabChange('access')}>{labels.manageAccess}</Button>
                        {dirty ? <Button type="button" variant="outline" className="min-h-11" disabled={saving} onClick={() => void form.handleSubmit()}>{busy === 'save' ? labels.saving : labels.saveChanges}</Button> : null}
                        <Button type="button" variant="destructive" className="min-h-11" disabled={saving} onClick={() => setConfirmDisableOpen(true)}>
                          {busy === 'disable' ? labels.disabling : labels.disable}
                        </Button>
                      </>
                    ) : dirty && stagedComplete ? (
                      <Button type="button" className="min-h-11" disabled={saving} onClick={() => void onSaveAndEnable()}>
                        {busy === 'enable' || busy === 'save' ? labels.saving : labels.saveAndEnable}
                      </Button>
                    ) : setupMissing.length > 0 ? (
                      <>
                        <Button type="button" className="min-h-11" onClick={() => onTabChange(setupMissing[0].tab)}>{labels.completeSetup}</Button>
                        {dirty ? <Button type="button" variant="outline" className="min-h-11" disabled={saving} onClick={() => void form.handleSubmit()}>{busy === 'save' ? labels.saving : labels.saveChanges}</Button> : null}
                      </>
                    ) : (
                      <>
                        <Button type="button" className="min-h-11" disabled={saved.status !== 'ready' || saving} onClick={() => void onEnable()}>
                          {busy === 'enable' ? labels.enabling : labels.enable}
                        </Button>
                        {dirty ? <Button type="button" variant="outline" className="min-h-11" disabled={saving} onClick={() => void form.handleSubmit()}>{busy === 'save' ? labels.saving : labels.saveChanges}</Button> : null}
                      </>
                    )}
                  </div>
                  {!saved.savedEnabled && saved.status !== 'ready' && setupMissing.length === 0 ? (
                    <p className="mt-2 max-w-xl text-sm text-muted-foreground">{labels.enableBlocked}</p>
                  ) : null}
                </section>
              </TabsContent>

              <TabsContent value="connection" keepMounted className="pt-4">
                <section className={panelVariants({ className: 'min-w-0' })} aria-labelledby="ai-config-heading">
                  <h2 id="ai-config-heading" className={headingSectionClass}>{labels.tabConnection}</h2>
                  <div className="mt-4 grid gap-4 md:grid-cols-2">
                    <div className="min-w-0 rounded-md border border-border bg-surface p-3">
                      <p className="text-sm font-medium">{labels.provider}</p>
                      <p className="mt-1 font-medium">{labels.providerOpenAI}</p>
                      <p className="mt-1 text-sm text-muted-foreground">{labels.providerStatic}</p>
                    </div>
                    <div className="min-w-0 rounded-md border border-border bg-surface p-3">
                      {saved.apiKeySet && !apiKeyEditing ? (
                        <>
                          <p className="text-sm font-medium">{labels.apiKey}</p>
                          <p className="mt-1 font-medium">{labels.apiKeySaved}</p>
                          <div className="mt-2 flex flex-wrap items-center gap-2">
                            <Badge variant="success">{labels.apiKeySavedShort}</Badge>
                            <Button type="button" variant="outline" className="min-h-11" onClick={() => setApiKeyEditing(true)}>{labels.apiKeyReplace}</Button>
                          </div>
                        </>
                      ) : (
                        <>
                          {!saved.apiKeySet ? <p className="text-sm text-muted-foreground">{labels.apiKeyNotSaved}</p> : null}
                          <form.AppField name="apiKey">
                            {() => (
                              <PasswordField
                                id="ai-api-key" name="api_key" label={labels.apiKey} required={false} autoComplete="off"
                                toggleLabel={labels.showKey} maxLength={1024}
                                help={labels.apiKeyHelp} helpId="ai-api-key-help" helpBeforeLabel
                                error={fieldError('apiKey')} className={FIELD_CLASS}
                              />
                            )}
                          </form.AppField>
                          {saved.apiKeySet ? (
                            <Button type="button" variant="outline" className="mt-2 min-h-11" onClick={() => { form.setFieldValue('apiKey', ''); setApiKeyEditing(false) }}>{labels.apiKeyCancelReplace}</Button>
                          ) : null}
                        </>
                      )}
                    </div>
                  </div>

                  <section className="mt-6" aria-labelledby="ai-models-heading">
                    <div className="flex flex-wrap items-start justify-between gap-2">
                      <div className="min-w-0">
                        <h3 id="ai-models-heading" className="font-semibold">{labels.modelsSection}</h3>
                        <p className="mt-1 max-w-2xl text-sm text-muted-foreground">{labels.modelsHelp}</p>
                      </div>
                      <Button id="ai-add-model" type="button" variant="outline" className="min-h-11" onClick={openAddModel}>{labels.addModel}</Button>
                    </div>
                    {modelError ? <p role="alert" className="mt-2 text-sm text-destructive">{modelError}</p> : null}
                    {models.length === 0 ? (
                      <p className="mt-3 text-sm text-muted-foreground">{labels.noModels}</p>
                    ) : (
                      <>
                        {modelColumns ? <div className="mt-3 flex flex-wrap items-center gap-2">
                          <ServerColumnSelector
                            workspaceId={routeWorkspaceId}
                            listKey="ai.models"
                            csrf={csrf}
                            columns={modelColumns}
                            options={modelColumnOptions}
                            fixedKeys={['model']}
                            locale={locale}
                            ariaLabel={`${locale === 'es' ? 'Columnas' : 'Columns'}: ${labels.modelsSection}`}
                            panelId="ai-models-columns"
                            onColumnsChange={setModelColumns}
                          />
                        </div> : null}
                        <div className="mt-2 max-w-full overflow-x-auto">
                        <table className={RESPONSIVE_TABLE} aria-label={labels.modelsTableLabel}>
                          <thead className={RESPONSIVE_THEAD}>
                            <tr>
                              {visibleModelColumns.map((column) => <th key={column.key} scope="col" className={RESPONSIVE_HEAD_CELL}>{column.label}</th>)}
                              <th scope="col" className={RESPONSIVE_HEAD_CELL}>{labels.actionsColumn}</th>
                            </tr>
                          </thead>
                          <tbody className={RESPONSIVE_TBODY}>
                            {models.map((option) => {
                              const isDefaultModel = formValues.model === option.model
                              const cells = {
                                model: (
                                  <th key="model" scope="row" className={RESPONSIVE_ROW_HEADER}>
                                    <span className={MOBILE_LABEL}>{labels.modelColumn}</span>
                                    <span className="break-all font-medium">{option.model}</span>
                                    {option.maxInputTokens <= 0 || option.inputPriceMicrosPerMillion <= 0 || option.outputPriceMicrosPerMillion <= 0 ? (
                                      <Badge variant="warning" className="mt-1">{labels.pricingIncomplete}</Badge>
                                    ) : null}
                                    {option.reasoningLevels.length > 0 ? (
                                      <span className="mt-1 flex flex-wrap gap-1">
                                        {option.reasoningLevels.map((level) => <Badge key={level} variant="outline">{reasoningLabel(level)}</Badge>)}
                                      </span>
                                    ) : null}
                                  </th>
                                ),
                                inputLimit: (
                                  <td key="inputLimit" className={RESPONSIVE_CELL}>
                                    <span className={MOBILE_LABEL}>{labels.inputLimitColumn}</span>
                                    {option.maxInputTokens > 0 ? option.maxInputTokens.toLocaleString() : labels.notSet}
                                  </td>
                                ),
                                inputPrice: (
                                  <td key="inputPrice" className={RESPONSIVE_CELL}>
                                    <span className={MOBILE_LABEL}>{labels.inputPriceColumn}</span>
                                    {formatUSDPerMillionFromMicros(option.inputPriceMicrosPerMillion)}
                                  </td>
                                ),
                                outputPrice: (
                                  <td key="outputPrice" className={RESPONSIVE_CELL}>
                                    <span className={MOBILE_LABEL}>{labels.outputPriceColumn}</span>
                                    {formatUSDPerMillionFromMicros(option.outputPriceMicrosPerMillion)}
                                  </td>
                                ),
                                default: (
                                  <td key="default" className={RESPONSIVE_CELL}>
                                    <span className={MOBILE_LABEL}>{labels.defaultColumn}</span>
                                    {isDefaultModel ? (
                                      <Badge variant="success">{labels.defaultBadge}</Badge>
                                    ) : (
                                      <Button type="button" variant="outline" size="sm" className="min-h-11" onClick={() => form.setFieldValue('model', option.model)}>{labels.makeDefault}</Button>
                                    )}
                                  </td>
                                ),
                              }
                              return (
                                <tr key={option.model} className={RESPONSIVE_ROW}>
                                  {visibleModelColumns.map((column) => cells[column.key as keyof typeof cells])}
                                  <td className={RESPONSIVE_CELL}>
                                    <span className={MOBILE_LABEL}>{labels.actionsColumn}</span>
                                    <span className="flex flex-wrap gap-2">
                                      <Button type="button" variant="outline" size="sm" className="min-h-11" onClick={() => openEditModel(option)}>{labels.editModel}</Button>
                                      <Button type="button" variant="outline" size="sm" className="min-h-11" aria-label={`${labels.removeModel} ${option.model}`} onClick={() => setRemoveModelTarget(option.model)}>{labels.removeModel}</Button>
                                    </span>
                                  </td>
                                </tr>
                              )
                            })}
                          </tbody>
                        </table>
                        </div>
                      </>
                    )}
                  </section>
                </section>
              </TabsContent>

              <TabsContent value="access" keepMounted className="pt-4">
                <section className={panelVariants({ className: 'min-w-0' })} aria-labelledby="ai-access-heading">
                  <h2 id="ai-access-heading" className={headingSectionClass}>{labels.tabAccess}</h2>
                  <p id="ai-access-help" className="mt-2 max-w-3xl text-sm text-muted-foreground">{labels.accessHelp}</p>
                  <Collapsible className="mt-2" trigger={labels.howModesWork} triggerClassName="min-h-11 w-auto justify-start px-0 py-0 font-medium hover:bg-transparent" panelClassName="mt-2 max-w-3xl text-sm text-muted-foreground">
                    <p>{labels.autoModesHelp}</p>
                  </Collapsible>
                  <div className="mt-3">
                    <label htmlFor="ai-access-search" className="block text-sm font-medium">{labels.searchMembers}</label>
                    <Input id="ai-access-search" type="search" value={accessSearch} onChange={(event) => setAccessSearch(event.target.value)} placeholder={labels.searchMembers} className="mt-1 max-w-sm" />
                  </div>
                  {accessColumns ? <div className="mt-3 flex flex-wrap items-center gap-2">
                    <ServerColumnSelector
                      workspaceId={routeWorkspaceId}
                      listKey="ai.access"
                      csrf={csrf}
                      columns={accessColumns}
                      options={accessColumnOptions}
                      fixedKeys={['principal']}
                      locale={locale}
                      ariaLabel={`${locale === 'es' ? 'Columnas' : 'Columns'}: ${labels.tabAccess}`}
                      panelId="ai-access-columns"
                      onColumnsChange={setAccessColumns}
                    />
                  </div> : null}
                  <div className="mt-2 max-w-full overflow-x-auto">
                    <table className={RESPONSIVE_TABLE} aria-label={labels.accessTableLabel} aria-describedby="ai-access-help">
                      <thead className={RESPONSIVE_THEAD}>
                        <tr>
                          {visibleAccessColumns.map((column) => (
                            <th key={column.key} scope="col" className={RESPONSIVE_HEAD_CELL}>{column.label}</th>
                          ))}
                        </tr>
                      </thead>
                      <tbody className={RESPONSIVE_TBODY}>
                        {roleGrants.map((grant) => {
                          const roleAuto = autoRoleGrants.find((item) => item.role === grant.role)?.granted ?? false
                          const roleUnrestricted = unrestrictedRoleGrants.find((item) => item.role === grant.role)?.granted ?? false
                          const roleUnrestrictedDisabled = !roleUnrestricted && !(grant.granted && roleAuto)
                          const cells = {
                            principal: (
                              <th key="principal" scope="row" className={RESPONSIVE_ROW_HEADER}>
                                <span className={MOBILE_LABEL}>{labels.principalColumn}</span>
                                <Badge variant="outline">{roleLabel(grant.role)}</Badge>
                              </th>
                            ),
                            aiAccess: (
                              <td key="aiAccess" className={RESPONSIVE_CELL}>
                                <span className={MOBILE_LABEL}>{labels.aiAccessColumn}</span>
                                <label htmlFor={`ai-role-${grant.role}`} className="flex min-h-11 items-center gap-2">
                                  <Checkbox id={`ai-role-${grant.role}`} checked={grant.granted} onCheckedChange={(checked) => toggleRoleGrant(grant.role, checked === true)} />
                                  <span>{roleLabel(grant.role)}</span>
                                </label>
                              </td>
                            ),
                            auto: (
                              <td key="auto" className={RESPONSIVE_CELL}>
                                <span className={MOBILE_LABEL}>{labels.autoColumn}</span>
                                <label htmlFor={`ai-auto-role-${grant.role}`} className="flex min-h-11 items-center gap-2">
                                  <Checkbox id={`ai-auto-role-${grant.role}`} checked={roleAuto} onCheckedChange={(checked) => toggleAutoRoleGrant(grant.role, checked === true)} />
                                  <span>{roleLabel(grant.role)}</span>
                                </label>
                                {!grant.granted ? <p className="text-xs text-muted-foreground">{labels.autoUnavailableForMember}</p> : null}
                              </td>
                            ),
                            unrestricted: (
                              <td key="unrestricted" className={RESPONSIVE_CELL}>
                                <span className={MOBILE_LABEL}>{labels.unrestrictedColumn}</span>
                                <label htmlFor={`ai-unrestricted-role-${grant.role}`} className="flex min-h-11 items-center gap-2">
                                  <Checkbox
                                    id={`ai-unrestricted-role-${grant.role}`}
                                    checked={roleUnrestricted}
                                    disabled={roleUnrestrictedDisabled}
                                    onCheckedChange={(checked) => toggleUnrestrictedRoleGrant(grant.role, checked === true)}
                                  />
                                  <span>{roleLabel(grant.role)}</span>
                                </label>
                                {roleUnrestrictedDisabled ? <p className="text-xs text-muted-foreground">{labels.unrestrictedRequiresAuto}</p> : null}
                              </td>
                            ),
                          }
                          return (
                            <tr key={grant.role} className={RESPONSIVE_ROW}>
                              {visibleAccessColumns.map((column) => cells[column.key as keyof typeof cells])}
                            </tr>
                          )
                        })}
                        {members.filter((member) => {
                          const query = accessSearch.trim().toLowerCase()
                          if (!query) return true
                          return `${member.displayName} ${member.email} ${roleLabel(member.role)}`.toLowerCase().includes(query)
                        }).map((member) => {
                          const accessPreview = effectiveMemberAccess(member, roleGrants, memberGrants)
                          const autoPreview = effectiveMemberAutoAccess(member, roleGrants, memberGrants, autoRoleGrants, autoMemberGrants)
                          const unrestrictedPreview = effectiveMemberUnrestrictedAccess(member, roleGrants, memberGrants, autoRoleGrants, autoMemberGrants, unrestrictedRoleGrants, unrestrictedMemberGrants)
                          const unrestrictedDisabled = !unrestrictedMemberGrants.has(member.userId) && !autoPreview.effective
                          const inheritedAccess = member.role !== 'owner' && !memberGrants.has(member.userId) && accessPreview.effective
                          const inheritedAuto = !autoMemberGrants.has(member.userId) && autoPreview.effective
                          const inheritedUnrestricted = !unrestrictedMemberGrants.has(member.userId) && unrestrictedPreview.effective
                          const cells = {
                            principal: (
                              <th key="principal" scope="row" className={RESPONSIVE_ROW_HEADER}>
                                <span className={MOBILE_LABEL}>{labels.principalColumn}</span>
                                <span className="break-all font-medium">{member.displayName || member.email}</span>
                                <span className="mt-1 block break-all text-xs text-muted-foreground">{member.email} · {roleLabel(member.role)}</span>
                              </th>
                            ),
                            aiAccess: (
                              <td key="aiAccess" className={RESPONSIVE_CELL}>
                                <span className={MOBILE_LABEL}>{labels.aiAccessColumn}</span>
                                {member.role === 'owner' ? (
                                  <Badge variant="info">{labels.sourceOwner}</Badge>
                                ) : (
                                  <label htmlFor={`ai-member-${member.userId}`} className="flex min-h-11 items-center gap-2">
                                    <Checkbox id={`ai-member-${member.userId}`} checked={memberGrants.has(member.userId)} onCheckedChange={(checked) => toggleMemberGrant(member.userId, checked === true)} />
                                    <span>{member.displayName || member.email}</span>
                                  </label>
                                )}
                                {inheritedAccess ? <Badge variant="info" className="mt-1">{labels.includedVia} {roleLabel(member.role)}</Badge> : null}
                                {member.role !== 'owner' ? <p className="mt-1 text-xs text-muted-foreground">{labels.effectiveLabel}: {accessPreview.effective ? labels.accessGranted : labels.accessRevoked} · {sourceLabel(accessPreview.source)}</p> : null}
                              </td>
                            ),
                            auto: (
                              <td key="auto" className={RESPONSIVE_CELL}>
                                <span className={MOBILE_LABEL}>{labels.autoColumn}</span>
                                <label htmlFor={`ai-auto-member-${member.userId}`} className="flex min-h-11 items-center gap-2">
                                  <Checkbox id={`ai-auto-member-${member.userId}`} checked={autoMemberGrants.has(member.userId)} onCheckedChange={(checked) => toggleAutoMemberGrant(member.userId, checked === true)} />
                                  <span>{member.displayName || member.email}</span>
                                </label>
                                {inheritedAuto ? <Badge variant="info" className="mt-1">{labels.includedVia} {roleLabel(member.role)}</Badge> : null}
                                {!accessPreview.effective ? <p className="text-xs text-muted-foreground">{labels.autoUnavailableForMember}</p> : null}
                                <p className="mt-1 text-xs text-muted-foreground">{labels.effectiveLabel}: {autoPreview.effective ? labels.autoGranted : labels.autoNotGranted} · {autoSourceLabel(autoPreview.source)}</p>
                              </td>
                            ),
                            unrestricted: (
                              <td key="unrestricted" className={RESPONSIVE_CELL}>
                                <span className={MOBILE_LABEL}>{labels.unrestrictedColumn}</span>
                                <label htmlFor={`ai-unrestricted-member-${member.userId}`} className="flex min-h-11 items-center gap-2">
                                  <Checkbox
                                    id={`ai-unrestricted-member-${member.userId}`}
                                    checked={unrestrictedMemberGrants.has(member.userId)}
                                    disabled={unrestrictedDisabled}
                                    onCheckedChange={(checked) => toggleUnrestrictedMemberGrant(member.userId, checked === true)}
                                  />
                                  <span>{member.displayName || member.email}</span>
                                </label>
                                {inheritedUnrestricted ? <Badge variant="info" className="mt-1">{labels.includedVia} {roleLabel(member.role)}</Badge> : null}
                                {unrestrictedDisabled ? <p className="text-xs text-muted-foreground">{labels.unrestrictedRequiresAuto}</p> : null}
                                <p className="mt-1 text-xs text-muted-foreground">{labels.effectiveLabel}: {unrestrictedPreview.effective ? labels.unrestrictedGranted : labels.unrestrictedNotGranted} · {unrestrictedSourceLabel(unrestrictedPreview.source)}</p>
                              </td>
                            ),
                          }
                          return (
                            <tr key={member.userId} className={RESPONSIVE_ROW}>
                              {visibleAccessColumns.map((column) => cells[column.key as keyof typeof cells])}
                            </tr>
                          )
                        })}
                        {members.filter((member) => {
                          const query = accessSearch.trim().toLowerCase()
                          return !query || `${member.displayName} ${member.email} ${roleLabel(member.role)}`.toLowerCase().includes(query)
                        }).length === 0 ? (
                          <tr className={RESPONSIVE_ROW}><td className={RESPONSIVE_CELL} colSpan={visibleAccessColumns.length}>{labels.noMemberMatches}</td></tr>
                        ) : null}
                      </tbody>
                    </table>
                  </div>
                  {fieldErrors.roleGrants ? <p role="alert" className="mt-2 text-sm text-destructive">{fieldErrors.roleGrants}</p> : null}
                  {fieldErrors.memberGrants ? <p role="alert" className="mt-2 text-sm text-destructive">{fieldErrors.memberGrants}</p> : null}
                  {fieldErrors.autoRoleGrants ? <p role="alert" className="mt-2 text-sm text-destructive">{fieldErrors.autoRoleGrants}</p> : null}
                  {fieldErrors.autoMemberGrants ? <p role="alert" className="mt-2 text-sm text-destructive">{fieldErrors.autoMemberGrants}</p> : null}
                  {fieldErrors.unrestrictedRoleGrants ? <p role="alert" className="mt-2 text-sm text-destructive">{fieldErrors.unrestrictedRoleGrants}</p> : null}
                  {fieldErrors.unrestrictedMemberGrants ? <p role="alert" className="mt-2 text-sm text-destructive">{fieldErrors.unrestrictedMemberGrants}</p> : null}
                </section>
              </TabsContent>

              <TabsContent value="budget" keepMounted className="pt-4">
                <section className={panelVariants({ className: 'min-w-0' })} aria-labelledby="ai-spending-heading">
                  <h2 id="ai-spending-heading" className={headingSectionClass}>{labels.tabBudget}</h2>
                  <p className="mt-2 max-w-3xl text-sm text-muted-foreground">{labels.budgetHint}</p>
                  <div className="mt-3 grid gap-4 md:grid-cols-2">
                    <form.AppField name="workspaceBudget">
                      {(field) => (
                        <field.TextField id="ai-workspace-budget" name="workspace_budget" label={labels.workspaceBudget} type="text" inputMode="decimal" autoComplete="off" error={fieldError('workspaceMonthlyBudgetCents')} className={FIELD_CLASS} />
                      )}
                    </form.AppField>
                    <form.AppField name="userBudget">
                      {(field) => (
                        <field.TextField id="ai-user-budget" name="user_budget" label={labels.userBudget} type="text" inputMode="decimal" autoComplete="off" error={fieldError('userMonthlyBudgetCents')} className={FIELD_CLASS} />
                      )}
                    </form.AppField>
                  </div>
                  <Collapsible className="mt-4" trigger={labels.advancedRequestLimits} triggerClassName="min-h-11 w-auto justify-start px-0 py-0 font-medium hover:bg-transparent" panelClassName="mt-3">
                    <p id="ai-limits-help" className="max-w-3xl text-sm text-muted-foreground">{labels.limitsHelp}</p>
                    <div className="mt-3 grid gap-4 md:grid-cols-3">
                      <form.AppField name="userRate">
                        {(field) => (
                          <field.TextField id="ai-user-rate" name="user_rate" label={labels.userRateLimit} type="text" inputMode="numeric" autoComplete="off" error={fieldError('userRequestsPerMinute')} className={FIELD_CLASS} />
                        )}
                      </form.AppField>
                      <form.AppField name="workspaceRate">
                        {(field) => (
                          <field.TextField id="ai-workspace-rate" name="workspace_rate" label={labels.workspaceRateLimit} type="text" inputMode="numeric" autoComplete="off" error={fieldError('workspaceRequestsPerMinute')} className={FIELD_CLASS} />
                        )}
                      </form.AppField>
                      <form.AppField name="maxOutput">
                        {(field) => (
                          <field.TextField id="ai-max-output" name="max_output" label={labels.maxOutputTokens} type="text" inputMode="numeric" autoComplete="off" error={fieldError('maxOutputTokens')} className={FIELD_CLASS} />
                        )}
                      </form.AppField>
                    </div>
                  </Collapsible>

                  {saved.usage ? (
                    <section className="mt-6" aria-labelledby="ai-usage-heading">
                      <h3 id="ai-usage-heading" className="font-semibold">{labels.usageSection}</h3>
                      <p className="mt-1 max-w-3xl text-sm text-muted-foreground">{labels.usageCardActual}, {labels.heldUnknownLabel}, {labels.usageCardRemaining}, {labels.usageCardReset} — {saved.usage.blocked ? labels.usageBlocked : labels.usageAllowed}.</p>
                      <dl className="mt-3 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                        <div className="min-w-0 rounded-md border border-border bg-surface p-3">
                          <dt className="text-sm text-muted-foreground">{labels.usageCardActual}</dt>
                          <dd className="mt-1 break-words font-medium">{formatCentsUSD(saved.usage.actualCents)}</dd>
                        </div>
                        <div className="min-w-0 rounded-md border border-border bg-surface p-3">
                          <dt className="text-sm text-muted-foreground">{labels.heldUnknownLabel}</dt>
                          <dd className="mt-1 break-words font-medium">{formatCentsUSD(saved.usage.reservedCents + saved.usage.unknownCents)}</dd>
                          <dd className="mt-1 text-xs text-muted-foreground">{labels.reservedLabel}: {formatCentsUSD(saved.usage.reservedCents)} · {labels.unknownLabel}: {formatCentsUSD(saved.usage.unknownCents)}</dd>
                        </div>
                        <div className="min-w-0 rounded-md border border-border bg-surface p-3">
                          <dt className="text-sm text-muted-foreground">{labels.usageCardRemaining}</dt>
                          <dd className="mt-1 break-words font-medium">{formatCentsUSD(saved.usage.remainingCents)}</dd>
                          <dd className="mt-1 text-xs text-muted-foreground">{labels.usageBlocked}: {saved.usage.blocked ? labels.usageBlocked : labels.usageAllowed}</dd>
                        </div>
                        <div className="min-w-0 rounded-md border border-border bg-surface p-3">
                          <dt className="text-sm text-muted-foreground">{labels.usageCardReset}</dt>
                          <dd className="mt-1 break-words font-medium">{formatUTCReset(saved.usage.resetsAt)}</dd>
                        </div>
                      </dl>
                      <p role="status" aria-live="polite" className="mt-3 max-w-3xl text-sm">
                        <strong>{saved.usage.blocked ? labels.usageBlocked : labels.usageAllowed}</strong>
                        {saved.usage.blocked ? ` — ${usageBlockText(saved.usage)}` : null}
                      </p>
                      <Collapsible className="mt-3" trigger={labels.usageDetails} triggerClassName="min-h-11 w-auto justify-start px-0 py-0 font-medium hover:bg-transparent" panelClassName="mt-3">
                        <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                          <div><dt className="text-sm text-muted-foreground">{labels.capLabel}</dt><dd className="font-medium">{formatCentsUSD(saved.usage.capCents)}</dd></div>
                          <div><dt className="text-sm text-muted-foreground">{labels.estimatedLabel}</dt><dd className="font-medium">{formatCentsUSD(saved.usage.estimatedCents)}</dd></div>
                          <div><dt className="text-sm text-muted-foreground">{labels.reservedLabel}</dt><dd className="font-medium">{formatCentsUSD(saved.usage.reservedCents)}</dd></div>
                          <div><dt className="text-sm text-muted-foreground">{labels.unknownLabel}</dt><dd className="font-medium">{formatCentsUSD(saved.usage.unknownCents)}</dd></div>
                          <div><dt className="text-sm text-muted-foreground">{labels.overageLabel}</dt><dd className="font-medium">{formatCentsUSD(saved.usage.overageCents)}</dd></div>
                          <div><dt className="text-sm text-muted-foreground">{labels.committedLabel}</dt><dd className="font-medium">{formatCentsUSD(saved.usage.committedCents)}</dd></div>
                          <div><dt className="text-sm text-muted-foreground">{labels.periodStartLabel}</dt><dd className="font-medium">{formatUTCReset(saved.usage.periodStart)}</dd></div>
                        </dl>
                        <h4 className="mt-4 font-semibold">{labels.pendingChargesTitle}</h4>
                        <p className="mt-1 max-w-2xl text-sm text-muted-foreground">{labels.pendingChargesHelp}</p>
                        {(saved.pendingCharges ?? []).length === 0 ? <p className="mt-2 text-sm text-muted-foreground">{labels.pendingEmpty}</p> : (
                          <ul className="mt-2 flex list-none flex-col gap-2 p-0 text-sm">
                            {(saved.pendingCharges ?? []).map((charge) => {
                              const member = (saved.memberUsage ?? []).find((item) => item.userId === charge.userId)
                              return (
                                <li key={charge.id} className="rounded-md border border-border bg-surface p-3">
                                  <p className="break-words font-medium">{charge.model} — {formatCentsUSD(charge.heldCents)}</p>
                                  <p className="mt-1 break-words text-xs text-muted-foreground">
                                    {labels.memberLabel}: {member ? (member.displayName || member.email) : `#${charge.userId}`} · {charge.status === 'unknown' ? labels.pendingUnknown : labels.pendingHeld}
                                    {charge.reason ? ` · ${charge.reason}` : ''} · {labels.periodStartLabel}: {formatUTCReset(charge.periodStart)}
                                  </p>
                                </li>
                              )
                            })}
                          </ul>
                        )}
                      </Collapsible>
                      <h3 className="mt-6 font-semibold">{labels.memberUsageTitle}</h3>
                      <p className="mt-1 max-w-2xl text-sm text-muted-foreground">{labels.memberUsageHelp}</p>
                      <div className="mt-2">
                        <label htmlFor="ai-usage-search" className="block text-sm font-medium">{labels.searchMemberUsage}</label>
                        <Input id="ai-usage-search" type="search" value={usageSearch} onChange={(event) => setUsageSearch(event.target.value)} placeholder={labels.searchMemberUsage} className="mt-1 max-w-sm" />
                      </div>
                      {(saved.memberUsage ?? []).filter((member) => {
                        const query = usageSearch.trim().toLowerCase()
                        return !query || `${member.displayName} ${member.email}`.toLowerCase().includes(query)
                      }).length === 0 ? <p className="mt-2 text-sm text-muted-foreground">{labels.noUsageMatches}</p> : (
                        <>
                          {usageColumns ? <div className="mt-3 flex flex-wrap items-center gap-2">
                            <ServerColumnSelector
                              workspaceId={routeWorkspaceId}
                              listKey="ai.member_usage"
                              csrf={csrf}
                              columns={usageColumns}
                              options={memberUsageColumnOptions}
                              fixedKeys={['member']}
                              locale={locale}
                              ariaLabel={`${locale === 'es' ? 'Columnas' : 'Columns'}: ${labels.memberUsageTitle}`}
                              panelId="ai-member-usage-columns"
                              onColumnsChange={setUsageColumns}
                            />
                          </div> : null}
                          <div className="mt-2 max-w-full overflow-x-auto">
                            <table className={RESPONSIVE_TABLE} aria-label={labels.memberUsageTitle}>
                              <thead className={RESPONSIVE_THEAD}>
                                <tr>
                                  {visibleMemberUsageColumns.map((column) => (
                                    <th key={column.key} scope="col" className={RESPONSIVE_HEAD_CELL}>{column.label}</th>
                                  ))}
                                </tr>
                              </thead>
                              <tbody className={RESPONSIVE_TBODY}>
                                {(saved.memberUsage ?? []).filter((member) => {
                                  const query = usageSearch.trim().toLowerCase()
                                  return !query || `${member.displayName} ${member.email}`.toLowerCase().includes(query)
                                }).map((member) => {
                                  const cells = {
                                    member: (
                                      <th key="member" scope="row" className={RESPONSIVE_ROW_HEADER}>
                                        <span className={MOBILE_LABEL}>{labels.memberLabel}</span>
                                        <span className="break-words font-medium">{member.displayName || member.email}</span>
                                        <span className="mt-1 block break-all text-xs text-muted-foreground">{member.email}</span>
                                      </th>
                                    ),
                                    actual: (
                                      <td key="actual" className={RESPONSIVE_CELL}><span className={MOBILE_LABEL}>{labels.actualLabel}</span>{formatCentsUSD(member.usage.actualCents)}</td>
                                    ),
                                    remaining: (
                                      <td key="remaining" className={RESPONSIVE_CELL}><span className={MOBILE_LABEL}>{labels.remainingLabel}</span>{formatCentsUSD(member.usage.remainingCents)}</td>
                                    ),
                                    cap: (
                                      <td key="cap" className={RESPONSIVE_CELL}><span className={MOBILE_LABEL}>{labels.capLabel}</span>{formatCentsUSD(member.usage.capCents)}</td>
                                    ),
                                    reset: (
                                      <td key="reset" className={RESPONSIVE_CELL}><span className={MOBILE_LABEL}>{labels.resetLabel}</span>{formatUTCReset(member.usage.resetsAt)}</td>
                                    ),
                                  }
                                  return (
                                    <tr key={member.userId} className={RESPONSIVE_ROW}>
                                      {visibleMemberUsageColumns.map((column) => cells[column.key as keyof typeof cells])}
                                    </tr>
                                  )
                                })}
                              </tbody>
                            </table>
                          </div>
                        </>
                      )}
                    </section>
                  ) : null}
                </section>
              </TabsContent>
            </fieldset>
            {activeConfigTab && activeTab !== 'overview' && dirty ? (
              <div className="sticky bottom-2 z-10 mt-4 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border bg-surface-raised p-3 shadow-pop">
                <Badge variant="warning">{labels.unsavedBadge}</Badge>
                <div className="flex flex-wrap gap-2">
                  <Button type="button" variant="outline" className="min-h-11" disabled={saving} onClick={resetStagedChanges}>{labels.discardChanges}</Button>
                  <form.SubmitButton className="min-h-11" pendingChildren={labels.saving} disabled={saving}>{labels.saveChanges}</form.SubmitButton>
                </div>
              </div>
            ) : null}
          </form.AppForm>
        </form>

        <TabsContent value="providers" className="pt-4">
          {fieldErrors.provider || fieldErrors.apiKey ? (
            <Alert id="ai-provider-errors" role="alert" tabIndex={-1} variant="destructive">
              {[fieldErrors.provider, fieldErrors.apiKey].filter(Boolean).join(' ')}
            </Alert>
          ) : null}
          <AIProvidersPanel workspaceId={routeWorkspaceId} csrf={csrf} onChanged={() => setRefreshRequested(true)} initialPrivacyColumns={initialColumns['ai.provider_privacy'] ?? null} />
        </TabsContent>
        <TabsContent value="models" className="pt-4">
          {fieldErrors.models || fieldErrors.model ? (
            <Alert id="ai-model-errors" role="alert" tabIndex={-1} variant="destructive">
              {[fieldErrors.models, fieldErrors.model].filter(Boolean).join(' ')}
            </Alert>
          ) : null}
          <AIModelsPanel workspaceId={routeWorkspaceId} csrf={csrf} onChanged={() => setRefreshRequested(true)} initialWorkspaceModelColumns={initialColumns['ai.provider_models'] ?? null} initialCatalogColumns={initialColumns['ai.provider_catalog'] ?? null} />
        </TabsContent>

        <TabsContent value="skills" keepMounted className="pt-4">
          {initialSkills ? (
            <WorkspaceAISkillsEditor onStatusChange={setSkillsStatus} routeWorkspaceId={routeWorkspaceId} initialSkills={initialSkills} initialColumns={initialColumns['ai.skills'] ?? null} csrf={csrf} />
          ) : (
            <Alert role="status" className="min-w-0"><span>{labels.skillsUnavailable}</span></Alert>
          )}
        </TabsContent>
        <TabsContent value="exceptions" keepMounted className="pt-4">
          {initialExceptions ? (
            <WorkspaceAIExceptionsEditor onStatusChange={setExceptionsStatus} routeWorkspaceId={routeWorkspaceId} initialExceptions={initialExceptions} initialActionColumns={initialColumns['ai.eligible_actions'] ?? null} initialGrantColumns={initialColumns['ai.grants'] ?? null} csrf={csrf} />
          ) : (
            <Alert role="status" className="min-w-0"><span>{labels.exceptionsUnavailable}</span></Alert>
          )}
        </TabsContent>
      </Tabs>

      <Dialog surface="panel" open={modelDialogOpen} onClose={() => { setModelDialogOpen(false); setEditingModel(null) }} title={editingModel ? labels.editModelTitle : labels.addModelTitle} closeLabel={labels.closeDialog} size="md">
        <div className="flex flex-col gap-3">
          <div>
            <label htmlFor="ai-model-id" className="block text-sm font-medium">{labels.modelColumn}</label>
            <Input id="ai-model-id" value={modelDraft.model} readOnly={editingModel !== null} maxLength={100} autoComplete="off" onChange={(event) => setModelDraft((current) => ({ ...current, model: event.target.value }))} className="mt-1 min-h-11 w-full" />
          </div>
          <div className="grid gap-3 sm:grid-cols-3">
            <div>
              <label htmlFor="ai-model-input-limit" className="block text-sm font-medium">{labels.modelInputLimit}</label>
              <Input id="ai-model-input-limit" type="text" inputMode="numeric" autoComplete="off" value={modelDraft.maxInputTokens} onChange={(event) => setModelDraft((current) => ({ ...current, maxInputTokens: event.target.value }))} className="mt-1 min-h-11 w-full" />
            </div>
            <div>
              <label htmlFor="ai-model-input-price" className="block text-sm font-medium">{labels.modelInputPrice}</label>
              <Input id="ai-model-input-price" type="text" inputMode="decimal" autoComplete="off" value={modelDraft.inputPrice} onChange={(event) => setModelDraft((current) => ({ ...current, inputPrice: event.target.value }))} className="mt-1 min-h-11 w-full" />
            </div>
            <div>
              <label htmlFor="ai-model-output-price" className="block text-sm font-medium">{labels.modelOutputPrice}</label>
              <Input id="ai-model-output-price" type="text" inputMode="decimal" autoComplete="off" value={modelDraft.outputPrice} onChange={(event) => setModelDraft((current) => ({ ...current, outputPrice: event.target.value }))} className="mt-1 min-h-11 w-full" />
            </div>
          </div>
          <p className="text-sm text-muted-foreground">{labels.modelPricingHelp}</p>
          <fieldset>
            <legend className="text-sm font-medium">{labels.reasoningLevels}</legend>
            <p className="mt-1 text-sm text-muted-foreground">{labels.modelReasoningHelp}</p>
            <div className="mt-2 flex flex-wrap gap-4">
              {AI_REASONING_LEVELS.map((level) => (
                <label key={level} htmlFor={`ai-model-level-${level}`} className="flex min-h-11 items-center gap-2">
                  <Checkbox
                    id={`ai-model-level-${level}`}
                    checked={modelDraft.reasoningLevels.includes(level)}
                    onCheckedChange={(checked) => setModelDraft((current) => ({
                      ...current,
                      reasoningLevels: checked === true ? AI_REASONING_LEVELS.filter((item) => item === level || current.reasoningLevels.includes(item)) : current.reasoningLevels.filter((item) => item !== level),
                    }))}
                  />
                  <span>{reasoningLabel(level)}</span>
                </label>
              ))}
            </div>
          </fieldset>
          {modelDialogError ? <p role="alert" className="text-sm text-destructive">{modelDialogError}</p> : null}
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="button" variant="outline" className="min-h-11" onClick={() => { setModelDialogOpen(false); setEditingModel(null) }}>{labels.cancel}</Button>
            <Button type="button" className="min-h-11" onClick={saveModelDialog}>{editingModel ? labels.saveModel : labels.addModelAction}</Button>
          </div>
        </div>
      </Dialog>

      <Dialog open={removeModelTarget !== null} onClose={() => setRemoveModelTarget(null)} title={labels.removeModelTitle} closeLabel={labels.closeDialog} size="sm">
        <p className="break-words">{labels.removeModelExplain}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="outline" className="min-h-11" onClick={() => setRemoveModelTarget(null)}>{labels.cancel}</Button>
          <Button type="button" variant="destructive" className="min-h-11" onClick={confirmRemoveModel}>{labels.removeModelConfirm}</Button>
        </div>
      </Dialog>

      <Dialog open={confirmRevokeOpen} onClose={() => { setConfirmRevokeOpen(false); setPendingDraft(null); setPendingEnableAfter(false) }} title={labels.revokeTitle} closeLabel={labels.closeDialog} size="md">
        <p className="break-words">{labels.revokeDialogLead}</p>
        {revokedList.length > 0 ? (
          <>
            <h3 className="mt-3 font-semibold">{labels.revokedMembersLabel}</h3>
            <ul className="mt-1 list-disc pl-5">
              {revokedList.map((member) => (
                <li key={member.userId} className="break-all">{member.displayName || member.email} ({member.email}) — {labels.currentAccess}: {labels.accessGranted}, {labels.afterSaving}: {labels.accessRevoked}</li>
              ))}
            </ul>
          </>
        ) : null}
        <div className="mt-4 flex flex-wrap justify-end gap-2">
          <Button type="button" variant="outline" className="min-h-11" onClick={() => { setConfirmRevokeOpen(false); setPendingDraft(null); setPendingEnableAfter(false) }}>{labels.revokeCancel}</Button>
          <Button type="button" variant="destructive" className="min-h-11" disabled={saving || !pendingDraft} onClick={() => { if (pendingDraft) void continueSave(pendingDraft, { ...pendingFlags, revoke: true }, pendingEnableAfter) }}>
            {busy === 'save' ? labels.saving : labels.revokeConfirm}
          </Button>
        </div>
      </Dialog>

      <Dialog open={confirmAutoOpen} onClose={() => { setConfirmAutoOpen(false); setPendingDraft(null); setPendingEnableAfter(false) }} title={labels.autoReviewTitle} closeLabel={labels.closeDialog} size="md">
        <p className="break-words">{labels.autoDialogLead}</p>
        {autoChanges.length > 0 ? (
          <>
            <h3 className="mt-3 font-semibold">{labels.autoChangedLabel}</h3>
            <ul className="mt-1 list-disc pl-5">
              {autoChanges.map((change) => (
                <li key={change.member.userId} className="break-all">{change.member.displayName || change.member.email} ({change.member.email}) — {change.direction === 'granted' ? labels.autoReviewGained : labels.autoReviewLost} ({autoSourceLabel(change.afterSource)})</li>
              ))}
            </ul>
          </>
        ) : null}
        <div className="mt-4 flex flex-wrap justify-end gap-2">
          <Button type="button" variant="outline" className="min-h-11" onClick={() => { setConfirmAutoOpen(false); setPendingDraft(null); setPendingEnableAfter(false) }}>{labels.autoReviewCancel}</Button>
          <Button type="button" className="min-h-11" disabled={saving || !pendingDraft} onClick={() => { if (pendingDraft) void continueSave(pendingDraft, { ...pendingFlags, auto: true }, pendingEnableAfter) }}>
            {busy === 'save' ? labels.saving : labels.autoReviewConfirm}
          </Button>
        </div>
      </Dialog>

      <Dialog open={confirmUnrestrictedOpen} onClose={() => { setConfirmUnrestrictedOpen(false); setPendingDraft(null); setPendingEnableAfter(false) }} title={labels.unrestrictedReviewTitle} closeLabel={labels.closeDialog} size="md">
        <p className="break-words">{labels.unrestrictedDialogLead}</p>
        {unrestrictedChanges.length > 0 ? (
          <>
            <h3 className="mt-3 font-semibold">{labels.unrestrictedChangedLabel}</h3>
            <ul className="mt-1 list-disc pl-5">
              {unrestrictedChanges.map((change) => (
                <li key={change.member.userId} className="break-all">{change.member.displayName || change.member.email} ({change.member.email}) — {change.direction === 'granted' ? labels.unrestrictedReviewGained : labels.unrestrictedReviewLost} ({unrestrictedSourceLabel(change.afterSource)})</li>
              ))}
            </ul>
          </>
        ) : null}
        <div className="mt-4 flex flex-wrap justify-end gap-2">
          <Button type="button" variant="outline" className="min-h-11" onClick={() => { setConfirmUnrestrictedOpen(false); setPendingDraft(null); setPendingEnableAfter(false) }}>{labels.unrestrictedReviewCancel}</Button>
          <Button type="button" className="min-h-11" disabled={saving || !pendingDraft} onClick={() => { if (pendingDraft) void continueSave(pendingDraft, { ...pendingFlags, unrestricted: true }, pendingEnableAfter) }}>
            {busy === 'save' ? labels.saving : labels.unrestrictedReviewConfirm}
          </Button>
        </div>
      </Dialog>

      <Dialog open={confirmDisableOpen} onClose={() => setConfirmDisableOpen(false)} title={labels.disableTitle} closeLabel={labels.closeDialog} size="md">
        <p className="break-words">{labels.disableExplain}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="outline" className="min-h-11" onClick={() => setConfirmDisableOpen(false)}>{labels.disableCancel}</Button>
          <Button type="button" variant="destructive" className="min-h-11" disabled={saving} onClick={() => void onDisable()}>
            {busy === 'disable' ? labels.disabling : labels.disableConfirm}
          </Button>
        </div>
      </Dialog>

      <Dialog open={blocker.status === 'blocked'} onClose={() => { if (blocker.status === 'blocked') blocker.reset() }} title={labels.leaveTitle} closeLabel={labels.closeDialog} size="sm">
        <p className="break-words">{draftStatus === 'saving' ? labels.saving : labels.leaveBody}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="outline" className="min-h-11" onClick={() => { if (blocker.status === 'blocked') blocker.reset() }}>{labels.leaveStay}</Button>
          <Button type="button" variant="destructive" className="min-h-11" disabled={draftStatus === 'saving'} onClick={() => { if (blocker.status === 'blocked') blocker.proceed() }}>{labels.leaveConfirm}</Button>
        </div>
      </Dialog>
    </div>
  )
}


function WorkspaceAISkillsEditor({ onStatusChange, routeWorkspaceId, initialSkills, initialColumns = null, csrf }: { onStatusChange?: (status: AIDraftStatus) => void; routeWorkspaceId: number; initialSkills: WorkspaceAISkills; initialColumns?: ListColumnsState | null; csrf: string }) {
  const labels = useLabels(ALL_LABELS)
  const locale = useLocale()
  const queryClient = useQueryClient()
  const { error, notice, setError, setNotice, clear, errorRef, noticeRef } = useErrorNotice()
  const [saved, setSaved] = useState(initialSkills)
  const [selections, setSelections] = useState<Record<string, boolean>>({})
  const [busy, setBusy] = useState(false)
  const [columns, setColumns] = useState<ListColumnsState | null>(initialColumns)
  useEffect(() => { setColumns(initialColumns) }, [routeWorkspaceId, initialColumns])
  const skillColumnOptions = [
    { key: 'skill', label: labels.skillColumn },
    { key: 'purpose', label: labels.skillPurposeColumn },
    { key: 'status', label: labels.skillStatusColumn },
  ]
  const visibleSkillColumns = visibleColumnPrefs(skillColumnOptions, columns, columns?.fixed ?? ['skill'])
  const loginReturnTo = `/workspaces/${routeWorkspaceId}/settings/ai`
  const dirty = saved.skills.some((skill) => (selections[skill.id] ?? skill.enabled) !== skill.enabled)
  useEffect(() => {
    onStatusChange?.(busy ? 'saving' : dirty ? 'dirty' : 'clean')
  }, [busy, dirty, onStatusChange])

  function applySaved(next: WorkspaceAISkills) {
    setSaved(next)
    setSelections({})
    void queryClient.invalidateQueries({ queryKey: ['workspace-ai-skills', { workspaceId: routeWorkspaceId }] })
  }

  function problemText(code: string | undefined) {
    switch (code) {
      case 'ai-skills-stale': return labels.skillsStale
      case 'ai-settings-denied': return labels.skillsDenied
      case 'ai-settings-invalid': return labels.invalid
      default: return labels.skillsUnableSave
    }
  }

  async function onSaveSkills() {
    if (busy || !csrf) return
    clear()
    setBusy(true)
    try {
      const outcome = await updateWorkspaceAISkills({
        data: {
          workspaceId: routeWorkspaceId,
          csrf,
          revision: saved.revision,
          skills: saved.skills.map((skill) => ({ id: skill.id, enabled: selections[skill.id] ?? skill.enabled })),
        },
      })
      if (outcome.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(loginReturnTo)}`
        return
      }
      if (outcome.problem || !outcome.skills) {
        setError(problemText(outcome.problem?.code))
        if (outcome.problem?.code === 'ai-skills-stale') {
          try {
            const fresh = await queryClient.fetchQuery(workspaceAISkillsOptions({ workspaceId: routeWorkspaceId }))
            if (fresh.status === 'ok') {
              const edits = saved.skills.filter((skill) => (selections[skill.id] ?? skill.enabled) !== skill.enabled)
              setSelections(Object.fromEntries(edits.map((skill) => [skill.id, selections[skill.id]])))
              setSaved(fresh.skills)
            }
          } catch {
            // Keep the owner's unsaved selections when the refresh also fails.
          }
        }
        return
      }
      applySaved(outcome.skills)
      setNotice(labels.skillsSaved)
    } catch {
      setError(labels.skillsUnableSave)
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className={panelVariants({ className: 'min-w-0' })} aria-labelledby="ai-skills-heading">
      <h2 id="ai-skills-heading" className={headingSectionClass}>{labels.skillsSection}</h2>
      <p className="mt-2 max-w-3xl text-sm text-muted-foreground">{labels.skillsIntro}</p>
      {error ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="mt-3 outline-none">
          <span>{error}</span>
        </Alert>
      ) : null}
      {notice && !error ? (
        <Alert variant="success" ref={noticeRef} tabIndex={-1} role="status" className="mt-3 outline-none">
          <span>{notice}</span>
        </Alert>
      ) : null}
      {columns ? <div className="mt-4 flex flex-wrap items-center gap-2">
        <ServerColumnSelector
          workspaceId={routeWorkspaceId}
          listKey="ai.skills"
          csrf={csrf}
          columns={columns}
          options={skillColumnOptions}
          fixedKeys={['skill']}
          locale={locale}
          ariaLabel={`${locale === 'es' ? 'Columnas' : 'Columns'}: ${labels.skillsSection}`}
          panelId="ai-skills-columns"
          onColumnsChange={setColumns}
        />
      </div> : null}
      <div className="mt-2 max-w-full overflow-x-auto">
        <table className={RESPONSIVE_TABLE} aria-label={labels.skillsSection}>
          <thead className={RESPONSIVE_THEAD}>
            <tr>
              {visibleSkillColumns.map((column) => (
                <th key={column.key} scope="col" className={RESPONSIVE_HEAD_CELL}>{column.label}</th>
              ))}
            </tr>
          </thead>
          <tbody className={RESPONSIVE_TBODY}>
            {saved.skills.map((skill) => {
              const checked = selections[skill.id] ?? skill.enabled
              const cells = {
                skill: (
                  <th key="skill" scope="row" className={RESPONSIVE_ROW_HEADER}>
                    <span className={MOBILE_LABEL}>{labels.skillColumn}</span>
                    <span className="break-words font-medium">{skill.name}</span>
                  </th>
                ),
                purpose: (
                  <td key="purpose" className={RESPONSIVE_CELL}>
                    <span className={MOBILE_LABEL}>{labels.skillPurposeColumn}</span>
                    <span className="break-words text-sm text-muted-foreground">{skill.purpose}</span>
                  </td>
                ),
                status: (
                  <td key="status" className={RESPONSIVE_CELL}>
                    <span className={MOBILE_LABEL}>{labels.skillStatusColumn}</span>
                    <label htmlFor={`ai-skill-${skill.id}`} className="flex min-h-11 items-center gap-2">
                      <Checkbox
                        id={`ai-skill-${skill.id}`}
                        name={`skill-${skill.id}`}
                        checked={checked}
                        disabled={busy}
                        onChange={(event) => setSelections((current) => ({ ...current, [skill.id]: event.target.checked }))}
                      />
                      <span className="text-xs text-muted-foreground">{checked ? labels.skillEnabled : labels.skillDisabled}</span>
                    </label>
                  </td>
                ),
              }
              return (
                <tr key={skill.id} className={RESPONSIVE_ROW}>
                  {visibleSkillColumns.map((column) => cells[column.key as keyof typeof cells])}
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
      <p className="mt-3 max-w-3xl text-sm text-muted-foreground">{labels.skillsFutureNote}</p>
      <div className="mt-4">
        <Button type="button" className="min-h-11 w-full sm:w-auto" disabled={!dirty || busy || !csrf} onClick={() => void onSaveSkills()}>
          {busy ? labels.savingSkills : labels.saveSkills}
        </Button>
      </div>
    </section>
  )
}

export function WorkspaceAIExceptionsEditor({ onStatusChange, routeWorkspaceId, initialExceptions, initialActionColumns = null, initialGrantColumns = null, csrf }: { onStatusChange?: (status: AIDraftStatus) => void; routeWorkspaceId: number; initialExceptions: WorkspaceAIExceptions; initialActionColumns?: ListColumnsState | null; initialGrantColumns?: ListColumnsState | null; csrf: string }) {
  const labels = useLabels(ALL_LABELS)
  const locale = useLocale()
  const [actionColumns, setActionColumns] = useState<ListColumnsState | null>(initialActionColumns)
  const [grantColumns, setGrantColumns] = useState<ListColumnsState | null>(initialGrantColumns)
  useEffect(() => {
    setActionColumns(initialActionColumns)
    setGrantColumns(initialGrantColumns)
  }, [routeWorkspaceId, initialActionColumns, initialGrantColumns])
  const actionColumnOptions = [
    { key: 'action', label: labels.actionColumn },
    { key: 'risk', label: labels.riskColumn },
    { key: 'enabled', label: labels.enabledColumn },
  ]
  const visibleActionColumns = visibleColumnPrefs(actionColumnOptions, actionColumns, actionColumns?.fixed ?? ['action'])
  const grantColumnOptions = [
    { key: 'member', label: labels.exceptionsMember },
    { key: 'action', label: labels.exceptionsAction },
    { key: 'status', label: labels.statusColumn },
  ]
  const visibleGrantColumns = visibleColumnPrefs(grantColumnOptions, grantColumns, grantColumns?.fixed ?? ['member'])
  const [saved, setSaved] = useState(initialExceptions)
  const [enabled, setEnabled] = useState<Set<string>>(() => new Set(initialExceptions.actions.filter((action) => action.enabled).map((action) => action.action)))
  const [grants, setGrants] = useState<Array<{ userId: number; action: string }>>(() => initialExceptions.grants.filter((grant) => grant.active).map((grant) => ({ userId: grant.userId, action: grant.action })))
  const [selectedMember, setSelectedMember] = useState('')
  const [selectedAction, setSelectedAction] = useState('')
  const [busy, setBusy] = useState(false)
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [grantOpen, setGrantOpen] = useState(false)
  const [grantError, setGrantError] = useState<string | null>(null)
  const [revokeTarget, setRevokeTarget] = useState<{ userId: number; action: string } | null>(null)
  const { error, notice, setError, setNotice, clear, errorRef, noticeRef } = useErrorNotice()
  useEffect(() => {
    if (!error) return
    // The review dialog restores focus to its trigger as it closes; move focus
    // back to the reported error after that close settles.
    const frame = requestAnimationFrame(() => errorRef.current?.focus())
    return () => cancelAnimationFrame(frame)
  }, [error, errorRef])

  const actionTitle = (action: string) => saved.actions.find((item) => item.action === action)?.title ?? action
  const memberName = (userId: number) => {
    const member = saved.members.find((item) => item.userId === userId)
    return member ? (member.displayName || member.email) : `#${userId}`
  }
  const initialEnabled = new Set(saved.actions.filter((action) => action.enabled).map((action) => action.action))
  const initialGrants = new Map(saved.grants.filter((grant) => grant.active).map((grant) => [`${grant.userId}|${grant.action}`, grant]))
  const desiredGrants = new Map(grants.map((grant) => [`${grant.userId}|${grant.action}`, grant]))
  const enabledAdded = [...enabled].filter((action) => !initialEnabled.has(action))
  const enabledRemoved = [...initialEnabled].filter((action) => !enabled.has(action))
  const grantsAdded = [...desiredGrants.values()].filter((grant) => !initialGrants.has(`${grant.userId}|${grant.action}`))
  const grantsRemoved = [...initialGrants.values()].filter((grant) => !desiredGrants.has(`${grant.userId}|${grant.action}`))
  const dirty = enabledAdded.length > 0 || enabledRemoved.length > 0 || grantsAdded.length > 0 || grantsRemoved.length > 0
  useEffect(() => {
    onStatusChange?.(busy ? 'saving' : dirty ? 'dirty' : 'clean')
  }, [busy, dirty, onStatusChange])
  const approvedActions = saved.actions.filter((action) => action.activation === 'approved' && !action.stale)
  const pendingActions = saved.actions.filter((action) => action.activation !== 'approved' || action.stale)
  const availableGrantActions = approvedActions.filter((action) => enabled.has(action.action))
  const selectedMemberId = Number(selectedMember)
  const grantRows: Array<{ userId: number; action: string; active: boolean; stale: boolean; pendingAdd?: boolean }> = [
    ...saved.grants,
    ...grants.filter((grant) => !saved.grants.some((savedGrant) => savedGrant.userId === grant.userId && savedGrant.action === grant.action)).map((grant) => ({ ...grant, active: true, stale: false, pendingAdd: true })),
  ]

  function applySaved(next: WorkspaceAIExceptions) {
    setSaved(next)
    setEnabled(new Set(next.actions.filter((action) => action.enabled).map((action) => action.action)))
    setGrants(next.grants.filter((grant) => grant.active).map((grant) => ({ userId: grant.userId, action: grant.action })))
  }

  function problemText(code: string | undefined) {
    switch (code) {
      case 'ai-exceptions-confirmation-required': return labels.exceptionsRequiresConfirmation
      case 'ai-exceptions-stale': return labels.exceptionsStaleError
      case 'ai-exceptions-catalog-stale': return labels.exceptionsCatalogStaleError
      case 'ai-exceptions-not-approved': return labels.exceptionsNotApproved
      case 'ai-exceptions-not-enabled': return labels.exceptionsNotEnabled
      case 'ai-settings-invalid': return labels.exceptionsInvalid
      case 'ai-settings-denied': return labels.exceptionsDenied
      default: return labels.exceptionsUnable
    }
  }

  function toggleAction(actionName: string, checked: boolean) {
    clear()
    setEnabled((current) => {
      const next = new Set(current)
      if (checked) next.add(actionName)
      else next.delete(actionName)
      return next
    })
    if (!checked) setGrants((current) => current.filter((grant) => grant.action !== actionName))
  }

  function addGrant() {
    clear()
    setGrantError(null)
    if (!Number.isInteger(selectedMemberId) || selectedMemberId <= 0 || !selectedAction || !enabled.has(selectedAction)) {
      setGrantError(labels.exceptionsInvalid)
      return
    }
    if (desiredGrants.has(`${selectedMemberId}|${selectedAction}`)) {
      setGrantError(labels.exceptionsInvalid)
      return
    }
    setGrants((current) => [...current, { userId: selectedMemberId, action: selectedAction }])
    setSelectedAction('')
    setGrantOpen(false)
  }

  function revokeGrant(userId: number, actionName: string) {
    clear()
    setRevokeTarget(null)
    setGrants((current) => current.filter((grant) => !(grant.userId === userId && grant.action === actionName)))
  }

  async function onConfirmSave() {
    if (busy || !csrf) return
    clear()
    setBusy(true)
    try {
      const outcome = await updateWorkspaceAIExceptions({
        data: {
          workspaceId: routeWorkspaceId,
          csrf,
          revision: saved.revision,
          catalogVersion: saved.catalogVersion,
          enabledActions: [...enabled].sort(),
          grants: [...desiredGrants.values()].sort((a, b) => a.action.localeCompare(b.action) || a.userId - b.userId),
          confirmed: true,
        },
      })
      if (outcome.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(`/workspaces/${routeWorkspaceId}/settings/ai`)}`
        return
      }
      if (outcome.problem || !outcome.exceptions) {
        setConfirmOpen(false)
        setError(problemText(outcome.problem?.code))
        return
      }
      setConfirmOpen(false)
      applySaved(outcome.exceptions)
      setNotice(labels.exceptionsSaved)
    } catch {
      setConfirmOpen(false)
      setError(labels.exceptionsUnable)
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className={panelVariants({ className: 'min-w-0' })} aria-labelledby="ai-exceptions-heading">
      <h2 id="ai-exceptions-heading" className={headingSectionClass}>{labels.exceptionsSection}</h2>
      <p className="mt-1 text-xs text-muted-foreground">{labels.exceptionsCatalogVersion}: {saved.catalogVersion}</p>
      <Collapsible className="mt-2" trigger={labels.detailsLabel} triggerClassName="min-h-11 w-auto justify-start px-0 py-0 font-medium hover:bg-transparent" panelClassName="mt-2 max-w-3xl text-sm text-muted-foreground">
        <p>{labels.exceptionsIntro}</p>
      </Collapsible>
      {error ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="mt-3 outline-none">
          <span>{error}</span>
        </Alert>
      ) : null}
      {notice && !error ? (
        <Alert variant="success" ref={noticeRef} tabIndex={-1} role="status" className="mt-3 outline-none">
          <span>{notice}</span>
        </Alert>
      ) : null}

      <h3 className="mt-4 font-semibold">{labels.eligibleActionsTitle}</h3>
      {approvedActions.length === 0 ? (
        <p className="mt-2 text-sm text-muted-foreground">{labels.exceptionsNoActions}</p>
      ) : (
        <>
          {actionColumns ? <div className="mt-2 flex flex-wrap items-center gap-2">
            <ServerColumnSelector
              workspaceId={routeWorkspaceId}
              listKey="ai.eligible_actions"
              csrf={csrf}
              columns={actionColumns}
              options={actionColumnOptions}
              fixedKeys={['action']}
              locale={locale}
              ariaLabel={`${locale === 'es' ? 'Columnas' : 'Columns'}: ${labels.eligibleActionsTitle}`}
              panelId="ai-eligible-actions-columns"
              onColumnsChange={setActionColumns}
            />
          </div> : null}
          <div className="mt-2 max-w-full overflow-x-auto">
            <table className={RESPONSIVE_TABLE} aria-label={labels.eligibleActionsTitle}>
              <thead className={RESPONSIVE_THEAD}>
                <tr>
                  {visibleActionColumns.map((column) => (
                    <th key={column.key} scope="col" className={RESPONSIVE_HEAD_CELL}>{column.label}</th>
                  ))}
                </tr>
              </thead>
              <tbody className={RESPONSIVE_TBODY}>
                {approvedActions.map((action) => {
                  const checked = enabled.has(action.action)
                  const status = checked ? labels.exceptionsEnabled : labels.exceptionsDisabled
                  const cells = {
                    action: (
                      <th key="action" scope="row" className={RESPONSIVE_ROW_HEADER}>
                        <span className={MOBILE_LABEL}>{labels.actionColumn}</span>
                        <span className="break-words font-medium">{action.title}</span>
                        <span className="mt-1 block break-all text-xs text-muted-foreground">{action.action}</span>
                        <details className="mt-1 text-xs text-muted-foreground">
                          <summary className="min-h-11 cursor-pointer py-2">{labels.detailsLabel}</summary>
                          <p className="break-words">{action.description}</p>
                          <p className="mt-1 break-words">{labels.exceptionsRisk}: {action.riskCategory ? `${action.riskClass} (${action.riskCategory})` : action.riskClass} · {labels.exceptionsAudit}: {action.auditAction}</p>
                          <p className="mt-1 break-words">{labels.exceptionsRecovery}: {action.recovery}</p>
                        </details>
                      </th>
                    ),
                    risk: (
                      <td key="risk" className={RESPONSIVE_CELL}>
                        <span className={MOBILE_LABEL}>{labels.riskColumn}</span>
                        <span className="break-words text-xs">{action.riskCategory ? `${action.riskClass} (${action.riskCategory})` : action.riskClass}</span>
                      </td>
                    ),
                    enabled: (
                      <td key="enabled" className={RESPONSIVE_CELL}>
                        <span className={MOBILE_LABEL}>{labels.enabledColumn}</span>
                        <label htmlFor={`ai-exception-action-${action.action}`} className="flex min-h-11 items-center gap-2">
                          <Checkbox
                            id={`ai-exception-action-${action.action}`}
                            checked={checked}
                            disabled={busy}
                            onCheckedChange={(value) => toggleAction(action.action, value === true)}
                          />
                          <Badge variant={checked ? 'success' : 'secondary'}>{status}</Badge>
                        </label>
                      </td>
                    ),
                  }
                  return (
                    <tr key={action.action} className={RESPONSIVE_ROW}>
                      {visibleActionColumns.map((column) => cells[column.key as keyof typeof cells])}
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </>
      )}
      {pendingActions.length > 0 ? (
        <Collapsible className="mt-4" trigger={<span>{labels.pendingActionsGroup} ({pendingActions.length})</span>} panelClassName="mt-2">
          <ul className="flex list-none flex-col gap-2 p-0 text-sm">
            {pendingActions.map((action) => (
              <li key={action.action} className="rounded-md border border-border bg-surface p-3">
                <p className="break-words font-medium">{action.title}</p>
                <p className="mt-1 break-all text-xs text-muted-foreground">{action.action} · {action.stale ? labels.exceptionsStale : labels.exceptionsPending}</p>
              </li>
            ))}
          </ul>
        </Collapsible>
      ) : null}

      <div className="mt-6 flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <h3 className="font-semibold">{labels.exceptionsGrantsTitle}</h3>
          <p className="mt-1 max-w-3xl text-sm text-muted-foreground">{labels.exceptionsGrantsHelp}</p>
        </div>
        <Button type="button" variant="outline" className="min-h-11" disabled={busy || availableGrantActions.length === 0 || saved.members.length === 0} onClick={() => { setGrantError(null); setGrantOpen(true) }}>
          {labels.exceptionsAddGrant}
        </Button>
      </div>
      {grantRows.length === 0 ? (
        <p className="mt-2 text-sm text-muted-foreground">{labels.exceptionsNoGrants}</p>
      ) : (
        <>
          {grantColumns ? <div className="mt-3 flex flex-wrap items-center gap-2">
            <ServerColumnSelector
              workspaceId={routeWorkspaceId}
              listKey="ai.grants"
              csrf={csrf}
              columns={grantColumns}
              options={grantColumnOptions}
              fixedKeys={['member']}
              locale={locale}
              ariaLabel={`${locale === 'es' ? 'Columnas' : 'Columns'}: ${labels.exceptionsGrantsTitle}`}
              panelId="ai-grants-columns"
              onColumnsChange={setGrantColumns}
            />
          </div> : null}
          <div className="mt-2 max-w-full overflow-x-auto">
            <table className={RESPONSIVE_TABLE} aria-label={labels.exceptionsGrantsTitle}>
              <thead className={RESPONSIVE_THEAD}>
                <tr>
                  {visibleGrantColumns.map((column) => (
                    <th key={column.key} scope="col" className={RESPONSIVE_HEAD_CELL}>{column.label}</th>
                  ))}
                  <th scope="col" className={RESPONSIVE_HEAD_CELL}>{labels.actionsColumn}</th>
                </tr>
              </thead>
              <tbody className={RESPONSIVE_TBODY}>
                {grantRows.map((grant) => {
                  const active = grant.active && !grant.stale && enabled.has(grant.action)
                  const revoked = active && !desiredGrants.has(`${grant.userId}|${grant.action}`)
                  const cells = {
                    member: (
                      <th key="member" scope="row" className={RESPONSIVE_ROW_HEADER}>
                        <span className={MOBILE_LABEL}>{labels.exceptionsMember}</span>
                        <span className="break-words font-medium">{memberName(grant.userId)}</span>
                      </th>
                    ),
                    action: (
                      <td key="action" className={RESPONSIVE_CELL}>
                        <span className={MOBILE_LABEL}>{labels.exceptionsAction}</span>
                        <span className="break-words">{actionTitle(grant.action)}</span>
                        <span className="mt-1 block break-all text-xs text-muted-foreground">{grant.action}</span>
                      </td>
                    ),
                    status: (
                      <td key="status" className={RESPONSIVE_CELL}>
                        <span className={MOBILE_LABEL}>{labels.statusColumn}</span>
                        <Badge variant={active ? (revoked ? 'warning' : 'success') : 'secondary'}>{active ? (revoked ? labels.exceptionsReviewGrantsRemoved : labels.exceptionsGrantActive) : labels.exceptionsGrantStale}</Badge>
                      </td>
                    ),
                  }
                  return (
                    <tr key={`${grant.userId}|${grant.action}`} className={RESPONSIVE_ROW}>
                      {visibleGrantColumns.map((column) => cells[column.key as keyof typeof cells])}
                      <td className={RESPONSIVE_CELL}>
                        <span className={MOBILE_LABEL}>{labels.actionsColumn}</span>
                        {active ? (
                          <Button
                            type="button"
                            variant="outline"
                            className="min-h-11"
                            disabled={busy || revoked}
                            aria-label={`${labels.exceptionsRevokeGrant}: ${memberName(grant.userId)} — ${actionTitle(grant.action)}`}
                            onClick={() => setRevokeTarget({ userId: grant.userId, action: grant.action })}
                          >
                            {labels.exceptionsRevokeGrant}
                          </Button>
                        ) : null}
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </>
      )}
      <div className="mt-5">
        <Button type="button" className="min-h-11 w-full sm:w-auto" disabled={!dirty || busy || !csrf} onClick={() => { clear(); setConfirmOpen(true) }}>
          {busy ? labels.exceptionsSaving : labels.exceptionsSave}
        </Button>
      </div>

      <Dialog surface="panel" open={grantOpen} onClose={() => setGrantOpen(false)} title={labels.grantDialogTitle} closeLabel={labels.closeDialog} size="md">
        <div className="flex flex-col gap-3">
          <div className="min-w-0">
            <label htmlFor="ai-exception-grant-member" className="block text-sm font-medium">{labels.grantDialogMember}</label>
            <Select
              id="ai-exception-grant-member"
              value={selectedMember}
              disabled={busy || saved.members.length === 0}
              onValueChange={(next) => setSelectedMember(typeof next === 'string' ? next : '')}
              className="mt-1 min-h-11 w-full"
              items={[
                { value: '', label: saved.members.length === 0 ? labels.exceptionsMembersEmpty : labels.exceptionsSelectMember },
                ...saved.members.map((member) => ({ value: String(member.userId), label: `${member.displayName || member.email} (${member.email})` })),
              ]}
            />
          </div>
          <div className="min-w-0">
            <label htmlFor="ai-exception-grant-action" className="block text-sm font-medium">{labels.grantDialogAction}</label>
            <Select
              id="ai-exception-grant-action"
              value={selectedAction}
              disabled={busy || availableGrantActions.length === 0}
              onValueChange={(next) => setSelectedAction(typeof next === 'string' ? next : '')}
              className="mt-1 min-h-11 w-full"
              items={[
                { value: '', label: availableGrantActions.length === 0 ? labels.exceptionsChooseActionFirst : labels.exceptionsSelectAction },
                ...availableGrantActions.map((action) => ({ value: action.action, label: action.title })),
              ]}
            />
          </div>
          {grantError ? <p role="alert" className="text-sm text-destructive">{grantError}</p> : null}
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="button" variant="outline" className="min-h-11" onClick={() => setGrantOpen(false)}>{labels.grantDialogCancel}</Button>
            <Button type="button" className="min-h-11" disabled={busy || availableGrantActions.length === 0 || !selectedMember} onClick={addGrant}>{labels.grantDialogAdd}</Button>
          </div>
        </div>
      </Dialog>

      <Dialog open={revokeTarget !== null} onClose={() => setRevokeTarget(null)} title={labels.revokeGrantTitle} closeLabel={labels.closeDialog} size="sm">
        <p className="break-words">{labels.revokeGrantBody}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="outline" className="min-h-11" onClick={() => setRevokeTarget(null)}>{labels.revokeGrantCancel}</Button>
          <Button type="button" variant="destructive" className="min-h-11" onClick={() => { if (revokeTarget) revokeGrant(revokeTarget.userId, revokeTarget.action) }}>{labels.revokeGrantConfirm}</Button>
        </div>
      </Dialog>

      <Dialog open={confirmOpen} onClose={() => setConfirmOpen(false)} title={labels.exceptionsReviewTitle} closeLabel={labels.closeDialog} size="md">
        <p className="break-words text-sm">{labels.exceptionsDialogLead}</p>
        {enabledAdded.length > 0 ? (
          <>
            <h3 className="mt-3 font-semibold">{labels.exceptionsReviewEnabledAdded}</h3>
            <ul className="mt-1 list-disc pl-5 text-sm">{enabledAdded.map((action) => <li key={action} className="break-words">{actionTitle(action)}</li>)}</ul>
          </>
        ) : null}
        {enabledRemoved.length > 0 ? (
          <>
            <h3 className="mt-3 font-semibold">{labels.exceptionsReviewEnabledRemoved}</h3>
            <ul className="mt-1 list-disc pl-5 text-sm">{enabledRemoved.map((action) => <li key={action} className="break-words">{actionTitle(action)}</li>)}</ul>
          </>
        ) : null}
        {grantsAdded.length > 0 ? (
          <>
            <h3 className="mt-3 font-semibold">{labels.exceptionsReviewGrantsAdded}</h3>
            <ul className="mt-1 list-disc pl-5 text-sm">{grantsAdded.map((grant) => <li key={`${grant.userId}|${grant.action}`} className="break-words">{memberName(grant.userId)} — {actionTitle(grant.action)}</li>)}</ul>
          </>
        ) : null}
        {grantsRemoved.length > 0 ? (
          <>
            <h3 className="mt-3 font-semibold">{labels.exceptionsReviewGrantsRemoved}</h3>
            <ul className="mt-1 list-disc pl-5 text-sm">{grantsRemoved.map((grant) => <li key={`${grant.userId}|${grant.action}`} className="break-words">{memberName(grant.userId)} — {actionTitle(grant.action)}</li>)}</ul>
          </>
        ) : null}
        <div className="mt-4 flex flex-wrap justify-end gap-2">
          <Button type="button" variant="outline" className="min-h-11" onClick={() => setConfirmOpen(false)}>{labels.exceptionsReviewCancel}</Button>
          <Button type="button" className="min-h-11" disabled={busy || !csrf} onClick={() => void onConfirmSave()}>
            {busy ? labels.exceptionsSaving : labels.exceptionsReviewConfirm}
          </Button>
        </div>
      </Dialog>
    </section>
  )
}
