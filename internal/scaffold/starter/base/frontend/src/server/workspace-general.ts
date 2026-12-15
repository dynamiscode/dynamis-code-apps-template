import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { Problem, UpdateWorkspaceGeneralSettingsRequest, UpdateWorkspaceNotificationPreferenceRequest, UpdateWorkspaceTerminologyRequest, WorkspaceGeneralSettings } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceGeneralLoadResult =
  | { status: 'ok'; general: WorkspaceGeneralSettings; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

export const loadWorkspaceGeneralSettings = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<WorkspaceGeneralLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/general`,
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
      throw new Error(problem?.detail ?? 'Unable to load workspace general settings')
    }
    return {
      status: 'ok',
      general: (await response.json()) as WorkspaceGeneralSettings,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type UpdateWorkspaceGeneralResult = { status: number; general: WorkspaceGeneralSettings | null; problem: Problem | null }

async function patchGeneral(path: string, body: UpdateWorkspaceGeneralSettingsRequest | UpdateWorkspaceNotificationPreferenceRequest | UpdateWorkspaceTerminologyRequest, csrf: string): Promise<UpdateWorkspaceGeneralResult> {
  setResponseHeader('Cache-Control', 'private, no-store')
  const response = await privateUIFetch({
    path,
    method: 'PATCH',
    session: getCookies()[sessionCookieName],
    csrf,
    origin: getRequestHeader('origin'),
    requestId: getRequestHeader('x-request-id'),
    body: JSON.stringify(body),
  })
  if (response.status === 401) clearSessionCookies()
  if (!response.ok) return { status: response.status, general: null, problem: (await readProblem(response)) ?? null }
  return { status: response.status, general: (await response.json()) as WorkspaceGeneralSettings, problem: null }
}

export const updateWorkspaceGeneralSettings = createServerFn({ method: 'POST' })
  .validator((input: UpdateWorkspaceGeneralSettingsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<UpdateWorkspaceGeneralResult> => {
    const { workspaceId, csrf, ...body } = data
    return patchGeneral(`/_internal/ui/v1/workspaces/${workspaceId}/settings/general`, body, csrf)
  })

export const updateWorkspaceGeneralNotificationPreference = createServerFn({ method: 'POST' })
  .validator((input: UpdateWorkspaceNotificationPreferenceRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<UpdateWorkspaceGeneralResult> => {
    const { workspaceId, csrf, ...body } = data
    return patchGeneral(`/_internal/ui/v1/workspaces/${workspaceId}/settings/general/notification-preferences`, body, csrf)
  })

export const updateWorkspaceGeneralTerminology = createServerFn({ method: 'POST' })
  .validator((input: UpdateWorkspaceTerminologyRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<UpdateWorkspaceGeneralResult> => {
    const { workspaceId, csrf, ...body } = data
    return patchGeneral(`/_internal/ui/v1/workspaces/${workspaceId}/settings/general/terminology`, body, csrf)
  })
