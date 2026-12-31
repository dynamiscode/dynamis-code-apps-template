import { expect, test } from 'bun:test'
import { isNotFound, isRedirect } from '@tanstack/react-router'
import { Route } from './route.tsx'
import { TableRouteError } from '../../../lib/route-boundaries'

test('workspace errors stay inside the shell and signed-out users still redirect', () => {
  expect(Route.options.errorComponent).toBe(TableRouteError)
  try {
    beforeLoad({ context: { shell: null }, location, params: { workspaceId: '1' } })
    throw new Error('expected redirect')
  } catch (error) {
    expect(isRedirect(error)).toBe(true)
  }
})

const beforeLoad = Route.options.beforeLoad
const location = { pathname: '/workspaces/999/clients', searchStr: '' }
const shell = { workspaces: [{ id: 1 }] }

test('an unavailable workspace returns not found without signing out', () => {
  try {
    beforeLoad({ context: { shell }, location, params: { workspaceId: '999' } })
    throw new Error('expected not found')
  } catch (error) {
    expect(isNotFound(error)).toBe(true)
    expect(isRedirect(error)).toBe(false)
  }
})

test('an available workspace passes the boundary', () => {
  expect(beforeLoad({ context: { shell }, location, params: { workspaceId: '1' } })).toBeUndefined()
})
