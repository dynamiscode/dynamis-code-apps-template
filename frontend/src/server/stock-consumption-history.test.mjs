import { expect, mock, test } from 'bun:test'

let historyStatus = 200
let empty = false
const requests = []
mock.module('@tanstack/react-start', () => ({ createServerFn: () => ({ middleware() { return this }, validator() { return this }, handler(fn) { return fn } }) }))
mock.module('./middleware', () => ({ sessionMiddleware: {} }))
mock.module('./session', () => ({ clearSessionCookies: () => {} }))
mock.module('./private-ui', () => ({ readProblem: async () => null, mutateAuthed: async () => ({ status: 200, result: null, problem: null }), fetchAuthed: async (_context, request) => {
  requests.push(request.path)
  if (request.path.endsWith('/stock')) return Response.json({ canAdjust: false, canConsume: false, stock: { unit: 'item', quantity: 3, revision: 1 } })
  if (request.path.endsWith('/stock/consumptions')) return historyStatus === 200 ? Response.json({ consumptions: empty ? [] : [{ id: 1, reason: 'readable' }] }) : new Response(null, { status: historyStatus })
  if (request.path.endsWith('/categories')) return Response.json({ canRead: true, categories: [{ id: 'category', name: 'Materials' }] })
  if (request.path.endsWith('/currencies')) return Response.json({ canRead: true, currencies: [{ code: 'USD', decimals: 2 }] })
  return new Response(null, { status: 403 })
} }))
const { loadStock } = await import('./stock')

test('history is loaded with read authorization even without write permissions', async () => {
  requests.length = 0
  historyStatus = 200
  const view = await loadStock({ data: { workspaceId: 1, entryId: 'item' }, context: {} })
  expect(view.consumptionHistory.consumptions[0].reason).toBe('readable')
  expect(view.consumptionHistory.categories[0].name).toBe('Materials')
  expect(requests).toContain('/_internal/ui/v1/workspaces/1/catalog/item/stock/consumptions')
})

test('empty authorized history skips settings reads', async () => {
  requests.length = 0
  empty = true
  const view = await loadStock({ data: { workspaceId: 1, entryId: 'item' }, context: {} })
  expect(view.consumptionHistory.consumptions).toEqual([])
  expect(requests.some(path => path.endsWith('/categories') || path.endsWith('/currencies'))).toBe(false)
  empty = false
})

test('denied consumption history is omitted rather than exposed', async () => {
  historyStatus = 403
  const view = await loadStock({ data: { workspaceId: 1, entryId: 'item' }, context: {} })
  expect(view.consumptionHistory).toBeUndefined()
})
