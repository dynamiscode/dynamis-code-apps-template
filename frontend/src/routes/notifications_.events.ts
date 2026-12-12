import { createFileRoute } from '@tanstack/react-router'
import { proxyEvents } from '../server/events'

export const Route = createFileRoute('/notifications_/events')({
  server: {
    handlers: {
      GET: ({ request }) => proxyEvents(request, '/_internal/ui/v1/notifications/events'),
    },
  },
})
