import { beforeEach, expect, mock, test } from 'bun:test'
import { isRedirect } from '@tanstack/react-router'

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
let expectedGate
let payablesGate
let payableGate
let supplierListGate
let supplierDetailGate
let accountsGate
let optionsGate
let closingGate
let reportGate

mock.module('../../../../server/finance-expected-expenses', () => ({
  loadExpectedExpenses: () => {
    calls.push('expected-expenses')
    return expectedGate.promise
  },
  submitExpectedExpense: async () => ({ status: 'review', review: { explanation: '', details: [] }, values: {} }),
}))

mock.module('../../../../server/finance-payables', () => ({
  loadPayable: () => {
    calls.push('payable')
    return payableGate.promise
  },
  loadPayables: () => {
    calls.push('payables')
    return payablesGate.promise
  },
  loadPayableOptions: () => {
    calls.push('payable-options')
    return optionsGate.promise
  },
  submitPayable: async () => ({ status: 'review', review: {}, values: {} }),
}))

mock.module('../../../../server/finance-card-payable', () => ({
  startCardPurchase: async () => ({ status: 'ok', data: {} }),
  previewCardPurchase: async () => ({ status: 'review' }),
  saveCardPurchase: async () => ({ status: 'saved' }),
}))

mock.module('../../../../server/finance-card-credit', () => ({
  startCardCredit: async () => ({ status: 'ok', data: {} }),
  previewCardCredit: async () => ({ status: 'review' }),
  saveCardCredit: async () => ({ status: 'saved' }),
}))

mock.module('../../../../server/finance-suppliers', () => ({
  loadSupplierList: ({ data }) => {
    calls.push(`suppliers:${data.archived}`)
    return supplierListGate.promise
  },
  loadSupplierDetail: () => {
    calls.push('supplier')
    return supplierDetailGate.promise
  },
}))

mock.module('../../../../server/finance-accounts', () => ({
  loadFinanceList: () => {
    calls.push('accounts')
    return accountsGate.promise
  },
}))

mock.module('../../../../server/finance-closing', () => ({
  loadClosing: () => {
    calls.push('closing')
    return closingGate.promise
  },
}))

mock.module('../../../../server/finance-reports', () => ({
  loadFinanceReport: () => {
    calls.push('report')
    return reportGate.promise
  },
}))

const expectedIndex = await import('./expected-expenses/index.tsx')
const expectedNew = await import('./expected-expenses/new.tsx')
const payableDetail = await import('./payables/$payableId.tsx')
const payableNew = await import('./payables/new.tsx')
const reports = await import('./reports.tsx')

beforeEach(() => {
  calls = []
  expectedGate = gate()
  payablesGate = gate()
  payableGate = gate()
  supplierListGate = gate()
  supplierDetailGate = gate()
  accountsGate = gate()
  optionsGate = gate()
  closingGate = gate()
  reportGate = gate()
})

async function settled(promise) {
  const marker = Symbol('pending')
  return (await Promise.race([
    promise.then(() => 'settled', () => 'settled'),
    Promise.resolve().then(() => marker),
  ])) !== marker
}

const okSupplierList = (archived) => ({ status: 'ok', data: { suppliers: [{ id: archived ? 'archived' : 'active', name: archived ? 'Archived' : 'Active' }], canRead: true } })
const okAccounts = { status: 'ok', data: { accounts: [{ id: 'a1', name: 'Bank', balance: '10', currency: 'EUR' }], currencies: [{ Code: 'EUR', Decimals: 2, Default: true }] } }
const okOptions = { categories: [{ id: 'c1', name: 'Rent', archived: false }], methods: [{ id: 'm1', name: 'Transfer', enabled: true }] }

