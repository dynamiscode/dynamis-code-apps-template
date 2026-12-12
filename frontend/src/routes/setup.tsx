import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { createFileRoute, Link, useNavigate, useRouter } from '@tanstack/react-router'
import { z } from 'zod'
import { Alert } from '../components/ui/alert'
import { mismatchError, PasswordConfirmField, PasswordField, passwordMismatchMessage } from '../components/password-fields'
import { Button } from '../components/ui/button'
import { busyFormOptions, useAppForm } from '../lib/app-form'
import { createFirstOwner, handleSetupForm, loadSetupStatus } from '../server/setup'
import { CardShell } from '../lib/state-page'
import { headingSectionClass } from '../lib/table-classes'

type FieldErrors = {
  setupToken?: string
  email?: string
  password?: string
  passwordConfirmation?: string
  workspaceName?: string
}

type Step1Field = 'setupToken' | 'email' | 'password' | 'passwordConfirmation'

const passwordLengthMessage = 'The password must be 12 to 1024 UTF-8 bytes.'
const setupExpiredMessage = 'The setup form expired. Reload and try again.'
// HTML5 type=email validity, plus the maxLength=320 constraint (tooLong).
const EMAIL_RE = /^[a-zA-Z0-9.!#$%&'*+\/=?^_`{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$/

// Byte length (not char count): 12-1024 UTF-8 bytes.
function validatePasswordBytes(value: string): string | undefined {
  const bytes = new TextEncoder().encode(value).length
  return bytes < 12 || bytes > 1024 ? passwordLengthMessage : undefined
}

function validateEmail(value: string): string | undefined {
  const trimmed = value.trim()
  if (!trimmed) return 'Enter your email address.'
  if (value.length > 320 || !EMAIL_RE.test(trimmed)) return 'Enter a valid email address.'
  return undefined
}

function validateWorkspaceName(value: string): string | undefined {
  if (!value.trim()) return 'Enter a workspace name.'
  if (value.length > 120) return 'The workspace name must be at most 120 characters.'
  return undefined
}

const fieldIds: Record<string, string> = {
  setupToken: 'setup-token',
  email: 'email',
  password: 'password',
  passwordConfirmation: 'password-confirmation',
  workspaceName: 'workspace-name',
}

// catch+prefault: missing/invalid/non-string -> undefined (key always present, as manual validator)
const setupSearchSchema = z.object({
  error: z.string().optional().catch(undefined).prefault(undefined),
})

export const Route = createFileRoute('/setup')({
  head: () => ({ meta: [{ title: 'Set up Dynamis Code' }] }),
  validateSearch: setupSearchSchema,
  server: { handlers: { POST: ({ request }) => handleSetupForm(request) } },
  loader: () => loadSetupStatus(),
  component: SetupPage,
})

function SetupPage() {
  const { status, csrf } = Route.useLoaderData()
  const { error } = Route.useSearch()
  if (!status.available) {
    return (
      <CardShell title="Set up Dynamis Code" outerClassName="mx-auto max-w-xl p-6" sectionClassName={null}>
        <p className="mt-4">Setup is already complete. The first owner account exists, so this page is no longer available.</p>
        <p className="mt-4">
          <Link className="underline underline-offset-4" to="/login">Sign in</Link>
        </p>
      </CardShell>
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
  const [hydrated, setHydrated] = useState(false)
  const [step, setStep] = useState<1 | 2>(1)
  const submittingRef = useRef(false)
  const accountLegend = useRef<HTMLLegendElement>(null)
  const workspaceLegend = useRef<HTMLLegendElement>(null)
  const errorRef = useRef<HTMLDivElement>(null)

  const [submitBusy, setSubmitBusyState] = useState<string | null>(null)
  const setBusyKey = (key: string | null) => { if (!submittingRef.current) setSubmitBusyState(key) }
  const form = useAppForm(busyFormOptions({
    busyKey: 'submit', setBusy: setBusyKey,
    defaultValues: {
      setupTokenFormat: 'plain',
      setupToken: '',
      email: '',
      password: '',
      passwordConfirmation: '',
      workspaceName: '',
      workspaceLocale: 'en',
    },
    onSubmit: async (value) => {
      if (submittingRef.current) return
      submittingRef.current = true
      setFormError(null)
      setFieldErrors({})
      try {
        const result = await createFirstOwner({
          data: {
            email: value.email.trim(),
            password: value.password,
            passwordConfirmation: value.passwordConfirmation,
            workspaceName: value.workspaceName.trim(),
            workspaceLocale: value.workspaceLocale === 'es' ? ('es' as const) : ('en' as const),
            setupToken: setupTokenRequired ? value.setupToken : undefined,
            setupTokenFormat: setupTokenRequired
              ? value.setupTokenFormat === 'base64'
                ? ('base64' as const)
                : ('plain' as const)
              : undefined,
            csrf: csrf ?? '',
          },
        })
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
        submittingRef.current = false
      }
    },
  }))
  const submitting = submitBusy !== null

  // Layout effect: flip hydrated (step fieldsets, noValidate, buttons) before
  // first paint after hydration, so the wizard never flashes both steps.
  // SSR renders both steps for the no-JS native POST.
  useLayoutEffect(() => { setHydrated(true) }, [])
  useEffect(() => { if (formError) errorRef.current?.focus() }, [formError])

  const moveToStep = (next: 1 | 2) => {
    setStep(next)
    requestAnimationFrame(() => (next === 1 ? accountLegend : workspaceLegend).current?.focus())
  }

  const focusField = (name: string) => {
    document.getElementById(fieldIds[name] ?? name)?.focus()
  }

  const step1Fields: Step1Field[] = [
    ...(setupTokenRequired ? ['setupToken' as const] : []),
    'email',
    'password',
    'passwordConfirmation',
  ]

  // Sync validation from form values: validateField('submit') can return stale
  // meta errors after a step2 -> step1 return with corrected values (ssrtest
  // SetupWizard regression). Field-level validators still run on blur/change
  // for inline display; submit gating is deterministic here.
  const validateStep1 = () => {
    const values = form.state.values
    const fail = (field: Step1Field, message: string) => {
      setFieldErrors((prev) => ({ ...prev, [field]: message }))
      requestAnimationFrame(() => focusField(field))
      return false
    }
    if (setupTokenRequired) {
      const tokenError = !values.setupToken ? 'Enter the setup token.' : values.setupToken.length > 4096 ? 'The setup token is too long.' : undefined
      if (tokenError) return fail('setupToken', tokenError)
    }
    const emailError = validateEmail(values.email)
    if (emailError) return fail('email', emailError)
    const passwordError = validatePasswordBytes(values.password)
    if (passwordError) return fail('password', passwordError)
    if (!values.passwordConfirmation) return fail('passwordConfirmation', 'Confirm the password.')
    if (values.password !== values.passwordConfirmation) {
      setFieldErrors({ password: passwordMismatchMessage, passwordConfirmation: passwordMismatchMessage })
      requestAnimationFrame(() => focusField('passwordConfirmation'))
      return false
    }
    return true
  }

  const onSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (submittingRef.current) return
    setFormError(null)
    setFieldErrors({})
    void (async () => {
      if (step === 1) {
        if (await validateStep1()) moveToStep(2)
        return
      }
      if (!(await validateStep1())) {
        setStep(1)
        return
      }
      const workspaceError = validateWorkspaceName(form.state.values.workspaceName)
      if (workspaceError) {
        setFieldErrors((prev) => ({ ...prev, workspaceName: workspaceError }))
        requestAnimationFrame(() => focusField('workspaceName'))
        return
      }
      await form.handleSubmit()
    })()
  }

  if (unavailable) {
    return (
      <CardShell title="Set up Dynamis Code" outerClassName="mx-auto max-w-xl p-6" sectionClassName={null}>
        <p className="mt-4">Setup is already complete. The first owner account exists, so this page is no longer available.</p>
        <p className="mt-4">
          <Link className="underline underline-offset-4" to="/login">Sign in</Link>
        </p>
      </CardShell>
    )
  }

  return (
    <CardShell title="Set up Dynamis Code" outerClassName="mx-auto max-w-xl p-6" sectionClassName={null}>
      <p className="mt-2">Create the first owner account and workspace.</p>
      {formError ? (
        <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="mt-4">
          <span>{formError}</span>
        </Alert>
      ) : null}
      <form method="post" action="/setup" onSubmit={onSubmit} aria-busy={submitting} noValidate={hydrated}>
        <input type="hidden" name="csrf" value={csrf ?? ''} />
        <form.AppForm>
          <fieldset className="mt-6" hidden={hydrated && step !== 1}>
            <legend ref={accountLegend} tabIndex={-1} className={headingSectionClass}>Your owner account</legend>
            {setupTokenRequired ? (
              <>
                <div className="mt-4">
                  <form.AppField name="setupTokenFormat">
                    {(field) => (
                      <field.NativeSelectField
                        id="setup-token-format"
                        label="Setup token format"
                        labelClassName="mb-1 block font-medium"
                        className="w-full"
                      >
                        <option value="plain">Plain text</option>
                        <option value="base64">Base64 (for exact bytes, including line breaks)</option>
                      </field.NativeSelectField>
                    )}
                  </form.AppField>
                </div>
                <div className="mt-4">
                  <form.AppField
                    name="setupToken"
                    validators={{
                      onBlur: ({ value }) => (!value ? 'Enter the setup token.' : value.length > 4096 ? 'The setup token is too long.' : undefined),
                      onSubmit: ({ value }) => (!value ? 'Enter the setup token.' : value.length > 4096 ? 'The setup token is too long.' : undefined),
                    }}
                    listeners={{ onChange: () => setFieldErrors((prev) => ({ ...prev, setupToken: undefined })) }}
                  >
                    {(field) => (
                      <field.TextField
                        id="setup-token"
                        type="password"
                        required
                        maxLength={4096}
                        autoComplete="off"
                        label="Setup token"
                        labelClassName="mb-1 block font-medium"
                        error={fieldErrors.setupToken ?? null}
                        errorClassName="mt-1 text-sm"
                        className="w-full"
                      />
                    )}
                  </form.AppField>
                </div>
              </>
            ) : null}
            <div className="mt-4">
              <form.AppField
                name="email"
                validators={{
                  onBlur: ({ value }) => validateEmail(value),
                  onSubmit: ({ value }) => validateEmail(value),
                }}
                listeners={{ onChange: () => setFieldErrors((prev) => ({ ...prev, email: undefined })) }}
              >
                {(field) => (
                  <field.TextField
                    id="email"
                    type="email"
                    required
                    maxLength={320}
                    autoComplete="username"
                    label="Email"
                    labelClassName="mb-1 block font-medium"
                    error={fieldErrors.email ?? null}
                    errorClassName="mt-1 text-sm"
                    className="w-full"
                  />
                )}
              </form.AppField>
            </div>
            <div className="mt-4">
              <form.AppField
                name="password"
                validators={{
                  onChange: ({ value, fieldApi }) => mismatchError(value, fieldApi.form.getFieldValue('passwordConfirmation')),
                  onChangeListenTo: ['passwordConfirmation'],
                  onBlur: ({ value }) => validatePasswordBytes(value),
                  onSubmit: ({ value }) => validatePasswordBytes(value),
                }}
                listeners={{ onChange: () => setFieldErrors((prev) => ({ ...prev, password: undefined })) }}
              >
                {() => (
                  <PasswordField
                    id="password"
                    maxLength={1024}
                    label="Password"
                    labelClassName="mb-1 block font-medium"
                    help={passwordLengthMessage}
                    helpId="password-hint"
                    helpClassName="mt-1 text-sm"
                    error={fieldErrors.password ?? null}
                    errorClassName="mt-1 text-sm"
                    className="w-full"
                  />
                )}
              </form.AppField>
            </div>
            <div className="mt-4">
              <form.AppField
                name="passwordConfirmation"
                validators={{
                  onChange: ({ value, fieldApi }) => mismatchError(fieldApi.form.getFieldValue('password'), value),
                  onChangeListenTo: ['password'],
                  onBlur: ({ value, fieldApi }) =>
                    mismatchError(fieldApi.form.getFieldValue('password'), value) ?? (!value ? 'Confirm the password.' : undefined),
                  onSubmit: ({ value }) => (!value ? 'Confirm the password.' : undefined),
                }}
                listeners={{ onChange: () => setFieldErrors((prev) => ({ ...prev, passwordConfirmation: undefined })) }}
              >
                {() => (
                  <PasswordConfirmField
                    id="password-confirmation"
                    maxLength={1024}
                    label="Confirm password"
                    labelClassName="mb-1 block font-medium"
                    error={fieldErrors.passwordConfirmation ?? null}
                    errorClassName="mt-1 text-sm"
                    className="w-full"
                  />
                )}
              </form.AppField>
            </div>
          </fieldset>
          <fieldset className="mt-6" hidden={hydrated && step !== 2}>
            <legend ref={workspaceLegend} tabIndex={-1} className={headingSectionClass}>Your first workspace</legend>
            <div className="mt-4">
              <form.AppField
                name="workspaceName"
                validators={{
                  onBlur: ({ value }) => validateWorkspaceName(value),
                  onSubmit: ({ value }) => validateWorkspaceName(value),
                }}
                listeners={{ onChange: () => setFieldErrors((prev) => ({ ...prev, workspaceName: undefined })) }}
              >
                {(field) => (
                  <field.TextField
                    id="workspace-name"
                    type="text"
                    required
                    maxLength={120}
                    autoComplete="organization"
                    label="Workspace name"
                    labelClassName="mb-1 block font-medium"
                    error={fieldErrors.workspaceName ?? null}
                    errorClassName="mt-1 text-sm"
                    className="w-full"
                  />
                )}
              </form.AppField>
            </div>
            <div className="mt-4">
              <form.AppField name="workspaceLocale">
                {(field) => (
                  <field.NativeSelectField
                    id="workspace-locale"
                    label="Workspace language"
                    labelClassName="mb-1 block font-medium"
                    help="The workspace language preference is optional and can be changed later."
                    helpClassName="mt-1 text-sm"
                    className="w-full"
                  >
                    <option value="en">English</option>
                    <option value="es">Spanish</option>
                  </field.NativeSelectField>
                )}
              </form.AppField>
            </div>
          </fieldset>
          {hydrated && step === 2 ? (
            <Button type="button" variant="outline" className="mt-6" onClick={() => moveToStep(1)} disabled={submitting}>Back</Button>
          ) : null}
          {hydrated && step === 1 ? (
            <Button type="submit" className="mt-6 w-full">Next</Button>
          ) : (
            <Button type="submit" className="mt-6 w-full" disabled={submitting}>
              {submitting ? 'Creating owner account…' : 'Create owner account'}
            </Button>
          )}
        </form.AppForm>
      </form>
    </CardShell>
  )
}
