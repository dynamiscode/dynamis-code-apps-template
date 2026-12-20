import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { CheckInScanner } from './CheckInScanner.tsx'

test('check-in code entry works without camera or JavaScript', () => {
  const html = renderToStaticMarkup(createElement(CheckInScanner, { action: '/schedule', csrf: 'token', bookingId: 'session', resourceId: 'room', locale: 'en' }))
  assert.match(html, /<form(?=[^>]*method="post")(?=[^>]*action="\/schedule")[^>]*>/)
  assert.match(html, /name="intent" value="group-check-in-resolve"/)
  assert.match(html, /<input(?=[^>]*name="code")(?=[^>]*required)[^>]*>/)
  assert.match(html, /Find reservation/)
  assert.doesNotMatch(html, /Use camera/)
})
