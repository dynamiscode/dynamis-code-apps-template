import { queryOptions } from '@tanstack/react-query'
import { createServerFn } from '@tanstack/react-start'

import type { FileCopyContext, FileCopyResult, Problem } from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type FileCopyLoadResult =
  | { status: 'ok'; context: FileCopyContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'not-found' }

const copyPath = (workspaceId: number, fileId: string) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/files/${encodeURIComponent(fileId)}/copy`

export const loadFileCopy = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; fileId: string }) => input)
  .handler(async ({ data, context }): Promise<FileCopyLoadResult> => {
    const response = await privateUIFetch({
      path: copyPath(data.workspaceId, data.fileId),
      method: 'GET',
      session: context.session,
      requestId: context.requestId,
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
      csrf: context.csrfCookie,
    }
  })

// QUERY-07/14: shared key+fn for loader prefetch and component useQuery.
// Key carries workspaceId + fileId only; the query input holds no
// session/CSRF/token values (those stay server-side in the fn).
export type FileCopyQuery = { workspaceId: number; fileId: string }

export function fileCopyOptions(query: FileCopyQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve
    // the router-wide cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['file-copy', { workspaceId: query.workspaceId, fileId: query.fileId }] as const,
    queryFn: () => loadFileCopy({ data: query }),
  })
}

export type FileCopyOutcome =
  | { status: number; result: FileCopyResult | null; problem: Problem | null }

export const copyFile = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; fileId: string; operationId: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<FileCopyOutcome> => {
    const response = await privateUIFetch({
      path: copyPath(data.workspaceId, data.fileId),
      method: 'POST',
      session: context.session,
      csrf: data.csrf,
      origin: context.origin,
      requestId: context.requestId,
      body: JSON.stringify({ operationId: data.operationId }),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, result: null, problem: (await readProblem(response)) ?? null }
    return { status: response.status, result: (await response.json()) as FileCopyResult, problem: null }
  })
