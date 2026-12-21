import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import type {
  AddClientTimelineRequest,
  ClearClientValueRequest,
  ClientDetailContext,
  ClientDetailResult,
  ClientDetailValidationProblem,
  ClientTimelineResult,
  MutationOutcome,
  Problem,
  PostSelectView,
  SetClientValueRequest,
  UpdateClientFieldRequest,
  UpdateClientRequest,
} from './private-ui-types'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import type { PrivateUIContext } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { readCustomerGrant } from './customer-grant'
import type { CustomerGrant } from './customer-grant'
import { readCourtesy } from './courtesy'
import type { CourtesyEligibility } from '../components/CourtesyStatus'
import { fetchCommunicationPreferences, type CommunicationPreferences } from './communication-preferences'
import { readClientAttendanceHistory, type ClientAttendanceHistory } from './client-attendance-history'
import { fetchOutboundMessages, type OutboundMessage } from './outbound-messages'
import type { ClientReceivableReminder } from '../components/ClientReceivableReminders'
import { fetchFollowUpContext, type FollowUpContext } from './follow-ups'

export type ClientDetailLoadResult = PostSelectView<{ context: ClientDetailContext; csrf: string | null; preferences: CommunicationPreferences | null; preferencesUnavailable: boolean; messageRequestKey: string; outboundMessages: OutboundMessage[]; messagesPage: number; messagesHasMore: boolean; messagesUnavailable: boolean; receivableReminders: ClientReceivableReminder[]; followUp: FollowUpContext | null; followUpUnavailable: boolean; customerGrant: CustomerGrant | null; courtesy: CourtesyEligibility | null; courtesyUnavailable: boolean; attendanceHistory: ClientAttendanceHistory | null; attendanceHistoryUnavailable: boolean }>

const detailPath = (workspaceId: number, clientId: string) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/clients/${encodeURIComponent(clientId)}/detail`

export const loadClientDetail = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; clientId: string; timelinePage?: number; messagesPage?: number }) => input)
  .handler(async ({ data, context }): Promise<ClientDetailLoadResult> => {
    const suffix = data.timelinePage && data.timelinePage > 1 ? `?timeline_page=${data.timelinePage}` : ''
    const result = await loadAuthedGet<ClientDetailContext>(
      context,
      {
        path: `${detailPath(data.workspaceId, data.clientId)}${suffix}`,
        deniedStatuses: [403, 404],
        errorMessage: 'Unable to load client detail',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    const preferences = await fetchCommunicationPreferences(context, data).catch(() => ({ status: 'unavailable' as const }))
    const outbound = await fetchOutboundMessages(context, { workspaceId: data.workspaceId, clientId: data.clientId, page: data.messagesPage }).catch(() => ({ status: 'unavailable' as const }))
    const receivableReminders = await loadAuthedGet<{ reminders: ClientReceivableReminder[] }>(
      context,
      {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/clients/${encodeURIComponent(data.clientId)}/receivable-reminders`,
        deniedStatuses: [403, 404],
        errorMessage: 'Unable to load receivable reminders',
      },
      { onUnauthorized: () => clearSessionCookies() },
    ).catch(() => null)
    const courtesy = await readCourtesy(data.workspaceId, data.clientId, context.session, context.requestId).then((value) => ({ value, unavailable: false })).catch(() => ({ value: null, unavailable: true }))
    const attendanceHistory = await readClientAttendanceHistory(data.workspaceId, data.clientId, context.session, context.requestId).then((value) => ({ value, unavailable: false })).catch(() => ({ value: null, unavailable: true }))
    const followUp = await fetchFollowUpContext(context, data).catch(() => ({ status: 'unavailable' as const }))
    return {
      status: 'ok',
      context: result.data,
      csrf: context.csrfCookie,
      preferences: preferences.status === 'ok' ? preferences.preferences : null,
      preferencesUnavailable: preferences.status === 'unavailable',
      messageRequestKey: crypto.randomUUID(),
      outboundMessages: outbound.status === 'ok' ? outbound.messages : [],
      messagesPage: outbound.status === 'ok' ? outbound.page : (data.messagesPage ?? 1),
      messagesHasMore: outbound.status === 'ok' ? outbound.hasMore : false,
      messagesUnavailable: outbound.status === 'unavailable',
      receivableReminders: receivableReminders?.status === 'ok' ? receivableReminders.data.reminders : [],
      followUp: followUp.status === 'ok' ? followUp.context : null,
      followUpUnavailable: followUp.status === 'unavailable',
      customerGrant: await readCustomerGrant(data.workspaceId, data.clientId, context.session, context.requestId),
      courtesy: courtesy.value,
      courtesyUnavailable: courtesy.unavailable,
      attendanceHistory: attendanceHistory.value,
      attendanceHistoryUnavailable: attendanceHistory.unavailable,
    }
  })

