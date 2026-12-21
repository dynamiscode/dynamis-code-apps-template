import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { z } from 'zod'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import type { PrivateUIContext } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

const preferenceSchema = z.object({
  version: z.number().int(), clientId: z.string(), actorId: z.string().nullable().optional(), purpose: z.string(), channel: z.string(),
  decision: z.string(), source: z.string(), policyVersion: z.string(), wording: z.string(), address: z.string(), createdAt: z.string(),
})
const settingsSchema = z.object({
  configured: z.boolean(), enabled: z.boolean(), template: z.string(), revision: z.number().int(), subject: z.string(), body: z.string(),
  updatedAt: z.string().nullable(), updatedBy: z.string().nullable().optional(),
})
export type FollowUpSettings = z.infer<typeof settingsSchema>
const settingsViewSchema = z.object({ workspaceId: z.number().int(), settings: settingsSchema, canConfigure: z.boolean() })
export type FollowUpSettingsView = z.infer<typeof settingsViewSchema>
const followUpSchema = z.object({
  id: z.string(), clientId: z.string(), eventType: z.string(), eventId: z.string(), bookingId: z.string(), eventLabel: z.string(),
  purpose: z.string(), channel: z.string(), template: z.string(), templateRevision: z.number().int(), recipientAddress: z.string(),
  subject: z.string(), body: z.string(), scheduledAt: z.string(), status: z.string(), reason: z.string(), attemptCount: z.number().int(),
  providerMessageId: z.string(), createdAt: z.string(), updatedAt: z.string(), firstAttemptAt: z.string().nullable(),
  lastAttemptAt: z.string().nullable(), completedAt: z.string().nullable(), canceledAt: z.string().nullable(), canCancel: z.boolean(),
})
export type FollowUp = z.infer<typeof followUpSchema>
const eventSchema = z.object({
  eventType: z.string(), eventId: z.string(), bookingId: z.string(), eventLabel: z.string(), startsAt: z.string(), timeZone: z.string(),
  attendanceRecordedAt: z.string(), scheduledAt: z.string(), previewSubject: z.string(), previewBody: z.string(), canSchedule: z.boolean(),
  reason: z.string(), existingFollowUpId: z.string().optional(), existingFollowUpStatus: z.string().optional(), existingRecipientAddress: z.string().optional(),
})
export type FollowUpEvent = z.infer<typeof eventSchema>
const contextSchema = z.object({
  client: z.object({ id: z.string(), displayName: z.string(), email: z.string(), archived: z.boolean() }),
  settings: settingsSchema, channel: z.string(), purpose: z.string(), template: z.string(), verified: z.boolean(),
  verificationMethod: z.string(), verifiedAt: z.string().nullable(), consent: preferenceSchema.nullable(), eligible: z.boolean(),
  eligibilityReason: z.string(), canSchedule: z.boolean(), canCancel: z.boolean(), canConfigure: z.boolean(),
  followUps: z.array(followUpSchema), events: z.array(eventSchema),
})
export type FollowUpContext = z.infer<typeof contextSchema>

const apiBase = (workspaceId: number, clientId: string) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/clients/${encodeURIComponent(clientId)}/follow-ups`
const settingsPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/client-followups`

export const fetchFollowUpContext = createServerOnlyFn(async (context: PrivateUIContext, data: { workspaceId: number; clientId: string }) => {
  const result = await loadAuthedGet<unknown>(context, {
    path: apiBase(data.workspaceId, data.clientId),
    deniedStatuses: [403, 404],
    errorMessage: 'Unable to load follow-ups',
  }, { onUnauthorized: () => clearSessionCookies() })
  if (result.status !== 'ok') return { status: 'unavailable' as const }
  return { status: 'ok' as const, context: contextSchema.parse(result.data) }
})

export type GroupSessionFollowUpResult = { status: 'ok'; context: FollowUpContext } | { status: 'unavailable' }
export type GroupSessionFollowUpMap = Record<string, GroupSessionFollowUpResult>

export const loadGroupSessionFollowUps = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((data: { workspaceId: number; clientIds: string[] }) => data)
  .handler(async ({ data, context }): Promise<GroupSessionFollowUpMap> => {
    const result: GroupSessionFollowUpMap = {}
    const unique = [...new Set(data.clientIds.filter(Boolean))].slice(0, 200)
    for (const clientId of unique) {
      const outcome = await fetchFollowUpContext(context, { workspaceId: data.workspaceId, clientId }).catch(() => ({ status: 'unavailable' as const }))
      result[clientId] = outcome.status === 'ok' ? { status: 'ok', context: outcome.context } : { status: 'unavailable' }
    }
    return result
  })

