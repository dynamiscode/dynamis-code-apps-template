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
