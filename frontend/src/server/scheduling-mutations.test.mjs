import { beforeEach, describe, expect, mock, test } from 'bun:test'

const calls = []
let cleared = 0
let outcome = { status: 201, result: { id: 'resource-1' }, problem: null }

mock.module('@tanstack/react-start', () => ({
  createServerFn: () => ({
    middleware() { return this },
    validator() { return this },
    handler(fn) { return fn },
  }),
}))
mock.module('./middleware', () => ({ sessionMiddleware: () => {} }))
mock.module('./session', () => ({ clearSessionCookies: () => { cleared += 1 } }))
mock.module('./private-ui', () => ({
  loadAuthedGet: async () => ({ status: 'ok', data: {} }),
  mutateAuthed: async (context, input, options) => {
    calls.push({ context, input })
    if (outcome.status === 401) options?.onUnauthorized?.()
    return outcome
  },
}))

const {
  createWorkspaceSchedulingResource,
  updateWorkspaceSchedulingHours,
} = await import('./scheduling')
const context = { session: 'session', csrfCookie: 'token', origin: 'https://example.test', requestId: 'request-1' }

beforeEach(() => {
  calls.length = 0
  cleared = 0
  outcome = { status: 201, result: { id: 'resource-1' }, problem: null }
})

describe('JavaScript scheduling mutations', () => {
  test('create resource forwards the authenticated body and CSRF to the private UI API', async () => {
    const result = await createWorkspaceSchedulingResource({
      context,
      data: { workspaceId: 7, csrf: 'token', body: { name: 'Room', userId: null } },
    })
    expect(result.status).toBe(201)
    expect(calls).toHaveLength(1)
    expect(calls[0].context).toEqual(context)
    expect(calls[0].input).toEqual({
      path: '/_internal/ui/v1/workspaces/7/scheduling',
      csrf: 'token',
      body: { name: 'Room', userId: null },
    })
  })

  test('update hours encodes the resource id and keeps server-side errors', async () => {
    outcome = { status: 422, result: null, problem: { code: 'scheduling-hours-invalid' } }
    const result = await updateWorkspaceSchedulingHours({
      context,
      data: { workspaceId: 7, resourceId: 'res/1', csrf: 'token', body: { hours: [{ weekday: 1, start: '09:00', end: '17:00' }] } },
    })
    expect(result).toEqual(outcome)
    expect(calls[0].input.path).toBe('/_internal/ui/v1/workspaces/7/scheduling/res%2F1/working-hours')
    expect(calls[0].input.body).toEqual({ hours: [{ weekday: 1, start: '09:00', end: '17:00' }] })
  })

  test('a 401 clears the session while returning the unauthorized outcome', async () => {
    outcome = { status: 401, result: null, problem: { code: 'unauthorized' } }
    const result = await createWorkspaceSchedulingResource({
      context,
      data: { workspaceId: 7, csrf: 'token', body: { name: 'Room', userId: null } },
    })
    expect(result.status).toBe(401)
    expect(cleared).toBe(1)
  })
})
