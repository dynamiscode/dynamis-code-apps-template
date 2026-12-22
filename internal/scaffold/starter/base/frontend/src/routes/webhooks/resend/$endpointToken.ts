import { createFileRoute } from '@tanstack/react-router'
import { forwardResendWebhook } from '../../../server/resend-webhook'

export const Route = createFileRoute('/webhooks/resend/$endpointToken')({
  server: {
    handlers: {
      POST: ({ request, params }) => forwardResendWebhook(request, params.endpointToken),
    },
  },
})
