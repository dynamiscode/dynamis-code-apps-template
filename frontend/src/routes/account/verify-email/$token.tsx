import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { completeEmailVerification, loadEmailVerificationToken } from '../../../server/email-verification'
import { Button } from '../../../components/ui/button'
import { Alert } from '../../../components/ui/alert'

const unavailableMessage = 'The email verification link is invalid or expired. It may already have been used.'

export const Route = createFileRoute('/account/verify-email/$token')({
  loader: ({ params }) => loadEmailVerificationToken({ data: { token: params.token } }),
  head: () => ({ meta: [{ title: 'Email verification' }] }),
  component: EmailVerificationPage,
})

function EmailVerificationPage() {
  const { valid } = Route.useLoaderData()
  if (!valid) {
    return <Unavailable />
  }
  return <ConfirmForm />
}

function Unavailable() {
  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="verify-heading" className="rounded-lg border bg-card text-card-foreground shadow-xl">
        <div className="flex flex-col p-6 sm:p-8">
          <h1 id="verify-heading" className="text-2xl font-bold">
            Verification link unavailable
          </h1>
          <p className="mt-2">{unavailableMessage}</p>
          <p className="mt-4">
            <a className="underline underline-offset-2" href="/account">
              Return to account
            </a>
          </p>
          <p className="mt-4">
            <a className="underline underline-offset-2" href="/login">
              Back to sign in
            </a>
          </p>
        </div>
      </section>
    </div>
  )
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
    return <Unavailable />
  }

  if (verified) {
    return (
      <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
        <section aria-labelledby="verify-heading" className="rounded-lg border bg-card text-card-foreground shadow-xl">
          <div className="flex flex-col p-6 sm:p-8">
            <h1 id="verify-heading" className="text-2xl font-bold">
              Email verification
            </h1>
            <Alert ref={successRef} tabIndex={-1} role="status" variant="success" className="mt-4 outline-none">
              <span>Email verified.</span>
            </Alert>
            <p className="mt-4">
              <a className="underline underline-offset-2" href="/account">
                Return to account
              </a>
            </p>
            <p className="mt-4">
              <a className="underline underline-offset-2" href="/login">
                Back to sign in
              </a>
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
          <h1 id="verify-heading" className="text-2xl font-bold">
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
