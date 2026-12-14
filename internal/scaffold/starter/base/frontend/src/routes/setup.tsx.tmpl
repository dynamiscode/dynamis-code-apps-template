import { alertVariants } from '../components/ui/alert'
import { Select as ShadcnSelect } from '../components/ui/select'
import { Input as ShadcnInput } from '../components/ui/input'
import { PasswordInput } from '../components/ui/password-input'
import { buttonVariants } from '../components/ui/button'
import { useEffect, useRef, useState } from 'react'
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
          <a className="underline underline-offset-4" href="/login">Sign in</a>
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
  const [hydrated, setHydrated] = useState(false)
  const [step, setStep] = useState<1 | 2>(1)
  const accountLegend = useRef<HTMLLegendElement>(null)
  const workspaceLegend = useRef<HTMLLegendElement>(null)
  const errorRef = useRef<HTMLDivElement>(null)

  useEffect(() => { setHydrated(true) }, [])
  useEffect(() => { if (formError) errorRef.current?.focus() }, [formError])

  const moveToStep = (next: 1 | 2) => {
    setStep(next)
    requestAnimationFrame(() => (next === 1 ? accountLegend : workspaceLegend).current?.focus())
  }

  const validateStep = (current: 1 | 2) => {
    const names: (keyof FieldErrors)[] = current === 1
      ? [...(setupTokenRequired ? ['setupToken' as const] : []), 'email', 'password', 'passwordConfirmation']
      : ['workspaceName']
    for (const name of names) {
      const field = fieldRefs.current[name]
      if (!field) continue
      if (name === 'email' || name === 'workspaceName') field.value = field.value.trim()
      if (!field.checkValidity()) {
        setFieldErrors({ [name]: field.validationMessage })
        if (step !== current) setStep(current)
        requestAnimationFrame(() => field.reportValidity())
        return false
      }
      if (name === 'password') {
        const bytes = new TextEncoder().encode(field.value).length
        if (bytes < 12 || bytes > 1024) {
          setFieldErrors({ password: 'The password must be 12 to 1024 UTF-8 bytes.' })
          if (step !== 1) setStep(1)
          requestAnimationFrame(() => field.focus())
          return false
        }
      }
    }
    const password = fieldRefs.current.password
    const confirmation = fieldRefs.current.passwordConfirmation
    if (current === 1 && password && confirmation && password.value !== confirmation.value) {
      setFieldErrors({ password: passwordMismatchMessage, passwordConfirmation: passwordMismatchMessage })
      if (step !== 1) setStep(1)
      requestAnimationFrame(() => confirmation.focus())
      return false
    }
    return true
  }
  const fieldRefs = useRef<Record<string, HTMLInputElement | HTMLButtonElement | null>>({})

  const focusField = (name: keyof FieldErrors) => {
    fieldRefs.current[name]?.focus()
  }

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (submitting) return
    setFormError(null)
    setFieldErrors({})
    if (step === 1) {
      if (validateStep(1)) moveToStep(2)
      return
    }
    if (!validateStep(1) || !validateStep(2)) return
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
          setStep(1)
          requestAnimationFrame(() => focusField('password'))
          break
        case 'setup-token-invalid':
          setFieldErrors({ setupToken: problem.detail })
          setStep(1)
          requestAnimationFrame(() => focusField('setupToken'))
          break
        case 'csrf-invalid':
          setFormError(setupExpiredMessage)
          await router.invalidate()
          break
        case 'setup-unavailable':
          setUnavailable(true)
          break
        default:
          setStep(1)
          setFormError(problem?.detail ?? 'Unable to complete setup. Please try again.')
      }
    } catch {
      setStep(1)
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
          <a className="underline underline-offset-4" href="/login">Sign in</a>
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
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'mt-4' })}>
          <span>{formError}</span>
        </div>
      ) : null}
      <form method="post" action="/setup" onSubmit={onSubmit} aria-busy={submitting} noValidate={hydrated}>
        <input type="hidden" name="csrf" value={csrf ?? ''} />
        <fieldset className="mt-6" hidden={hydrated && step !== 1}>
          <legend ref={accountLegend} tabIndex={-1} className="text-lg font-semibold">Your owner account</legend>
          {setupTokenRequired ? (
            <>
              <div className="mt-4">
                <label htmlFor="setup-token-format" className="mb-1 block font-medium">Setup token format</label>
                <ShadcnSelect
                  id="setup-token-format"
                  name="setupTokenFormat"
                  className="w-full"
                  ref={(el) => { fieldRefs.current.setupTokenFormat = el }}
                  defaultValue="plain"
                  items={[{ value: 'plain', label: 'Plain text' }, { value: 'base64', label: 'Base64 (for exact bytes, including line breaks)' }]}
                />
              </div>
              <div className="mt-4">
                <label htmlFor="setup-token" className="mb-1 block font-medium">Setup token</label>
                <PasswordInput
                  id="setup-token"
                  name="setupToken"
                  required
                  maxLength={4096}
                  autoComplete="off"
                  className="w-full"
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
            <ShadcnInput
              id="email"
              name="email"
              type="email"
              required
              maxLength={320}
              autoComplete="username"
              className="w-full"
              aria-invalid={emailError.message ? true : undefined}
              aria-describedby={emailError.describedBy}
              ref={(el) => { fieldRefs.current.email = el }}
            />
            {emailError.message ? <p id="email-error" className="mt-1 text-sm">{emailError.message}</p> : null}
          </div>
          <div className="mt-4">
            <label htmlFor="password" className="mb-1 block font-medium">Password</label>
            <PasswordInput
              id="password"
              name="password"
              required
              maxLength={1024}
              autoComplete="new-password"
              className="w-full"
              aria-invalid={passwordError.message ? true : undefined}
              aria-describedby={passwordError.describedBy}
              ref={(el) => { fieldRefs.current.password = el }}
            />
            <p id="password-hint" className="mt-1 text-sm">The password must be 12 to 1024 UTF-8 bytes.</p>
            {passwordError.message ? <p id="password-error" className="mt-1 text-sm">{passwordError.message}</p> : null}
          </div>
          <div className="mt-4">
            <label htmlFor="password-confirmation" className="mb-1 block font-medium">Confirm password</label>
            <PasswordInput
              id="password-confirmation"
              name="passwordConfirmation"
              required
              maxLength={1024}
              autoComplete="new-password"
              className="w-full"
              aria-invalid={confirmationError.message ? true : undefined}
              aria-describedby={confirmationError.describedBy}
              ref={(el) => { fieldRefs.current.passwordConfirmation = el }}
            />
            {confirmationError.message ? <p id="passwordConfirmation-error" className="mt-1 text-sm">{confirmationError.message}</p> : null}
          </div>
        </fieldset>
        <fieldset className="mt-6" hidden={hydrated && step !== 2}>
          <legend ref={workspaceLegend} tabIndex={-1} className="text-lg font-semibold">Your first workspace</legend>
          <div className="mt-4">
            <label htmlFor="workspace-name" className="mb-1 block font-medium">Workspace name</label>
            <ShadcnInput
              id="workspace-name"
              name="workspaceName"
              type="text"
              required
              maxLength={120}
              autoComplete="organization"
              className="w-full"
              aria-invalid={workspaceError.message ? true : undefined}
              aria-describedby={workspaceError.describedBy}
              ref={(el) => { fieldRefs.current.workspaceName = el }}
            />
            {workspaceError.message ? <p id="workspaceName-error" className="mt-1 text-sm">{workspaceError.message}</p> : null}
          </div>
          <div className="mt-4">
            <label htmlFor="workspace-locale" className="mb-1 block font-medium">Workspace language</label>
            <ShadcnSelect id="workspace-locale" name="workspaceLocale" className="w-full" defaultValue="en" items={[{ value: 'en', label: 'English' }, { value: 'es', label: 'Spanish' }]} />
            <p className="mt-1 text-sm">The workspace language preference is optional and can be changed later.</p>
          </div>
        </fieldset>
        {hydrated && step === 2 ? (
          <button type="button" className={buttonVariants({ variant: 'outline', className: 'mt-6' })} onClick={() => moveToStep(1)} disabled={submitting}>Back</button>
        ) : null}
        {hydrated && step === 1 ? (
          <button type="submit" className={buttonVariants({ variant: 'default', className: 'mt-6 w-full' })}>Next</button>
        ) : (
          <button type="submit" className={buttonVariants({ variant: 'default', className: 'mt-6 w-full' })} disabled={submitting}>
            {submitting ? 'Creating owner account…' : 'Create owner account'}
          </button>
        )}
      </form>
    </div>
  )
}
