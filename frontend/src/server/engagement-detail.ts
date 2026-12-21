import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import type {
  EngagementDetailContext,
  EngagementDetailResult,
  EngagementDetailValidationProblem,
  MoveEngagementDetailRequest,
  PostSelectView,
  SetEngagementAgreementRequest,
  SetEngagementAssigneeRequest,
  SetEngagementNameRequest,
  SetEngagementNextActionRequest,
  SetEngagementNotesRequest,
  SetEngagementQuoteRequest,
} from './private-ui-types'
import { clearSessionOn401, fetchAuthed, loadAuthedGet, mutateAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import type { components } from './private-ui-schema'

export type IntakeOfferingRequest = components['schemas']['IntakeOfferingRequest']

type Context = EngagementDetailContext
type Problem = EngagementDetailValidationProblem
type Result = EngagementDetailResult
type Mutation =
  | { kind: 'name'; body: SetEngagementNameRequest }
  | { kind: 'notes'; body: SetEngagementNotesRequest }
  | { kind: 'stage'; body: MoveEngagementDetailRequest }
  | { kind: 'next-action'; body: SetEngagementNextActionRequest }
  | { kind: 'quote'; body: SetEngagementQuoteRequest }
  | { kind: 'agreement'; body: SetEngagementAgreementRequest }
  | { kind: 'assignee'; body: SetEngagementAssigneeRequest }

const path = (workspaceId: number, engagementId: string) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/engagements/${encodeURIComponent(engagementId)}/detail`

export const loadEngagementDetail = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; engagementId: string; activityPage: number; agreementPage: number }) => input)
  .handler(async ({ data, context }): Promise<{ status: 'ok'; context: Context; csrf: string | null; offering: IntakeOfferingRequest | null } | { status: 'signed-out' } | { status: 'denied' }> => {
    const result = await loadAuthedGet<Context>(
      context,
      {
        path: `${path(data.workspaceId, data.engagementId)}?activity_page=${data.activityPage}&agreement_page=${data.agreementPage}`,
        deniedStatuses: [403, 404],
        errorMessage: 'Unable to load the engagement',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    const offeringResponse = await fetchAuthed(context, {
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/engagements/${encodeURIComponent(data.engagementId)}/intake-offering`,
      method: 'GET',
    })
    if (clearSessionOn401(offeringResponse, clearSessionCookies)) return { status: 'signed-out' }
    if (!offeringResponse.ok && offeringResponse.status !== 404 && offeringResponse.status !== 403) throw new Error('Unable to load the offering request')
    const offering = offeringResponse.ok ? (await offeringResponse.json()) as IntakeOfferingRequest : null
    return { status: 'ok', context: result.data, csrf: context.csrfCookie, offering }
  })

export type EngagementDetailQuery = {
  workspaceId: number
  engagementId: string
  activityPage: number
  agreementPage: number
}

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no EngagementDetailContext
// exists for them, so none is fabricated (the loader maps them to
// redirect/notFound before this component renders).
export type EngagementDetailView = PostSelectView<{ context: Context; csrf: string | null; offering: IntakeOfferingRequest | null }>

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId + engagementId + validated page identity only; the
// query input holds no session/CSRF/token values (those stay server-side).
export function engagementDetailOptions(query: EngagementDetailQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: [
      'engagement-detail',
      {
        workspaceId: query.workspaceId,
        engagementId: query.engagementId,
        activityPage: query.activityPage,
        agreementPage: query.agreementPage,
      },
    ] as const,
    queryFn: () => loadEngagementDetail({ data: query }),
    select: (result): EngagementDetailView =>
      result.status === 'ok'
        ? { status: 'ok', context: result.context, csrf: result.csrf, offering: result.offering }
        : result,
  })
}

export const mutateEngagementDetail = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; engagementId: string; csrf: string; mutation: Mutation }) => {
    if (!['name', 'notes', 'stage', 'next-action', 'quote', 'agreement', 'assignee'].includes(input.mutation?.kind)) {
      throw new Error('Invalid engagement action')
    }
    return input
  })
  .handler(async ({ data, context }): Promise<{ status: number; result: Result | null; problem: Problem | null }> => {
    const outcome = await mutateAuthed<Result>(
      context,
      {
        path: `${path(data.workspaceId, data.engagementId)}/${data.mutation.kind}`,
        csrf: data.csrf,
        body: data.mutation.body,
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return {
      status: outcome.status,
      result: outcome.result,
      problem: outcome.problem as Problem | null,
    }
  })
