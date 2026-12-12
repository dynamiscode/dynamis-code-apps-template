import { useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { VerifyTokenForm } from '../../../components/verify-token-form'
import { completeManagedInvitationProof, managedInvitationProofOptions } from '../../../server/managed-invitation-proof'
import { RoutePending } from '../../../lib/route-boundaries'
import { loginReturnTo } from '../../../lib/auth-redirects'
import { headingPageClass } from '../../../lib/table-classes'

const unavailableMessage =
  'This invitation is unavailable. Ask the sender for a new invitation.'
const failedMessage =
  'The account could not be created. The link may have expired or the account may already exist.'


export const Route = createFileRoute('/managed-invitations/verify/$token')({
  // Keep the private API adapter out of the client bundle.
  server: { handlers: { POST: async ({ request, params }) => (await import('../../../server/native-invitation-proof')).handleNativeInvitationProof(request, params.token, true) } },
  // QUERY-17: critical page data, awaited via queryClient.query; a failed
  // load propagates to the error boundary as before.
  loader: ({ params, context }) => context.queryClient.query(managedInvitationProofOptions(params.token)),
  pendingComponent: RoutePending,
  head: () => ({ meta: [{ title: 'Workspace invitation' }] }),
  component: ManagedInvitationProofPage,
})

function ManagedInvitationProofPage() {
  const loaderData = Route.useLoaderData()
  const { token } = Route.useParams()
  // QUERY-10: useSuspenseQuery over same options loader prefetched via
  // queryClient.query (mandatory, awaited). Signed-out/invalid resolved
  // values unchanged; loader data kept only as pre-hydration fallback.
  const { data: queryData } = useSuspenseQuery(managedInvitationProofOptions(token))
  const { valid, email } = queryData ?? loaderData
  return (
    <VerifyTokenForm
      token={token}
      valid={valid}
      email={email ?? ''}
      headingId="managed-invitation-heading"
      title="Create account"
      unavailableMessage={unavailableMessage}
      failedMessage={failedMessage}
      formAction={`/managed-invitations/verify/${encodeURIComponent(token)}`}
      complete={async (completeToken, password) => {
        const result = await completeManagedInvitationProof({ data: { token: completeToken, password } })
        return result.outcome === 'created'
          ? { outcome: 'created', href: result.signedIn ? '/managed-invitations/continue' : loginReturnTo('/managed-invitations/continue') }
          : result
      }}
      unavailableHeadingClassName={`${headingPageClass} outline-none`}
      unavailableHeadingTabIndex={-1}
      unavailableFocusOnMount
    />
  )
}
