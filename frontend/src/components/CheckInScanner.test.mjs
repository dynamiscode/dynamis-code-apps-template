import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { CheckInScanner } from './CheckInScanner.tsx'

test('check-in code entry is a JavaScript form with accessible manual entry', () => {
  const html = renderToStaticMarkup(createElement(CheckInScanner, { workspaceId: 1, csrf: 'token', bookingId: 'session', locale: 'en', reservations: [] }))
  assert.match(html, /Find by check-in code/)
  assert.match(html, /<form(?=[^>]*noValidate)(?=[^>]*method="post")/)
  assert.doesNotMatch(html, /action="/)
  assert.match(html, /<label(?=[^>]*for="check-in-code")/)
  assert.match(html, /<input(?=[^>]*id="check-in-code")(?=[^>]*name="code")(?=[^>]*required)/)
  assert.match(html, /Find reservation/)
  assert.doesNotMatch(html, /Use camera/)
})
