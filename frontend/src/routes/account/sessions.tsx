import { useEffect, useState } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { sessionsOptions, revokeSession } from '../../server/sessions'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useRouteQuery } from '../../lib/use-route-query'
import { tableFeatures, useTable, type ColumnDef } from '@tanstack/react-table'
import { useServerFn } from '@tanstack/react-start'
import type { AccountSession } from '../../server/private-ui-types'
import { ReviewActions, ReviewDetails } from '../../components/TaskReview'
import { Dialog } from '../../components/ui/dialog'
import { Button } from '../../components/ui/button'
import { FocusAlert } from '../../lib/focus-alert'
import { Badge } from '../../components/ui/badge'
import { RoutePending, TableRouteError } from '../../lib/route-boundaries'
import { createLabels, useLocale, intlLocale, type Locale } from '../../lib/locale'
import { ResponsiveTable, ResponsiveRow } from '../../components/ResponsiveTable'
import { loginReturnTo, throwSignedOut } from '../../lib/auth-redirects'
import { headingPageClass, eyebrowClass, stickyTableHeadClass, tableDensityCellsClass, tableDensityClass, tableStickyActionsClass, useTableDensity } from '../../lib/table-classes'


const LABELS = createLabels({
    eyebrow: 'Security', title: 'Sessions',
    description: 'Review your browser sessions. Revoke any session you do not recognize.',
    active: 'Active', expired: 'Expired', current: 'This session',
    expiredFeedback: 'This session has expired.',
    confirm: 'Revoke session', cancel: 'Cancel', close: 'Close',
    endCurrent: 'You will be signed out of this browser and redirected to sign in.',
    endOther: 'The selected browser session will end. You will stay signed in here.',
    empty: 'No browser sessions are available.',
    created: 'Created', expires: 'Expires', revoke: 'Revoke', revoking: 'Revoking…',
    revokedFeedback: 'Session revoked.', revokeUnavailable: 'This session is no longer available.',
    unableRevoke: 'Unable to revoke this session. Please try again.',
    localPassword: 'Local password', oidc: 'OIDC',
    session: 'Session', status: 'Status', action: 'Action',
}, {
    eyebrow: 'Seguridad', title: 'Sesiones',
    description: 'Revisa tus sesiones del navegador. Revoca las que no reconozcas.',
    active: 'Activa', expired: 'Vencida', current: 'Esta sesión',
    expiredFeedback: 'Esta sesión ha vencido.',
    confirm: 'Revocar sesión', cancel: 'Cancelar', close: 'Cerrar',
    endCurrent: 'Se cerrará tu sesión en este navegador y volverás al inicio de sesión.',
    endOther: 'Se cerrará la sesión seleccionada. Tu sesión actual seguirá activa.',
    empty: 'No hay sesiones de navegador disponibles.',
    created: 'Creada', expires: 'Vence', revoke: 'Revocar', revoking: 'Revocando…',
    revokedFeedback: 'Sesión revocada.', revokeUnavailable: 'Esta sesión ya no está disponible.',
    unableRevoke: 'No se pudo revocar esta sesión. Inténtalo de nuevo.',
    localPassword: 'Contraseña local', oidc: 'OIDC',
    session: 'Sesión', status: 'Estado', action: 'Acción',
  })

// TABLE-25 pilot (UNBLOCK-R13, user-directed): sessions render as a plain
// table. Core-only — no sort/filter/selection features registered: no
// sort or bulk-revoke requirement exists for this list, sessions are few
// and loader-ordered, and interactive sort headers would add unnecessary
// state. Table only owns row/cell rendering.
const sessionsTableFeatures = tableFeatures({})
type SessionsTableFeatures = typeof sessionsTableFeatures


export const Route = createFileRoute('/account/sessions')({
  head: () => ({ meta: [{ title: 'Sessions' }] }),
  pendingComponent: RoutePending,
  errorComponent: TableRouteError,
  loader: async ({ context }) => {
    // QUERY-17: sessions is critical page data, so await (no .catch noop);
    // a failed load propagates to the error boundary as before. Key
    // ['account-sessions']: loadSessions takes no input (no workspaceId).
    const result = await context.queryClient.query(sessionsOptions())
    if (result.status === 'signed-out') throwSignedOut({ returnTo: '/account/sessions' })
    return result
  },
  component: SessionsPage,
})

function formatDate(locale: Locale, iso: string): string {
  return new Intl.DateTimeFormat(intlLocale(locale), { dateStyle: 'medium', timeStyle: 'medium' }).format(new Date(iso))
}

