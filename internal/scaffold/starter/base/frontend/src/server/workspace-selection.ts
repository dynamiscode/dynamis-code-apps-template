import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { CreateWorkspaceRequest, CreateWorkspaceResponse } from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type CreateWorkspaceInput = CreateWorkspaceRequest & { csrf: string }

export type CreateWorkspaceResult =
  | { status: 'ok'; workspaceId: string }
  | { status: 'error'; detail: string }

export const createWorkspace = createServerFn({ method: 'POST' })
  .validator((input: CreateWorkspaceInput) => input)
  .handler(async ({ data }): Promise<CreateWorkspaceResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const { csrf, ...body } = data
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/workspaces',
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) {
      const problem = await readProblem(response)
      return { status: 'error', detail: problem?.detail ?? 'Unable to create the workspace. Please try again.' }
    }
    const created = (await response.json()) as CreateWorkspaceResponse
    return { status: 'ok', workspaceId: String(created.workspaceId) }
  })
