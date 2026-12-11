import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Outlet, createFileRoute, useMatches } from '@tanstack/react-router'
import { Alert } from '../components/ui/alert'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { handlePasswordResetForm, requestPasswordReset } from '../server/password-reset'

const INVALID_EMAIL = 'Enter a valid email address.'
const GENERIC_ERROR = 'Unable to send the reset email. Please try again.'

export const Route = createFileRoute('/password-reset')({
  validateSearch: (search: Record<string, unknown>) => ({ state: typeof search.state === 'string' ? search.state : '' }),
  server: { handlers: { POST: ({ request }) => handlePasswordResetForm(request) } },
  head: () => ({ meta: [{ title: 'Reset password' }] }),
  component: PasswordResetRoute,
})

function PasswordResetRoute() {
  const matches = useMatches()
  return matches.some((match) => match.routeId === '/password-reset/$token') ? <Outlet /> : <PasswordResetRequest />
}

function PasswordResetRequest() {
  const { state } = Route.useSearch()
  const [email, setEmail] = useState('')
  const [fieldError, setFieldError] = useState<string | null>(state === 'invalid' ? INVALID_EMAIL : null)
  const [error, setError] = useState<string | null>(state === 'error' ? GENERIC_ERROR : null)
  const [submitted, setSubmitted] = useState(state === 'sent')
  const [submitting, setSubmitting] = useState(false)
  const emailRef = useRef<HTMLInputElement>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  const sentRef = useRef<HTMLDivElement>(null)
  const submittingRef = useRef(false)

  useEffect(() => {
    if (submitted) sentRef.current?.focus()
  }, [submitted])

  useEffect(() => {
    if (error) errorRef.current?.focus()
  }, [error])

  const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (submittingRef.current) return
    const input = emailRef.current
    if (input) {
      if (input.validity.valueMissing) {
        setFieldError('Enter your email address.')
        input.focus()
        return
      }
      if (input.validity.typeMismatch || input.validity.tooLong) {
        setFieldError(INVALID_EMAIL)
        input.focus()
        return
      }
    }
    submittingRef.current = true
    setSubmitting(true)
    setFieldError(null)
    setError(null)
    try {
      const result = await requestPasswordReset({ data: { email } })
      if (result.outcome === 'accepted') {
        setSubmitted(true)
        return
      }
      if (result.code === 'invalid-email') {
        setFieldError(result.detail || INVALID_EMAIL)
        emailRef.current?.focus()
        return
      }
      setError(GENERIC_ERROR)
    } catch {
      setError(GENERIC_ERROR)
    } finally {
      submittingRef.current = false
      setSubmitting(false)
    }
  }

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="password-reset-heading" className="rounded-lg border border-input bg-background shadow-xl">
        <div className="p-6 sm:p-8">
          <h1 id="password-reset-heading" className="text-2xl font-bold">
            Reset password
          </h1>
          {submitted ? (
            <div ref={sentRef} tabIndex={-1} className="mt-4 outline-none">
              <p className="mt-1">If an account exists, a password reset link was sent.</p>
              <p className="mt-4">
                <a className="underline underline-offset-4" href="/login">
                  Return to sign in
                </a>
              </p>
            </div>
          ) : (
            <>
              <p className="mt-1">
                Enter your email. If an account exists, we will send a password reset link.
              </p>
              {error ? (
                <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="mt-4 outline-none">
                  <span>{error}</span>
                </Alert>
              ) : null}
              <form className="mt-4" action="/password-reset" method="post" onSubmit={onSubmit} aria-busy={submitting}>
                <label className="mt-4 flex w-full flex-col" htmlFor="email">
                  <span className="pb-1 font-semibold">Email</span>
                  <Input
                    ref={emailRef}
                    id="email"
                    name="email"
                    type="email"
                    autoComplete="username"
                    required
                    maxLength={320}
                    autoFocus
                    value={email}
                    onChange={(event) => {
                      setEmail(event.target.value)
                      setFieldError(null)
                    }}
                    aria-invalid={fieldError ? true : undefined}
                    aria-describedby={fieldError ? 'email-error' : undefined}
                    className="min-h-11 w-full"
                  />
                </label>
                {fieldError ? (
                  <p id="email-error" className="mt-1 text-sm">
                    {fieldError}
                  </p>
                ) : null}
                <Button type="submit" disabled={submitting} className="mt-6 min-h-11 w-full">
                  {submitting ? 'Sending…' : 'Send reset link'}
                </Button>
              </form>
            </>
          )}
        </div>
      </section>
    </div>
  )
}
