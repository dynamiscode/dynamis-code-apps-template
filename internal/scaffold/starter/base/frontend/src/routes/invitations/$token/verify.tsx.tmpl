import { cardClass } from '../../../components/ui/card'
import { alertVariants } from '../../../components/ui/alert'
import { PasswordInput } from '../../../components/ui/password-input'
import { buttonVariants } from '../../../components/ui/button'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { completeInvitationProof, loadInvitationProof } from '../../../server/invitation-proof'

const unavailableMessage =
  'This invitation link is unavailable. It may have expired, been revoked, or already been used. The inviter\'s authority or the offered roles may also have changed. Ask the inviter to review the access and send a new invitation.'

export const Route = createFileRoute('/invitations/$token/verify')({
  // Keep the private API adapter out of the client bundle.
  server: { handlers: { POST: async ({ request, params }) => (await import('../../../server/native-invitation-proof')).handleNativeInvitationProof(request, params.token, false) } },
  loader: ({ params }) => loadInvitationProof({ data: { token: params.token } }),
  head: () => ({ meta: [{ title: 'Workspace invitation' }] }),
  component: InvitationProofPage,
})

function InvitationProofPage() {
  const { valid, email } = Route.useLoaderData()
  if (!valid) {
    return <Unavailable />
  }
  return <ProofForm email={email ?? ''} />
}

function Unavailable() {
  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="invitation-heading" className={cardClass}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h1 id="invitation-heading" className="text-2xl font-bold">
            Workspace invitation
          </h1>
          <p className="mt-2">{unavailableMessage}</p>
          <p className="mt-4">
            <a className="underline underline-offset-4" href="/login">
              Back to sign in
            </a>
          </p>
          <p className="mt-4">
            <a className="underline underline-offset-4" href="/">
              Home
            </a>
          </p>
        </div>
      </section>
    </div>
  )
}

function ProofForm({ email }: { email: string }) {
  const { token } = Route.useParams()
  const [formError, setFormError] = useState<string | null>(null)
  const [passwordError, setPasswordError] = useState<string | null>(null)
  const [unavailable, setUnavailable] = useState(false)
  const [notice, setNotice] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const submittingRef = useRef(false)
  const formErrorRef = useRef<HTMLDivElement>(null)
  const passwordRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if (formError) formErrorRef.current?.focus()
  }, [formError])

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (submittingRef.current) return
    const form = new FormData(event.currentTarget)
    const password = String(form.get('password') ?? '')
    setFormError(null)
    setPasswordError(null)
    submittingRef.current = true
    setSubmitting(true)
    try {
      const result = await completeInvitationProof({ data: { token, password } })
      switch (result.outcome) {
        case 'created':
          if (result.notificationFailed) {
            setNotice(true)
            return
          }
          window.location.href = '/'
          return
        case 'token_invalid':
          setUnavailable(true)
          return
        case 'password_invalid':
          setPasswordError(result.detail)
          passwordRef.current?.focus()
          return
        default:
          setFormError(result.detail ?? 'We could not create an account from this invitation. Sign in if you already have an account, check the password, or ask the inviter to send a new link.')
      }
    } catch {
      setFormError('We could not create an account from this invitation. Sign in if you already have an account, check the password, or ask the inviter to send a new link.')
    } finally {
      submittingRef.current = false
      setSubmitting(false)
    }
  }

  if (unavailable) {
    return <Unavailable />
  }

  if (notice) {
    return (
      <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
        <section aria-labelledby="invitation-heading" className={cardClass}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h1 id="invitation-heading" className="text-2xl font-bold">
              You joined the workspace
            </h1>
            <p className="mt-2">Your access is active, but a membership notification could not be delivered. Tell the workspace owner.</p>
            <p className="mt-4">
              <a className={buttonVariants({ variant: 'default' })} href="/">
                Open workspace
              </a>
            </p>
          </div>
        </section>
      </div>
    )
  }

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="invitation-heading" className={cardClass}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h1 id="invitation-heading" className="text-2xl font-bold">
            Create account and accept
          </h1>
          {email ? <p className="mt-2">Invitation email: {email}</p> : null}

          {formError ? (
            <div ref={formErrorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'mt-4 outline-none' })}>
              <span>{formError}</span>
            </div>
          ) : null}

          <form className="mt-4" method="post" action={`/invitations/${encodeURIComponent(token)}/verify`} onSubmit={onSubmit} aria-busy={submitting}>
            <label className="flex flex-col mt-4 w-full" htmlFor="password">
              <span className="text-sm pb-1 font-semibold">Password</span>
              <PasswordInput
                id="password"
                name="password"
                required
                minLength={12}
                maxLength={1024}
                autoComplete="new-password"
                className="min-h-11 w-full"
                aria-invalid={passwordError ? true : undefined}
                aria-describedby={passwordError ? 'password-hint password-error' : 'password-hint'}
                ref={passwordRef}
              />
              <span id="password-hint" className="mt-1 block text-sm">
                The password must be 12 to 1024 UTF-8 bytes.
              </span>
              {passwordError ? (
                <span id="password-error" className="mt-1 block text-sm">
                  {passwordError}
                </span>
              ) : null}
            </label>

            <button type="submit" disabled={submitting} className={buttonVariants({ variant: 'default', className: 'mt-6 min-h-11 w-full' })}>
              {submitting ? 'Creating account…' : 'Create account and accept'}
            </button>
          </form>

          <p className="mt-4">Already have an account?</p>
          <p className="mt-2">
            <a className="underline underline-offset-4" href="/login">
              Sign in, then accept
            </a>
          </p>
        </div>
      </section>
    </div>
  )
}
