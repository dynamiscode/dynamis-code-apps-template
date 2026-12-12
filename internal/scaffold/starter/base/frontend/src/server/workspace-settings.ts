import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { WorkspaceSettingsLanding } from './private-ui-types'
import { privateUIFetch, readProblem, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceSettingsLoadResult =
  | { status: 'ok'; landing: WorkspaceSettingsLanding }
  | { status: 'signed-out' }
  | { status: 'denied' }

export const loadWorkspaceSettings = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<WorkspaceSettingsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings`,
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
      throw new Error(problem?.detail ?? 'Unable to load workspace settings')
    }
    return { status: 'ok', landing: (await response.json()) as WorkspaceSettingsLanding }
  })
