import { beforeEach, describe, expect, mock, test } from 'bun:test'

const requests = []
const getRequests = []
let cleared = 0
let getResponse = null
let outcome = { status: 201, result: { id: 7 }, problem: null }

mock.module('@tanstack/react-start', () => ({
  createServerOnlyFn: handler => handler,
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
    return getResponse ? getResponse() : Response.json(debtDetail)
  },
  loadAuthedGet: async () => ({ status: 'denied' }),
  mutateAuthed: async (_context, input, options) => {
    requests.push(input)
    if (outcome.status === 401) options?.onUnauthorized?.()
    return outcome
  },
}))

const debtDetail = {
  debt: { revision: 3, startOn: '2026-01-01', currency: 'USD', outstanding: 'USD 100.00', outstandingMinor: '10000' },
  installments: [], history: [], movements: [], canRepay: true, locale: 'en',
}
const { createDebt, previewAllocationCorrection, previewDebtRepayment, previewInstallmentChange, recordDebtRepayment, saveAllocationCorrection, saveDebtInstallment } = await import('./finance-debts')
const context = { session: 'session', csrfCookie: 'token', origin: 'https://example.test', requestId: 'request-1' }

beforeEach(() => {
  requests.length = 0; getRequests.length = 0; cleared = 0; getResponse = null
  outcome = { status: 201, result: { id: 7 }, problem: null }
})

