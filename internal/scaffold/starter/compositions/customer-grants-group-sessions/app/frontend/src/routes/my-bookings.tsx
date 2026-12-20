import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { useLabels, formatDateTimeMedium, useLocale } from '../lib/locale'
import { handleCustomerBooking, loadCustomerBookings } from '../server/customer-bookings'

const labels = {
  en: { title: 'My bookings', workspace: 'Workspace', choose: 'Choose a workspace', empty: 'No linked workspaces are available.', unavailable: 'Bookings are unavailable. Please try again or contact staff.', signedOut: 'Sign in to see your bookings.', signIn: 'Sign in', courtesy: 'Complimentary session', available: 'Available', reserved: 'Reserved', used: 'Used', sessions: 'Sessions', none: 'No sessions are available.', remaining: 'places remaining', reserve: 'Reserve a place', useCourtesy: 'Use my complimentary session', cancel: 'Cancel reservation', move: 'Change session', target: 'Choose another session', review: 'Review change', confirm: 'Confirm', back: 'Back to sessions', saved: 'Your booking was updated.', error: 'The request could not be completed. Check your selection and try again, or contact staff.', full: 'That session is full. Choose another session.', stale: 'This booking or session has changed. Check your reservations and choose again.', unknown: 'The outcome could not be confirmed. Check your reservations before trying again.', status: 'Status', attendance: 'Attendance', source: 'View source session', manage: 'Customer access', utc: 'Times shown in the workspace time zone.', resource: 'Resource', original: 'Current session', destination: 'New session', reviewReserve: 'Review reservation', reviewCancel: 'Review cancellation', reviewMove: 'Review session change', noTargets: 'No other sessions are available.', unavailableSelection: 'This selection is no longer available. Check your reservations and choose again.', complimentary: 'Complimentary session selected', fullLabel: 'Full' },
  es: { title: 'Mis reservas', workspace: 'Espacio de trabajo', choose: 'Elige un espacio de trabajo', empty: 'No hay espacios de trabajo vinculados.', unavailable: 'Las reservas no están disponibles. Inténtalo de nuevo o contacta al personal.', signedOut: 'Inicia sesión para ver tus reservas.', signIn: 'Iniciar sesión', courtesy: 'Sesión de cortesía', available: 'Disponible', reserved: 'Reservada', used: 'Utilizada', sessions: 'Sesiones', none: 'No hay sesiones disponibles.', remaining: 'plazas disponibles', reserve: 'Reservar una plaza', useCourtesy: 'Usar mi sesión de cortesía', cancel: 'Cancelar reserva', move: 'Cambiar de sesión', target: 'Elige otra sesión', review: 'Revisar cambio', confirm: 'Confirmar', back: 'Volver a las sesiones', saved: 'Tu reserva se actualizó.', error: 'No se pudo completar la solicitud. Comprueba tu selección e inténtalo de nuevo o contacta al personal.', full: 'Esa sesión está completa. Elige otra sesión.', stale: 'Esta reserva o sesión ha cambiado. Comprueba tus reservas y elige de nuevo.', unknown: 'No se pudo confirmar el resultado. Comprueba tus reservas antes de volver a intentarlo.', status: 'Estado', attendance: 'Asistencia', source: 'Ver sesión de origen', manage: 'Acceso de cliente', utc: 'Las horas se muestran en la zona horaria del espacio de trabajo.', resource: 'Recurso', original: 'Sesión actual', destination: 'Nueva sesión', reviewReserve: 'Revisar reserva', reviewCancel: 'Revisar cancelación', reviewMove: 'Revisar cambio de sesión', noTargets: 'No hay otras sesiones disponibles.', unavailableSelection: 'Esta selección ya no está disponible. Comprueba tus reservas y elige de nuevo.', complimentary: 'Sesión de cortesía seleccionada', fullLabel: 'Completa' },
}

const searchId = z.union([z.string(), z.number().int().positive()]).transform(String).optional().catch(undefined)

export const Route = createFileRoute('/my-bookings')({
  validateSearch: z.object({ workspace: searchId, saved: z.string().optional().catch(undefined), error: z.string().optional().catch(undefined), operation: z.enum(['reserve', 'cancel', 'move']).optional().catch(undefined), booking: searchId, reservation: searchId, targetBookingId: searchId, courtesy: z.string().optional().catch(undefined), idempotencyKey: searchId }),
  loaderDeps: ({ search }) => ({ workspace: search.workspace ?? '' }),
  loader: ({ deps }) => loadCustomerBookings({ data: deps }),
  head: () => ({ meta: [{ title: 'My bookings' }] }),
  server: { handlers: { POST: ({ request }) => handleCustomerBooking(request) } },
  component: CustomerBookingsPage,
})

