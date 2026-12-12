import { describe, expect, test } from 'bun:test'
import { checkOrigin, loginRedirect, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'

describe('parseWorkspaceParam', () => {
  test('accepts positive integers', () => {
    expect(parseWorkspaceParam('1')).toBe(1)
    expect(parseWorkspaceParam('42')).toBe(42)
    expect(parseWorkspaceParam(' 2 ')).toBe(2)
  })

  test('rejects zero, negatives, fractions, and non-numbers', () => {
    expect(parseWorkspaceParam('0')).toBeNull()
    expect(parseWorkspaceParam('-1')).toBeNull()
    expect(parseWorkspaceParam('1.5')).toBeNull()
    expect(parseWorkspaceParam('abc')).toBeNull()
    expect(parseWorkspaceParam('')).toBeNull()
  })

  test('safe option additionally rejects integers beyond the safe range', () => {
    expect(parseWorkspaceParam('9007199254740993')).toBe(9007199254740992)
    expect(parseWorkspaceParam('9007199254740993', { safe: true })).toBeNull()
    expect(parseWorkspaceParam('9007199254740991', { safe: true })).toBe(9007199254740991)
  })
})

describe('checkOrigin', () => {
  const request = (origin) => new Request('https://example.test/form', { headers: origin === null ? {} : { origin } })

  test('matches only the exact expected origin', () => {
    expect(checkOrigin(request('https://example.test'), 'https://example.test')).toBe(true)
    expect(checkOrigin(request('https://other.test'), 'https://example.test')).toBe(false)
    expect(checkOrigin(request(null), 'https://example.test')).toBe(false)
  })

  test('fails when no origin is configured', () => {
    expect(checkOrigin(request('https://example.test'), null)).toBe(false)
  })
})

describe('requireSessionRedirect', () => {
  test('returns null when a session is present', () => {
    expect(requireSessionRedirect({ session: 'abc', returnTo: '/workspaces/1/settings' })).toBeNull()
  })

  test('redirects to login with an encoded return_to when signed out', async () => {
    const response = requireSessionRedirect({ session: undefined, returnTo: '/workspaces/1/settings?x=1', headers: { 'Cache-Control': 'private, no-store' } })
    expect(response.status).toBe(303)
    expect(response.headers.get('location')).toBe(`/login?return_to=${encodeURIComponent('/workspaces/1/settings?x=1')}`)
    expect(response.headers.get('cache-control')).toBe('private, no-store')
    expect(await response.text()).toBe('')
  })

  test('loginRedirect builds the same 303 response', () => {
    const response = loginRedirect('/workspaces/1/settings')
    expect(response.status).toBe(303)
    expect(response.headers.get('location')).toBe(`/login?return_to=${encodeURIComponent('/workspaces/1/settings')}`)
  })
})

describe('retryPage', () => {
  test('renders the wrapped-back-link shell with the default viewport', async () => {
    const response = retryPage({
      lang: 'en', title: 'Currencies', message: 'Unable to save.', content: '<form method="post"></form>',
      backLink: { href: '/workspaces/1/settings/currencies', label: 'Back to settings' },
      status: 403, headers: { 'Cache-Control': 'private, no-store', 'Content-Type': 'text/html; charset=utf-8' },
    })
    expect(response.status).toBe(403)
    expect(await response.text()).toBe('<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Currencies</title></head><body><main><h1>Currencies</h1><p role="alert">Unable to save.</p><form method="post"></form><p><a href="/workspaces/1/settings/currencies">Back to settings</a></p></main></body></html>')
  })

  test('renders a bare back link before the heading and no alert without a message', async () => {
    const response = retryPage({
      lang: 'es', title: 'Aprovisionamiento SCIM', content: '<div role="alert">failed</div>',
      backLink: { href: '/workspaces/1/settings/provisioning', label: 'Volver' }, backLinkPosition: 'before-title',
      status: 200, headers: { 'Content-Type': 'text/html; charset=utf-8' },
    })
    expect(await response.text()).toBe('<!doctype html><html lang="es"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Aprovisionamiento SCIM</title></head><body><main><a href="/workspaces/1/settings/provisioning">Volver</a><h1>Aprovisionamiento SCIM</h1><div role="alert">failed</div></main></body></html>')
  })

  test('omits the viewport meta and unwraps the back link when asked', async () => {
    const response = retryPage({
      lang: 'en', title: 'Edit entry', message: 'Changed.', content: '<form method="post"></form>',
      backLink: { href: '/workspaces/1/transactions?details=entry-1', label: 'View current entry' }, backLinkWrapped: false,
      viewport: null, status: 409, headers: { 'Content-Type': 'text/html; charset=utf-8' },
    })
    expect(await response.text()).toBe('<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Edit entry</title></head><body><main><h1>Edit entry</h1><p role="alert">Changed.</p><form method="post"></form><a href="/workspaces/1/transactions?details=entry-1">View current entry</a></main></body></html>')
  })
})
