import { beforeEach, expect, mock, test } from 'bun:test'

let reportResult

mock.module('../../../../server/finance-reports', () => ({
  loadFinanceReport: async () => reportResult,
}))

mock.module('../../../../server/finance-closing', () => ({
  loadClosing: async () => ({
    accounts: { status: 'ok', data: { accounts: [], locale: 'es' } },
    report: null,
  }),
}))

mock.module('../../../../server/list-views', () => ({
  loadWorkspaceListColumns: async () => ({ status: 'ok', columns: { listKey: 'finance.reports.expenses', visible: {}, order: [] } }),
  mutateWorkspaceListView: async () => ({ status: 'ok', context: { visible: {}, order: [] }, applied: null }),
}))

const reports = await import('./reports.tsx')

beforeEach(() => {
  reportResult = { status: 'denied' }
})

function load(context) {
  return reports.Route.options.loader({
    params: { workspaceId: '7' },
    deps: { report: 'expenses', query: '', returnQuery: '' },
    ...(context ? { context } : {}),
  })
}

test('non-ok report falls back to root context locale and en default', async () => {
  reportResult = { status: 'denied' }
  expect((await load({ locale: 'es' })).locale).toBe('es')

  reportResult = { status: 'invalid' }
  expect((await load({ locale: 'en' })).locale).toBe('en')
  expect((await load()).locale).toBe('en')
})

test('ok report keeps the server report locale', async () => {
  reportResult = { status: 'ok', data: { locale: 'es', report: 'expenses', rows: [], columns: [], totalRows: 0 } }
  expect((await load({ locale: 'en' })).locale).toBe('es')
})
