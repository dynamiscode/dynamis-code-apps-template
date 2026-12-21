import type { ClientAttendanceHistory as History } from '../server/client-attendance-history'
import { formatDateTimeMedium, type Locale } from '../lib/locale'

export function ClientAttendanceHistory({ history, unavailable, locale }: { history: History | null; unavailable: boolean; locale: Locale }) {
  if (unavailable) return <p role="status">{locale === 'es' ? 'No se pudo cargar el historial de asistencia.' : 'Attendance history is unavailable.'}</p>
  if (!history) return null
  const outcomes: Record<string, string> = { attended: locale === 'es' ? 'Asistió' : 'Attended', absent: locale === 'es' ? 'Ausente' : 'Absent' }
  return <section aria-labelledby="attendance-history-heading" className="flex flex-col gap-3 rounded-lg border border-border bg-card p-6">
    <h2 id="attendance-history-heading">{locale === 'es' ? 'Historial de asistencia' : 'Attendance history'}</h2>
    {history.length === 0 ? <p>{locale === 'es' ? 'No hay asistencia registrada.' : 'No attendance recorded.'}</p> : <ul className="flex flex-col gap-4">
      {history.map((item) => <li key={item.reservationId}>
        <p>{formatDateTimeMedium(locale, item.startsAt, item.timeZone)} ({item.timeZone}) — {outcomes[item.attendance] ?? item.attendance}</p>
        <ol>{item.events.map((event, index) => <li key={event.id}>
          {index === 0 ? (locale === 'es' ? 'Registrado' : 'Recorded') : (locale === 'es' ? 'Corrección' : 'Correction')}: {outcomes[event.status] ?? event.status} · {formatDateTimeMedium(locale, event.createdAt, item.timeZone)} ({item.timeZone}) · {event.actorUserId == null ? (locale === 'es' ? 'Usuario desconocido' : 'Unknown user') : `${locale === 'es' ? 'Usuario' : 'User'} ${event.actorUserId}`}{event.reason ? ` — ${event.reason}` : ''}
        </li>)}</ol>
      </li>)}
    </ul>}
  </section>
}
