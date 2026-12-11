import { NativeSelect } from '../../../components/ui/native-select'
import { alertVariants } from '../../../components/ui/alert'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import { Button, buttonVariants } from '../../../components/ui/button'
import { Input } from '../../../components/ui/input'
import {
  bookWorkspaceScheduling,
  createWorkspaceSchedulingResource,
  loadWorkspaceScheduling,
  moveWorkspaceSchedulingBooking,
  setWorkspaceSchedulingBookingEngagement,
  setWorkspaceSchedulingBookingStatus,
  updateWorkspaceSchedulingHours,
  updateWorkspaceSchedulingResource,
  updateWorkspaceSchedulingTimeZone,
} from '../../../server/scheduling'
import type {
  SchedulingResource,
  SchedulingWorkingHours,
  WorkspaceSchedulingContext,
} from '../../../server/private-ui-types'
import { handleSchedulingCreate } from '../../../server/scheduling-form'

type Locale = 'en' | 'es'

// Legacy scheduling strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Bookable resources',
    signedOut: 'Sign in to view the schedule.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    disabledTitle: 'Scheduling unavailable',
    disabledBody: 'Scheduling is unavailable for this workspace. Ask an administrator if you need access.',
    unavailableTitle: 'Scheduling unavailable',
    unavailableBody: 'Scheduling is not available for this workspace.',
    readOnlyTitle: 'Read-only access',
    readOnlyBody: 'You can view the schedule, but you cannot make changes.',
    save: 'Save', create: 'Create', cancel: 'Cancel', edit: 'Edit', saved: 'Item saved.',
    name: 'Resource name', user: 'Linked workspace member (optional)', noUser: 'No linked member',
    zone: 'Workspace time zone (IANA name)',
    invalid: 'Check the resource name, linked member, or time zone and try again.',
    invalidZone: 'Enter a valid IANA time zone, such as America/Bogota.',
    empty: 'No resources yet.',
    hours: 'Weekly working hours',
    hoursHelp: 'Add one range at a time. To remove a range, clear both times and save.',
    editHours: 'Edit working hours', noHours: 'No working hours set.', range: 'Working hours range',
    day: 'Day', start: 'Start', end: 'End',
    day_0: 'Sunday', day_1: 'Monday', day_2: 'Tuesday', day_3: 'Wednesday',
    day_4: 'Thursday', day_5: 'Friday', day_6: 'Saturday',
    invalidHours: 'Enter valid, non-overlapping ranges with the end after the start.',
    bookings: 'Schedule', history: 'Move history', move: 'Move booking', noBookings: 'No bookings yet.',
    book: 'Book', entry: 'Catalog entry', engagement: 'Engagement', noEngagement: 'No engagement',
    invalidBooking: 'Enter a valid start time.',
    noDuration: 'This catalog entry has no duration.',
    outsideHours: 'The booking is outside working hours.',
    overlap: 'The booking overlaps another booking.',
    done: 'Mark done', cancelled: 'Cancel booking', noShow: 'Mark no-show',
    invalidTransition: 'This booking can no longer be changed that way.',
    notFound: 'That resource or booking could not be found. The schedule has been refreshed.',
    forbidden: 'You do not have permission to make this change.',
    failure: 'The scheduling request could not be completed. Review the current schedule and try again.',
    resourceId: 'Resource ID',
  },
  es: {
    title: 'Recursos reservables',
    signedOut: 'Inicia sesión para ver la agenda.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    disabledTitle: 'Agenda no disponible',
    disabledBody: 'La agenda no está disponible para este espacio de trabajo. Pide acceso a un administrador si lo necesitas.',
    unavailableTitle: 'Agenda no disponible',
    unavailableBody: 'La agenda no está disponible para este espacio de trabajo.',
    readOnlyTitle: 'Acceso de solo lectura',
    readOnlyBody: 'Puedes ver la agenda, pero no puedes hacer cambios.',
    save: 'Guardar', create: 'Crear', cancel: 'Cancelar', edit: 'Editar', saved: 'Elemento guardado.',
    name: 'Nombre del recurso', user: 'Miembro vinculado (opcional)', noUser: 'Sin miembro vinculado',
    zone: 'Zona horaria del espacio de trabajo (nombre IANA)',
    invalid: 'Comprueba el nombre, el miembro vinculado o la zona horaria e inténtalo de nuevo.',
    invalidZone: 'Introduce una zona horaria IANA válida, por ejemplo America/Bogota.',
    empty: 'Todavía no hay recursos.',
    hours: 'Horario semanal de trabajo',
    hoursHelp: 'Añade un intervalo a la vez. Para eliminar uno, borra ambas horas y guarda.',
    editHours: 'Editar horario de trabajo', noHours: 'No hay horario de trabajo.', range: 'Intervalo de trabajo',
    day: 'Día', start: 'Inicio', end: 'Fin',
    day_0: 'Domingo', day_1: 'Lunes', day_2: 'Martes', day_3: 'Miércoles',
    day_4: 'Jueves', day_5: 'Viernes', day_6: 'Sábado',
    invalidHours: 'Introduce intervalos válidos que no se superpongan y cuyo fin sea posterior al inicio.',
    bookings: 'Agenda', history: 'Historial de cambios', move: 'Mover reserva', noBookings: 'Todavía no hay reservas.',
    book: 'Reservar', entry: 'Elemento del catálogo', engagement: 'Gestión', noEngagement: 'Sin gestión',
    invalidBooking: 'Introduce una hora de inicio válida.',
    noDuration: 'Este elemento del catálogo no tiene duración.',
    outsideHours: 'La reserva está fuera del horario de trabajo.',
    overlap: 'La reserva se superpone con otra.',
    done: 'Marcar como realizada', cancelled: 'Cancelar reserva', noShow: 'Marcar como no asistió',
    invalidTransition: 'Esta reserva ya no se puede cambiar de esa manera.',
    notFound: 'No se encontró ese recurso o reserva. La agenda se ha actualizado.',
    forbidden: 'No tienes permiso para hacer este cambio.',
    failure: 'La solicitud de agenda no se pudo completar. Revisa la agenda actual e inténtalo de nuevo.',
    resourceId: 'ID del recurso',
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/scheduling')({
  server: { handlers: { POST: ({ request, params }) => handleSchedulingCreate(request, params.workspaceId) } },
  validateSearch: (search: Record<string, unknown>): { saved?: string } => ({ saved: search.saved === '1' ? '1' : undefined }),
  head: () => ({ meta: [{ title: 'Bookable resources' }] }),
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadWorkspaceScheduling({ data: { workspaceId } }).then((result) => {
      if (result.status === 'signed-out') {
        throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
      }
      return result
    })
  },
  component: SchedulingPage,
})

