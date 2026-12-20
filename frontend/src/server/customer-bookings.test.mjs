import { beforeEach, expect, mock, test } from 'bun:test'

const calls = []
let status = 200
mock.module('@tanstack/react-start', () => ({
  createServerFn: () => ({ validator: () => ({ handler: (handler) => handler }) }),
  createServerOnlyFn: (handler) => handler,
}))
mock.module('@tanstack/react-start/server', () => ({
  getCookies: () => ({ session: 'session', csrf: 'token' }),
  getRequestHeader: () => undefined,
  setResponseHeader: () => undefined,
}))
mock.module('./private-ui', () => ({
  csrfCookieName: 'csrf', sessionCookieName: 'session', publicOrigin: 'https://example.test',
  privateUIFetch: async (request) => {
    calls.push(request)
    return status === 200 ? Response.json({ id: 'reservation-1' }) : Response.json({ code: 'group-session-full' }, { status })
  },
  fetchAuthed: async () => { throw new Error('unexpected fetchAuthed call') },
}))
const { handleCustomerBooking } = await import('./customer-bookings')
const request = () => new Request('https://example.test/my-bookings', {
  method: 'POST', headers: { origin: 'https://example.test', 'content-type': 'application/x-www-form-urlencoded' },
  body: new URLSearchParams({ csrf: 'token', workspace: '1', booking: 'source', reservation: 'reservation-1', targetBookingId: 'target', operation: 'move', idempotencyKey: 'move-1' }),
})
beforeEach(() => { calls.length = 0; status = 200 })

test('customer move retains the attempted target after a full response', async () => {
  status = 409
  const response = await handleCustomerBooking(request())
  expect(response.status).toBe(303)
  const location = new URL(response.headers.get('location'), 'https://example.test')
  expect(location.searchParams.get('error')).toBe('group-session-full')
  expect(location.searchParams.get('booking')).toBe('source')
  expect(location.searchParams.get('targetBookingId')).toBe('target')
  expect(location.searchParams.get('idempotencyKey')).toBe('move-1')
  expect(JSON.parse(calls[0].body)).toEqual({ targetBookingId: 'target', idempotencyKey: 'move-1' })
})

test('customer confirmation identifies the saved reservation', async () => {
  const response = await handleCustomerBooking(request())
  const location = new URL(response.headers.get('location'), 'https://example.test')
  expect(location.searchParams.get('saved')).toBe('move')
  expect(location.searchParams.get('reservation')).toBe('reservation-1')
})