export const loadFollowUpPage = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((data: { workspaceId: number; clientId: string }) => data)
  .handler(async ({ data, context }) => {
    const result = await loadAuthedGet<unknown>(context, {
      path: apiBase(data.workspaceId, data.clientId),
      deniedStatuses: [403, 404],
      errorMessage: 'Unable to load follow-ups',
    }, { onUnauthorized: () => clearSessionCookies() })
    if (result.status !== 'ok') return result
    return { status: 'ok' as const, context: contextSchema.parse(result.data), csrf: context.csrfCookie }
  })

export type FollowUpMutationResult =
  | { status: 'ok'; followUp: FollowUp }
  | { status: 'problem'; httpStatus: number; code: string; detail: string }
  | { status: 'signed-out' }

export const scheduleFollowUp = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((data: {
    workspaceId: number; clientId: string; csrf: string; eventType: string; eventId: string; purpose: string
    channel: string; template: string; confirmed: boolean
  }) => data)
  .handler(async ({ data, context }): Promise<FollowUpMutationResult> => {
    const outcome = await mutateAuthed<unknown>(context, {
      path: apiBase(data.workspaceId, data.clientId),
      csrf: data.csrf,
      body: {
        eventType: data.eventType, eventId: data.eventId, purpose: data.purpose, channel: data.channel,
        template: data.template, confirmed: data.confirmed,
      },
    }, { onUnauthorized: () => clearSessionCookies() })
    if (outcome.status === 401) return { status: 'signed-out' }
    if (outcome.status >= 200 && outcome.status < 300 && outcome.result) {
      return { status: 'ok', followUp: followUpSchema.parse(outcome.result) }
    }
    return {
      status: 'problem', httpStatus: outcome.status,
      code: outcome.problem?.code ?? 'followup-failed',
      detail: outcome.problem?.detail ?? 'Unable to schedule the follow-up.',
    }
  })

export const cancelFollowUp = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((data: { workspaceId: number; clientId: string; followUpId: string; csrf: string }) => data)
  .handler(async ({ data, context }): Promise<FollowUpMutationResult> => {
    const outcome = await mutateAuthed<unknown>(context, {
      path: `${apiBase(data.workspaceId, data.clientId)}/${encodeURIComponent(data.followUpId)}/cancel`,
      csrf: data.csrf,
      body: {},
    }, { onUnauthorized: () => clearSessionCookies() })
    if (outcome.status === 401) return { status: 'signed-out' }
    if (outcome.status >= 200 && outcome.status < 300 && outcome.result) {
      return { status: 'ok', followUp: followUpSchema.parse(outcome.result) }
    }
    return {
      status: 'problem', httpStatus: outcome.status,
      code: outcome.problem?.code ?? 'followup-failed',
      detail: outcome.problem?.detail ?? 'Unable to cancel the follow-up.',
    }
  })

export const loadFollowUpSettings = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((data: { workspaceId: number }) => data)
  .handler(async ({ data, context }) => {
    const result = await loadAuthedGet<unknown>(context, {
      path: settingsPath(data.workspaceId),
      deniedStatuses: [403, 404],
      errorMessage: 'Unable to load follow-up settings',
    }, { onUnauthorized: () => clearSessionCookies() })
    if (result.status !== 'ok') return result
    return { status: 'ok' as const, view: settingsViewSchema.parse(result.data), csrf: context.csrfCookie }
  })

export type FollowUpSettingsMutationResult =
  | { status: 'ok'; view: FollowUpSettingsView }
  | { status: 'problem'; httpStatus: number; code: string; detail: string }
  | { status: 'signed-out' }

export const saveFollowUpSettings = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((data: { workspaceId: number; csrf: string; enabled: boolean; subject: string; body: string; expectedRevision: number }) => data)
  .handler(async ({ data, context }): Promise<FollowUpSettingsMutationResult> => {
    const outcome = await mutateAuthed<unknown>(context, {
      path: settingsPath(data.workspaceId),
      method: 'PATCH',
      csrf: data.csrf,
      body: { enabled: data.enabled, subject: data.subject, body: data.body, expectedRevision: data.expectedRevision },
    }, { onUnauthorized: () => clearSessionCookies() })
    if (outcome.status === 401) return { status: 'signed-out' }
    if (outcome.status >= 200 && outcome.status < 300 && outcome.result) {
      return { status: 'ok', view: settingsViewSchema.parse(outcome.result) }
    }
    return {
      status: 'problem', httpStatus: outcome.status,
      code: outcome.problem?.code ?? 'followup-settings-failed',
      detail: outcome.problem?.detail ?? 'Unable to save the follow-up settings.',
    }
  })
