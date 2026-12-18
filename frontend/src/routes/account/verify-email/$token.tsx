import { useEffect, useRef, useState } from 'react'
import { useSuspenseQuery } from '@tanstack/react-query'
import { Link, createFileRoute } from '@tanstack/react-router'
import { completeEmailVerification, emailVerificationTokenOptions } from '../../../server/email-verification'
import { Button } from '../../../components/ui/button'
import { Alert } from '../../../components/ui/alert'
import { RoutePending } from '../../../lib/route-boundaries'
import { CardShell, StatePage } from '../../../lib/state-page'
import { busyFormOptions, useAppForm } from '../../../lib/app-form'

const unavailableMessage = 'The email verification link is invalid or expired. It may already have been used.'


export const Route = createFileRoute('/account/verify-email/$token')({
  // QUERY-17: critical page data, awaited via queryClient.query; a failed
  // load propagates to the error boundary as before.
  loader: ({ params, context }) => context.queryClient.query(emailVerificationTokenOptions(params.token)),
  pendingComponent: RoutePending,
  head: () => ({ meta: [{ title: 'Email verification' }] }),
  component: EmailVerificationPage,
})

function EmailVerificationPage() {
  const loaderData = Route.useLoaderData()
  const { token } = Route.useParams()
  // QUERY-10: useSuspenseQuery over same options loader prefetched via
  // queryClient.query (mandatory, awaited). Signed-out/invalid resolved
  // values unchanged; loader data kept only as pre-hydration fallback.
  const { data: queryData } = useSuspenseQuery(emailVerificationTokenOptions(token))
  const { valid } = queryData ?? loaderData
  if (!valid) {
    return (
      <StatePage
        headingId="verify-heading"
        title="Verification link unavailable"
        text={unavailableMessage}
        sectionClassName="rounded-lg border bg-card text-card-foreground shadow-card"
        innerClassName="flex flex-col p-6 sm:p-8"
      >
        <p className="mt-4">
          <Link className="underline underline-offset-2" to="/account">
            Return to account
          </Link>
        </p>
        <p className="mt-4">
          <Link className="underline underline-offset-2" to="/login">
            Back to sign in
          </Link>
        </p>
      </StatePage>
    )
  }
  return <ConfirmForm />
}


function ConfirmForm() {
  const { token } = Route.useParams()
  const [formError, setFormError] = useState<string | null>(null)
  const [unavailable, setUnavailable] = useState(false)
  const [verified, setVerified] = useState(false)
  const [submitBusy, setSubmitBusy] = useState<string | null>(null)
  const formErrorRef = useRef<HTMLDivElement>(null)
  const successRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (formError) formErrorRef.current?.focus()
  }, [formError])

  useEffect(() => {
    if (verified) successRef.current?.focus()
  }, [verified])

  const form = useAppForm(busyFormOptions({
    busyKey: 'submit', setBusy: setSubmitBusy,
    defaultValues: {},
    onSubmit: async () => {
      setFormError(null)
      try {
        const result = await completeEmailVerification({ data: { token } })
        switch (result.outcome) {
          case 'verified':
            setVerified(true)
            return
          case 'token_invalid':
            setUnavailable(true)
            return
          default:
            setFormError(result.detail ?? 'Unable to verify the email. Please try again.')
        }
      } catch {
        setFormError('Unable to verify the email. Please try again.')
      }
    },
  }))
  const submitting = submitBusy !== null

  function onSubmit(event: { preventDefault: () => void }) {
    event.preventDefault()
    void form.handleSubmit()
  }

  if (unavailable) {
    return (
      <StatePage
        headingId="verify-heading"
        title="Verification link unavailable"
        text={unavailableMessage}
        sectionClassName="rounded-lg border bg-card text-card-foreground shadow-card"
        innerClassName="flex flex-col p-6 sm:p-8"
      >
        <p className="mt-4">
          <Link className="underline underline-offset-2" to="/account">
            Return to account
          </Link>
        </p>
        <p className="mt-4">
          <Link className="underline underline-offset-2" to="/login">
            Back to sign in
          </Link>
        </p>
      </StatePage>
    )
  }

  if (verified) {
    return (
      <CardShell headingId="verify-heading" title="Email verification" sectionClassName="rounded-lg border bg-card text-card-foreground shadow-card" innerClassName="flex flex-col p-6 sm:p-8">
            <Alert ref={successRef} tabIndex={-1} role="status" variant="success" className="mt-4 outline-none">
              <span>Email verified.</span>
            </Alert>
            <p className="mt-4">
              <Link className="underline underline-offset-2" to="/account">
                Return to account
              </Link>
            </p>
            <p className="mt-4">
              <Link className="underline underline-offset-2" to="/login">
                Back to sign in
              </Link>
            </p>
      </CardShell>
    )
  }

  return (
    <CardShell headingId="verify-heading" title="Email verification" sectionClassName="rounded-lg border bg-card text-card-foreground shadow-card" innerClassName="flex flex-col p-6 sm:p-8">
          <p className="mt-1">Confirm this email address to finish verifying your account.</p>

          {formError ? (
            <Alert ref={formErrorRef} tabIndex={-1} role="alert" variant="destructive" className="mt-4 outline-none">
              <span>{formError}</span>
            </Alert>
          ) : null}

          <form className="mt-4" method="post" onSubmit={onSubmit} aria-busy={submitting}>
            <Button type="submit" className="w-full sm:w-auto" disabled={submitting}>
              {submitting ? 'Verifying…' : 'Verify email'}
            </Button>
          </form>
    </CardShell>
  )
}
