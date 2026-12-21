import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import type { PostSelectView, Problem, UpdateWorkspaceEmailSettingsRequest, WorkspaceEmailSettings } from './private-ui-types'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceEmailLoadResult = PostSelectView<{ email: WorkspaceEmailSettings; csrf: string | null }>

export const loadWorkspaceEmailSettings = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceEmailLoadResult> => {
    const result = await loadAuthedGet<WorkspaceEmailSettings>(
      context,
      {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/email`,
        deniedStatuses: [403],
        errorMessage: 'Unable to load workspace email settings',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', email: result.data, csrf: context.csrfCookie }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type WorkspaceEmailSettingsView = PostSelectView<{ email: WorkspaceEmailSettings; csrf: string | null }>

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only; key/input hold no session/CSRF/token values.
export function workspaceEmailSettingsOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-email-settings', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceEmailSettings({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceEmailSettingsView =>
      result.status === 'ok'
        ? { status: 'ok', email: result.email, csrf: result.csrf }
        : result,
  })
}

export type UpdateWorkspaceEmailResult = { status: number; email: WorkspaceEmailSettings | null; problem: Problem | null }

export const updateWorkspaceEmailSettings = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: UpdateWorkspaceEmailSettingsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<UpdateWorkspaceEmailResult> => {
    const { workspaceId, csrf, ...body } = data
    const outcome = await mutateAuthed<WorkspaceEmailSettings>(
      context,
      { path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/email`, method: 'PATCH', csrf, body },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, email: outcome.result, problem: outcome.problem }
  })

export const updateWorkspaceEmailOperationalApproval = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; csrf: string; action: 'approve' | 'withdraw'; lawfulBasis?: string; expectedRevision: number }) => input)
  .handler(async ({ data, context }): Promise<UpdateWorkspaceEmailResult> => {
    const { workspaceId, csrf, action, lawfulBasis, expectedRevision } = data
    const outcome = await mutateAuthed<WorkspaceEmailSettings>(
      context,
      {
        path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/email/operational-approval`,
        method: 'PATCH',
        csrf,
        body: { action, lawfulBasis: lawfulBasis ?? '', expectedRevision },
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, email: outcome.result, problem: outcome.problem }
  })
