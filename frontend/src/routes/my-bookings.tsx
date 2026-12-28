import { useEffect, useRef, useState } from 'react'
import { createFileRoute, useLocation, useNavigate } from '@tanstack/react-router'
import { loginReturnTo } from '../lib/auth-redirects'
import { z } from 'zod'
import { QRCodeSVG } from 'qrcode.react'
import { useLabels, intlLocale, useLocale } from '../lib/locale'
import { fetchCustomerCheckInCode, loadCustomerBookings, mutateCustomerBooking } from '../server/customer-bookings'

const labels = {
  en: { title: 'My bookings', workspace: 'Workspace', choose: 'Choose a workspace', empty: 'No linked workspaces are available.', unavailable: 'Bookings are unavailable. Please try again or contact staff.', signedOut: 'Sign in to see your bookings.', signIn: 'Sign in', courtesy: 'Complimentary session', available: 'Available', reserved: 'Reserved', used: 'Used', sessions: 'Available sessions', reservations: 'Your reservations', noReservations: 'You have no reservations.', confirmed: 'Confirmed', cancelled: 'Cancelled', attended: 'Attended', absent: 'Absent', none: 'No sessions are available.', remaining: 'places remaining', reserve: 'Reserve a place', useCourtesy: 'Use my complimentary session', cancel: 'Cancel reservation', move: 'Change session', target: 'Choose another session', review: 'Review change', confirmReserve: 'Confirm reservation', confirmCancel: 'Confirm cancellation', confirmMove: 'Confirm session change', back: 'Back to sessions', saved: 'Your booking was updated.', error: 'The request could not be completed. Check your selection and try again, or contact staff.', full: 'That session is full. Choose another session.', stale: 'This booking or session has changed. Check your reservations and choose again.', unknown: 'The outcome could not be confirmed. Check your reservations before trying again.', status: 'Status', attendance: 'Attendance', source: 'View source session', manage: 'Customer access', utc: 'Time zone:', resource: 'Resource', original: 'Current session', destination: 'New session', reviewReserve: 'Review reservation', reviewCancel: 'Review cancellation', reviewMove: 'Review session change', noTargets: 'No other sessions are available.', unavailableSelection: 'This selection is no longer available. Check your reservations and choose again.', complimentary: 'Complimentary session: Yes', fullLabel: 'Full' },
  es: { title: 'Mis reservas', workspace: 'Espacio de trabajo', choose: 'Elige un espacio de trabajo', empty: 'No hay espacios de trabajo vinculados.', unavailable: 'Las reservas no están disponibles. Inténtalo de nuevo o contacta al personal.', signedOut: 'Inicia sesión para ver tus reservas.', signIn: 'Iniciar sesión', courtesy: 'Sesión de cortesía', available: 'Disponible', reserved: 'Reservada', used: 'Utilizada', sessions: 'Sesiones disponibles', reservations: 'Tus reservas', noReservations: 'No tienes reservas.', confirmed: 'Confirmada', cancelled: 'Cancelada', attended: 'Asistió', absent: 'No asistió', none: 'No hay sesiones disponibles.', remaining: 'plazas disponibles', reserve: 'Reservar una plaza', useCourtesy: 'Usar mi sesión de cortesía', cancel: 'Cancelar reserva', move: 'Cambiar de sesión', target: 'Elige otra sesión', review: 'Revisar cambio', confirmReserve: 'Confirmar reserva', confirmCancel: 'Confirmar cancelación', confirmMove: 'Confirmar cambio de sesión', back: 'Volver a las sesiones', saved: 'Tu reserva se actualizó.', error: 'No se pudo completar la solicitud. Comprueba tu selección e inténtalo de nuevo o contacta al personal.', full: 'Esa sesión está completa. Elige otra sesión.', stale: 'Esta reserva o sesión ha cambiado. Comprueba tus reservas y elige de nuevo.', unknown: 'No se pudo confirmar el resultado. Comprueba tus reservas antes de volver a intentarlo.', status: 'Estado', attendance: 'Asistencia', source: 'Ver sesión de origen', manage: 'Acceso de cliente', utc: 'Zona horaria:', resource: 'Recurso', original: 'Sesión actual', destination: 'Nueva sesión', reviewReserve: 'Revisar reserva', reviewCancel: 'Revisar cancelación', reviewMove: 'Revisar cambio de sesión', noTargets: 'No hay otras sesiones disponibles.', unavailableSelection: 'Esta selección ya no está disponible. Comprueba tus reservas y elige de nuevo.', complimentary: 'Sesión de cortesía: Sí', fullLabel: 'Completa' },
}


