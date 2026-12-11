import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useSelector } from '@tanstack/react-form'
import { Link, Outlet, createFileRoute, useMatches } from '@tanstack/react-router'
import { z } from 'zod'
import { Alert } from '../components/ui/alert'
import { useAppForm } from '../lib/app-form'
import { handlePasswordResetForm, requestPasswordReset } from '../server/password-reset'
import { headingPageClass } from '../lib/table-classes'

const INVALID_EMAIL = 'Enter a valid email address.'
const GENERIC_ERROR = 'Unable to send the reset email. Please try again.'
// HTML5 type=email validity, plus the maxLength=320 constraint (tooLong).
const EMAIL_RE = /^[a-zA-Z0-9.!#$%&'*+\/=?^_`{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$/

function validateEmail(value: string): string | undefined {
  if (!value) return 'Enter your email address.'
  if (value.length > 320 || !EMAIL_RE.test(value)) return INVALID_EMAIL
  return undefined
}

// catch+prefault: missing/invalid -> '' (key always present, as manual validator)
const passwordResetSearchSchema = z.object({
  state: z.string().catch('').prefault(''),
})

export const Route = createFileRoute('/password-reset')({
  validateSearch: passwordResetSearchSchema,
  server: { handlers: { POST: ({ request }) => handlePasswordResetForm(request) } },
  head: () => ({ meta: [{ title: 'Reset password' }] }),
  component: PasswordResetRoute,
})

function PasswordResetRoute() {
  const matches = useMatches()
  return matches.some((match) => match.routeId === '/password-reset/$token') ? <Outlet /> : <PasswordResetRequest />
}

type FieldErrors = { email?: string }

function PasswordResetRequest() {
  const { state } = Route.useSearch()
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>(state === 'invalid' ? { email: INVALID_EMAIL } : {})
  const [error, setError] = useState<string | null>(state === 'error' ? GENERIC_ERROR : null)
  const [submitted, setSubmitted] = useState(state === 'sent')
  const errorRef = useRef<HTMLDivElement>(null)
  const sentRef = useRef<HTMLDivElement>(null)
  const submittingRef = useRef(false)

  const form = useAppForm({
    defaultValues: { email: '' },
    onSubmit: async ({ value }) => {
      if (submittingRef.current) return
      submittingRef.current = true
      setFieldErrors({})
      setError(null)
      try {
        const result = await requestPasswordReset({ data: { email: value.email } })
        if (result.outcome === 'accepted') {
          setSubmitted(true)
          return
        }
        if (result.code === 'invalid-email') {
          setFieldErrors({ email: result.detail || INVALID_EMAIL })
          document.getElementById('email')?.focus()
          return
        }
        setError(GENERIC_ERROR)
      } catch {
        setError(GENERIC_ERROR)
      } finally {
        submittingRef.current = false
      }
    },
  })
  const submitting = useSelector(form.store, (state) => state.isSubmitting)

  useEffect(() => {
    if (submitted) sentRef.current?.focus()
  }, [submitted])

  useEffect(() => {
    if (error) errorRef.current?.focus()
  }, [error])

  const onSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    void form.handleSubmit().then(() => {
      if (!form.state.isValid) {
        requestAnimationFrame(() => document.querySelector<HTMLInputElement>('[aria-invalid="true"]')?.focus())
      }
    })
  }

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="password-reset-heading" className="rounded-lg border border-input bg-background shadow-xl">
        <div className="p-6 sm:p-8">
          <h1 id="password-reset-heading" className={headingPageClass}>
            Reset password
          </h1>
          {submitted ? (
            <div ref={sentRef} tabIndex={-1} className="mt-4 outline-none">
              <p className="mt-1">If an account exists, a password reset link was sent.</p>
              <p className="mt-4">
                <Link className="underline underline-offset-4" to="/login">
                  Return to sign in
                </Link>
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
                <form.AppForm>
                  <form.AppField
                    name="email"
                    validators={{
                      onBlur: ({ value }) => validateEmail(value),
                      onSubmit: ({ value }) => validateEmail(value),
                    }}
                    listeners={{ onChange: () => setFieldErrors({}) }}
                  >
                    {(field) => (
                      <field.TextField
                        type="email"
                        autoComplete="username"
                        required
                        maxLength={320}
                        autoFocus
                        label="Email"
                        labelClassName="mt-4 block pb-1 font-semibold"
                        error={fieldErrors.email ?? null}
                        errorClassName="mt-1 text-sm"
                        className="min-h-11 w-full"
                      />
                    )}
                  </form.AppField>
                  <form.SubmitButton className="mt-6 min-h-11 w-full" pendingChildren="Sending…">
                    Send reset link
                  </form.SubmitButton>
                </form.AppForm>
              </form>
            </>
          )}
        </div>
      </section>
    </div>
  )
}
