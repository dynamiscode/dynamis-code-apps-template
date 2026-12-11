import { alertVariants } from '../../../components/ui/alert'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { createFileRoute, getRouteApi, Link, redirect, useRouter } from '@tanstack/react-router'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useSelector } from '@tanstack/react-form'
import { z } from 'zod'
import { Button, buttonVariants } from '../../../components/ui/button'
import { useAppForm } from '../../../lib/app-form'
import {
  bookWorkspaceScheduling,
  createWorkspaceSchedulingResource,
  moveWorkspaceSchedulingBooking,
  setWorkspaceSchedulingBookingEngagement,
  setWorkspaceSchedulingBookingStatus,
  updateWorkspaceSchedulingHours,
  updateWorkspaceSchedulingResource,
  updateWorkspaceSchedulingTimeZone,
  workspaceSchedulingOptions,
} from '../../../server/scheduling'
import type {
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

function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

function RouteError({ error, reset }: { error: unknown; reset?: () => void }) {
  const message = error instanceof Error && error.message ? error.message : 'Unable to load this page. Please try again.'
  return (
    <div role="alert" className="mx-auto max-w-xl p-6">
      <h1 className="text-2xl font-bold">Something went wrong</h1>
      <p className="mt-2">{message}</p>
      {reset ? (
        <button type="button" className={`mt-4 ${buttonVariants()}`} onClick={reset}>
          Try again
        </button>
      ) : null}
    </div>
  )
}

export const Route = createFileRoute('/workspaces/$workspaceId/scheduling')({
  server: { handlers: { POST: ({ request, params }) => handleSchedulingCreate(request, params.workspaceId) } },
  validateSearch: z.object({ saved: z.literal('1').optional().catch(undefined).prefault(undefined) }),
  head: () => ({ meta: [{ title: 'Bookable resources' }] }),
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-17: scheduling is critical page data, so await (no .catch noop);
    // a failed load propagates to the error boundary as before.
    const result = await context.queryClient.query(workspaceSchedulingOptions({ workspaceId }))
    if (result.status === 'signed-out') {
      throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
    }
    return result
  },
  pendingComponent: RoutePending,
  errorComponent: RouteError,
  component: SchedulingPage,
})

type HoursRow = { weekday: string; start: string; end: string }

function SchedulingPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const search = Route.useSearch()
  // QUERY-08 (this route): same options the loader prefetched, so the
  // dehydrated cache entry renders identically; loader data is only the
  // pre-hydration fallback. Search params stay the source of truth above.
  // Invalid workspace ids never fetch (loader returns denied pre-fetch).
  const workspaceIdNum = Number(params.workspaceId)
  const { data: queryData } = useQuery({
    ...workspaceSchedulingOptions({ workspaceId: workspaceIdNum }),
    enabled: Number.isInteger(workspaceIdNum) && workspaceIdNum > 0,
  })
  const data = queryData ?? loaderData
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const queryClient = useQueryClient()
  const errorRef = useRef<HTMLDivElement>(null)

  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(search.saved ? labels.saved : null)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  const context: WorkspaceSchedulingContext | null = data.status === 'ok' ? data.context : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''

  const zoneForm = useAppForm({
    defaultValues: { timeZone: data.status === 'ok' ? data.context.timeZone : '' },
    onSubmit: async ({ value }) => {
      await run('zone', () => updateWorkspaceSchedulingTimeZone({ data: { workspaceId, body: { timeZone: value.timeZone }, csrf } }))
    },
  })
  const createForm = useAppForm({
    defaultValues: { name: '', userId: '' },
    onSubmit: async ({ value }) => {
      await run('create', () =>
        createWorkspaceSchedulingResource({
          data: { workspaceId, body: { name: value.name, userId: value.userId === '' ? null : value.userId }, csrf },
        }),
      )
    },
  })
  const targetForm = useAppForm({
    defaultValues: { resourceId: '', name: '', userId: '' },
    onSubmit: async ({ value }) => {
      await run('target', () =>
        updateWorkspaceSchedulingResource({
          data: {
            workspaceId,
            resourceId: value.resourceId.trim(),
            body: { name: value.name, userId: value.userId === '' ? null : value.userId },
            csrf,
          },
        }),
      )
    },
  })

  useEffect(() => {
    if (context) zoneForm.setFieldValue('timeZone', context.timeZone)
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
    if (code === 'booking-invalid-transition') { setError(labels.invalidTransition); void queryClient.invalidateQueries({ queryKey: ['workspace-scheduling', { workspaceId }] }); return }
    if (code === 'scheduling-invalid-zone') { setError(labels.invalidZone); return }
    if (code === 'scheduling-invalid-hours') { setError(labels.invalidHours); return }
    if (code === 'scheduling-invalid') { setError(labels.invalid); return }
    if (code === 'scheduling-not-found') { setError(labels.notFound); void queryClient.invalidateQueries({ queryKey: ['workspace-scheduling', { workspaceId }] }); return }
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
        void queryClient.invalidateQueries({ queryKey: ['workspace-scheduling', { workspaceId }] })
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

  const memberOptions: ReactNode = (
    <>
      <option value="">{labels.noUser}</option>
      {members.map((member) => (
        <option key={member.id} value={member.id}>{member.email}</option>
      ))}
    </>
  )
  const engagementOptions: ReactNode = (
    <>
      <option value="">{labels.noEngagement}</option>
      {engagements.map((option) => (
        <option key={option.id} value={option.id}>{option.label}</option>
      ))}
    </>
  )

  const onStatus = (resourceId: string, bookingId: string, status: string) => {
    void run(`status-${bookingId}-${status}`, () =>
      setWorkspaceSchedulingBookingStatus({ data: { workspaceId, resourceId, bookingId, body: { status }, csrf } }),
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
            <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`} className="mt-4 flex flex-col gap-4" noValidate onSubmit={(event) => { event.preventDefault(); void zoneForm.handleSubmit() }}>
              <zoneForm.AppForm>
                <input type="hidden" name="csrf" value={csrf} />
                <input type="hidden" name="intent" value="zone" />
                <div>
                  <zoneForm.AppField name="timeZone">
                    {(field) => (
                      <field.TextField
                        id="scheduling-zone" name="time_zone" type="text" required autoComplete="off"
                        label={labels.zone} labelClassName="mt-1 block font-medium" className={fieldClass}
                      />
                    )}
                  </zoneForm.AppField>
                </div>
                <zoneForm.SubmitButton className="min-h-11 w-fit" disabled={busy !== null}>{labels.save}</zoneForm.SubmitButton>
              </zoneForm.AppForm>
            </form>
          </div>
        </section>
      ) : null}

      {canCreateResource ? (
        <section aria-labelledby="scheduling-create-title" className="rounded-lg border bg-card text-card-foreground shadow-xl max-w-xl">
          <div className="p-6">
            <h2 id="scheduling-create-title" className="text-lg font-semibold">{labels.create}</h2>
            <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`} className="mt-4 flex flex-col gap-4" noValidate onSubmit={(event) => { event.preventDefault(); void createForm.handleSubmit() }}>
              <createForm.AppForm>
                <input type="hidden" name="csrf" value={csrf} />
                <div>
                  <createForm.AppField name="name">
                    {(field) => (
                      <field.TextField
                        id="scheduling-create-name" name="name" type="text" required autoComplete="off"
                        label={labels.name} labelClassName="mt-1 block font-medium" className={fieldClass}
                      />
                    )}
                  </createForm.AppField>
                </div>
                <div>
                  <createForm.AppField name="userId">
                    {(field) => (
                      <field.NativeSelectField
                        id="scheduling-create-user" name="user_id"
                        label={labels.user} labelClassName="mt-1 block font-medium" className={fieldClass}
                      >
                        {memberOptions}
                      </field.NativeSelectField>
                    )}
                  </createForm.AppField>
                </div>
                <createForm.SubmitButton className="min-h-11 w-fit" disabled={busy !== null}>{labels.create}</createForm.SubmitButton>
              </createForm.AppForm>
            </form>
          </div>
        </section>
      ) : null}

      {!context?.canReadResources && canUpdateResource ? (
        <section aria-labelledby="scheduling-target-title" className="rounded-lg border bg-card text-card-foreground shadow-xl max-w-xl">
          <div className="p-6">
            <h2 id="scheduling-target-title" className="text-lg font-semibold">{labels.edit}</h2>
            <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`} className="mt-4 flex flex-col gap-4" noValidate onSubmit={(event) => { event.preventDefault(); void targetForm.handleSubmit() }}>
              <targetForm.AppForm>
                <input type="hidden" name="csrf" value={csrf} />
                <input type="hidden" name="intent" value="edit" />
                <div>
                  <targetForm.AppField name="resourceId">
                    {(field) => (
                      <field.TextField
                        id="scheduling-target-id" name="resource_id" type="text" required autoComplete="off"
                        label={`${labels.name} ID`} labelClassName="mt-1 block font-medium" className={fieldClass}
                      />
                    )}
                  </targetForm.AppField>
                </div>
                <div>
                  <targetForm.AppField name="name">
                    {(field) => (
                      <field.TextField
                        id="scheduling-target-name" name="name" type="text" required autoComplete="off"
                        label={labels.name} labelClassName="mt-1 block font-medium" className={fieldClass}
                      />
                    )}
                  </targetForm.AppField>
                </div>
                <div>
                  <targetForm.AppField name="userId">
                    {(field) => (
                      <field.NativeSelectField
                        id="scheduling-target-user" name="user_id"
                        label={labels.user} labelClassName="mt-1 block font-medium" className={fieldClass}
                      >
                        {memberOptions}
                      </field.NativeSelectField>
                    )}
                  </targetForm.AppField>
                </div>
                <targetForm.SubmitButton className="min-h-11 w-fit" disabled={busy !== null}>{labels.save}</targetForm.SubmitButton>
              </targetForm.AppForm>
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
                                <MoveBookingForm
                                  action={`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`}
                                  workspaceId={workspaceId}
                                  workspaceIdParam={params.workspaceId}
                                  csrf={csrf}
                                  resourceId={resource.id}
                                  bookingId={booking.id}
                                  startInput={booking.startInput}
                                  labels={labels}
                                  zone={zone}
                                  disabled={busy !== null}
                                  onRun={run}
                                />
                              ) : null}
                              {context.canUpdateBooking && context.canChangeEngagement && engagements.length > 0 && enabled ? (
                                <LinkBookingForm
                                  action={`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`}
                                  workspaceId={workspaceId}
                                  csrf={csrf}
                                  bookingId={booking.id}
                                  initialEngagementId={booking.engagementId ?? ''}
                                  engagementOptions={engagementOptions}
                                  labels={labels}
                                  disabled={busy !== null}
                                  onRun={run}
                                />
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
                      <BookEntryForm
                        action={`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`}
                        workspaceId={workspaceId}
                        csrf={csrf}
                        resourceId={resource.id}
                        initialEntryId={entries[0]?.id ?? ''}
                        entryOptions={entries.map((entry) => (
                          <option key={entry.id} value={entry.id}>{entry.name}</option>
                        ))}
                        engagementOptions={engagements.length > 0 ? engagementOptions : null}
                        labels={labels}
                        zone={zone}
                        disabled={busy !== null}
                        onRun={run}
                      />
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
                      <RenameResourceForm
                        action={`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`}
                        workspaceId={workspaceId}
                        csrf={csrf}
                        resourceId={resource.id}
                        initialName={resource.name}
                        initialUserId={resource.userId ?? ''}
                        memberOptions={memberOptions}
                        labels={labels}
                        disabled={busy !== null}
                        onRun={run}
                      />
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

type RunFn = (key: string, action: () => Promise<{ status: number; problem: { code?: string } | null }>) => Promise<void>

function MoveBookingForm(props: {
  action: string
  workspaceId: number
  workspaceIdParam: string
  csrf: string
  resourceId: string
  bookingId: string
  startInput: string
  labels: Record<string, string>
  zone: string
  disabled: boolean
  onRun: RunFn
}) {
  const { labels } = props
  const form = useAppForm({
    defaultValues: { start: props.startInput },
    onSubmit: async ({ value }) => {
      await props.onRun(`move-${props.bookingId}`, () =>
        moveWorkspaceSchedulingBooking({
          data: { workspaceId: props.workspaceId, resourceId: props.resourceId, bookingId: props.bookingId, body: { start: value.start }, csrf: props.csrf },
        }),
      )
    },
  })
  return (
    <form method="post" action={props.action} className="flex flex-wrap items-end gap-3" noValidate onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}>
      <form.AppForm>
        <input type="hidden" name="csrf" value={props.csrf} />
        <input type="hidden" name="intent" value="move" />
        <input type="hidden" name="resource_id" value={props.resourceId} />
        <input type="hidden" name="booking_id" value={props.bookingId} />
        <div>
          <form.AppField name="start">
            {(field) => (
              <field.TextField
                id={`booking-start-${props.bookingId}`} name="start" type="datetime-local" required
                label={`${labels.start} (${props.zone})`} labelClassName="block font-medium"
                className="mt-1 min-h-11 w-full max-w-xs"
              />
            )}
          </form.AppField>
        </div>
        <form.SubmitButton variant="secondary" size="sm" className="min-h-11" disabled={props.disabled}>{labels.move}</form.SubmitButton>
        <Link className={buttonVariants({ variant: 'secondary', size: 'sm', className: 'min-h-11' })} to="/workspaces/$workspaceId/scheduling" params={{ workspaceId: props.workspaceIdParam }}>{labels.cancel}</Link>
      </form.AppForm>
    </form>
  )
}

function LinkBookingForm(props: {
  action: string
  workspaceId: number
  csrf: string
  bookingId: string
  initialEngagementId: string
  engagementOptions: ReactNode
  labels: Record<string, string>
  disabled: boolean
  onRun: RunFn
}) {
  const { labels } = props
  const form = useAppForm({
    defaultValues: { engagementId: props.initialEngagementId },
    onSubmit: async ({ value }) => {
      await props.onRun(`engagement-${props.bookingId}`, () =>
        setWorkspaceSchedulingBookingEngagement({
          data: { workspaceId: props.workspaceId, bookingId: props.bookingId, body: { engagementId: value.engagementId === '' ? null : value.engagementId }, csrf: props.csrf },
        }),
      )
    },
  })
  return (
    <form method="post" action={props.action} className="flex flex-wrap items-end gap-3" noValidate onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}>
      <form.AppForm>
        <input type="hidden" name="csrf" value={props.csrf} />
        <input type="hidden" name="intent" value="engagement" />
        <input type="hidden" name="booking_id" value={props.bookingId} />
        <div>
          <form.AppField name="engagementId">
            {(field) => (
              <field.NativeSelectField
                id={`booking-engagement-${props.bookingId}`} name="engagement_id"
                label={labels.engagement} labelClassName="mt-1 block font-medium"
                className="mt-1 min-h-11 w-full max-w-md"
              >
                {props.engagementOptions}
              </field.NativeSelectField>
            )}
          </form.AppField>
        </div>
        <form.SubmitButton variant="secondary" size="sm" className="min-h-11" disabled={props.disabled}>{labels.save}</form.SubmitButton>
      </form.AppForm>
    </form>
  )
}

function BookEntryForm(props: {
  action: string
  workspaceId: number
  csrf: string
  resourceId: string
  initialEntryId: string
  entryOptions: ReactNode
  engagementOptions: ReactNode | null
  labels: Record<string, string>
  zone: string
  disabled: boolean
  onRun: RunFn
}) {
  const { labels } = props
  const form = useAppForm({
    defaultValues: { entryId: props.initialEntryId, engagementId: '', start: '' },
    onSubmit: async ({ value }) => {
      await props.onRun(`book-${props.resourceId}`, () =>
        bookWorkspaceScheduling({
          data: {
            workspaceId: props.workspaceId,
            resourceId: props.resourceId,
            body: { entryId: value.entryId, start: value.start, engagementId: value.engagementId === '' ? null : value.engagementId },
            csrf: props.csrf,
          },
        }),
      )
    },
  })
  const fieldClass = 'mt-1 min-h-11 w-full max-w-md'
  return (
    <form method="post" action={props.action} className="mt-4 flex flex-col gap-4" noValidate onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}>
      <form.AppForm>
        <input type="hidden" name="csrf" value={props.csrf} />
        <input type="hidden" name="intent" value="book" />
        <input type="hidden" name="resource_id" value={props.resourceId} />
        <div>
          <form.AppField name="entryId">
            {(field) => (
              <field.NativeSelectField
                id={`booking-entry-${props.resourceId}`} name="entry_id" required
                label={labels.entry} labelClassName="mt-1 block font-medium" className={fieldClass}
              >
                {props.entryOptions}
              </field.NativeSelectField>
            )}
          </form.AppField>
        </div>
        {props.engagementOptions ? (
          <div>
            <form.AppField name="engagementId">
              {(field) => (
                <field.NativeSelectField
                  id={`booking-new-engagement-${props.resourceId}`} name="engagement_id"
                  label={labels.engagement} labelClassName="mt-1 block font-medium" className={fieldClass}
                >
                  {props.engagementOptions}
                </field.NativeSelectField>
              )}
            </form.AppField>
          </div>
        ) : null}
        <div>
          <form.AppField name="start">
            {(field) => (
              <field.TextField
                id={`booking-new-start-${props.resourceId}`} name="start" type="datetime-local" required
                label={`${labels.start} (${props.zone})`} labelClassName="mt-1 block font-medium" className={fieldClass}
              />
            )}
          </form.AppField>
        </div>
        <form.SubmitButton className="min-h-11 w-fit" disabled={props.disabled}>{labels.book}</form.SubmitButton>
      </form.AppForm>
    </form>
  )
}

function RenameResourceForm(props: {
  action: string
  workspaceId: number
  csrf: string
  resourceId: string
  initialName: string
  initialUserId: string
  memberOptions: ReactNode
  labels: Record<string, string>
  disabled: boolean
  onRun: RunFn
}) {
  const { labels } = props
  const form = useAppForm({
    defaultValues: { name: props.initialName, userId: props.initialUserId },
    onSubmit: async ({ value }) => {
      await props.onRun(`edit-${props.resourceId}`, () =>
        updateWorkspaceSchedulingResource({
          data: {
            workspaceId: props.workspaceId,
            resourceId: props.resourceId,
            body: { name: value.name, userId: value.userId === '' ? null : value.userId },
            csrf: props.csrf,
          },
        }),
      )
    },
  })
  const fieldClass = 'mt-1 min-h-11 w-full max-w-md'
  return (
    <form method="post" action={props.action} className="mt-4 flex flex-col gap-4" noValidate onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}>
      <form.AppForm>
        <input type="hidden" name="csrf" value={props.csrf} />
        <input type="hidden" name="intent" value="edit" />
        <input type="hidden" name="resource_id" value={props.resourceId} />
        <div>
          <form.AppField name="name">
            {(field) => (
              <field.TextField
                id={`scheduling-edit-name-${props.resourceId}`} name="name" type="text" required autoComplete="off"
                label={labels.name} labelClassName="mt-1 block font-medium" className={fieldClass}
              />
            )}
          </form.AppField>
        </div>
        <div>
          <form.AppField name="userId">
            {(field) => (
              <field.NativeSelectField
                id={`scheduling-edit-user-${props.resourceId}`} name="user_id"
                label={labels.user} labelClassName="mt-1 block font-medium" className={fieldClass}
              >
                {props.memberOptions}
              </field.NativeSelectField>
            )}
          </form.AppField>
        </div>
        <form.SubmitButton className="min-h-11 w-fit" disabled={props.disabled}>{labels.save}</form.SubmitButton>
      </form.AppForm>
    </form>
  )
}
function HoursEditor(props: {
  resourceId: string
  action: string
  csrf: string
  initial: SchedulingWorkingHours[]
  labels: Record<string, string>
  disabled: boolean
  onSave: (rows: HoursRow[]) => Promise<void>
}) {
  const { labels } = props
  const form = useAppForm({
    defaultValues: {
      rows: [
        ...props.initial.map((h) => ({ weekday: String(h.weekday), start: h.start, end: h.end })),
        { weekday: '1', start: '', end: '' },
      ] as HoursRow[],
    },
    onSubmit: async ({ value }) => {
      await props.onSave(value.rows)
    },
  })
  const rows = useSelector(form.store, (state) => state.values.rows)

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
          void form.handleSubmit()
        }}
      >
        <form.AppForm>
          <input type="hidden" name="csrf" value={props.csrf} />
          <input type="hidden" name="intent" value="hours" />
          <input type="hidden" name="resource_id" value={props.resourceId} />
          <p className="text-sm opacity-80">{labels.hoursHelp}</p>
          {rows.map((_row, index) => (
            <fieldset key={index} className="flex flex-wrap gap-3 items-end">
              <legend className="sr-only">{labels.range}</legend>
              <div>
                <form.AppField name={`rows[${index}].weekday`}>
                  {(field) => (
                    <field.NativeSelectField
                      id={`scheduling-hours-${props.resourceId}-${index}-day`} name="weekday"
                      label={labels.day} labelClassName="block font-medium"
                      className="mt-1 min-h-11 w-full max-w-xs"
                    >
                      {[0, 1, 2, 3, 4, 5, 6].map((day) => (
                        <option key={day} value={String(day)}>{labels[`day_${day}`]}</option>
                      ))}
                    </field.NativeSelectField>
                  )}
                </form.AppField>
              </div>
              <div>
                <form.AppField name={`rows[${index}].start`}>
                  {(field) => (
                    <field.TextField
                      id={`scheduling-hours-${props.resourceId}-${index}-start`} name="start" type="time"
                      label={labels.start} labelClassName="block font-medium"
                      className="mt-1 min-h-11 w-full max-w-xs"
                    />
                  )}
                </form.AppField>
              </div>
              <div>
                <form.AppField name={`rows[${index}].end`}>
                  {(field) => (
                    <field.TextField
                      id={`scheduling-hours-${props.resourceId}-${index}-end`} name="end" type="time"
                      label={labels.end} labelClassName="block font-medium"
                      className="mt-1 min-h-11 w-full max-w-xs"
                    />
                  )}
                </form.AppField>
              </div>
            </fieldset>
          ))}
          <form.SubmitButton className="min-h-11 w-fit" disabled={props.disabled}>{labels.save}</form.SubmitButton>
        </form.AppForm>
      </form>
    </details>
  )
}
