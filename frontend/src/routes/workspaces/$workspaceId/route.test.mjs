import { expect, test } from 'bun:test'
import { isNotFound, isRedirect } from '@tanstack/react-router'
import { Route } from './route.tsx'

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
