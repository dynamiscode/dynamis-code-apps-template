import { beforeEach, describe, expect, mock, test } from 'bun:test'

const calls = []
let cleared = 0
let outcome = { status: 200, result: {}, problem: null }
process.env.PUBLIC_ORIGIN = 'https://example.test'
process.env.PRIVATE_UI_API_URL = 'https://private-ui.example.test'
process.env.PRIVATE_UI_SERVICE_CREDENTIAL = 'service-credential'
const actualPrivateUi = await import('./private-ui')

mock.module('@tanstack/react-start', () => ({
  createServerOnlyFn: (handler) => handler,
  createServerFn: () => ({
    middleware() { return this },
    validator() { return this },
    handler(fn) { return fn },
  }),
}))
mock.module('./middleware', () => ({ sessionMiddleware: () => {} }))
mock.module('./session', () => ({ clearSessionCookies: () => { cleared += 1 } }))
mock.module('./private-ui', () => ({
  ...actualPrivateUi,
  loadAuthedGet: async () => ({ status: 'ok', data: {} }),
  mutateAuthed: async (context, input, options) => {
    calls.push({ context, input })
    if (outcome.status === 401) options?.onUnauthorized?.()
    return outcome
  },
}))

const {
  addClientTimelineEntry,
  attestClientEmailVerification,
  sendClientEmailVerification,
  updateClientField,
  updateClientOnboarding,
} = await import('./client-detail')
const context = { session: 'session', csrfCookie: 'token', origin: 'https://example.test', requestId: 'request-1' }

beforeEach(() => {
  calls.length = 0
  cleared = 0
  outcome = { status: 200, result: {}, problem: null }
})

describe('JavaScript client detail mutations', () => {
  test('field update forwards the authenticated body and preserves conflict outcomes', async () => {
    outcome = { status: 412, result: null, problem: { code: 'client-changed' } }
    const result = await updateClientField({ context, data: { workspaceId: 1, clientId: 'c1', csrf: 'token', body: { field: 'display_name', value: 'Ada L', version: 3 } } })
    expect(result.status).toBe(412)
    expect(calls[0].input).toEqual({
      path: '/_internal/ui/v1/workspaces/1/clients/c1/detail/field',
      csrf: 'token',
      body: { field: 'display_name', value: 'Ada L', version: 3 },
    })
  })

  test('timeline message keeps the request key and nullable correction id', async () => {
    outcome = { status: 201, result: {}, problem: null }
    const result = await addClientTimelineEntry({ context, data: { workspaceId: 1, clientId: 'c1', csrf: 'token', body: { type: 'message', channel: 'email', direction: 'incoming', text: 'Private draft', requestKey: 'request-1', correctsId: null } } })
    expect(result.status).toBe(201)
    expect(calls[0].input.path).toBe('/_internal/ui/v1/workspaces/1/clients/c1/detail/timeline')
    expect(calls[0].input.body).toMatchObject({ type: 'message', channel: 'email', direction: 'incoming', text: 'Private draft', requestKey: 'request-1', correctsId: null })
  })

  test('onboarding uses the onboarding endpoint and maps the confirmation flag', async () => {
    await updateClientOnboarding({ context, data: { workspaceId: 1, clientId: 'c1', csrf: 'token', body: { action: 'activate', evidenceType: '', evidenceReference: '', engagementId: '', confirm: true } } })
    expect(calls[0].input.path).toBe('/_internal/ui/v1/workspaces/1/clients/c1/detail/onboarding')
    expect(calls[0].input.body).toEqual({ action: 'activate', evidenceType: '', evidenceReference: '', engagementId: '', confirm: true })
  })

  test('email verification actions use send and attest paths and clear session on 401', async () => {
    await sendClientEmailVerification({ context, data: { workspaceId: 1, clientId: 'c1', csrf: 'token' } })
    await attestClientEmailVerification({ context, data: { workspaceId: 1, clientId: 'c1', csrf: 'token', evidence: 'checked passport' } })
    expect(calls.map((call) => call.input.path)).toEqual([
      '/_internal/ui/v1/workspaces/1/clients/c1/email-verification/send',
      '/_internal/ui/v1/workspaces/1/clients/c1/email-verification/attest',
    ])
    expect(calls[1].input.body).toEqual({ evidence: 'checked passport' })
    outcome = { status: 401, result: null, problem: null }
    const result = await sendClientEmailVerification({ context, data: { workspaceId: 1, clientId: 'c1', csrf: 'token' } })
    expect(result.status).toBe(401)
    expect(cleared).toBe(1)
  })
})
