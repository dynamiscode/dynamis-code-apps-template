import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { WebhookDeliveriesContext } from './private-ui-types'
import { loadAuthedGet } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WebhookDeliveriesLoadResult =
  | { status: 'ok'; context: WebhookDeliveriesContext }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'not-found' }
  | { status: 'invalid' }

export type WebhookDeliveriesQuery = {
  workspaceId: number
  webhookId: string
}

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type WebhookDeliveriesView =
  | { status: 'ok'; context: WebhookDeliveriesContext }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'not-found' }
  | { status: 'invalid' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId + webhookId only: loader input has
// no validateSearch/filters/page, so no filter or page identity exists
// to add. Key holds no session/CSRF/token values.
export function webhookDeliveriesOptions(query: WebhookDeliveriesQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['webhook-deliveries', { workspaceId: query.workspaceId, webhookId: query.webhookId }] as const,
    queryFn: () => loadWebhookDeliveries({ data: query }),
    select: (result): WebhookDeliveriesView =>
      result.status === 'ok' ? { status: 'ok', context: result.context } : result,
  })
}

export const loadWebhookDeliveries = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: WebhookDeliveriesQuery) => input)
  .handler(async ({ data, context }): Promise<WebhookDeliveriesLoadResult> => {
    const result = await loadAuthedGet<
      WebhookDeliveriesContext,
      false,
      { status: 'not-found' } | { status: 'invalid' }
    >(
      context,
      {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/webhooks/${encodeURIComponent(data.webhookId)}/deliveries`,
        deniedStatuses: [403],
        mapStatus: (status) =>
          status === 404 ? { status: 'not-found' } : status === 400 ? { status: 'invalid' } : null,
        errorMessage: 'Unable to load webhook deliveries',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', context: result.data }
  })
