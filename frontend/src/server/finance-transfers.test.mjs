import { beforeEach, describe, expect, mock, test } from 'bun:test'

const getRequests = []
const posts = []
let cleared = 0
let destinationDenied = false
let outcome = { status: 201, result: { id: 'transfer', sourceMovementId: 'out', destinationMovementId: 'in' }, problem: null }

const cash = { id: 'cash', name: 'Cash', currency: 'USD', balance: '$100.00', balanceMinor: '10000', movementVersion: '3', archived: false, openingAmount: '$100.00', openingOn: '2026-01-01', openingReference: 'ref', revision: 1 }
const bank = { id: 'bank', name: 'Bank', currency: 'USD', balance: '$5.00', balanceMinor: '500', movementVersion: '4', archived: false, openingAmount: '$5.00', openingOn: '2026-01-01', openingReference: 'ref', revision: 1 }
let sourceDetail = {
  account: cash,
  movements: [{ id: 'out', transferId: 'transfer', counterpartAccountId: 'bank', amount: '-$12.50', direction: 'out', corrected: false, description: 'Transfer', date: '2026-12-10' }],
  canTransfer: true, canCorrectTransfer: true,
}
let destinationDetail = { account: bank, movements: [], canTransfer: true, canCorrectTransfer: true }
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
    if (request.path.includes('?page=')) {
      if (destinationDenied) return Response.json({}, { status: 403 })
      return Response.json({ accounts: [bank, { ...bank, id: 'archived', archived: true }, { ...bank, id: 'eur', currency: 'EUR' }], hasNext: false })
    }
    if (request.path.endsWith('/bank')) return Response.json(destinationDetail)
    return Response.json(sourceDetail)
  },
  mutateAuthed: async (_context, input, options) => {
    posts.push(input)
    if (outcome.status === 401) options?.onUnauthorized?.()
    return outcome
  },
}))

const { loadTransferForm, previewTransfer, saveTransfer } = await import('./finance-transfers')
const context = { session: 'session', csrfCookie: 'token', origin: 'https://example.test', requestId: 'request-1' }
const draft = { transferId: '', destinationAccountId: 'bank', amount: '12.50', effectiveOn: '2026-12-10', reason: '', operationKey: 'key' }

beforeEach(() => {
  getRequests.length = 0; posts.length = 0; cleared = 0; destinationDenied = false
  outcome = { status: 201, result: { id: 'transfer', sourceMovementId: 'out', destinationMovementId: 'in' }, problem: null }
  sourceDetail = { ...sourceDetail, canTransfer: true, canCorrectTransfer: true }
  destinationDetail = { account: bank, movements: [], canTransfer: true, canCorrectTransfer: true }
})

