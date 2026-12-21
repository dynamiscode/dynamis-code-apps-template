import { beforeEach, describe, expect, mock, test } from 'bun:test'

const getRequests = []
const posts = []
let cleared = 0
let categoryDenied = false
let outcome = { status: 201, result: { id: 'movement', transactionId: 'transaction' }, problem: null }

const accountDetail = {
  account: { id: 'cash', name: 'Cash', balance: '$90,071,992,547,409.93', balanceMinor: '9007199254740993', movementVersion: '9007199254740995', currency: 'USD', archived: false },
  movements: [{ id: 'original', description: 'Receipt', amount: '$12.50', direction: 'in', corrected: false }],
  canRecord: true, canCorrect: true,
}
mock.module('@tanstack/react-start', () => ({
  createServerFn: () => ({
    middleware() { return this },
    validator() { return this },
    handler(fn) { return fn },
  }),
}))
mock.module('./middleware', () => ({ sessionMiddleware: {} }))
mock.module('./session', () => ({ clearSessionCookies: () => { cleared += 1 } }))
mock.module('./private-ui', () => ({
  fetchAuthed: async (_context, request) => {
    getRequests.push(request)
    if (request.path.endsWith('/payment-methods')) return Response.json({ methods: [{ id: 'cash', name: 'Cash', enabled: true }] })
    if (request.path.endsWith('/categories')) return categoryDenied ? Response.json({}, { status: 403 }) : Response.json({ categories: [{ id: 'supplies', name: 'Supplies', archived: false }] })
    return Response.json(accountDetail)
  },
  mutateAuthed: async (_context, input, options) => {
    posts.push(input)
    if (outcome.status === 401) options?.onUnauthorized?.()
    return outcome
  },
}))

const { loadMovementForm, previewMovement, saveMovement } = await import('./finance-movements')
const context = { session: 'session', csrfCookie: 'token', origin: 'https://example.test', requestId: 'request-1' }
const draft = { direction: 'in', amount: '12.50', effectiveOn: '2026-12-10', description: 'Receipt', categoryId: '', receiptCategory: 'Sales', counterparty: '', reference: '', paymentMethod: 'cash', operationKey: 'key', movementId: '', reason: '' }

beforeEach(() => {
  getRequests.length = 0; posts.length = 0; cleared = 0; categoryDenied = false
  outcome = { status: 201, result: { id: 'movement', transactionId: 'transaction' }, problem: null }
})

