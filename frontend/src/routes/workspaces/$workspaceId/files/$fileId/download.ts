import { createFileRoute } from '@tanstack/react-router'
import { getCookies, getRequestHeader } from '@tanstack/react-start/server'
import { privateUIFetch, sessionCookieName } from '../../../../../server/private-ui'

export const Route = createFileRoute('/workspaces/$workspaceId/files/$fileId/download')({
  server: { handlers: { GET: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return new Response(null, { status: 400, headers: { 'Cache-Control': 'private, no-store' } })
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${workspaceId}/files/${encodeURIComponent(params.fileId)}/content`,
      method: 'GET', session: getCookies()[sessionCookieName], requestId: getRequestHeader('x-request-id'),
    })
    const headers = new Headers({ 'Cache-Control': 'private, no-store' })
    for (const name of ['content-type', 'content-disposition', 'content-length']) {
      const value = response.headers.get(name)
      if (value) headers.set(name, value)
    }
    return new Response(response.body, { status: response.status, headers })
  } } },
})
