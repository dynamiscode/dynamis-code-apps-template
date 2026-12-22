import { expect, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { ClientAttendanceHistory } from './ClientAttendanceHistory'
import { encodeKey } from '../../ssr-regression-ids.mjs'

test('shows the saved outcome and each correction with actor and time', () => {
  const html = renderToStaticMarkup(createElement(ClientAttendanceHistory, { locale: 'en', unavailable: false, history: [{
    reservationId: '1', bookingId: '2', startsAt: '2026-10-01T09:00:00Z', timeZone: 'America/New_York', attendance: 'attended', events: [
      { id: '1', status: 'absent', reason: '', actorUserId: encodeKey('user', 3), createdAt: '2026-10-01T10:00:00Z' },
      { id: '2', status: 'attended', reason: 'Arrived late', actorUserId: encodeKey('user', 4), createdAt: '2026-10-01T10:05:00Z' },
    ],
  }] }))
  expect(html).toContain('Recorded: Absent')
  expect(html).toContain('Correction: Attended')
  expect(html).toContain(`User ${encodeKey('user', 3)}`)
  expect(html).toContain(`User ${encodeKey('user', 4)}`)
  expect(html).toContain('5:00')
  expect(html).toContain('6:05')
  expect(html).toContain('America/New_York')
  expect(html).toContain('Arrived late')
})

test('shows failure separately from empty and hidden history', () => {
  expect(renderToStaticMarkup(createElement(ClientAttendanceHistory, { locale: 'en', unavailable: true, history: null }))).toContain('Attendance history is unavailable.')
  expect(renderToStaticMarkup(createElement(ClientAttendanceHistory, { locale: 'en', unavailable: false, history: [] }))).toContain('No attendance recorded.')
  expect(renderToStaticMarkup(createElement(ClientAttendanceHistory, { locale: 'en', unavailable: false, history: null }))).toBe('')
})
