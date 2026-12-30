import { useEffect, useRef, useState } from 'react'
import { createFileRoute, Link, useHydrated } from '@tanstack/react-router'
import { z } from 'zod'
import { useMutation, useQueryClient, useSuspenseInfiniteQuery } from '@tanstack/react-query'
import { useServerFn } from '@tanstack/react-start'
import { useAsyncThrottler } from '@tanstack/react-pacer'
import { markNotificationRead, NOTIFICATIONS_MAX_PAGES, notificationsInfiniteOptions } from '../server/notifications'
import type { NotificationFilter, NotificationsLoadResult } from '../server/notifications'
import type { Notification, NotificationsContext } from '../server/private-ui-types'
import { Alert } from '../components/ui/alert'
import { Badge } from '../components/ui/badge'
import { Button, buttonVariants } from '../components/ui/button'
import { RoutePending } from '../lib/route-boundaries'
import { createLabels, useLocale, formatDateTimeMedium, intlLocale, type Locale } from '../lib/locale'
import { loginReturnTo, throwSignedOut } from '../lib/auth-redirects'
import { pageStackClass } from '../lib/table-classes'
import { PageHeader } from '../components/PageHeader'
import { EmptyState } from '../lib/empty-state'
import { Tooltip } from '../components/ui/tooltip'


const LABELS = createLabels({
    title: 'Notifications',
    unread: 'Unread', read: 'Read', all: 'All',
    markRead: 'Mark as read', markingRead: 'Marking as read…',
    markedRead: 'Notification marked as read.',
    markReadUnavailable: 'This notification is no longer available.',
    unableMarkRead: 'We couldn’t confirm this change. Try again.',
    checkRead: 'We couldn’t confirm this change. Check the Read list.',
    emptyAll: 'No notifications.',
    emptyUnread: 'No unread notifications.',
    emptyRead: 'No read notifications.',
    managePreferences: 'Manage notification preferences',
    viewClient: 'View client',
    previous: 'Previous', next: 'Next',
    page: 'Page', pages: 'Pages', of: 'of',
    loadMore: 'Load more', loadingMore: 'Loading…',
    unableLoadMore: 'Unable to load more notifications. Please try again.',
    notificationsNav: 'Notification filters', paginationNav: 'Notification pages',
}, {
    title: 'Notificaciones',
    unread: 'No leídas', read: 'Leídas', all: 'Todas',
    markRead: 'Marcar como leída', markingRead: 'Marcando como leída…',
    markedRead: 'Notificación marcada como leída.',
    markReadUnavailable: 'Esta notificación ya no está disponible.',
    unableMarkRead: 'No pudimos confirmar el cambio. Inténtalo de nuevo.',
    checkRead: 'No pudimos confirmar el cambio. Revisa la lista de leídas.',
    emptyAll: 'No hay notificaciones.',
    emptyUnread: 'No hay notificaciones no leídas.',
    emptyRead: 'No hay notificaciones leídas.',
    managePreferences: 'Administrar preferencias de notificaciones',
    viewClient: 'Ver cliente',
    previous: 'Anterior', next: 'Siguiente',
    page: 'Página', pages: 'Páginas', of: 'de',
    loadMore: 'Cargar más', loadingMore: 'Cargando…',
    unableLoadMore: 'No se pudieron cargar más notificaciones. Inténtalo de nuevo.',
    notificationsNav: 'Filtros de notificaciones', paginationNav: 'Páginas de notificaciones',
  })

const PAGE_SIZE = 20


// catch+prefault: missing/invalid -> default (key always present, as manual validator).
// page: manual typeof guard accepted only number|string; booleans/arrays fell back to 1.
const notificationsSearchSchema = z.object({
  filter: z.enum(['all', 'unread', 'read']).catch('all').prefault('all'),
  page: z.union([z.number(), z.string()]).transform((value) => {
    const page = Number(value)
    return Number.isInteger(page) && page > 0 ? page : 1
  }).catch(1).prefault(1),
})


