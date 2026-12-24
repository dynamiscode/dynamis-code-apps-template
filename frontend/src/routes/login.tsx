import { useRef, useState } from 'react'
import { useForm, useSelector } from '@tanstack/react-form'
import { useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link, redirect, useNavigate } from '@tanstack/react-router'
import { z } from 'zod'
import { FocusAlert } from '../lib/focus-alert'
import { Button, buttonVariants } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { PasswordInput } from '../components/ui/password-input'
import { loadShellContext } from '../server/shell'
import { loadSignInContext, signIn, type SignInOutcome } from '../server/sign-in'
import { safeReturnTo } from '../lib/auth-redirects'
import { catchPrefault } from '../lib/search-schemas'
import { headingPageClass } from '../lib/table-classes'
import { createLabels } from '../lib/locale'
import { BrandMarkIcon } from '../components/BrandMark'

// Signed-out locale comes from the loader (shell Accept-Language fallback),
// so labels are indexed by loader locale, not the signed-in shell preference.
const LABELS = createLabels({
  brandTagline: 'Run your workspace — clients, engagements and money in one calm place.',
  mockClientsHeading: 'Clients',
  mockClient: 'Client',
  mockStatus: 'Status',
  mockAmount: 'Amount',
  mockActive: 'Active',
  mockPending: 'Pending',
  title: 'Sign in',
  subtitle: 'Sign in to continue to your workspace.',
  email: 'Email',
  password: 'Password',
  showPassword: 'Show password',
  submitting: 'Signing in…',
  forgotPassword: 'Forgot password?',
  otherWays: 'Other ways to sign in',
  signInWith: 'Sign in with',
  mfaEnded: 'The verification attempt ended. It may have expired or had too many failed attempts. Sign in again to retry.',
  invalidCredentials: 'The email or password is invalid.',
  oidcFailed: 'The identity provider sign-in could not be completed.',
  unavailable: 'Unable to sign in. Please try again.',
}, {
  brandTagline: 'Administra tu espacio de trabajo: clientes, compromisos y dinero en un solo lugar.',
  mockClientsHeading: 'Clientes',
  mockClient: 'Cliente',
  mockStatus: 'Estado',
  mockAmount: 'Monto',
  mockActive: 'Activo',
  mockPending: 'Pendiente',
  title: 'Iniciar sesión',
  subtitle: 'Inicia sesión para continuar a tu espacio de trabajo.',
  email: 'Correo electrónico',
  password: 'Contraseña',
  showPassword: 'Mostrar contraseña',
  submitting: 'Iniciando sesión…',
  forgotPassword: '¿Olvidaste tu contraseña?',
  otherWays: 'Otras formas de iniciar sesión',
  signInWith: 'Iniciar sesión con',
  mfaEnded: 'El intento de verificación terminó. Es posible que haya caducado o que se hayan superado los intentos permitidos. Inicia sesión de nuevo para reintentarlo.',
  invalidCredentials: 'El correo electrónico o la contraseña no son válidos.',
  oidcFailed: 'No se pudo completar el inicio de sesión con el proveedor de identidad.',
  unavailable: 'No se pudo iniciar sesión. Inténtalo de nuevo.',
})

const MOCK_CLIENT_ROWS = [
  { name: 'Acme Studio', amount: '$4,200' },
  { name: 'Northwind LLC', amount: '$1,850' },
  { name: 'Bluefin Co.', amount: '$960' },
] as const

export const SIGN_IN_TIMEOUT_MS = 10_000

type SignInHandlers = {
  navigate: (href: string) => void
  clearQueryCache: () => void
  setError: (message: string | null) => void
  invalidCredentials: string
  unavailable: string
}

