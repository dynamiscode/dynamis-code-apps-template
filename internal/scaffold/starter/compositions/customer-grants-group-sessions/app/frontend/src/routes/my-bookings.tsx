import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { useLabels, formatTime, useLocale } from '../lib/locale'
import { handleCustomerBooking, loadCustomerBookings } from '../server/customer-bookings'

const labels = {
  en: { title: 'My bookings', workspace: 'Workspace', choose: 'Choose a workspace', empty: 'No linked workspaces are available.', unavailable: 'Bookings are unavailable. Please try again or contact staff.', signedOut: 'Sign in to see your bookings.', signIn: 'Sign in', courtesy: 'Complimentary session', available: 'Available', reserved: 'Reserved', used: 'Used', sessions: 'Sessions', none: 'No sessions are available.', remaining: 'places remaining', reserve: 'Reserve a place', useCourtesy: 'Use my complimentary session', cancel: 'Cancel reservation', saved: 'Your booking was updated.', error: 'The request could not be completed. Check availability and try again, or contact staff.', status: 'Status', attendance: 'Attendance', session: 'Session', source: 'View source session', noSession: 'Session details unavailable', manage: 'Customer access', utc: 'Times shown in UTC.' },
  es: { title: 'Mis reservas', workspace: 'Espacio de trabajo', choose: 'Elige un espacio de trabajo', empty: 'No hay espacios de trabajo vinculados.', unavailable: 'Las reservas no están disponibles. Inténtalo de nuevo o contacta al personal.', signedOut: 'Inicia sesión para ver tus reservas.', signIn: 'Iniciar sesión', courtesy: 'Sesión de cortesía', available: 'Disponible', reserved: 'Reservada', used: 'Utilizada', sessions: 'Sesiones', none: 'No hay sesiones disponibles.', remaining: 'plazas disponibles', reserve: 'Reservar una plaza', useCourtesy: 'Usar mi sesión de cortesía', cancel: 'Cancelar reserva', saved: 'Tu reserva se actualizó.', error: 'No se pudo completar la solicitud. Comprueba la disponibilidad e inténtalo de nuevo o contacta al personal.', status: 'Estado', attendance: 'Asistencia', session: 'Sesión', source: 'Ver sesión de origen', noSession: 'Detalles de la sesión no disponibles', manage: 'Acceso de cliente', utc: 'Las horas se muestran en UTC.' },
}

export const Route = createFileRoute('/my-bookings')({
  validateSearch: z.object({ workspace: z.string().optional().catch(undefined), saved: z.string().optional().catch(undefined), error: z.string().optional().catch(undefined) }),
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
  return <main className="mx-auto w-full max-w-3xl px-4 py-8">
    <h1 className="text-2xl font-bold">{t.title}</h1>
    <p className="mt-2"><a className="underline" href="/customer-grants">{t.manage}</a></p>
    {data.status === 'signed-out' ? <p className="mt-6">{t.signedOut} <a className="underline" href="/login?return_to=%2Fmy-bookings">{t.signIn}</a></p> : data.status === 'unavailable' ? <p role="alert" className="mt-6">{t.unavailable}</p> : <>
      {data.workspaces.length === 0 ? <p className="mt-6">{t.empty}</p> : <nav aria-label={t.choose} className="mt-6"><h2 className="font-semibold">{t.workspace}</h2><ul className="mt-2 flex flex-wrap gap-4">{data.workspaces.map((workspace) => <li key={workspace.id}><a className="underline" aria-current={data.workspace?.id === workspace.id ? 'page' : undefined} href={`/my-bookings?workspace=${encodeURIComponent(workspace.id)}`}>{workspace.name}</a></li>)}</ul></nav>}
      {data.workspace && data.bookings && data.courtesy && <>
        {search.saved && <p role="status" className="mt-6">{t.saved}</p>}{search.error && <p role="alert" className="mt-6">{t.error}</p>}
        <section className="mt-6" aria-labelledby="courtesy-heading"><h2 id="courtesy-heading" className="text-xl font-semibold">{t.courtesy}</h2><p>{t[data.courtesy.status]}{data.courtesy.bookingId && <> · <a className="underline" href={`#session-${encodeURIComponent(data.courtesy.bookingId)}`}>{t.source}</a></>}</p></section>
        <section className="mt-8" aria-labelledby="sessions-heading"><h2 id="sessions-heading" className="text-xl font-semibold">{t.sessions}</h2><p>{t.utc}</p>
          {data.bookings.sessions.length === 0 ? <p>{t.none}</p> : <ul className="mt-4 space-y-6">{data.bookings.sessions.map((session) => {
            const reservation = data.bookings.reservations.find((item) => item.bookingId === session.id && item.status === 'confirmed')
            return <li key={session.id} id={`session-${encodeURIComponent(session.id)}`} className="border-b border-border pb-6">
              <h3 className="font-semibold">{session.entryName}</h3><p><time dateTime={session.start}>{formatTime(locale, session.start)}</time> – <time dateTime={session.end}>{formatTime(locale, session.end)}</time></p><p>{Math.max(0, session.capacity - session.confirmed)} {t.remaining}</p>
              {reservation ? <><p>{t.status}: {reservation.status}{reservation.attendance && <> · {t.attendance}: {reservation.attendance}</>}</p><form method="post" action="/my-bookings" className="mt-3"><input type="hidden" name="csrf" value={data.csrf} /><input type="hidden" name="workspace" value={data.workspace!.id} /><input type="hidden" name="booking" value={session.id} /><input type="hidden" name="reservation" value={reservation.id} /><input type="hidden" name="idempotencyKey" value={data.idempotencyKey} /><input type="hidden" name="operation" value="cancel" /><button className="min-h-11 rounded-md border border-input px-4" type="submit">{t.cancel}</button></form></> : <form method="post" action="/my-bookings" className="mt-3 flex flex-col items-start gap-3"><input type="hidden" name="csrf" value={data.csrf} /><input type="hidden" name="workspace" value={data.workspace!.id} /><input type="hidden" name="booking" value={session.id} /><input type="hidden" name="idempotencyKey" value={data.idempotencyKey} /><input type="hidden" name="operation" value="reserve" />{data.courtesy!.status === 'available' && <label><input type="checkbox" name="courtesy" value="yes" /> {t.useCourtesy}</label>}<button className="min-h-11 rounded-md border border-input px-4" type="submit">{t.reserve}</button></form>}
            </li>
          })}</ul>}
        </section>
      </>}
    </>}
  </main>
}
