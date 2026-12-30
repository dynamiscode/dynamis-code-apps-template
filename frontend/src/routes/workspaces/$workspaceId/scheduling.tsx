import { alertVariants } from '../../../components/ui/alert'
import { Collapsible } from '../../../components/ui/collapsible'
import { Dialog } from '../../../components/ui/dialog'
import { cn } from '../../../lib/utils'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { useMutation, useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { useServerFn } from '@tanstack/react-start'
import { useSelector } from '@tanstack/react-form'
import { z } from 'zod'
import { Button, buttonVariants } from '../../../components/ui/button'
import { SelectField, ComboboxField, applyProblem, useAppForm, FIELD_CLASS } from '../../../lib/app-form'
import type { ListData } from '../../../components/ui/select'
import { parseRouteId } from '../../../lib/route-id'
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
  type WorkspaceSchedulingView,
} from '../../../server/scheduling'
import type {
  BookSchedulingRequest,
  CreateSchedulingResourceRequest,
  MoveSchedulingBookingRequest,
  SchedulingWorkingHours,
  SetSchedulingBookingEngagementRequest,
  SetSchedulingBookingStatusRequest,
  UpdateSchedulingHoursRequest,
  UpdateSchedulingResourceRequest,
  UpdateSchedulingTimeZoneRequest,
  WorkspaceSchedulingContext,
} from '../../../server/private-ui-types'
import { loadGroupRoster } from '../../../server/group-scheduling'
import { loadGroupSessionFollowUps } from '../../../server/follow-ups'
import { loadWorkspaceClients } from '../../../server/clients'
import { loadClientBookings } from '../../../server/client-bookings'
import { GroupSessionCreate, GroupSessionDetail } from '../../../components/GroupSessionViews'
import { withCommonLabels, useLabels, useLocale } from '../../../lib/locale'
import { actionQueueReturn } from '../../../lib/action-queue-return'
import { RoutePending, RouteError, InvalidIdScreen } from '../../../lib/route-boundaries'
import { goToLogin, throwSignedOut } from '../../../lib/auth-redirects'
import {headingPageClass, headingSectionClass, MUTED_TEXT, formLabelClass, pageStackClass} from '../../../lib/table-classes'
import { PageHeader } from '../../../components/PageHeader'
import { StatCard } from '../../../components/charts'
import { CalendarDays, CalendarRange } from 'lucide-react'


// Legacy scheduling strings, kept word for word in both locales.
const LABELS = withCommonLabels({
  title: 'Bookable resources',
  signedOut: 'Sign in to view the schedule.',
  disabledTitle: 'Scheduling unavailable',
  disabledBody: 'Scheduling is unavailable for this workspace. Ask an administrator if you need access.',
  unavailableTitle: 'Scheduling unavailable',
  unavailableBody: 'Scheduling is not available for this workspace.',
  readOnlyTitle: 'Read-only access',
  readOnlyBody: 'You can view the schedule, but you cannot make changes.',
  save: 'Save', create: 'Create', createResource: 'Create resource', cancel: 'Cancel', edit: 'Edit', saved: 'Item saved.', advanced: 'Advanced',
  name: 'Resource name', user: 'Linked workspace member (optional)', noUser: 'No linked member',
  zone: 'Time zone', editZone: 'Change time zone',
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
  book: 'Book', entry: 'Item', engagement: 'Engagement', viewClient: 'View client', noEngagement: 'No engagement',
  resumeBooking: 'Resume booking', discardDraft: 'Discard draft',
  invalidBooking: 'Enter a valid start time.',
  noDuration: 'This item has no duration.',
  outsideHours: 'The booking is outside working hours.',
  overlap: 'The booking overlaps another booking.',
  done: 'Mark done', cancelled: 'Cancel booking', noShow: 'Mark no-show',
  invalidTransition: 'This booking can no longer be changed that way.',
  notFound: 'That resource or booking could not be found. The schedule has been refreshed.',
  forbidden: 'You do not have permission to make this change.',
  failure: 'The scheduling request could not be completed. Review the current schedule and try again.',
  resourceId: 'Resource ID',
  backToBookings: 'Back to client bookings',
  missingBooking: 'This booking is no longer available on the schedule.',
  groupCreate: 'Create session', groupDetails: 'Session details', groupFull: 'Full', groupRemaining: 'Remaining', groupConfirmed: 'Confirmed', groupCapacity: 'Capacity',
}, {
  title: 'Recursos reservables',
  signedOut: 'Inicia sesión para ver la agenda.',
  disabledTitle: 'Agenda no disponible',
  disabledBody: 'La agenda no está disponible para este espacio de trabajo. Pide acceso a un administrador si lo necesitas.',
  unavailableTitle: 'Agenda no disponible',
  unavailableBody: 'La agenda no está disponible para este espacio de trabajo.',
  readOnlyTitle: 'Acceso de solo lectura',
  readOnlyBody: 'Puedes ver la agenda, pero no puedes hacer cambios.',
  save: 'Guardar', create: 'Crear', createResource: 'Crear recurso', cancel: 'Cancelar', edit: 'Editar', saved: 'Elemento guardado.', advanced: 'Avanzado',
  name: 'Nombre del recurso', user: 'Miembro vinculado (opcional)', noUser: 'Sin miembro vinculado',
  zone: 'Zona horaria', editZone: 'Cambiar zona horaria',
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
  book: 'Reservar', entry: 'Elemento', engagement: 'Gestión', viewClient: 'Ver cliente', noEngagement: 'Sin gestión',
  resumeBooking: 'Continuar reserva', discardDraft: 'Descartar borrador',
  invalidBooking: 'Introduce una hora de inicio válida.',
  noDuration: 'Este elemento no tiene duración.',
  outsideHours: 'La reserva está fuera del horario de trabajo.',
  overlap: 'La reserva se superpone con otra.',
  done: 'Marcar como realizada', cancelled: 'Cancelar reserva', noShow: 'Marcar como no asistió',
  invalidTransition: 'Esta reserva ya no se puede cambiar de esa manera.',
  notFound: 'No se encontró ese recurso o reserva. La agenda se ha actualizado.',
  forbidden: 'No tienes permiso para hacer este cambio.',
  failure: 'La solicitud de agenda no se pudo completar. Revisa la agenda actual e inténtalo de nuevo.',
  resourceId: 'ID del recurso',
  backToBookings: 'Volver a las reservas del cliente',
  missingBooking: 'Esta reserva ya no está disponible en la agenda.',
  groupCreate: 'Crear sesión', groupDetails: 'Detalles de la sesión', groupFull: 'Completa', groupRemaining: 'Disponibles', groupConfirmed: 'Confirmadas', groupCapacity: 'Capacidad',
})