export const Route = createFileRoute('/notifications')({
  validateSearch: notificationsSearchSchema,

  loaderDeps: ({ search }) => ({ filter: search.filter, page: search.page }),
  // Recheck visibility before restoring a cached inbox on Back.
  staleTime: 0,
  loader: {
    staleReloadMode: 'blocking',
    handler: async ({ deps, context }) => {
      // QUERY-10/11/17 + ADR0028: mandatory awaited infiniteQuery prefetch of
      // the first page (the SSR ?page=N page, 1 by default) so SSR
      // render is unchanged and the suspense read in the component resolves
      // synchronously at commit; later pages append client-side only.
      // Signed-out first page still redirects here (never reaches the
      // component); a failed load propagates to the error boundary as before.
      const result = await context.queryClient.infiniteQuery(
        notificationsInfiniteOptions({ filter: deps.filter, page: deps.page, pageSize: PAGE_SIZE }),
      )
      if (result.pages[0]?.status === 'signed-out') throwSignedOut({ returnTo: '/notifications' })
      return result
    },
  },
  head: () => ({ meta: [{ title: 'Notifications' }] }),
  pendingComponent: RoutePending,
  component: NotificationsPage,
})

function formatDate(locale: Locale, iso: string, hydrated = true): string {
  return hydrated ? formatDateTimeMedium(locale, iso) : `${formatDateTimeMedium(locale, iso, 'UTC')} UTC`
}

// §2.19: relative visible timestamp, absolute in `title`; ≥30d (or an
// unparseable/future date) stays absolute. Client-only via `hydrated`
// gate at call site so SSR markup keeps the absolute string.
function formatRelative(locale: Locale, iso: string): string {
  const parsed = new Date(iso)
  if (Number.isNaN(parsed.getTime())) return formatDate(locale, iso)
  const diffSeconds = Math.max(0, Math.floor((Date.now() - parsed.getTime()) / 1000))
  if (diffSeconds >= 30 * 24 * 60 * 60) return formatDate(locale, iso)
  const rtf = new Intl.RelativeTimeFormat(intlLocale(locale), { numeric: 'auto' })
  if (diffSeconds >= 24 * 60 * 60) return rtf.format(-Math.floor(diffSeconds / (24 * 60 * 60)), 'day')
  if (diffSeconds >= 60 * 60) return rtf.format(-Math.floor(diffSeconds / (60 * 60)), 'hour')
  if (diffSeconds >= 60) return rtf.format(-Math.floor(diffSeconds / 60), 'minute')
  return rtf.format(-diffSeconds, 'second')
}


