import { cardClass } from '../../components/ui/card'
import { alertVariants } from '../../components/ui/alert'
import { PasswordInput } from '../../components/ui/password-input'
import { buttonVariants } from '../../components/ui/button'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { completePasswordReset, handlePasswordResetTokenForm, loadPasswordResetToken } from '../../server/password-reset-token'

type FieldErrors = {
  password?: string
  passwordConfirmation?: string
}

const passwordMismatchMessage = 'The passwords do not match.'
const unavailableMessage = 'This password reset link is invalid or has expired.'

export const Route = createFileRoute('/password-reset/$token')({
  validateSearch: (search: Record<string, unknown>) => ({ state: typeof search.state === 'string' ? search.state : '' }),
  server: { handlers: { POST: ({ request, params }) => handlePasswordResetTokenForm(request, params.token) } },
  loader: ({ params }) => loadPasswordResetToken({ data: { token: params.token } }),
  head: () => ({ meta: [{ title: 'Choose a new password' }] }),
  component: PasswordResetTokenPage,
})

function PasswordResetTokenPage() {
  const { valid } = Route.useLoaderData()
  const { state } = Route.useSearch()
  if (!valid || state === 'unavailable') {
    return (
      <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
        <section aria-labelledby="reset-heading" className={cardClass}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h1 id="reset-heading" className="text-2xl font-bold">
              Reset link unavailable
            </h1>
            <p className="mt-2">
              This password reset link is invalid or has expired. It may already have been used.
            </p>
            <p className="mt-4">
              <a className="underline underline-offset-4" href="/password-reset">
                Request a new password reset link
              </a>
            </p>
            <p className="mt-4">
              <a className="underline underline-offset-4" href="/login">
                Back to sign in
              </a>
            </p>
          </div>
        </section>
      </div>
    )
  }
  return <ResetForm />
}

function ResetForm() {
  const { token } = Route.useParams()
  const { state } = Route.useSearch()
  const [formError, setFormError] = useState<string | null>(state === 'error' ? 'Unable to reset the password. Please try again.' : null)
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>(
    state === 'mismatch'
      ? { password: passwordMismatchMessage, passwordConfirmation: passwordMismatchMessage }
      : state === 'invalid' ? { password: 'The password must be 12 to 1024 characters.' } : {},
  )
  const [unavailable, setUnavailable] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const submittingRef = useRef(false)
  const formErrorRef = useRef<HTMLDivElement>(null)
  const fieldRefs = useRef<Record<keyof FieldErrors, HTMLInputElement | null>>({
    password: null,
    passwordConfirmation: null,
  })

  useEffect(() => {
    if (formError) formErrorRef.current?.focus()
  }, [formError])

  const focusField = (name: keyof FieldErrors) => fieldRefs.current[name]?.focus()

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (submittingRef.current) return
    const form = new FormData(event.currentTarget)
    const password = String(form.get('password') ?? '')
    const passwordConfirmation = String(form.get('passwordConfirmation') ?? '')
    setFormError(null)
    setFieldErrors({})
    if (password !== passwordConfirmation) {
      setFieldErrors({ password: passwordMismatchMessage, passwordConfirmation: passwordMismatchMessage })
      focusField('password')
      return
    }
    submittingRef.current = true
    setSubmitting(true)
    try {
      const result = await completePasswordReset({ data: { token, password, passwordConfirmation } })
      switch (result.outcome) {
        case 'reset':
          window.location.href = '/login'
          return
        case 'token_invalid':
          setUnavailable(true)
          return
        case 'password_mismatch':
          setFieldErrors({ password: passwordMismatchMessage, passwordConfirmation: passwordMismatchMessage })
          focusField('password')
          return
        case 'password_invalid':
          setFieldErrors({ password: result.detail })
          focusField('password')
          return
        default:
          setFormError(result.detail ?? 'Unable to reset the password. Please try again.')
      }
    } catch {
      setFormError('Unable to reset the password. Please try again.')
    } finally {
      submittingRef.current = false
      setSubmitting(false)
    }
  }

  if (unavailable) {
    return (
      <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
        <section aria-labelledby="reset-heading" className={cardClass}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h1 id="reset-heading" className="text-2xl font-bold">
              Reset link unavailable
            </h1>
            <p className="mt-2">{unavailableMessage}</p>
            <p className="mt-4">
              <a className="underline underline-offset-4" href="/password-reset">
                Request a new password reset link
              </a>
            </p>
            <p className="mt-4">
              <a className="underline underline-offset-4" href="/login">
                Back to sign in
              </a>
            </p>
          </div>
        </section>
      </div>
    )
  }

  const fieldError = (name: keyof FieldErrors, hintId?: string) => {
    const message = fieldErrors[name]
    const describedBy = [hintId, message ? `${name}-error` : undefined].filter(Boolean).join(' ')
    return { message, describedBy: describedBy || undefined }
  }
  const passwordError = fieldError('password', 'password-hint')
  const confirmationError = fieldError('passwordConfirmation')

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="reset-heading" className={cardClass}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h1 id="reset-heading" className="text-2xl font-bold">
            Choose a new password
          </h1>
          <p className="mt-1">Enter a new password for your account.</p>

          {formError ? (
            <div ref={formErrorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'mt-4 outline-none' })}>
              <span>{formError}</span>
            </div>
          ) : null}

          <form className="mt-4" method="post" onSubmit={onSubmit} aria-busy={submitting}>
            <label className="flex flex-col mt-4 w-full" htmlFor="password">
              <span className="text-sm pb-1 font-semibold">New password</span>
              <PasswordInput
                id="password"
                name="password"
                required
                minLength={12}
                maxLength={1024}
                autoComplete="new-password"
                className="min-h-11 w-full"
                aria-invalid={passwordError.message ? true : undefined}
                aria-describedby={passwordError.describedBy}
                ref={(el) => {
                  fieldRefs.current.password = el
                }}
              />
              <span id="password-hint" className="mt-1 block text-sm">
                The password must be 12 to 1024 characters.
              </span>
              {passwordError.message ? (
                <span id="password-error" className="mt-1 block text-sm">
                  {passwordError.message}
                </span>
              ) : null}
            </label>

            <label className="flex flex-col mt-4 w-full" htmlFor="password-confirmation">
              <span className="text-sm pb-1 font-semibold">Confirm new password</span>
              <PasswordInput
                id="password-confirmation"
                name="passwordConfirmation"
                required
                maxLength={1024}
                autoComplete="new-password"
                className="min-h-11 w-full"
                aria-invalid={confirmationError.message ? true : undefined}
                aria-describedby={confirmationError.describedBy}
                ref={(el) => {
                  fieldRefs.current.passwordConfirmation = el
                }}
              />
              {confirmationError.message ? (
                <span id="passwordConfirmation-error" className="mt-1 block text-sm">
                  {confirmationError.message}
                </span>
              ) : null}
            </label>

            <button type="submit" disabled={submitting} className={buttonVariants({ variant: 'default', className: 'mt-6 min-h-11 w-full' })}>
              {submitting ? 'Resetting password…' : 'Reset password'}
            </button>
          </form>

          <p className="mt-4">
            <a className="underline underline-offset-4" href="/login">
              Back to sign in
            </a>
          </p>
        </div>
      </section>
    </div>
  )
}
