import { useEffect, useRef, useState } from 'react'
import { useForm, useSelector } from '@tanstack/react-form'
import { useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link, redirect } from '@tanstack/react-router'
import { z } from 'zod'
import { Alert } from '../components/ui/alert'
import { Button, buttonVariants } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { loadShellContext } from '../server/shell'
import { loadSignInContext, signIn } from '../server/sign-in'
import { publicOrigin } from '../server/private-ui'

const MFA_ENDED_ERROR =
  'The verification attempt ended. It may have expired or had too many failed attempts. Sign in again to retry.'
const GENERIC_ERROR = 'The email or password is invalid.'
const OIDC_ERROR = 'The identity provider sign-in could not be completed.'

// Defense in depth before any full-page navigation: Go already sanitizes
// return targets, but the browser rechecks that only a local path is used.
function safeReturnTo(value: string | undefined): string {
  if (!value || value.length > 2048 || value.includes('\\')) return '/'
  for (const char of value) {
    if (char < ' ' || char === '\x7f') return '/'
  }
  let parsed: URL
  try {
    parsed = new URL(value, 'http://sign-in.local')
  } catch {
    return '/'
  }
  if (parsed.origin !== 'http://sign-in.local') return '/'
  if (parsed.pathname === '/login' || parsed.pathname === '/setup') return '/'
  return `${parsed.pathname}${parsed.search}`
}

// catch+prefault: missing/invalid/non-string -> undefined (key always present, as manual validator)
const loginSearchSchema = z.object({
  return_to: z.string().optional().catch(undefined).prefault(undefined),
  mfa: z.string().optional().catch(undefined).prefault(undefined),
  oidc: z.string().optional().catch(undefined).prefault(undefined),
  error: z.string().optional().catch(undefined).prefault(undefined),
})

