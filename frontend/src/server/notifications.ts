import { createServerFn } from '@tanstack/react-start'
import { infiniteQueryOptions } from '@tanstack/react-query'

import type { NotificationsContext, Problem } from './private-ui-types'
import { loadPrivateGet, privateUIFetch, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type NotificationFilter = 'all' | 'unread' | 'read'

export type NotificationsLoadResult =
  | { status: 'ok'; context: NotificationsContext; csrf: string | null }
  | { status: 'signed-out' }

export const loadNotifications = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { filter: NotificationFilter; page: number; pageSize: number }) => input)
  .handler(async ({ data, context }): Promise<NotificationsLoadResult> => {
    const query = new URLSearchParams({
      filter: data.filter,
      page: String(data.page),
      pageSize: String(data.pageSize),
    })
    const result = await loadPrivateGet<NotificationsContext>(
      () =>
        privateUIFetch({
          path: `/_internal/ui/v1/notifications?${query.toString()}`,
          method: 'GET',
          session: context.session,
          requestId: context.requestId,
        }),
      { onUnauthorized: () => clearSessionCookies(), errorMessage: 'Unable to load notifications' },
    )
    if (result.status === 'signed-out') return result
    if (result.status === 'denied') throw new Error('Unable to load notifications')
    return { status: 'ok', context: result.data, csrf: context.csrfCookie }
  })

// ADR0028 (R8/QUERY-27 pilot): append-only JS feed over the same page-param
// server fn — no Go change. The key keeps today's shape, with `page` as the
// feed's first page, so the SSR loader, native ?page=N links, and prefix
// invalidation ['notifications'] behave exactly as before for page 1.
export const NOTIFICATIONS_MAX_PAGES = 5

// QUERY-07/14 + QUERY-10/11: shared key+fn for the loader's
// queryClient.infiniteQuery prefetch and the component's
// useSuspenseInfiniteQuery (same options object; the suspense hook accepts
// infiniteQueryOptions output as-is in query-core/react-query 5.108.7, minus
// the placeholderData/enabled it is not offered). No `select` here: it would
// also shape the loader result and hide the signed-out first page the
// loader's redirect and the route's cursor seeding read from loaderData;
// the component filters signed-out pages at render instead. Notifications
// are account-scoped (no workspaceId); the key carries validated
// filter/page identity only, no session/CSRF values.
export function notificationsInfiniteOptions(query: { filter: NotificationFilter; page: number; pageSize: number }) {
  return infiniteQueryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['notifications', { filter: query.filter, page: query.page, pageSize: query.pageSize }] as const,
    queryFn: ({ pageParam }) =>
      loadNotifications({ data: { filter: query.filter, page: pageParam, pageSize: query.pageSize } }),
    initialPageParam: query.page,
    getNextPageParam: (lastPage) =>
      lastPage.status === 'ok' && lastPage.context.page < lastPage.context.totalPages
        ? lastPage.context.page + 1
        : undefined,
    // ADR0028 term 2: bounded accumulation (5 x PAGE_SIZE 20 = 100 rows).
    maxPages: NOTIFICATIONS_MAX_PAGES,
    // SSE-owned query (parity clients.ts): focus refetch would double-fetch
    // beside SSE reset; refresh only on SSE/navigation.
    refetchOnWindowFocus: false,
  })
}

export type MarkNotificationReadOutcome =
  | { status: number; problem: Problem | null }

export const markNotificationRead = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { notificationId: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<MarkNotificationReadOutcome> => {
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/notifications/${encodeURIComponent(data.notificationId)}/read`,
      method: 'POST',
      session: context.session,
      csrf: data.csrf,
      origin: context.origin,
      requestId: context.requestId,
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, problem: (await readProblem(response)) ?? null }
    return { status: response.status, problem: null }
  })
