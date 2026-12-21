import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { CancelWorkspaceDeletionResult, DeleteWorkspaceResult, MutationOutcome, PostSelectView, ScheduleWorkspaceDeletionResult, WorkspaceDeletionPreview } from './private-ui-types'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import type { PrivateUIContext } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceDeletionLoadResult = PostSelectView<{ preview: WorkspaceDeletionPreview; csrf: string | null }, 'blocked'>

export const loadWorkspaceDeletion = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceDeletionLoadResult> => {
    const result = await loadAuthedGet<WorkspaceDeletionPreview, false, { status: 'blocked' }>(
      context,
      {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/deletion`,
        deniedStatuses: [403],
        mapStatus: (status, problem) =>
          status === 409 && problem?.code === 'workspace-deletion-root' ? { status: 'blocked' } : null,
        errorMessage: 'Unable to load workspace deletion',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', preview: result.data, csrf: context.csrfCookie }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type WorkspaceDeletionView = PostSelectView<{ preview: WorkspaceDeletionPreview; csrf: string | null }, 'blocked'>

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only: verified loader input is
// { workspaceId } with no validateSearch/filters/page, so no filter or
// page identity exists to add. Key holds no session/CSRF/token values.
export function workspaceDeletionOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-deletion', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceDeletion({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceDeletionView =>
      result.status === 'ok'
        ? { status: 'ok', preview: result.preview, csrf: result.csrf }
        : result,
  })
}

export type WorkspaceDeletionOutcome<T> = MutationOutcome<T>

async function deletionPost<T>(
  context: PrivateUIContext,
  path: string,
  csrf: string,
  body: string | undefined,
): Promise<WorkspaceDeletionOutcome<T>> {
  return mutateAuthed<T>(context, { path, csrf, body }, { onUnauthorized: () => clearSessionCookies() })
}

export const deleteWorkspace = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; confirm: boolean; consequenceToken: string; csrf: string }) => input)
  .handler(
    async ({ data, context }): Promise<WorkspaceDeletionOutcome<DeleteWorkspaceResult>> =>
      deletionPost<DeleteWorkspaceResult>(context,
        `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/deletion/delete`,
        data.csrf,
        JSON.stringify({ confirm: data.confirm, consequenceToken: data.consequenceToken }),
      ),
  )

export const scheduleWorkspaceDeletion = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: { workspaceId: number; confirm: boolean; consequenceToken: string; at: string; csrf: string }) => input,
  )
  .handler(
    async ({ data, context }): Promise<WorkspaceDeletionOutcome<ScheduleWorkspaceDeletionResult>> =>
      deletionPost<ScheduleWorkspaceDeletionResult>(context,
        `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/deletion/schedule`,
        data.csrf,
        JSON.stringify({ confirm: data.confirm, consequenceToken: data.consequenceToken, at: data.at }),
      ),
  )

export const cancelWorkspaceDeletion = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; csrf: string }) => input)
  .handler(
    async ({ data, context }): Promise<WorkspaceDeletionOutcome<CancelWorkspaceDeletionResult>> =>
      deletionPost<CancelWorkspaceDeletionResult>(context,
        `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/deletion/cancel`,
        data.csrf,
        undefined,
      ),
  )
