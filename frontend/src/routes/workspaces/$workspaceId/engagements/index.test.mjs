import { expect, test } from 'bun:test'
import { Route } from './index.tsx'

const parse = (search) => Route.options.validateSearch.parse(search)

test('restricted direct entry renders denial without requesting the engagement list', async () => {
  const result = await Route.options.loader({
    params: { workspaceId: '42' },
    context: { shell: { currentWorkspace: { id: 42, permissions: [] } } },
  })
  expect(result).toEqual({ status: 'denied' })
})

test('engagement filter uses default ordering without a sort and preserves explicit sorting', () => {
  expect(parse({ stage: 'visible', direction: 'asc' })).toMatchObject({ stage: 'visible', sort: undefined, direction: undefined })
  expect(parse({ stage: 'hidden', direction: 'desc' })).toMatchObject({ stage: 'hidden', sort: undefined, direction: undefined })
  expect(parse({ stage: 'visible', sort: 'name', direction: 'desc' })).toMatchObject({ stage: 'visible', sort: 'name', direction: 'desc' })
})

test('engagement sorting defaults to ascending when direction is missing or invalid', () => {
  expect(parse({ stage: 'visible', sort: 'name' })).toMatchObject({ stage: 'visible', sort: 'name', direction: 'asc' })
  expect(parse({ stage: 'visible', sort: 'name', direction: 'invalid' })).toMatchObject({ stage: 'visible', sort: 'name', direction: 'asc' })
  expect(parse({ sort: 'name', direction: 'asc' })).toMatchObject({ sort: 'name', direction: 'asc' })
  expect(parse({ sort: 'name', direction: 'desc' })).toMatchObject({ sort: 'name', direction: 'desc' })
})
