import { createFileRoute } from '@tanstack/react-router'
import { CardShell } from '../../lib/state-page'
import { completeClientEmailVerification } from '../../server/client-email-verification'

export const Route = createFileRoute('/verify-client-email/$workspaceId')({
  head: () => ({ meta: [{ title: 'Verify your email address' }] }),
  server: { handlers: { POST: ({ request, params }) => completeClientEmailVerification(request, params.workspaceId) } },
  component: VerifyClientEmailPage,
})

function VerifyClientEmailPage() {
  const { workspaceId } = Route.useParams()
  return (
    <CardShell headingId="verify-client-email-heading" title="Verify your email address">
      <p>Enter the verification code sent to your email. Codes expire after 24 hours.</p>
      <form method="post" action={`/verify-client-email/${encodeURIComponent(workspaceId)}`} className="mt-4 space-y-4">
        <div>
          <label htmlFor="code" className="block font-medium">Verification code</label>
          <input id="code" name="code" type="text" autoComplete="off" required maxLength={43} className="mt-1 w-full rounded-md border px-3 py-2" />
        </div>
        <button type="submit" className="rounded-md bg-primary px-4 py-2 text-primary-foreground">Verify email</button>
      </form>
    </CardShell>
  )
}
