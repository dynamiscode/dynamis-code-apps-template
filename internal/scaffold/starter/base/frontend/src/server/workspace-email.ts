import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { Problem, UpdateWorkspaceEmailSettingsRequest, WorkspaceEmailSettings } from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceEmailLoadResult =
  | { status: 'ok'; email: WorkspaceEmailSettings; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

export const loadWorkspaceEmailSettings = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<WorkspaceEmailLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/email`,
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
      throw new Error(problem?.detail ?? 'Unable to load workspace email settings')
    }
    return {
      status: 'ok',
      email: (await response.json()) as WorkspaceEmailSettings,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type UpdateWorkspaceEmailResult = { status: number; email: WorkspaceEmailSettings | null; problem: Problem | null }

export const updateWorkspaceEmailSettings = createServerFn({ method: 'POST' })
  .validator((input: UpdateWorkspaceEmailSettingsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<UpdateWorkspaceEmailResult> => {
    const { workspaceId, csrf, ...body } = data
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/email`,
      method: 'PATCH',
      session: getCookies()[sessionCookieName],
      csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, email: null, problem: (await readProblem(response)) ?? null }
    return { status: response.status, email: (await response.json()) as WorkspaceEmailSettings, problem: null }
  })

export const updateWorkspaceEmailOperationalApproval = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; csrf: string; action: 'approve' | 'withdraw'; lawfulBasis?: string; expectedRevision: number }) => input)
  .handler(async ({ data }): Promise<UpdateWorkspaceEmailResult> => {
    const { workspaceId, csrf, action, lawfulBasis, expectedRevision } = data
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/email/operational-approval`,
      method: 'PATCH',
      session: getCookies()[sessionCookieName],
      csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ action, lawfulBasis: lawfulBasis ?? '', expectedRevision }),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, email: null, problem: (await readProblem(response)) ?? null }
    return { status: response.status, email: (await response.json()) as WorkspaceEmailSettings, problem: null }
  })
