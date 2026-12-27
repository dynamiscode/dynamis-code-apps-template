import { useEffect, useRef, useState } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { z } from 'zod'
import { QRCodeSVG } from 'qrcode.react'
import { useLabels, formatDateTimeMedium, useLocale } from '../lib/locale'
import { fetchCustomerCheckInCode, loadCustomerBookings, mutateCustomerBooking } from '../server/customer-bookings'

const labels = {
  en: { title: 'My bookings', workspace: 'Workspace', choose: 'Choose a workspace', empty: 'No linked workspaces are available.', unavailable: 'Bookings are unavailable. Please try again or contact staff.', signedOut: 'Sign in to see your bookings.', signIn: 'Sign in', courtesy: 'Complimentary session', available: 'Available', reserved: 'Reserved', used: 'Used', sessions: 'Sessions', none: 'No sessions are available.', remaining: 'places remaining', reserve: 'Reserve a place', useCourtesy: 'Use my complimentary session', cancel: 'Cancel reservation', move: 'Change session', target: 'Choose another session', review: 'Review change', confirm: 'Confirm', back: 'Back to sessions', saved: 'Your booking was updated.', error: 'The request could not be completed. Check your selection and try again, or contact staff.', full: 'That session is full. Choose another session.', stale: 'This booking or session has changed. Check your reservations and choose again.', unknown: 'The outcome could not be confirmed. Check your reservations before trying again.', status: 'Status', attendance: 'Attendance', source: 'View source session', manage: 'Customer access', utc: 'Times shown in the workspace time zone.', resource: 'Resource', original: 'Current session', destination: 'New session', reviewReserve: 'Review reservation', reviewCancel: 'Review cancellation', reviewMove: 'Review session change', noTargets: 'No other sessions are available.', unavailableSelection: 'This selection is no longer available. Check your reservations and choose again.', complimentary: 'Complimentary session: Yes', fullLabel: 'Full' },
  es: { title: 'Mis reservas', workspace: 'Espacio de trabajo', choose: 'Elige un espacio de trabajo', empty: 'No hay espacios de trabajo vinculados.', unavailable: 'Las reservas no están disponibles. Inténtalo de nuevo o contacta al personal.', signedOut: 'Inicia sesión para ver tus reservas.', signIn: 'Iniciar sesión', courtesy: 'Sesión de cortesía', available: 'Disponible', reserved: 'Reservada', used: 'Utilizada', sessions: 'Sesiones', none: 'No hay sesiones disponibles.', remaining: 'plazas disponibles', reserve: 'Reservar una plaza', useCourtesy: 'Usar mi sesión de cortesía', cancel: 'Cancelar reserva', move: 'Cambiar de sesión', target: 'Elige otra sesión', review: 'Revisar cambio', confirm: 'Confirmar', back: 'Volver a las sesiones', saved: 'Tu reserva se actualizó.', error: 'No se pudo completar la solicitud. Comprueba tu selección e inténtalo de nuevo o contacta al personal.', full: 'Esa sesión está completa. Elige otra sesión.', stale: 'Esta reserva o sesión ha cambiado. Comprueba tus reservas y elige de nuevo.', unknown: 'No se pudo confirmar el resultado. Comprueba tus reservas antes de volver a intentarlo.', status: 'Estado', attendance: 'Asistencia', source: 'Ver sesión de origen', manage: 'Acceso de cliente', utc: 'Las horas se muestran en la zona horaria del espacio de trabajo.', resource: 'Recurso', original: 'Sesión actual', destination: 'Nueva sesión', reviewReserve: 'Revisar reserva', reviewCancel: 'Revisar cancelación', reviewMove: 'Revisar cambio de sesión', noTargets: 'No hay otras sesiones disponibles.', unavailableSelection: 'Esta selección ya no está disponible. Comprueba tus reservas y elige de nuevo.', complimentary: 'Sesión de cortesía: Sí', fullLabel: 'Completa' },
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
  if (data.status === 'signed-out') return <div className="mx-auto w-full max-w-3xl px-4 py-8"><h1 className="text-2xl font-bold">{t.title}</h1><p className="mt-6">{t.signedOut} <a className="underline" href="/login?return_to=%2Fmy-bookings">{t.signIn}</a></p></div>
  if (data.status === 'unavailable') return <div className="mx-auto w-full max-w-3xl px-4 py-8"><h1 className="text-2xl font-bold">{t.title}</h1><p role="alert" className="mt-6">{t.unavailable}</p></div>
  const bookings = data.bookings
  const workspace = data.workspace
  const sessions = [...(bookings?.sessions ?? [])].sort((a, b) => Date.parse(a.start) - Date.parse(b.start))
  const reservations = bookings?.reservations ?? []
  const savedReservation = search.saved ? reservations.find((item) => item.id === search.reservation) : undefined
  const savedSession = savedReservation && sessions.find((item) => item.id === savedReservation.bookingId)
  const activeReservation = (booking: string) => reservations.find((item) => item.bookingId === booking && item.status === 'confirmed')
  const visibleSessions = sessions.filter(session => activeReservation(session.id) || Date.parse(session.start) > data.now!)
  const eligible = (session: (typeof sessions)[number]) => new Date(session.start).getTime() > data.now! && session.confirmed < session.capacity && !activeReservation(session.id)
  const original = sessions.find((session) => session.id === search.booking)
  const target = sessions.find((session) => session.id === search.targetBookingId)
  const reservation = original && activeReservation(original.id)
  const validReview = original && search.operation && (search.operation === 'reserve' ? !reservation : reservation?.id === search.reservation) && (search.operation !== 'move' || (target && target.id !== original.id))
  const error = search.error === 'group-session-full' ? t.full : search.error === 'unknown' ? t.unknown : search.error === 'group-session-started' || search.error === 'group-already-reserved' || search.error === 'cancel-too-late' ? t.stale : t.error
  const details = (session: (typeof sessions)[number]) => <><strong className="font-semibold">{session.entryName || t.sessions}</strong><p className="tabular-nums"><time dateTime={session.start}>{formatDateTimeMedium(locale, session.start, bookings?.timeZone)}</time> – <time dateTime={session.end}>{formatDateTimeMedium(locale, session.end, bookings?.timeZone)}</time></p><p>{t.resource}: {session.resourceName}</p><p>{Math.max(0, session.capacity - session.confirmed)} {t.remaining}</p></>
  const csrf = data.csrf ?? ''
  const clientError = (message: string | null) => message ? <p ref={codeErrorRef} tabIndex={-1} role="alert" className="mt-3 outline-none">{message}</p> : null

  async function confirmOperation() {
    if (!workspace || !original || !search.operation || !validReview || busy) return
    setBusy(true)
    try {
      const outcome = await mutateCustomerBooking({ data: { workspaceId: workspace.id, bookingId: original.id, operation: search.operation, reservationId: search.reservation, targetBookingId: search.targetBookingId, courtesy: search.courtesy === 'yes', idempotencyKey: search.idempotencyKey || data.idempotencyKey!, csrf } })
      if (outcome.status === 401) { window.location.assign('/login?return_to=%2Fmy-bookings'); return }
      if (outcome.status >= 200 && outcome.status < 300) {
        void navigate({ to: '/my-bookings', search: { workspace: workspace.id, saved: search.operation, ...(outcome.reservationId ? { reservation: outcome.reservationId } : {}) } })
        return
      }
      void navigate({ to: '/my-bookings', search: {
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
      if (outcome.status === 401) { window.location.assign('/login?return_to=%2Fmy-bookings'); return }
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
      {savedReservation && savedSession && <section role="status" className="mt-6"><p>{t.saved}</p>{details(savedSession)}<p>{t.status}: {savedReservation.status}</p></section>}{search.error && <p role="alert" className="mt-6">{error}</p>}
      {search.operation && <section className="mt-6 border border-border p-4" aria-labelledby="review-heading">
        <h2 id="review-heading" className="text-xl font-semibold">{search.operation === 'reserve' ? t.reviewReserve : search.operation === 'cancel' ? t.reviewCancel : t.reviewMove}</h2>
        {validReview ? <>
          <div className="mt-3"><h3 className="font-semibold">{search.operation === 'reserve' ? t.destination : t.original}</h3>{details(original)}</div>
          {search.operation === 'move' && target && <div className="mt-3"><h3 className="font-semibold">{t.destination}</h3>{details(target)}</div>}
          {search.operation === 'reserve' && search.courtesy === 'yes' && <p className="mt-2">{t.complimentary}</p>}
          <form className="mt-4" noValidate onSubmit={(event) => { event.preventDefault(); void confirmOperation() }}><button className="min-h-11 rounded-md border border-input px-4" type="submit" disabled={busy}>{t.confirm} {search.operation === 'reserve' ? t.reserve : search.operation === 'cancel' ? t.cancel : t.move}</button></form>
        </> : <p className="mt-3">{t.unavailableSelection}</p>}
        <p className="mt-3"><a className="underline" href={`/my-bookings?workspace=${encodeURIComponent(workspace.id)}#sessions-heading`}>{t.back}</a></p>
      </section>}
      <section className="mt-6" aria-labelledby="courtesy-heading"><h2 id="courtesy-heading" className="text-xl font-semibold">{t.courtesy}</h2><p>{t[data.courtesy.status]}{data.courtesy.bookingId && <> · <a className="underline" href={`#session-${encodeURIComponent(data.courtesy.bookingId)}`}>{t.source}</a></>}</p></section>
      {clientError(codeError)}
      <section className="mt-8" aria-labelledby="sessions-heading"><h2 id="sessions-heading" className="text-xl font-semibold">{t.sessions}</h2><p>{t.utc} {bookings.timeZone}</p>
        {visibleSessions.length === 0 ? <p>{t.none}</p> : <ul className="mt-4 divide-y divide-border">{visibleSessions.map((session) => {
          const own = activeReservation(session.id)
          const targets = sessions.filter((item) => item.id !== session.id && eligible(item))
          return <li key={session.id} id={`session-${encodeURIComponent(session.id)}`} className="p-4 odd:bg-muted">{details(session)}
            {own ? <><p>{t.status}: {own.status}{own.attendance && <> · {t.attendance}: {own.attendance}</>}</p>
              {!own.attendance && <div className="mt-3"><button type="button" disabled={codeBusy !== null} onClick={() => void loadCheckInCode(session.id, own.id)} className="min-h-11 rounded-md border border-input px-4">{codeBusy === own.id ? (locale === 'es' ? 'Guardando…' : 'Loading…') : (locale === 'es' ? 'Mostrar código de asistencia' : 'Show check-in code')}</button>
                {checkIn && checkIn.bookingId === session.id && checkIn.reservationId === own.id ? <section role="status" className="mt-3 space-y-2 rounded-md border border-border p-3">
                  <p>{locale === 'es' ? 'Muestra este código al personal. Caduca a las' : 'Show this code to staff. It expires at'} <time dateTime={checkIn.expiresAt}>{checkIn.expiresAt}</time>.</p>
                  <QRCodeSVG value={checkIn.code} size={256} marginSize={4} title={locale === 'es' ? 'Código de asistencia' : 'Check-in code'} />
                  <label htmlFor={`check-in-code-${session.id}`}>{locale === 'es' ? 'Código para introducir manualmente' : 'Code for manual entry'}</label>
                  <textarea id={`check-in-code-${session.id}`} rows={4} cols={24} readOnly value={checkIn.code} />
                </section> : null}
              </div>}
              <form method="get" action="/my-bookings" className="mt-3"><input type="hidden" name="workspace" value={workspace.id} /><input type="hidden" name="booking" value={session.id} /><input type="hidden" name="reservation" value={own.id} /><input type="hidden" name="operation" value="cancel" /><button className="min-h-11 rounded-md border border-input px-4" type="submit">{t.cancel}</button></form>
              {new Date(session.start).getTime() > data.now! && (targets.length > 0 ? <form method="get" action="/my-bookings" className="mt-3 flex flex-col items-start gap-2"><input type="hidden" name="workspace" value={workspace.id} /><input type="hidden" name="booking" value={session.id} /><input type="hidden" name="reservation" value={own.id} /><input type="hidden" name="operation" value="move" /><label htmlFor={`target-${own.id}`}>{t.target}</label><select className="min-h-11 max-w-full rounded-md border border-input px-2" id={`target-${own.id}`} name="targetBookingId" defaultValue={search.reservation === own.id ? search.targetBookingId : undefined} required>{targets.map((item) => <option key={item.id} value={item.id}>{item.entryName} · {formatDateTimeMedium(locale, item.start, bookings.timeZone)} · {Math.max(0, item.capacity - item.confirmed)} {t.remaining}</option>)}</select><button className="min-h-11 rounded-md border border-input px-4" type="submit">{t.review}</button></form> : <p>{t.fullLabel}</p>)}
            </> : eligible(session) ? <form method="get" action="/my-bookings" className="mt-3 flex flex-col items-start gap-3"><input type="hidden" name="workspace" value={workspace.id} /><input type="hidden" name="booking" value={session.id} /><input type="hidden" name="operation" value="reserve" />{data.courtesy!.status === 'available' && <label><input type="checkbox" name="courtesy" value="yes" defaultChecked={search.booking === session.id && search.courtesy === 'yes'} /> {t.useCourtesy}</label>}<button className="min-h-11 rounded-md border border-input px-4" type="submit">{t.reserve}</button></form> : <p>{t.fullLabel}</p>}
          </li>
        })}</ul>}
      </section>
    </>}
  </div>
}
