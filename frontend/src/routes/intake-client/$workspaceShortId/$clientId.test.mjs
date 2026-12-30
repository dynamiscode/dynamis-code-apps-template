import { expect, test } from 'bun:test'
import { isNotFound, isRedirect } from '@tanstack/react-router'
import { Route } from './$clientId.tsx'

const location = { pathname: '/intake-client/8992/q45d' }
const params = { workspaceShortId: '8992', clientId: 'q45d' }

function resolve(shell, entry = params) {
  try {
    Route.options.beforeLoad({ context: { shell }, location, params: entry })
  } catch (result) {
    if (isRedirect(result)) return result.options
    if (isNotFound(result)) return 'unavailable'
    throw result
  }
  throw new Error('Expected an intake redirect or an unavailable record')
}

test('a numeric-looking short ID resolves only the authorized match', () => {
  const other = { id: 8992, shortId: 'abcd' }
  const shell = { currentWorkspace: other, workspaces: [other, { id: 936, shortId: '8992' }] }
  expect(resolve(shell)).toMatchObject({
    to: '/workspaces/$workspaceId/clients/$clientId',
    params: { workspaceId: '936', clientId: 'q45d' },
    replace: true,
  })
  expect(resolve({ ...shell, workspaces: [other] })).toBe('unavailable')
  expect(resolve(shell, { ...params, clientId: 'new' })).toBe('unavailable')
})

test('sign-in retains the email path and older shells offer the inbox', () => {
  expect(resolve(null).href).toBe('/login?return_to=' + encodeURIComponent(location.pathname))
  expect(resolve({ workspaces: [{ id: 8992 }] }).href).toBe('/notifications')
})
