import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  CancelWorkspaceDeletionResult,
  DeleteWorkspaceResult,
  Problem,
  ScheduleWorkspaceDeletionResult,
  WorkspaceDeletionPreview,
} from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceDeletionLoadResult =
  | { status: 'ok'; preview: WorkspaceDeletionPreview; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'blocked' }

export const loadWorkspaceDeletion = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<WorkspaceDeletionLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/deletion`,
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (response.status === 409) {
      const problem = await readProblem(response)
      if (problem?.code === 'workspace-deletion-root') return { status: 'blocked' }
      throw new Error(problem?.detail ?? 'Unable to load workspace deletion')
    }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load workspace deletion')
    }
    return {
      status: 'ok',
      preview: (await response.json()) as WorkspaceDeletionPreview,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type WorkspaceDeletionOutcome<T> =
  | { status: number; result: T | null; problem: Problem | null }

async function deletionPost<T>(
  path: string,
  csrf: string,
  body: string | undefined,
): Promise<WorkspaceDeletionOutcome<T>> {
  setResponseHeader('Cache-Control', 'private, no-store')
  const response = await privateUIFetch({
    path,
    method: 'POST',
    session: getCookies()[sessionCookieName],
    csrf,
    origin: getRequestHeader('origin'),
    requestId: getRequestHeader('x-request-id'),
    body,
  })
  if (response.status === 401) clearSessionCookies()
  if (!response.ok) return { status: response.status, result: null, problem: (await readProblem(response)) ?? null }
  const result = (await response.json()) as T
  return { status: response.status, result, problem: null }
}

export const deleteWorkspace = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; confirm: boolean; consequenceToken: string; csrf: string }) => input)
  .handler(
    async ({ data }): Promise<WorkspaceDeletionOutcome<DeleteWorkspaceResult>> =>
      deletionPost<DeleteWorkspaceResult>(
        `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/deletion/delete`,
        data.csrf,
        JSON.stringify({ confirm: data.confirm, consequenceToken: data.consequenceToken }),
      ),
  )

export const scheduleWorkspaceDeletion = createServerFn({ method: 'POST' })
  .validator(
    (input: { workspaceId: number; confirm: boolean; consequenceToken: string; at: string; csrf: string }) => input,
  )
  .handler(
    async ({ data }): Promise<WorkspaceDeletionOutcome<ScheduleWorkspaceDeletionResult>> =>
      deletionPost<ScheduleWorkspaceDeletionResult>(
        `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/deletion/schedule`,
        data.csrf,
        JSON.stringify({ confirm: data.confirm, consequenceToken: data.consequenceToken, at: data.at }),
      ),
  )

export const cancelWorkspaceDeletion = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; csrf: string }) => input)
  .handler(
    async ({ data }): Promise<WorkspaceDeletionOutcome<CancelWorkspaceDeletionResult>> =>
      deletionPost<CancelWorkspaceDeletionResult>(
        `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/deletion/cancel`,
        data.csrf,
        undefined,
      ),
  )
