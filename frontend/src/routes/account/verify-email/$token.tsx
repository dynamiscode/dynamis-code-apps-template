import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useSuspenseQuery } from '@tanstack/react-query'
import { Link, createFileRoute } from '@tanstack/react-router'
import { completeEmailVerification, emailVerificationTokenOptions } from '../../../server/email-verification'
import { Button } from '../../../components/ui/button'
import { Alert } from '../../../components/ui/alert'
import { RoutePending } from '../../../lib/route-boundaries'
import { StatePage } from '../../../lib/state-page'
import { headingPageClass } from '../../../lib/table-classes'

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
        sectionClassName="rounded-lg border bg-card text-card-foreground shadow-xl"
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
  const [submitting, setSubmitting] = useState(false)
  const submittingRef = useRef(false)
  const formErrorRef = useRef<HTMLDivElement>(null)
  const successRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (formError) formErrorRef.current?.focus()
  }, [formError])

  useEffect(() => {
    if (verified) successRef.current?.focus()
  }, [verified])

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (submittingRef.current) return
    setFormError(null)
    submittingRef.current = true
    setSubmitting(true)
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
    } finally {
      submittingRef.current = false
      setSubmitting(false)
    }
  }

  if (unavailable) {
    return (
      <StatePage
        headingId="verify-heading"
        title="Verification link unavailable"
        text={unavailableMessage}
        sectionClassName="rounded-lg border bg-card text-card-foreground shadow-xl"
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
      <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
        <section aria-labelledby="verify-heading" className="rounded-lg border bg-card text-card-foreground shadow-xl">
          <div className="flex flex-col p-6 sm:p-8">
            <h1 id="verify-heading" className={headingPageClass}>
              Email verification
            </h1>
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
          </div>
        </section>
      </div>
    )
  }

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="verify-heading" className="rounded-lg border bg-card text-card-foreground shadow-xl">
        <div className="flex flex-col p-6 sm:p-8">
          <h1 id="verify-heading" className={headingPageClass}>
            Email verification
          </h1>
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
        </div>
      </section>
    </div>
  )
}