// Returns true when the request handed off to navigation; callers must keep
// submitting blocked until the route changes.
export async function completeSignIn(
  request: () => Promise<SignInOutcome>,
  { navigate, clearQueryCache, setError, invalidCredentials, unavailable }: SignInHandlers,
  timeoutMs = SIGN_IN_TIMEOUT_MS,
): Promise<boolean> {
  let rejectTimeout: (error: Error) => void = () => {}
  const timeout = new Promise<never>((_, reject) => { rejectTimeout = reject })
  const timer = setTimeout(() => rejectTimeout(new Error('sign-in timed out')), timeoutMs)
  let result: SignInOutcome
  try {
    result = await Promise.race([request(), timeout])
  } catch {
    setError(unavailable)
    return false
  } finally {
    clearTimeout(timer)
  }
  if (result.outcome === 'signed_in') {
    // Drop any prior-account cache before navigating to the signed-in route.
    clearQueryCache()
    navigate(safeReturnTo(result.returnTo))
    return true
  }
  if (result.outcome === 'mfa_required') {
    navigate(`/mfa?return_to=${encodeURIComponent(safeReturnTo(result.returnTo))}`)
    return true
  }
  setError(result.detail || invalidCredentials)
  return false
}

const loginSearchSchema = z.object({
  return_to: catchPrefault(z.string()),
  mfa: catchPrefault(z.string()),
  oidc: catchPrefault(z.string()),
  error: catchPrefault(z.string()),
})

export const Route = createFileRoute('/login')({
  validateSearch: loginSearchSchema,
  loaderDeps: ({ search }) => ({ returnTo: search.return_to, mfa: search.mfa, oidc: search.oidc, error: search.error }),
  loader: async ({ deps }) => {
    const { shell, locale } = await loadShellContext({ data: {} })
    if (shell) throw redirect({ href: safeReturnTo(deps.returnTo) })
    const context = await loadSignInContext({ data: { returnTo: deps.returnTo } })
    if (context.setupAvailable) throw redirect({ href: '/setup' })
    return { ...context, locale, mfaEnded: deps.mfa === 'ended', oidcFailed: deps.oidc === 'failed', signInError: deps.error }
  },
  head: ({ loaderData }) => ({ meta: [{ title: loaderData?.locale === 'es' ? 'Iniciar sesión' : 'Sign in' }] }),
  component: SignIn,
})

