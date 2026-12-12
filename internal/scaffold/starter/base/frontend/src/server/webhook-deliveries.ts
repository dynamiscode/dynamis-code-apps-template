import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { WebhookDeliveriesContext } from './private-ui-types'
import { privateUIFetch, readProblem, sessionCookieName } from './private-ui'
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

export const loadWebhookDeliveries = createServerFn({ method: 'GET' })
  .validator((input: WebhookDeliveriesQuery) => input)
  .handler(async ({ data }): Promise<WebhookDeliveriesLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/webhooks/${encodeURIComponent(data.webhookId)}/deliveries`,
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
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
