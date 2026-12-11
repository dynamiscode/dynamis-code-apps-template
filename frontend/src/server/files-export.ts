import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { FilesExportPage } from './private-ui-types'
import { clearSessionOn401, fetchAuthed, privateUIFetch, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

type ExportPage = FilesExportPage
type ExportResult = { status: 'ok'; page: ExportPage } | { status: 'signed-out' | 'denied' | 'unavailable' | 'invalid' }

export const loadFilesExport = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; page: string }) => input)
  .handler(async ({ data }): Promise<ExportResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await fetchAuthed(
      { session: getCookies()[sessionCookieName], origin: undefined, requestId: getRequestHeader('x-request-id') },
      { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/files/export?page=${encodeURIComponent(data.page)}`, method: 'GET' },
    )
    if (clearSessionOn401(response, clearSessionCookies)) return { status: 'signed-out' }
    if (response.status === 403) return { status: 'denied' }
    if (response.status === 400) return { status: 'invalid' }
    if (!response.ok) return { status: 'unavailable' }
    return { status: 'ok', page: (await response.json()) as ExportPage }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type FilesExportView = ExportResult

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key/input carry workspaceId + page identity only; no
// session/token values.
export function filesExportOptions(query: { workspaceId: number; page: string }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['files-export', { workspaceId: query.workspaceId, page: query.page }] as const,
    queryFn: () => loadFilesExport({ data: query }),
    select: (result): FilesExportView =>
      result.status === 'ok' ? { status: 'ok', page: result.page } : result,
  })
}

export const fetchExportFile = createServerOnlyFn(async (workspaceId: number, fileId: string): Promise<Response> => {
  // Direct privateUIFetch (not fetchAuthed): streamed download Response passes through raw to the client.
  const response = await privateUIFetch({
    path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/files/export/${encodeURIComponent(fileId)}/download`,
    method: 'GET', session: getCookies()[sessionCookieName], requestId: getRequestHeader('x-request-id'),
  })
  clearSessionOn401(response, clearSessionCookies)
  const headers = new Headers({ 'Cache-Control': 'private, no-store' })
  if (response.ok) for (const name of ['Content-Type', 'Content-Disposition', 'Content-Length']) {
    const value = response.headers.get(name)
    if (value) headers.set(name, value)
  }
  return new Response(response.ok ? response.body : null, { status: response.status, headers })
})
