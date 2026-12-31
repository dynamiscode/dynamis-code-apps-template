import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import { clearSessionCookies } from './session'
import type { components } from './private-ui-schema'

export type AssignmentContext = components['schemas']['RoleAssignmentContext']
export type AssignmentRequest = components['schemas']['RoleAssignmentRequest']
export type AssignmentReview = components['schemas']['RoleAssignmentReview']
type Confirmation = components['schemas']['RoleAssignmentConfirmation']
type Scope = { workspaceId: number; csrf: string }

const roles = (workspaceId: number) => `/_internal/ui/v1/workspaces/${workspaceId}/settings/roles`

export const inspectAssignments = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; roleId: string }) => input)
  .handler(async ({ data, context }) => {
    const result = await loadAuthedGet<AssignmentContext, true>(context, {
      path: `${roles(data.workspaceId)}/${encodeURIComponent(data.roleId)}/assignments`,
      deniedStatuses: [403], mapNotFound: true, errorMessage: 'Unable to load assignments',
    }, { onUnauthorized: () => clearSessionCookies() })
    if (result.status !== 'ok') return result
    return { status: 'ok' as const, view: result.data, csrf: context.csrfCookie }
  })

export const previewAssignment = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Scope & AssignmentRequest) => input)
  .handler(async ({ data, context }) => {
    const { workspaceId, csrf, ...body } = data
    const { status, result } = await mutateAuthed<AssignmentReview>(context, {
      path: `${roles(workspaceId)}/assignments/preview`, csrf, body,
    }, { onUnauthorized: () => clearSessionCookies() })
    return { status, result }
  })

export const applyAssignment = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: Scope & Confirmation) => input)
  .handler(async ({ data, context }) => {
    const { workspaceId, csrf, ...body } = data
    const { status, result } = await mutateAuthed<components['schemas']['RoleDetailApplyResult']>(context, {
      path: `${roles(workspaceId)}/assignments/apply`, csrf, body,
    }, { onUnauthorized: () => clearSessionCookies() })
    return { status, saved: status === 200 && result?.saved === true }
  })
