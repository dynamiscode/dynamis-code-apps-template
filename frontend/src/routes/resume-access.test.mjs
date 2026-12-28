import { expect, mock, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

let data, submit
const actions = new Map()
const events = []
mock.module('@tanstack/react-router', () => ({
  useMatches: () => [], Outlet: () => null,
  createFileRoute: () => options => ({ ...options, useLoaderData: () => data, useParams: () => ({ token: 'fixture' }) }),
  Link: ({ search, children }) => createElement('a', { href: '/login?' + new URLSearchParams(search) }, children),
  redirect: options => options,
}))
mock.module('@tanstack/react-query', () => ({ useQueryClient: () => ({}), useSuspenseQuery: () => ({ data }) }))
mock.module('../server/shell', () => ({ loadShellContext: async () => ({}) }))
const ended = async () => ({ outcome: 'challenge_ended' })
mock.module('../server/mfa', () => ({
  loadMFAContext: ended, verifyMFATOTP: ended, verifyMFARecovery: ended, verifyMFAPasskey: ended,
  cancelMFAChallenge: async () => ({ outcome: 'canceled' }),
}))
mock.module('../lib/app-form', () => ({
  busyFormOptions: options => options,
  useAppForm: options => {
    if (options.busyKey === 'totp') submit = options.onSubmit
    return {}
  },
}))
mock.module('../lib/state-page', () => ({ CardShell: ({ children }) => children, StatePage: () => null }))
mock.module('../components/ui/button', () => ({ Button: ({ onClick, children }) => {
  actions.set(children, onClick)
  return null
} }))
mock.module('../components/verify-token-form', () => ({ VerifyTokenForm: ({ footer }) => footer }))
mock.module('../server/invitation-proof', () => ({ invitationProofOptions: () => ({}), completeInvitationProof: mock() }))
mock.module('../lib/route-boundaries', () => ({ RoutePending: () => null }))
const loadInvitationContinuation = mock(async () => ({ status: 'signed-out' }))
mock.module('../server/invitation-continuation', () => ({
  loadInvitationContinuation,
  beginInvitationContinuation: async () => { events.push('begin'); return { outcome: 'begun' } },
}))
mock.module('../server/invitation-landing', () => ({
  loadInvitationLanding: mock(),
  sendInvitationVerification: async () => { events.push('send'); return { outcome: 'sent' } },
}))
const { Route: landing } = await import('./invitations/$token')
const { Route: mfa } = await import('./mfa')
const { Route: proof } = await import('./invitations/$token/verify')

test('expired MFA preserves both review paths at entry and verification, with a separate cancel exit', async () => {
  globalThis.window = { location: {} }
  try {
    for (const returnTo of ['/invitations/continue', '/managed-invitations/continue']) {
      const href = '/login?return_to=' + encodeURIComponent(returnTo) + '&mfa=ended'
      await expect(mfa.loader({ deps: { returnTo } })).rejects.toEqual({ href })
      data = { context: { methods: [] }, returnTo }
      expect(renderToStaticMarkup(createElement(mfa.component))).toContain(encodeURIComponent(returnTo))
      await submit({ code: 'fixture' })
      expect(window.location.href).toBe(href)
      actions.get('Cancel')()
      await Promise.resolve()
      expect(window.location.href).toBe('/login')
    }
  } finally {
    delete globalThis.window
  }
})

test('only explicit sign-in starts a handoff from the original invitation', async () => {
  data = { valid: true, authenticated: false }
  globalThis.window = { location: { assign: href => events.push(href) } }
  try {
    renderToStaticMarkup(createElement(landing.component))
    await actions.get('Send email verification')()
    await actions.get('Sign in to review the invitation')()
    expect(events).toEqual(['send', 'begin', '/login?return_to=%2Finvitations%2Fcontinue'])
  } finally {
    delete globalThis.window
  }
})

test('expired MFA rejects loops and unsafe destinations', async () => {
  for (const returnTo of ['/mfa', '/login', '//example.com', 'https://example.com']) {
    await expect(mfa.loader({ deps: { returnTo } })).rejects.toEqual({ href: '/login?return_to=%2F&mfa=ended' })
  }
})

test('verification never resumes a browser continuation that could belong to another offer', async () => {
  data = await proof.loader({ params: { token: 'fixture' }, context: { queryClient: { query: async () => ({ valid: true }) } } })
  const html = renderToStaticMarkup(createElement(proof.component))
  expect(loadInvitationContinuation).not.toHaveBeenCalled()
  expect(html).toContain('original invitation email')
  expect(html).toContain('Sign in to review the invitation')
  expect(html).not.toContain('/login')
  expect(html).not.toContain('fixture')
})
