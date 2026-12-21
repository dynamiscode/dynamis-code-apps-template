import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { GroupAttendance } from './GroupAttendance.tsx'

const render = (props) => renderToStaticMarkup(createElement(GroupAttendance, {
  onSubmit: async () => true,
  bookingId: 'booking', reservationId: 'reservation', requestKey: 'unique',
  attendance: null, canAttend: true, canCorrect: false, locale: 'en', ...props,
}))

test('attendance controls are JavaScript forms and corrections require a reason', () => {
  const pending = render({})
  assert.match(pending, />Attended</)
  assert.match(pending, />Review absence</)
  assert.doesNotMatch(pending, /Review correction/)
  const corrected = render({ attendance: 'absent', canCorrect: true })
  assert.match(corrected, /Review correction/)
  assert.match(corrected, /name="reason"[^>]*required/)
  assert.doesNotMatch(render({ attendance: 'absent', canCorrect: false }), /<(?:button|form)\b/)
  assert.equal(render({ canAttend: false, canCorrect: false, attendance: null }), '')
})
