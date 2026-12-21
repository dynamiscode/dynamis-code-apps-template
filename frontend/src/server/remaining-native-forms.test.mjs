import { afterAll, beforeEach, describe, expect, mock, test } from 'bun:test'

const cookies = { '__Host-session': 'session', '__Host-csrf': 'token' }
const calls = []
const state = {
  clientStatus: 200,
  clientCode: '',
  clientFields: undefined,
  timelineStatus: 201,
  archiveStatus: 200,
  clientVersion: 3,
}

const problem = (status, code, extra = {}) =>
  Response.json({ code, detail: 'Problem', ...extra }, { status, headers: { 'content-type': 'application/problem+json' } })

process.env.PUBLIC_ORIGIN = 'https://example.test'
process.env.PRIVATE_UI_API_URL = 'https://private-ui.example.test'
process.env.PRIVATE_UI_SERVICE_CREDENTIAL = 'service-credential'

mock.module('@tanstack/react-start', () => ({
  createServerOnlyFn: (handler) => handler,
  createMiddleware: () => ({ server: () => ({}) }),
  createServerFn: () => {
    const chain = {
      middleware: () => chain,
      validator: () => chain,
      handler: (fn) => fn,
    }
    return chain
  },
}))
mock.module('@tanstack/react-start/server', () => ({
  getCookies: () => cookies,
  getRequestHeader: () => undefined,
  setResponseHeader: () => undefined,
}))
mock.module('./session', () => ({ clearSessionCookies: () => undefined }))
const originalFetch = globalThis.fetch
globalThis.fetch = async (url, options = {}) => {
  const parsed = new URL(url)
  const request = { path: `${parsed.pathname}${parsed.search}`, method: options.method ?? 'GET', body: options.body }
  calls.push(request)
  const { path, method } = request
  if (path.includes('/clients/') && path.endsWith('/detail') && method === 'GET') {
    return Response.json({
      workspaceId: 1, locale: 'en',
      client: { id: 'c1', displayName: 'Ada', email: 'ada@example.test', phone: '123', notes: 'note', possibleDuplicate: false, version: state.clientVersion, createdAt: '', updatedAt: '' },
      canUpdate: true, canArchive: true, canRestore: true, canManageFields: false, customValuesVisible: true,
      customValues: [{ fieldId: 'f1', label: 'Tier', type: 'single_choice', value: 'basic', displayValue: 'Basic', choices: [{ value: 'basic', label: 'Basic' }, { value: 'pro', label: 'Pro' }] }],
      timeline: [{ id: 't1', type: 'note', channel: '', text: 'first', authorEmail: 'a@example.test', createdAt: '2026-01-01T00:00:00Z' }],
      timelinePage: 1, timelineHasMore: false, engagementsEnabled: false, engagements: [], hasOpenStage: false, canCreateEngagement: false, canReadStages: false,
    })
  }
  if (path.includes('/clients/') && method === 'POST') {
    if (path.endsWith('/timeline')) return state.timelineStatus === 201 ? Response.json({}, { status: 201 }) : problem(state.timelineStatus, 'timeline-invalid', { fields: state.clientFields })
    if (path.endsWith('/archive') || path.endsWith('/unarchive')) return state.archiveStatus === 200 ? Response.json({}, { status: 200 }) : problem(state.archiveStatus, 'client-failure')
    return state.clientStatus === 200 ? Response.json({}, { status: 200 }) : problem(state.clientStatus, state.clientCode, { fields: state.clientFields })
  }
  return Response.json({}, { status: 404 })
}
afterAll(() => { globalThis.fetch = originalFetch })

const { handleClientDetailNative } = await import('./client-detail')
const request = (path, fields, origin = 'https://example.test') => new Request(`https://example.test${path}`, {
  method: 'POST',
  headers: { origin, 'content-type': 'application/x-www-form-urlencoded' },
  body: new URLSearchParams({ csrf: 'token', locale: 'en', ...fields }),
})

beforeEach(() => {
  calls.length = 0
  cookies['__Host-session'] = 'session'
  cookies['__Host-csrf'] = 'token'
  state.clientStatus = 200
  state.clientCode = ''
  state.clientFields = undefined
  state.timelineStatus = 201
  state.archiveStatus = 200
  state.clientVersion = 3
})

