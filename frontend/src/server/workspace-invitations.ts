import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type {
  CreateWorkspaceInvitationRequest,
  WorkspaceInvitationItem,
  WorkspaceInvitationResult,
  WorkspaceInvitationValidationProblem,
  MutationOutcome,
  PostSelectView,
  WorkspaceInvitationsContext,
} from './private-ui-types'
import { fetchAuthed, loadPrivateGet, peekAvailable, privateMutation } from './private-ui'
import type { PrivateUIContext } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceInvitationProblem = WorkspaceInvitationValidationProblem

export type WorkspaceInvitationsLoadResult = PostSelectView<{ context: WorkspaceInvitationsContext; csrf: string | null }>

const invitationsPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/invitations`

export const loadWorkspaceInvitations = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceInvitationsLoadResult> => {
    const result = await loadPrivateGet<WorkspaceInvitationsContext>(
      () =>
        fetchAuthed(context, {
          path: invitationsPath(data.workspaceId),
          method: 'GET',
        }),
      {
        onUnauthorized: () => clearSessionCookies(),
        deniedStatuses: [403],
        errorMessage: 'Unable to load invitations',
      },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', context: result.data, csrf: context.csrfCookie }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no
// WorkspaceInvitationsContext exists for them, so none is fabricated.
export type WorkspaceInvitationsView = PostSelectView<{
  context: WorkspaceInvitationsContext
  csrf: string | null
  invitations: WorkspaceInvitationItem[]
}>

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

export type WorkspaceInvitationOutcome = MutationOutcome<WorkspaceInvitationResult, WorkspaceInvitationProblem>

async function invitationPost(
  context: PrivateUIContext,
  path: string,
  csrf: string,
  body: CreateWorkspaceInvitationRequest | { invitationId: string; confirm?: boolean },
): Promise<WorkspaceInvitationOutcome> {
  const outcome = await privateMutation<WorkspaceInvitationResult>(
    () =>
      fetchAuthed(
        context,
        { path, method: 'POST', csrf, body: JSON.stringify(body) },
      ),
    { onUnauthorized: () => clearSessionCookies() },
  )
  return { ...outcome, problem: outcome.problem as WorkspaceInvitationProblem | null }
}

export const createWorkspaceInvitation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; body: CreateWorkspaceInvitationRequest; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceInvitationOutcome> =>
    invitationPost(context, `${invitationsPath(data.workspaceId)}/create`, data.csrf, data.body),
  )

export type WorkspaceInvitationCheckResult = { email: string; available: boolean }

// FORM-08: advisory peek only — creates, expires, and audits nothing on the
// Go side. Any non-OK response degrades to available so the client never
// blocks on a peek failure; submit-time validation stays authoritative.
export const checkWorkspaceInvitation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; email: string; replaceInvitationId?: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<{ available: boolean }> =>
    peekAvailable(() =>
      fetchAuthed(
        context,
        {
          path: `${invitationsPath(data.workspaceId)}/check`,
          method: 'POST',
          csrf: data.csrf,
          body: JSON.stringify({ email: data.email, ...(data.replaceInvitationId ? { replaceInvitationId: data.replaceInvitationId } : {}) }),
        },
      ),
      clearSessionCookies,
    ),
  )

export const resendWorkspaceInvitation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; invitationId: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceInvitationOutcome> =>
    invitationPost(context, `${invitationsPath(data.workspaceId)}/resend`, data.csrf, { invitationId: data.invitationId }),
  )

export const revokeWorkspaceInvitation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; invitationId: string; confirm: boolean; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceInvitationOutcome> =>
    invitationPost(context, `${invitationsPath(data.workspaceId)}/revoke`, data.csrf, {
      invitationId: data.invitationId,
      confirm: data.confirm,
    }),
  )
