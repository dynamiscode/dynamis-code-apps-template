import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { z } from 'zod'
import { clearSessionOn401, fetchAuthed, loadAuthedGet, readProblem, type PrivateUIContext } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import type { Problem } from './private-ui-types'

const eventSchema = z.object({ version: z.number().int(), purpose: z.string(), channel: z.string(), decision: z.string(), source: z.string(), policyVersion: z.string(), wording: z.string(), address: z.string(), createdAt: z.string(), actorId: z.string().nullable() })
const contextSchema = z.object({ client: z.object({ id: z.string(), displayName: z.string(), email: z.string() }), current: z.record(z.string(), eventSchema), canRecord: z.boolean(), history: z.array(eventSchema), page: z.number(), hasMore: z.boolean() })
export type CommunicationPreferences = z.infer<typeof contextSchema>
const dispatchSchema = z.object({
  id: z.string(), clientId: z.string(), purpose: z.string(), channel: z.string(), template: z.string(),
  sourceType: z.string(), sourceId: z.number(), sourceVersion: z.string(), recipientAddress: z.string(),
  grantVersion: z.number(), status: z.string(), attemptCount: z.number(), lastError: z.string(),
  providerMessageId: z.string(), createdAt: z.string(), updatedAt: z.string(),
  firstAttemptAt: z.string().nullable(), lastAttemptAt: z.string().nullable(), completedAt: z.string().nullable(),
})
export type EmailDispatch = z.infer<typeof dispatchSchema>
const dispatchListSchema = z.object({ dispatches: z.array(dispatchSchema), page: z.number(), hasMore: z.boolean() })

const apiPath = (workspaceId: number, clientId: string) => `/_internal/ui/v1/workspaces/${workspaceId}/clients/${encodeURIComponent(clientId)}/communication-preferences`
const dispatchPath = (workspaceId: number, clientId: string) => `/_internal/ui/v1/workspaces/${workspaceId}/clients/${encodeURIComponent(clientId)}/communication-dispatches`
export const fetchCommunicationPreferences = createServerOnlyFn(async (context: PrivateUIContext, data: { workspaceId: number; clientId: string; page?: number; dispatchPage?: number }) => {
  const [result, dispatchResult] = await Promise.all([
    loadAuthedGet<unknown>(context, { path: `${apiPath(data.workspaceId, data.clientId)}?page=${data.page ?? 1}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load communication preferences' }, { onUnauthorized: () => clearSessionCookies() }),
    loadAuthedGet<unknown>(context, { path: `${dispatchPath(data.workspaceId, data.clientId)}?page=${data.dispatchPage ?? 1}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load email delivery history' }, { onUnauthorized: () => clearSessionCookies() }),
  ])
  if (result.status !== 'ok') return result
  if (dispatchResult.status !== 'ok') {
    return { status: 'ok' as const, preferences: contextSchema.parse(result.data), dispatches: [] as EmailDispatch[], dispatchPage: data.dispatchPage ?? 1, dispatchesHasMore: false, dispatchesUnavailable: true }
  }
  const parsedDispatches = dispatchListSchema.parse(dispatchResult.data)
  return { status: 'ok' as const, preferences: contextSchema.parse(result.data), dispatches: parsedDispatches.dispatches, dispatchPage: parsedDispatches.page, dispatchesHasMore: parsedDispatches.hasMore, dispatchesUnavailable: false }
})
export const loadCommunicationPreferences = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((data: { workspaceId: number; clientId: string; page?: number; dispatchPage?: number }) => data)
  .handler(async ({ data, context }) => {
    const result = await fetchCommunicationPreferences(context, data)
    return result.status === 'ok' ? { ...result, csrf: context.csrfCookie } : result
  })

export type RecordCommunicationPreferenceRequest = { purpose: 'operational' | 'promotional'; decision: 'granted' | 'withdrawn'; source: string; policyVersion: string; wording: string; expectedVersion: number }

export const recordCommunicationPreference = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; clientId: string; csrf: string; body: RecordCommunicationPreferenceRequest }) => input)
  .handler(async ({ data, context }): Promise<{ status: number; problem: Problem | null }> => {
    const response = await fetchAuthed(context, { path: apiPath(data.workspaceId, data.clientId), method: 'POST', csrf: data.csrf, body: data.body }).catch(() => undefined)
    if (clearSessionOn401(response, clearSessionCookies)) return { status: 401, problem: null }
    if (!response) return { status: 502, problem: null }
    if (response.ok) return { status: response.status, problem: null }
    return { status: response.status, problem: await readProblem(response).catch(() => null) ?? null }
  })