// QUERY-07/14: shared key+fn for loader prefetch and component useQuery.
// Key carries workspaceId + clientId + validated timeline_page identity
// only; the query input holds no session/CSRF/token values (those stay
// server-side in the fn).
export type ClientDetailQuery = {
  workspaceId: number
  clientId: string
  timelinePage?: number
  messagesPage?: number
}

export function clientDetailOptions(query: ClientDetailQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: [
      'client-detail',
      {
        workspaceId: query.workspaceId,
        clientId: query.clientId,
        timelinePage: query.timelinePage,
        messagesPage: query.messagesPage,
      },
    ] as const,
    queryFn: () => loadClientDetail({ data: query }),
  })
}

export type ClientDetailOutcome<T> = MutationOutcome<T, ClientDetailValidationProblem>

async function mutate<T>(
  context: PrivateUIContext,
  workspaceId: number,
  clientId: string,
  suffix: string,
  body: unknown,
  csrf: string,
): Promise<ClientDetailOutcome<T>> {
  const outcome = await mutateAuthed<T>(
    context,
    {
      path: `${detailPath(workspaceId, clientId)}${suffix}`,
      csrf,
      body: typeof body === 'string' ? JSON.stringify(body) : ((body ?? {}) as object),
    },
    { onUnauthorized: () => clearSessionCookies() },
  )
  return {
    status: outcome.status,
    result: outcome.result,
    problem: outcome.problem as ClientDetailValidationProblem | null,
  }
}

type Base = { workspaceId: number; clientId: string; csrf: string }

export const updateClientDetail = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Base & { body: UpdateClientRequest }) => input)
  .handler(({ data, context }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(context, data.workspaceId, data.clientId, '', data.body, data.csrf),
  )

export const updateClientField = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Base & { body: UpdateClientFieldRequest }) => input)
  .handler(({ data, context }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(context, data.workspaceId, data.clientId, '/field', data.body, data.csrf),
  )

export const setClientValue = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Base & { fieldId: string; body: SetClientValueRequest }) => input)
  .handler(({ data, context }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(context, data.workspaceId, data.clientId, `/values/${encodeURIComponent(data.fieldId)}`, data.body, data.csrf),
  )

export const clearClientValue = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Base & { fieldId: string; body: ClearClientValueRequest }) => input)
  .handler(({ data, context }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(context, data.workspaceId, data.clientId, `/values/${encodeURIComponent(data.fieldId)}/clear`, data.body, data.csrf),
  )

export const addClientTimelineEntry = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Base & { body: AddClientTimelineRequest }) => input)
  .handler(({ data, context }): Promise<ClientDetailOutcome<ClientTimelineResult>> =>
    mutate(context, data.workspaceId, data.clientId, '/timeline', data.body, data.csrf),
  )

export const archiveClient = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Base) => input)
  .handler(({ data, context }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(context, data.workspaceId, data.clientId, '/archive', {}, data.csrf),
  )

export const unarchiveClient = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Base) => input)
  .handler(({ data, context }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(context, data.workspaceId, data.clientId, '/unarchive', {}, data.csrf),
  )

export type UpdateClientOnboardingRequest = {
  action: 'agreement' | 'payment' | 'revoke_agreement' | 'revoke_payment' | 'activate' | 'orientation' | 'welcome'
  evidenceType: string
  evidenceReference: string
  engagementId: string
  confirm: boolean
}

export const updateClientOnboarding = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Base & { body: UpdateClientOnboardingRequest }) => input)
  .handler(({ data, context }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(context, data.workspaceId, data.clientId, '/onboarding', data.body, data.csrf),
  )

type EmailVerificationResult = { verified?: boolean }

async function verifyClientEmail(context: PrivateUIContext, workspaceId: number, clientId: string, action: 'send' | 'attest', csrf: string, evidence: string): Promise<{ status: number; problem: Problem | null }> {
  const outcome = await mutateAuthed<EmailVerificationResult>(
    context,
    { path: `/_internal/ui/v1/workspaces/${workspaceId}/clients/${encodeURIComponent(clientId)}/email-verification/${action}`, csrf, body: { evidence } },
    { onUnauthorized: () => clearSessionCookies() },
  )
  return { status: outcome.status, problem: outcome.problem as Problem | null }
}

export const sendClientEmailVerification = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Base) => input)
  .handler(({ data, context }) => verifyClientEmail(context, data.workspaceId, data.clientId, 'send', data.csrf, ''))

export const attestClientEmailVerification = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Base & { evidence: string }) => input)
  .handler(({ data, context }) => verifyClientEmail(context, data.workspaceId, data.clientId, 'attest', data.csrf, data.evidence))
