import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, redirect } from '@tanstack/react-router'
import { sessionsOptions, revokeSession } from '../../server/sessions'
import { useMutation, useSuspenseQuery, useQueryClient } from '@tanstack/react-query'
import { tableFeatures, useTable, type ColumnDef } from '@tanstack/react-table'
import { useServerFn } from '@tanstack/react-start'
import type { AccountSession } from '../../server/private-ui-types'
import { getCookies } from '@tanstack/react-start/server'
import { privateUIFetch, publicOrigin, csrfCookieName, sessionCookieName } from '../../server/private-ui'
import { clearSessionCookies } from '../../server/session'
import { Button } from '../../components/ui/button'
import { Alert } from '../../components/ui/alert'
import { Badge } from '../../components/ui/badge'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    eyebrow: 'Security', title: 'Sessions',
    description: 'Review your browser sessions. Revoke any session you do not recognize.',
    active: 'Active', expired: 'Expired', current: 'This session',
    empty: 'No browser sessions are available.',
    created: 'Created', expires: 'Expires', revoke: 'Revoke', revoking: 'Revoking…',
    revokedFeedback: 'Session revoked.', revokeUnavailable: 'This session is no longer available.',
    unableRevoke: 'Unable to revoke this session. Please try again.',
    localPassword: 'Local password', oidc: 'OIDC',
    session: 'Session', status: 'Status', action: 'Action',
    scrollHelp: 'Scroll horizontally, or focus the table and use the arrow keys.',
  },
  es: {
    eyebrow: 'Seguridad', title: 'Sesiones',
    description: 'Revisa tus sesiones del navegador. Revoca las que no reconozcas.',
    active: 'Activa', expired: 'Vencida', current: 'Esta sesión',
    empty: 'No hay sesiones de navegador disponibles.',
    created: 'Creada', expires: 'Vence', revoke: 'Revocar', revoking: 'Revocando…',
    revokedFeedback: 'Sesión revocada.', revokeUnavailable: 'Esta sesión ya no está disponible.',
    unableRevoke: 'No se pudo revocar esta sesión. Inténtalo de nuevo.',
    localPassword: 'Contraseña local', oidc: 'OIDC',
    session: 'Sesión', status: 'Estado', action: 'Acción',
    scrollHelp: 'Desplázate horizontalmente o enfoca la tabla y usa las teclas de flecha.',
  },
}

// TABLE-25 pilot (UNBLOCK-R13, user-directed): sessions render as a plain
// table. Core-only — no sort/filter/selection features registered: no
// sort or bulk-revoke requirement exists for this list, sessions are few
// and loader-ordered, and interactive sort headers would add JS-only state
// with no no-JS equivalent. Table only owns row/cell rendering.
const sessionsTableFeatures = tableFeatures({})
type SessionsTableFeatures = typeof sessionsTableFeatures

const LOGIN_RETURN = '/login?return_to=%2Faccount%2Fsessions'
const rootApi = getRouteApi('__root__')