describe('JavaScript finance transfer server functions', () => {
  test('load context filters active same-currency destinations and returns operation key', async () => {
    const loaded = await loadTransferForm({ context, data: { workspaceId: 1, accountId: 'cash' } })
    expect(loaded.status).toBe('ok')
    expect(loaded.context.source.name).toBe('Cash')
    expect(loaded.context.destinationAccounts).toEqual([{ id: 'bank', name: 'Bank', currency: 'USD', archived: false }])
    expect(typeof loaded.context.operationKey).toBe('string')

    const correction = await loadTransferForm({ context, data: { workspaceId: 1, accountId: 'cash', transferId: 'transfer' } })
    expect(correction.status).toBe('ok')
    expect(correction.context.correction).toBe(true)
    expect(correction.context.destinationAccountId).toBe('bank')
    expect(correction.context.movement.transferId).toBe('transfer')
  })

  test('load reports permission, correction and destination failures', async () => {
    sourceDetail = { ...sourceDetail, canTransfer: false }
    expect((await loadTransferForm({ context, data: { workspaceId: 1, accountId: 'cash' } })).httpStatus).toBe(403)
    sourceDetail = { ...sourceDetail, canTransfer: true, canCorrectTransfer: true }
    expect((await loadTransferForm({ context, data: { workspaceId: 1, accountId: 'cash', transferId: 'missing' } })).httpStatus).toBe(409)
    destinationDenied = true
    const denied = await loadTransferForm({ context, data: { workspaceId: 1, accountId: 'cash' } })
    expect(denied.code).toBe('destinations-unavailable')
  })

  test('review names both effects and preserves exact preconditions without posting', async () => {
    const review = await previewTransfer({ context, data: { workspaceId: 1, accountId: 'cash', csrf: 'token', ...draft } })
    expect(review.status).toBe(200)
    expect(review.review.source).toEqual({ id: 'cash', name: 'Cash', currency: 'USD', balance: '$100.00' })
    expect(review.review.destination).toEqual({ id: 'bank', name: 'Bank', currency: 'USD', balance: '$5.00' })
    expect(review.review.amount).toBe('12.50 USD')
    expect(review.review.expectedBalanceMinor).toBe('10000')
    expect(review.review.expectedRevision).toBe('3')
    expect(review.review.expectedDestinationBalanceMinor).toBe('500')
    expect(review.review.expectedDestinationRevision).toBe('4')
    expect(posts).toHaveLength(0)
  })

  test('correction review reverses both accounts and rejects destination mismatch', async () => {
    const fields = { ...draft, transferId: 'transfer', destinationAccountId: 'bank', amount: '', reason: 'Wrong account' }
    const review = await previewTransfer({ context, data: { workspaceId: 1, accountId: 'cash', csrf: 'token', ...fields } })
    expect(review.status).toBe(200)
    expect(review.review.correction).toBe(true)
    expect(review.review.movement.direction).toBe('out')
    expect(review.review.amount).toBe('-$12.50')
    const mismatch = await previewTransfer({ context, data: { workspaceId: 1, accountId: 'cash', csrf: 'token', ...fields, destinationAccountId: 'other' } })
    expect(mismatch.status).toBe(409)
  })

  test('review rejects invalid destinations, same currency mismatches, wrong CSRF and does not post', async () => {
    const invalid = await previewTransfer({ context, data: { workspaceId: 1, accountId: 'cash', csrf: 'token', ...draft, destinationAccountId: 'cash' } })
    expect(invalid.status).toBe(422)
    destinationDetail = { ...destinationDetail, account: { ...bank, currency: 'EUR' } }
    const currency = await previewTransfer({ context, data: { workspaceId: 1, accountId: 'cash', csrf: 'token', ...draft } })
    expect(currency.status).toBe(422)
    destinationDetail = { account: bank, movements: [], canTransfer: true, canCorrectTransfer: true }
    const noCsrf = await previewTransfer({ context, data: { workspaceId: 1, accountId: 'cash', csrf: 'wrong', ...draft } })
    expect(noCsrf.status).toBe(403)
    const noSession = await previewTransfer({ context: { ...context, session: undefined }, data: { workspaceId: 1, accountId: 'cash', csrf: 'token', ...draft } })
    expect(noSession.status).toBe(401)
    expect(posts).toHaveLength(0)
  })

  test('confirmation sends exact preconditions and returns both movement ids', async () => {
    const data = { workspaceId: 1, accountId: 'cash', csrf: 'token', ...draft, expectedBalanceMinor: '10000', expectedRevision: '3', expectedDestinationBalanceMinor: '500', expectedDestinationRevision: '4' }
    const result = await saveTransfer({ context, data })
    expect(result.status).toBe(201)
    expect(result.result).toEqual({ id: 'transfer', sourceMovementId: 'out', destinationMovementId: 'in' })
    expect(posts.at(-1)).toEqual({
      path: '/_internal/ui/v1/workspaces/1/finance/accounts/cash/transfers', csrf: 'token',
      body: { destinationAccountId: 'bank', amount: '12.50', effectiveOn: '2026-12-10', operationKey: 'key', expectedBalanceMinor: '10000', expectedRevision: '3', expectedDestinationBalanceMinor: '500', expectedDestinationRevision: '4' },
    })

    const correction = { ...data, transferId: 'transfer', amount: '', reason: 'Wrong account' }
    await saveTransfer({ context, data: correction })
    expect(posts.at(-1).path).toBe('/_internal/ui/v1/workspaces/1/finance/accounts/cash/transfers/transfer/corrections')
    expect(posts.at(-1).body).toEqual({ effectiveOn: '2026-12-10', reason: 'Wrong account', operationKey: 'key', expectedBalanceMinor: '10000', expectedRevision: '3', expectedDestinationBalanceMinor: '500', expectedDestinationRevision: '4' })
  })

  test('unknown outcomes retain same request and conflict keeps draft outcome', async () => {
    const data = { workspaceId: 1, accountId: 'cash', csrf: 'token', ...draft, expectedBalanceMinor: '10000', expectedRevision: '3', expectedDestinationBalanceMinor: '500', expectedDestinationRevision: '4' }
    outcome = { status: 503, result: null, problem: null }
    const unknown = await saveTransfer({ context, data })
    expect(unknown.status).toBe(503)
    expect(unknown.uncertain).toBe(true)
    expect(posts.at(-1).body.operationKey).toBe('key')

    outcome = { status: 201, result: { id: 'transfer' }, problem: null }
    const incomplete = await saveTransfer({ context, data })
    expect(incomplete.status).toBe(502)
    expect(incomplete.uncertain).toBe(true)

    outcome = { status: 409, result: null, problem: { code: 'transfer-conflict' } }
    const conflict = await saveTransfer({ context, data })
    expect(conflict.status).toBe(409)
    expect(conflict.uncertain).toBe(false)
  })
})
