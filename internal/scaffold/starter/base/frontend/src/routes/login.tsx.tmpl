import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, redirect } from '@tanstack/react-router'
import { loadShellContext } from '../server/shell'
import { loadSignInContext, signIn } from '../server/sign-in'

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
  validateSearch: (search: Record<string, unknown>) => ({
    return_to: typeof search.return_to === 'string' ? search.return_to : undefined,
    mfa: typeof search.mfa === 'string' ? search.mfa : undefined,
    oidc: typeof search.oidc === 'string' ? search.oidc : undefined,
  }),
  loaderDeps: ({ search }) => ({ returnTo: search.return_to, mfa: search.mfa, oidc: search.oidc }),
  loader: async ({ deps }) => {
    const { shell } = await loadShellContext({ data: {} })
    if (shell) throw redirect({ href: safeReturnTo(deps.returnTo) })
    const context = await loadSignInContext({ data: { returnTo: deps.returnTo } })
    if (context.setupAvailable) throw redirect({ href: '/setup' })
    return { ...context, mfaEnded: deps.mfa === 'ended', oidcFailed: deps.oidc === 'failed' }
  },
  head: () => ({ meta: [{ title: 'Sign in' }] }),
  component: SignIn,
})

function SignIn() {
  const { oidcProviders, returnTo, mfaEnded, oidcFailed } = Route.useLoaderData()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(
    mfaEnded ? MFA_ENDED_ERROR : oidcFailed ? OIDC_ERROR : null,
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
      const result = await signIn({ data: { email, password, returnTo } })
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
      <section aria-labelledby="sign-in-heading" className="card bg-base-100 shadow-xl">
        <div className="card-body p-6 sm:p-8">
          <h1 id="sign-in-heading" className="text-2xl font-bold">
            Sign in
          </h1>
          <p className="mt-1">Sign in to continue to your workspace.</p>

          {error ? (
            <div ref={errorRef} tabIndex={-1} role="alert" className="alert alert-error mt-4 outline-none">
              <span>{error}</span>
            </div>
          ) : null}

          <form className="mt-4" onSubmit={onSubmit} aria-busy={submitting} noValidate={false}>
            <label className="form-control mt-4 w-full" htmlFor="email">
              <span className="label-text pb-1 font-semibold">Email</span>
              <input
                id="email"
                name="email"
                type="email"
                autoComplete="username"
                required
                maxLength={320}
                autoFocus
                value={email}
                onChange={(event) => setEmail(event.target.value)}
                className="input input-bordered min-h-11 w-full"
              />
            </label>
            <label className="form-control mt-4 w-full" htmlFor="password">
              <span className="label-text pb-1 font-semibold">Password</span>
              <input
                id="password"
                name="password"
                type="password"
                autoComplete="current-password"
                required
                maxLength={1024}
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                className="input input-bordered min-h-11 w-full"
              />
            </label>
            <button type="submit" disabled={submitting} className="btn btn-primary mt-6 min-h-11 w-full">
              {submitting ? 'Signing in…' : 'Sign in'}
            </button>
          </form>

          <p className="mt-4">
            <a className="link" href="/password-reset">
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
                  <a key={provider.id} className="btn btn-outline min-h-11 w-full" href={oidcHref(provider.id)}>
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