describe('JavaScript finance movement server functions', () => {
  test('load context returns account options, operation key and skips categories for money in', async () => {
    const loaded = await loadMovementForm({ context, data: { workspaceId: 1, accountId: 'cash', direction: 'in' } })
    expect(loaded.status).toBe('ok')
    expect(loaded.context.account.name).toBe('Cash')
    expect(loaded.context.methods).toEqual([{ id: 'cash', name: 'Cash', enabled: true }])
    expect(loaded.context.direction).toBe('in')
    expect(typeof loaded.context.operationKey).toBe('string')
    expect(getRequests.some(request => request.path.endsWith('/categories'))).toBe(false)

    const out = await loadMovementForm({ context, data: { workspaceId: 1, accountId: 'cash', direction: 'out' } })
    expect(out.status).toBe('ok')
    expect(out.context.categories).toEqual([{ id: 'supplies', name: 'Supplies', archived: false }])
    expect(getRequests.some(request => request.path.endsWith('/categories'))).toBe(true)

    const correction = await loadMovementForm({ context, data: { workspaceId: 1, accountId: 'cash', movementId: 'original' } })
    expect(correction.status).toBe('ok')
    expect(correction.context.correction).toBe(true)
    expect(correction.context.movement.id).toBe('original')
  })

  test('load reports unavailable categories and denied corrections', async () => {
    categoryDenied = true
    const denied = await loadMovementForm({ context, data: { workspaceId: 1, accountId: 'cash', direction: 'out' } })
    expect(denied).toEqual({ status: 'error', httpStatus: 403, code: 'categories-unavailable', message: 'Expense categories are unavailable. Your draft is retained.' })
    categoryDenied = false
    const missing = await loadMovementForm({ context, data: { workspaceId: 1, accountId: 'cash', movementId: 'missing' } })
    expect(missing.status).toBe('error')
    expect(missing.httpStatus).toBe(409)
  })

  test('review keeps exact preconditions and never posts; receipt review needs no categories', async () => {
    const review = await previewMovement({ context, data: { workspaceId: 1, accountId: 'cash', csrf: 'token', ...draft } })
    expect(review.status).toBe(200)
    expect(review.review.expectedBalanceMinor).toBe('9007199254740993')
    expect(review.review.expectedRevision).toBe('9007199254740995')
    expect(review.review.paymentMethod).toBe('Cash')
    expect(review.review.category).toBe('Sales')
    expect(posts).toHaveLength(0)

    categoryDenied = true
    const receipt = await previewMovement({ context, data: { workspaceId: 1, accountId: 'cash', csrf: 'token', ...draft } })
    expect(receipt.status).toBe(200)
    const expense = await previewMovement({ context, data: { workspaceId: 1, accountId: 'cash', csrf: 'token', ...draft, direction: 'out', categoryId: 'supplies', receiptCategory: '' } })
    expect(expense.status).toBe(403)
    expect(expense.message).toBe('Expense categories are unavailable. Your draft is retained.')
  })

  test('expense review retains category name and invalid amount retains draft without posting', async () => {
    const review = await previewMovement({ context, data: { workspaceId: 1, accountId: 'cash', csrf: 'token', ...draft, direction: 'out', categoryId: 'supplies', receiptCategory: '' } })
    expect(review.status).toBe(200)
    expect(review.review.category).toBe('Supplies')
    expect(review.review.direction).toBe('out')
    const invalid = await previewMovement({ context, data: { workspaceId: 1, accountId: 'cash', csrf: 'token', ...draft, amount: '0' } })
    expect(invalid.status).toBe(422)
    expect(posts).toHaveLength(0)
  })

  test('correction review describes original and rejects wrong CSRF', async () => {
    const fields = { ...draft, movementId: 'original', reason: 'Wrong account', effectiveOn: '2026-12-11', direction: '' }
    const review = await previewMovement({ context, data: { workspaceId: 1, accountId: 'cash', csrf: 'token', ...fields } })
    expect(review.status).toBe(200)
    expect(review.review.correction).toBe(true)
    expect(review.review.movement).toEqual({ id: 'original', description: 'Receipt', amount: '$12.50', direction: 'in' })
    expect(review.review.movementId).toBe('original')
    const denied = await previewMovement({ context, data: { workspaceId: 1, accountId: 'cash', csrf: 'wrong', ...fields } })
    expect(denied.status).toBe(403)
    const noSession = await previewMovement({ context: { ...context, session: undefined }, data: { workspaceId: 1, accountId: 'cash', csrf: 'token', ...fields } })
    expect(noSession.status).toBe(401)
    expect(posts).toHaveLength(0)
  })

  test('confirmation sends exact preconditions once and preserves idempotency key', async () => {
    const save = { ...draft, csrf: 'token', expectedBalanceMinor: '9007199254740993', expectedRevision: '9007199254740995' }
    const result = await saveMovement({ context, data: { workspaceId: 1, accountId: 'cash', ...save } })
    expect(result.status).toBe(201)
    expect(result.uncertain).toBe(false)
    expect(posts.at(-1).path).toBe('/_internal/ui/v1/workspaces/1/finance/accounts/cash/movements')
    expect(posts.at(-1).body).toMatchObject({ expectedBalanceMinor: '9007199254740993', expectedRevision: '9007199254740995', receiptCategory: 'Sales', categoryId: '', operationKey: 'key' })
  })

  test('expense and correction confirmations send the matching category and correction path', async () => {
    const expense = { ...draft, csrf: 'token', direction: 'out', categoryId: 'supplies', receiptCategory: '', expectedBalanceMinor: '9007199254740993', expectedRevision: '9007199254740995' }
    await saveMovement({ context, data: { workspaceId: 1, accountId: 'cash', ...expense } })
    expect(posts.at(-1).body).toMatchObject({ categoryId: 'supplies', receiptCategory: '' })

    const correction = { ...draft, csrf: 'token', movementId: 'original', reason: 'Wrong account', effectiveOn: '2026-12-11', direction: '', expectedBalanceMinor: '9007199254740993', expectedRevision: '9007199254740995' }
    await saveMovement({ context, data: { workspaceId: 1, accountId: 'cash', ...correction } })
    expect(posts.at(-1).path).toBe('/_internal/ui/v1/workspaces/1/finance/accounts/cash/movements/original/corrections')
    expect(posts.at(-1).body).toEqual({ effectiveOn: '2026-12-11', reason: 'Wrong account', operationKey: 'key', expectedBalanceMinor: '9007199254740993', expectedRevision: '9007199254740995' })
  })

  test('unknown outcomes keep same request and invalid direction does not post', async () => {
    const save = { ...draft, csrf: 'token', expectedBalanceMinor: '1', expectedRevision: '2' }
    const invalid = await saveMovement({ context, data: { workspaceId: 1, accountId: 'cash', ...save, direction: '' } })
    expect(invalid.status).toBe(400)
    expect(posts).toHaveLength(0)

    outcome = { status: 503, result: null, problem: null }
    const unknown = await saveMovement({ context, data: { workspaceId: 1, accountId: 'cash', ...save } })
    expect(unknown.status).toBe(503)
    expect(unknown.uncertain).toBe(true)
    expect(posts.at(-1).body).toMatchObject({ operationKey: 'key', expectedBalanceMinor: '1', expectedRevision: '2' })

    outcome = { status: 201, result: {}, problem: null }
    const incomplete = await saveMovement({ context, data: { workspaceId: 1, accountId: 'cash', ...save } })
    expect(incomplete.status).toBe(502)
    expect(incomplete.uncertain).toBe(true)

    outcome = { status: 409, result: null, problem: { code: 'movement-conflict' } }
    const stale = await saveMovement({ context, data: { workspaceId: 1, accountId: 'cash', ...save } })
    expect(stale.status).toBe(409)
    expect(stale.uncertain).toBe(false)
  })
})
