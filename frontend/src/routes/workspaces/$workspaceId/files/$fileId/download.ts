import { createFileRoute } from '@tanstack/react-router'
import { privateUIFetch } from '../../../../../server/private-ui'
import { requestSessionMiddleware } from '../../../../../server/middleware'

export const Route = createFileRoute('/workspaces/$workspaceId/files/$fileId/download')({
  server: { middleware: [requestSessionMiddleware], handlers: { GET: async ({ params, context, request }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return new Response(null, { status: 400, headers: { 'Cache-Control': 'private, no-store' } })
    const preview = new URL(request.url).searchParams.get('preview') === '1' ? '?preview=1' : ''
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${workspaceId}/files/${encodeURIComponent(params.fileId)}/content${preview}`,
      method: 'GET', session: context.session, requestId: context.requestId,
    })
    const headers = new Headers({ 'Cache-Control': 'private, no-store' })
    for (const name of ['content-type', 'content-disposition', 'content-length', 'content-security-policy', 'x-content-type-options']) {
      const value = response.headers.get(name)
      if (value) headers.set(name, value)
    }
    return new Response(response.body, { status: response.status, headers })
  } } },
})
