import { expect, test } from 'bun:test'
import { renderToStaticMarkup } from 'react-dom/server'
import { CustomerGrantSection } from './CustomerGrantSection'

const render = (status: 'none' | 'pending' | 'accepted' | 'expired' | 'revoked', canManage: boolean) => renderToStaticMarkup(<CustomerGrantSection grant={{ status, canManage, email: 'customer@example.test' }} action="/client" csrf="csrf" locale="en" />)

test('grant status and permitted ordinary form reflect current access', () => {
  for (const status of ['none', 'expired', 'revoked'] as const) {
    const html = render(status, true)
    expect(html).toContain('Issue invitation')
    expect(html).toContain('name="evidence"')
    expect(html).not.toContain('Revoke access')
  }
  for (const status of ['pending', 'accepted'] as const) {
    const html = render(status, true)
    expect(html).toContain(status === 'pending' ? 'Pending' : 'Accepted')
    expect(html).toContain('Revoke access')
    expect(html).not.toContain('Issue invitation')
  }
  const readOnly = render('accepted', false)
  expect(readOnly).toContain('Read-only access')
  expect(readOnly).not.toContain('<form')
})
