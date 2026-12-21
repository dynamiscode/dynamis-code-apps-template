import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { CustomerGrantSection } from './CustomerGrantSection.tsx'

const render = (status, canManage) => renderToStaticMarkup(createElement(CustomerGrantSection, { grant: { status, canManage, email: 'customer@example.test' }, workspaceId: 1, clientId: 'client-1', csrf: 'csrf', locale: 'en' }))

test('grant status and permitted ordinary form reflect current access', () => {
  for (const status of ['none', 'expired', 'revoked']) {
    const html = render(status, true)
    assert.ok(html.includes('Issue invitation'))
    assert.ok(html.includes('name="evidence"'))
    assert.ok(!html.includes('Revoke access'))
  }
  for (const status of ['pending', 'accepted']) {
    const html = render(status, true)
    assert.ok(html.includes(status === 'pending' ? 'Pending' : 'Accepted'))
    assert.ok(html.includes('Revoke access'))
    assert.ok(!html.includes('Issue invitation'))
  }
  const readOnly = render('accepted', false)
  assert.ok(readOnly.includes('Read-only access'))
  assert.ok(!readOnly.includes('<form'))
})
