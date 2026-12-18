import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { GroupAttendance } from './GroupAttendance.tsx'

const render = (props) => renderToStaticMarkup(createElement(GroupAttendance, { action: '/schedule', csrf: 'csrf', bookingId: 'booking', resourceId: 'resource', reservationId: 'reservation', requestKey: 'unique', attendance: null, canAttend: true, canCorrect: false, locale: 'en', ...props }))

test('attendance is recorded with ordinary forms and corrections require a reason', () => {
  const pending = render({})
  assert.match(pending, /name="intent" value="group-attendance"/)
  assert.match(pending, /value="attended"/)
  assert.match(pending, /value="absent"/)
  assert.doesNotMatch(pending, /group-correction/)
  const corrected = render({ attendance: 'absent', canCorrect: true })
  assert.match(corrected, /group-correction/)
  assert.match(corrected, /name="reason"[^>]*required/)
  assert.doesNotMatch(render({ canAttend: false, canCorrect: false }), /<form/)
})