describe('JavaScript debt mutations and reviews', () => {
  test('create debt forwards the authenticated body, CSRF and operation key', async () => {
    const body = { counterparty: 'Supplier', clientId: '', supplierId: 'sup1', direction: 'owe', principal: '12.34', currency: 'USD', startOn: '2026-01-01', reason: '', movementId: '', operationKey: 'same-key' }
    const result = await createDebt({ context, data: { workspaceId: 1, csrf: 'token', body } })
    expect(result).toEqual({ status: 201, result: { id: 7 }, problem: null })
    expect(requests[0]).toEqual({ path: '/_internal/ui/v1/workspaces/1/finance/debts', csrf: 'token', body })
    outcome = { status: 422, result: null, problem: { code: 'debt-invalid' } }
    expect((await createDebt({ context, data: { workspaceId: 1, csrf: 'token', body } })).status).toBe(422)
  })

  test('installment review validates revision and date without saving', async () => {
    const data = { workspaceId: 1, debtId: '7', csrf: 'token', dueOn: '2026-03-01', principal: '12.34', revision: 3, operationKey: 'same-key' }
    const review = await previewInstallmentChange({ context, data })
    expect(review.status).toBe(200)
    expect(review.review).toEqual({ kind: 'installment', installmentId: undefined, dueOn: '2026-03-01', principal: '12.34', currency: 'USD' })
    expect(requests).toHaveLength(0)
    expect(getRequests.at(-1).path).toBe('/_internal/ui/v1/workspaces/1/finance/debts/7')

    expect((await previewInstallmentChange({ context, data: { ...data, dueOn: '2026-02-30' } })).status).toBe(422)
    expect((await previewInstallmentChange({ context, data: { ...data, dueOn: '2025-12-31' } })).code).toBe('invalid-installment')
    expect((await previewInstallmentChange({ context, data: { ...data, principal: ' ' } })).status).toBe(422)
    expect((await previewInstallmentChange({ context, data: { ...data, revision: 2 } })).status).toBe(409)
    getResponse = () => Response.json({ code: 'debt-not-found' }, { status: 404 })
    expect((await previewInstallmentChange({ context, data })).status).toBe(404)
  })

  test('review rejects wrong CSRF or missing session before fetching', async () => {
    const data = { workspaceId: 1, debtId: '7', csrf: 'wrong', dueOn: '2026-03-01', principal: '12.34', revision: 3, operationKey: 'key' }
    expect((await previewInstallmentChange({ context, data })).status).toBe(403)
    expect((await previewInstallmentChange({ context: { ...context, session: undefined }, data: { ...data, csrf: 'token' } })).status).toBe(401)
    expect(getRequests).toHaveLength(0)
    expect(requests).toHaveLength(0)
  })

  test('installment save posts the exact draft and stale conflict keeps outcome', async () => {
    const data = { workspaceId: 1, debtId: '7', csrf: 'token', installmentId: 8, dueOn: '2026-03-01', principal: '12.34', revision: 3, operationKey: 'same-key' }
    await saveDebtInstallment({ context, data })
    expect(requests.at(-1)).toEqual({
      path: '/_internal/ui/v1/workspaces/1/finance/debts/7/installments/8', csrf: 'token',
      body: { dueOn: '2026-03-01', principal: '12.34', revision: 3, operationKey: 'same-key' },
    })
    await saveDebtInstallment({ context, data: { ...data, installmentId: undefined } })
    expect(requests.at(-1).path).toBe('/_internal/ui/v1/workspaces/1/finance/debts/7/installments')
    outcome = { status: 409, result: null, problem: { code: 'debt-conflict' } }
    const stale = await saveDebtInstallment({ context, data })
    expect(stale.status).toBe(409)
    expect(stale.problem).toEqual({ code: 'debt-conflict' })
  })

  test('allocation correction normalizes allocations and posts the replacement set', async () => {
    const data = {
      workspaceId: 1, debtId: '7', csrf: 'token', repaymentId: 11, reason: 'Wrong installment', revision: 3, operationKey: 'same-key',
      allocations: [{ installmentId: 8, amount: '5.25' }, { installmentId: 9, amount: '   ' }],
    }
    const review = await previewAllocationCorrection({ context, data })
    expect(review.status).toBe(200)
    expect(review.review).toEqual({ kind: 'allocation', allocations: [{ installmentId: 8, amount: '5.25' }], reason: 'Wrong installment' })
    expect(requests).toHaveLength(0)
    expect((await previewAllocationCorrection({ context, data: { ...data, reason: ' ' } })).status).toBe(422)

    outcome = { status: 201, result: { id: 7 }, problem: null }
    await saveAllocationCorrection({ context, data })
    expect(requests.at(-1)).toEqual({
      path: '/_internal/ui/v1/workspaces/1/finance/debts/7/repayments/11/allocations', csrf: 'token',
      body: { allocations: [{ installmentId: 8, amount: '5.25' }], reason: 'Wrong installment', revision: 3, operationKey: 'same-key' },
    })
    outcome = { status: 409, result: null, problem: { code: 'debt-conflict' } }
    expect((await saveAllocationCorrection({ context, data })).status).toBe(409)
  })

  test('repayment review and confirmation reuse exact preconditions and fetch current revision on conflict', async () => {
    const body = { movementId: 'm1', amount: '20.00', revision: 3, operationKey: 'same-key', allocations: [{ installmentId: 8, amount: '5.25' }] }
    const previewResult = { outstanding: 'USD 100.00', amount: 'USD 20.00', remaining: 'USD 80.00', currency: 'USD', movement: { movementId: 'm1', effectiveOn: '2026-02-01' } }
    outcome = { status: 200, result: previewResult, problem: null }
    const review = await previewDebtRepayment({ context, data: { workspaceId: 1, debtId: '7', csrf: 'token', body } })
    expect(review.status).toBe(200)
    expect(review.review).toEqual(previewResult)
    expect(requests.at(-1)).toEqual({ path: '/_internal/ui/v1/workspaces/1/finance/debts/7/review', csrf: 'token', body })

    outcome = { status: 201, result: { id: 7 }, problem: null }
    const saved = await recordDebtRepayment({ context, data: { workspaceId: 1, debtId: '7', csrf: 'token', body } })
    expect(saved.status).toBe(201)
    expect(requests.at(-1)).toEqual({ path: '/_internal/ui/v1/workspaces/1/finance/debts/7/repayments', csrf: 'token', body })

    outcome = { status: 409, result: null, problem: { code: 'debt-conflict' } }
    getResponse = () => Response.json({ ...debtDetail, debt: { ...debtDetail.debt, revision: 4, outstanding: 'USD 80.00' } })
    const stale = await previewDebtRepayment({ context, data: { workspaceId: 1, debtId: '7', csrf: 'token', body } })
    expect(stale.status).toBe(409)
    expect(stale.current).toEqual({ revision: 4, outstanding: 'USD 80.00' })
    const staleSave = await recordDebtRepayment({ context, data: { workspaceId: 1, debtId: '7', csrf: 'token', body } })
    expect(staleSave.status).toBe(409)
    expect(staleSave.current).toEqual({ revision: 4, outstanding: 'USD 80.00' })
  })

  test('401 mutations clear the session', async () => {
    outcome = { status: 401, result: null, problem: { code: 'unauthorized' } }
    const body = { movementId: 'm1', amount: '20.00', revision: 3, operationKey: 'key', allocations: [] }
    await recordDebtRepayment({ context, data: { workspaceId: 1, debtId: '7', csrf: 'token', body } })
    expect(cleared).toBeGreaterThan(0)
  })
})
