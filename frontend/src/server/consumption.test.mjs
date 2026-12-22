import { beforeEach, describe, expect, mock, test } from 'bun:test'

const requests = []
let previewStatus = 200
let mutationStatus = 201
let historyAvailable = true
let canConsume = true
const original = { id: 1, quantity: 2, effectiveOn: '2026-12-01', reason: 'Supplies', categoryId: 'category', classification: 'variable', amounts: [{ currency: 'USD', amountMinor: '1250' }] }

mock.module('@tanstack/react-start', () => ({
  createServerFn: () => ({ middleware() { return this }, validator() { return this }, handler(fn) { return fn } }),
}))
mock.module('./middleware', () => ({ sessionMiddleware: () => {} }))
mock.module('./session', () => ({ clearSessionCookies: () => {} }))
mock.module('./private-ui', () => ({
  readProblem: async (response) => response.json().catch(() => null),
  fetchAuthed: async (_context, request) => {
    requests.push(request)
    if (request.path.endsWith('/preview')) return Response.json(previewStatus === 200 ? { amounts: [{ currency: 'USD', amountMinor: '9007199254740993' }, { currency: 'JPY', amountMinor: '3' }], stock: { unit: 'item', quantity: 3, revision: 5 } } : { code: 'inventory_backdated_cost_conflict' }, { status: previewStatus })
    if (request.method === 'POST') return Response.json(mutationStatus === 201 ? { id: 'new' } : { code: 'inventory_backdated_cost_conflict' }, { status: mutationStatus })
    if (request.path.endsWith('/stock')) return Response.json({ canConsume, stock: { unit: 'item', quantity: 5, revision: 4 } })
    if (request.path.endsWith('/categories')) return Response.json({ canRead: true, categories: [{ id: 'category', name: 'Supplies', archived: false }] })
    if (request.path.endsWith('/currencies')) return Response.json({ canRead: true, currencies: [{ code: 'USD', decimals: 2 }, { code: 'JPY', decimals: 0 }] })
    if (request.path.endsWith('/consumptions')) return historyAvailable ? Response.json({ consumptions: [original] }) : new Response(null, { status: 503 })
    return new Response(null, { status: 404 })
  },
}))
const { loadConsumptionContext, reviewConsumption, confirmConsumption } = await import('./consumption')
const draft = { consumptionId: '', quantity: '2', effectiveOn: '2026-12-02', reason: 'Use supplies', categoryId: 'category', classification: 'variable' }
const context = { session: 'session', csrfCookie: 'token', origin: 'https://example.test', requestId: 'r1' }

beforeEach(() => { requests.length = 0; previewStatus = 200; mutationStatus = 201; historyAvailable = true; canConsume = true })

describe('consumption server functions', () => {
  test('review previews exact FIFO amounts and confirm sends the classified body', async () => {
    const review = await reviewConsumption({ context, data: { workspaceId: 1, entryId: 'item', csrf: 'token', draft, locale: 'en' } })
    expect(review.status).toBe(200)
    expect(review.review.amounts).toEqual(['90071992547409.93 USD', '3 JPY'])
    expect(review.review.details).toContainEqual(['Current stock', '5 item'])
    expect(review.review.details).toContainEqual(['Resulting stock', '3 item'])
    expect(review.review.expectedRevision).toBe(4)
    expect(JSON.parse(requests.find(item => item.path.endsWith('/preview')).body)).toEqual({ quantity: 2, effectiveOn: '2026-12-02', reason: 'Use supplies', categoryId: 'category', classification: 'variable', expectedRevision: 4 })
    const confirmed = await confirmConsumption({ context, data: { workspaceId: 1, entryId: 'item', csrf: 'token', draft, expectedRevision: 4, operationKey: 'operation', locale: 'en' } })
    expect(confirmed.ok).toBe(true)
    expect(JSON.parse(requests.findLast(item => item.method === 'POST').body)).toEqual({ quantity: 2, effectiveOn: '2026-12-02', reason: 'Use supplies', categoryId: 'category', classification: 'variable', expectedRevision: 4, operationKey: 'operation' })
  })

  test('correction review skips preview and confirm posts to the correction path', async () => {
    const correction = { ...draft, consumptionId: '1', quantity: '', categoryId: '', classification: '' }
    const review = await reviewConsumption({ context, data: { workspaceId: 1, entryId: 'item', csrf: 'token', draft: correction, locale: 'en' } })
    expect(review.status).toBe(200)
    expect(review.review.correction).toBe(true)
    expect(review.review.amounts).toEqual(['12.50 USD'])
    expect(requests.some(item => item.path.endsWith('/preview'))).toBe(false)
    await confirmConsumption({ context, data: { workspaceId: 1, entryId: 'item', csrf: 'token', draft: correction, expectedRevision: 4, operationKey: 'operation', locale: 'en' } })
    const post = requests.find(item => item.method === 'POST')
    expect(post.path).toEndWith('/consumptions/1/corrections')
    expect(JSON.parse(post.body)).toEqual({ effectiveOn: '2026-12-02', reason: 'Use supplies', expectedRevision: 4, operationKey: 'operation' })
  })

  test('invalid draft and denied permission do not post', async () => {
    const invalid = await reviewConsumption({ context, data: { workspaceId: 1, entryId: 'item', csrf: 'token', draft: { ...draft, quantity: '1.5' }, locale: 'en' } })
    expect(invalid.status).toBe(422)
    expect(requests.some(item => item.method === 'POST')).toBe(false)
    canConsume = false
    const denied = await loadConsumptionContext({ context, data: { workspaceId: 1, entryId: 'item', locale: 'en' } })
    expect(denied.status).toBe(403)
    historyAvailable = false
    canConsume = true
    const unavailable = await loadConsumptionContext({ context, data: { workspaceId: 1, entryId: 'item', locale: 'en' } })
    expect(unavailable.status).toBe(503)
  })

  test('server failure maps to an unknown retryable result', async () => {
    mutationStatus = 503
    const result = await confirmConsumption({ context, data: { workspaceId: 1, entryId: 'item', csrf: 'token', draft, expectedRevision: 4, operationKey: 'operation', locale: 'en' } })
    expect(result.unknown).toBe(true)
    expect(result.status).toBe(503)
  })
})
