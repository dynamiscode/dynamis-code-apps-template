import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { FileCopyContext, FileCopyResult, Problem } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type FileCopyLoadResult =
  | { status: 'ok'; context: FileCopyContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'not-found' }

const copyPath = (workspaceId: number, fileId: string) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/files/${encodeURIComponent(fileId)}/copy`

export const loadFileCopy = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; fileId: string }) => input)
  .handler(async ({ data }): Promise<FileCopyLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: copyPath(data.workspaceId, data.fileId),
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (response.status === 404) return { status: 'not-found' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load the file copy')
    }
    return {
      status: 'ok',
      context: (await response.json()) as FileCopyContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type FileCopyOutcome =
  | { status: number; result: FileCopyResult | null; problem: Problem | null }

export const copyFile = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; fileId: string; operationId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<FileCopyOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: copyPath(data.workspaceId, data.fileId),
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ operationId: data.operationId }),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, result: null, problem: (await readProblem(response)) ?? null }
    return { status: response.status, result: (await response.json()) as FileCopyResult, problem: null }
  })
