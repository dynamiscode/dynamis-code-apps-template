import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  BookSchedulingRequest,
  CreateSchedulingResourceRequest,
  MoveSchedulingBookingRequest,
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
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceSchedulingLoadResult =
  | { status: 'ok'; context: WorkspaceSchedulingContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

const schedulingPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/scheduling`

export const loadWorkspaceScheduling = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<WorkspaceSchedulingLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: `${schedulingPath(data.workspaceId)}/context`,
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (response.status === 404) return { status: 'unavailable' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load scheduling')
    }
    return {
      status: 'ok',
      context: (await response.json()) as WorkspaceSchedulingContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type WorkspaceSchedulingOutcome<T> =
  | { status: number; result: T | null; problem: Problem | null }

async function schedulingPost<T>(
  path: string,
  csrf: string,
  body: Record<string, unknown>,
): Promise<WorkspaceSchedulingOutcome<T>> {
  setResponseHeader('Cache-Control', 'private, no-store')
  const response = await privateUIFetch({
    path,
    method: 'POST',
    session: getCookies()[sessionCookieName],
    csrf,
    origin: getRequestHeader('origin'),
    requestId: getRequestHeader('x-request-id'),
    body: JSON.stringify(body),
  })
  if (response.status === 401) clearSessionCookies()
  if (!response.ok)
    return { status: response.status, result: null, problem: ((await readProblem(response)) ?? null) as Problem | null }
  return { status: response.status, result: (await response.json()) as T, problem: null }
}

export const createWorkspaceSchedulingResource = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: CreateSchedulingResourceRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceSchedulingOutcome<SchedulingResourceResult>> =>
    schedulingPost<SchedulingResourceResult>(schedulingPath(data.workspaceId), data.csrf, data.body),
  )

export const updateWorkspaceSchedulingTimeZone = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: UpdateSchedulingTimeZoneRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(`${schedulingPath(data.workspaceId)}/time-zone`, data.csrf, data.body),
  )

export const updateWorkspaceSchedulingResource = createServerFn({ method: 'POST' })
  .validator(
    (input: { workspaceId: number; resourceId: string; body: UpdateSchedulingResourceRequest; csrf: string }) => input,
  )
  .handler(async ({ data }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(
      `${schedulingPath(data.workspaceId)}/${encodeURIComponent(data.resourceId)}/edit`,
      data.csrf,
      data.body,
    ),
  )

export const updateWorkspaceSchedulingHours = createServerFn({ method: 'POST' })
  .validator(
    (input: { workspaceId: number; resourceId: string; body: UpdateSchedulingHoursRequest; csrf: string }) => input,
  )
  .handler(async ({ data }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(
      `${schedulingPath(data.workspaceId)}/${encodeURIComponent(data.resourceId)}/working-hours`,
      data.csrf,
      data.body,
    ),
  )

export const bookWorkspaceScheduling = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; resourceId: string; body: BookSchedulingRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceSchedulingOutcome<SchedulingBookingResult>> =>
    schedulingPost<SchedulingBookingResult>(
      `${schedulingPath(data.workspaceId)}/${encodeURIComponent(data.resourceId)}/bookings`,
      data.csrf,
      data.body,
    ),
  )

export const moveWorkspaceSchedulingBooking = createServerFn({ method: 'POST' })
  .validator(
    (input: { workspaceId: number; resourceId: string; bookingId: string; body: MoveSchedulingBookingRequest; csrf: string }) =>
      input,
  )
  .handler(async ({ data }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(
      `${schedulingPath(data.workspaceId)}/${encodeURIComponent(data.resourceId)}/bookings/${encodeURIComponent(data.bookingId)}/move`,
      data.csrf,
      data.body,
    ),
  )

export const setWorkspaceSchedulingBookingStatus = createServerFn({ method: 'POST' })
  .validator(
    (input: {
      workspaceId: number
      resourceId: string
      bookingId: string
      body: SetSchedulingBookingStatusRequest
      csrf: string
    }) => input,
  )
  .handler(async ({ data }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(
      `${schedulingPath(data.workspaceId)}/${encodeURIComponent(data.resourceId)}/bookings/${encodeURIComponent(data.bookingId)}/status`,
      data.csrf,
      data.body,
    ),
  )

export const setWorkspaceSchedulingBookingEngagement = createServerFn({ method: 'POST' })
  .validator(
    (input: { workspaceId: number; bookingId: string; body: SetSchedulingBookingEngagementRequest; csrf: string }) =>
      input,
  )
  .handler(async ({ data }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(
      `${schedulingPath(data.workspaceId)}/bookings/${encodeURIComponent(data.bookingId)}/engagement`,
      data.csrf,
      data.body,
    ),
  )

export type GroupCheckInResult = { reservationId?: string }

export const createWorkspaceGroupSession = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; resourceId: string; csrf: string; body: { entryId: string; start: string; offset: string; capacity: number } }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(`${schedulingPath(data.workspaceId)}/${encodeURIComponent(data.resourceId)}/group-sessions`, data.csrf, data.body),
  )

export const reserveGroupSession = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; csrf: string; body: { clientId: string; courtesy: boolean; idempotencyKey: string } }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(`${schedulingPath(data.workspaceId)}/group-sessions/${encodeURIComponent(data.bookingId)}/reservations`, data.csrf, data.body),
  )

export const cancelGroupReservation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; reservationId: string; csrf: string; body: { idempotencyKey: string } }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(`${schedulingPath(data.workspaceId)}/group-sessions/${encodeURIComponent(data.bookingId)}/reservations/${encodeURIComponent(data.reservationId)}/cancel`, data.csrf, data.body),
  )

export const moveGroupReservation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; reservationId: string; csrf: string; body: { targetBookingId: string; idempotencyKey: string } }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(`${schedulingPath(data.workspaceId)}/group-sessions/${encodeURIComponent(data.bookingId)}/reservations/${encodeURIComponent(data.reservationId)}/move`, data.csrf, data.body),
  )

export const updateGroupSessionCapacity = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; csrf: string; body: { capacity: number } }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(`${schedulingPath(data.workspaceId)}/group-sessions/${encodeURIComponent(data.bookingId)}/capacity`, data.csrf, data.body),
  )

export const recordGroupAttendance = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; reservationId: string; csrf: string; body: { status: 'attended' | 'absent'; idempotencyKey: string } }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(`${schedulingPath(data.workspaceId)}/group-sessions/${encodeURIComponent(data.bookingId)}/reservations/${encodeURIComponent(data.reservationId)}/attendance`, data.csrf, data.body),
  )

export const correctGroupAttendance = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; reservationId: string; csrf: string; body: { status: 'attended' | 'absent'; reason: string; expectedEventId: string; idempotencyKey: string } }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(`${schedulingPath(data.workspaceId)}/group-sessions/${encodeURIComponent(data.bookingId)}/reservations/${encodeURIComponent(data.reservationId)}/attendance/corrections`, data.csrf, data.body),
  )

export const resolveGroupCheckIn = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; csrf: string; code: string }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<GroupCheckInResult>> =>
    schedulingPost<GroupCheckInResult>(`${schedulingPath(data.workspaceId)}/group-sessions/${encodeURIComponent(data.bookingId)}/check-in/resolve`, data.csrf, { code: data.code }),
  )

export const confirmGroupCheckIn = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; csrf: string; code: string }) => input)
  .handler(({ data, context }): Promise<WorkspaceSchedulingOutcome<SchedulingOkResult>> =>
    schedulingPost<SchedulingOkResult>(`${schedulingPath(data.workspaceId)}/group-sessions/${encodeURIComponent(data.bookingId)}/check-in/confirm`, data.csrf, { code: data.code }),
  )
