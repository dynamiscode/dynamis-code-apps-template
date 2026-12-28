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
let status
mock.module('../server/invitation-continuation', () => ({
  loadInvitationContinuation: async () => ({ status }),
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

test('the original invitation starts a handoff before sending email or going to login', async () => {
  data = { valid: true, authenticated: false }
  globalThis.window = { location: { assign: href => events.push(href) } }
  try {
    renderToStaticMarkup(createElement(landing.component))
    await actions.get('Send email verification')()
    await actions.get('Sign in to review the invitation')()
    expect(events).toEqual(['begin', 'send', 'begin', '/login?return_to=%2Finvitations%2Fcontinue'])
  } finally {
    delete globalThis.window
  }
})

test('expired MFA rejects loops and unsafe destinations', async () => {
  for (const returnTo of ['/mfa', '/login', '//example.com', 'https://example.com']) {
    await expect(mfa.loader({ deps: { returnTo } })).rejects.toEqual({ href: '/login?return_to=%2F&mfa=ended' })
  }
})

test('verification offers token-free review or explains how to recover in a fresh browser', async () => {
  for (const canResume of [true, false]) {
    status = canResume ? 'signed-out' : 'unavailable'
    data = await proof.loader({ params: { token: 'fixture' }, context: { queryClient: { query: async () => ({ valid: true }) } } })
    const html = renderToStaticMarkup(createElement(proof.component))
    expect(html.includes('return_to=%2Finvitations%2Fcontinue')).toBe(canResume)
    expect(html.includes('original invitation')).toBe(!canResume)
    expect(html).not.toContain('fixture')
  }
})
