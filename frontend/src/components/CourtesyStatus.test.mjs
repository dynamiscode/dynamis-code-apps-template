import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { CourtesyStatus } from './CourtesyStatus.tsx'

const render = (courtesy) => renderToStaticMarkup(createElement(CourtesyStatus, { courtesy, workspace: '12', locale: 'en' }))

test('courtesy eligibility uses text and links its authorized source session', () => {
  assert.match(render({ status: 'available' }), /Available/)
  const reserved = render({ status: 'reserved', bookingId: 'book-1' })
  assert.match(reserved, /Reserved/)
  assert.match(reserved, /scheduling\?groupSession=book-1/)
  assert.match(render({ status: 'used', bookingId: 'book-2' }), /Used/)
  assert.doesNotMatch(render({ status: 'used' }), /<a /)
})