function CustomerBookingsPage() {
  const data = Route.useLoaderData()
  const search = Route.useSearch()
  const t = useLabels(labels)
  const locale = useLocale()
  if (data.status === 'signed-out') return <div className="mx-auto w-full max-w-3xl px-4 py-8"><h1 className="text-2xl font-bold">{t.title}</h1><p className="mt-6">{t.signedOut} <a className="underline" href="/login?return_to=%2Fmy-bookings">{t.signIn}</a></p></div>
  if (data.status === 'unavailable') return <div className="mx-auto w-full max-w-3xl px-4 py-8"><h1 className="text-2xl font-bold">{t.title}</h1><p role="alert" className="mt-6">{t.unavailable}</p></div>
  const bookings = data.bookings
  const workspace = data.workspace
  const sessions = bookings?.sessions ?? []
  const reservations = bookings?.reservations ?? []
  const savedReservation = search.saved ? reservations.find((item) => item.id === search.reservation) : undefined
  const savedSession = savedReservation && sessions.find((item) => item.id === savedReservation.bookingId)
  const activeReservation = (booking: string) => reservations.find((item) => item.bookingId === booking && item.status === 'confirmed')
  const eligible = (session: (typeof sessions)[number]) => new Date(session.start).getTime() > data.now! && session.confirmed < session.capacity && !activeReservation(session.id)
  const original = sessions.find((session) => session.id === search.booking)
  const target = sessions.find((session) => session.id === search.targetBookingId)
  const reservation = original && activeReservation(original.id)
  const validReview = original && search.operation && (search.operation === 'reserve' ? !reservation : reservation?.id === search.reservation) && (search.operation !== 'move' || (target && target.id !== original.id))
  const error = search.error === 'group-session-full' ? t.full : search.error === 'unknown' ? t.unknown : search.error === 'group-session-started' || search.error === 'group-already-reserved' || search.error === 'cancel-too-late' ? t.stale : t.error
  const details = (session: (typeof sessions)[number]) => <><strong>{session.entryName || t.sessions}</strong><p><time dateTime={session.start}>{formatDateTimeMedium(locale, session.start, bookings?.timeZone)}</time> – <time dateTime={session.end}>{formatDateTimeMedium(locale, session.end, bookings?.timeZone)}</time></p><p>{t.resource}: {session.resourceName}</p><p>{Math.max(0, session.capacity - session.confirmed)} {t.remaining}</p></>
  return <div className="mx-auto w-full max-w-3xl px-4 py-8">
    <h1 className="text-2xl font-bold">{t.title}</h1>
    <p className="mt-2"><a className="underline" href="/customer-grants">{t.manage}</a></p>
    {data.workspaces.length === 0 ? <p className="mt-6">{t.empty}</p> : <nav aria-label={t.choose} className="mt-6"><h2 className="font-semibold">{t.workspace}</h2><ul className="mt-2 flex flex-wrap gap-4">{data.workspaces.map((item) => <li key={item.id}><a className="underline" aria-current={workspace?.id === item.id ? 'page' : undefined} href={`/my-bookings?workspace=${encodeURIComponent(item.id)}`}>{item.name}</a></li>)}</ul></nav>}
    {workspace && bookings && data.courtesy && <>
      {savedReservation && savedSession && <section role="status" className="mt-6"><p>{t.saved}</p>{details(savedSession)}<p>{t.status}: {savedReservation.status}</p></section>}{search.error && <p role="alert" className="mt-6">{error}</p>}
      {search.operation && <section className="mt-6 border border-border p-4" aria-labelledby="review-heading">
        <h2 id="review-heading" className="text-xl font-semibold">{search.operation === 'reserve' ? t.reviewReserve : search.operation === 'cancel' ? t.reviewCancel : t.reviewMove}</h2>
        {validReview ? <>
          <div className="mt-3"><h3 className="font-semibold">{search.operation === 'reserve' ? t.destination : t.original}</h3>{details(original)}</div>
          {search.operation === 'move' && target && <div className="mt-3"><h3 className="font-semibold">{t.destination}</h3>{details(target)}</div>}
          {search.operation === 'reserve' && search.courtesy === 'yes' && <p className="mt-2">{t.complimentary}</p>}
          <form method="post" action="/my-bookings" className="mt-4"><input type="hidden" name="csrf" value={data.csrf} /><input type="hidden" name="workspace" value={workspace.id} /><input type="hidden" name="booking" value={original.id} /><input type="hidden" name="operation" value={search.operation} /><input type="hidden" name="reservation" value={search.reservation ?? ''} /><input type="hidden" name="targetBookingId" value={search.targetBookingId ?? ''} /><input type="hidden" name="courtesy" value={search.courtesy ?? ''} /><input type="hidden" name="idempotencyKey" value={search.idempotencyKey || data.idempotencyKey} /><button className="min-h-11 rounded-md border border-input px-4" type="submit">{t.confirm} {search.operation === 'reserve' ? t.reserve : search.operation === 'cancel' ? t.cancel : t.move}</button></form>
        </> : <p className="mt-3">{t.unavailableSelection}</p>}
        <p className="mt-3"><a className="underline" href={`/my-bookings?workspace=${encodeURIComponent(workspace.id)}#sessions-heading`}>{t.back}</a></p>
      </section>}
      <section className="mt-6" aria-labelledby="courtesy-heading"><h2 id="courtesy-heading" className="text-xl font-semibold">{t.courtesy}</h2><p>{t[data.courtesy.status]}{data.courtesy.bookingId && <> · <a className="underline" href={`#session-${encodeURIComponent(data.courtesy.bookingId)}`}>{t.source}</a></>}</p></section>
      <section className="mt-8" aria-labelledby="sessions-heading"><h2 id="sessions-heading" className="text-xl font-semibold">{t.sessions}</h2><p>{t.utc} {bookings.timeZone}</p>
        {sessions.length === 0 ? <p>{t.none}</p> : <ul className="mt-4 space-y-6">{sessions.filter((session) => activeReservation(session.id) || new Date(session.start).getTime() > data.now!).map((session) => {
          const own = activeReservation(session.id)
          const targets = sessions.filter((item) => item.id !== session.id && eligible(item))
          return <li key={session.id} id={`session-${encodeURIComponent(session.id)}`} className="border-b border-border pb-6">{details(session)}
            {own ? <><p>{t.status}: {own.status}{own.attendance && <> · {t.attendance}: {own.attendance}</>}</p>
              {!own.attendance && <form method="post" action="/my-bookings" className="mt-3"><input type="hidden" name="csrf" value={data.csrf} /><input type="hidden" name="workspace" value={workspace.id} /><input type="hidden" name="booking" value={session.id} /><input type="hidden" name="reservation" value={own.id} /><input type="hidden" name="operation" value="check-in-code" /><button className="min-h-11 rounded-md border border-input px-4" type="submit">{locale === 'es' ? 'Mostrar código de asistencia' : 'Show check-in code'}</button></form>}
              <form method="get" action="/my-bookings" className="mt-3"><input type="hidden" name="workspace" value={workspace.id} /><input type="hidden" name="booking" value={session.id} /><input type="hidden" name="reservation" value={own.id} /><input type="hidden" name="operation" value="cancel" /><button className="min-h-11 rounded-md border border-input px-4" type="submit">{t.cancel}</button></form>
              {new Date(session.start).getTime() > data.now! && (targets.length > 0 ? <form method="get" action="/my-bookings" className="mt-3 flex flex-col items-start gap-2"><input type="hidden" name="workspace" value={workspace.id} /><input type="hidden" name="booking" value={session.id} /><input type="hidden" name="reservation" value={own.id} /><input type="hidden" name="operation" value="move" /><label htmlFor={`target-${own.id}`}>{t.target}</label><select className="min-h-11 max-w-full rounded-md border border-input px-2" id={`target-${own.id}`} name="targetBookingId" defaultValue={search.reservation === own.id ? search.targetBookingId : undefined} required>{targets.map((item) => <option key={item.id} value={item.id}>{item.entryName} · {formatDateTimeMedium(locale, item.start, bookings.timeZone)} · {t.resource}: {item.resourceName}</option>)}</select><button className="min-h-11 rounded-md border border-input px-4" type="submit">{t.review} · {t.move}</button></form> : <p className="mt-3">{t.noTargets}</p>)}
            </> : eligible(session) ? <form method="get" action="/my-bookings" className="mt-3 flex flex-col items-start gap-3"><input type="hidden" name="workspace" value={workspace.id} /><input type="hidden" name="booking" value={session.id} /><input type="hidden" name="operation" value="reserve" />{data.courtesy!.status === 'available' && <label><input type="checkbox" name="courtesy" value="yes" defaultChecked={search.booking === session.id && search.courtesy === 'yes'} /> {t.useCourtesy}</label>}<button className="min-h-11 rounded-md border border-input px-4" type="submit">{t.reserve}</button></form> : <p>{t.fullLabel}</p>}
          </li>
        })}</ul>}
      </section>
    </>}
  </div>
}
