import { useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { VerifyTokenForm } from '../../../components/verify-token-form'
import { completeInvitationProof, invitationProofOptions } from '../../../server/invitation-proof'
import { RoutePending } from '../../../lib/route-boundaries'

const unavailableMessage =
  'This invitation link is unavailable. It may have expired, been revoked, or already been used. The inviter\'s authority or the offered roles may also have changed. Ask the inviter to review the access and send a new invitation.'
const failedMessage =
  'We could not create an account from this invitation. Sign in if you already have an account, check the password, or ask the inviter to send a new link.'


export const Route = createFileRoute('/invitations/$token/verify')({
  // Keep the private API adapter out of the client bundle.
  server: { handlers: { POST: async ({ request, params }) => (await import('../../../server/native-invitation-proof')).handleNativeInvitationProof(request, params.token, false) } },
  // QUERY-17: critical page data, awaited via queryClient.query; a failed
  // load propagates to the error boundary as before.
  loader: ({ params, context }) => context.queryClient.query(invitationProofOptions(params.token)),
  pendingComponent: RoutePending,
  head: () => ({ meta: [{ title: 'Workspace invitation' }] }),
  component: InvitationProofPage,
})

function InvitationProofPage() {
  const loaderData = Route.useLoaderData()
  const { token } = Route.useParams()
  // QUERY-10: useSuspenseQuery over same options loader prefetched via
  // queryClient.query (mandatory, awaited). Signed-out/invalid resolved
  // values unchanged; loader data kept only as pre-hydration fallback.
  const { data: queryData } = useSuspenseQuery(invitationProofOptions(token))
  const { valid, email } = queryData ?? loaderData
  return (
    <VerifyTokenForm
      token={token}
      valid={valid}
      email={email ?? ''}
      headingId="invitation-heading"
      title="Create account and accept"
      unavailableMessage={unavailableMessage}
      failedMessage={failedMessage}
      formAction={`/invitations/${encodeURIComponent(token)}/verify`}
      complete={async (completeToken, password) => {
        const result = await completeInvitationProof({ data: { token: completeToken, password } })
        return result.outcome === 'created'
          ? { outcome: 'created', href: '/', notificationFailed: result.notificationFailed }
          : result
      }}
      showLoginLinkInUnavailable
      notice={{
        title: 'You joined the workspace',
        text: 'Your access is active, but a membership notification could not be delivered. Tell the workspace owner.',
        linkLabel: 'Open workspace',
      }}
      footer={<><p className="mt-4">Already have an account?</p><p className="mt-2"><Link className="underline" to="/login">Sign in, then accept</Link></p></>}
    />
  )
}
