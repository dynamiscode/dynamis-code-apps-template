import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { WebhookDeliveriesContext } from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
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

// QUERY-07/14: shared key+fn for loader prefetch and component useQuery.
// Server identity is workspaceId + webhookId only: loader input has no
// validateSearch/filters/page, so no filter or page identity exists to
// add. Key holds no session/CSRF/token values.
export function webhookDeliveriesOptions(query: WebhookDeliveriesQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['webhook-deliveries', { workspaceId: query.workspaceId, webhookId: query.webhookId }] as const,
    queryFn: () => loadWebhookDeliveries({ data: query }),
  })
}

export const loadWebhookDeliveries = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: WebhookDeliveriesQuery) => input)
  .handler(async ({ data, context }): Promise<WebhookDeliveriesLoadResult> => {
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/webhooks/${encodeURIComponent(data.webhookId)}/deliveries`,
      method: 'GET',
      session: context.session,
      requestId: context.requestId,
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (response.status === 404) return { status: 'not-found' }
    if (response.status === 400) return { status: 'invalid' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load webhook deliveries')
    }
    return {
      status: 'ok',
      context: (await response.json()) as WebhookDeliveriesContext,
    }
  })
