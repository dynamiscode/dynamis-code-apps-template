import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { FilesListContext, FileVersionUploadResult, Problem } from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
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
      session: getCookies()['__Host-session'],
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
      csrf: getCookies()['__Host-csrf'] ?? null,
    }
  })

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
      session: getCookies()['__Host-session'],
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

// Go authorizes and streams the body; the BFF forwards the stream back
// without buffering it into memory on the server.
export const downloadFile = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; fileId: string }) => input)
  .handler(async ({ data }): Promise<Response> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `${filesPath(data.workspaceId)}/${encodeURIComponent(data.fileId)}/content`,
      method: 'GET',
      session: getCookies()['__Host-session'],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) clearSessionCookies()
    const headers = new Headers()
    for (const name of ['content-type', 'content-disposition', 'content-length']) {
      const value = response.headers.get(name)
      if (value) headers.set(name, value)
    }
    headers.set('Cache-Control', 'private, no-store')
    return new Response(response.body, { status: response.status, headers })
  })