function SessionsPage() {
  const loaderData = Route.useLoaderData()
  const data = useRouteQuery(sessionsOptions(), loaderData)
  const locale = useLocale()
  const labels = LABELS[locale]
  const density = useTableDensity()
  const queryClient = useQueryClient()
  const csrf = data.csrf ?? ''
  const { currentSessionId, sessions } = data.sessions
  const [now, setNow] = useState(Date.now)

  // QUERY-21: mutation over the server fn (useServerFn). Busy derives from
  // mutation state.
  const revokeFn = useServerFn(revokeSession)
  const revokeMutation = useMutation({
    mutationFn: (session: AccountSession) => revokeFn({ data: { sessionId: session.id, csrf } }),
  })
  const revokingID = revokeMutation.isPending ? (revokeMutation.variables?.id ?? null) : null
  const [error, setError] = useState<string | null>(null)
  const [revoked, setRevoked] = useState(false)
  const [selected, setSelected] = useState<AccountSession | null>(null)

  useEffect(() => {
    const next = Math.min(...sessions.map(session => Date.parse(session.expiresAt)).filter(time => time > now))
    if (!Number.isFinite(next)) return
    const timer = window.setTimeout(() => setNow(Date.now()), Math.min(next - Date.now(), 2_147_483_647))
    return () => window.clearTimeout(timer)
  }, [sessions, now])

  useEffect(() => {
    if (!selected || Date.parse(selected.expiresAt) > now) return
    setSelected(null)
    setRevoked(false)
    // Let the dialog release its focus trap before the alert takes focus.
    requestAnimationFrame(() => setError(labels.expiredFeedback))
  }, [selected, now, labels.expiredFeedback])

  async function onRevoke(session: AccountSession) {
    if (revokeMutation.isPending) return
    if (Date.parse(session.expiresAt) <= Date.now()) {
      setNow(Date.now())
      return
    }
    setSelected(null)
    setError(null)
    setRevoked(false)
    try {
      const result = await revokeMutation.mutateAsync(session)
      if (result.status === 401) { window.location.href = loginReturnTo('/account/sessions'); return }
      if (result.result) {
        // Revoking the current session ended this local session (BFF cleared
        // the cookies); send the browser to sign-in.
        if (result.result.currentSessionRevoked) { window.location.href = loginReturnTo('/account/sessions'); return }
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

  function sessionName(session: AccountSession) {
    const method = session.authMethod === 'oidc' ? session.oidcProviderId || labels.oidc : labels.localPassword
    const number = sessions.findIndex(item => item.id === session.id) + 1
    return number ? `${method} · #${number}` : method
  }

  const sessionColumns: ColumnDef<SessionsTableFeatures, AccountSession>[] = [
    {
      id: 'session',
      header: labels.session,
      accessorFn: (session) => session.authMethod,
      cell: ({ row }) => {
        const session = row.original
        return (
          <span className="flex flex-wrap items-center gap-2">
            <strong>{sessionName(session)}</strong>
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
    },
  ]

  // Keep the trigger mounted while the dialog opens so focus returns on dismissal.
  function revokeButton(session: AccountSession) {
    if (new Date(session.expiresAt).getTime() <= now) return null
    const authLabel = sessionName(session)
    const created = formatDate(locale, session.createdAt)
    return (
      <Button
        data-webmcp-tool="session-revoke-v1"
        data-webmcp-id={session.id}
        type="button"
        variant="destructive"
        disabled={revokeMutation.isPending}
        aria-label={`${labels.revoke}: ${authLabel}, ${created}${session.id === currentSessionId ? ', ' + labels.current : ''}`}
        onClick={() => { setError(null); setSelected(session) }}
      >
        {revokingID === session.id ? labels.revoking : labels.revoke}
      </Button>
    )
  }

  const table = useTable({ features: sessionsTableFeatures, columns: sessionColumns, data: sessions })
  const columns = table.getAllLeafColumns().map(column => ({ key: column.id, label: String(column.columnDef.header) }))

  return (
    <div className="flex flex-col gap-8">
      <Dialog open={!!selected} onClose={() => setSelected(null)} title={labels.confirm} closeLabel={labels.close}>
        {selected && <>
          <p>{selected.id === currentSessionId ? labels.endCurrent : labels.endOther}</p>
          <ReviewDetails rows={[
            [labels.session, sessionName(selected)],
            [labels.status, selected.id === currentSessionId ? labels.current : labels.active],
            [labels.created, formatDate(locale, selected.createdAt)],
            [labels.expires, formatDate(locale, selected.expiresAt)],
          ]} />
          <ReviewActions busy={revokeMutation.isPending} confirmLabel={labels.confirm} editLabel={labels.cancel}
            onConfirm={() => void onRevoke(selected)} onEdit={() => setSelected(null)} />
        </>}
      </Dialog>
      <header>
        <p className={eyebrowClass}>{labels.eyebrow}</p>
        <h1 className={headingPageClass}>{labels.title}</h1>
        <p className="mt-1">{labels.description}</p>
      </header>

      {error ? (
        <FocusAlert signal={error} role="alert" variant="destructive">
          <span>{error}</span>
        </FocusAlert>
      ) : null}
      {revoked && !error ? (
        <FocusAlert signal={revoked} role="status" variant="success">
          <span>{labels.revokedFeedback}</span>
        </FocusAlert>
      ) : null}

      {sessions.length === 0 ? (
        <p>{labels.empty}</p>
      ) : (
        <div className={`min-w-0 text-sm [&_tr:not(:last-child)]:border-b [&_tr]:border-border ${tableDensityCellsClass} ${tableDensityClass(density)} ${stickyTableHeadClass} ${tableStickyActionsClass}`}>
          <ResponsiveTable name={labels.title} columns={columns}>
            {table.getRowModel().rows.map(row => (
              <ResponsiveRow key={row.original.id} columns={columns} rowHeader="session"
                cells={Object.fromEntries(row.getAllCells().map(cell => [
                  cell.column.id,
                  cell.column.id === 'action' ? revokeButton(row.original) : <table.FlexRender key={cell.id} cell={cell} />,
                ]))} />
            ))}
          </ResponsiveTable>
        </div>
      )}
    </div>
  )
}
