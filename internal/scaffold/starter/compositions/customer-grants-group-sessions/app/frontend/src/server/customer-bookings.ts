import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import { z } from 'zod'
import { csrfCookieName, privateUIFetch, publicOrigin, readProblem, sessionCookieName } from './private-ui'
import type { Problem } from './private-ui-types'

const workspaceSchema = z.object({ id: z.string(), name: z.string() })
const bookingsSchema = z.object({
  timeZone: z.string(),
  sessions: z.array(z.object({ id: z.string(), resourceId: z.string(), resourceName: z.string(), entryName: z.string(), start: z.string(), end: z.string(), capacity: z.number(), confirmed: z.number() })),
  reservations: z.array(z.object({ id: z.string(), bookingId: z.string(), status: z.string(), courtesy: z.boolean(), attendance: z.string() })),
})
const courtesySchema = z.object({ status: z.enum(['available', 'reserved', 'used']), bookingId: z.string().optional(), reservationId: z.string().optional() })

export const loadCustomerBookings = createServerFn({ method: 'GET' })
  .validator((input: { workspace: string }) => input)
  .handler(async ({ data }) => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const session = cookies[sessionCookieName]
    if (!session) return { status: 'signed-out' as const }
    const requestId = getRequestHeader('x-request-id')
    const fetchPage = (path: string) => privateUIFetch({ path, method: 'GET', session, requestId })
    const workspacesResponse = await fetchPage('/_internal/ui/v1/customer/workspaces')
    if (workspacesResponse.status === 401) return { status: 'signed-out' as const }
    if (!workspacesResponse.ok) return { status: 'unavailable' as const }
    const workspaces = z.object({ workspaces: z.array(workspaceSchema) }).safeParse(await workspacesResponse.json())
    if (!workspaces.success) return { status: 'unavailable' as const }
    const workspace = workspaces.data.workspaces.find((item) => item.id === data.workspace) ?? (!data.workspace ? workspaces.data.workspaces[0] : undefined)
    if (!workspace) return { status: 'ok' as const, workspaces: workspaces.data.workspaces, workspace: null }
    const base = `/_internal/ui/v1/workspaces/${encodeURIComponent(workspace.id)}/customer`
    const [bookingResponse, courtesyResponse] = await Promise.all([fetchPage(`${base}/bookings`), fetchPage(`${base}/courtesy`)])
    if (bookingResponse.status === 401 || courtesyResponse.status === 401) return { status: 'signed-out' as const }
    if (!bookingResponse.ok || !courtesyResponse.ok) return { status: 'unavailable' as const }
    const bookings = bookingsSchema.safeParse(await bookingResponse.json())
    const courtesy = courtesySchema.safeParse(await courtesyResponse.json())
    if (!bookings.success || !courtesy.success) return { status: 'unavailable' as const }
    return { status: 'ok' as const, workspaces: workspaces.data.workspaces, workspace, bookings: bookings.data, courtesy: courtesy.data, csrf: cookies[csrfCookieName] ?? '', idempotencyKey: crypto.randomUUID(), now: Date.now() }
  })

type GuestGuard = { session: string; csrf: string } | { status: number; errorCode: string }

function guard(csrf: string): GuestGuard {
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  if (!session) return { status: 401, errorCode: 'signed-out' }
  const origin = getRequestHeader('origin')
  if (!publicOrigin || origin !== publicOrigin) return { status: 403, errorCode: 'forbidden' }
  if (!csrf || csrf !== cookies[csrfCookieName]) return { status: 403, errorCode: 'forbidden' }
  return { session, csrf }
}

export type CustomerBookingOperationOutcome = { status: number; reservationId: string | null; errorCode: string | null; problem: Problem | null }
export type CustomerCheckInOutcome = { status: number; code: string | null; expiresAt: string | null; errorCode: string | null }

export const mutateCustomerBooking = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: string; bookingId: string; operation: 'reserve' | 'cancel' | 'move'; reservationId?: string; targetBookingId?: string; courtesy?: boolean; idempotencyKey: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<CustomerBookingOperationOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const checked = guard(data.csrf)
    if ('status' in checked) return { status: checked.status, reservationId: null, errorCode: checked.errorCode, problem: null }
    if (!data.workspaceId || !data.bookingId || !data.idempotencyKey || (data.operation !== 'reserve' && !data.reservationId) || (data.operation === 'move' && !data.targetBookingId)) {
      return { status: 400, reservationId: null, errorCode: 'failed', problem: null }
    }
    const base = `/_internal/ui/v1/workspaces/${encodeURIComponent(data.workspaceId)}/customer/bookings/${encodeURIComponent(data.bookingId)}/reservations`
    const path = data.operation === 'reserve' ? base : `${base}/${encodeURIComponent(data.reservationId!)}/${data.operation === 'move' ? 'move' : 'cancel'}`
    const body = data.operation === 'move'
      ? { targetBookingId: data.targetBookingId, idempotencyKey: data.idempotencyKey }
      : data.operation === 'cancel'
        ? { idempotencyKey: data.idempotencyKey }
        : { courtesy: Boolean(data.courtesy), idempotencyKey: data.idempotencyKey }
    const response = await privateUIFetch({ path, method: 'POST', session: checked.session, csrf: checked.csrf, origin: publicOrigin, requestId: getRequestHeader('x-request-id'), body: JSON.stringify(body) }).catch(() => undefined)
    if (!response) return { status: 502, reservationId: null, errorCode: 'unknown', problem: null }
    if (response.status === 401) return { status: 401, reservationId: null, errorCode: 'signed-out', problem: null }
    if (response.ok) {
      const result = z.object({ id: z.string() }).safeParse(await response.json().catch(() => null))
      return { status: response.status, reservationId: result.success ? result.data.id : null, errorCode: null, problem: null }
    }
    const problem = await readProblem(response).catch(() => null) ?? null
    return { status: response.status, reservationId: null, errorCode: problem?.code ?? 'failed', problem }
  })

export const fetchCustomerCheckInCode = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: string; bookingId: string; reservationId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<CustomerCheckInOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const checked = guard(data.csrf)
    if ('status' in checked) return { status: checked.status, code: null, expiresAt: null, errorCode: checked.errorCode }
    if (!data.workspaceId || !data.bookingId || !data.reservationId) return { status: 400, code: null, expiresAt: null, errorCode: 'failed' }
    const path = `/_internal/ui/v1/workspaces/${encodeURIComponent(data.workspaceId)}/customer/bookings/${encodeURIComponent(data.bookingId)}/reservations/${encodeURIComponent(data.reservationId)}/check-in-code`
    const response = await privateUIFetch({ path, method: 'POST', session: checked.session, csrf: checked.csrf, origin: publicOrigin, requestId: getRequestHeader('x-request-id'), body: '{}' }).catch(() => undefined)
    if (!response) return { status: 502, code: null, expiresAt: null, errorCode: 'failed' }
    if (response.status === 401) return { status: 401, code: null, expiresAt: null, errorCode: 'signed-out' }
    const result = z.object({ code: z.string().min(1), expiresAt: z.string() }).safeParse(await response.json().catch(() => null))
    if (response.ok && result.success) return { status: response.status, code: result.data.code, expiresAt: result.data.expiresAt, errorCode: null }
    return { status: response.ok ? 502 : response.status, code: null, expiresAt: null, errorCode: 'failed' }
  })
