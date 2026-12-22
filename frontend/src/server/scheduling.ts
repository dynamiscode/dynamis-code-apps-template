import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import type {
  BookSchedulingRequest,
  CreateSchedulingResourceRequest,
  MoveSchedulingBookingRequest,
  MutationOutcome,
  PostSelectView,
  Problem,
  SchedulingBookingResult,
  SchedulingOkResult,
  SchedulingResourceResult,
  SetSchedulingBookingEngagementRequest,
  SetSchedulingBookingStatusRequest,
  UpdateSchedulingHoursRequest,
  UpdateSchedulingResourceRequest,
  UpdateSchedulingTimeZoneRequest,
  WorkspaceSchedulingContext,
} from './private-ui-types'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import type { PrivateUIContext } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceSchedulingLoadResult = PostSelectView<{ context: WorkspaceSchedulingContext; csrf: string | null }, 'unavailable'>

const schedulingPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/scheduling`

export const loadWorkspaceScheduling = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceSchedulingLoadResult> => {
    const result = await loadAuthedGet<WorkspaceSchedulingContext, false, { status: 'unavailable' }>(
      context,
      {
        path: `${schedulingPath(data.workspaceId)}/context`,
        deniedStatuses: [403],
        mapStatus: (status) => (status === 404 ? { status: 'unavailable' } : null),
        errorMessage: 'Unable to load scheduling',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', context: result.data, csrf: context.csrfCookie }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied/unavailable stay bare discriminants: no
// WorkspaceSchedulingContext exists for them, so none is fabricated.
export type WorkspaceSchedulingView = PostSelectView<{ context: WorkspaceSchedulingContext; csrf: string | null }, 'unavailable'>

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId only; the query input holds no session/CSRF/token
// values (those stay server-side in the fn).
export function workspaceSchedulingOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-scheduling', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceScheduling({ data: query }),
    select: (result): WorkspaceSchedulingView =>
      result.status === 'ok'
        ? { status: 'ok', context: result.context, csrf: result.csrf }
        : result,
  })
}

export type WorkspaceSchedulingOutcome<T> = MutationOutcome<T>

async function schedulingPost<T>(
  context: PrivateUIContext,
  path: string,
  csrf: string,
  body: Record<string, unknown>,
): Promise<WorkspaceSchedulingOutcome<T>> {
  return mutateAuthed<T>(
    context,
    { path, csrf, body },
    { onUnauthorized: () => clearSessionCookies() },
  )
}

export const createWorkspaceSchedulingResource = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; body: CreateSchedulingResourceRequest; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingResourceResult>> =>
    schedulingPost<SchedulingResourceResult>(context, schedulingPath(data.workspaceId), data.csrf, data.body),
  )

export const updateWorkspaceSchedulingTimeZone = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; body: UpdateSchedulingTimeZoneRequest; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(context, `${schedulingPath(data.workspaceId)}/time-zone`, data.csrf, data.body),
  )

export const updateWorkspaceSchedulingResource = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: { workspaceId: number; resourceId: string; body: UpdateSchedulingResourceRequest; csrf: string }) => input,
  )
  .handler(async ({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(
      context,
      `${schedulingPath(data.workspaceId)}/${encodeURIComponent(data.resourceId)}/edit`,
      data.csrf,
      data.body,
    ),
  )

export const updateWorkspaceSchedulingHours = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: { workspaceId: number; resourceId: string; body: UpdateSchedulingHoursRequest; csrf: string }) => input,
  )
  .handler(async ({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(
      context,
      `${schedulingPath(data.workspaceId)}/${encodeURIComponent(data.resourceId)}/working-hours`,
      data.csrf,
      data.body,
    ),
  )

export const bookWorkspaceScheduling = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; resourceId: string; body: BookSchedulingRequest; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingBookingResult>> =>
    schedulingPost<SchedulingBookingResult>(
      context,
      `${schedulingPath(data.workspaceId)}/${encodeURIComponent(data.resourceId)}/bookings`,
      data.csrf,
      data.body,
    ),
  )

export const moveWorkspaceSchedulingBooking = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: { workspaceId: number; resourceId: string; bookingId: string; body: MoveSchedulingBookingRequest; csrf: string }) =>
      input,
  )
  .handler(async ({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(
      context,
      `${schedulingPath(data.workspaceId)}/${encodeURIComponent(data.resourceId)}/bookings/${encodeURIComponent(data.bookingId)}/move`,
      data.csrf,
      data.body,
    ),
  )

export const setWorkspaceSchedulingBookingStatus = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: {
      workspaceId: number
      resourceId: string
      bookingId: string
      body: SetSchedulingBookingStatusRequest
      csrf: string
    }) => input,
  )
  .handler(async ({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(
      context,
      `${schedulingPath(data.workspaceId)}/${encodeURIComponent(data.resourceId)}/bookings/${encodeURIComponent(data.bookingId)}/status`,
      data.csrf,
      data.body,
    ),
  )

export const setWorkspaceSchedulingBookingEngagement = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: { workspaceId: number; bookingId: string; body: SetSchedulingBookingEngagementRequest; csrf: string }) =>
      input,
  )
  .handler(async ({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(
      context,
      `${schedulingPath(data.workspaceId)}/bookings/${encodeURIComponent(data.bookingId)}/engagement`,
      data.csrf,
      data.body,
    ),
  )

export type GroupCheckInResult = { reservationId?: string }

export const createWorkspaceGroupSession = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; resourceId: string; csrf: string; body: { entryId: string; start: string; offset: string; capacity: number } }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(context, `${schedulingPath(data.workspaceId)}/${encodeURIComponent(data.resourceId)}/group-sessions`, data.csrf, data.body),
  )

export const reserveGroupSession = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; csrf: string; body: { clientId: string; courtesy: boolean; idempotencyKey: string } }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(context, `${schedulingPath(data.workspaceId)}/group-sessions/${encodeURIComponent(data.bookingId)}/reservations`, data.csrf, data.body),
  )

export const cancelGroupReservation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; reservationId: string; csrf: string; body: { idempotencyKey: string } }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(context, `${schedulingPath(data.workspaceId)}/group-sessions/${encodeURIComponent(data.bookingId)}/reservations/${encodeURIComponent(data.reservationId)}/cancel`, data.csrf, data.body),
  )

export const moveGroupReservation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; reservationId: string; csrf: string; body: { targetBookingId: string; idempotencyKey: string } }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(context, `${schedulingPath(data.workspaceId)}/group-sessions/${encodeURIComponent(data.bookingId)}/reservations/${encodeURIComponent(data.reservationId)}/move`, data.csrf, data.body),
  )

export const updateGroupSessionCapacity = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; csrf: string; body: { capacity: number } }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(context, `${schedulingPath(data.workspaceId)}/group-sessions/${encodeURIComponent(data.bookingId)}/capacity`, data.csrf, data.body),
  )

export const recordGroupAttendance = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; reservationId: string; csrf: string; body: { status: 'attended' | 'absent'; idempotencyKey: string } }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(context, `${schedulingPath(data.workspaceId)}/group-sessions/${encodeURIComponent(data.bookingId)}/reservations/${encodeURIComponent(data.reservationId)}/attendance`, data.csrf, data.body),
  )

export const correctGroupAttendance = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; reservationId: string; csrf: string; body: { status: 'attended' | 'absent'; reason: string; expectedEventId: string; idempotencyKey: string } }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(context, `${schedulingPath(data.workspaceId)}/group-sessions/${encodeURIComponent(data.bookingId)}/reservations/${encodeURIComponent(data.reservationId)}/attendance/corrections`, data.csrf, data.body),
  )

export const resolveGroupCheckIn = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; csrf: string; code: string }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<GroupCheckInResult>> =>
    schedulingPost<GroupCheckInResult>(context, `${schedulingPath(data.workspaceId)}/group-sessions/${encodeURIComponent(data.bookingId)}/check-in/resolve`, data.csrf, { code: data.code }),
  )

export const confirmGroupCheckIn = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; csrf: string; code: string }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(context, `${schedulingPath(data.workspaceId)}/group-sessions/${encodeURIComponent(data.bookingId)}/check-in/confirm`, data.csrf, { code: data.code }),
  )
