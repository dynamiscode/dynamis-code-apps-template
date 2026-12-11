import { createFileRoute } from '@tanstack/react-router'
import { proxyEvents } from '../../../server/events'
import { requestSessionMiddleware } from '../../../server/middleware'

export const Route = createFileRoute('/workspaces/$workspaceId/clients_/events')({
  server: {
    middleware: [requestSessionMiddleware],
    handlers: {
      GET: ({ request, params }) => proxyEvents(request, `/_internal/ui/v1/workspaces/${encodeURIComponent(params.workspaceId)}/clients/events`),
    },
  },
})
