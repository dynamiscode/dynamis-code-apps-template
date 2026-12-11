import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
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
      path: schedulingPath(data.workspaceId),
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

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied/unavailable stay bare discriminants: no
// WorkspaceSchedulingContext exists for them, so none is fabricated.
export type WorkspaceSchedulingView =
  | { status: 'ok'; context: WorkspaceSchedulingContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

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
