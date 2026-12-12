import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  CreateWorkspaceInvitationRequest,
  WorkspaceInvitationResult,
  WorkspaceInvitationValidationProblem,
  WorkspaceInvitationsContext,
} from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceInvitationProblem = WorkspaceInvitationValidationProblem

export type WorkspaceInvitationsLoadResult =
  | { status: 'ok'; context: WorkspaceInvitationsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const invitationsPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/invitations`

export const loadWorkspaceInvitations = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<WorkspaceInvitationsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: invitationsPath(data.workspaceId),
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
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
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type WorkspaceInvitationOutcome =
  | { status: number; result: WorkspaceInvitationResult | null; problem: WorkspaceInvitationProblem | null }

async function invitationPost(
  path: string,
  csrf: string,
  body: CreateWorkspaceInvitationRequest | { invitationId: string; confirm?: boolean },
): Promise<WorkspaceInvitationOutcome> {
  setResponseHeader('Cache-Control', 'private, no-store')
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

export const createWorkspaceInvitation = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: CreateWorkspaceInvitationRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceInvitationOutcome> =>
    invitationPost(`${invitationsPath(data.workspaceId)}/create`, data.csrf, data.body),
  )

export const resendWorkspaceInvitation = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; invitationId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceInvitationOutcome> =>
    invitationPost(`${invitationsPath(data.workspaceId)}/resend`, data.csrf, { invitationId: data.invitationId }),
  )

export const revokeWorkspaceInvitation = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; invitationId: string; confirm: boolean; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceInvitationOutcome> =>
    invitationPost(`${invitationsPath(data.workspaceId)}/revoke`, data.csrf, {
      invitationId: data.invitationId,
      confirm: data.confirm,
    }),
  )