export const Route = createFileRoute('/workspaces/$workspaceId/scheduling')({
  validateSearch: z.object({
    saved: z.literal('1').optional().catch(undefined).prefault(undefined),
    client: z.string().optional().catch(undefined),
    list: z.string().optional().catch(undefined),
    period: z.enum(['upcoming', 'past']).optional().catch(undefined),
    page: z.coerce.number().int().min(1).max(100000).transform(String).optional().catch(undefined),
    booking: z.string().optional().catch(undefined),
    returnTo: z.string().optional().catch(undefined),
    groupResource: z.string().optional(),
    groupSession: z.string().optional(),
    groupClientSearch: z.string().optional(),
  }),
  loaderDeps: ({ search }) => ({ client: search.client, groupSession: search.groupSession, groupClientSearch: search.groupClientSearch }),
  head: () => ({ meta: [{ title: 'Bookable resources' }] }),
  loader: async ({ params, context, deps }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: scheduling is critical page data, so await (no .catch noop);
    // a failed load propagates to the error boundary as before.
    const result = await context.queryClient.query(workspaceSchedulingOptions({ workspaceId }))
    if (result.status === 'signed-out') {
      throwSignedOut({ returnTo })
    }
    const visible = result.status === 'ok' && result.context.resources.some((resource) => resource.bookings.some((booking) => booking.id === deps.groupSession && booking.status === 'group'))
    const roster = visible && deps.groupSession ? await loadGroupRoster({ data: { workspaceId, bookingId: deps.groupSession } }) : null
    const followUps = roster?.status === 'ok' && roster.reservations.length > 0
      ? await loadGroupSessionFollowUps({ data: { workspaceId, clientIds: roster.reservations.map((reservation) => reservation.clientId) } })
      : null
    const clients = visible && result.status === 'ok' && result.context.canReserveGroup && deps.groupClientSearch
      ? await loadWorkspaceClients({ data: { workspaceId, q: deps.groupClientSearch, limit: 50 } }) : null
    const canReturn = result.status === 'ok' && deps.client && /^[2-9a-hjkmnp-z]{4,14}$/.test(deps.client)
      ? (await loadClientBookings({ data: { workspaceId, clientId: deps.client, period: 'upcoming', page: 1, limit: 1 } })).status === 'ok'
      : false
    return { ...result, roster, clients, followUps, canReturn }
  },
  pendingComponent: RoutePending,
  errorComponent: ({ error, reset }) => <RouteError title="Something went wrong" message={error instanceof Error && error.message ? error.message : 'Unable to load this page. Please try again.'} onReset={reset} />,
  component: SchedulingPage,
})

type HoursRow = { weekday: string; start: string; end: string }

function SchedulingPage() {
  const params = Route.useParams()
  const workspaceIdNum = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids render via
  // SchedulingContent, whose options the loader already prefetched
  // through queryClient.query (awaited, mandatory above).
  if (!Number.isInteger(workspaceIdNum) || workspaceIdNum <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <SchedulingContent workspaceIdNum={workspaceIdNum} />
}

function SchedulingStatusView({ data }: { data: WorkspaceSchedulingView }) {
  const labels = useLabels(LABELS)
  if (data.status === 'unavailable') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.title}</h1>
        <div role="alert" className={alertVariants({ variant: 'warning', className: 'mt-4 outline-none' })}>
          <span><strong>{labels.unavailableTitle}.</strong> {labels.unavailableBody}</span>
        </div>
      </main>
    )
  }
  return null
}

