import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { z } from 'zod'
import { loadAuthedGet, mutateAuthed, type PrivateUIContext } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

const preferenceSchema = z.object({
  version: z.number().int(), purpose: z.string(), channel: z.string(), decision: z.string(), source: z.string(),
  policyVersion: z.string(), wording: z.string(), address: z.string(), createdAt: z.string(), actorId: z.string().nullable().optional(),
})
const outboundMessageSchema = z.object({
  id: z.string(), clientId: z.string(), purpose: z.string(), channel: z.string(), recipientAddress: z.string(),
  subject: z.string(), body: z.string(), grantVersion: z.number().int(), dispatchId: z.string(), status: z.string(),
  attemptCount: z.number().int(), lastError: z.string(), providerMessageId: z.string(),
  createdAt: z.string(), updatedAt: z.string(), firstAttemptAt: z.string().nullable(), lastAttemptAt: z.string().nullable(),
  completedAt: z.string().nullable(), reconciliationDue: z.boolean(), reconciledAt: z.string().nullable(),
  reconciliationOutcome: z.string(), reconciliationNote: z.string(),
})
export type OutboundMessage = z.infer<typeof outboundMessageSchema>
const outboundListSchema = z.object({ messages: z.array(outboundMessageSchema), page: z.number().int(), hasMore: z.boolean() })
const blockSchema = z.object({
  id: z.string(), purpose: z.string(), subject: z.string(), recipientAddress: z.string(), status: z.string(),
  lastError: z.string(), attemptCount: z.number().int(), createdAt: z.string(), firstAttemptAt: z.string().nullable(),
  reason: z.string(), canReconcile: z.boolean(),
})
const composeSchema = z.object({
  client: z.object({ id: z.string(), displayName: z.string(), email: z.string(), archived: z.boolean() }),
  channel: z.string(), verified: z.boolean(), verificationMethod: z.string(), verifiedAt: z.string().nullable(),
  challengeState: z.string(),
  purposes: z.array(z.object({
    purpose: z.string(), current: preferenceSchema.nullable(), eligible: z.boolean(), reason: z.string(),
    blocked: z.boolean(), blockedReason: z.string(),
  })),
  canSend: z.boolean(), blocking: z.array(blockSchema),
})
export type OutboundMessageCompose = z.infer<typeof composeSchema>
export type OutboundMessageBlock = z.infer<typeof blockSchema>

const apiBase = (workspaceId: number, clientId: string) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/clients/${encodeURIComponent(clientId)}/outbound-messages`
const composePath = (workspaceId: number, clientId: string) => `${apiBase(workspaceId, clientId)}/compose`

export const fetchOutboundMessages = createServerOnlyFn(async (context: PrivateUIContext, data: { workspaceId: number; clientId: string; page?: number }) => {
  const result = await loadAuthedGet<unknown>(context, {
    path: `${apiBase(data.workspaceId, data.clientId)}?page=${data.page ?? 1}`,
    deniedStatuses: [403, 404],
    errorMessage: 'Unable to load outbound messages',
  }, { onUnauthorized: () => clearSessionCookies() })
  if (result.status !== 'ok') return result
  const parsed = outboundListSchema.parse(result.data)
  return { status: 'ok' as const, messages: parsed.messages, page: parsed.page, hasMore: parsed.hasMore }
})

export const loadOutboundMessageCompose = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((data: { workspaceId: number; clientId: string }) => data)
  .handler(async ({ data, context }) => {
    const result = await loadAuthedGet<unknown>(context, {
      path: composePath(data.workspaceId, data.clientId),
      deniedStatuses: [403, 404],
      errorMessage: 'Unable to load message composition',
    }, { onUnauthorized: () => clearSessionCookies() })
    if (result.status !== 'ok') return result
    return { status: 'ok' as const, compose: composeSchema.parse(result.data), csrf: context.csrfCookie, requestKey: crypto.randomUUID() }
  })

export type OutboundMessageMutationResult =
  | { status: 'ok'; message: OutboundMessage }
  | { status: 'problem'; httpStatus: number; code: string; detail: string }
  | { status: 'signed-out' }

export const sendOutboundMessage = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((data: {
    workspaceId: number; clientId: string; csrf: string; requestKey: string; channel: string
    purpose: string; subject: string; body: string; confirmed: boolean
  }) => data)
  .handler(async ({ data, context }): Promise<OutboundMessageMutationResult> => {
    const outcome = await mutateAuthed<OutboundMessage>(context, {
      path: apiBase(data.workspaceId, data.clientId),
      csrf: data.csrf,
      body: {
        requestKey: data.requestKey, channel: data.channel, purpose: data.purpose,
        subject: data.subject, body: data.body, confirmed: data.confirmed,
      },
    }, { onUnauthorized: () => clearSessionCookies() })
    if (outcome.status === 401) return { status: 'signed-out' }
    if (outcome.status >= 200 && outcome.status < 300 && outcome.result) {
      return { status: 'ok', message: outboundMessageSchema.parse(outcome.result) }
    }
    return {
      status: 'problem', httpStatus: outcome.status,
      code: outcome.problem?.code ?? 'message-failed',
      detail: outcome.problem?.detail ?? 'Unable to send the message.',
    }
  })

export const reconcileOutboundMessage = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((data: { workspaceId: number; clientId: string; messageId: string; csrf: string; note: string; confirmed: boolean }) => data)
  .handler(async ({ data, context }): Promise<OutboundMessageMutationResult> => {
    const outcome = await mutateAuthed<OutboundMessage>(context, {
      path: `${apiBase(data.workspaceId, data.clientId)}/${encodeURIComponent(data.messageId)}/reconcile`,
      csrf: data.csrf,
      body: { note: data.note, confirmed: data.confirmed },
    }, { onUnauthorized: () => clearSessionCookies() })
    if (outcome.status === 401) return { status: 'signed-out' }
    if (outcome.status >= 200 && outcome.status < 300 && outcome.result) {
      return { status: 'ok', message: outboundMessageSchema.parse(outcome.result) }
    }
    return {
      status: 'problem', httpStatus: outcome.status,
      code: outcome.problem?.code ?? 'message-failed',
      detail: outcome.problem?.detail ?? 'Unable to reconcile the message.',
    }
  })
