import { beforeEach, describe, expect, mock, test } from 'bun:test'

const cookies = { '__Host-session': 'session', '__Host-csrf': 'token' }
const calls = []
let mutationStatus = 200
let mutationProblem = { code: 'catalog-invalid' }
let canUpdate = true

mock.module('@tanstack/react-start/server', () => ({ getCookies: () => cookies }))
mock.module('./private-ui', () => { const mocked = {
  publicOrigin: 'https://example.test',
  secureCookies: true,
  sessionCookieName: '__Host-session',
  csrfCookieName: '__Host-csrf',
  setupCsrfCookieName: '__Host-setup-csrf',
  mfaChallengeCookieName: '__Host-mfa-challenge',
  mfaCsrfCookieName: '__Host-mfa-csrf',
  invitationHandoffCookieName: '__Host-invitation-handoff',
  invitationHandoffBindingCookieName: '__Host-invitation-handoff-binding',
  managedInvitationHandoffCookieName: '__Host-managed_invitation_handoff',
  managedInvitationBindingCookieName: '__Host-managed_invitation_binding',
  oidcFlowCookieName: 'oidc_flow',
  oidcBrowserCookieName: 'oidc_browser',
  oidcStateCookieName: 'oidc_state',
  oidcVerifierCookieName: 'oidc_verifier',
  oidcNonceCookieName: 'oidc_nonce',
  oidcReturnCookieName: 'oidc_return',
  ownershipReauthCookieName: 'ownership_reauth',
  oidcFlowCookieNames: ['oidc_flow', 'oidc_browser', 'oidc_state', 'oidc_verifier', 'oidc_nonce', 'oidc_return'],
  readProblem: async (response) => response.json(),
  privateUIFetch: async (request) => {
    calls.push(request)
    if (request.method === 'POST') {
      return Response.json(mutationStatus < 400 ? { ok: true } : mutationProblem, { status: mutationStatus })
    }
    return Response.json({
      catalogEnabled: true,
      canUpdate,
      canArchive: true,
      canDelete: true,
      canPriceDelete: true,
      currencies: [{ code: 'USD', decimals: 2 }],
      entries: [{ id: 'entry-1', name: 'Current name', durationMinutes: 45, revision: 4, archived: false, prices: [{ id: 'price-1', revision: 2 }] }],
    })
  },
  }
  mocked.fetchAuthed = (context, input) => mocked.privateUIFetch({ path: input.path, method: input.method, session: context?.session, origin: context?.origin, requestId: context?.requestId, csrf: input.csrf, signal: input.signal, body: input.body === undefined || typeof input.body === 'string' ? input.body : JSON.stringify(input.body) })
  return mocked })

const { handleCatalogMutation } = await import('./catalog-native')
const request = (fields) => new Request('https://example.test/workspaces/1/catalog', {
  method: 'POST',
  headers: { origin: 'https://example.test', 'content-type': 'application/x-www-form-urlencoded' },
  body: new URLSearchParams({ csrf: 'token', entry: 'entry-1', ...fields }),
})
const mutations = () => calls.filter((call) => call.method === 'POST')

beforeEach(() => {
  calls.length = 0
  mutationStatus = 200
  mutationProblem = { code: 'catalog-invalid' }
  canUpdate = true
  cookies['__Host-session'] = 'session'
  cookies['__Host-csrf'] = 'token'
})

describe('catalog native mutations', () => {
  test('rejected edits retain the draft and offer retry against the current revision', async () => {
    mutationStatus = 422
    const response = await handleCatalogMutation(request({ action: 'edit-entry', name: 'Draft & name', duration_minutes: '30', revision: '3' }), '1')
    expect(response.status).toBe(422)
    const html = await response.text()
    expect(html).toContain('value="Draft &amp; name"')
    expect(html).toContain('name="duration_minutes" value="30"')
    expect(html).toContain('Current name')
    expect(html).toContain('name="revision" value="4"')
    expect(JSON.parse(mutations()[0].body)).toEqual({ name: 'Draft & name', durationMinutes: 30, revision: 3 })
  })

  test('invalid duration preserves the draft without sending a mutation', async () => {
    const response = await handleCatalogMutation(request({ action: 'edit-entry', name: 'Draft', duration_minutes: '-1', revision: '3' }), '1')
    expect(response.status).toBe(422)
    const html = await response.text()
    expect(html).toContain('value="Draft"')
    expect(html).toContain('name="duration_minutes" value="-1"')
    expect(mutations()).toHaveLength(0)
  })

  test('forbidden edit keeps the draft but does not offer an unauthorized retry', async () => {
    mutationStatus = 403
    mutationProblem = { code: 'forbidden' }
    canUpdate = false
    const response = await handleCatalogMutation(request({ action: 'edit-entry', name: 'Private draft', duration_minutes: '30', revision: '3' }), '1')
    expect(response.status).toBe(403)
    const html = await response.text()
    expect(html).toContain('Private draft')
    expect(html).toContain('You do not have permission')
    expect(html).toContain('<fieldset disabled>')
    expect(html).not.toContain('<button type="submit"')
  })

  test('entry and price deletion require explicit confirmation', async () => {
    for (const fields of [{ action: 'delete-entry' }, { action: 'delete-price', price: 'price-1' }]) {
      const response = await handleCatalogMutation(request(fields), '1')
      expect(response.status).toBe(422)
      const html = await response.text()
      expect(html).toContain('permanently?')
      expect(html).toContain('name="confirm" value="true"')
    }
    expect(mutations()).toHaveLength(0)

    const response = await handleCatalogMutation(request({ action: 'delete-entry', confirm: 'true' }), '1')
    expect(response.status).toBe(303)
    expect(response.headers.get('location')).toBe('/workspaces/1/catalog')
    expect(mutations()[0].path).toBe('/_internal/ui/v1/workspaces/1/catalog/entry-1/delete')
    expect(JSON.parse(mutations()[0].body)).toEqual({ confirm: true })
  })

  test('restore uses the separate restore operation', async () => {
    const response = await handleCatalogMutation(request({ action: 'restore' }), '1')
    expect(response.status).toBe(303)
    expect(mutations()[0].path).toBe('/_internal/ui/v1/workspaces/1/catalog/entry-1/unarchive')
    expect(JSON.parse(mutations()[0].body)).toEqual({})
  })

  test('successful archive and edit send their values and return to the entry', async () => {
    const archive = await handleCatalogMutation(request({ action: 'archive' }), '1')
    expect(archive.status).toBe(303)
    expect(archive.headers.get('location')).toBe('/workspaces/1/catalog?entry=entry-1')
    expect(mutations()[0].path).toBe('/_internal/ui/v1/workspaces/1/catalog/entry-1/archive')
    expect(JSON.parse(mutations()[0].body)).toEqual({ archived: true })

    const edit = await handleCatalogMutation(request({ action: 'edit-entry', name: 'New name', duration_minutes: '60', revision: '4' }), '1')
    expect(edit.status).toBe(303)
    expect(edit.headers.get('location')).toBe('/workspaces/1/catalog?entry=entry-1')
    expect(mutations()[1].path).toBe('/_internal/ui/v1/workspaces/1/catalog/entry-1/edit')
    expect(JSON.parse(mutations()[1].body)).toEqual({ name: 'New name', durationMinutes: 60, revision: 4 })
  })
})
