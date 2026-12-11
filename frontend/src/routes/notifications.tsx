import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, Link, redirect, useRouter } from '@tanstack/react-router'
import { loadNotifications, markNotificationRead } from '../server/notifications'
import type { NotificationFilter } from '../server/notifications'
import type { Notification } from '../server/private-ui-types'
import { Alert } from '../components/ui/alert'
import { Badge } from '../components/ui/badge'
import { Button, buttonVariants } from '../components/ui/button'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    eyebrow: 'Account', title: 'Notifications',
    description: 'Recent account, workspace, and security updates appear here.',
    unread: 'Unread', read: 'Read', all: 'All',
    markRead: 'Mark as read', markingRead: 'Marking as read…',
    markedRead: 'Notification marked as read.',
    markReadUnavailable: 'This notification is no longer available.',
    unableMarkRead: 'Unable to mark this notification as read. Please try again.',
    emptyAll: 'No notifications.',
    emptyUnread: 'No unread notifications.',
    emptyRead: 'No read notifications.',
    emptyDescription: 'Updates you receive will appear here. You can change delivery preferences in your account.',
    managePreferences: 'Manage notification preferences',
    viewClient: 'View client',
    previous: 'Previous', next: 'Next',
    page: 'Page', of: 'of',
    notificationsNav: 'Notification filters', paginationNav: 'Notification pages',
  },
  es: {
    eyebrow: 'Cuenta', title: 'Notificaciones',
    description: 'Aquí aparecen las actualizaciones recientes de tu cuenta y tus espacios de trabajo.',
    unread: 'No leídas', read: 'Leídas', all: 'Todas',
    markRead: 'Marcar como leída', markingRead: 'Marcando como leída…',
    markedRead: 'Notificación marcada como leída.',
    markReadUnavailable: 'Esta notificación ya no está disponible.',
    unableMarkRead: 'No se pudo marcar esta notificación como leída. Inténtalo de nuevo.',
    emptyAll: 'No hay notificaciones.',
    emptyUnread: 'No hay notificaciones no leídas.',
    emptyRead: 'No hay notificaciones leídas.',
    emptyDescription: 'Las actualizaciones que recibas aparecerán aquí. Puedes cambiar tus preferencias de entrega en tu cuenta.',
    managePreferences: 'Administrar preferencias de notificaciones',
    viewClient: 'Ver cliente',
    previous: 'Anterior', next: 'Siguiente',
    page: 'Página', of: 'de',
    notificationsNav: 'Filtros de notificaciones', paginationNav: 'Páginas de notificaciones',
  },
}

const LOGIN_RETURN = '/login?return_to=%2Fnotifications'
const PAGE_SIZE = 20
const rootApi = getRouteApi('__root__')


export const Route = createFileRoute('/notifications')({
  validateSearch: (search: Record<string, unknown>) => {
    const page = typeof search.page === 'number' ? search.page : typeof search.page === 'string' ? Number(search.page) : NaN
    const filter: NotificationFilter = search.filter === 'unread' || search.filter === 'read' ? search.filter : 'all'
    return {
      filter,
      page: Number.isInteger(page) && page > 0 ? page : 1,
    }
  },
  loaderDeps: ({ search }) => ({ filter: search.filter, page: search.page }),
  loader: async ({ deps }) => {
    const result = await loadNotifications({ data: { filter: deps.filter, page: deps.page, pageSize: PAGE_SIZE } })
    if (result.status === 'signed-out') throw redirect({ href: LOGIN_RETURN })
    return result
  },
  head: () => ({ meta: [{ title: 'Notifications' }] }),
  component: NotificationsPage,
})

function formatDate(locale: Locale, iso: string): string {
  return new Intl.DateTimeFormat(locale === 'es' ? 'es-ES' : 'en-US', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso))
}


