import { createFileRoute } from '@tanstack/react-router'
import { proxyEvents } from '../../../server/events'

export const Route = createFileRoute('/workspaces/$workspaceId/clients_/events')({
  server: {
    handlers: {
      GET: ({ request, params }) => proxyEvents(request, `/_internal/ui/v1/workspaces/${encodeURIComponent(params.workspaceId)}/clients/events`),
    },
  },
})
