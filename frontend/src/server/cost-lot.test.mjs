import { beforeEach, describe, expect, mock, test } from 'bun:test'

const requests = []
let postStatus = 201
let fileResult = { canRead: true, files: [{ id: 'abc123', name: 'Receipt' }], total: 1, page: 1, limit: 100 }
const lotResult = { uncostedQuantity: 3, stock: { revision: 4, unit: 'item' }, currencies: [{ code: 'USD', decimals: 2 }], sources: [{ movementId: 11, kind: 'opening', effectiveOn: '2026-01-01', reason: 'opening', quantity: 3, availableQuantity: 1 }, { movementId: 12, kind: 'adjustment', effectiveOn: '2026-01-02', reason: 'count', quantity: 2, availableQuantity: 2 }], lots: [{ id: 7, quantity: 2, acquiredOn: '2026-01-01', reference: 'receipt', reason: 'Original reason', currency: 'USD', unitCostMinor: '125', evidenceAvailable: false, sources: [{ movementId: 11, quantity: 2 }] }] }
const draft = { lotId: '', quantity: '2', unitCost: '1.25', currency: 'USD', acquiredOn: '2026-01-01', effectiveOn: '', reference: 'receipt', reason: 'opening stock', evidenceFileId: 'abc123', attested: 'yes', sources: { 'source-11': '1', 'source-12': '1' } }

mock.module('@tanstack/react-start', () => ({
  createServerFn: () => ({ middleware() { return this }, validator() { return this }, handler(fn) { return fn } }),
}))
mock.module('./middleware', () => ({ sessionMiddleware: () => {} }))
mock.module('./session', () => ({ clearSessionCookies: () => {} }))
mock.module('./private-ui', () => ({
  readProblem: async (response) => response.json().catch(() => null),
  fetchAuthed: async (_context, request) => {
    requests.push(request)
    if (request.method === 'POST') return new Response(null, { status: postStatus })
    if (request.path.includes('/files?')) return fileResult === null ? new Response(null, { status: 404 }) : Response.json(fileResult)
    return Response.json(lotResult)
  },
}))
const { loadCostLotContext, reviewCostLot, confirmCostLot } = await import('./cost-lot')
const context = { session: 'session', csrfCookie: 'token', origin: 'https://example.test', requestId: 'r1' }

beforeEach(() => { requests.length = 0; postStatus = 201; fileResult = { canRead: true, files: [{ id: 'abc123', name: 'Receipt' }], total: 1, page: 1, limit: 100 } })

describe('cost lot server functions', () => {
  test('review validates allocations and returns exact proposed details without posting', async () => {
    const review = await reviewCostLot({ context, data: { workspaceId: 1, entryId: 'item', draft, locale: 'en' } })
    expect(review.status).toBe(200)
    expect(review.review.expectedRevision).toBe(4)
    expect(review.review.details).toContainEqual(['Unit cost', '1.25 USD'])
    expect(review.review.details.map(([label]) => label)).not.toContain('Correction effective date')
    expect(review.review.details).toContainEqual(['Evidence file ID', 'abc123'])
    expect(review.review.details).toContainEqual(['Reference', 'receipt'])
    expect(review.review.sourceDetails[0]).toContain('opening')
    expect(requests.some(request => request.method === 'POST')).toBe(false)
    const invalid = await reviewCostLot({ context, data: { workspaceId: 1, entryId: 'item', draft: { ...draft, sources: { 'source-11': '2' } }, locale: 'en' } })
    expect(invalid.status).toBe(422)
  })

  test('correction review preserves currency precision and draft', async () => {
    const response = await reviewCostLot({ context, data: { workspaceId: 1, entryId: 'item', draft: { ...draft, lotId: '7', effectiveOn: '2026-02-01', unitCost: '2,5', sources: { 'source-11': '1', 'source-12': '1' } }, locale: 'es' } })
    expect(response.status).toBe(200)
    expect(response.review.original.entries).toContainEqual(['Costo unitario', '1,25 USD'])
    expect(response.review.details).toContainEqual(['Costo unitario', '2,50 USD'])
    expect(response.review.details).toContainEqual(['Fecha efectiva de corrección', '2026-02-01'])
  })

  test('unavailable evidence files and missing draft fields preserve the draft', async () => {
    fileResult = null
    const load = await loadCostLotContext({ context, data: { workspaceId: 1, entryId: 'item', locale: 'en' } })
    expect(load.status).toBe(200)
    expect(load.context.filesAvailable).toBe(false)
    const invalid = await reviewCostLot({ context, data: { workspaceId: 1, entryId: 'item', draft, locale: 'en' } })
    expect(invalid.status).toBe(422)
  })

  test('create confirmation omits correction-only fields and correction uses the correction path', async () => {
    await confirmCostLot({ context, data: { workspaceId: 1, entryId: 'item', csrf: 'token', draft, expectedRevision: 4, operationKey: 'operation', locale: 'en' } })
    const create = requests.findLast(item => item.method === 'POST')
    expect(create.path).toEndWith('/cost-lots')
    const body = JSON.parse(create.body)
    expect(body).not.toHaveProperty('effectiveOn')
    expect(body.sources).toEqual([{ movementId: 11, quantity: 1 }, { movementId: 12, quantity: 1 }])
    expect(body.operationKey).toBe('operation')
    postStatus = 409
    const conflict = await confirmCostLot({ context, data: { workspaceId: 1, entryId: 'item', csrf: 'token', draft: { ...draft, lotId: '7', effectiveOn: '2026-02-01' }, expectedRevision: 4, operationKey: 'operation', locale: 'en' } })
    expect(conflict.status).toBe(409)
    expect(conflict.message).toContain('lot was consumed')
    expect(requests.findLast(item => item.method === 'POST').path).toEndWith('/cost-lots/7/corrections')
  })
})
