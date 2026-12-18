import { createFileRoute } from '@tanstack/react-router'
import { forwardStripeWebhook } from '../../../server/stripe-webhook'

export const Route = createFileRoute('/webhooks/stripe/$endpointToken')({
  server: {
    handlers: {
      POST: ({ request, params }) => forwardStripeWebhook(request, params.endpointToken),
    },
  },
})
