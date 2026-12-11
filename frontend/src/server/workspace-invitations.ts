import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader } from '@tanstack/react-start/server'

import type {
  CreateWorkspaceInvitationRequest,
  WorkspaceInvitationItem,
  WorkspaceInvitationResult,
  WorkspaceInvitationValidationProblem,
  WorkspaceInvitationsContext,
} from './private-ui-types'
import { privateUIFetch, readProblem, sessionCookieName } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceInvitationProblem = WorkspaceInvitationValidationProblem

export type WorkspaceInvitationsLoadResult =
  | { status: 'ok'; context: WorkspaceInvitationsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const invitationsPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/invitations`

export const loadWorkspaceInvitations = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceInvitationsLoadResult> => {
    const response = await privateUIFetch({
      path: invitationsPath(data.workspaceId),
      method: 'GET',
      session: context.session,
      requestId: context.requestId,
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load invitations')
    }
    return {
      status: 'ok',
      context: (await response.json()) as WorkspaceInvitationsContext,
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no
// WorkspaceInvitationsContext exists for them, so none is fabricated.
export type WorkspaceInvitationsView =
  | {
      status: 'ok'
      context: WorkspaceInvitationsContext
      csrf: string | null
      invitations: WorkspaceInvitationItem[]
    }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId only; the query input holds no session/CSRF/token
// values (those stay server-side in the fn).
export function workspaceInvitationsOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-invitations', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceInvitations({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceInvitationsView =>
      result.status === 'ok'
        ? {
            status: 'ok',
            context: result.context,
            csrf: result.csrf,
            invitations: result.context.invitations,
          }
        : result,
  })
}

export type WorkspaceInvitationOutcome =
  | { status: number; result: WorkspaceInvitationResult | null; problem: WorkspaceInvitationProblem | null }

async function invitationPost(
  path: string,
  csrf: string,
  body: CreateWorkspaceInvitationRequest | { invitationId: string; confirm?: boolean },
): Promise<WorkspaceInvitationOutcome> {
  const response = await privateUIFetch({
    path,
    method: 'POST',
    session: getCookies()[sessionCookieName],
    csrf,
    origin: getRequestHeader('origin'),
    requestId: getRequestHeader('x-request-id'),
    body: JSON.stringify(body),
  })
  if (response.status === 401) clearSessionCookies()
  if (!response.ok)
    return { status: response.status, result: null, problem: ((await readProblem(response)) ?? null) as WorkspaceInvitationProblem | null }
  return { status: response.status, result: (await response.json()) as WorkspaceInvitationResult, problem: null }
}

export const createWorkspaceInvitation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; body: CreateWorkspaceInvitationRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceInvitationOutcome> =>
    invitationPost(`${invitationsPath(data.workspaceId)}/create`, data.csrf, data.body),
  )

export type WorkspaceInvitationCheckResult = { email: string; available: boolean }

// FORM-08: advisory peek only — creates, expires, and audits nothing on the
// Go side. Any non-OK response degrades to available so the client never
// blocks on a peek failure; submit-time validation stays authoritative.
export const checkWorkspaceInvitation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; email: string; replaceInvitationId?: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<{ available: boolean }> => {
    const response = await privateUIFetch({
      path: `${invitationsPath(data.workspaceId)}/check`,
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ email: data.email, ...(data.replaceInvitationId ? { replaceInvitationId: data.replaceInvitationId } : {}) }),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { available: true }
    const result = (await response.json().catch(() => null)) as WorkspaceInvitationCheckResult | null
    return { available: result?.available !== false }
  })

export const resendWorkspaceInvitation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; invitationId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceInvitationOutcome> =>
    invitationPost(`${invitationsPath(data.workspaceId)}/resend`, data.csrf, { invitationId: data.invitationId }),
  )

export const revokeWorkspaceInvitation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; invitationId: string; confirm: boolean; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceInvitationOutcome> =>
    invitationPost(`${invitationsPath(data.workspaceId)}/revoke`, data.csrf, {
      invitationId: data.invitationId,
      confirm: data.confirm,
    }),
  )
