import { useEffect, useRef, useState } from 'react'
import { useSelector } from '@tanstack/react-form'
import { useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { Alert } from '../../../components/ui/alert'
import { buttonVariants } from '../../../components/ui/button'
import { useAppForm } from '../../../lib/app-form'
import { completeInvitationProof, invitationProofOptions } from '../../../server/invitation-proof'

const unavailableMessage =
  'This invitation link is unavailable. It may have expired, been revoked, or already been used. The inviter\'s authority or the offered roles may also have changed. Ask the inviter to review the access and send a new invitation.'

// QUERY-10/ROUTER-16 pattern (audit): outlet-local skeleton; root chrome
// stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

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
  if (!valid) {
    return <Unavailable />
  }
  return <ProofForm email={email ?? ''} />
}

function Unavailable() {
  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="invitation-heading" className="rounded-2xl bg-background shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h1 id="invitation-heading" className="text-2xl font-bold">
            Workspace invitation
          </h1>
          <p className="mt-2">{unavailableMessage}</p>
          <p className="mt-4">
            <Link className="underline" to="/login">
              Back to sign in
            </Link>
          </p>
          <p className="mt-4">
            <Link className="underline" to="/">
              Home
            </Link>
          </p>
        </div>
      </section>
    </div>
  )
}

function ProofForm({ email }: { email: string }) {
  const { token } = Route.useParams()
  const [formError, setFormError] = useState<string | null>(null)
  const [passwordError, setPasswordError] = useState<string | null>(null)
  const [unavailable, setUnavailable] = useState(false)
  const [notice, setNotice] = useState(false)
  const submittingRef = useRef(false)
  const formErrorRef = useRef<HTMLDivElement>(null)

  const form = useAppForm({
    defaultValues: { password: '' },
    onSubmit: async ({ value }) => {
      if (submittingRef.current) return
      submittingRef.current = true
      setFormError(null)
      setPasswordError(null)
      try {
        const result = await completeInvitationProof({ data: { token, password: value.password } })
        switch (result.outcome) {
          case 'created':
            if (result.notificationFailed) {
              setNotice(true)
              return
            }
            window.location.href = '/'
            return
          case 'token_invalid':
            setUnavailable(true)
            return
          case 'password_invalid':
            setPasswordError(result.detail)
            document.getElementById('password')?.focus()
            return
          default:
            setFormError(result.detail ?? 'We could not create an account from this invitation. Sign in if you already have an account, check the password, or ask the inviter to send a new link.')
        }
      } catch {
        setFormError('We could not create an account from this invitation. Sign in if you already have an account, check the password, or ask the inviter to send a new link.')
      } finally {
        submittingRef.current = false
      }
    },
  })
  const submitting = useSelector(form.store, (state) => state.isSubmitting)

  useEffect(() => {
    if (formError) formErrorRef.current?.focus()
  }, [formError])

  if (unavailable) {
    return <Unavailable />
  }

  if (notice) {
    return (
      <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
        <section aria-labelledby="invitation-heading" className="rounded-2xl bg-background shadow-xl">
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h1 id="invitation-heading" className="text-2xl font-bold">
              You joined the workspace
            </h1>
            <p className="mt-2">Your access is active, but a membership notification could not be delivered. Tell the workspace owner.</p>
            <p className="mt-4">
              <Link className={buttonVariants()} to="/">
                Open workspace
              </Link>
            </p>
          </div>
        </section>
      </div>
    )
  }

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="invitation-heading" className="rounded-2xl bg-background shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h1 id="invitation-heading" className="text-2xl font-bold">
            Create account and accept
          </h1>
          {email ? <p className="mt-2">Invitation email: {email}</p> : null}

          {formError ? (
            <Alert ref={formErrorRef} tabIndex={-1} role="alert" variant="destructive" className="mt-4 outline-none">
              <span>{formError}</span>
            </Alert>
          ) : null}

          <form className="mt-4" method="post" action={`/invitations/${encodeURIComponent(token)}/verify`} onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} aria-busy={submitting}>
            <form.AppField name="password" listeners={{ onChange: () => setPasswordError(null) }}>
              {(field) => (
                <field.TextField
                  type="password"
                  required
                  minLength={12}
                  maxLength={1024}
                  autoComplete="new-password"
                  label="Password"
                  labelClassName="mt-4 block pb-1 text-sm font-semibold"
                  help="The password must be 12 to 1024 UTF-8 bytes."
                  helpId="password-hint"
                  helpClassName="mt-1 block text-sm"
                  error={passwordError}
                  errorClassName="mt-1 block text-sm"
                  className="min-h-11 w-full"
                />
              )}
            </form.AppField>

            <form.SubmitButton className="mt-6 min-h-11 w-full" pendingChildren="Creating account…">
              Create account and accept
            </form.SubmitButton>
          </form>

          <p className="mt-4">Already have an account?</p>
          <p className="mt-2">
            <Link className="underline" to="/login">
              Sign in, then accept
            </Link>
          </p>
        </div>
      </section>
    </div>
  )
}
