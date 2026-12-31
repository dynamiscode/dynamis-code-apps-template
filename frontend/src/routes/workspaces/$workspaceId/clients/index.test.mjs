import { expect, mock, test } from 'bun:test'

const views = await import('../../../../server/list-views')
mock.module('../../../../server/list-views', () => ({
  ...views,
  loadWorkspaceListViews: async () => null,
  resolveDefaultListView: () => ({ result: null }),
}))

const { Route } = await import('./index.tsx')

for (const count of [19, 20, 21]) {
  test(`direct client URL with ${count} conditions`, async () => {
    const filter = Array.from({ length: count }, (_, i) => `displayName:contains:Client${i}`)
    const deps = Route.options.validateSearch.parse({ filter, q: 'Lee', page: 2 })
    const requests = []
    const query = async ({ queryKey }) => {
      requests.push(queryKey[1].filters)
      return { status: 'ok', total: 100, limit: 50 }
    }
    const result = await Route.options.loader({
      params: { workspaceId: '7' }, deps, context: { queryClient: { query } },
      location: { searchStr: '?q=Lee&page=2&' + new URLSearchParams(filter.map(value => ['filter', value])) },
    })
    expect(requests).toEqual(count > 20 ? [] : [filter])
    if (count > 20) expect(result.page.clearHref).toBe('/workspaces/7/clients?q=Lee')
  })
}