function SignIn() {
  const { oidcProviders, returnTo, mfaEnded, oidcFailed, signInError, locale } = Route.useLoaderData()
  const labels = LABELS[locale]
  const [error, setError] = useState<string | null>(
    mfaEnded ? labels.mfaEnded : oidcFailed ? labels.oidcFailed : signInError === 'invalid' ? labels.invalidCredentials : signInError === 'unavailable' ? labels.unavailable : null,
  )
  const submittingRef = useRef(false)
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  // Loader supplies no email/password prefill (SignInContext = oidcProviders/
  // setupAvailable/returnTo only); empty defaults are deterministic for SSR
  // hydration, returnTo default comes from loader data.
  const form = useForm({
    defaultValues: { email: '', password: '', returnTo },
    onSubmit: async ({ value }) => {
      if (submittingRef.current) return
      submittingRef.current = true
      setError(null)
      let handedOff = false
      try {
        handedOff = await completeSignIn(
          () => signIn({ data: { email: value.email, password: value.password, returnTo: value.returnTo } }),
          {
            navigate: (href) => { void navigate({ href }) },
            clearQueryCache: () => queryClient.clear(),
            setError,
            invalidCredentials: labels.invalidCredentials,
            unavailable: labels.unavailable,
          },
        )
      } finally {
        if (!handedOff) submittingRef.current = false
      }
    },
  })
  const submitting = useSelector(form.store, (state) => state.isSubmitting)

  const oidcHref = (providerId: string) =>
    `/auth/oidc/${encodeURIComponent(providerId)}${returnTo !== '/' ? `?return_to=${encodeURIComponent(returnTo)}` : ''}`

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10 lg:max-w-5xl">
      <section aria-labelledby="sign-in-heading" className="overflow-hidden rounded-lg border border-input bg-background shadow-card">
        <div className="grid lg:grid-cols-2">
          <aside className="relative overflow-hidden border-b border-border bg-muted px-6 py-6 sm:px-8 lg:border-b-0 lg:border-r lg:px-10 lg:py-12">
            <div aria-hidden="true" className="pointer-events-none absolute -left-16 -top-16 h-56 w-56 rounded-full bg-primary/10 blur-3xl" />
            <div className="relative">
              <p className="flex items-center gap-3">
                <BrandMarkIcon className="h-8 w-8 text-primary lg:h-12 lg:w-12" />
                <span className="font-serif text-lg font-semibold tracking-tight lg:text-2xl">Dynamis Code</span>
              </p>
              <p className="mt-4 hidden max-w-sm text-sm text-muted-foreground lg:block">{labels.brandTagline}</p>
              <div aria-hidden="true" className="mt-10 hidden rounded-lg border border-border bg-background p-4 shadow-card lg:block">
                <p className="text-sm font-semibold">{labels.mockClientsHeading}</p>
                <div className="mt-3 flex flex-col divide-y divide-border">
                  <p className="grid grid-cols-login-status items-center gap-3 pb-2 text-xs font-semibold uppercase tracking-wide text-muted-foreground">
                    <span>{labels.mockClient}</span>
                    <span>{labels.mockStatus}</span>
                    <span className="text-right">{labels.mockAmount}</span>
                  </p>
                  {MOCK_CLIENT_ROWS.map((row, index) => (
                    <p key={row.name} className="grid grid-cols-login-status items-center gap-3 py-2 text-sm">
                      <span className="truncate">{row.name}</span>
                      <span className="rounded-full bg-muted px-2 py-0.5 text-xs font-medium">
                        {index === 2 ? labels.mockPending : labels.mockActive}
                      </span>
                      <span className="text-right tabular-nums">{row.amount}</span>
                    </p>
                  ))}
                </div>
              </div>
            </div>
          </aside>
          <div className="p-6 sm:p-8">
            <h1 id="sign-in-heading" className={headingPageClass}>{labels.title}</h1>
          <p className="mt-1">{labels.subtitle}</p>

          {error ? (
            <FocusAlert signal={error && !mfaEnded && !oidcFailed ? error : null} role="alert" variant="destructive" className="mt-4">
              <span>{error}</span>
            </FocusAlert>
          ) : null}

          <form
            className="mt-4"
            onSubmit={(event) => {
              event.preventDefault()
              void form.handleSubmit()
            }}
            aria-busy={submitting}
            noValidate={false}
          >
            <form.Field name="returnTo">
              {(field) => <input type="hidden" name={field.name} value={field.state.value} readOnly />}
            </form.Field>
            <form.Field name="email">
              {(field) => (
                <label className="mt-4 flex w-full flex-col" htmlFor="email">
                  <span className="pb-1 font-semibold">{labels.email}</span>
                  <Input
                    id="email"
                    name={field.name}
                    type="email"
                    autoComplete="username"
                    required
                    maxLength={320}
                    autoFocus
                    className="min-h-11 w-full"
                    defaultValue={field.state.value}
                    onChange={(event) => field.handleChange(event.target.value)}
                    onBlur={field.handleBlur}
                  />
                </label>
              )}
            </form.Field>
            <form.Field name="password">
              {(field) => (
                <label className="mt-4 flex w-full flex-col" htmlFor="password">
                  <span className="pb-1 font-semibold">{labels.password}</span>
                  <PasswordInput
                    id="password"
                    name={field.name}
                    autoComplete="current-password"
                    required
                    toggleLabel={labels.showPassword}
                    maxLength={1024}
                    defaultValue={field.state.value}
                    onChange={(event) => field.handleChange(event.target.value)}
                    onBlur={field.handleBlur}
                  />
                </label>
              )}
            </form.Field>
            <Button type="submit" disabled={submitting} className="mt-6 min-h-11 w-full">
              {submitting ? labels.submitting : labels.title}
            </Button>
          </form>

          <p className="mt-4">
            <Link className="underline underline-offset-4" to="/password-reset">
              {labels.forgotPassword}
            </Link>
          </p>

          {oidcProviders.length > 0 ? (
            <section className="mt-6" aria-labelledby="auth-provider-heading">
              <h2 id="auth-provider-heading" className="font-semibold">
                {labels.otherWays}
              </h2>
              <div className="mt-3 flex flex-col gap-2">
                {oidcProviders.map((provider) => (
                  <a key={provider.id} className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full' })} href={oidcHref(provider.id)}>
                    {labels.signInWith} {provider.name}
                  </a>
                ))}
              </div>
            </section>
          ) : null}
          </div>
        </div>
      </section>
    </div>
  )
}
