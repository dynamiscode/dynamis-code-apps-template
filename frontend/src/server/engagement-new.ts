import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import type {
  CreateNewEngagementRequest,
  CreateNewEngagementResult,
  NewEngagementContext,
  MutationOutcome,
  NewEngagementValidationProblem,
  PostSelectView,
} from './private-ui-types'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
export type NewEngagementLoadResult = PostSelectView<{ context: NewEngagementContext; csrf: string | null }>

export type NewEngagementQuery = { workspaceId: number; client?: string; q?: string; page?: number }

const newEngagementPath = (workspaceId: number, query?: NewEngagementQuery) => {
  const params = new URLSearchParams()
  if (query?.client) params.set('client', query.client)
  if (query?.q) params.set('q', query.q)
  if (query?.page) params.set('page', String(query.page))
  const suffix = params.toString()
  return `/_internal/ui/v1/workspaces/${workspaceId}/engagements/new${suffix ? `?${suffix}` : ''}`
}

export const loadNewEngagement = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: NewEngagementQuery) => input)
  .handler(async ({ data, context }): Promise<NewEngagementLoadResult> => {
    const result = await loadAuthedGet<NewEngagementContext>(
      context,
      {
        path: newEngagementPath(data.workspaceId, data),
        deniedStatuses: [403],
        errorMessage: 'Unable to load new engagement',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return {
      status: 'ok',
      context: result.data,
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query(), the
// loader-data suspense read, and the picker useQuery alike), so server
// and client render the same view. signed-out/denied stay bare
// discriminants: no NewEngagementContext exists for them, so none is
// fabricated.
export type NewEngagementView = PostSelectView<{
  context: NewEngagementContext
  csrf: string | null
  workspaceId: number
  clients: NewEngagementContext['clients']
  total: number
  page: number
  search: string
  stages: NewEngagementContext['stages']
  selectedClient: NewEngagementContext['selectedClient']
  invalidClient: boolean
  canManageFields: boolean
}>

// QUERY-07/14: shared key+fn for loader prefetch and component reads.
// Key/input carry workspaceId + validated client/q/page identity only;
// the csrf returned by the fn is response data, never key/input material.
export function newEngagementOptions(query: NewEngagementQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: [
      'new-engagement',
      {
        workspaceId: query.workspaceId,
        client: query.client,
        q: query.q,
        page: query.page,
      },
    ] as const,
    queryFn: () => loadNewEngagement({ data: query }),
    select: (result): NewEngagementView =>
      result.status === 'ok'
        ? {
            status: 'ok',
            context: result.context,
            csrf: result.csrf,
            workspaceId: result.context.workspaceId,
            clients: result.context.clients,
            total: result.context.total,
            page: result.context.page,
            search: result.context.search,
            stages: result.context.stages,
            selectedClient: result.context.selectedClient,
            invalidClient: result.context.invalidClient,
            canManageFields: result.context.canManageFields,
          }
        : result,
  })
}

export type NewEngagementOutcome = MutationOutcome<CreateNewEngagementResult, NewEngagementValidationProblem>

export const createNewEngagement = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; body: CreateNewEngagementRequest; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<NewEngagementOutcome> => {
    if (!context.session) return { status: 401, result: null, problem: null }
    const outcome = await mutateAuthed<CreateNewEngagementResult>(
      context,
      {
        path: newEngagementPath(data.workspaceId),
        csrf: data.csrf,
        body: data.body,
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return {
      status: outcome.status,
      result: outcome.result,
      problem: outcome.problem as NewEngagementValidationProblem | null,
    }
  })
