import { expect, test } from 'bun:test'
import { renderToStaticMarkup } from 'react-dom/server'
import { CustomerGrantIssued, CustomerGrantReview } from './CustomerGrantResponse'

test('review shows escaped identity and submits the invitation only on explicit acceptance', () => {
  const html = renderToStaticMarkup(<CustomerGrantReview workspaceName={'<workspace>'} clientName="Client" email="customer@example.test" csrf="csrf" code={'<secret>'} />)
  expect(html).toContain('&lt;workspace&gt;')
  expect(html).toContain('name="code" value="&lt;secret&gt;"')
  expect(html).toContain('method="post"')
  expect(html).toContain('Accept customer access')
  expect(html).not.toContain('<workspace>')
})

test('issued code is escaped and shown for secure sharing', () => {
  const html = renderToStaticMarkup(<CustomerGrantIssued code={'<secret>'} back="/client" />)
  expect(html).toContain('&lt;secret&gt;')
  expect(html).not.toContain('<secret>')
})