test('expected expenses index awaits critical data and defers supplier names', async () => {
  const loading = expectedIndex.Route.options.loader({ params: { workspaceId: '7' } })
  expect(calls).toEqual(['expected-expenses'])
  expectedGate.resolve({ status: 'ok', data: { expectedExpenses: [], canCreate: false, locale: 'en' }, csrf: 'c', operationKey: 'k' })
  const loaded = await loading
  expect(loaded.status).toBe('ok')
  expect(await settled(loaded.suppliers)).toBe(false)
  expect(calls).toEqual(['expected-expenses', 'suppliers:false', 'suppliers:true'])
  supplierListGate.resolve(okSupplierList(false))
  expect((await loaded.suppliers).map((supplier) => supplier.id)).toEqual(['active', 'active'])
})

test('expected expenses index does not start deferred suppliers when signed out', async () => {
  const loading = expectedIndex.Route.options.loader({ params: { workspaceId: '7' } })
  expectedGate.resolve({ status: 'signed-out' })
  const error = await loading.then(() => null, (reason) => reason)
  expect(isRedirect(error)).toBe(true)
  expect(calls).toEqual(['expected-expenses'])
})

test('expected expenses new awaits critical permission and defers form options', async () => {
  const loading = expectedNew.Route.options.loader({ params: { workspaceId: '7' } })
  expect(calls).toEqual(['expected-expenses'])
  expectedGate.resolve({ status: 'ok', data: { expectedExpenses: [], canCreate: true, locale: 'en' }, csrf: 'c', operationKey: 'k' })
  const loaded = await loading
  expect(loaded.status).toBe('ok')
  expect(await settled(loaded.options)).toBe(false)
  expect(calls).toEqual(['expected-expenses', 'suppliers:false', 'accounts'])
  supplierListGate.resolve(okSupplierList(false))
  accountsGate.resolve(okAccounts)
  expect(await loaded.options).toEqual({ suppliers: [{ id: 'active', name: 'Active' }], currencies: [{ Code: 'EUR', Decimals: 2, Default: true }] })
})

test('expected expenses new does not start deferred options when signed out', async () => {
  const loading = expectedNew.Route.options.loader({ params: { workspaceId: '7' } })
  expectedGate.resolve({ status: 'signed-out' })
  const error = await loading.then(() => null, (reason) => reason)
  expect(isRedirect(error)).toBe(true)
  expect(calls).toEqual(['expected-expenses'])
})

test('payable detail awaits the bill and defers supplier, accounts and options', async () => {
  const loading = payableDetail.Route.options.loader({ params: { workspaceId: '7', payableId: 'p1' } })
  expect(calls).toEqual(['payable'])
  payableGate.resolve({ status: 'ok', data: { payable: { supplierId: 's1' }, payments: [], cardPurchases: [], cardCredits: [], credits: [], revisions: [], canPay: false, canCardPurchase: false, canCredit: false, canCorrect: false }, csrf: 'c', operationKey: 'k' })
  const loaded = await loading
  expect(loaded.status).toBe('ok')
  expect(await settled(loaded.supplier)).toBe(false)
  expect(await settled(loaded.accounts)).toBe(false)
  expect(await settled(loaded.options)).toBe(false)
  expect(calls).toEqual(['payable', 'accounts', 'supplier', 'payable-options'])
  supplierDetailGate.resolve({ status: 'ok', data: { supplier: { name: 'Acme' } } })
  accountsGate.resolve(okAccounts)
  optionsGate.resolve(okOptions)
  expect(await loaded.supplier).toBe('Acme')
  expect(await loaded.accounts).toEqual(okAccounts.data.accounts)
  expect(await loaded.options).toEqual(okOptions)
})

test('payable detail does not start deferred data when signed out', async () => {
  const loading = payableDetail.Route.options.loader({ params: { workspaceId: '7', payableId: 'p1' } })
  payableGate.resolve({ status: 'signed-out' })
  const error = await loading.then(() => null, (reason) => reason)
  expect(isRedirect(error)).toBe(true)
  expect(calls).toEqual(['payable'])
})

