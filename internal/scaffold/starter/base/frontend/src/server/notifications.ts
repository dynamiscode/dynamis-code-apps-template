import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { NotificationsContext, Problem } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type NotificationFilter = 'all' | 'unread' | 'read'

export type NotificationsLoadResult =
  | { status: 'ok'; context: NotificationsContext; csrf: string | null }
  | { status: 'signed-out' }

export const loadNotifications = createServerFn({ method: 'GET' })
  .validator((input: { filter: NotificationFilter; page: number; pageSize: number }) => input)
  .handler(async ({ data }): Promise<NotificationsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const query = new URLSearchParams({
      filter: data.filter,
      page: String(data.page),
      pageSize: String(data.pageSize),
    })
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/notifications?${query.toString()}`,
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load notifications')
    }
    return {
      status: 'ok',
      context: (await response.json()) as NotificationsContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type MarkNotificationReadOutcome =
  | { status: number; problem: Problem | null }

export const markNotificationRead = createServerFn({ method: 'POST' })
  .validator((input: { notificationId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<MarkNotificationReadOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/notifications/${encodeURIComponent(data.notificationId)}/read`,
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, problem: (await readProblem(response)) ?? null }
    return { status: response.status, problem: null }
  })
