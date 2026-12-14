import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, redirect } from '@tanstack/react-router'
import { loadShellContext } from '../server/shell'
import { loadSignInContext, signIn } from '../server/sign-in'
import { publicOrigin } from '../server/private-ui'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { PasswordInput } from '../components/ui/password-input'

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
  validateSearch: (search: Record<string, unknown>) => ({
    return_to: typeof search.return_to === 'string' ? search.return_to : undefined,
    mfa: typeof search.mfa === 'string' ? search.mfa : undefined,
    oidc: typeof search.oidc === 'string' ? search.oidc : undefined,
    error: typeof search.error === 'string' ? search.error : undefined,
  }),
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
  const [submitting, setSubmitting] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  const submittingRef = useRef(false)

  useEffect(() => {
    if (error && !mfaEnded && !oidcFailed) errorRef.current?.focus()
  }, [error, mfaEnded, oidcFailed])

  const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (submittingRef.current) return
    submittingRef.current = true
    setSubmitting(true)
    setError(null)
    try {
      const form = new FormData(event.currentTarget)
      const result = await signIn({ data: { email: String(form.get('email') ?? ''), password: String(form.get('password') ?? ''), returnTo } })
      if (result.outcome === 'signed_in') {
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
      setSubmitting(false)
    }
  }

  const oidcHref = (providerId: string) =>
    `/auth/oidc/${encodeURIComponent(providerId)}${returnTo !== '/' ? `?return_to=${encodeURIComponent(returnTo)}` : ''}`

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="sign-in-heading" className="rounded-sm border border-border bg-surface shadow-xl">
        <div className="p-6 sm:p-8">
          <h1 id="sign-in-heading" className="text-2xl font-bold">
            Sign in
          </h1>
          <p className="mt-1">Sign in to continue to your workspace.</p>

          {error ? (
            <div ref={errorRef} tabIndex={-1} role="alert" className="mt-4 rounded-sm border border-destructive bg-destructive/10 p-4 text-foreground outline-none">
              <span>{error}</span>
            </div>
          ) : null}

          <form method="post" action="/login" className="mt-4" onSubmit={onSubmit} aria-busy={submitting} noValidate={false}>
            <input type="hidden" name="returnTo" value={returnTo} />
            <label className="mt-4 grid w-full" htmlFor="email">
              <span className="pb-1 font-semibold">Email</span>
              <Input
                id="email"
                name="email"
                type="email"
                autoComplete="username"
                required
                maxLength={320}
                autoFocus
                className="min-h-11 w-full"
              />
            </label>
            <label className="mt-4 grid w-full" htmlFor="password">
              <span className="pb-1 font-semibold">Password</span>
              <PasswordInput
                id="password"
                name="password"
                autoComplete="current-password"
                required
                maxLength={1024}
                className="min-h-11 w-full"
              />
            </label>
            <Button type="submit" disabled={submitting} className="mt-6 min-h-11 w-full">
              {submitting ? 'Signing in…' : 'Sign in'}
            </Button>
          </form>

          <p className="mt-4">
            <a className="text-primary underline underline-offset-4" href="/password-reset">
              Forgot password?
            </a>
          </p>

          {oidcProviders.length > 0 ? (
            <section className="mt-6" aria-labelledby="auth-provider-heading">
              <h2 id="auth-provider-heading" className="font-semibold">
                Other ways to sign in
              </h2>
              <div className="mt-3 flex flex-col gap-2">
                {oidcProviders.map((provider) => (
                  <Button key={provider.id} variant="outline" className="min-h-11 w-full" asChild>
                    <a href={oidcHref(provider.id)}>Sign in with {provider.name}</a>
                  </Button>
                ))}
              </div>
            </section>
          ) : null}
        </div>
      </section>
    </div>
  )
}
