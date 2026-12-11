import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { FileItem, FilesListContext, FileVersionUploadResult, Problem } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type FilesLoadResult =
  | { status: 'ok'; context: FilesListContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'not-found' }

export type FilesQuery = {
  workspaceId: number
  q?: string
  mime?: string
  min_size?: number
  max_size?: number
  sort?: string
  match?: string
  page?: number
  limit?: number
}

const filesPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/files`

export const loadFiles = createServerFn({ method: 'GET' })
  .validator((input: FilesQuery) => input)
  .handler(async ({ data }): Promise<FilesLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const params = new URLSearchParams()
    if (data.q) params.set('q', data.q)
    if (data.mime) params.set('mime', data.mime)
    if (data.min_size !== undefined) params.set('min_size', String(data.min_size))
    if (data.max_size !== undefined) params.set('max_size', String(data.max_size))
    if (data.sort) params.set('sort', data.sort)
    if (data.match) params.set('match', data.match)
    if (data.page) params.set('page', String(data.page))
    if (data.limit) params.set('limit', String(data.limit))
    const suffix = params.toString() ? `?${params.toString()}` : ''
    const response = await privateUIFetch({
      path: `${filesPath(data.workspaceId)}${suffix}`,
      method: 'GET',
      session: getCookies()[sessionCookieName],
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
      throw new Error(problem?.detail ?? 'Unable to load files')
    }
    return {
      status: 'ok',
      context: (await response.json()) as FilesListContext,
      csrf: getCookies()[csrfCookieName] ?? null,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied/not-found stay bare discriminants: no
// FilesListContext exists for them, so none is fabricated; guards above
// each use stay as they were.
export type FilesView =
  | {
      status: 'ok'
      context: FilesListContext
      csrf: string | null
      files: FileItem[]
      total: number
      page: number
      limit: number
    }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'not-found' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId + validated list identity only; the query
// input holds no session/CSRF/token values (those stay server-side in the fn).
export function workspaceFilesOptions(query: FilesQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: [
      'workspace-files',
      {
        workspaceId: query.workspaceId,
        q: query.q,
        mime: query.mime,
        min_size: query.min_size,
        max_size: query.max_size,
        sort: query.sort,
        match: query.match,
        page: query.page,
        limit: query.limit,
      },
    ] as const,
    queryFn: () => loadFiles({ data: query }),
    select: (result): FilesView =>
      result.status === 'ok'
        ? {
            status: 'ok',
            context: result.context,
            csrf: result.csrf,
            files: result.context.files,
            total: result.context.total,
            page: result.context.page,
            limit: result.context.limit,
          }
        : result,
  })
}

export type FileUploadOutcome =
  { status: number; result: FileVersionUploadResult | null; problem: Problem | null }

export const uploadFile = createServerFn({ method: 'POST' })
  .validator((input: FormData) => input)
  .handler(async ({ data }): Promise<FileUploadOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const workspaceId = String(data.get('workspaceId') ?? '')
    const csrf = String(data.get('csrf') ?? '')
    data.delete('workspaceId')
    data.delete('csrf')
    const response = await privateUIFetch({
      path: filesPath(Number(workspaceId)),
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: data,
      rawBody: true,
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, result: null, problem: (await readProblem(response)) ?? null }
    return { status: response.status, result: (await response.json()) as FileVersionUploadResult, problem: null }
  })
