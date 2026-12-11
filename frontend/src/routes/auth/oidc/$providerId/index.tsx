import { createFileRoute, redirect } from '@tanstack/react-router'
import { z } from 'zod'
import { beginOIDCInitiation } from '../../../../server/oidc'

// catch+prefault: missing/invalid/non-string -> undefined (key always present, as manual validator)
const oidcIndexSearchSchema = z.object({
  return_to: z.string().optional().catch(undefined).prefault(undefined),
})

// Protocol route, not a page: the loader always throws a redirect. Go owns
// provider validation and the transaction; the server function sets the
// flow cookies. Unknown providers land back on /login with no detail, and
// Go has already sanitized return_to, so no open redirect is possible here.
// Index leaf (not $providerId.tsx) so the sibling callback route keeps its
// own loader instead of inheriting this redirect.
export const Route = createFileRoute('/auth/oidc/$providerId/')({
  validateSearch: oidcIndexSearchSchema,
  loaderDeps: ({ search }) => ({ returnTo: search.return_to }),
  loader: async ({ params, deps }) => {
    const initiation = await beginOIDCInitiation({
      data: { providerId: params.providerId, returnTo: deps.returnTo },
    })
    if (initiation.outcome === 'redirect') {
      throw redirect({ href: initiation.authorizeUrl })
    }
    throw redirect({ href: '/login' })
  },
  component: () => null,
})