const searchId = z.union([z.string(), z.number().int().positive()]).transform(String).optional().catch(undefined)

export const Route = createFileRoute('/my-bookings')({
  validateSearch: z.object({ workspace: searchId, saved: z.string().optional().catch(undefined), error: z.string().optional().catch(undefined), operation: z.enum(['reserve', 'cancel', 'move']).optional().catch(undefined), booking: searchId, reservation: searchId, targetBookingId: searchId, courtesy: z.string().optional().catch(undefined), idempotencyKey: searchId }),
  loaderDeps: ({ search }) => ({ workspace: search.workspace ?? '', saved: search.saved ?? '', error: search.error ?? '', operation: search.operation ?? '', booking: search.booking ?? '', reservation: search.reservation ?? '', targetBookingId: search.targetBookingId ?? '', courtesy: search.courtesy ?? '', idempotencyKey: search.idempotencyKey ?? '' }),
  loader: ({ deps }) => loadCustomerBookings({ data: { workspace: deps.workspace } }),
  head: () => ({ meta: [{ title: 'My bookings' }] }),
  component: CustomerBookingsPage,
})

function CustomerBookingsPage() {
  const data = Route.useLoaderData()
  const search = Route.useSearch()
  const t = useLabels(labels)
  const locale = useLocale()
  const navigate = useNavigate()
  const [busy, setBusy] = useState(false)
  const [codeBusy, setCodeBusy] = useState<string | null>(null)
  const [codeError, setCodeError] = useState<string | null>(null)
  const [checkIn, setCheckIn] = useState<{ bookingId: string; reservationId: string; code: string; expiresAt: string } | null>(null)
  const codeErrorRef = useRef<HTMLParagraphElement>(null)
  useEffect(() => { if (codeError) codeErrorRef.current?.focus() }, [codeError])
  const feedback = useRef<HTMLElement>(null)
  useEffect(() => {
    if (feedback.current) return feedback.current.focus()
    const id = window.location.hash.slice(1)
    if (id.startsWith('session-') || id === 'sessions-heading') document.getElementById(id)?.focus()
  }, [search.operation, search.saved, search.error])
  const query = useLocation({ select: location => location.searchStr })
  const login = loginReturnTo(search.workspace ? `/my-bookings?workspace=${encodeURIComponent(search.workspace)}` : '/my-bookings')
  if (data.status === 'signed-out') return <div className="mx-auto w-full max-w-3xl px-4 py-8"><h1 className="text-2xl font-bold">{t.title}</h1><p className="mt-6">{t.signedOut} <a className="underline" href={login}>{t.signIn}</a></p></div>
  if (data.status === 'unavailable') return <div className="mx-auto w-full max-w-3xl px-4 py-8">
    <h1 className="text-2xl font-bold">{t.title}</h1>
    <p role="alert" className="mt-6">{t.unavailable}</p>
    <div className="mt-4 flex flex-wrap gap-4">
      <a className="inline-flex min-h-11 items-center rounded-md bg-primary px-4 font-semibold text-primary-foreground" href={`/my-bookings${query}`}>{locale === 'es' ? 'Reintentar' : 'Try again'}</a>
      <a className="inline-flex min-h-11 items-center underline" href="/">{locale === 'es' ? 'Inicio' : 'Home'}</a>
    </div>
  </div>
  const bookings = data.bookings
  const workspace = data.workspace
  const sessions = [...(bookings?.sessions ?? [])].sort((a, b) => Date.parse(a.start) - Date.parse(b.start))
  const reservations = bookings?.reservations ?? []
  const savedReservation = search.saved ? reservations.find((item) => item.id === search.reservation) : undefined
  const savedSession = savedReservation && sessions.find((item) => item.id === savedReservation.bookingId)
  const activeReservation = (booking: string) => reservations.find((item) => item.bookingId === booking && item.status === 'confirmed')
  const reserved = sessions.filter(session => activeReservation(session.id))
  const upcoming = sessions.filter(session => !activeReservation(session.id) && Date.parse(session.start) > data.now!)
  const formatter = (timeZone: string) => new Intl.DateTimeFormat(intlLocale(locale), { dateStyle: 'medium', timeStyle: 'medium', timeZone })
  let zone = bookings?.timeZone || 'UTC'
  let dateTime
  try {
    dateTime = formatter(zone)
  } catch {
    zone = 'UTC'
    dateTime = formatter(zone)
  }
  const format = (value: string) => dateTime.format(new Date(value))
  const status = (value: string) => {
    if (value === 'confirmed' || value === 'cancelled' || value === 'attended' || value === 'absent') return t[value]
    return locale === 'es' ? 'Sin información' : 'Unknown'
  }
  const eligible = (session: (typeof sessions)[number]) => new Date(session.start).getTime() > data.now! && session.confirmed < session.capacity && !activeReservation(session.id)
  const original = sessions.find((session) => session.id === search.booking)
  const target = sessions.find((session) => session.id === search.targetBookingId)
  const reservation = original && activeReservation(original.id)
  const validMove = original && reservation && reservation.id === search.reservation && target && target.id !== original.id &&
    Date.parse(original.start) > data.now! && eligible(target)
  const validReview = original && search.operation && (search.operation === 'reserve'
    ? eligible(original) && (search.courtesy !== 'yes' || data.courtesy?.status === 'available')
    : reservation && reservation.id === search.reservation && (search.operation === 'cancel' || validMove))
  const back = new URLSearchParams({ workspace: workspace?.id ?? '' })
  const backFocus = original && (reservation || upcoming.includes(original)) ? 'session-' + encodeURIComponent(original.id) : 'sessions-heading'
  if (search.operation === 'reserve' && original && validReview && search.courtesy === 'yes') {
    back.set('booking', original.id)
    back.set('courtesy', 'yes')
  }
  if (search.operation === 'move' && validMove && reservation && target) {
    back.set('booking', reservation.bookingId)
    back.set('reservation', reservation.id)
    back.set('targetBookingId', target.id)
  }
  const error = search.error === 'group-session-full' ? t.full : search.error === 'unknown' ? t.unknown : search.error === 'group-session-started' || search.error === 'group-already-reserved' || search.error === 'cancel-too-late' ? t.stale : t.error
  const places = (count: number) => count === 1 ? (locale === 'es' ? '1 plaza disponible' : '1 place remaining') : `${count} ${t.remaining}`
  const details = (session: (typeof sessions)[number]) => <><strong className="font-semibold">{session.entryName || t.sessions}</strong><p className="tabular-nums"><time dateTime={session.start}>{format(session.start)}</time> – <time dateTime={session.end}>{format(session.end)}</time></p><p>{t.resource}: {session.resourceName}</p><p>{places(Math.max(0, session.capacity - session.confirmed))}</p></>
  const csrf = data.csrf ?? ''
  const clientError = (message: string | null) => message ? <p ref={codeErrorRef} tabIndex={-1} role="alert" className="mt-3 outline-none">{message}</p> : null

  async function confirmOperation() {
    if (!workspace || !original || !search.operation || !validReview || busy) return
    setBusy(true)
    try {
      const outcome = await mutateCustomerBooking({ data: { workspaceId: workspace.id, bookingId: original.id, operation: search.operation, reservationId: search.reservation, targetBookingId: search.targetBookingId, courtesy: search.courtesy === 'yes', idempotencyKey: search.idempotencyKey || data.idempotencyKey!, csrf } })
        .catch(() => ({ status: 0, reservationId: null, errorCode: 'unknown' }))
      if (outcome.status === 401) { window.location.assign(login); return }
      if (outcome.status >= 200 && outcome.status < 300) {
        await navigate({ to: '/my-bookings', search: { workspace: workspace.id, saved: search.operation, ...(outcome.reservationId ? { reservation: outcome.reservationId } : {}) } })
        return
      }
      await navigate({ to: '/my-bookings', search: {
        workspace: workspace.id, error: outcome.errorCode ?? 'failed', operation: search.operation, booking: original.id,
        ...(search.reservation ? { reservation: search.reservation } : {}), ...(search.targetBookingId ? { targetBookingId: search.targetBookingId } : {}),
        ...(search.courtesy ? { courtesy: search.courtesy } : {}), idempotencyKey: search.idempotencyKey || data.idempotencyKey!,
      } })
    } finally { setBusy(false) }
  }

  async function loadCheckInCode(bookingId: string, reservationId: string) {
    if (!workspace || codeBusy) return
    setCodeError(null); setCheckIn(null); setCodeBusy(reservationId)
    try {
      const outcome = await fetchCustomerCheckInCode({ data: { workspaceId: workspace.id, bookingId, reservationId, csrf } })
      if (outcome.status === 401) { window.location.assign(login); return }
      if (outcome.code && outcome.expiresAt) {
        setCheckIn({ bookingId, reservationId, code: outcome.code, expiresAt: outcome.expiresAt })
        return
      }
      setCodeError(locale === 'es' ? 'No se pudo obtener el código. Vuelve a intentarlo.' : 'The code could not be created. Try again.')
    } catch {
      setCodeError(locale === 'es' ? 'No se pudo obtener el código. Vuelve a intentarlo.' : 'The code could not be created. Try again.')
    } finally { setCodeBusy(null) }
  }

  if (!workspace) {
    return <div className="mx-auto w-full max-w-3xl px-4 py-8"><h1 className="text-2xl font-bold">{t.title}</h1><p className="mt-2"><a className="underline" href="/customer-grants">{t.manage}</a></p>{data.workspaces.length === 0 ? <p className="mt-6">{t.empty}</p> : <nav aria-label={t.choose} className="mt-6"><h2 className="font-semibold">{t.workspace}</h2><ul className="mt-2 flex flex-wrap gap-4">{data.workspaces.map((item) => <li key={item.id}><a className="underline" href={`/my-bookings?workspace=${encodeURIComponent(item.id)}`}>{item.name}</a></li>)}</ul></nav>}</div>
  }
  return <div className="mx-auto w-full max-w-3xl px-4 py-8">
    <h1 className="text-2xl font-bold">{t.title}</h1>
    <p className="mt-2"><a className="underline" href="/customer-grants">{t.manage}</a></p>
    {data.workspaces.length === 0 ? <p className="mt-6">{t.empty}</p> : <nav aria-label={t.choose} className="mt-6"><h2 className="font-semibold">{t.workspace}</h2><ul className="mt-2 flex flex-wrap gap-4">{data.workspaces.map((item) => <li key={item.id}><a className="underline" aria-current={workspace.id === item.id ? 'page' : undefined} href={`/my-bookings?workspace=${encodeURIComponent(item.id)}`}>{item.name}</a></li>)}</ul></nav>}
    {bookings && data.courtesy && <>
      {savedReservation && savedSession && <section ref={feedback} tabIndex={-1} role="status" className="mt-6"><p>{t.saved}</p><p>{t.utc} {zone}</p>{details(savedSession)}<p>{t.status}: {status(savedReservation.status)}</p></section>}{search.error && <p role="alert" className="mt-6">{error}</p>}
      {search.operation && <section ref={feedback} tabIndex={-1} className="mt-6 border border-border p-4" aria-labelledby="review-heading">
        <h2 id="review-heading" className="text-xl font-semibold">{search.operation === 'reserve' ? t.reviewReserve : search.operation === 'cancel' ? t.reviewCancel : t.reviewMove}</h2>
        <p>{t.utc} {zone}</p>
        {validReview ? <>
          <div className="mt-3"><h3 className="font-semibold">{search.operation === 'reserve' ? t.destination : t.original}</h3>{details(original)}</div>
          {search.operation === 'move' && target && <div className="mt-3"><h3 className="font-semibold">{t.destination}</h3>{details(target)}</div>}
          {search.operation === 'reserve' && search.courtesy === 'yes' && <p className="mt-2">{t.complimentary}</p>}
          <form className="mt-4" noValidate onSubmit={(event) => { event.preventDefault(); void confirmOperation() }}><button className="min-h-11 rounded-md border border-input px-4" type="submit" disabled={busy}>{search.operation === 'reserve' ? t.confirmReserve : search.operation === 'cancel' ? t.confirmCancel : t.confirmMove}</button></form>
        </> : <p className="mt-3">{t.unavailableSelection}</p>}
        <p className="mt-3"><a className="underline" href={`/my-bookings?${back}#${backFocus}`}>{t.back}</a></p>
      </section>}
      <section className="mt-6" aria-labelledby="courtesy-heading"><h2 id="courtesy-heading" className="text-xl font-semibold">{t.courtesy}</h2><p>{t[data.courtesy.status]}{data.courtesy.bookingId && <> · <a className="underline" href={`#session-${encodeURIComponent(data.courtesy.bookingId)}`}>{t.source}</a></>}</p></section>
      {clientError(codeError)}
      <p className="mt-6">{t.utc} {zone}</p>
      {[
        { id: 'reservations-heading', title: t.reservations, items: reserved, empty: t.noReservations },
        { id: 'sessions-heading', title: t.sessions, items: upcoming, empty: t.none },
      ].map(group => <section key={group.id} className="mt-8" aria-labelledby={group.id}>
        <h2 id={group.id} tabIndex={-1} className="text-xl font-semibold">{group.title}</h2>
        {group.items.length === 0 ? <p>{group.empty}</p> : <ul className="mt-4 divide-y divide-border">{group.items.map((session) => {
          const own = activeReservation(session.id)
          const targets = own ? upcoming.filter(eligible) : []
          return <li key={session.id} id={`session-${encodeURIComponent(session.id)}`} tabIndex={-1} className="p-3 break-words odd:bg-muted">{details(session)}
            {own ? <><p>{t.status}: {status(own.status)}{own.attendance && <> · {t.attendance}: {status(own.attendance)}</>}</p>
              {!own.attendance && <div className="mt-3"><button type="button" disabled={codeBusy !== null} onClick={() => void loadCheckInCode(session.id, own.id)} className="min-h-11 rounded-md bg-primary px-4 text-primary-foreground">{codeBusy === own.id ? (locale === 'es' ? 'Cargando…' : 'Loading…') : (locale === 'es' ? 'Mostrar código de asistencia' : 'Show check-in code')}</button>
                {checkIn && checkIn.bookingId === session.id && checkIn.reservationId === own.id ? <section role="status" className="mt-3 space-y-2 rounded-md border border-border p-3">
                  <p>{locale === 'es' ? 'Muestra este código al personal. Caduca el' : 'Show this code to staff. It expires on'} <time dateTime={checkIn.expiresAt}>{format(checkIn.expiresAt)} {zone}</time>.</p>
                  <QRCodeSVG value={checkIn.code} size={256} className="h-auto max-w-full" marginSize={4} title={locale === 'es' ? 'Código de asistencia' : 'Check-in code'} />
                  <label htmlFor={`check-in-code-${session.id}`}>{locale === 'es' ? 'Código para introducir manualmente' : 'Code for manual entry'}</label>
                  <textarea id={`check-in-code-${session.id}`} className="block w-full rounded-md border border-input p-2" rows={4} cols={24} readOnly value={checkIn.code} />
                </section> : null}
              </div>}
              {new Date(session.start).getTime() > data.now! && (targets.length > 0 ? <details open={!search.operation && Boolean(validMove) && search.reservation === own.id} className="mt-4 border-t border-border pt-2">
                <summary className="min-h-11 cursor-pointer py-3 font-semibold">{t.move}</summary>
                <form method="get" action="/my-bookings" className="flex flex-col items-start gap-2"><input type="hidden" name="workspace" value={workspace.id} /><input type="hidden" name="booking" value={session.id} /><input type="hidden" name="reservation" value={own.id} /><input type="hidden" name="operation" value="move" /><fieldset className="min-w-0">
                <legend>{t.target}</legend>
                {targets.map(item => <label key={item.id} className="my-2 flex min-h-11 items-start gap-2">
                  <input className="mt-1" type="radio" name="targetBookingId" value={item.id} required defaultChecked={search.reservation === own.id && search.targetBookingId === item.id} />
                  <span>{item.entryName} · {item.resourceName}<br />{format(item.start)} – {format(item.end)}<br />{places(item.capacity - item.confirmed)}</span>
                </label>)}
              </fieldset><button className="min-h-11 rounded-md border border-input px-4" type="submit">{t.review}</button></form>
              </details> : <p className="mt-4">{t.noTargets}</p>)}
              <form method="get" action="/my-bookings" className="mt-4 border-t border-border pt-3"><input type="hidden" name="workspace" value={workspace.id} /><input type="hidden" name="booking" value={session.id} /><input type="hidden" name="reservation" value={own.id} /><input type="hidden" name="operation" value="cancel" /><button className="min-h-11 font-semibold text-destructive underline" type="submit">{t.cancel}</button></form>
            </> : eligible(session) ? <form method="get" action="/my-bookings" className="mt-3 flex flex-col items-start gap-3"><input type="hidden" name="workspace" value={workspace.id} /><input type="hidden" name="booking" value={session.id} /><input type="hidden" name="operation" value="reserve" />{data.courtesy!.status === 'available' && <label><input type="checkbox" name="courtesy" value="yes" defaultChecked={search.booking === session.id && search.courtesy === 'yes'} /> {t.useCourtesy}</label>}<button className="min-h-11 rounded-md border border-input px-4" type="submit">{t.reserve}</button></form> : <p>{t.fullLabel}</p>}
          </li>
        })}</ul>}
      </section>)}
    </>}
  </div>
}
