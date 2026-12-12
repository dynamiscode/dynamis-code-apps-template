import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { ManagementPresetsContext } from './private-ui-types'
import { privateUIFetch, readProblem, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type ManagementPresetsLoadResult =
  | { status: 'ok'; presets: ManagementPresetsContext }
  | { status: 'signed-out' }
  | { status: 'denied' }

export const loadManagementPresets = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; preset?: string }) => input)
  .handler(async ({ data }): Promise<ManagementPresetsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const ref = data.preset ? `?preset=${encodeURIComponent(data.preset)}` : ''
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/managed-workspaces/presets${ref}`,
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
      throw new Error(problem?.detail ?? 'Unable to load management presets')
    }
    return { status: 'ok', presets: (await response.json()) as ManagementPresetsContext }
  })
