import { beforeEach, expect, mock, test } from 'bun:test'

let reportResult
let upstream

mock.module('../../../../server/finance-reports', () => ({
  loadFinanceReport: async () => reportResult,
  fetchFinanceReportDownload: async (...args) => upstream(...args),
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

const { Route } = await import('./reports_.download.tsx')
const download = () => Route.options.server.handlers.GET({
  params: { workspaceId: '7' },
  request: new Request('https://app.example/workspaces/7/finance/reports/download?report=expenses&support=unsupported&order=date_desc&page=2', {
    headers: { 'sec-fetch-dest': 'document' },
  }),
})

test('CSV forwards the authorized UTF-8 attachment in source order across pages', async () => {
  const csv = ['date,name', ...Array.from({ length: 55 }, (_, i) => `2021-01-01,Revisión ${55 - i}`)].join('\r\n')
  const headers = { 'content-type': 'text/csv; charset=utf-8', 'content-disposition': 'attachment; filename=expenses.csv', 'x-report-role': 'reader' }
  upstream = mock(() => new Response(csv, { headers }))
  const response = await download()
  expect(upstream).toHaveBeenCalledWith(7, 'expenses', 'support=unsupported&order=date_desc')
  for (const [key, value] of Object.entries(headers)) expect(response.headers.get(key)).toBe(value)
  expect(response.headers.get('cache-control')).toBe('private, no-store')
  expect(await response.text()).toEqual(csv)
})

test('revocation and unavailable export return to the filtered page without an attachment', async () => {
  for (const [failure, fetch] of [
    ['denied', () => new Response('private', { status: 403 })],
    ['unavailable', () => { throw new Error('offline') }],
    ['limit', () => Response.json({ code: 'report-limit' }, { status: 409 })],
  ]) {
    upstream = fetch
    const response = await download()
    expect(response.status).toBe(303)
    expect(response.headers.get('location')).toBe(`/workspaces/7/finance/reports?report=expenses&support=unsupported&order=date_desc&page=2&exportError=${failure}`)
    expect(response.headers.has('content-disposition')).toBe(false)
    expect(await response.text()).toBe('')
  }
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
