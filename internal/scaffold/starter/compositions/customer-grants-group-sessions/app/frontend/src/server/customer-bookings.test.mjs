import { beforeEach, expect, mock, test } from 'bun:test'

const cookies = { session: 'session', csrf: 'token' }
const calls = []
let status = 200
let payload = { id: 'reservation-1' }
let origin = 'https://example.test'
mock.module('@tanstack/react-start', () => ({
  createServerFn: () => ({ middleware() { return this }, validator() { return this }, handler: (handler) => handler }),
}))
mock.module('@tanstack/react-start/server', () => ({
  getCookies: () => cookies,
  getRequestHeader: (name) => name === 'origin' ? origin : undefined,
  setResponseHeader: () => undefined,
}))
mock.module('./private-ui', () => ({
  csrfCookieName: 'csrf', sessionCookieName: 'session', publicOrigin: 'https://example.test',
  readProblem: async (response) => response.json(),
  privateUIFetch: async (request) => {
    calls.push(request)
    return Response.json(payload, { status })
  },
}))
const { fetchCustomerCheckInCode, mutateCustomerBooking } = await import('./customer-bookings')

beforeEach(() => {
  calls.length = 0; status = 200; payload = { id: 'reservation-1' }; origin = 'https://example.test'
  cookies.session = 'session'; cookies.csrf = 'token'
})

test('customer move forwards the idempotency key and returns the provider error code', async () => {
  status = 409
  payload = { code: 'group-session-full' }
  const outcome = await mutateCustomerBooking({ data: { workspaceId: '1', bookingId: 'source', reservationId: 'reservation-1', operation: 'move', targetBookingId: 'target', idempotencyKey: 'move-1', csrf: 'token' } })
  expect(outcome).toMatchObject({ status: 409, reservationId: null, errorCode: 'group-session-full' })
  expect(JSON.parse(calls[0].body)).toEqual({ targetBookingId: 'target', idempotencyKey: 'move-1' })
})

test('customer confirmation returns the saved reservation id', async () => {
  const outcome = await mutateCustomerBooking({ data: { workspaceId: '1', bookingId: 'source', reservationId: 'reservation-1', operation: 'move', targetBookingId: 'target', idempotencyKey: 'move-1', csrf: 'token' } })
  expect(outcome).toMatchObject({ status: 200, reservationId: 'reservation-1', errorCode: null })
})

test('missing session, bad CSRF, and cross-origin are rejected before the private UI call', async () => {
  cookies.session = ''
  expect((await mutateCustomerBooking({ data: { workspaceId: '1', bookingId: 'source', operation: 'reserve', idempotencyKey: 'k', csrf: 'token' } })).status).toBe(401)
  cookies.session = 'session'
  expect((await mutateCustomerBooking({ data: { workspaceId: '1', bookingId: 'source', operation: 'reserve', idempotencyKey: 'k', csrf: 'wrong' } })).status).toBe(403)
  origin = 'https://evil.test'
  expect((await mutateCustomerBooking({ data: { workspaceId: '1', bookingId: 'source', operation: 'reserve', idempotencyKey: 'k', csrf: 'token' } })).status).toBe(403)
  expect(calls).toHaveLength(0)
})

test('check-in code returns the scoped code and expiry', async () => {
  payload = { code: 'checkin-code', expiresAt: '2030-01-01T00:00:00Z' }
  const outcome = await fetchCustomerCheckInCode({ data: { workspaceId: '1', bookingId: 'session', reservationId: 'reservation-1', csrf: 'token' } })
  expect(outcome).toMatchObject({ status: 200, code: 'checkin-code', expiresAt: '2030-01-01T00:00:00Z' })
  expect(calls[0].path).toBe('/_internal/ui/v1/workspaces/1/customer/bookings/session/reservations/reservation-1/check-in-code')
})
