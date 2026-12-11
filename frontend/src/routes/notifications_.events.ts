import { createFileRoute } from '@tanstack/react-router'
import { proxyEvents } from '../server/events'
import { requestSessionMiddleware } from '../server/middleware'

export const Route = createFileRoute('/notifications_/events')({
  server: {
    middleware: [requestSessionMiddleware],
    handlers: {
      GET: ({ request }) => proxyEvents(request, '/_internal/ui/v1/notifications/events'),
    },
  },
})