describe('remaining native forms guard', () => {
  test('client detail rejects bad CSRF, missing session, and cross-origin without calling Go', async () => {
    expect((await handleClientDetailNative(request('/', { csrf: 'wrong' }), '1', 'c1')).status).toBe(403)
    expect((await handleClientDetailNative(request('/', {}, 'https://evil.test'), '1', 'c1')).status).toBe(403)
    cookies['__Host-session'] = ''
    expect((await handleClientDetailNative(request('/x', {}), '1', 'c1')).status).toBe(303)
    cookies['__Host-session'] = 'session'
    expect(calls).toHaveLength(0)
  })
})

describe('client detail native', () => {
  test('field save redirects; conflict shows current value with fresh version and draft', async () => {
    const saved = await handleClientDetailNative(request('/x', { operation: 'field', field: 'display_name', value: 'Ada L', version: '3' }), '1', 'c1')
    expect(saved.status).toBe(303)
    expect(saved.headers.get('location')).toBe('/workspaces/1/clients/c1')

    state.clientStatus = 412
    state.clientCode = 'client-changed'
    state.clientVersion = 4
    const conflict = await handleClientDetailNative(request('/x', { operation: 'value', fieldId: 'f1', value: 'pro', version: '3' }), '1', 'c1')
    expect(conflict.status).toBe(412)
    const html = await conflict.text()
    expect(html).toContain('name="version" value="4"')
    expect(html).toContain('value="pro" selected')
    expect(html).toContain('Basic')

    state.clientStatus = 200
    const retry = await handleClientDetailNative(request('/x', { operation: 'value', fieldId: 'f1', value: 'pro', version: '4' }), '1', 'c1')
    expect(retry.status).toBe(303)
    expect(JSON.parse(calls.at(-1).body)).toEqual({ value: 'pro', version: 4 })
  })

  test('timeline validation preserves draft; valid timeline redirects', async () => {
    state.timelineStatus = 422
    state.clientFields = { text: 'required' }
    const invalid = await handleClientDetailNative(request('/x', { operation: 'timeline', type: 'note', channel: 'phone', text: 'Draft entry', correctsId: 't1' }), '1', 'c1')
    expect(invalid.status).toBe(422)
    const html = await invalid.text()
    expect(html).toContain('Draft entry')
    expect(html).toContain('value="phone" selected')

    state.timelineStatus = 201
    const saved = await handleClientDetailNative(request('/x', { operation: 'timeline', type: 'call', channel: '', text: 'Called', correctsId: '' }), '1', 'c1')
    expect(saved.status).toBe(303)
    expect(saved.headers.get('location')).toBe('/workspaces/1/clients/c1#client-timeline-heading')
    expect(JSON.parse(calls.at(-1).body)).toEqual({ type: 'call', channel: '', text: 'Called', correctsId: null })
  })

  test('record message preserves rejected draft and retries the same request', async () => {
    const draft = { operation: 'timeline', type: 'message', direction: 'incoming', channel: '', text: 'A private draft', requestKey: 'request-1' }
    const invalid = await handleClientDetailNative(request('/x', draft), '1', 'c1')
    expect(invalid.status).toBe(422)
    const html = await invalid.text()
    expect(html).toContain('Choose a channel.')
    expect(html).toContain('A private draft')
    expect(html).toContain('value="request-1"')
    state.timelineStatus = 201
    const saved = await handleClientDetailNative(request('/x', { ...draft, channel: 'email' }), '1', 'c1')
    expect(saved.status).toBe(303)
    expect(JSON.parse(calls.at(-1).body)).toMatchObject({ type: 'message', direction: 'incoming', channel: 'email', text: 'A private draft', requestKey: 'request-1' })
  })

  test('archive requires confirmation; unarchive saves without version', async () => {
    const unconfirmed = await handleClientDetailNative(request('/x', { operation: 'archive' }), '1', 'c1')
    expect(unconfirmed.status).toBe(422)
    expect(await unconfirmed.text()).toContain('Archive this client?')

    const archived = await handleClientDetailNative(request('/x', { operation: 'archive', confirm: 'yes' }), '1', 'c1')
    expect(archived.status).toBe(303)
    expect(archived.headers.get('location')).toBe('/workspaces/1/clients/c1')
    expect(calls.at(-1).path).toContain('/archive')
    expect(JSON.parse(calls.at(-1).body)).toEqual({})

    const restored = await handleClientDetailNative(request('/x', { operation: 'unarchive' }), '1', 'c1')
    expect(restored.status).toBe(303)
    expect(calls.at(-1).path).toContain('/unarchive')
  })
})
