import { afterAll, beforeEach, describe, expect, mock, test } from 'bun:test'

const state = {
  allow: true,
  failClosed: false,
  check: { available: true, consentText: 'Please agree.', consentVersion: 'v1', offerings: [] },
  submitStatus: 200,
  submitBody: { submitted: true },
}
const limits = []
const upstream = []

mock.module('@tanstack/react-start', () => ({
  createServerFn: () => {
    const chain = { validator: () => chain, handler: (fn) => fn }
    return chain
  },
}))
mock.module('@tanstack/react-start/server', () => ({
  getRequestHeader: () => 'https://app.example',
  setResponseHeader: () => undefined,
}))
mock.module('./public-limit', () => ({
  consumePublicLimit: async (input) => {
    limits.push(input)
    return { allowed: state.allow, failClosed: state.failClosed }
  },
}))
mock.module('./private-ui', () => ({
  loadTokenPeek: async (input) => {
    upstream.push({ kind: 'check', ...input })
    return state.check
  },
  privateUIFetch: async (input) => {
    upstream.push({ kind: 'fetch', ...input })
    return new Response(JSON.stringify(state.submitBody), { status: state.submitStatus, headers: { 'content-type': 'application/json' } })
  },
}))

const { loadPublicIntake, submitPublicIntake } = await import('./intake.ts')

beforeEach(() => {
  state.allow = true
  state.failClosed = false
  state.check = { available: true, consentText: 'Please agree.', consentVersion: 'v1', offerings: [] }
  state.submitStatus = 200
  state.submitBody = { submitted: true }
  limits.length = 0
  upstream.length = 0
})

describe('public intake server functions', () => {
  test('checks a token in the JSON body with a hashed target limit', async () => {
    const result = await loadPublicIntake({ data: { token: 'opaque-token' } })
    expect(result).toMatchObject(state.check)
    expect(result.requestKey.length).toBeGreaterThan(10)
    expect(limits).toEqual([{ route: 'intake-page', target: 'opaque-token' }])
    expect(upstream[0].path).toBe('/_internal/ui/v1/intake/check')
    expect(upstream[0].path).not.toContain('opaque-token')
    expect(upstream[0].token).toBe('opaque-token')
  })

  test('submits the offering snapshot and consent version in the body without URL token leakage', async () => {
    const result = await submitPublicIntake({ data: { token: 'opaque-token', name: 'Visitor', email: 'visitor@example.test', consent: true, consentVersion: 'v1', entryId: 4, priceId: 7, entryRevision: 2, priceRevision: 3, requestKey: 'request-key-for-intake-tests-0001' } })
    expect(result).toEqual({ outcome: 'submitted' })
    expect(limits).toEqual([{ route: 'intake-submit', target: 'opaque-token' }])
    expect(upstream[0].path).toBe('/_internal/ui/v1/intake/submit')
    expect(upstream[0].path).not.toContain('opaque-token')
    expect(JSON.parse(upstream[0].body)).toMatchObject({ token: 'opaque-token', consentVersion: 'v1', entryId: 4, priceId: 7, entryRevision: 2, priceRevision: 3 })
  })

  test('maps unavailable, stale consent and validation failures to distinct outcomes', async () => {
    state.submitStatus = 404
    state.submitBody = { code: 'intake-unavailable' }
    expect(await submitPublicIntake({ data: { token: 'opaque-token', name: 'Visitor', email: 'visitor@example.test', consent: true } })).toEqual({ outcome: 'unavailable' })
    state.submitStatus = 409
    state.submitBody = { code: 'intake-consent-changed' }
    expect(await submitPublicIntake({ data: { token: 'opaque-token', name: 'Visitor', email: 'visitor@example.test', consent: true } })).toEqual({ outcome: 'consent-changed' })
    state.submitStatus = 422
    state.submitBody = { code: 'intake-invalid', detail: 'Check the fields', fields: { email: 'Enter a valid email address.' } }
    expect(await submitPublicIntake({ data: { token: 'opaque-token', name: 'Visitor', email: 'bad', consent: true } })).toEqual({ outcome: 'invalid', detail: 'Check the fields', fields: { email: 'Enter a valid email address.' } })
  })

  test('fails closed on rate limits without calling Go', async () => {
    state.allow = false
    state.failClosed = true
    expect(await submitPublicIntake({ data: { token: 'opaque-token', name: 'Visitor', email: 'visitor@example.test', consent: true } })).toEqual({ outcome: 'error', detail: 'Too many requests. Please try again later.' })
    expect(upstream).toHaveLength(0)
    expect(await loadPublicIntake({ data: { token: 'opaque-token' } })).toMatchObject({ available: false })
    expect(upstream).toHaveLength(0)
  })
})

afterAll(() => {})