type HoursRow = { weekday: string; start: string; end: string }

function SchedulingPage() {
  const data = Route.useLoaderData()
  const params = Route.useParams()
  const search = Route.useSearch()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const errorRef = useRef<HTMLDivElement>(null)

  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(search.saved ? labels.saved : null)
  const [zoneDraft, setZoneDraft] = useState(data.status === 'ok' ? data.context.timeZone : '')
  const [createName, setCreateName] = useState('')
  const [createUser, setCreateUser] = useState('')
  const [targetId, setTargetId] = useState('')
  const [targetName, setTargetName] = useState('')
  const [targetUser, setTargetUser] = useState('')
  const [bookingEntry, setBookingEntry] = useState<Record<string, string>>({})
  const [bookingStart, setBookingStart] = useState<Record<string, string>>({})
  const [bookingEngagement, setBookingEngagement] = useState<Record<string, string>>({})
  const [moveStart, setMoveStart] = useState<Record<string, string>>({})
  const [editName, setEditName] = useState<Record<string, string>>({})
  const [editUser, setEditUser] = useState<Record<string, string>>({})
  const [engagementChoice, setEngagementChoice] = useState<Record<string, string>>({})

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  const context: WorkspaceSchedulingContext | null = data.status === 'ok' ? data.context : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''

  useEffect(() => {
    if (context) setZoneDraft(context.timeZone)
  }, [context?.timeZone])
  useEffect(() => { setError(null); setNotice(search.saved ? labels.saved : null) }, [workspaceId, search.saved, labels.saved])

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }
  if (data.status === 'unavailable') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <div role="alert" className={alertVariants({ variant: 'warning', className: 'mt-4 outline-none' })}>
          <span><strong>{labels.unavailableTitle}.</strong> {labels.unavailableBody}</span>
        </div>
      </main>
    )
  }

  const enabled = Boolean(context?.schedulingEnabled)
  const canCreateResource = Boolean(context?.canCreateResource && enabled)
  const canUpdateResource = Boolean(context?.canUpdateResource && enabled)
  const canUpdateHours = Boolean(context?.canUpdateHours && enabled)
  const canCreateBooking = Boolean(context?.canCreateBooking && enabled)
  const readOnly = Boolean(context?.readOnly) || !enabled
  const members = context?.members ?? []
  const entries = context?.entries ?? []
  const engagements = context?.engagements ?? []
  const resources = context?.resources ?? []
  const zone = context?.timeZone ?? ''

  function showProblem(code: string | undefined, status: number) {
    if (code === 'booking-overlap') { setError(labels.overlap); return }
    if (code === 'booking-outside-hours') { setError(labels.outsideHours); return }
    if (code === 'booking-no-duration') { setError(labels.noDuration); return }
    if (code === 'booking-invalid') { setError(labels.invalidBooking); return }
    if (code === 'booking-invalid-transition') { setError(labels.invalidTransition); void router.invalidate(); return }
    if (code === 'scheduling-invalid-zone') { setError(labels.invalidZone); return }
    if (code === 'scheduling-invalid-hours') { setError(labels.invalidHours); return }
    if (code === 'scheduling-invalid') { setError(labels.invalid); return }
    if (code === 'scheduling-not-found') { setError(labels.notFound); void router.invalidate(); return }
    if (code === 'forbidden' || code === 'workspace-forbidden' || status === 403) { setError(labels.forbidden); return }
    if (status === 401) { void router.invalidate(); return }
    setError(labels.failure)
  }

  async function run(key: string, action: () => Promise<{ status: number; problem: { code?: string } | null }>) {
    setBusy(key)
    setError(null)
    try {
      const outcome = await action()
      if (outcome.status >= 200 && outcome.status < 300) {
        setNotice(labels.saved)
        void router.invalidate()
      } else {
        setNotice(null)
        showProblem(outcome.problem?.code, outcome.status)
      }
    } catch {
      setNotice(null)
      setError(labels.failure)
    } finally {
      setBusy(null)
    }
  }

  const fieldClass = 'mt-1 min-h-11 w-full max-w-md'
  const selectClass = 'mt-1 min-h-11 w-full max-w-md'

  const userSelect = (props: { id: string; value: string; onChange: (value: string) => void }) => (
    <div>
      <label htmlFor={props.id} className="mt-1 block font-medium">{labels.user}</label>
      <NativeSelect id={props.id} name="user_id" value={props.value} onChange={(e) => props.onChange(e.target.value)} className={selectClass}>
        <option value="">{labels.noUser}</option>
        {members.map((member) => (
          <option key={member.id} value={member.id}>{member.email}</option>
        ))}
      </NativeSelect>
    </div>
  )

  const engagementSelect = (props: { id: string; value: string; onChange: (value: string) => void }) => (
    <div>
      <label htmlFor={props.id} className="mt-1 block font-medium">{labels.engagement}</label>
      <NativeSelect id={props.id} name="engagement_id" value={props.value} onChange={(e) => props.onChange(e.target.value)} className={selectClass}>
        <option value="">{labels.noEngagement}</option>
        {engagements.map((option) => (
          <option key={option.id} value={option.id}>{option.label}</option>
        ))}
      </NativeSelect>
    </div>
  )

  const onZone = (event: FormEvent) => {
    event.preventDefault()
    void run('zone', () => updateWorkspaceSchedulingTimeZone({ data: { workspaceId, body: { timeZone: zoneDraft }, csrf } }))
  }

  const onCreate = (event: FormEvent) => {
    event.preventDefault()
    void run('create', () =>
      createWorkspaceSchedulingResource({
        data: { workspaceId, body: { name: createName, userId: createUser === '' ? null : createUser }, csrf },
      }),
    )
  }

  const onTarget = (event: FormEvent) => {
    event.preventDefault()
    void run('target', () =>
      updateWorkspaceSchedulingResource({
        data: {
          workspaceId,
          resourceId: targetId.trim(),
          body: { name: targetName, userId: targetUser === '' ? null : targetUser },
          csrf,
        },
      }),
    )
  }

  const onBook = (event: FormEvent, resource: SchedulingResource) => {
    event.preventDefault()
    const entryId = bookingEntry[resource.id] ?? entries[0]?.id ?? ''
    const engagementId = bookingEngagement[resource.id] ?? ''
    void run(`book-${resource.id}`, () =>
      bookWorkspaceScheduling({
        data: {
          workspaceId,
          resourceId: resource.id,
          body: { entryId, start: bookingStart[resource.id] ?? '', engagementId: engagementId === '' ? null : engagementId },
          csrf,
        },
      }),
    )
  }

  const onMove = (event: FormEvent, resourceId: string, bookingId: string, startInput: string) => {
    event.preventDefault()
    void run(`move-${bookingId}`, () =>
      moveWorkspaceSchedulingBooking({
        data: { workspaceId, resourceId, bookingId, body: { start: moveStart[bookingId] ?? startInput }, csrf },
      }),
    )
  }

  const onStatus = (resourceId: string, bookingId: string, status: string) => {
    void run(`status-${bookingId}-${status}`, () =>
      setWorkspaceSchedulingBookingStatus({ data: { workspaceId, resourceId, bookingId, body: { status }, csrf } }),
    )
  }

  const onEngagement = (event: FormEvent, bookingId: string, current: string) => {
    event.preventDefault()
    const choice = engagementChoice[bookingId] ?? current
    void run(`engagement-${bookingId}`, () =>
      setWorkspaceSchedulingBookingEngagement({
        data: { workspaceId, bookingId, body: { engagementId: choice === '' ? null : choice }, csrf },
      }),
    )
  }

  const onEdit = (event: FormEvent, resource: SchedulingResource) => {
    event.preventDefault()
    const userId = editUser[resource.id] ?? resource.userId ?? ''
    void run(`edit-${resource.id}`, () =>
      updateWorkspaceSchedulingResource({
        data: {
          workspaceId,
          resourceId: resource.id,
          body: { name: editName[resource.id] ?? resource.name, userId: userId === '' ? null : userId },
          csrf,
        },
      }),
    )
  }

  return (
    <div className="flex flex-col gap-6">
      <div className="feature-list-heading flex flex-wrap items-start justify-between gap-3">
        <h1 className="text-2xl font-bold">{labels.title}</h1>
      </div>

      {!enabled ? (
        <div role="alert" className={alertVariants({ variant: 'warning', className: 'outline-none' })}>
          <span><strong>{labels.disabledTitle}.</strong> {labels.disabledBody}</span>
        </div>
      ) : readOnly ? (
        <p role="status" className={alertVariants({ className: 'outline-none' })}>
          <span><strong>{labels.readOnlyTitle}.</strong> {labels.readOnlyBody}</span>
        </p>
      ) : null}

      {notice ? (
        <p role="status" className={alertVariants({ variant: 'success', className: 'outline-none' })}><span>{notice}</span></p>
      ) : null}
      {error ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{error}</span>
        </div>
      ) : null}

      {context?.canReadResources ? (
        <p>{labels.zone}: {zone}</p>
      ) : null}

      {canUpdateHours ? (
        <section aria-labelledby="scheduling-zone-title" className="rounded-lg border bg-card text-card-foreground shadow-xl max-w-xl">
          <div className="p-6">
            <h2 id="scheduling-zone-title" className="text-lg font-semibold">{labels.zone}</h2>
            <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`} className="mt-4 flex flex-col gap-4" noValidate onSubmit={onZone}>
              <input type="hidden" name="csrf" value={csrf} />
              <input type="hidden" name="intent" value="zone" />
              <div>
                <label htmlFor="scheduling-zone" className="mt-1 block font-medium">{labels.zone}</label>
                <Input
                  id="scheduling-zone" name="time_zone" type="text" required autoComplete="off"
                  value={zoneDraft} onChange={(e) => setZoneDraft(e.target.value)} className={fieldClass}
                />
              </div>
              <Button type="submit" className="min-h-11 w-fit" disabled={busy !== null}>{labels.save}</Button>
            </form>
          </div>
        </section>
      ) : null}

      {canCreateResource ? (
        <section aria-labelledby="scheduling-create-title" className="rounded-lg border bg-card text-card-foreground shadow-xl max-w-xl">
          <div className="p-6">
            <h2 id="scheduling-create-title" className="text-lg font-semibold">{labels.create}</h2>
            <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`} className="mt-4 flex flex-col gap-4" noValidate onSubmit={onCreate}>
              <input type="hidden" name="csrf" value={csrf} />
              <div>
                <label htmlFor="scheduling-create-name" className="mt-1 block font-medium">{labels.name}</label>
                <Input
                  id="scheduling-create-name" name="name" type="text" required autoComplete="off"
                  value={createName} onChange={(e) => setCreateName(e.target.value)} className={fieldClass}
                />
              </div>
              {userSelect({ id: 'scheduling-create-user', value: createUser, onChange: setCreateUser })}
              <Button type="submit" className="min-h-11 w-fit" disabled={busy !== null}>{labels.create}</Button>
            </form>
          </div>
        </section>
      ) : null}

      {!context?.canReadResources && canUpdateResource ? (
        <section aria-labelledby="scheduling-target-title" className="rounded-lg border bg-card text-card-foreground shadow-xl max-w-xl">
          <div className="p-6">
            <h2 id="scheduling-target-title" className="text-lg font-semibold">{labels.edit}</h2>
            <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`} className="mt-4 flex flex-col gap-4" noValidate onSubmit={onTarget}>
              <input type="hidden" name="csrf" value={csrf} />
              <input type="hidden" name="intent" value="edit" />
              <div>
                <label htmlFor="scheduling-target-id" className="mt-1 block font-medium">{`${labels.name} ID`}</label>
                <Input
                  id="scheduling-target-id" name="resource_id" type="text" required autoComplete="off"
                  value={targetId} onChange={(e) => setTargetId(e.target.value)} className={fieldClass}
                />
              </div>
              <div>
                <label htmlFor="scheduling-target-name" className="mt-1 block font-medium">{labels.name}</label>
                <Input
                  id="scheduling-target-name" name="name" type="text" required autoComplete="off"
                  value={targetName} onChange={(e) => setTargetName(e.target.value)} className={fieldClass}
                />
              </div>
              {userSelect({ id: 'scheduling-target-user', value: targetUser, onChange: setTargetUser })}
              <Button type="submit" className="min-h-11 w-fit" disabled={busy !== null}>{labels.save}</Button>
            </form>
          </div>
        </section>
      ) : null}

      {context?.canReadResources ? (
        resources.length === 0 ? (
          <p role="status">{labels.empty}</p>
        ) : (
          <ul className="flex flex-col gap-6">
            {resources.map((resource) => (
              <li key={resource.id} className="rounded-lg border bg-card text-card-foreground shadow-xl">
                <div className="p-6 flex flex-col gap-4">
                  <h2 className="text-lg font-semibold break-words">{resource.name}</h2>
                  {resource.userId ? <p className="break-words">{members.find((m) => m.id === resource.userId)?.email ?? ''}</p> : null}

                  {context.canReadBookings ? (
                    <section aria-label={labels.bookings}>
                      <h3 className="font-semibold">{labels.bookings}</h3>
                      {resource.bookings.length === 0 ? (
                        <p>{labels.noBookings}</p>
                      ) : (
                        <ul className="flex flex-col gap-4">
                          {resource.bookings.map((booking) => (
                            <li key={booking.id} className="flex flex-col gap-2">
                              <p className="break-words">
                                {booking.startLabel}–{booking.endLabel}: {booking.entryName} ({booking.status})
                              </p>
                              {booking.history.length > 0 ? (
                                <details>
                                  <summary className={buttonVariants({ variant: 'outline', size: 'sm', className: 'min-h-11' })}>{labels.history}</summary>
                                  <ul className="mt-2 flex flex-col gap-1">
                                    {booking.history.map((move, index) => (
                                      <li key={index} className="break-words">
                                        {move.oldLabel} → {move.newLabel}; {move.actorEmail || move.actorId || ''}; {move.movedLabel}
                                      </li>
                                    ))}
                                  </ul>
                                </details>
                              ) : null}
                              {booking.engagementId && booking.engagementLabel ? (
                                <p>
                                  <a
                                    className="text-primary underline underline-offset-4 hover:text-primary/80 break-words"
                                    href={engagements.find((o) => o.id === booking.engagementId)?.clientUrl ?? '#'}
                                  >
                                    {booking.engagementLabel}
                                  </a>
                                </p>
                              ) : null}
                              {booking.canMove && enabled ? (
                                <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`} className="flex flex-wrap items-end gap-3" noValidate onSubmit={(e) => onMove(e, resource.id, booking.id, booking.startInput)}>
                                  <input type="hidden" name="csrf" value={csrf} />
                                  <input type="hidden" name="intent" value="move" />
                                  <input type="hidden" name="resource_id" value={resource.id} />
                                  <input type="hidden" name="booking_id" value={booking.id} />
                                  <div>
                                    <label htmlFor={`booking-start-${booking.id}`} className="block font-medium">
                                      {`${labels.start} (${zone})`}
                                    </label>
                                    <Input
                                      id={`booking-start-${booking.id}`} name="start" type="datetime-local" required
                                      value={moveStart[booking.id] ?? booking.startInput}
                                      onChange={(e) => setMoveStart((prev) => ({ ...prev, [booking.id]: e.target.value }))}
                                      className="mt-1 min-h-11 w-full max-w-xs"
                                    />
                                  </div>
                                  <Button type="submit" variant="secondary" size="sm" className="min-h-11" disabled={busy !== null}>{labels.move}</Button>
                                  <a className={buttonVariants({ variant: 'secondary', size: 'sm', className: 'min-h-11' })} href={`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`}>{labels.cancel}</a>
                                </form>
                              ) : null}
                              {context.canUpdateBooking && context.canChangeEngagement && engagements.length > 0 && enabled ? (
                                <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`} className="flex flex-wrap items-end gap-3" noValidate onSubmit={(e) => onEngagement(e, booking.id, booking.engagementId ?? '')}>
                                  <input type="hidden" name="csrf" value={csrf} />
                                  <input type="hidden" name="intent" value="engagement" />
                                  <input type="hidden" name="booking_id" value={booking.id} />
                                  {engagementSelect({
                                    id: `booking-engagement-${booking.id}`,
                                    value: engagementChoice[booking.id] ?? booking.engagementId ?? '',
                                    onChange: (value) => setEngagementChoice((prev) => ({ ...prev, [booking.id]: value })),
                                  })}
                                  <Button type="submit" variant="secondary" size="sm" className="min-h-11" disabled={busy !== null}>{labels.save}</Button>
                                </form>
                              ) : null}
                              {booking.canStatus && enabled ? (
                                <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`} className="flex flex-wrap gap-2" onSubmit={(event) => {
                                  event.preventDefault()
                                  const submitter = (event.nativeEvent as SubmitEvent).submitter
                                  if (submitter instanceof HTMLButtonElement) onStatus(resource.id, booking.id, submitter.value)
                                }}>
                                  <input type="hidden" name="csrf" value={csrf} />
                                  <input type="hidden" name="intent" value="status" />
                                  <input type="hidden" name="resource_id" value={resource.id} />
                                  <input type="hidden" name="booking_id" value={booking.id} />
                                  <Button type="submit" name="status" value="done" variant="secondary" size="sm" className="min-h-11" disabled={busy !== null}>{labels.done}</Button>
                                  <Button type="submit" name="status" value="cancelled" variant="secondary" size="sm" className="min-h-11" disabled={busy !== null}>{labels.cancelled}</Button>
                                  <Button type="submit" name="status" value="no-show" variant="secondary" size="sm" className="min-h-11" disabled={busy !== null}>{labels.noShow}</Button>
                                </form>
                              ) : null}
                            </li>
                          ))}
                        </ul>
                      )}
                    </section>
                  ) : null}

                  {canCreateBooking ? (
                    <details>
                      <summary className={buttonVariants({ variant: 'secondary', size: 'sm', className: 'min-h-11 w-fit' })}>{labels.book}</summary>
                      <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`} className="mt-4 flex flex-col gap-4" noValidate onSubmit={(e) => onBook(e, resource)}>
                        <input type="hidden" name="csrf" value={csrf} />
                        <input type="hidden" name="intent" value="book" />
                        <input type="hidden" name="resource_id" value={resource.id} />
                        <div>
                          <label htmlFor={`booking-entry-${resource.id}`} className="mt-1 block font-medium">{labels.entry}</label>
                          <NativeSelect
                            id={`booking-entry-${resource.id}`} name="entry_id" required
                            value={bookingEntry[resource.id] ?? entries[0]?.id ?? ''}
                            onChange={(e) => setBookingEntry((prev) => ({ ...prev, [resource.id]: e.target.value }))}
                            className={selectClass}
                          >
                            {entries.map((entry) => (
                              <option key={entry.id} value={entry.id}>{entry.name}</option>
                            ))}
                          </NativeSelect>
                        </div>
                        {engagements.length > 0
                          ? engagementSelect({
                              id: `booking-new-engagement-${resource.id}`,
                              value: bookingEngagement[resource.id] ?? '',
                              onChange: (value) => setBookingEngagement((prev) => ({ ...prev, [resource.id]: value })),
                            })
                          : null}
                        <div>
                          <label htmlFor={`booking-new-start-${resource.id}`} className="mt-1 block font-medium">
                            {`${labels.start} (${zone})`}
                          </label>
                          <Input
                            id={`booking-new-start-${resource.id}`} name="start" type="datetime-local" required
                            value={bookingStart[resource.id] ?? ''}
                            onChange={(e) => setBookingStart((prev) => ({ ...prev, [resource.id]: e.target.value }))}
                            className={fieldClass}
                          />
                        </div>
                        <Button type="submit" className="min-h-11 w-fit" disabled={busy !== null}>{labels.book}</Button>
                      </form>
                    </details>
                  ) : null}

                  {context.canReadHours ? (
                    <section aria-label={labels.hours}>
                      <h3 className="font-semibold">{labels.hours}</h3>
                      {resource.workingHours.length === 0 ? (
                        <p>{labels.noHours}</p>
                      ) : (
                        <ul>
                          {resource.workingHours.map((hours, index) => (
                            <li key={index}>{labels[`day_${hours.weekday}`]}: {hours.start}–{hours.end}</li>
                          ))}
                        </ul>
                      )}
                    </section>
                  ) : null}

                  {canUpdateHours ? (
                    <HoursEditor
                      resourceId={resource.id}
                      action={`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`}
                      csrf={csrf}
                      initial={resource.workingHours}
                      labels={labels}
                      disabled={busy !== null}
                      onSave={(rows) =>
                        run(`hours-${resource.id}`, () =>
                          updateWorkspaceSchedulingHours({
                            data: {
                              workspaceId,
                              resourceId: resource.id,
                              body: { hours: rows.map((row) => ({ weekday: Number(row.weekday), start: row.start, end: row.end })) },
                              csrf,
                            },
                          }),
                        )
                      }
                    />
                  ) : null}

                  {canUpdateResource ? (
                    <details>
                      <summary className={buttonVariants({ variant: 'secondary', size: 'sm', className: 'min-h-11 w-fit' })}>{labels.edit}</summary>
                      <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`} className="mt-4 flex flex-col gap-4" noValidate onSubmit={(e) => onEdit(e, resource)}>
                        <input type="hidden" name="csrf" value={csrf} />
                        <input type="hidden" name="intent" value="edit" />
                        <input type="hidden" name="resource_id" value={resource.id} />
                        <div>
                          <label htmlFor={`scheduling-edit-name-${resource.id}`} className="mt-1 block font-medium">{labels.name}</label>
                          <Input
                            id={`scheduling-edit-name-${resource.id}`} name="name" type="text" required autoComplete="off"
                            value={editName[resource.id] ?? resource.name}
                            onChange={(e) => setEditName((prev) => ({ ...prev, [resource.id]: e.target.value }))}
                            className={fieldClass}
                          />
                        </div>
                        {userSelect({
                          id: `scheduling-edit-user-${resource.id}`,
                          value: editUser[resource.id] ?? resource.userId ?? '',
                          onChange: (value) => setEditUser((prev) => ({ ...prev, [resource.id]: value })),
                        })}
                        <Button type="submit" className="min-h-11 w-fit" disabled={busy !== null}>{labels.save}</Button>
                      </form>
                    </details>
                  ) : null}
                </div>
              </li>
            ))}
          </ul>
        )
      ) : null}
    </div>
  )
}

