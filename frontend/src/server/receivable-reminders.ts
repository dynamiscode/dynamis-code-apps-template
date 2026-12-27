import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { z } from 'zod'

import type { PostSelectView, Problem, ReceivableReminder, ReceivableReminderSettings } from './private-ui-types'
import { loadAuthedGet, mutateAuthed, type PrivateUIContext } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

const settingsSchema = z.object({
  workspaceId: z.number().int(),
  status: z.enum(['disabled', 'approved']),
  subject: z.string(),
  body: z.string(),
  lawfulBasis: z.string(),
  revision: z.number().int(),
  approvedAt: z.string().nullable().optional(),
  approvedByUserId: z.string().nullable().optional(),
  timeZone: z.string(),
  eligibleCount: z.number().int(),
  pendingCount: z.number().int(),
  suppressedCount: z.number().int(),
  unknownCount: z.number().int(),
  canManage: z.boolean(),
})

const reminderSchema = z.object({
  receivableId: z.string(),
  clientId: z.number().int(),
  recipient: z.string().optional(),
  recipientReason: z.string().optional(),
  status: z.string(),
  reason: z.string(),
  eligible: z.boolean(),
  eligibilityReason: z.string(),
  scheduledFor: z.string().nullable().optional(),
  dueOn: z.string(),
  attemptCount: z.number().int(),
  lastAttemptAt: z.string().nullable().optional(),
  completedAt: z.string().nullable().optional(),
  reconciliationRequired: z.boolean(),
  canReconcile: z.boolean(),
  reconciledAt: z.string().nullable().optional(),
  reconciliationNote: z.string().optional(),
})

export type ReceivableReminderView = z.infer<typeof reminderSchema>

const settingsPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/receivable-reminders`

export type ReceivableReminderSettingsLoadResult =
  PostSelectView<{ settings: ReceivableReminderSettings; csrf: string | null }, 'unavailable'>

export const loadReceivableReminderSettings = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<ReceivableReminderSettingsLoadResult> => {
    const result = await loadAuthedGet<unknown, false, { status: 'unavailable' }>(
      context,
      {
        path: settingsPath(data.workspaceId),
        deniedStatuses: [403],
        mapStatus: (status) => (status === 404 ? { status: 'unavailable' } : null),
        errorMessage: 'Unable to load receivable reminder settings',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    const parsed = settingsSchema.safeParse(result.data)
    if (!parsed.success) return { status: 'unavailable' }
    return { status: 'ok', settings: parsed.data, csrf: context.csrfCookie }
  })

export type WorkspaceReceivableReminderSettingsView =
  PostSelectView<{ settings: ReceivableReminderSettings; csrf: string | null }, 'unavailable'>

export function receivableReminderSettingsOptions(query: { workspaceId: number }) {
  return queryOptions({
    staleTime: 0,
    queryKey: ['workspace-receivable-reminder-settings', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadReceivableReminderSettings({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceReceivableReminderSettingsView =>
      result.status === 'ok' ? { status: 'ok', settings: result.settings, csrf: result.csrf } : result,
  })
}

export type SaveReceivableReminderSettingsResult = {
  status: number
  settings: ReceivableReminderSettings | null
  problem: Problem | null
}

export const saveReceivableReminderSettings = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; csrf: string; action: 'approve' | 'disable'; subject?: string; body?: string; lawfulBasis?: string; revision: number }) => input)
  .handler(async ({ data, context }): Promise<SaveReceivableReminderSettingsResult> => {
    const { workspaceId, csrf, ...body } = data
    const outcome = await mutateAuthed<unknown>(
      context,
      { path: settingsPath(workspaceId), csrf, body },
      { onUnauthorized: () => clearSessionCookies() },
    )
    const parsed = outcome.result ? settingsSchema.safeParse(outcome.result) : null
    return { status: outcome.status, settings: parsed?.success ? parsed.data : null, problem: outcome.problem }
  })

export const fetchClientReceivableReminders = createServerOnlyFn(async (
  context: PrivateUIContext,
  data: { workspaceId: number; clientId: string },
) => {
  const result = await loadAuthedGet<unknown>(context, {
    path: `/_internal/ui/v1/workspaces/${data.workspaceId}/clients/${encodeURIComponent(data.clientId)}/receivable-reminders`,
    deniedStatuses: [403, 404],
    errorMessage: 'Unable to load receivable reminders',
  }, { onUnauthorized: () => clearSessionCookies() })
  if (result.status !== 'ok') return result
  const parsed = z.object({ reminders: z.array(reminderSchema) }).safeParse(result.data)
  if (!parsed.success) return { status: 'unavailable' as const }
  return { status: 'ok' as const, reminders: parsed.data.reminders as ReceivableReminder[] }
})

export type ReconcileReceivableReminderResult = {
  status: number
  reminder: ReceivableReminderView | null
  problem: Problem | null
}

export const reconcileReceivableReminder = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; receivableId: string; csrf: string; note: string; confirmed: boolean }) => input)
  .handler(async ({ data, context }): Promise<ReconcileReceivableReminderResult> => {
    const outcome = await mutateAuthed<unknown>(
      context,
      {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/receivables/${encodeURIComponent(data.receivableId)}/reminder/reconcile`,
        csrf: data.csrf,
        body: { note: data.note, confirmed: data.confirmed },
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    const parsed = outcome.result ? reminderSchema.safeParse(outcome.result) : null
    return { status: outcome.status, reminder: parsed?.success ? parsed.data : null, problem: outcome.problem }
  })
