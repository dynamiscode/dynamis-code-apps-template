import { useEffect, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useServerFn } from '@tanstack/react-start'
import { buttonVariants } from './ui/button'
import { GroupAttendance } from './GroupAttendance'
import { CheckInScanner } from './CheckInScanner'
import { formatDateTimeMedium, useLabels, useLocale, withCommonLabels } from '../lib/locale'
import type { GroupSessionMovePreview, WorkspaceSchedulingContext } from '../server/private-ui-types'
import { moveGroupSession, previewGroupSessionMove, type GroupRosterResult } from '../server/group-scheduling'
import type { WorkspaceClientsLoadResult } from '../server/clients'

const FIELD_CLASS = 'min-h-11 w-full rounded-md border border-input bg-background px-3 py-2'

const LABELS = withCommonLabels({
  createSession: 'Create session', back: 'Back to schedule', service: 'Service', start: 'Start',
  offset: 'UTC offset for repeated local times', offsetHelp: 'If this time occurs twice, enter its offset, for example -04:00 or -05:00.',
  capacity: 'Capacity', capacityHelp: 'Enter a whole number from 1 to 10,000.', confirmed: 'Confirmed', remaining: 'Remaining',
  full: 'Full', reservations: 'Reservations', empty: 'No reservations yet.', unavailable: 'Reservations are unavailable or you do not have permission to view them.',
  save: 'Save capacity', courtesy: 'Complimentary session', reserved: 'Reserved', used: 'Used', released: 'Released',
  attendance: 'Attendance', history: 'Attendance history', status: 'Status', reason: 'Reason', actor: 'Recorded by user ID',
  attended: 'Attended', absent: 'Absent', cancelled: 'Cancelled',
  findClient: 'Find a client', search: 'Search', chooseClient: 'Choose a client', reviewReserve: 'Review reservation',
  reviewCancel: 'Review cancellation', reviewMove: 'Review move', target: 'Target session',
  noClients: 'No clients found. Try another search.', clientsUnavailable: 'Clients are unavailable or you do not have permission to view them.',
  courtesyChoice: 'Reserve as a complimentary session', choose: 'Choose',
  moveSession: 'Move session', moveNote: 'Review a proposed time or resource change before confirming. The original session stays unchanged until confirmation.',
  moveResource: 'Target resource', moveStart: 'New start', moveOffset: 'UTC offset for repeated local times',
  moveOffsetHelp: 'If the proposed time occurs twice, enter its offset, for example -04:00 or -05:00.',
  reviewSessionMove: 'Review session move', confirmMove: 'Confirm move', editMove: 'Edit draft',
  originalSession: 'Original session', proposedSession: 'Proposed session', reservationsPreserved: 'Active reservations preserved',
  reminderReplace: 'Pending reservation reminders will be replaced with the new time. Already accepted messages cannot be recalled.',
  noAutoNotice: 'No automatic change notice is sent. Notify affected clients through an approved channel.',
  moveSuccess: 'Session moved. Reservations and history were preserved and pending reminders were replaced. No automatic change notice was sent; notify affected clients through an approved channel.',
  moveAttendanceBlocked: 'Attendance is already recorded. This session cannot move until outcomes are resolved through the audited correction process.',
  moveError: 'The session could not be moved. Review the session and try again.', moveConflict: 'This session changed since it was reviewed. Review the latest session before moving; your draft is preserved.',
  moveOverlap: 'The proposed time overlaps another booking on the target resource.', moveOutsideHours: 'The proposed time is outside the target resource working hours.',
  moveInvalidTime: 'Enter a valid local time. For a repeated local time, enter its UTC offset.', moveAttendanceError: 'Attendance is already recorded. Resolve the session outcomes before moving.',
  moveForbidden: 'You do not have permission to move this session.', moveMissing: 'This session or resource is no longer available.',
}, {
  createSession: 'Crear sesión', back: 'Volver a la agenda', service: 'Servicio', start: 'Inicio',
  offset: 'Desfase UTC para horas locales repetidas', offsetHelp: 'Si esta hora ocurre dos veces, indica su desfase, por ejemplo -04:00 o -05:00.',
  capacity: 'Capacidad', capacityHelp: 'Introduce un número entero de 1 a 10.000.', confirmed: 'Confirmadas', remaining: 'Disponibles',
  full: 'Completa', reservations: 'Reservas', empty: 'Todavía no hay reservas.', unavailable: 'Las reservas no están disponibles o no tienes permiso para verlas.',
  save: 'Guardar capacidad', courtesy: 'Sesión de cortesía', reserved: 'Reservada', used: 'Utilizada', released: 'Liberada',
  attendance: 'Asistencia', history: 'Historial de asistencia', status: 'Estado', reason: 'Motivo', actor: 'Registrado por ID de usuario',
  attended: 'Asistió', absent: 'No asistió', cancelled: 'Cancelada',
  findClient: 'Buscar cliente', search: 'Buscar', chooseClient: 'Elegir cliente', reviewReserve: 'Revisar reserva',
  reviewCancel: 'Revisar cancelación', reviewMove: 'Revisar cambio', target: 'Sesión de destino',
  noClients: 'No se encontraron clientes. Prueba otra búsqueda.', clientsUnavailable: 'Los clientes no están disponibles o no tienes permiso para verlos.',
  courtesyChoice: 'Reservar como sesión de cortesía', choose: 'Elegir',
  moveSession: 'Mover sesión', moveNote: 'Revisa el cambio propuesto de hora o recurso antes de confirmar. La sesión original permanece sin cambios hasta la confirmación.',
  moveResource: 'Recurso de destino', moveStart: 'Nueva hora de inicio', moveOffset: 'Desfase UTC para horas locales repetidas',
  moveOffsetHelp: 'Si la hora propuesta ocurre dos veces, indica su desfase, por ejemplo -04:00 o -05:00.',
  reviewSessionMove: 'Revisar cambio de sesión', confirmMove: 'Confirmar cambio', editMove: 'Editar borrador',
  originalSession: 'Sesión original', proposedSession: 'Sesión propuesta', reservationsPreserved: 'Reservas activas conservadas',
  reminderReplace: 'Los recordatorios pendientes se reemplazarán por la nueva hora. Los mensajes ya aceptados no se pueden recuperar.',
  noAutoNotice: 'No se envía un aviso automático de cambio. Informa a los clientes afectados por un canal aprobado.',
  moveSuccess: 'Sesión movida. Se conservaron las reservas y el historial y se reemplazaron los recordatorios pendientes. No se envió un aviso automático; informa a los clientes afectados por un canal aprobado.',
  moveAttendanceBlocked: 'La asistencia ya está registrada. Esta sesión no se puede mover hasta resolver los resultados mediante el proceso de corrección auditado.',
  moveError: 'No se pudo mover la sesión. Revisa la sesión e inténtalo de nuevo.', moveConflict: 'La sesión cambió desde la revisión. Revisa la sesión más reciente antes de moverla; tu borrador se conserva.',
  moveOverlap: 'La hora propuesta se superpone con otra reserva en el recurso de destino.', moveOutsideHours: 'La hora propuesta está fuera del horario del recurso de destino.',
  moveInvalidTime: 'Introduce una hora local válida. Si se repite, indica su desfase UTC.', moveAttendanceError: 'La asistencia ya está registrada. Resuelve los resultados de la sesión antes de moverla.',
  moveForbidden: 'No tienes permiso para mover esta sesión.', moveMissing: 'Esta sesión o recurso ya no está disponible.',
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

export function GroupSessionDetail({ base, csrf, zone, resource, booking, roster: data, canUpdate, canReserve, canMoveSession, checkinEnabled, resources, clientSearch, clients }: Common & { booking: Booking; roster: GroupRosterResult; canUpdate: boolean; canReserve: boolean; canMoveSession: boolean; checkinEnabled: boolean; resources: Resource[]; clientSearch: string; clients: WorkspaceClientsLoadResult | null }) {
  const labels = useLabels(LABELS)
  const locale = useLocale()
  const queryClient = useQueryClient()
  const previewMoveFn = useServerFn(previewGroupSessionMove)
  const moveSessionFn = useServerFn(moveGroupSession)
  const workspaceId = Number(decodeURIComponent(base.split('/')[2]))
  const [moveResource, setMoveResource] = useState(resource.id)
  const [moveStart, setMoveStart] = useState(booking.startInput)
  const [moveOffset, setMoveOffset] = useState('')
  const [movePreview, setMovePreview] = useState<GroupSessionMovePreview | null>(null)
  const [moveKey, setMoveKey] = useState('')
  const [moveBusy, setMoveBusy] = useState(false)
  const [moveError, setMoveError] = useState<string | null>(null)
  const [moveNotice, setMoveNotice] = useState<string | null>(null)
  const moveErrorRef = useRef<HTMLDivElement>(null)
  const moveNoticeRef = useRef<HTMLParagraphElement>(null)
  useEffect(() => {
    if (moveError) moveErrorRef.current?.focus()
  }, [moveError])
  useEffect(() => {
    if (moveNotice) moveNoticeRef.current?.focus()
  }, [moveNotice])
  useEffect(() => {
    setMoveResource(resource.id)
    setMoveStart(booking.startInput)
    setMoveOffset('')
    setMovePreview(null)
    setMoveKey('')
    setMoveError(null)
    setMoveNotice(null)
  }, [booking.id])
  const capacity = booking.capacity ?? 0
  const confirmed = booking.confirmed ?? 0
  const canAttend = data.status === 'ok' && data.canAttend
  const canCorrect = data.status === 'ok' && data.canCorrect
  const attendanceRecorded = data.status === 'ok' && data.reservations.some((reservation) => reservation.attendance !== '')
  const workspaceBase = base.slice(0, -'/scheduling'.length)
  const targets = resources.flatMap((item) => item.bookings.filter((candidate) => candidate.status === 'group' && candidate.id !== booking.id && (candidate.confirmed ?? 0) < (candidate.capacity ?? 0)).map((candidate) => ({ resource: item, booking: candidate })))
  const selectedTargetResource = resources.find((item) => item.id === moveResource)
  const moveErrorMessage = (status: number, code?: string) => {
    switch (code) {
      case 'booking-overlap': return labels.moveOverlap
      case 'booking-outside-hours': return labels.moveOutsideHours
      case 'group-invalid-time': return labels.moveInvalidTime
      case 'session-attendance-recorded': return labels.moveAttendanceError
      case 'session-version-conflict': return labels.moveConflict
      case 'idempotency-conflict': return labels.moveConflict
      case 'scheduling-not-found': return labels.moveMissing
      case 'forbidden':
      case 'workspace-forbidden': return labels.moveForbidden
      default: return status === 403 ? labels.moveForbidden : labels.moveError
    }
  }
  const refreshScheduling = () => {
    if (Number.isInteger(workspaceId) && workspaceId > 0) void queryClient.invalidateQueries({ queryKey: ['workspace-scheduling', { workspaceId }] })
  }
  async function onReviewMove(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (moveBusy) return
    setMoveBusy(true)
    setMoveError(null)
    setMoveNotice(null)
    try {
      const outcome = await previewMoveFn({
        data: {
          workspaceId, bookingId: booking.id, csrf,
          body: { resourceId: moveResource, start: moveStart, offset: moveOffset.trim(), expectedVersion: booking.version ?? 1 },
        },
      })
      if (outcome.status >= 200 && outcome.status < 300 && outcome.result) {
        setMovePreview(outcome.result)
        setMoveKey((current) => current || crypto.randomUUID())
      } else {
        setMovePreview(null)
        setMoveError(moveErrorMessage(outcome.status, outcome.problem?.code))
        if (outcome.status === 409 || outcome.status === 403) refreshScheduling()
      }
    } catch {
      setMoveError(labels.moveError)
    } finally {
      setMoveBusy(false)
    }
  }
  async function onConfirmMove() {
    if (moveBusy || !movePreview) return
    setMoveBusy(true)
    setMoveError(null)
    setMoveNotice(null)
    try {
      const outcome = await moveSessionFn({
        data: {
          workspaceId, bookingId: booking.id, csrf,
          body: { resourceId: moveResource, start: moveStart, offset: moveOffset.trim(), expectedVersion: movePreview.version, idempotencyKey: moveKey || crypto.randomUUID() },
        },
      })
      if (outcome.status >= 200 && outcome.status < 300 && outcome.result) {
        setMovePreview(null)
        setMoveKey('')
        setMoveResource(outcome.result.newResourceId)
        setMoveNotice(labels.moveSuccess)
        refreshScheduling()
      } else {
        setMovePreview(null)
        setMoveError(moveErrorMessage(outcome.status, outcome.problem?.code))
        if (outcome.status === 409 || outcome.status === 403) refreshScheduling()
      }
    } catch {
      setMoveError(labels.moveError)
    } finally {
      setMoveBusy(false)
    }
  }
  return <div className="flex max-w-xl flex-col gap-4">
    <a href={base} className="text-primary underline">{labels.back}</a>
    <h1 className="text-2xl font-bold">{booking.entryName}</h1>
    <p>{resource.name} · {booking.startLabel}–{booking.endLabel} · {zone}</p>
    <p>{labels.confirmed}: {confirmed} / {capacity} · {labels.remaining}: {capacity - confirmed}{confirmed >= capacity ? ` · ${labels.full}` : ''}</p>
    {canMoveSession ? <section aria-labelledby="group-session-move-title" className="flex flex-col gap-3 rounded-md border border-border p-4">
      <h2 id="group-session-move-title" className="text-xl font-semibold">{labels.moveSession}</h2>
      <p>{labels.moveNote}</p>
      {attendanceRecorded ? <p role="status">{labels.moveAttendanceBlocked}</p> : movePreview ? <div className="flex flex-col gap-3" aria-labelledby="group-session-move-review-title">
        <h3 id="group-session-move-review-title" className="font-semibold">{labels.reviewSessionMove}</h3>
        <p><strong>{labels.originalSession}:</strong> {resource.name} · {booking.startLabel}–{booking.endLabel} · {zone}</p>
        <p><strong>{labels.proposedSession}:</strong> {selectedTargetResource?.name ?? moveResource} · {moveStart} · {zone}</p>
        <p>{labels.reservationsPreserved}: {movePreview.reservations}</p>
        <p>{labels.reminderReplace}</p>
        <p>{labels.noAutoNotice}</p>
        <div className="flex flex-wrap gap-2">
          <button type="button" className={buttonVariants({ className: 'min-h-11' })} disabled={moveBusy} onClick={() => { void onConfirmMove() }}>{labels.confirmMove}</button>
          <button type="button" className={buttonVariants({ variant: 'secondary', className: 'min-h-11' })} disabled={moveBusy} onClick={() => { setMovePreview(null); setMoveError(null) }}>{labels.editMove}</button>
        </div>
      </div> : <form onSubmit={(event) => { void onReviewMove(event) }} className="flex flex-col gap-3" aria-busy={moveBusy}>
        <label htmlFor={`group-move-resource-${booking.id}`}>{labels.moveResource}</label>
        <select id={`group-move-resource-${booking.id}`} value={moveResource} onChange={(event) => { setMoveResource(event.target.value); setMovePreview(null); setMoveKey(''); setMoveNotice(null) }} required className={FIELD_CLASS}>
          {resources.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
        </select>
        <label htmlFor={`group-move-start-${booking.id}`}>{labels.moveStart} ({zone})</label>
        <input id={`group-move-start-${booking.id}`} type="datetime-local" value={moveStart} onChange={(event) => { setMoveStart(event.target.value); setMovePreview(null); setMoveKey(''); setMoveNotice(null) }} required className={FIELD_CLASS} />
        <label htmlFor={`group-move-offset-${booking.id}`}>{labels.moveOffset}</label>
        <input id={`group-move-offset-${booking.id}`} value={moveOffset} placeholder="-04:00" aria-describedby={`group-move-offset-help-${booking.id}`} onChange={(event) => { setMoveOffset(event.target.value); setMovePreview(null); setMoveKey(''); setMoveNotice(null) }} className={FIELD_CLASS} />
        <p id={`group-move-offset-help-${booking.id}`}>{labels.moveOffsetHelp}</p>
        <button type="submit" className={buttonVariants({ className: 'min-h-11 w-fit' })} disabled={moveBusy}>{labels.reviewSessionMove}</button>
      </form>}
      {moveError ? <div ref={moveErrorRef} tabIndex={-1} role="alert" className="outline-none text-destructive">{moveError}</div> : null}
      {moveNotice ? <p ref={moveNoticeRef} tabIndex={-1} role="status" className="outline-none">{moveNotice}</p> : null}
    </section> : attendanceRecorded ? null : null}
    {canReserve && data.status === 'ok' ? <section className="flex flex-col gap-3">
      <h2 className="text-xl font-semibold">{labels.reviewReserve}</h2>
      <form method="get" action={base} className="flex flex-col gap-2">
        <input type="hidden" name="groupSession" value={booking.id} />
        <label htmlFor="group-client-search">{labels.findClient}</label>
        <input id="group-client-search" name="groupClientSearch" type="search" required defaultValue={clientSearch} className={FIELD_CLASS} />
        <button type="submit" className={buttonVariants({ variant: 'secondary', className: 'min-h-11 w-fit' })}>{labels.search}</button>
      </form>
      {clients?.status === 'ok' && clients.clients.clients.length > 0 ? <form method="post" action={base} className="flex flex-col gap-3">
        <input type="hidden" name="csrf" value={csrf} /><input type="hidden" name="intent" value="group-review-reserve" /><input type="hidden" name="booking_id" value={booking.id} /><input type="hidden" name="resource_id" value={resource.id} />
        <label htmlFor="group-client">{labels.chooseClient}</label><select id="group-client" name="client_id" required defaultValue="" className={FIELD_CLASS}><option value="" disabled>{labels.choose}</option>{clients.clients.clients.map((client) => <option key={client.id} value={client.id}>{client.displayName}{client.email ? ` · ${client.email}` : ''}</option>)}</select>
        <label><input type="checkbox" name="courtesy" value="1" /> {labels.courtesyChoice}</label>
        <button type="submit" className={buttonVariants({ className: 'min-h-11 w-fit' })}>{labels.reviewReserve}</button>
      </form> : clients?.status === 'ok' ? <p role="status">{labels.noClients}</p> : clients ? <p role="status">{labels.clientsUnavailable}</p> : null}
    </section> : null}
    {checkinEnabled && canAttend && <CheckInScanner action={base} csrf={csrf} bookingId={booking.id} resourceId={resource.id} locale={locale} />}
    <h2 className="text-xl font-semibold">{labels.reservations}</h2>
    {data.status !== 'ok' ? <p role="status">{labels.unavailable}</p> : data.reservations.length === 0 ? <p>{labels.empty}</p> : <ul className="flex flex-col gap-4">{data.reservations.map((reservation, index) => <li key={`${reservation.id || reservation.clientId}-${index}`} className="rounded-md border border-border p-4">
      <p><a className="text-primary underline" href={`${workspaceBase}/clients/${encodeURIComponent(reservation.clientId)}`}>{reservation.clientName}</a> · {reservation.status === 'cancelled' ? labels.cancelled : reservation.status}</p>
      {reservation.courtesyState && reservation.courtesyState !== 'none' ? <p>{labels.courtesy}: {reservation.courtesyState === 'used' ? labels.used : reservation.courtesyState === 'released' ? labels.released : labels.reserved}</p> : null}
      {reservation.attendance ? <p>{labels.attendance}: {reservation.attendance === 'attended' ? labels.attended : labels.absent}</p> : null}
      {reservation.attendanceEvents && reservation.attendanceEvents.length > 0 ? <div><h3 className="font-semibold">{labels.history}</h3><ul className="mt-1 flex flex-col gap-1">{reservation.attendanceEvents.map((event) => <li key={event.id} className="break-words"><time dateTime={event.createdAt}>{formatDateTimeMedium(locale, event.createdAt, zone)}</time> ({zone}) · {event.status === 'attended' ? labels.attended : labels.absent}{event.actorUserId ? ` · ${labels.actor}: ${event.actorUserId}` : ''}{event.reason ? ` · ${labels.reason}: ${event.reason}` : ''}</li>)}</ul></div> : null}
      <GroupAttendance action={base} csrf={csrf} bookingId={booking.id} resourceId={resource.id} reservationId={reservation.id} requestKey={`${reservation.id}-${reservation.attendance || 'new'}-${reservation.attendanceEvents.length}`} attendance={reservation.attendance === 'attended' || reservation.attendance === 'absent' ? reservation.attendance : null} canAttend={canAttend && reservation.status === 'confirmed'} canCorrect={canCorrect && reservation.status === 'confirmed'} locale={locale} />
      {canUpdate && reservation.status === 'confirmed' ? <div className="mt-3 flex flex-col gap-3">
        <form method="post" action={base}>
          <input type="hidden" name="csrf" value={csrf} /><input type="hidden" name="intent" value="group-review-cancel" /><input type="hidden" name="booking_id" value={booking.id} /><input type="hidden" name="resource_id" value={resource.id} /><input type="hidden" name="reservation_id" value={reservation.id} />
          <button type="submit" className={buttonVariants({ variant: 'secondary', className: 'min-h-11' })}>{labels.reviewCancel}</button>
        </form>
        {targets.length > 0 ? <form method="post" action={base} className="flex flex-col gap-2">
          <input type="hidden" name="csrf" value={csrf} /><input type="hidden" name="intent" value="group-review-move" /><input type="hidden" name="booking_id" value={booking.id} /><input type="hidden" name="resource_id" value={resource.id} /><input type="hidden" name="reservation_id" value={reservation.id} />
          <label htmlFor={`group-target-${reservation.id}`}>{labels.target}</label><select id={`group-target-${reservation.id}`} name="target_booking_id" defaultValue="" required className={FIELD_CLASS}><option value="" disabled>{labels.choose}</option>{targets.map((target) => <option key={target.booking.id} value={target.booking.id}>{target.booking.entryName} · {target.resource.name} · {target.booking.startLabel}–{target.booking.endLabel} · {zone} · {labels.remaining}: {(target.booking.capacity ?? 0) - (target.booking.confirmed ?? 0)}</option>)}</select>
          <button type="submit" className={buttonVariants({ variant: 'secondary', className: 'min-h-11 w-fit' })}>{labels.reviewMove}</button>
        </form> : null}
      </div> : null}
    </li>)}</ul>}
    {canUpdate ? <form method="post" action={base} className="flex flex-col gap-3">
      <input type="hidden" name="csrf" value={csrf} /><input type="hidden" name="intent" value="group-capacity" /><input type="hidden" name="resource_id" value={resource.id} /><input type="hidden" name="booking_id" value={booking.id} />
      <label htmlFor="group-capacity-edit">{labels.capacity}</label><input id="group-capacity-edit" name="capacity" type="number" min="1" max="10000" step="1" required defaultValue={capacity} className={FIELD_CLASS} />
      <button type="submit" className={buttonVariants({ className: 'min-h-11 w-fit' })}>{labels.save}</button>
    </form> : null}
  </div>
}
