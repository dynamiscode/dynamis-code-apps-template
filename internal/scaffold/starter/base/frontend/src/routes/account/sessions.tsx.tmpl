import { cardClass } from '../../components/ui/card'
import { alertVariants } from '../../components/ui/alert'
import { badgeVariants } from '../../components/ui/badge'
import { buttonVariants } from '../../components/ui/button'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import { loadSessions, revokeSession } from '../../server/sessions'
import type { AccountSession } from '../../server/private-ui-types'
import { getCookies } from '@tanstack/react-start/server'
import { privateUIFetch, publicOrigin, csrfCookieName, sessionCookieName } from '../../server/private-ui'
import { clearSessionCookies } from '../../server/session'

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
  },
}

const LOGIN_RETURN = '/login?return_to=%2Faccount%2Fsessions'
const rootApi = getRouteApi('__root__')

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
  loader: async () => {
    const result = await loadSessions()
    if (result.status === 'signed-out') throw redirect({ href: LOGIN_RETURN })
    return result
  },
  component: SessionsPage,
})

function formatDate(locale: Locale, iso: string): string {
  return new Intl.DateTimeFormat(locale === 'es' ? 'es-ES' : 'en-US', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso))
}

function SessionsPage() {
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const csrf = data.csrf ?? ''
  const now = Date.now()

  const [revokingID, setRevokingID] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [revoked, setRevoked] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  const successRef = useRef<HTMLDivElement>(null)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (revoked) successRef.current?.focus() }, [revoked])

  async function onRevoke(session: AccountSession) {
    if (revokingID) return
    setError(null)
    setRevoked(false)
    setRevokingID(session.id)
    try {
      const result = await revokeSession({ data: { sessionId: session.id, csrf } })
      if (result.status === 401) { window.location.href = LOGIN_RETURN; return }
      if (result.result) {
        // Revoking the current session ended this local session (BFF cleared
        // the cookies); send the browser to sign-in.
        if (result.result.currentSessionRevoked) { window.location.href = LOGIN_RETURN; return }
        setRevoked(true)
        await router.invalidate()
        return
      }
      setError(result.problem?.code === 'session-unavailable' ? labels.revokeUnavailable : labels.unableRevoke)
      await router.invalidate()
    } catch {
      setError(labels.unableRevoke)
    } finally {
      setRevokingID(null)
    }
  }

  const { currentSessionId, sessions } = data.sessions

  return (
    <div className="flex flex-col gap-8">
      <header>
        <p className="text-sm font-semibold tracking-wide uppercase opacity-70">{labels.eyebrow}</p>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1">{labels.description}</p>
      </header>

      {error ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{error}</span>
        </div>
      ) : null}
      {revoked && !error ? (
        <div ref={successRef} tabIndex={-1} role="status" className={alertVariants({ variant: 'success', className: 'outline-none' })}>
          <span>{labels.revokedFeedback}</span>
        </div>
      ) : null}

      {sessions.length === 0 ? (
        <p>{labels.empty}</p>
      ) : (
        <ul className="flex flex-col gap-4">
          {sessions.map((session) => {
            const expired = new Date(session.expiresAt).getTime() <= now
            const isCurrent = session.id === currentSessionId
            const authLabel = session.authMethod === 'oidc' ? labels.oidc : labels.localPassword
            const created = formatDate(locale, session.createdAt)
            return (
              <li key={session.id} className={`${cardClass} min-w-0 p-5`}>
                <div className="flex flex-wrap items-center gap-2">
                  <strong>{authLabel}</strong>
                  {session.oidcProviderId ? <span className="opacity-70">{session.oidcProviderId}</span> : null}
                  {isCurrent ? <span className={badgeVariants({ variant: 'info' })}>{labels.current}</span> : null}
                  {expired ? (
                    <span className={badgeVariants({ variant: 'warning' })}>{labels.expired}</span>
                  ) : (
                    <span className={badgeVariants({ variant: 'success' })}>{labels.active}</span>
                  )}
                </div>
                <dl className="my-4 grid gap-3 [grid-template-columns:repeat(auto-fit,minmax(min(100%,13rem),1fr))]">
                  <div>
                    <dt className="text-sm opacity-70">{labels.created}</dt>
                    <dd>
                      <time dateTime={session.createdAt}>{created}</time>
                    </dd>
                  </div>
                  <div>
                    <dt className="text-sm opacity-70">{labels.expires}</dt>
                    <dd>
                      <time dateTime={session.expiresAt}>{formatDate(locale, session.expiresAt)}</time>
                    </dd>
                  </div>
                </dl>
                {!expired ? (
                  <button
                    data-webmcp-tool="session-revoke-v1"
                    data-webmcp-id={session.id}
                    type="button"
                    className={buttonVariants({ variant: 'outline', className: 'secondary self-start border-destructive text-destructive' })}
                    disabled={revokingID === session.id}
                    aria-label={`${labels.revoke}: ${authLabel}, ${created}`}
                    onClick={() => void onRevoke(session)}
                  >
                    {revokingID === session.id ? labels.revoking : labels.revoke}
                  </button>
                ) : null}
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