test('payable detail defers a signed-out secondary request as a redirect rejection', async () => {
  const loading = payableDetail.Route.options.loader({ params: { workspaceId: '7', payableId: 'p1' } })
  payableGate.resolve({ status: 'ok', data: { payable: { supplierId: 's1' }, payments: [], cardPurchases: [], cardCredits: [], credits: [], revisions: [], canPay: false, canCardPurchase: false, canCredit: false, canCorrect: false }, csrf: 'c', operationKey: 'k' })
  const loaded = await loading
  supplierDetailGate.resolve({ status: 'signed-out' })
  const error = await loaded.supplier.then(() => null, (reason) => reason)
  expect(isRedirect(error)).toBe(true)
})

test('payables new awaits permission and defers supplier, currency and category options', async () => {
  const loading = payableNew.Route.options.loader({ params: { workspaceId: '7' } })
  expect(calls).toEqual(['payables'])
  payablesGate.resolve({ status: 'ok', data: { payables: [], canCreate: true, locale: 'en' }, csrf: 'c', operationKey: 'k' })
  const loaded = await loading
  expect(loaded.status).toBe('ok')
  expect(await settled(loaded.options)).toBe(false)
  expect(calls).toEqual(['payables', 'suppliers:false', 'accounts', 'payable-options'])
  supplierListGate.resolve(okSupplierList(false))
  accountsGate.resolve(okAccounts)
  optionsGate.resolve(okOptions)
  expect(await loaded.options).toEqual({
    suppliers: [{ id: 'active', name: 'Active' }],
    currencies: [{ Code: 'EUR', Decimals: 2, Default: true }],
    categories: okOptions.categories,
  })
})

test('reports awaits the report and defers closing account choices', async () => {
  const loading = reports.Route.options.loader({
    params: { workspaceId: '7' },
    deps: { report: 'payments', query: '', returnQuery: '' },
  })
  expect(calls).toEqual(['report'])
  reportGate.resolve({ status: 'ok', data: { locale: 'en', report: 'payments', rows: [], columns: [], totalRows: 0 }, locale: 'en' })
  const loaded = await loading
  expect(loaded.status).toBe('ok')
  expect(await settled(loaded.accounts)).toBe(false)
  expect(calls).toEqual(['report', 'closing'])
  closingGate.resolve({ accounts: { status: 'ok', data: { accounts: [{ id: 'a1', name: 'Bank', currency: 'EUR', archived: false }], locale: 'en' } }, report: null })
  expect(await loaded.accounts).toEqual([{ id: 'a1', name: 'Bank', currency: 'EUR', archived: false }])
})

test('reports does not load closing accounts for reports that do not filter by account', async () => {
  const loading = reports.Route.options.loader({
    params: { workspaceId: '7' },
    deps: { report: 'expenses', query: '', returnQuery: '' },
  })
  reportGate.resolve({ status: 'ok', data: { locale: 'en', report: 'expenses', rows: [], columns: [], totalRows: 0 }, locale: 'en' })
  const loaded = await loading
  expect(calls).toEqual(['report'])
  expect(await loaded.accounts).toEqual([])
})

test('reports does not start closing when the report is signed out', async () => {
  const loading = reports.Route.options.loader({
    params: { workspaceId: '7' },
    deps: { report: 'payments', query: '', returnQuery: '' },
  })
  reportGate.resolve({ status: 'signed-out' })
  const error = await loading.then(() => null, (reason) => reason)
  expect(isRedirect(error)).toBe(true)
  expect(calls).toEqual(['report'])
})

test('reports deferred closing signed-out rejects with the login redirect', async () => {
  const loading = reports.Route.options.loader({
    params: { workspaceId: '7' },
    deps: { report: 'payments', query: '', returnQuery: '' },
  })
  reportGate.resolve({ status: 'ok', data: { locale: 'en', report: 'payments', rows: [], columns: [], totalRows: 0 }, locale: 'en' })
  const loaded = await loading
  closingGate.resolve({ accounts: { status: 'signed-out' }, report: null })
  const error = await loaded.accounts.then(() => null, (reason) => reason)
  expect(isRedirect(error)).toBe(true)
})
