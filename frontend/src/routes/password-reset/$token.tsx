import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useSelector } from '@tanstack/react-form'
import { useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { z } from 'zod'
import { Alert } from '../../components/ui/alert'
import { useAppForm } from '../../lib/app-form'
import { completePasswordReset, handlePasswordResetTokenForm, passwordResetTokenOptions } from '../../server/password-reset-token'

type FieldErrors = {
  password?: string
  passwordConfirmation?: string
}

const passwordMismatchMessage = 'The passwords do not match.'
const unavailableMessage = 'This password reset link is invalid or has expired.'
const passwordLengthMessage = 'The password must be 12 to 1024 characters.'

// required + minLength=12 + maxLength=1024 (HTML attrs stay for the no-JS path)
function validatePasswordLength(value: string): string | undefined {
  return value.length < 12 || value.length > 1024 ? passwordLengthMessage : undefined
}

function mismatchError(password: string, confirmation: string): string | undefined {
  return password && confirmation && password !== confirmation ? passwordMismatchMessage : undefined
}

// catch+prefault: missing/invalid -> '' (key always present, as manual validator)
const passwordResetSearchSchema = z.object({
  state: z.string().catch('').prefault(''),
})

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

export const Route = createFileRoute('/password-reset/$token')({
  validateSearch: passwordResetSearchSchema,
  server: { handlers: { POST: ({ request, params }) => handlePasswordResetTokenForm(request, params.token) } },
  // QUERY-17: critical page data, awaited via queryClient.query; a failed
  // load propagates to the error boundary as before.
  loader: ({ params, context }) => context.queryClient.query(passwordResetTokenOptions(params.token)),
  pendingComponent: RoutePending,
  head: () => ({ meta: [{ title: 'Choose a new password' }] }),
  component: PasswordResetTokenPage,
})

function PasswordResetTokenPage() {
  const loaderData = Route.useLoaderData()
  const { token } = Route.useParams()
  // QUERY-10: useSuspenseQuery over same options loader prefetched via
  // queryClient.query (mandatory, awaited). Signed-out/invalid resolved
  // values unchanged; loader data kept only as pre-hydration fallback.
  const { data: queryData } = useSuspenseQuery(passwordResetTokenOptions(token))
  const { valid } = queryData ?? loaderData
  const { state } = Route.useSearch()
  if (!valid || state === 'unavailable') {
    return (
      <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
        <section aria-labelledby="reset-heading" className="rounded-lg border border-input bg-background shadow-xl">
          <div className="p-6 sm:p-8">
            <h1 id="reset-heading" className="text-2xl font-bold">
              Reset link unavailable
            </h1>
            <p className="mt-2">
              This password reset link is invalid or has expired. It may already have been used.
            </p>
            <p className="mt-4">
              <Link className="underline underline-offset-4" to="/password-reset">
                Request a new password reset link
              </Link>
            </p>
            <p className="mt-4">
              <Link className="underline underline-offset-4" to="/login">
                Back to sign in
              </Link>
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
      : state === 'invalid' ? { password: passwordLengthMessage } : {},
  )
  const [unavailable, setUnavailable] = useState(false)
  const submittingRef = useRef(false)
  const formErrorRef = useRef<HTMLDivElement>(null)

  const form = useAppForm({
    defaultValues: { password: '', passwordConfirmation: '' },
    onSubmit: async ({ value }) => {
      if (submittingRef.current) return
      submittingRef.current = true
      setFormError(null)
      setFieldErrors({})
      try {
        const result = await completePasswordReset({ data: { token, password: value.password, passwordConfirmation: value.passwordConfirmation } })
        switch (result.outcome) {
          case 'reset':
            window.location.href = '/login'
            return
          case 'token_invalid':
            setUnavailable(true)
            return
          case 'password_mismatch':
            setFieldErrors({ password: passwordMismatchMessage, passwordConfirmation: passwordMismatchMessage })
            document.getElementById('password')?.focus()
            return
          case 'password_invalid':
            setFieldErrors({ password: result.detail })
            document.getElementById('password')?.focus()
            return
          default:
            setFormError(result.detail ?? 'Unable to reset the password. Please try again.')
        }
      } catch {
        setFormError('Unable to reset the password. Please try again.')
      } finally {
        submittingRef.current = false
      }
    },
  })
  const submitting = useSelector(form.store, (state) => state.isSubmitting)

  useEffect(() => {
    if (formError) formErrorRef.current?.focus()
  }, [formError])

  const onSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    void form.handleSubmit().then(() => {
      if (!form.state.isValid) {
        requestAnimationFrame(() => document.querySelector<HTMLInputElement>('[aria-invalid="true"]')?.focus())
      }
    })
  }

  if (unavailable) {
    return (
      <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
        <section aria-labelledby="reset-heading" className="rounded-lg border border-input bg-background shadow-xl">
          <div className="p-6 sm:p-8">
            <h1 id="reset-heading" className="text-2xl font-bold">
              Reset link unavailable
            </h1>
            <p className="mt-2">{unavailableMessage}</p>
            <p className="mt-4">
              <Link className="underline underline-offset-4" to="/password-reset">
                Request a new password reset link
              </Link>
            </p>
            <p className="mt-4">
              <Link className="underline underline-offset-4" to="/login">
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
      <section aria-labelledby="reset-heading" className="rounded-lg border border-input bg-background shadow-xl">
        <div className="p-6 sm:p-8">
          <h1 id="reset-heading" className="text-2xl font-bold">
            Choose a new password
          </h1>
          <p className="mt-1">Enter a new password for your account.</p>

          {formError ? (
            <Alert ref={formErrorRef} tabIndex={-1} role="alert" variant="destructive" className="mt-4 outline-none">
              <span>{formError}</span>
            </Alert>
          ) : null}

          <form className="mt-4" method="post" onSubmit={onSubmit} aria-busy={submitting}>
            <form.AppForm>
              <form.AppField
                name="password"
                validators={{
                  onChange: ({ value, fieldApi }) => mismatchError(value, fieldApi.form.getFieldValue('passwordConfirmation')),
                  onBlur: ({ value }) => validatePasswordLength(value),
                  onSubmit: ({ value, fieldApi }) =>
                    validatePasswordLength(value) ?? mismatchError(value, fieldApi.form.getFieldValue('passwordConfirmation')),
                }}
                listeners={{ onChange: () => setFieldErrors((prev) => ({ ...prev, password: undefined })) }}
              >
                {(field) => (
                  <field.TextField
                    type="password"
                    required
                    minLength={12}
                    maxLength={1024}
                    autoComplete="new-password"
                    label="New password"
                    labelClassName="mt-4 block pb-1 font-semibold"
                    help={passwordLengthMessage}
                    helpId="password-hint"
                    helpClassName="mt-1 block text-sm"
                    error={fieldErrors.password ?? null}
                    errorClassName="mt-1 block text-sm"
                    className="min-h-11 w-full"
                  />
                )}
              </form.AppField>

              <form.AppField
                name="passwordConfirmation"
                validators={{
                  onChange: ({ value, fieldApi }) => mismatchError(fieldApi.form.getFieldValue('password'), value),
                  onChangeListenTo: ['password'],
                  onSubmit: ({ value, fieldApi }) =>
                    mismatchError(fieldApi.form.getFieldValue('password'), value) ??
                    (value.length > 1024 ? passwordLengthMessage : undefined),
                }}
                listeners={{ onChange: () => setFieldErrors((prev) => ({ ...prev, passwordConfirmation: undefined })) }}
              >
                {(field) => (
                  <field.TextField
                    id="password-confirmation"
                    type="password"
                    required
                    maxLength={1024}
                    autoComplete="new-password"
                    label="Confirm new password"
                    labelClassName="mt-4 block pb-1 font-semibold"
                    error={fieldErrors.passwordConfirmation ?? null}
                    errorClassName="mt-1 block text-sm"
                    className="min-h-11 w-full"
                  />
                )}
              </form.AppField>

              <form.SubmitButton className="mt-6 min-h-11 w-full" pendingChildren="Resetting password…">
                Reset password
              </form.SubmitButton>
            </form.AppForm>
          </form>

          <p className="mt-4">
            <Link className="underline underline-offset-4" to="/login">
              Back to sign in
            </Link>
          </p>
        </div>
      </section>
    </div>
  )
}
