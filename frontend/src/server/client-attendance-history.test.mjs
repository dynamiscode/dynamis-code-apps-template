import { expect, mock, test } from 'bun:test'
import { encodeKey } from '../../ssr-regression-ids.mjs'

let response = Response.json({ history: [] })
let request
mock.module('./private-ui', () => ({
  privateUIFetch: async (input) => { request = input; return response },
}))
const { readClientAttendanceHistory } = await import('./client-attendance-history')

test('reads the authorized client history and preserves correction events', async () => {
  const history = [{ reservationId: '7', bookingId: '8', startsAt: '2026-01-01T09:00:00Z', timeZone: 'America/New_York', attendance: 'attended', events: [
    { id: '1', status: 'absent', reason: '', actorUserId: encodeKey('user', 3), createdAt: '2026-01-01T10:00:00Z' },
    { id: '2', status: 'attended', reason: 'Arrived late', actorUserId: encodeKey('user', 4), createdAt: '2026-01-01T10:05:00Z' },
  ] }]
  response = Response.json({ history })
  expect(await readClientAttendanceHistory(12, 'client/1', 'session', 'request')).toEqual(history)
  expect(request.path).toBe('/_internal/ui/v1/workspaces/12/clients/client%2F1/attendance-history')
  expect(request.method).toBe('GET')
})

test('hides forbidden history and reports server failures', async () => {
  response = new Response(null, { status: 403 })
  expect(await readClientAttendanceHistory(12, '1', undefined, undefined)).toBeNull()
  response = new Response(null, { status: 500 })
  await expect(readClientAttendanceHistory(12, '1', undefined, undefined)).rejects.toThrow()
})