function NotificationsPage() {
  const loaderData = Route.useLoaderData()
  const search = Route.useSearch()
  // QUERY-10/11 (this route): useSuspenseInfiniteQuery over the same options
  // the loader prefetched via queryClient.infiniteQuery (mandatory, awaited),
  // so the dehydrated cache entry renders identically. Search params stay
  // the source of truth for the feed's first page; appended pages are cache
  // state only. placeholderData/keepPreviousData is not offered by the
  // suspense hook (QUERY-12's previous-page painting): a filter/page switch
  // suspends to the route pendingComponent inside the shell instead. The
  // loader's signed-out redirect above means a signed-out first page never
  // commits here; a later refetch returning it keeps the loader-provided
  // ok view (no ok pages in the query result -> loader pages), as before.
  const infiniteQuery = useSuspenseInfiniteQuery(
    notificationsInfiniteOptions({ filter: search.filter, page: search.page, pageSize: PAGE_SIZE }),
  )
  type OkPage = Extract<NotificationsLoadResult, { status: 'ok' }>
  const okQueryPages = infiniteQuery.data.pages.filter(
    (page): page is OkPage => page.status === 'ok',
  )
  const okPages = okQueryPages.length > 0
    ? okQueryPages
    : loaderData.pages.filter((page): page is OkPage => page.status === 'ok')
  // ADR0028 term 4: page-param fetching over a live feed can repeat a row
  // across a boundary; never render duplicate ids.
  const notifications: Notification[] = []
  const seenIds = new Set<string>()
  for (const okPage of okPages) {
    for (const notification of okPage.context.notifications) {
      if (!seenIds.has(notification.id)) {
        seenIds.add(notification.id)
        notifications.push(notification)
      }
    }
  }
  const firstContext = okPages[0]?.context
  const lastContext = okPages[okPages.length - 1]?.context ?? firstContext
  const locale = useLocale()
  const labels = LABELS[locale]
  const queryClient = useQueryClient()
  const csrf = okPages[0]?.csrf ?? ''
  // Load-more loads on the client: render it only after hydration so
  // SSR markup stays byte-identical to the links-only page.
  const hydrated = useHydrated()

  // QUERY-21: JS-enhancement mutation over the server fn (useServerFn).
  // Button stays type=button; busy derives from the mutation.
  const markReadFn = useServerFn(markNotificationRead)
  const markReadMutation = useMutation({
    mutationFn: (notification: Notification) => markReadFn({ data: { notificationId: notification.id, csrf } }),
    onSettled: async (result) => {
      if (result?.status !== 401) await queryClient.invalidateQueries({ queryKey: ['notifications'] })
    },
  })
  const markingID = markReadMutation.isPending ? (markReadMutation.variables?.id ?? null) : null
  const [error, setError] = useState<{ message: string; retryId?: string } | null>(null)
  const [markedRead, setMarkedRead] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  const successRef = useRef<HTMLDivElement>(null)
  // Cursor starts null on an empty first page (never 'invalid'); it is
  // seeded from the first id that appears, and the SSE effect below
  // reconnects then instead of streaming after=invalid until remount.
  const [cursor, setCursor] = useState<string | null>(
    loaderData.pages.find((page) => page.status === 'ok')?.context.notifications[0]?.id ?? null,
  )
  const firstId = notifications[0]?.id ?? null
  // Re-seed on ?page/filter change: Link navigation keeps this mounted, so
  // the initial cursor would go stale. Guarded to loader data matching the
  // current search; the loaderData dep re-runs this once the new loader
  // result lands (a suspended switch commits only after it does).
  const loaderFirstPage = loaderData.pages.find((page) => page.status === 'ok')
  useEffect(() => {
    if (loaderFirstPage && loaderFirstPage.context.page === search.page && loaderFirstPage.context.filter === search.filter) {
      setCursor(loaderFirstPage.context.notifications[0]?.id ?? null)
    }
  }, [search.page, search.filter, loaderData, loaderFirstPage])
  useEffect(() => {
    if (cursor === null && firstId !== null && firstContext?.page === search.page && firstContext?.filter === search.filter) setCursor(firstId)
  }, [cursor, firstId, firstContext, search.page, search.filter])

  useEffect(() => {
    setError(null)
    setMarkedRead(false)
  }, [search.filter, search.page])
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (markedRead) successRef.current?.focus() }, [markedRead])
  useEffect(() => {
    if (!hydrated) return
    const origin = history.state?.notificationOrigin
    if (!origin?.key || origin.key !== history.state.__TSR_key) return
    const link = document.getElementById(`notification-client-${origin.id}`)
    const target = link ?? document.getElementById(`notification-filter-${search.filter}`)
    if (!target) return
    target.focus({ preventScroll: true })
    // The router can restore scroll after focus, including a reset to the top.
    const frame = requestAnimationFrame(() => {
      if (document.activeElement === target) target.scrollIntoView({ block: 'nearest' })
    })
    return () => cancelAnimationFrame(frame)
  }, [hydrated, search.filter, search.page])
  // PACER-03: trailing-only throttle (500ms, no leading) collapses an SSE burst
  // to one invalidateQueries; a single event refreshes after <=500ms. The hook
  // cancels/aborts a pending trailing run on unmount.
  const { maybeExecute: throttledRefresh } = useAsyncThrottler(
    // ADR0028 term 5: SSE resets the feed (drops appended pages) and
    // refetches from initialPageParam — the URL page, 1 by default.
    async () => { await queryClient.resetQueries({ queryKey: ['notifications'] }) },
    { wait: 500, leading: false, trailing: true, onError: () => undefined },
  )
  useEffect(() => {
    if (cursor === null) return
    const events = new EventSource(`/notifications/events?after=${encodeURIComponent(cursor)}`)
    // QUERY-28 (this route): SSE resets only this query (key prefix);
    // transport unchanged. Mark-read mutation invalidates the same prefix
    // (refetches loaded pages in place, keeping the appended window).
    const refresh = () => { void throttledRefresh() }
    events.addEventListener('notification.created', refresh)
    events.addEventListener('resync', refresh)
    return () => events.close()
  }, [cursor, throttledRefresh])

  async function onLoadMore() {
    setError(null)
    // fetchNextPage resolves (never rejects) on query error unless
    // throwOnError, so the result — not a .catch — carries the failure.
    const result = await infiniteQuery.fetchNextPage()
    if (result.isError) setError({ message: labels.unableLoadMore })
  }

  async function onMarkRead(notification: Notification) {
    if (markReadMutation.isPending) return
    setError(null)
    setMarkedRead(false)
    const retry = { message: labels.unableMarkRead, retryId: notification.id }
    try {
      const result = await markReadMutation.mutateAsync(notification)
      if (result.status === 401) { window.location.href = loginReturnTo('/notifications'); return }
      if (result.status === 204) {
        setMarkedRead(true)
      } else if (result.problem?.code === 'forbidden' || result.problem?.code === 'notification-forbidden') {
        setError({ message: labels.markReadUnavailable })
      } else {
        setError(retry)
      }
    } catch {
      setError(retry)
    }
  }

  // Meta follows the last loaded page (freshest counts); native prev/next
  // bracket the loaded window (Previous = first-1, Next = last+1), which is
  // exactly today's single-page semantics before any append.
  const fallbackContext: NotificationsContext = {
    notifications: [], total: 0, unreadCount: 0, page: search.page, pageSize: PAGE_SIZE, totalPages: 1, filter: search.filter,
  }
  const { total, unreadCount, totalPages, filter } = lastContext ?? fallbackContext
  const page = firstContext?.page ?? search.page
  const lastLoadedPage = lastContext?.page ?? page
  const atCap = okPages.length >= NOTIFICATIONS_MAX_PAGES
  const filters: Array<{ value: NotificationFilter; label: string }> = [
    { value: 'all', label: labels.all },
    { value: 'unread', label: labels.unread },
    { value: 'read', label: labels.read },
  ]
  const emptyTitle = filter === 'unread' ? labels.emptyUnread : filter === 'read' ? labels.emptyRead : labels.emptyAll
  const canRetry = error?.retryId && notifications.some(item => item.id === error.retryId && !item.read)
  const errorAlert = error ? (
    <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="mt-2 scroll-mb-24">
      <span>{error.retryId && !canRetry ? labels.checkRead : error.message}</span>
    </Alert>
  ) : null

  return (
    <div className={pageStackClass}>
      <PageHeader title={labels.title} />

      {!canRetry ? errorAlert : null}
      {markedRead && !error ? (
        <Alert ref={successRef} tabIndex={-1} role="status" variant="success" className="outline-none">
          <span>{labels.markedRead}</span>
        </Alert>
      ) : null}

      <nav aria-label={labels.notificationsNav}>
        <div className="flex flex-wrap gap-1" role="group">
          {filters.map((item) => (
            <Link
              key={item.value}
              id={`notification-filter-${item.value}`}
              to="/notifications"
              activeOptions={{ exact: true, includeSearch: true }}
              search={{ filter: item.value, page: 1 }}
              aria-current={filter === item.value ? 'page' : undefined}
              className={buttonVariants({ variant: filter === item.value ? 'secondary' : 'outline', size: 'sm' })}
            >
              {item.value === 'unread' ? (
                <span aria-live="polite" aria-atomic="true" className="tabular-nums">{item.label} {unreadCount}</span>
              ) : item.label}
            </Link>
          ))}
        </div>
      </nav>

      {notifications.length === 0 ? (
        <EmptyState
          as="section"
          className="flex flex-col items-center gap-4 px-4 py-6 text-center"
          title={emptyTitle}
        >
          <Link to="/account" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}>{labels.managePreferences}</Link>
        </EmptyState>
      ) : (
        <ul className="divide-y divide-border border-y border-border">
          {notifications.map((notification) => (
            <li
              key={notification.id}
              className={notification.read
                ? 'p-4 text-muted-foreground odd:bg-muted'
                : 'border-l-4 border-primary bg-accent p-4'}
            >
              <div className="flex flex-wrap items-start justify-between gap-4">
                <div className="min-w-0 grow basis-72">
                  <div className="flex flex-wrap items-center gap-3">
                    {!notification.read ? <span aria-hidden="true" className="size-2 shrink-0 rounded-full bg-primary" /> : null}
                    <h2 className={`text-lg break-words ${notification.read ? 'font-medium' : 'font-semibold'}`}>{notification.title}</h2>
                    {notification.read ? (
                      <Badge variant="outline">{labels.read}</Badge>
                    ) : (
                      <Badge>{labels.unread}</Badge>
                    )}
                  </div>
                  {notification.notificationType === 'public_intake' && notification.body.startsWith('/') && !notification.body.startsWith('//') && !notification.body.includes('\\') ? (
                    <p className="mt-2">
                      {/* Intake stores a short workspace ID. Browser routes use the numeric workspace ID. */}
                      <Link
                        id={`notification-client-${notification.id}`}
                        onClick={(event) => {
                          if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) return
                          const notificationOrigin = { key: history.state?.__TSR_key, id: notification.id }
                          history.replaceState({ ...history.state, notificationOrigin }, '')
                        }}
                        to={notification.body.replace(/^\/workspaces\/[^/]+\/clients\//, `/workspaces/${notification.workspaceId}/clients/`)}
                        className={buttonVariants({ variant: 'outline', size: 'sm' })}
                      >{labels.viewClient}</Link>
                    </p>
                  ) : notification.body ? (
                    <p className="mt-2 break-words">{notification.body}</p>
                  ) : null}
                  <div className="mt-2 text-sm text-text-muted">
                    <Tooltip label={formatDate(locale, notification.createdAt, hydrated)}>
                      <time dateTime={notification.createdAt}>
                        {hydrated ? formatRelative(locale, notification.createdAt) : formatDate(locale, notification.createdAt, false)}
                      </time>
                    </Tooltip>
                  </div>
                  {!notification.read && error?.retryId === notification.id ? errorAlert : null}
                </div>
                {!notification.read ? (
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    className="shrink-0 disabled:opacity-50"
                    onClick={() => void onMarkRead(notification)}
                    disabled={!hydrated || markingID !== null}
                    aria-label={`${labels.markRead}: ${notification.title}`}
                  >
                    {markingID === notification.id ? labels.markingRead : labels.markRead}
                  </Button>
                ) : null}
              </div>
            </li>
          ))}
        </ul>
      )}

      {totalPages > 1 ? (
        <nav aria-label={labels.paginationNav} className="flex flex-wrap items-center gap-4">
          {page > 1 ? (
            <Link to="/notifications" search={{ filter: search.filter, page: page - 1 }} className={buttonVariants({ variant: 'outline', size: 'sm' })}>
              {labels.previous}
            </Link>
          ) : (
            <span className={buttonVariants({ variant: 'outline', size: 'sm', className: 'pointer-events-none aria-disabled:opacity-50' })} aria-disabled="true">{labels.previous}</span>
          )}
          <span role="status">
            {page === lastLoadedPage ? `${labels.page} ${page}` : `${labels.pages} ${page}–${lastLoadedPage}`} {labels.of} {totalPages}
          </span>
          {hydrated && infiniteQuery.hasNextPage && !atCap ? (
            <Button type="button" variant="outline" onClick={() => void onLoadMore()} disabled={infiniteQuery.isFetchingNextPage}>
              {infiniteQuery.isFetchingNextPage ? labels.loadingMore : labels.loadMore}
            </Button>
          ) : lastLoadedPage < totalPages ? (
            <Link to="/notifications" search={{ filter: search.filter, page: lastLoadedPage + 1 }} className={buttonVariants({ variant: 'outline', size: 'sm' })}>
              {labels.next}
            </Link>
          ) : (
            <span className={buttonVariants({ variant: 'outline', size: 'sm', className: 'pointer-events-none aria-disabled:opacity-50' })} aria-disabled="true">{labels.next}</span>
          )}
          <span className="text-sm text-text-muted tabular-nums">({total})</span>
        </nav>
      ) : null}
    </div>
  )
}