function SchedulingContent({ workspaceIdNum }: { workspaceIdNum: number }) {
  const params = Route.useParams()
  const search = Route.useSearch()
  const locale = useLocale()
  const queueReturn = actionQueueReturn(search.returnTo, params.workspaceId)
    const loaderData = Route.useLoaderData()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). Hydration-safe by
  // construction: on SSR the loader await fills the dehydrated entry before
  // hydration, and on client navigation the loader awaits the same key
  // before this component commits — so the suspense read resolves
  // synchronously in both paths and never suspends cold (no mismatch, no
  // loader-data fallback needed). Suspend-on-keychange can only occur if
  // the cache entry is absent at commit (e.g. evicted), which the route
  // pendingComponent above covers inside the shell. signed-out/denied/
  // unavailable arrive as resolved values, not throws, so the branches
  // below render them unchanged; only a failed load throws, to RouteError
  // /the loader await. Search params stay the source of truth above.
  const { data } = useSuspenseQuery(workspaceSchedulingOptions({ workspaceId: workspaceIdNum }))
  const labels = useLabels(LABELS)
  const queryClient = useQueryClient()
  const errorRef = useRef<HTMLDivElement>(null)

  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(search.saved ? labels.saved : null)
  const [createOpen, setCreateOpen] = useState(false)
  const [bookingResource, setBookingResource] = useState<string | null>(null)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  const context: WorkspaceSchedulingContext | null = data.status === 'ok' ? data.context : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''

  // QUERY-21/23 + START-06: JS mutations over the scheduling server fns via
  // useServerFn (same {data} call shape as the direct calls they replace);
  // native POST forms / server handler fallback below are untouched.
  // onSuccess keeps the old run() outcome branching (problem-code →
  // message, specific-code/401 invalidation); onError covers thrown
  // failures only. Busy derives from any pending mutation, preserving the
  // old global-disable semantics (disabled={busy !== null} everywhere).
  const createResourceFn = useServerFn(createWorkspaceSchedulingResource)
  const updateTimeZoneFn = useServerFn(updateWorkspaceSchedulingTimeZone)
  const updateResourceFn = useServerFn(updateWorkspaceSchedulingResource)
  const updateHoursFn = useServerFn(updateWorkspaceSchedulingHours)
  const bookFn = useServerFn(bookWorkspaceScheduling)
  const moveBookingFn = useServerFn(moveWorkspaceSchedulingBooking)
  const setBookingStatusFn = useServerFn(setWorkspaceSchedulingBookingStatus)
  const setBookingEngagementFn = useServerFn(setWorkspaceSchedulingBookingEngagement)

  function settleOutcome(outcome: { status: number; problem: { code?: string } | null }) {
    if (outcome.status >= 200 && outcome.status < 300) {
      setNotice(labels.saved)
      void queryClient.invalidateQueries({ queryKey: ['workspace-scheduling', { workspaceId }] })
    } else {
      setNotice(null)
      applyProblem({
        problem: outcome.problem, status: outcome.status,
        codeMap: {
          'booking-overlap': labels.overlap,
          'booking-outside-hours': labels.outsideHours,
          'booking-no-duration': labels.noDuration,
          'booking-invalid': labels.invalidBooking,
          'booking-invalid-transition': labels.invalidTransition,
          'scheduling-invalid-zone': labels.invalidZone,
          'scheduling-invalid-hours': labels.invalidHours,
          'scheduling-invalid': labels.invalid,
          'scheduling-not-found': labels.notFound,
          forbidden: labels.forbidden,
          'workspace-forbidden': labels.forbidden,
        },
        statusMap: { 403: labels.forbidden },
        fallback: labels.failure, setError,
        on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`),
        onMatch: ({ code }) => {
          if (code === 'booking-invalid-transition' || code === 'scheduling-not-found') {
            void queryClient.invalidateQueries({ queryKey: ['workspace-scheduling', { workspaceId }] })
          }
        },
      })
    }
  }

  const onSchedulingError = () => { setNotice(null); setError(labels.failure) }
  const onSchedulingMutate = () => { setError(null) }

  const zoneMutation = useMutation({
    mutationFn: (vars: { workspaceId: number; csrf: string; body: UpdateSchedulingTimeZoneRequest }) =>
      updateTimeZoneFn({ data: vars }),
    onSuccess: settleOutcome,
    onError: onSchedulingError,
    onMutate: onSchedulingMutate,
  })
  const createMutation = useMutation({
    mutationFn: (vars: { workspaceId: number; csrf: string; body: CreateSchedulingResourceRequest }) =>
      createResourceFn({ data: vars }),
    onSuccess: (outcome) => {
      settleOutcome(outcome)
      if (outcome.status >= 200 && outcome.status < 300) { setCreateOpen(false); createForm.reset() }
    },
    onError: onSchedulingError,
    onMutate: onSchedulingMutate,
  })
  const updateResourceMutation = useMutation({
    mutationFn: (vars: { workspaceId: number; resourceId: string; csrf: string; body: UpdateSchedulingResourceRequest }) =>
      updateResourceFn({ data: vars }),
    onSuccess: settleOutcome,
    onError: onSchedulingError,
    onMutate: onSchedulingMutate,
  })
  const hoursMutation = useMutation({
    mutationFn: (vars: { workspaceId: number; resourceId: string; csrf: string; body: UpdateSchedulingHoursRequest }) =>
      updateHoursFn({ data: vars }),
    onSuccess: settleOutcome,
    onError: onSchedulingError,
    onMutate: onSchedulingMutate,
  })
  const bookMutation = useMutation({
    mutationFn: (vars: { workspaceId: number; resourceId: string; csrf: string; body: BookSchedulingRequest }) =>
      bookFn({ data: vars }),
    onSuccess: (outcome) => {
      settleOutcome(outcome)
      if (outcome.status >= 200 && outcome.status < 300) setBookingResource(null)
    },
    onError: onSchedulingError,
    onMutate: onSchedulingMutate,
  })
  const moveMutation = useMutation({
    mutationFn: (vars: { workspaceId: number; resourceId: string; bookingId: string; csrf: string; body: MoveSchedulingBookingRequest }) =>
      moveBookingFn({ data: vars }),
    onSuccess: settleOutcome,
    onError: onSchedulingError,
    onMutate: onSchedulingMutate,
  })
  const statusMutation = useMutation({
    mutationFn: (vars: { workspaceId: number; resourceId: string; bookingId: string; csrf: string; body: SetSchedulingBookingStatusRequest }) =>
      setBookingStatusFn({ data: vars }),
    onSuccess: settleOutcome,
    onError: onSchedulingError,
    onMutate: onSchedulingMutate,
  })
  const engagementMutation = useMutation({
    mutationFn: (vars: { workspaceId: number; bookingId: string; csrf: string; body: SetSchedulingBookingEngagementRequest }) =>
      setBookingEngagementFn({ data: vars }),
    onSuccess: settleOutcome,
    onError: onSchedulingError,
    onMutate: onSchedulingMutate,
  })

  const busy =
    zoneMutation.isPending || createMutation.isPending || updateResourceMutation.isPending ||
    hoursMutation.isPending || bookMutation.isPending || moveMutation.isPending ||
    statusMutation.isPending || engagementMutation.isPending
      ? 'pending'
      : null

  const zoneForm = useAppForm({
    defaultValues: { timeZone: data.status === 'ok' ? data.context.timeZone : '' },
    onSubmit: ({ value }) => {
      zoneMutation.mutate({ workspaceId, csrf, body: { timeZone: value.timeZone } })
    },
  })
  const createForm = useAppForm({
    defaultValues: { name: '', userId: '' },
    onSubmit: ({ value }) => {
      createMutation.mutate({
        workspaceId, csrf,
        body: { name: value.name, userId: value.userId === '' ? null : value.userId },
      })
    },
  })
  const targetForm = useAppForm({
    defaultValues: { resourceId: '', name: '', userId: '' },
    onSubmit: ({ value }) => {
      updateResourceMutation.mutate({
        workspaceId,
        resourceId: value.resourceId.trim(),
        csrf,
        body: { name: value.name, userId: value.userId === '' ? null : value.userId },
      })
    },
  })

  useEffect(() => {
    if (context) zoneForm.setFieldValue('timeZone', context.timeZone)
  }, [context?.timeZone])
  useEffect(() => { setError(null); setNotice(search.saved ? labels.saved : null) }, [workspaceId, search.saved, labels.saved])

  if (data.status === 'denied' || data.status === 'unavailable') {
    return <>{queueReturn && <a className="underline underline-offset-4" href={queueReturn}>{locale === 'es' ? 'Volver a la cola de acciones' : 'Back to action queue'}</a>}
      {data.status === 'denied' ? <InvalidIdScreen title={labels.denied} body={labels.deniedBody} /> : <SchedulingStatusView data={data} />}
    </>
  }

  const enabled = Boolean(context?.schedulingEnabled)
  const canCreateResource = Boolean(context?.canCreateResource && enabled)
  const canUpdateResource = Boolean(context?.canUpdateResource && enabled)
  const canUpdateHours = Boolean(context?.canUpdateHours && enabled)
  const canUpdateTimeZone = Boolean(context?.canUpdateTimeZone && enabled)
  const canCreateBooking = Boolean(context?.canCreateBooking && enabled)
  const readOnly = Boolean(context?.readOnly) || !enabled
  const members = context?.members ?? []
  const entries = context?.entries ?? []
  const engagements = context?.engagements ?? []
  const engagementUrls = new Map(engagements.map((option) => [option.id, option.clientUrl]))
  const resources = context?.resources ?? []
  const zone = context?.timeZone ?? ''
  const base = `/workspaces/${encodeURIComponent(params.workspaceId)}/scheduling`
  const bookingFilters = { ...(search.list ? { list: search.list } : {}), ...(search.period ? { period: search.period } : {}) }
  const clientReturn = 'canReturn' in loaderData && loaderData.canReturn && search.client ? {
    label: labels.backToBookings,
    fields: { client: search.client, ...bookingFilters, ...(search.page ? { page: search.page } : {}) },
    href: `/workspaces/${encodeURIComponent(params.workspaceId)}/clients/${encodeURIComponent(search.client)}?${new URLSearchParams({ bookings: 'all', ...bookingFilters, ...(search.page ? { booking_page: search.page } : {}) })}`,
  } : undefined
  const selectedResource = resources.find((resource) => resource.id === search.groupResource)
  const selectedSessionResource = resources.find((resource) => resource.bookings.some((booking) => booking.id === search.groupSession && booking.status === 'group'))
  const selectedSession = selectedSessionResource?.bookings.find((booking) => booking.id === search.groupSession)

  if (search.groupResource) {
    if (!context?.canCreateGroup || !selectedResource) return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
    return <GroupSessionCreate workspaceId={workspaceId} base={base} csrf={csrf} zone={zone} resource={selectedResource} entries={entries} />
  }
  if (search.groupSession) {
    if (!selectedSessionResource || !selectedSession || !('roster' in loaderData) || !loaderData.roster) return <>
      {clientReturn && <a href={clientReturn.href} className="text-primary underline">{clientReturn.label}</a>}
      <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
    </>
    return <GroupSessionDetail workspaceId={workspaceId} base={base} clientReturn={clientReturn} csrf={csrf} zone={zone} resource={selectedSessionResource} booking={selectedSession} roster={loaderData.roster} canUpdate={Boolean(enabled && context?.canUpdateBooking)} canReserve={Boolean(enabled && context?.canReserveGroup)} canMoveSession={Boolean(enabled && context?.canMoveSession)} resources={resources} clientSearch={search.groupClientSearch ?? ''} clients={'clients' in loaderData ? loaderData.clients : null} followUps={'followUps' in loaderData ? loaderData.followUps : null} />

  }

  const memberOptions: ListData = [
    { value: '', label: labels.noUser },
    ...members.map((member) => ({ value: member.id, label: member.email })),
  ]
  const engagementOptions: ListData = [
    { value: '', label: labels.noEngagement },
    ...engagements.map((option) => ({ value: option.id, label: option.label })),
  ]

  const onStatus = (resourceId: string, bookingId: string, status: string) => {
    statusMutation.mutate({ workspaceId, resourceId, bookingId, csrf, body: { status } })
  }

  return (
    <div className={pageStackClass}>
      {queueReturn && <a className="text-primary underline underline-offset-4" href={queueReturn}>{locale === 'es' ? 'Volver a la cola de acciones' : 'Back to action queue'}</a>}
      {clientReturn ? (
        <a className="text-primary underline underline-offset-4" href={clientReturn.href}>{labels.backToBookings}</a>
      ) : null}
      {search.booking && !resources.some((resource) => resource.bookings.some((booking) => booking.id === search.booking)) ? <p role="status">{labels.missingBooking}</p> : null}
      <PageHeader
        actions={canCreateResource ? (
          <Button className="scheduling-js-only min-h-11 w-fit" onClick={() => { setError(null); setCreateOpen(true) }}>{labels.createResource}</Button>
        ) : undefined}
        title={labels.title}
        stats={context?.canReadResources && resources.length > 0 ? (
          <div className="flex flex-wrap gap-x-5 gap-y-1">
            <StatCard inline className="min-w-0" label={labels.title} value={resources.length} icon={CalendarDays} tone="primary" />
            {context.canReadBookings ? (
              <StatCard inline className="min-w-0" label={labels.bookings} value={resources.reduce((sum, resource) => sum + resource.bookings.length, 0)} icon={CalendarRange} tone="success" />
            ) : null}
          </div>
        ) : undefined}
      />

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
      {error && !createOpen && !bookingResource ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{error}</span>
        </div>
      ) : null}

      {context?.canReadResources && !canUpdateTimeZone ? (
        <p>{labels.zone}: {zone}</p>
      ) : null}

      {canUpdateTimeZone ? (
        <details className="max-w-xl">
          <summary className="min-h-11 cursor-pointer py-2">{labels.zone} · <strong>{zone}</strong> <span className="ml-2 text-sm underline">{labels.editZone}</span></summary>
          <div className="py-2">
            <form className="mt-4 flex flex-col gap-4" noValidate onSubmit={(event) => { event.preventDefault(); void zoneForm.handleSubmit() }}>
              <zoneForm.AppForm>
                <input type="hidden" name="intent" value="zone" />
                <div>
                  <zoneForm.AppField name="timeZone">
                    {(field) => (
                      <field.TextField
                        id="scheduling-zone" name="time_zone" type="text" required autoComplete="off"
                        label={labels.zone} labelClassName={formLabelClass} className={FIELD_CLASS}
                      />
                    )}
                  </zoneForm.AppField>
                </div>
                <zoneForm.SubmitButton className="min-h-11 w-fit" disabled={busy !== null}>{labels.save}</zoneForm.SubmitButton>
              </zoneForm.AppForm>
            </form>
          </div>
        </details>
      ) : null}

      {canCreateResource ? (
        <>
          <Dialog surface="panel" open={createOpen} onClose={() => { setCreateOpen(false); setError(null) }} title={labels.createResource} closeLabel={labels.cancel} size="sm" preventClose={busy !== null}>
            {error ? <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>{error}</div> : null}
            <form className="mt-4 flex flex-col gap-4" noValidate onSubmit={(event) => { event.preventDefault(); void createForm.handleSubmit() }}>
              <createForm.AppForm>
                <div>
                  <createForm.AppField name="name">
                    {(field) => (
                      <field.TextField
                        id="scheduling-create-name" name="name" type="text" required autoComplete="off"
                        label={labels.name} labelClassName={formLabelClass} className={FIELD_CLASS}
                      />
                    )}
                  </createForm.AppField>
                </div>
                <Collapsible trigger={labels.advanced} panelClassName="mt-3">
                  <createForm.AppField name="userId">
                    {(field) => (
                      <ComboboxField
                        id="scheduling-create-user" name="user_id"
                        label={labels.user} labelClassName={formLabelClass} className={FIELD_CLASS}
                        items={memberOptions}
                      />
                    )}
                  </createForm.AppField>
                </Collapsible>
                <div className="flex flex-wrap gap-2">
                  <createForm.SubmitButton className="min-h-11" disabled={busy !== null}>{labels.createResource}</createForm.SubmitButton>
                  <Button type="button" variant="secondary" disabled={busy !== null} onClick={() => { createForm.reset(); setCreateOpen(false); setError(null) }}>{labels.cancel}</Button>
                </div>
              </createForm.AppForm>
            </form>
          </Dialog>
        </>
      ) : null}

      {!context?.canReadResources && canUpdateResource ? (
        <section aria-labelledby="scheduling-target-title" className="border-t border-border max-w-xl">
          <div className="py-4">
            <h2 id="scheduling-target-title" className={headingSectionClass}>{labels.edit}</h2>
            <form className="mt-4 flex flex-col gap-4" noValidate onSubmit={(event) => { event.preventDefault(); void targetForm.handleSubmit() }}>
              <targetForm.AppForm>
                <input type="hidden" name="intent" value="edit" />
                <div>
                  <targetForm.AppField name="resourceId">
                    {(field) => (
                      <field.TextField
                        id="scheduling-target-id" name="resource_id" type="text" required autoComplete="off"
                        label={`${labels.name} ID`} labelClassName={formLabelClass} className={FIELD_CLASS}
                      />
                    )}
                  </targetForm.AppField>
                </div>
                <div>
                  <targetForm.AppField name="name">
                    {(field) => (
                      <field.TextField
                        id="scheduling-target-name" name="name" type="text" required autoComplete="off"
                        label={labels.name} labelClassName={formLabelClass} className={FIELD_CLASS}
                      />
                    )}
                  </targetForm.AppField>
                </div>
                <div>
                  <targetForm.AppField name="userId">
                    {(field) => (
                      <ComboboxField
                        id="scheduling-target-user" name="user_id"
                        label={labels.user} labelClassName={formLabelClass} className={FIELD_CLASS}
                        items={memberOptions}
                      />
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
              <li key={resource.id} className="border-t border-border">
                <div className="py-4 flex flex-col gap-4">
                  <h2 className={`${headingSectionClass} break-words`}>{resource.name}</h2>
                  {resource.userId ? <p className="break-words">{members.find((m) => m.id === resource.userId)?.email ?? ''}</p> : null}

                  {context.canReadBookings ? (
                    <section aria-label={labels.bookings}>
                      <h3 className="font-semibold">{labels.bookings}</h3>
                      {resource.bookings.length === 0 ? (
                        <p>{labels.noBookings}</p>
                      ) : (
                        <ul className="flex flex-col gap-4">
                          {resource.bookings.map((booking) => (
                            <li
                              key={booking.id}
                              id={`booking-${booking.id}`}
                              tabIndex={-1}
                              aria-current={search.booking === booking.id ? 'true' : undefined}
                              className={cn('flex flex-col gap-2 scroll-mt-24 p-3 odd:bg-muted', search.booking === booking.id && 'ring-2 ring-primary')}
                            >
                              <p className="break-words">
                                {search.booking === booking.id ? <span className="block font-medium">{resource.name}</span> : null}
                                <span className="block text-sm tabular-nums text-muted-foreground">{booking.startLabel}–{booking.endLabel}</span>
                            <strong className="font-semibold">{booking.entryName}</strong>{' '} {booking.status === 'group' ? `(${labels.groupConfirmed}: ${booking.confirmed ?? 0}; ${labels.groupCapacity}: ${booking.capacity ?? 0}; ${(booking.confirmed ?? 0) >= (booking.capacity ?? 0) ? labels.groupFull : labels.groupRemaining + ': ' + ((booking.capacity ?? 0) - (booking.confirmed ?? 0))}; ${zone})` : `(${booking.status})`}
                              </p>
                              {booking.status === 'group' ? <a className="text-primary underline" href={`${base}?groupSession=${encodeURIComponent(booking.id)}`}>{labels.groupDetails}</a> : null}
                              {booking.history.length > 0 ? (
                                <Collapsible
                                  trigger={labels.history}
                                  triggerClassName={buttonVariants({ variant: 'outline', size: 'sm', className: 'min-h-11 w-fit justify-start' })}
                                  panelClassName="mt-2"
                                >
                                  <ul className="flex flex-col gap-1">
                                    {booking.history.map((move, index) => (
                                      <li key={index} className="break-words">
                                        {move.oldResourceName && move.newResourceName && move.oldResourceName !== move.newResourceName ? `${move.oldResourceName} → ${move.newResourceName}; ` : ''}{move.oldLabel} → {move.newLabel}; {move.actorEmail || move.actorId || ''}; {move.movedLabel}
                                      </li>
                                    ))}
                                  </ul>
                                </Collapsible>
                              ) : null}
                              {booking.engagementId && booking.engagementLabel ? (
                                <p className="flex flex-wrap items-center gap-x-3 [overflow-wrap:anywhere]">
                                  <a className="text-primary underline underline-offset-4" href={`/workspaces/${encodeURIComponent(params.workspaceId)}/engagements/${encodeURIComponent(booking.engagementId)}`}>
                                    {booking.engagementLabel}
                                  </a>
                                  {engagementUrls.has(booking.engagementId) && (
                                    <a className="text-primary underline underline-offset-4" href={engagementUrls.get(booking.engagementId)} aria-label={`${labels.viewClient}: ${booking.engagementLabel}`}>
                                      {labels.viewClient}
                                    </a>
                                  )}
                                </p>
                              ) : null}
                              {booking.canMove && enabled ? (
                                <MoveBookingForm
                                  workspaceId={workspaceId}
                                  workspaceIdParam={params.workspaceId}
                                  csrf={csrf}
                                  resourceId={resource.id}
                                  bookingId={booking.id}
                                  startInput={booking.startInput}
                                  labels={labels}
                                  zone={zone}
                                  disabled={busy !== null}
                                  onMove={moveMutation.mutate}
                                />
                              ) : null}
                              {booking.status !== 'group' && context.canUpdateBooking && context.canChangeEngagement && engagements.length > 0 && enabled ? (
                                <LinkBookingForm
                                  workspaceId={workspaceId}
                                  csrf={csrf}
                                  bookingId={booking.id}
                                  initialEngagementId={booking.engagementId ?? ''}
                                  engagementOptions={engagementOptions}
                                  labels={labels}
                                  disabled={busy !== null}
                                  onLink={engagementMutation.mutate}
                                />
                              ) : null}
                              {booking.canStatus && enabled ? (
                                <form className="flex flex-wrap gap-2" onSubmit={(event) => {
                                  event.preventDefault()
                                  const submitter = (event.nativeEvent as SubmitEvent).submitter
                                  if (submitter instanceof HTMLButtonElement) onStatus(resource.id, booking.id, submitter.value)
                                }}>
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

                  {context.canCreateGroup && enabled ? <a href={`${base}?groupResource=${encodeURIComponent(resource.id)}`} className={buttonVariants({ variant: 'secondary', className: 'min-h-11 w-fit' })}>{labels.groupCreate}</a> : null}

                  {canCreateBooking ? (
                    <BookEntryForm
                      key={`${workspaceId}:${resource.id}`}
                      open={bookingResource === resource.id}
                      onOpen={() => { setError(null); setBookingResource(resource.id) }}
                      resourceName={resource.name}
                      workspaceId={workspaceId}
                      csrf={csrf}
                      resourceId={resource.id}
                      initialEntryId={entries[0]?.id ?? ''}
                      entryOptions={entries.map((entry) => ({ value: entry.id, label: entry.name }))}
                      engagementOptions={engagements.length > 0 ? engagementOptions : null}
                      labels={labels}
                      zone={zone}
                      disabled={busy !== null}
                      onBook={(vars, reset) => bookMutation.mutate(vars, {
                        onSuccess: ({ status }) => { if (status >= 200 && status < 300) reset() },
                      })}
                      onCancel={() => { setBookingResource(null); setError(null) }}
                    >
                      {bookingResource === resource.id && error ? <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>{error}</div> : null}
                    </BookEntryForm>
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
                    <div className="scheduling-js-only"><HoursEditor
                      resourceId={resource.id}
                      csrf={csrf}
                      initial={resource.workingHours}
                      labels={labels}
                      disabled={busy !== null}
                      onSave={(rows) =>
                        hoursMutation.mutate({
                          workspaceId,
                          resourceId: resource.id,
                          csrf,
                          body: { hours: rows.map((row) => ({ weekday: Number(row.weekday), start: row.start, end: row.end })) },
                        })
                      }
                    /></div>
                  ) : null}
                  {canUpdateResource ? (
                    <div className="scheduling-js-only"><Collapsible trigger={labels.edit} triggerClassName={buttonVariants({ variant: 'secondary', size: 'sm', className: 'min-h-11 w-fit justify-start' })} panelClassName="mt-2">
                      <RenameResourceForm
                        workspaceId={workspaceId}
                        csrf={csrf}
                        resourceId={resource.id}
                        initialName={resource.name}
                        initialUserId={resource.userId ?? ''}
                        memberOptions={memberOptions}
                        labels={labels}
                        disabled={busy !== null}
                        onUpdate={updateResourceMutation.mutate}
                      />
                    </Collapsible></div>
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

function MoveBookingForm(props: {
  workspaceId: number
  workspaceIdParam: string
  csrf: string
  resourceId: string
  bookingId: string
  startInput: string
  labels: Record<string, string>
  zone: string
  disabled: boolean
  onMove: (vars: { workspaceId: number; resourceId: string; bookingId: string; csrf: string; body: MoveSchedulingBookingRequest }) => void
}) {
  const { labels } = props
  const form = useAppForm({
    defaultValues: { start: props.startInput },
    onSubmit: ({ value }) => {
      props.onMove({ workspaceId: props.workspaceId, resourceId: props.resourceId, bookingId: props.bookingId, csrf: props.csrf, body: { start: value.start } })
    },
  })
  return (
    <form method="post" className="flex flex-wrap items-end gap-3" noValidate onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}>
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
  workspaceId: number
  csrf: string
  bookingId: string
  initialEngagementId: string
  engagementOptions: ListData
  labels: Record<string, string>
  disabled: boolean
  onLink: (vars: { workspaceId: number; bookingId: string; csrf: string; body: SetSchedulingBookingEngagementRequest }) => void
}) {
  const { labels } = props
  const form = useAppForm({
    defaultValues: { engagementId: props.initialEngagementId },
    onSubmit: ({ value }) => {
      props.onLink({ workspaceId: props.workspaceId, bookingId: props.bookingId, csrf: props.csrf, body: { engagementId: value.engagementId === '' ? null : value.engagementId } })
    },
  })
  return (
    <form method="post" className="flex flex-wrap items-end gap-3" noValidate onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}>
      <form.AppForm>
        <input type="hidden" name="csrf" value={props.csrf} />
        <input type="hidden" name="intent" value="engagement" />
        <input type="hidden" name="booking_id" value={props.bookingId} />
        <div>
          <form.AppField name="engagementId">
            {(field) => (
              <ComboboxField
                id={`booking-engagement-${props.bookingId}`} name="engagement_id"
                label={labels.engagement} labelClassName={formLabelClass}
                className={FIELD_CLASS}
                items={props.engagementOptions}
              />
            )}
          </form.AppField>
        </div>
        <form.SubmitButton variant="secondary" size="sm" className="min-h-11" disabled={props.disabled}>{labels.save}</form.SubmitButton>
      </form.AppForm>
    </form>
  )
}

function BookEntryForm(props: {
  open: boolean
  onOpen: () => void
  resourceName: string
  children: ReactNode
  workspaceId: number
  csrf: string
  resourceId: string
  initialEntryId: string
  entryOptions: ListData
  engagementOptions: ListData | null
  labels: Record<string, string>
  zone: string
  disabled: boolean
  onBook: (vars: { workspaceId: number; resourceId: string; csrf: string; body: BookSchedulingRequest }, reset: () => void) => void
  onCancel: () => void
}) {
  const { labels } = props
  const form = useAppForm({
    defaultValues: { entryId: props.initialEntryId, engagementId: '', start: '' },
    onSubmit: ({ value }) => {
      props.onBook({
        workspaceId: props.workspaceId,
        resourceId: props.resourceId,
        csrf: props.csrf,
        body: { entryId: value.entryId, start: value.start, engagementId: value.engagementId === '' ? null : value.engagementId },
      }, () => form.reset())
    },
  })
    return (
    <>
      <Button variant="secondary" size="sm" className="scheduling-js-only min-h-11 w-fit" onClick={props.onOpen}>
        <form.Subscribe selector={state => state.isDefaultValue}>{empty => empty ? labels.book : labels.resumeBooking}</form.Subscribe>
      </Button>
      <Dialog surface="panel" closeOnBackdropClick open={props.open} onClose={props.onCancel} title={`${labels.book}: ${props.resourceName}`} closeLabel={labels.cancel} size="sm" preventClose={props.disabled}>
        {props.children}
        <form method="post" className="mt-4 flex flex-col gap-4" noValidate onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}>
          <form.AppForm>
            <input type="hidden" name="csrf" value={props.csrf} />
            <input type="hidden" name="intent" value="book" />
            <input type="hidden" name="resource_id" value={props.resourceId} />
            <div>
              <form.AppField name="entryId">
                {(field) => (
                  <SelectField
                    id={`booking-entry-${props.resourceId}`} name="entry_id" required
                    label={labels.entry} labelClassName={formLabelClass} className={FIELD_CLASS}
                    items={props.entryOptions}
                  />
                )}
              </form.AppField>
            </div>
            <div>
              <form.AppField name="start">
                {(field) => (
                  <field.TextField
                    id={`booking-new-start-${props.resourceId}`} name="start" type="datetime-local" required
                    label={`${labels.start} (${props.zone})`} labelClassName={formLabelClass} className={FIELD_CLASS}
                  />
                )}
              </form.AppField>
            </div>
            {props.engagementOptions !== null ? (
              <Collapsible trigger={labels.advanced} defaultOpen={Boolean(form.state.values.engagementId)} panelClassName="mt-3">
                <form.AppField name="engagementId">
                  {() => <ComboboxField id={`booking-new-engagement-${props.resourceId}`} name="engagement_id" label={labels.engagement} labelClassName={formLabelClass} className={FIELD_CLASS} items={props.engagementOptions ?? []} />}
                </form.AppField>
              </Collapsible>
            ) : null}
            <div className="flex flex-wrap gap-2">
              <form.SubmitButton className="min-h-11" disabled={props.disabled}>{labels.book}</form.SubmitButton>
              <Button type="button" variant="secondary" disabled={props.disabled} onClick={props.onCancel}>{labels.cancel}</Button>
              <form.Subscribe selector={state => state.isDefaultValue}>
                {empty => empty ? null : <Button type="button" variant="ghost" disabled={props.disabled} onClick={() => { form.reset(); props.onCancel() }}>{labels.discardDraft}</Button>}
              </form.Subscribe>
            </div>
          </form.AppForm>
        </form>
      </Dialog>
    </>
  )
}

function RenameResourceForm(props: {
  workspaceId: number
  csrf: string
  resourceId: string
  initialName: string
  initialUserId: string
  memberOptions: ListData
  labels: Record<string, string>
  disabled: boolean
  onUpdate: (vars: { workspaceId: number; resourceId: string; csrf: string; body: UpdateSchedulingResourceRequest }) => void
}) {
  const { labels } = props
  const form = useAppForm({
    defaultValues: { name: props.initialName, userId: props.initialUserId },
    onSubmit: ({ value }) => {
      props.onUpdate({
        workspaceId: props.workspaceId,
        resourceId: props.resourceId,
        csrf: props.csrf,
        body: { name: value.name, userId: value.userId === '' ? null : value.userId },
      })
    },
  })
    return (
    <form method="post" className="mt-4 flex flex-col gap-4" noValidate onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}>
      <form.AppForm>
        <input type="hidden" name="csrf" value={props.csrf} />
        <input type="hidden" name="intent" value="edit" />
        <input type="hidden" name="resource_id" value={props.resourceId} />
        <div>
          <form.AppField name="name">
            {(field) => (
              <field.TextField
                id={`scheduling-edit-name-${props.resourceId}`} name="name" type="text" required autoComplete="off"
                label={labels.name} labelClassName={formLabelClass} className={FIELD_CLASS}
              />
            )}
          </form.AppField>
        </div>
        <div>
          <form.AppField name="userId">
            {(field) => (
              <ComboboxField
                id={`scheduling-edit-user-${props.resourceId}`} name="user_id"
                label={labels.user} labelClassName={formLabelClass} className={FIELD_CLASS}
                items={props.memberOptions}
              />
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
  csrf: string
  initial: SchedulingWorkingHours[]
  labels: Record<string, string>
  disabled: boolean
  onSave: (rows: HoursRow[]) => void
}) {
  const { labels } = props
  const form = useAppForm({
    defaultValues: {
      rows: [
        ...props.initial.map((h) => ({ weekday: String(h.weekday), start: h.start, end: h.end })),
        { weekday: '1', start: '', end: '' },
      ] as HoursRow[],
    },
    onSubmit: ({ value }) => {
      props.onSave(value.rows)
    },
  })
  const rows = useSelector(form.store, (state) => state.values.rows)

  return (
    <Collapsible trigger={labels.editHours} triggerClassName={buttonVariants({ variant: 'secondary', size: 'sm', className: 'min-h-11 w-fit justify-start' })}>
      <form
        method="post"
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
          <p className={MUTED_TEXT}>{labels.hoursHelp}</p>
          {rows.map((_row, index) => (
            <fieldset key={index} className="flex flex-wrap gap-3 items-end">
              <legend className="sr-only">{labels.range}</legend>
              <div>
                <form.AppField name={`rows[${index}].weekday`}>
                  {() => (
                    <SelectField
                      id={`scheduling-hours-${props.resourceId}-${index}-day`} name="weekday"
                      label={labels.day} labelClassName="block font-medium"
                      className="mt-1 min-h-11 w-full max-w-xs"
                      items={[0, 1, 2, 3, 4, 5, 6].map((day) => ({ value: String(day), label: labels[`day_${day}`] }))}
                    />
                  )}
                </form.AppField>
              </div>
              <div>
                <form.AppField name={`rows[${index}].start`}>
                  {(field) => (
                    <field.TimeField
                      id={`scheduling-hours-${props.resourceId}-${index}-start`} name="start"
                      label={labels.start} labelClassName="block font-medium"
                      className="mt-1 min-h-11 w-full max-w-xs"
                    />
                  )}
                </form.AppField>
              </div>
              <div>
                <form.AppField name={`rows[${index}].end`}>
                  {(field) => (
                    <field.TimeField
                      id={`scheduling-hours-${props.resourceId}-${index}-end`} name="end"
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
    </Collapsible>
  )
}
