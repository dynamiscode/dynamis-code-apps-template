import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { components } from './private-ui-schema'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type IntakeOfferingRequest = components['schemas']['IntakeOfferingRequest']

type Context = components['schemas']['EngagementDetailContext']
type Problem = components['schemas']['EngagementDetailValidationProblem']
type Result = components['schemas']['EngagementDetailResult']
type Mutation =
  | { kind: 'name'; body: components['schemas']['SetEngagementNameRequest'] }
  | { kind: 'notes'; body: components['schemas']['SetEngagementNotesRequest'] }
  | { kind: 'stage'; body: components['schemas']['MoveEngagementDetailRequest'] }
  | { kind: 'next-action'; body: components['schemas']['SetEngagementNextActionRequest'] }
  | { kind: 'quote'; body: components['schemas']['SetEngagementQuoteRequest'] }
  | { kind: 'agreement'; body: components['schemas']['SetEngagementAgreementRequest'] }
  | { kind: 'assignee'; body: components['schemas']['SetEngagementAssigneeRequest'] }

const path = (workspaceId: number, engagementId: string) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/engagements/${encodeURIComponent(engagementId)}/detail`

export const loadEngagementDetail = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; engagementId: string; activityPage: number; agreementPage: number }) => input)
  .handler(async ({ data }): Promise<{ status: 'ok'; context: Context; csrf: string | null; offering: IntakeOfferingRequest | null } | { status: 'signed-out' } | { status: 'denied' }> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: `${path(data.workspaceId, data.engagementId)}?activity_page=${data.activityPage}&agreement_page=${data.agreementPage}`,
      method: 'GET', session: cookies[sessionCookieName], requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) { clearSessionCookies(); return { status: 'signed-out' } }
    if (response.status === 403 || response.status === 404) return { status: 'denied' }
    if (!response.ok) throw new Error((await readProblem(response))?.detail ?? 'Unable to load the engagement')
    const detail = (await response.json()) as Context
    const offeringResponse = await privateUIFetch({ path: `/_internal/ui/v1/workspaces/${data.workspaceId}/engagements/${encodeURIComponent(data.engagementId)}/intake-offering`, method: 'GET', session: cookies[sessionCookieName], requestId: getRequestHeader('x-request-id') })
    if (offeringResponse.status === 401) { clearSessionCookies(); return { status: 'signed-out' } }
    if (!offeringResponse.ok && offeringResponse.status !== 404 && offeringResponse.status !== 403) throw new Error('Unable to load the offering request')
    const offering = offeringResponse.ok ? (await offeringResponse.json()) as IntakeOfferingRequest : null
    return { status: 'ok', context: detail, csrf: cookies[csrfCookieName] ?? null, offering }
  })

export const mutateEngagementDetail = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; engagementId: string; csrf: string; mutation: Mutation }) => {
    if (!['name', 'notes', 'stage', 'next-action', 'quote', 'agreement', 'assignee'].includes(input.mutation?.kind)) {
      throw new Error('Invalid engagement action')
    }
    return input
  })
  .handler(async ({ data }): Promise<{ status: number; result: Result | null; problem: Problem | null }> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `${path(data.workspaceId, data.engagementId)}/${data.mutation.kind}`,
      method: 'POST', session: getCookies()[sessionCookieName], csrf: data.csrf,
      origin: getRequestHeader('origin'), requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(data.mutation.body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, result: null, problem: (await readProblem(response)) as Problem | null }
    return { status: response.status, result: (await response.json()) as Result, problem: null }
  })
