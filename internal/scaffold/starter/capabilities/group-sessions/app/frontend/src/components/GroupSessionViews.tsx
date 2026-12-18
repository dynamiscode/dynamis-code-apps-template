import { buttonVariants } from './ui/button'
import { GroupAttendance } from './GroupAttendance'
import { useLabels, useLocale, withCommonLabels } from '../lib/locale'
import type { WorkspaceSchedulingContext } from '../server/private-ui-types'
import type { GroupRosterResult } from '../server/group-scheduling'

const FIELD_CLASS = 'min-h-11 w-full rounded-md border border-input bg-background px-3 py-2'

const LABELS = withCommonLabels({
  createSession: 'Create session', back: 'Back to schedule', service: 'Service', start: 'Start',
  offset: 'UTC offset for repeated local times', offsetHelp: 'If this time occurs twice, enter its offset, for example -04:00 or -05:00.',
  capacity: 'Capacity', capacityHelp: 'Enter a whole number from 1 to 10,000.', confirmed: 'Confirmed', remaining: 'Remaining',
  full: 'Full', reservations: 'Reservations', empty: 'No reservations yet.', unavailable: 'Reservations are unavailable or you do not have permission to view them.',
  save: 'Save capacity', courtesy: 'Complimentary session', reserved: 'Reserved', used: 'Used', released: 'Released',
  attendance: 'Attendance', history: 'Attendance history', status: 'Status', reason: 'Reason',
  attended: 'Attended', absent: 'Absent', cancelled: 'Cancelled',
}, {
  createSession: 'Crear sesión', back: 'Volver a la agenda', service: 'Servicio', start: 'Inicio',
  offset: 'Desfase UTC para horas locales repetidas', offsetHelp: 'Si esta hora ocurre dos veces, indica su desfase, por ejemplo -04:00 o -05:00.',
  capacity: 'Capacidad', capacityHelp: 'Introduce un número entero de 1 a 10.000.', confirmed: 'Confirmadas', remaining: 'Disponibles',
  full: 'Completa', reservations: 'Reservas', empty: 'Todavía no hay reservas.', unavailable: 'Las reservas no están disponibles o no tienes permiso para verlas.',
  save: 'Guardar capacidad', courtesy: 'Sesión de cortesía', reserved: 'Reservada', used: 'Utilizada', released: 'Liberada',
  attendance: 'Asistencia', history: 'Historial de asistencia', status: 'Estado', reason: 'Motivo',
  attended: 'Asistió', absent: 'No asistió', cancelled: 'Cancelada',
})

type Resource = WorkspaceSchedulingContext['resources'][number]
type Booking = Resource['bookings'][number]

type Common = { base: string; csrf: string; zone: string; resource: Resource }

export function GroupSessionCreate({ base, csrf, zone, resource, entries }: Common & { entries: WorkspaceSchedulingContext['entries'] }) {
  const labels = useLabels(LABELS)
  return <div className="flex max-w-xl flex-col gap-4">
    <a href={base} className="text-primary underline">{labels.back}</a>
    <h1 className="text-2xl font-bold">{labels.createSession}</h1>
    <p>{resource.name} · {zone}</p>
    <form method="post" action={base} className="flex flex-col gap-4">
      <input type="hidden" name="csrf" value={csrf} /><input type="hidden" name="intent" value="group-create" /><input type="hidden" name="resource_id" value={resource.id} />
      <label htmlFor="group-entry">{labels.service}</label><select id="group-entry" name="entry_id" required className={FIELD_CLASS}>{entries.map((entry) => <option key={entry.id} value={entry.id}>{entry.name}</option>)}</select>
      <label htmlFor="group-start">{labels.start} ({zone})</label><input id="group-start" name="start" type="datetime-local" required className={FIELD_CLASS} />
      <label htmlFor="group-offset">{labels.offset}</label><input id="group-offset" name="offset" aria-describedby="group-offset-help" placeholder="-04:00" className={FIELD_CLASS} /><p id="group-offset-help">{labels.offsetHelp}</p>
      <label htmlFor="group-capacity">{labels.capacity}</label><input id="group-capacity" name="capacity" type="number" min="1" max="10000" step="1" required aria-describedby="group-capacity-help" className={FIELD_CLASS} /><p id="group-capacity-help">{labels.capacityHelp}</p>
      <button type="submit" className={buttonVariants({ className: 'min-h-11 w-fit' })}>{labels.createSession}</button>
    </form>
  </div>
}