function HoursEditor(props: {
  resourceId: string
  action: string
  csrf: string
  initial: SchedulingWorkingHours[]
  labels: Record<string, string>
  disabled: boolean
  onSave: (rows: HoursRow[]) => void
}) {
  const { labels } = props
  const [rows, setRows] = useState<HoursRow[]>(() => [
    ...props.initial.map((h) => ({ weekday: String(h.weekday), start: h.start, end: h.end })),
    { weekday: '1', start: '', end: '' },
  ])
  const update = (index: number, patch: Partial<HoursRow>) =>
    setRows((prev) => prev.map((row, i) => (i === index ? { ...row, ...patch } : row)))

  return (
    <details>
      <summary className={buttonVariants({ variant: 'secondary', size: 'sm', className: 'min-h-11 w-fit' })}>{labels.editHours}</summary>
      <form
        method="post"
        action={props.action}
        className="mt-4 flex flex-col gap-4"
        noValidate
        onSubmit={(event) => {
          event.preventDefault()
          props.onSave(rows)
        }}
      >
        <input type="hidden" name="csrf" value={props.csrf} />
        <input type="hidden" name="intent" value="hours" />
        <input type="hidden" name="resource_id" value={props.resourceId} />
        <p className="text-sm opacity-80">{labels.hoursHelp}</p>
        {rows.map((row, index) => (
          <fieldset key={index} className="flex flex-wrap gap-3 items-end">
            <legend className="sr-only">{labels.range}</legend>
            <div>
              <label htmlFor={`scheduling-hours-${props.resourceId}-${index}-day`} className="block font-medium">{labels.day}</label>
              <NativeSelect
                id={`scheduling-hours-${props.resourceId}-${index}-day`} name="weekday"
                value={row.weekday} onChange={(e) => update(index, { weekday: e.target.value })}
                className="mt-1 min-h-11 w-full max-w-xs"
              >
                {[0, 1, 2, 3, 4, 5, 6].map((day) => (
                  <option key={day} value={String(day)}>{labels[`day_${day}`]}</option>
                ))}
              </NativeSelect>
            </div>
            <div>
              <label htmlFor={`scheduling-hours-${props.resourceId}-${index}-start`} className="block font-medium">{labels.start}</label>
              <Input
                id={`scheduling-hours-${props.resourceId}-${index}-start`} name="start" type="time"
                value={row.start} onChange={(e) => update(index, { start: e.target.value })}
                className="mt-1 min-h-11 w-full max-w-xs"
              />
            </div>
            <div>
              <label htmlFor={`scheduling-hours-${props.resourceId}-${index}-end`} className="block font-medium">{labels.end}</label>
              <Input
                id={`scheduling-hours-${props.resourceId}-${index}-end`} name="end" type="time"
                value={row.end} onChange={(e) => update(index, { end: e.target.value })}
                className="mt-1 min-h-11 w-full max-w-xs"
              />
            </div>
          </fieldset>
        ))}
        <Button type="submit" className="min-h-11 w-fit" disabled={props.disabled}>{labels.save}</Button>
      </form>
    </details>
  )
}
