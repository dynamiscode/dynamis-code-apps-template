import { beforeEach, describe, expect, mock, test } from 'bun:test'

const calls = []
let mutationStatus = 200
let stockStatus = 200

mock.module('@tanstack/react-start', () => ({
  createServerFn: () => ({ middleware() { return this }, validator() { return this }, handler(fn) { return fn } }),
}))
mock.module('./middleware', () => ({ sessionMiddleware: () => {} }))
mock.module('./session', () => ({ clearSessionCookies: () => {} }))
mock.module('./private-ui', () => ({
  readProblem: async (response) => response.json().catch(() => null),
  fetchAuthed: async (_context, request) => {
    calls.push({ kind: 'fetch', ...request })
    return stockStatus === 200 ? Response.json({ canAdjust: true, canPurchase: false, canReadPurchases: false, stock: { unit: 'pieces', quantity: 5, threshold: 2, revision: 3 }, movements: [], purchases: [] }) : new Response(null, { status: stockStatus })
  },
  mutateAuthed: async (_context, input) => {
    calls.push({ kind: 'mutate', ...input })
    return { status: mutationStatus, result: mutationStatus < 400 ? { revision: 4 } : null, problem: null }
  },
}))
const { enableStock, reviewStockAdjustment, adjustStock } = await import('./stock')
const context = { session: 'session', csrfCookie: 'token', origin: 'https://example.test', requestId: 'r1' }

beforeEach(() => { calls.length = 0; mutationStatus = 200; stockStatus = 200 })

describe('stock server functions', () => {
  test('enable validates on the server and posts the opening draft', async () => {
    const invalid = await enableStock({ context, data: { workspaceId: 1, entryId: 'item', csrf: 'token', unit: '', quantity: 5, threshold: null, effectiveOn: '2026-01-02', operationKey: 'key' } })
    expect(invalid.status).toBe(422)
    expect(calls).toHaveLength(0)
    const result = await enableStock({ context, data: { workspaceId: 1, entryId: 'item', csrf: 'token', unit: 'pieces', quantity: 5, threshold: 2, effectiveOn: '2026-01-02', operationKey: 'key' } })
    expect(result.status).toBe(200)
    expect(calls[0].path).toBe('/_internal/ui/v1/workspaces/1/catalog/item/stock/enable')
    expect(calls[0].body).toEqual({ unit: 'pieces', quantity: 5, threshold: 2, effectiveOn: '2026-01-02', operationKey: 'key' })
  })

  test('adjustment review computes the resulting quantity without posting', async () => {
    const review = await reviewStockAdjustment({ context, data: { workspaceId: 1, entryId: 'item', quantity: -10, effectiveOn: '2026-01-03', reason: 'Damaged stock' } })
    expect(review.status).toBe(422)
    const valid = await reviewStockAdjustment({ context, data: { workspaceId: 1, entryId: 'item', quantity: -3, effectiveOn: '2026-01-03', reason: 'Damaged stock' } })
    expect(valid.status).toBe(200)
    expect(valid.review).toEqual({ current: 5, unit: 'pieces', quantity: -3, resulting: 2, effectiveOn: '2026-01-03', reason: 'Damaged stock', revision: 3 })
    expect(calls.every(call => call.kind === 'fetch')).toBe(true)
  })

  test('adjustment confirmation sends the expected revision and preserves conflicts', async () => {
    const result = await adjustStock({ context, data: { workspaceId: 1, entryId: 'item', csrf: 'token', quantity: -3, effectiveOn: '2026-01-03', reason: 'Damaged stock', expectedRevision: 3, operationKey: 'key' } })
    expect(result.status).toBe(200)
    expect(calls[0].path).toBe('/_internal/ui/v1/workspaces/1/catalog/item/stock/adjustments')
    expect(calls[0].body).toEqual({ quantity: -3, effectiveOn: '2026-01-03', reason: 'Damaged stock', operationKey: 'key', expectedRevision: 3 })
    mutationStatus = 409
    const conflict = await adjustStock({ context, data: { workspaceId: 1, entryId: 'item', csrf: 'token', quantity: -3, effectiveOn: '2026-01-03', reason: 'Damaged stock', expectedRevision: 3, operationKey: 'key' } })
    expect(conflict.status).toBe(409)
  })
})
