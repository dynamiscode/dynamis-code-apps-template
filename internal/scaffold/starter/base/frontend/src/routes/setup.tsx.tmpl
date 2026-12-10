import { useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { createFileRoute, useNavigate, useRouter } from '@tanstack/react-router'
import { createFirstOwner, handleSetupForm, loadSetupStatus } from '../server/setup'

type FieldErrors = {
  setupToken?: string
  email?: string
  password?: string
  passwordConfirmation?: string
  workspaceName?: string
}

const passwordMismatchMessage = 'The passwords do not match.'
const setupExpiredMessage = 'The setup form expired. Reload and try again.'

export const Route = createFileRoute('/setup')({
  head: () => ({ meta: [{ title: 'Set up Dynamis Code' }] }),
  validateSearch: (search: Record<string, unknown>) => ({
    error: typeof search.error === 'string' ? search.error : undefined,
  }),
  server: { handlers: { POST: ({ request }) => handleSetupForm(request) } },
  loader: () => loadSetupStatus(),
  component: SetupPage,
})

function SetupPage() {
  const { status, csrf } = Route.useLoaderData()
  const { error } = Route.useSearch()
  if (!status.available) {
    return (
      <div className="mx-auto max-w-xl p-6">
        <h1 className="text-2xl font-bold">Set up Dynamis Code</h1>
        <p className="mt-4">Setup is already complete. The first owner account exists, so this page is no longer available.</p>
        <p className="mt-4">
          <a className="link" href="/login">Sign in</a>
        </p>
      </div>
    )
  }
  return <SetupForm setupTokenRequired={status.setupTokenRequired} csrf={csrf} error={error} />
}

function SetupForm({ setupTokenRequired, csrf, error }: { setupTokenRequired: boolean; csrf: string | null; error?: string }) {
  const navigate = useNavigate()
  const router = useRouter()
  const [formError, setFormError] = useState<string | null>(
    error === 'password-mismatch' ? passwordMismatchMessage :
    error === 'setup-token-invalid' ? 'The setup token is invalid.' :
    error === 'expired' ? setupExpiredMessage :
    error ? 'Unable to complete setup. Please try again.' : null,
  )
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({})
  const [unavailable, setUnavailable] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const fieldRefs = useRef<Record<string, HTMLInputElement | HTMLSelectElement | null>>({})

  const focusField = (name: keyof FieldErrors) => {
    fieldRefs.current[name]?.focus()
  }

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (submitting) return
    const form = new FormData(event.currentTarget)
    const input = {
      email: String(form.get('email') ?? ''),
      password: String(form.get('password') ?? ''),
      passwordConfirmation: String(form.get('passwordConfirmation') ?? ''),
      workspaceName: String(form.get('workspaceName') ?? ''),
      workspaceLocale: String(form.get('workspaceLocale') ?? 'en') === 'es' ? ('es' as const) : ('en' as const),
      setupToken: setupTokenRequired ? String(form.get('setupToken') ?? '') : undefined,
      setupTokenFormat: setupTokenRequired
        ? String(form.get('setupTokenFormat') ?? 'plain') === 'base64'
          ? ('base64' as const)
          : ('plain' as const)
        : undefined,
      csrf: csrf ?? '',
    }
    setFormError(null)
    setFieldErrors({})
    if (input.password !== input.passwordConfirmation) {
      setFieldErrors({ password: passwordMismatchMessage, passwordConfirmation: passwordMismatchMessage })
      focusField('password')
      return
    }
    setSubmitting(true)
    try {
      const result = await createFirstOwner({ data: input })
      if (result.status === 201) {
        await navigate({ to: '/', search: { workspaceId: undefined } })
        return
      }
      const problem = result.problem
      switch (problem?.code) {
        case 'password-mismatch':
          setFieldErrors({ password: passwordMismatchMessage, passwordConfirmation: passwordMismatchMessage })
          focusField('password')
          break
        case 'setup-token-invalid':
          setFieldErrors({ setupToken: problem.detail })
          focusField('setupToken')
          break
        case 'csrf-invalid':
          setFormError(setupExpiredMessage)
          await router.invalidate()
          break
        case 'setup-unavailable':
          setUnavailable(true)
          break
        default:
          setFormError(problem?.detail ?? 'Unable to complete setup. Please try again.')
      }
    } catch {
      setFormError('Unable to complete setup. Please try again.')
    } finally {
      setSubmitting(false)
    }
  }

  if (unavailable) {
    return (
      <div className="mx-auto max-w-xl p-6">
        <h1 className="text-2xl font-bold">Set up Dynamis Code</h1>
        <p className="mt-4">Setup is already complete. The first owner account exists, so this page is no longer available.</p>
        <p className="mt-4">
          <a className="link" href="/login">Sign in</a>
        </p>
      </div>
    )
  }

  const fieldError = (name: keyof FieldErrors, hintId?: string) => {
    const message = fieldErrors[name]
    const describedBy = [hintId, message ? `${name}-error` : undefined].filter(Boolean).join(' ')
    return { message, describedBy: describedBy || undefined }
  }

  const emailError = fieldError('email')
  const passwordError = fieldError('password', 'password-hint')
  const confirmationError = fieldError('passwordConfirmation')
  const workspaceError = fieldError('workspaceName')
  const tokenError = fieldError('setupToken')

  return (
    <div className="mx-auto max-w-xl p-6">
      <h1 className="text-2xl font-bold">Set up Dynamis Code</h1>
      <p className="mt-2">Create the first owner account and workspace.</p>
      {formError ? (
        <div role="alert" className="alert alert-error mt-4">
          <span>{formError}</span>
        </div>
      ) : null}
      <form method="post" action="/setup" onSubmit={onSubmit} aria-busy={submitting}>
        <input type="hidden" name="csrf" value={csrf ?? ''} />
        <fieldset className="mt-6">
          <legend className="text-lg font-semibold">Your owner account</legend>
          {setupTokenRequired ? (
            <>
              <div className="mt-4">
                <label htmlFor="setup-token-format" className="mb-1 block font-medium">Setup token format</label>
                <select
                  id="setup-token-format"
                  name="setupTokenFormat"
                  className="select select-bordered w-full"
                  ref={(el) => { fieldRefs.current.setupTokenFormat = el }}
                  defaultValue="plain"
                >
                  <option value="plain">Plain text</option>
                  <option value="base64">Base64 (for exact bytes, including line breaks)</option>
                </select>
              </div>
              <div className="mt-4">
                <label htmlFor="setup-token" className="mb-1 block font-medium">Setup token</label>
                <input
                  id="setup-token"
                  name="setupToken"
                  type="password"
                  required
                  maxLength={4096}
                  autoComplete="off"
                  className="input input-bordered w-full"
                  aria-invalid={tokenError.message ? true : undefined}
                  aria-describedby={tokenError.describedBy}
                  ref={(el) => { fieldRefs.current.setupToken = el }}
                />
                {tokenError.message ? <p id="setupToken-error" className="mt-1 text-sm">{tokenError.message}</p> : null}
              </div>
            </>
          ) : null}
          <div className="mt-4">
            <label htmlFor="email" className="mb-1 block font-medium">Email</label>
            <input
              id="email"
              name="email"
              type="email"
              required
              maxLength={320}
              autoComplete="username"
              className="input input-bordered w-full"
              aria-invalid={emailError.message ? true : undefined}
              aria-describedby={emailError.describedBy}
              ref={(el) => { fieldRefs.current.email = el }}
            />
            {emailError.message ? <p id="email-error" className="mt-1 text-sm">{emailError.message}</p> : null}
          </div>
          <div className="mt-4">
            <label htmlFor="password" className="mb-1 block font-medium">Password</label>
            <input
              id="password"
              name="password"
              type="password"
              required
              minLength={12}
              maxLength={1024}
              autoComplete="new-password"
              className="input input-bordered w-full"
              aria-invalid={passwordError.message ? true : undefined}
              aria-describedby={passwordError.describedBy}
              ref={(el) => { fieldRefs.current.password = el }}
            />
            <p id="password-hint" className="mt-1 text-sm">The password must be 12 to 1024 characters.</p>
            {passwordError.message ? <p id="password-error" className="mt-1 text-sm">{passwordError.message}</p> : null}
          </div>
          <div className="mt-4">
            <label htmlFor="password-confirmation" className="mb-1 block font-medium">Confirm password</label>
            <input
              id="password-confirmation"
              name="passwordConfirmation"
              type="password"
              required
              maxLength={1024}
              autoComplete="new-password"
              className="input input-bordered w-full"
              aria-invalid={confirmationError.message ? true : undefined}
              aria-describedby={confirmationError.describedBy}
              ref={(el) => { fieldRefs.current.passwordConfirmation = el }}
            />
            {confirmationError.message ? <p id="passwordConfirmation-error" className="mt-1 text-sm">{confirmationError.message}</p> : null}
          </div>
        </fieldset>
        <fieldset className="mt-6">
          <legend className="text-lg font-semibold">Your first workspace</legend>
          <div className="mt-4">
            <label htmlFor="workspace-name" className="mb-1 block font-medium">Workspace name</label>
            <input
              id="workspace-name"
              name="workspaceName"
              type="text"
              required
              maxLength={120}
              autoComplete="organization"
              className="input input-bordered w-full"
              aria-invalid={workspaceError.message ? true : undefined}
              aria-describedby={workspaceError.describedBy}
              ref={(el) => { fieldRefs.current.workspaceName = el }}
            />
            {workspaceError.message ? <p id="workspaceName-error" className="mt-1 text-sm">{workspaceError.message}</p> : null}
          </div>
          <div className="mt-4">
            <label htmlFor="workspace-locale" className="mb-1 block font-medium">Workspace language</label>
            <select id="workspace-locale" name="workspaceLocale" className="select select-bordered w-full" defaultValue="en">
              <option value="en">English</option>
              <option value="es">Spanish</option>
            </select>
            <p className="mt-1 text-sm">The workspace language preference is optional and can be changed later.</p>
          </div>
        </fieldset>
        <button type="submit" className="btn btn-primary mt-6 w-full" disabled={submitting}>
          {submitting ? 'Creating owner account…' : 'Create owner account'}
        </button>
      </form>
    </div>
  )
}