export const Route = createFileRoute('/login')({
  server: {
    handlers: {
      POST: async ({ request }) => {
        const headers = { 'Cache-Control': 'private, no-store' }
        if (!publicOrigin || request.headers.get('origin') !== publicOrigin) {
          return new Response('Forbidden', { status: 403, headers })
        }
        let returnTo = '/'
        let error = 'unavailable'
        try {
          const form = await request.formData()
          const email = form.get('email')
          const password = form.get('password')
          const target = form.get('returnTo')
          returnTo = safeReturnTo(typeof target === 'string' ? target : undefined)
          if (typeof email === 'string' && typeof password === 'string') {
            const result = await signIn({ data: { email, password, returnTo } })
            if (result.outcome === 'signed_in') {
              return new Response(null, { status: 303, headers: { ...headers, Location: safeReturnTo(result.returnTo) } })
            }
            if (result.outcome === 'mfa_required') {
              return new Response(null, { status: 303, headers: { ...headers, Location: `/mfa?return_to=${encodeURIComponent(safeReturnTo(result.returnTo))}` } })
            }
            error = result.status === 400 || result.status === 401 ? 'invalid' : 'unavailable'
          } else {
            error = 'invalid'
          }
        } catch {
          // Return to a usable form without putting credentials in the URL.
        }
        return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(returnTo)}&error=${error}` } })
      },
    },
  },
  validateSearch: loginSearchSchema,
  loaderDeps: ({ search }) => ({ returnTo: search.return_to, mfa: search.mfa, oidc: search.oidc, error: search.error }),
  loader: async ({ deps }) => {
    const { shell } = await loadShellContext({ data: {} })
    if (shell) throw redirect({ href: safeReturnTo(deps.returnTo) })
    const context = await loadSignInContext({ data: { returnTo: deps.returnTo } })
    if (context.setupAvailable) throw redirect({ href: '/setup' })
    return { ...context, mfaEnded: deps.mfa === 'ended', oidcFailed: deps.oidc === 'failed', signInError: deps.error }
  },
  head: () => ({ meta: [{ title: 'Sign in' }] }),
  component: SignIn,
})

function SignIn() {
  const { oidcProviders, returnTo, mfaEnded, oidcFailed, signInError } = Route.useLoaderData()
  const [error, setError] = useState<string | null>(
    mfaEnded ? MFA_ENDED_ERROR : oidcFailed ? OIDC_ERROR : signInError === 'invalid' ? GENERIC_ERROR : signInError === 'unavailable' ? 'Unable to sign in. Please try again.' : null,
  )
  const errorRef = useRef<HTMLDivElement>(null)
  const submittingRef = useRef(false)
  const queryClient = useQueryClient()
  // Loader supplies no email/password prefill (SignInContext = oidcProviders/
  // setupAvailable/returnTo only); empty defaults are deterministic for SSR
  // hydration, returnTo default comes from loader data.
  const form = useForm({
    defaultValues: { email: '', password: '', returnTo },
    onSubmit: async ({ value }) => {
      if (submittingRef.current) return
      submittingRef.current = true
      setError(null)
      try {
        const result = await signIn({ data: { email: value.email, password: value.password, returnTo: value.returnTo } })
        if (result.outcome === 'signed_in') {
          // Drop any prior-account cache before the full-page navigation.
          queryClient.clear()
          window.location.href = safeReturnTo(result.returnTo)
          return
        }

        if (result.outcome === 'mfa_required') {
          window.location.href = `/mfa?return_to=${encodeURIComponent(safeReturnTo(result.returnTo))}`
          return
        }
        setError(result.detail || GENERIC_ERROR)
      } catch {
        setError('Unable to sign in. Please try again.')
      } finally {
        submittingRef.current = false
      }
    },
  })
  const submitting = useSelector(form.store, (state) => state.isSubmitting)

  useEffect(() => {
    if (error && !mfaEnded && !oidcFailed) errorRef.current?.focus()
  }, [error, mfaEnded, oidcFailed])

  const oidcHref = (providerId: string) =>
    `/auth/oidc/${encodeURIComponent(providerId)}${returnTo !== '/' ? `?return_to=${encodeURIComponent(returnTo)}` : ''}`

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="sign-in-heading" className="rounded-lg border border-input bg-background shadow-xl">
        <div className="p-6 sm:p-8">
          <h1 id="sign-in-heading" className="text-2xl font-bold">
            Sign in
          </h1>
          <p className="mt-1">Sign in to continue to your workspace.</p>

          {error ? (
            <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="mt-4 outline-none">
              <span>{error}</span>
            </Alert>
          ) : null}

          <form
            method="post"
            action="/login"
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
                  <span className="pb-1 font-semibold">Email</span>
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
                  <span className="pb-1 font-semibold">Password</span>
                  <Input
                    id="password"
                    name={field.name}
                    type="password"
                    autoComplete="current-password"
                    required
                    maxLength={1024}
                    defaultValue={field.state.value}
                    onChange={(event) => field.handleChange(event.target.value)}
                    onBlur={field.handleBlur}
                  />
                </label>
              )}
            </form.Field>
            <Button type="submit" disabled={submitting} className="mt-6 min-h-11 w-full">
              {submitting ? 'Signing in…' : 'Sign in'}
            </Button>
          </form>

          <p className="mt-4">
            <Link className="underline underline-offset-4" to="/password-reset">
              Forgot password?
            </Link>
          </p>

          {oidcProviders.length > 0 ? (
            <section className="mt-6" aria-labelledby="auth-provider-heading">
              <h2 id="auth-provider-heading" className="font-semibold">
                Other ways to sign in
              </h2>
              <div className="mt-3 flex flex-col gap-2">
                {oidcProviders.map((provider) => (
                  <a key={provider.id} className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full' })} href={oidcHref(provider.id)}>
                    Sign in with {provider.name}
                  </a>
                ))}
              </div>
            </section>
          ) : null}
        </div>
      </section>
    </div>
  )
}