// QUERY-10/ROUTER-16 pattern (audit): outlet-local skeleton; the root
// AppShell chrome stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/account/sessions')({
  server: { handlers: { POST: async ({ request }) => {
    const cookies = getCookies()
    if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Request not permitted', { status: 403 })
    const form = await request.formData()
    const csrf = String(form.get('csrf') ?? '')
    if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Invalid CSRF token', { status: 403 })
    const session = await privateUIFetch({ path: '/_internal/ui/v1/session', method: 'GET', session: cookies[sessionCookieName] })
    if (session.status === 401) {
      clearSessionCookies()
      return new Response(null, { status: 303, headers: { Location: '/login', 'Cache-Control': 'private, no-store' } })
    }
    if (!session.ok) return new Response('Unable to sign out. Please try again.', { status: 503, headers: { 'Cache-Control': 'private, no-store' } })
    const current = await session.json()
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/account/sessions/${encodeURIComponent(current.sessionId)}/revoke`,
      method: 'POST', session: cookies[sessionCookieName], csrf, origin: request.headers.get('origin') ?? undefined,
    })
    if (!response.ok && response.status !== 401) return new Response('Unable to sign out. Please try again.', { status: 503, headers: { 'Cache-Control': 'private, no-store' } })
    clearSessionCookies()
    return new Response(null, { status: 303, headers: { Location: '/login', 'Cache-Control': 'private, no-store' } })
  } } },
  head: () => ({ meta: [{ title: 'Sessions' }] }),
  pendingComponent: RoutePending,
  loader: async ({ context }) => {
    // QUERY-17: sessions is critical page data, so await (no .catch noop);
    // a failed load propagates to the error boundary as before. Key
    // ['account-sessions']: loadSessions takes no input (no workspaceId).
    const result = await context.queryClient.query(sessionsOptions())
    if (result.status === 'signed-out') throw redirect({ href: LOGIN_RETURN })
    return result
  },
  component: SessionsPage,
})

function formatDate(locale: Locale, iso: string): string {
  return new Intl.DateTimeFormat(locale === 'es' ? 'es-ES' : 'en-US', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso))
}

function SessionsPage() {
  const loaderData = Route.useLoaderData()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). Hydration-safe: SSR
  // dehydrated entry / client-nav loader await resolve synchronously at
  // commit; any cold suspend is covered by pendingComponent inside the
  // shell. Signed-out cannot arrive from the loader (it redirects), so a
  // refetch returning it keeps the loader-provided ok view, as before.
  // QUERY-21 mutation below untouched.
  const { data: queryData } = useSuspenseQuery(sessionsOptions())
  const data = queryData.status === 'ok' ? queryData : loaderData
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const queryClient = useQueryClient()
  const csrf = data.csrf ?? ''
  const now = Date.now()

  // QUERY-21: JS-enhancement mutation over the server fn (useServerFn).
  // Button stays type=button exactly as before; no native form exists on
  // this route, so no-JS path is unchanged. Busy derives from mutation.
  const revokeFn = useServerFn(revokeSession)
  const revokeMutation = useMutation({
    mutationFn: (session: AccountSession) => revokeFn({ data: { sessionId: session.id, csrf } }),
  })
  const revokingID = revokeMutation.isPending ? (revokeMutation.variables?.id ?? null) : null
  const [error, setError] = useState<string | null>(null)
  const [revoked, setRevoked] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  const successRef = useRef<HTMLDivElement>(null)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (revoked) successRef.current?.focus() }, [revoked])

  async function onRevoke(session: AccountSession) {
    if (revokeMutation.isPending) return
    setError(null)
    setRevoked(false)
    try {
      const result = await revokeMutation.mutateAsync(session)
      if (result.status === 401) { window.location.href = LOGIN_RETURN; return }
      if (result.result) {
        // Revoking the current session ended this local session (BFF cleared
        // the cookies); send the browser to sign-in.
        if (result.result.currentSessionRevoked) { window.location.href = LOGIN_RETURN; return }
        setRevoked(true)
        await queryClient.invalidateQueries({ queryKey: ['account-sessions'] })
        return
      }
      setError(result.problem?.code === 'session-unavailable' ? labels.revokeUnavailable : labels.unableRevoke)
      await queryClient.invalidateQueries({ queryKey: ['account-sessions'] })
    } catch {
      setError(labels.unableRevoke)
    }
  }

  const { currentSessionId, sessions } = data.sessions

  const sessionColumns: ColumnDef<SessionsTableFeatures, AccountSession>[] = [
    {
      id: 'session',
      header: labels.session,
      accessorFn: (session) => session.authMethod,
      cell: ({ row }) => {
        const session = row.original
        const authLabel = session.authMethod === 'oidc' ? labels.oidc : labels.localPassword
        return (
          <span className="flex flex-wrap items-center gap-2">
            <strong>{authLabel}</strong>
            {session.oidcProviderId ? <span className="opacity-70">{session.oidcProviderId}</span> : null}
            {session.id === currentSessionId ? <Badge variant="secondary">{labels.current}</Badge> : null}
          </span>
        )
      },
    },
    {
      id: 'status',
      header: labels.status,
      accessorFn: (session) => session.expiresAt,
      cell: ({ row }) =>
        new Date(row.original.expiresAt).getTime() <= now ? (
          <Badge variant="warning">{labels.expired}</Badge>
        ) : (
          <Badge variant="success">{labels.active}</Badge>
        ),
    },
    {
      id: 'created',
      header: labels.created,
      accessorFn: (session) => session.createdAt,
      cell: ({ row }) => (
        <time dateTime={row.original.createdAt}>{formatDate(locale, row.original.createdAt)}</time>
      ),
    },
    {
      id: 'expires',
      header: labels.expires,
      accessorFn: (session) => session.expiresAt,
      cell: ({ row }) => (
        <time dateTime={row.original.expiresAt}>{formatDate(locale, row.original.expiresAt)}</time>
      ),
    },
    {
      id: 'action',
      header: labels.action,
      accessorFn: (session) => session.id,
      cell: ({ row }) => {
        const session = row.original
        if (new Date(session.expiresAt).getTime() <= now) return null
        const authLabel = session.authMethod === 'oidc' ? labels.oidc : labels.localPassword
        const created = formatDate(locale, session.createdAt)
        return (
          <Button
            data-webmcp-tool="session-revoke-v1"
            data-webmcp-id={session.id}
            type="button"
            variant="destructive"
            disabled={revokingID === session.id}
            aria-label={`${labels.revoke}: ${authLabel}, ${created}`}
            onClick={() => void onRevoke(session)}
          >
            {revokingID === session.id ? labels.revoking : labels.revoke}
          </Button>
        )
      },
    },
  ]

  const table = useTable({ features: sessionsTableFeatures, columns: sessionColumns, data: sessions })

  return (
    <div className="flex flex-col gap-8">
      <header>
        <p className="text-sm font-semibold tracking-wide uppercase opacity-70">{labels.eyebrow}</p>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1">{labels.description}</p>
      </header>

      {error ? (
        <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="outline-none">
          <span>{error}</span>
        </Alert>
      ) : null}
      {revoked && !error ? (
        <Alert ref={successRef} tabIndex={-1} role="status" variant="success" className="outline-none">
          <span>{labels.revokedFeedback}</span>
        </Alert>
      ) : null}

      {sessions.length === 0 ? (
        <p>{labels.empty}</p>
      ) : (
        <>
          <p id="sessions-table-scroll-help">{labels.scrollHelp}</p>
          <div
            className="max-w-full overflow-x-auto"
            role="region"
            tabIndex={0}
            aria-describedby="sessions-table-scroll-help"
          >
            <table className="w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr:not(:last-child)]:border-b [&_tr]:border-border">
              <caption className="sr-only">{labels.title}</caption>
              <thead>
                <tr>
                  {table.getHeaderGroups()[0]?.headers.map((header) => (
                    <th key={header.id} scope="col">
                      <table.FlexRender header={header} />
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {table.getRowModel().rows.map((row) => (
                  <tr key={row.original.id}>
                    {row.getAllCells().map((cell) => (
                      <td key={cell.id}>
                        <table.FlexRender cell={cell} />
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </div>
  )
}
