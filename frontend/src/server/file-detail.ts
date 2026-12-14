import { queryOptions } from '@tanstack/react-query'
import { createServerFn } from '@tanstack/react-start'
import type { FileDetailContext, PostSelectView } from './private-ui-types'
import { loadAuthedGet } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type FileDetailLoadResult = PostSelectView<{ context: FileDetailContext }, 'not-found'>

const detailPath = (workspaceId: number, fileId: string) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/files/${encodeURIComponent(fileId)}`

export const loadFileDetail = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; fileId: string }) => input)
  .handler(async ({ data, context }): Promise<FileDetailLoadResult> => {
    const result = await loadAuthedGet<FileDetailContext, true>(
      context,
      {
        path: detailPath(data.workspaceId, data.fileId),
        deniedStatuses: [403],
        mapNotFound: true,
        errorMessage: 'Unable to load file',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', context: result.data }
  })

// QUERY-07/14: shared key+fn for loader prefetch and component read.
// Key carries workspaceId + fileId only; the query input holds no
// session/CSRF/token values (those stay server-side in the fn).
export type FileDetailQuery = { workspaceId: number; fileId: string }

export function fileDetailOptions(query: FileDetailQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['file-detail', { workspaceId: query.workspaceId, fileId: query.fileId }] as const,
    queryFn: () => loadFileDetail({ data: query }),
  })
}