function NotificationsPage() {
  const data = Route.useLoaderData()
  const search = Route.useSearch()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const csrf = data.csrf ?? ''

  const [markingID, setMarkingID] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [markedRead, setMarkedRead] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  const successRef = useRef<HTMLDivElement>(null)
  const initialCursor = useRef(data.context.notifications[0]?.id ?? 'invalid')

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (markedRead) successRef.current?.focus() }, [markedRead])
  useEffect(() => {
    const events = new EventSource(`/notifications/events?after=${encodeURIComponent(initialCursor.current)}`)
    const refresh = () => { void router.invalidate() }
    events.addEventListener('notification.created', refresh)
    events.addEventListener('resync', refresh)
    return () => events.close()
  }, [router])

  async function onMarkRead(notification: Notification) {
    if (markingID) return
    setError(null)
    setMarkedRead(false)
    setMarkingID(notification.id)
    try {
      const result = await markNotificationRead({ data: { notificationId: notification.id, csrf } })
      if (result.status === 401) { window.location.href = LOGIN_RETURN; return }
      if (result.problem === null) {
        setMarkedRead(true)
        await router.invalidate()
        return
      }
      setError(result.problem.code === 'notification-forbidden' ? labels.markReadUnavailable : labels.unableMarkRead)
      await router.invalidate()
    } catch {
      setError(labels.unableMarkRead)
    } finally {
      setMarkingID(null)
    }
  }

  const { notifications, total, unreadCount, page, totalPages, filter } = data.context
  const filters: Array<{ value: NotificationFilter; label: string }> = [
    { value: 'all', label: labels.all },
    { value: 'unread', label: labels.unread },
    { value: 'read', label: labels.read },
  ]
  const emptyTitle = filter === 'unread' ? labels.emptyUnread : filter === 'read' ? labels.emptyRead : labels.emptyAll

  return (
    <div className="flex flex-col gap-8">
      <header>
        <p className="text-sm font-semibold tracking-wide uppercase opacity-70">{labels.eyebrow}</p>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1">{labels.description}</p>
      </header>

      <p className="flex w-fit items-center gap-3 rounded-lg border border-input bg-background px-3 py-2 text-sm" role="status">
        <span>{labels.unread}</span>
        <Badge>{unreadCount}</Badge>
      </p>

      {error ? (
        <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="outline-none">
          <span>{error}</span>
        </Alert>
      ) : null}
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
              to="/notifications"
              search={{ filter: item.value, page: 1 }}
              aria-current={filter === item.value ? 'page' : undefined}
              className={buttonVariants({ variant: filter === item.value ? 'secondary' : 'outline', size: 'sm' })}
            >
              {item.label}
            </Link>
          ))}
        </div>
      </nav>

      {notifications.length === 0 ? (
        <section aria-labelledby="notifications-empty-title" className="rounded-lg border border-input border-l-4 border-l-primary bg-background p-5 shadow-xl">
          <h2 id="notifications-empty-title" className="text-lg font-semibold">{emptyTitle}</h2>
          <p className="mt-1">{labels.emptyDescription}</p>
          <p className="mt-3">
            <Link to="/account" className={buttonVariants({ variant: 'outline', size: 'sm', className: 'h-auto whitespace-normal py-2 text-center' })}>{labels.managePreferences}</Link>
          </p>
        </section>
      ) : (
        <ul className="flex flex-col gap-4">
          {notifications.map((notification) => (
            <li key={notification.id} className="rounded-lg border border-input bg-background p-5 shadow-xl">
              <div className="flex flex-wrap items-start justify-between gap-4">
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-3">
                    <h2 className="text-lg font-semibold break-words">{notification.title}</h2>
                    {notification.read ? (
                      <Badge variant="outline">{labels.read}</Badge>
                    ) : (
                      <Badge>{labels.unread}</Badge>
                    )}
                  </div>
                  {notification.notificationType === 'public_intake' && notification.body.startsWith('/') && !notification.body.startsWith('//') && !notification.body.includes('\\') ? (
                    <p className="mt-2">
                      <Link to={notification.body} className={buttonVariants({ variant: 'outline', size: 'sm' })}>{labels.viewClient}</Link>
                    </p>
                  ) : notification.body ? (
                    <p className="mt-2 break-words">{notification.body}</p>
                  ) : null}
                  <p className="mt-2 text-sm opacity-70">
                    <time dateTime={notification.createdAt}>{formatDate(locale, notification.createdAt)}</time>
                  </p>
                </div>
                {!notification.read ? (
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    className="shrink-0"
                    onClick={() => void onMarkRead(notification)}
                    disabled={markingID !== null}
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
            <span className={buttonVariants({ variant: 'outline', size: 'sm', className: 'pointer-events-none opacity-50' })} aria-disabled="true">{labels.previous}</span>
          )}
          <span aria-current="page">
            {labels.page} {page} {labels.of} {totalPages}
          </span>
          {page < totalPages ? (
            <Link to="/notifications" search={{ filter: search.filter, page: page + 1 }} className={buttonVariants({ variant: 'outline', size: 'sm' })}>
              {labels.next}
            </Link>
          ) : (
            <span className={buttonVariants({ variant: 'outline', size: 'sm', className: 'pointer-events-none opacity-50' })} aria-disabled="true">{labels.next}</span>
          )}
          <span className="text-sm opacity-70">({total})</span>
        </nav>
      ) : null}
    </div>
  )
}
