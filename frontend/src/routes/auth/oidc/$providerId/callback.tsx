import { createFileRoute, redirect } from '@tanstack/react-router'
import { z } from 'zod'
import { completeOIDCCallback } from '../../../../server/oidc-callback'
import { safeReturnTo } from '../../../../lib/auth-redirects'
import { catchPrefault } from '../../../../lib/search-schemas'

const oidcCallbackSearchSchema = z.object({
  code: catchPrefault(z.string()),
  state: catchPrefault(z.string()),
  error: catchPrefault(z.string()),
})


// Protocol route, not a rendered page: the loader always redirects. Success
// lands signed-in at the state-bound return target (or /mfa for a challenge
// handoff); every failure — denial, state mismatch, exchange error — lands
// on /login with the one generic message, and never establishes a session.
export const Route = createFileRoute('/auth/oidc/$providerId/callback')({
  validateSearch: oidcCallbackSearchSchema,
  loaderDeps: ({ search }) => ({ code: search.code, state: search.state, error: search.error }),
  loader: async ({ params, deps }) => {
    let outcome
    try {
      outcome = await completeOIDCCallback({
        data: { providerId: params.providerId, code: deps.code, state: deps.state, error: deps.error },
      })
    } catch {
      throw redirect({ href: '/login?oidc=failed' })
    }
    if (outcome.outcome === 'signed_in') throw redirect({ href: safeReturnTo(outcome.returnTo) })
    if (outcome.outcome === 'mfa_required') {
      throw redirect({ href: `/mfa?return_to=${encodeURIComponent(safeReturnTo(outcome.returnTo))}` })
    }
    if (outcome.outcome === 'ownership_reauthenticated') {
      throw redirect({ href: safeReturnTo(outcome.returnTo) })
    }
    if (outcome.outcome === 'error' && outcome.returnTo) {
      const target = safeReturnTo(outcome.returnTo)
      if (target.includes('/settings/ownership')) {
        throw redirect({ href: `${target}${target.includes('?') ? '&' : '?'}reauth=failed` })
      }
    }
    throw redirect({ href: '/login?oidc=failed' })
  },
  component: OIDCBooleanCallback,
})

function OIDCBooleanCallback() {
  return null
}
