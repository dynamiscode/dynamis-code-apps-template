import { expect, mock, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

mock.module('./-internal-link', () => ({ InternalLink: ({ href, children }) => createElement('a', { href }, children) }))
const locale = await import('../../../../lib/locale')
mock.module('../../../../lib/locale', () => ({ ...locale, useLocale: () => 'es' }))

const calls = []
mock.module('../../../../server/finance-position', () => ({ loadFinancialPosition: async () => { calls.push('position'); return { status: 'denied' } } }))
mock.module('../../../../server/finance-accounts', () => ({ loadFinanceList: async () => { calls.push('accounts'); throw new Error('offline') } }))
mock.module('../../../../server/finance-obligations', () => ({ loadObligations: async ({ data }) => {
  calls.push('obligations')
  return { status: data.workspaceId === 2 ? 'signed-out' : 'denied' }
} }))
mock.module('../../../../server/workspace-transactions', () => ({ loadWorkspaceTransactions: async ({ data }) => { calls.push(data); return { status: 'ok', transactions: {
      page:1,limit:100,total:3,workspaceId:1,canRead:true,entries:[
        {id:'1',direction:'in',currency:'USD'},
        {id:'2',direction:'in',currency:'EUR'},
        {id:'3',direction:'in',currency:'USD',voidedAt:'2026-11-03'},
      ],
    } } } }))

const { Route } = await import('./index.tsx')
const loader = Route.options.loader

test('Fallback balances identify a partial page and link to the remaining accounts', () => {
  const data = { canRead: true, accounts: [{ id: '3', name: 'Banco', balance: 'USD 2' }], hasNext: true }
  const workspace = { features: ['finance'], permissions: ['finance_accounts:read'] }
  Route.useLoaderData = () => ({ workspace, accounts: { status: 'ok', data }, position: null, loadedAt: '' })
  Route.useSearch = () => ({})
  Route.useParams = () => ({ workspaceId: '1' })
  const render = () => renderToStaticMarkup(createElement(Route.options.component))
  const partial = render()
  expect(partial).toContain('primera página')
  expect(partial).toContain('/workspaces/1/finance/accounts?page=2')
  expect(partial).toContain('Banco')
  expect(partial).toContain('Ver cuentas')
  expect(partial).toContain('Por cobrar')
  expect(partial).not.toContain('Tarjetas')
  expect(partial).not.toContain('Por pagar')
  workspace.role = 'owner'
  workspace.permissions.push('payables:read')
  expect(render()).toContain('Tarjetas')
  expect(render()).toContain('Por pagar')
  data.hasNext = false
  expect(render()).not.toContain('primera página')
})

test('Money loads permitted sections independently and requests recent transactions', async () => {
  calls.length = 0
  const workspace = { id: 1, features: ['transactions', 'finance'], permissions: ['transactions:read', 'finance_accounts:read'] }
  const result = await loader({ params: { workspaceId: '1' }, context: { shell: { workspaces: [workspace] } } })
  expect(result.accounts).toBeNull()
  expect(result.obligations.status).toBe('denied')
  for (const direction of ['in', 'out']) expect(calls).toContainEqual({ workspaceId: 1, direction, limit: 5, sort: 'date', order: 'desc' })
  expect(calls).toContain('obligations')
  expect(calls).toContain('position')
})

test('Money does not load finance data when the feature is disabled', async () => {
  calls.length = 0
  const workspace = { id: 1, features: ['transactions'], permissions: ['transactions:read', 'finance_accounts:read'] }
  const result = await loader({ params: { workspaceId: '1' }, context: { shell: { workspaces: [workspace] } } })
  expect(result.accounts).toBeNull()
  expect(result.obligations).toBeNull()
  expect(calls).toHaveLength(2)
})

test('Money does not request sections the member cannot read', async () => {
  calls.length = 0
  const workspace = { id: 1, features: ['transactions', 'finance'], permissions: ['transactions:create'] }
  const result = await loader({ params: { workspaceId: '1' }, context: { shell: { workspaces: [workspace] } } })
  expect(result.transactions).toBeNull()
  expect(result.accounts).toBeNull()
  expect(result.obligations).toBeNull()
  expect(calls).toHaveLength(0)
})

test('Breakdowns keep the range and separate currency and voids', async () => {
  const workspace = {id:1, features:['transactions'],permissions:['transactions:read']}
  const range = {from:'2026-11-01',to:'2026-11-30'}
  for (const [breakdown,id] of [['in','1'],['void','3']]) {
    calls.length = 0
    const result = await loader({params:{workspaceId:'1'},context:{shell:{workspaces:[workspace]}},deps:{...range,breakdown,currency:'USD'}})
    expect(result.entries.map(entry=>entry.id)).toEqual([id])
    for(const call of calls) expect(call).toMatchObject(range)
  }
})

test('Signed-out obligations keep the validated filter and cutoff through sign-in', async () => {
  const { Route } = await import('./obligations.tsx')
  const deps = Route.options.loaderDeps({ search: { kind: 'cards', cutoff: '2024-11-30' } })
  await expect(Route.options.loader({ params: { workspaceId: '2' }, deps })).rejects.toMatchObject({
    options: { href: '/login?return_to=' + encodeURIComponent('/workspaces/2/finance/obligations?cutoff=2024-11-30&kind=cards') },
  })
})

test('Current tasks separate dates, scheduled and outstanding amounts without counting bills twice', async () => {
  const { dueItems } = await import('./obligations.tsx')
  const group={currency:'USD',decimals:2}
  const rows=dueItems({
    cutoff:'2026-11-02',
    supplierBills:[{...group,items:[{id:'1',dueOn:'2026-11-01'},{id:'2',dueOn:'2026-11-02'},{id:'3',settledAfterCutoff:true}]}],
    cardDebt:[{...group,items:[{id:'4',name:'Card',amountMinor:'500'}]}],
    loans:[{...group,items:[{id:'5',counterparty:'Loan',amountMinor:'400'}]}],
    upcoming:[{...group,items:[{kind:'supplier_bill',sourceId:'2'},{kind:'card_statement',sourceId:'4',dueOn:'2026-11-05',scheduledMinor:'100'}]}],
  })
  expect(rows.map(row=>row.when)).toEqual(['unknown','late','today','next'])
  expect(rows.find(row=>row.id==='4').amount).toBe('100')
})

test('Pending distinguishes two installments of the same loan after a save', async () => {
  const { dueItems } = await import('./obligations.tsx')
  const { detailQuery, obligationsSearch, pendingSource } = await import('../../../../components/finance-obligations-return')
  const items = ['11', '12'].map(installmentId => ({
    kind: 'debt_installment', sourceId: '5', dueOn: '2026-11-05', installmentId,
  }))
  const rows = dueItems({ cutoff: '2026-11-02', supplierBills: [], loans: [], cardDebt: [], upcoming: [{ items }] })
  expect(rows.map(row => row.source)).toEqual(['debts/5/11', 'debts/5/12'])
  const obligationsInstallment = obligationsSearch.obligationsInstallment.parse(Number(rows[1].installmentId))
  expect(pendingSource('debts', '5', obligationsInstallment)).toBe(rows[1].source)
  expect(detailQuery({ obligationsKind: 'debts', obligationsInstallment }, '1'))
    .toBe('?obligationsKind=debts&obligationsInstallment=12&saved=1')
})
