import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  DisableWorkspaceAISettingsRequest,
  EnableWorkspaceAISettingsRequest,
  Problem,
  SaveWorkspaceAISettingsRequest,
  UpdateWorkspaceAISkillsRequest,
  WorkspaceAISettings,
  WorkspaceAISkills,
} from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceAISettingsLoadResult =
  | { status: 'ok'; settings: WorkspaceAISettings; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const settingsPath = (workspaceId: number) => `/_internal/ui/v1/workspaces/${workspaceId}/settings/ai`

export const loadWorkspaceAISettings = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<WorkspaceAISettingsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: settingsPath(data.workspaceId),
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
      throw new Error(problem?.detail ?? 'Unable to load workspace AI settings')
    }
    return { status: 'ok', settings: (await response.json()) as WorkspaceAISettings, csrf: cookies[csrfCookieName] ?? null }
  })

export type WorkspaceAIMutationResult = { status: number; settings: WorkspaceAISettings | null; problem: Problem | null }

async function mutateAI(workspaceId: number, path: string, method: 'PATCH' | 'POST', csrf: string, body: object): Promise<WorkspaceAIMutationResult> {
  setResponseHeader('Cache-Control', 'private, no-store')
  const response = await privateUIFetch({
    path,
    method,
    session: getCookies()[sessionCookieName],
    csrf,
    origin: getRequestHeader('origin'),
    requestId: getRequestHeader('x-request-id'),
    body: JSON.stringify(body),
  })
  if (response.status === 401) clearSessionCookies()
  if (!response.ok) return { status: response.status, settings: null, problem: (await readProblem(response)) ?? null }
  return { status: response.status, settings: (await response.json()) as WorkspaceAISettings, problem: null }
}

export const saveWorkspaceAISettings = createServerFn({ method: 'POST' })
  .validator((input: SaveWorkspaceAISettingsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceAIMutationResult> => {
    const { workspaceId, csrf, ...body } = data
    return mutateAI(workspaceId, settingsPath(workspaceId), 'PATCH', csrf, body)
  })

export const enableWorkspaceAISettings = createServerFn({ method: 'POST' })
  .validator((input: EnableWorkspaceAISettingsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceAIMutationResult> => {
    return mutateAI(data.workspaceId, `${settingsPath(data.workspaceId)}/enable`, 'POST', data.csrf, { revision: data.revision })
  })

export const disableWorkspaceAISettings = createServerFn({ method: 'POST' })
  .validator((input: DisableWorkspaceAISettingsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceAIMutationResult> => {
    return mutateAI(data.workspaceId, `${settingsPath(data.workspaceId)}/disable`, 'POST', data.csrf, { revision: data.revision, confirmed: data.confirmed })
  })


export type WorkspaceAISkillsLoadResult =
  | { status: 'ok'; skills: WorkspaceAISkills; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

export const loadWorkspaceAISkills = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<WorkspaceAISkillsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: `${settingsPath(data.workspaceId)}/skills`,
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
      throw new Error(problem?.detail ?? 'Unable to load workspace AI skills')
    }
    return { status: 'ok', skills: (await response.json()) as WorkspaceAISkills, csrf: cookies[csrfCookieName] ?? null }
  })

export type WorkspaceAISkillsMutationResult = { status: number; skills: WorkspaceAISkills | null; problem: Problem | null }

export const updateWorkspaceAISkills = createServerFn({ method: 'POST' })
  .validator((input: UpdateWorkspaceAISkillsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceAISkillsMutationResult> => {
    const { workspaceId, csrf, ...body } = data
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `${settingsPath(workspaceId)}/skills`,
      method: 'PATCH',
      session: getCookies()[sessionCookieName],
      csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, skills: null, problem: (await readProblem(response)) ?? null }
    return { status: response.status, skills: (await response.json()) as WorkspaceAISkills, problem: null }
  })
