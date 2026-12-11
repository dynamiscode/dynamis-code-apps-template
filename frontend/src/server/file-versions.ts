import { queryOptions } from '@tanstack/react-query'
import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { FileVersionsContext, FileVersionUploadResult, Problem } from './private-ui-types'
import { clearSessionOn401, fetchAuthed, loadAuthedGet, privateMutation, privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type FileVersionsLoadResult =
  | { status: 'ok'; context: FileVersionsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'not-found' }

const versionsPath = (workspaceId: number, fileId: string) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/files/${encodeURIComponent(fileId)}/versions`

export const loadFileVersions = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; fileId: string }) => input)
  .handler(async ({ data }): Promise<FileVersionsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const result = await loadAuthedGet<FileVersionsContext, true>(
      {
        session: cookies[sessionCookieName],
        origin: getRequestHeader('origin'),
        requestId: getRequestHeader('x-request-id'),
      },
      {
        path: versionsPath(data.workspaceId, data.fileId),
        deniedStatuses: [403],
        mapNotFound: true,
        errorMessage: 'Unable to load file versions',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return {
      status: 'ok',
      context: result.data,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

// QUERY-07/14: shared key+fn for loader prefetch and component useQuery.
// Key carries workspaceId + fileId only; the query input holds no
// session/CSRF/token values (those stay server-side in the fn).
export type FileVersionsQuery = { workspaceId: number; fileId: string }

export function fileVersionsOptions(query: FileVersionsQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['file-versions', { workspaceId: query.workspaceId, fileId: query.fileId }] as const,
    queryFn: () => loadFileVersions({ data: query }),
  })
}

export type FileVersionUploadOutcome =
  { status: number; result: FileVersionUploadResult | null; problem: Problem | null }

export const uploadFileVersion = createServerFn({ method: 'POST' })
  .validator((input: FormData) => input)
  .handler(async ({ data }): Promise<FileVersionUploadOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const workspaceId = String(data.get('workspaceId') ?? '')
    const fileId = String(data.get('fileId') ?? '')
    const csrf = String(data.get('csrf') ?? '')
    data.delete('workspaceId')
    data.delete('fileId')
    data.delete('csrf')
    // Raw multipart body: fetchAuthed has no rawBody/FormData path, keep privateUIFetch direct.
    return privateMutation<FileVersionUploadResult>(
      () =>
        privateUIFetch({
          path: versionsPath(Number(workspaceId), fileId),
          method: 'POST',
          session: getCookies()[sessionCookieName],
          csrf,
          origin: getRequestHeader('origin'),
          requestId: getRequestHeader('x-request-id'),
          body: data,
          rawBody: true,
        }),
      { onUnauthorized: () => clearSessionCookies() },
    )
  })

// Go authorizes and streams the body; the BFF forwards the stream back
// without buffering it into memory on the server. Native route handler
// (not a serverFn) so downloads work with JavaScript disabled.
export const fetchFileVersion = createServerOnlyFn(async (workspaceId: number, fileId: string, versionFileId: string): Promise<Response> => {
  const response = await privateUIFetch({
    path: `${versionsPath(workspaceId, fileId)}/${encodeURIComponent(versionFileId)}/content`,
    method: 'GET',
    session: getCookies()[sessionCookieName],
    requestId: getRequestHeader('x-request-id'),
  })
  clearSessionOn401(response, clearSessionCookies)
  const headers = new Headers({ 'Cache-Control': 'private, no-store' })
  for (const name of ['content-type', 'content-disposition', 'content-length']) {
    const value = response.headers.get(name)
    if (value) headers.set(name, value)
  }
  return new Response(response.body, { status: response.status, headers })
})

export const cancelFileUpload = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; fileId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<{ status: number; problem: Problem | null }> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    // fetchAuthed (not mutateAuthed): OK body is never parsed here, so a
    // non-JSON/empty OK response must not throw like privateMutation would.
    const response = await fetchAuthed(
      {
        session: getCookies()[sessionCookieName],
        origin: getRequestHeader('origin'),
        requestId: getRequestHeader('x-request-id'),
      },
      {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/files/${encodeURIComponent(data.fileId)}/operation/cancel`,
        method: 'POST',
        csrf: data.csrf,
        body: {},
      },
    )
    clearSessionOn401(response, clearSessionCookies)
    if (!response.ok) return { status: response.status, problem: (await readProblem(response)) ?? null }
    return { status: response.status, problem: null }
  })

export const acknowledgeFileUpload = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; fileId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<{ status: number; problem: Problem | null }> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    // fetchAuthed (not mutateAuthed): OK body is never parsed here, so a
    // non-JSON/empty OK response must not throw like privateMutation would.
    const response = await fetchAuthed(
      {
        session: getCookies()[sessionCookieName],
        origin: getRequestHeader('origin'),
        requestId: getRequestHeader('x-request-id'),
      },
      {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/files/${encodeURIComponent(data.fileId)}/operation/acknowledge`,
        method: 'POST',
        csrf: data.csrf,
        body: {},
      },
    )
    clearSessionOn401(response, clearSessionCookies)
    if (!response.ok) return { status: response.status, problem: (await readProblem(response)) ?? null }
    return { status: response.status, problem: null }
  })