export function GroupSessionDetail({ base, csrf, zone, resource, booking, roster: data, canUpdate }: Common & { booking: Booking; roster: GroupRosterResult; canUpdate: boolean }) {
  const labels = useLabels(LABELS)
  const locale = useLocale()
  const capacity = booking.capacity ?? 0
  const confirmed = booking.confirmed ?? 0
  const canAttend = data.status === 'ok' && data.canAttend
  const canCorrect = data.status === 'ok' && data.canCorrect
  return <div className="flex max-w-xl flex-col gap-4">
    <a href={base} className="text-primary underline">{labels.back}</a>
    <h1 className="text-2xl font-bold">{booking.entryName}</h1>
    <p>{resource.name} · {booking.startLabel}–{booking.endLabel} · {zone}</p>
    <p>{labels.confirmed}: {confirmed} / {capacity} · {labels.remaining}: {capacity - confirmed}{confirmed >= capacity ? ` · ${labels.full}` : ''}</p>
    <h2 className="text-xl font-semibold">{labels.reservations}</h2>
    {data.status !== 'ok' ? <p role="status">{labels.unavailable}</p> : data.reservations.length === 0 ? <p>{labels.empty}</p> : <ul className="flex flex-col gap-4">{data.reservations.map((reservation, index) => <li key={`${reservation.id || reservation.clientId}-${index}`} className="rounded-md border border-border p-4">
      <p>{reservation.clientName} · {reservation.status === 'cancelled' ? labels.cancelled : reservation.status}</p>
      {reservation.courtesyState && reservation.courtesyState !== 'none' ? <p>{labels.courtesy}: {reservation.courtesyState === 'used' ? labels.used : reservation.courtesyState === 'released' ? labels.released : labels.reserved}</p> : null}
      {reservation.attendance ? <p>{labels.attendance}: {reservation.attendance === 'attended' ? labels.attended : labels.absent}</p> : null}
      {reservation.attendanceEvents && reservation.attendanceEvents.length > 0 ? <div><h3 className="font-semibold">{labels.history}</h3><ul className="mt-1 flex flex-col gap-1">{reservation.attendanceEvents.map((event) => <li key={event.id} className="break-words">{event.createdAt} · {event.status === 'attended' ? labels.attended : labels.absent}{event.reason ? ` · ${labels.reason}: ${event.reason}` : ''}</li>)}</ul></div> : null}
      <GroupAttendance action={base} csrf={csrf} bookingId={booking.id} resourceId={resource.id} reservationId={reservation.id} requestKey={`${reservation.id}-${reservation.attendance || 'new'}-${reservation.attendanceEvents.length}`} attendance={reservation.attendance === 'attended' || reservation.attendance === 'absent' ? reservation.attendance : null} canAttend={canAttend && reservation.status === 'confirmed'} canCorrect={canCorrect && reservation.status === 'confirmed'} locale={locale} />
    </li>)}</ul>}
    {canUpdate ? <form method="post" action={base} className="flex flex-col gap-3">
      <input type="hidden" name="csrf" value={csrf} /><input type="hidden" name="intent" value="group-capacity" /><input type="hidden" name="resource_id" value={resource.id} /><input type="hidden" name="booking_id" value={booking.id} />
      <label htmlFor="group-capacity-edit">{labels.capacity}</label><input id="group-capacity-edit" name="capacity" type="number" min="1" max="10000" step="1" required defaultValue={capacity} className={FIELD_CLASS} />
      <button type="submit" className={buttonVariants({ className: 'min-h-11 w-fit' })}>{labels.save}</button>
    </form> : null}
  </div>
}
