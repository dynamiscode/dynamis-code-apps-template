import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { CustomerGrantIssued, CustomerGrantReview } from './CustomerGrantResponse.tsx'

test('review shows escaped identity and submits the invitation only on explicit acceptance', () => {
  const html = renderToStaticMarkup(createElement(CustomerGrantReview, { workspaceName: '<workspace>', clientName: 'Client', email: 'customer@example.test', csrf: 'csrf', code: '<secret>' }))
  assert.ok(html.includes('&lt;workspace&gt;'))
  assert.ok(html.includes('name="code" value="&lt;secret&gt;"'))
  assert.ok(html.includes('method="post"'))
  assert.ok(html.includes('Accept customer access'))
  assert.ok(!html.includes('<workspace>'))
})

test('issued code is escaped and shown for secure sharing', () => {
  const html = renderToStaticMarkup(createElement(CustomerGrantIssued, { code: '<secret>', back: '/client' }))
  assert.ok(html.includes('&lt;secret&gt;'))
  assert.ok(!html.includes('<secret>'))
})
