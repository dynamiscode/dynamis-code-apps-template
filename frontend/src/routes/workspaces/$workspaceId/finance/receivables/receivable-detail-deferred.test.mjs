import { beforeEach, expect, mock, test } from 'bun:test'
import { isRedirect } from '@tanstack/react-router'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

function gate() {
  let resolve
  let reject
  const promise = new Promise((onResolve, onReject) => {
    resolve = onResolve
    reject = onReject
  })
  return { promise, resolve, reject }
}

let calls
let detailGate
let secondaryGate

mock.module('../../../../../server/finance-receivables', () => ({
  loadReceivableDetail: () => {
    calls.push('detail')
    return detailGate.promise
  },
  loadReceivableSecondary: () => {
    calls.push('secondary')
    return secondaryGate.promise
  },
  loadReceivable: async () => ({ status: 'ok' }),
  previewReceivableCorrection: async () => ({ kind: 'unavailable', status: 502 }),
  resolveReceivableCorrectionDate: async () => ({ status: 502, result: null, problem: null }),
  submitReceivableCorrection: async () => ({ status: 502, result: null, problem: null }),
  updateCollectionSchedule: async () => ({ kind: 'error', status: 502 }),
}))

const route = await import('./$receivableId.tsx')

test('Unknown receipt results require fresh history instead of resubmission', () => {
  const view = route.ReceiptVerification({ detail: '/receivable', locale: 'es' })
  const link = view.props.children.at(-1)
  expect(link.props.reloadDocument).toBe(true)
  expect(link.props.href).toBe('/receivable')
})

test('Fresh preview requires manual verification for another receipt of the same amount', () => {
  const receipts = [{ id: '4', correctionOf: null, amountMinor: '100', reference: 'ABC' }]
  const render = amount => renderToStaticMarkup(createElement(route.ReceiptDuplicateCheck, { receipts, amount, locale: 'es' }))
  expect(render('100')).toContain('ABC')
  expect(render('100')).toContain('required')
  expect(render('101')).toBe('')
})

beforeEach(() => {
  calls = []
  detailGate = gate()
  secondaryGate = gate()
})

async function settled(promise) {
  const marker = Symbol('pending')
  return (await Promise.race([
    promise.then(() => 'settled', () => 'settled'),
    Promise.resolve().then(() => marker),
  ])) !== marker
}

const deps = { asOf: '', receiptMode: '', providerMode: '', accountPage: 1, accountId: '', collectionAfter: '', reviewId: '', saved: '' }
const okDetail = {
  status: 'ok',
  data: {
    receivable: { id: 'r1', clientId: 1, engagementId: null, amount: '10', currency: 'EUR', issueOn: '2026-01-01', dueOn: '', status: 'open', asOf: '', revision: 1 },
    history: [],
    canUpdate: false,
    locale: 'en',
    reminder: null,
  },
  csrf: 'c',
  operationKey: 'k',
}
const okSecondary = {
  status: 'ok',
  collection: null,
  providerHistory: null,
  providerPending: null,
  providerCategories: null,
  canReadStripe: false,
  providerReview: null,
  receipts: null,
  accounts: null,
  methods: null,
}

test('receivable detail awaits critical data and defers secondary data', async () => {
  const loading = route.Route.options.loader({ params: { workspaceId: '7', receivableId: 'r1' }, deps })
  expect(calls).toEqual(['detail'])
  detailGate.resolve(okDetail)
  const loaded = await loading
  expect(loaded.status).toBe('ok')
  expect(await settled(loaded.secondary)).toBe(false)
  expect(calls).toEqual(['detail', 'secondary'])
  secondaryGate.resolve(okSecondary)
  expect(await loaded.secondary).toEqual(okSecondary)
})

test('receivable detail does not start secondary data when detail is signed out', async () => {
  const loading = route.Route.options.loader({ params: { workspaceId: '7', receivableId: 'r1' }, deps })
  detailGate.resolve({ status: 'signed-out' })
  const error = await loading.then(() => null, (reason) => reason)
  expect(isRedirect(error)).toBe(true)
  expect(calls).toEqual(['detail'])
})

test('receivable detail defers a signed-out secondary request as a redirect marker', async () => {
  const loading = route.Route.options.loader({ params: { workspaceId: '7', receivableId: 'r1' }, deps })
  detailGate.resolve(okDetail)
  const loaded = await loading
  secondaryGate.resolve({ status: 'signed-out' })
  const value = await loaded.secondary.then((value) => value, (reason) => reason)
  expect(isRedirect(value)).toBe(false)
  expect(value).toEqual({ __deferredRedirect: true, href: '/login?return_to=%2Fworkspaces%2F7%2Ffinance%2Freceivables%2Fr1' })
})
