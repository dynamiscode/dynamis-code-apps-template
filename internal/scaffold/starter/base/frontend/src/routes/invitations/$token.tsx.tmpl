import { cardClass } from '../../components/ui/card'
import { alertVariants } from '../../components/ui/alert'
import { buttonVariants } from '../../components/ui/button'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, Outlet, useMatches } from '@tanstack/react-router'
import { loadInvitationLanding, sendInvitationVerification } from '../../server/invitation-landing'
import { beginInvitationContinuation } from '../../server/invitation-continuation'

const unavailableMessage =
  'This invitation link is unavailable. It may have expired, been revoked, or already been used. The inviter\'s authority or the offered roles may also have changed. Ask the inviter to review the access and send a new invitation.'

const roleLabels: Record<string, string> = {
  owner: 'Owner',
  admin: 'Admin',
  member: 'Member',
  viewer: 'Viewer',
}

export const Route = createFileRoute('/invitations/$token')({
  loader: ({ params }) => loadInvitationLanding({ data: { token: params.token } }),
  head: () => ({ meta: [{ title: 'Workspace invitation' }] }),
  component: InvitationLandingPage,
})

function InvitationLandingPage() {
  const matches = useMatches()
  return matches.some((match) => match.routeId === '/invitations/$token/verify') ? <Outlet /> : <InvitationLanding />
}

function InvitationLanding() {
  const { valid, email, workspaceName, role, authenticated } = Route.useLoaderData()
  if (!valid) {
    return <Unavailable />
  }
  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="invitation-heading" className={cardClass}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <p className="eyebrow">Workspace invitation</p>
          <h1 id="invitation-heading" className="text-2xl font-bold">
            Workspace invitation
          </h1>
          <p className="mt-2">
            You are invited as {roleLabels[role ?? ''] ?? role} to workspace {workspaceName}.
          </p>
          <p className="mt-2">Invitation email: {email}</p>
          <p className="status-line mt-2">
            Only the invited email address can accept this invitation. If you are signed in with another account, sign out and reopen this link.
          </p>
          {authenticated ? <AuthenticatedNextStep /> : <UnauthenticatedNextSteps email={email ?? ''} />}
        </div>
      </section>
    </div>
  )
}

function AuthenticatedNextStep() {
  const { token } = Route.useParams()
  const [error, setError] = useState<string | null>(null)
  const [unavailable, setUnavailable] = useState(false)
  const [busy, setBusy] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (error) errorRef.current?.focus()
  }, [error])

  async function onAccept() {
    setBusy(true)
    setError(null)
    try {
      const result = await beginInvitationContinuation({ data: { token } })
      if (result.outcome === 'begun') {
        window.location.assign('/invitations/continue')
        return
      }
      if (result.outcome === 'token_invalid') {
        setUnavailable(true)
        return
      }
      setError(result.detail ?? 'Unable to continue. Please try again.')
    } catch {
      setError('Unable to continue. Please try again.')
    }
    setBusy(false)
  }

  if (unavailable) {
    return <Unavailable />
  }

  return (
    <div className="mt-6">
      {error ? (
        <div ref={errorRef} role="alert" tabIndex={-1} className={alertVariants({ variant: 'destructive', className: 'mb-4' })}>
          <span>{error}</span>
        </div>
      ) : null}
      <p>
        <button type="button" className={buttonVariants({ variant: 'default', className: 'min-h-11 w-full' })} disabled={busy} onClick={onAccept}>
          Accept invitation
        </button>
      </p>
      <p className="mt-4">
        <a className="underline underline-offset-4" href="/account">
          Verify your account email
        </a>
      </p>
    </div>
  )
}


function UnauthenticatedNextSteps({ email }: { email: string }) {
  const { token } = Route.useParams()
  const [formError, setFormError] = useState<string | null>(null)
  const [unavailable, setUnavailable] = useState(false)
  const [sent, setSent] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const submittingRef = useRef(false)
  const formErrorRef = useRef<HTMLDivElement>(null)
  const sentRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (formError) formErrorRef.current?.focus()
  }, [formError])

  useEffect(() => {
    if (sent) sentRef.current?.focus()
  }, [sent])

  async function onSendVerification() {
    if (submittingRef.current) return
    setFormError(null)
    submittingRef.current = true
    setSubmitting(true)
    try {
      const result = await sendInvitationVerification({ data: { token } })
      switch (result.outcome) {
        case 'sent':
          setSent(true)
          return
        case 'token_invalid':
          setUnavailable(true)
          return
        default:
          setFormError(result.detail ?? 'The verification email could not be sent. Try again or ask the inviter for help.')
      }
    } catch {
      setFormError('The verification email could not be sent. Try again or ask the inviter for help.')
    } finally {
      submittingRef.current = false
      setSubmitting(false)
    }
  }

  if (unavailable) {
    return <Unavailable />
  }

  if (sent) {
    return (
      <div className="mt-6">
        <div ref={sentRef} tabIndex={-1} role="status" className="outline-none">
          <h2 className="text-xl font-bold">Check your email</h2>
          <p className="mt-2">
            We sent a verification link to {email}. Open it to choose a password and accept the invitation.
          </p>
        </div>
      </div>
    )
  }

  return (
    <div className="mt-6">
      {formError ? (
        <div ref={formErrorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{formError}</span>
        </div>
      ) : null}

      <section aria-labelledby="new-account-heading" className="mt-4">
        <h2 id="new-account-heading" className="text-xl font-bold">
          New account
        </h2>
        <p className="mt-2">If you already have an account for the invited email, sign in instead of creating another account.</p>
        <button type="button" disabled={submitting} onClick={onSendVerification} className={buttonVariants({ variant: 'default', className: 'mt-4 min-h-11 w-full' })}>
          {submitting ? 'Sending verification…' : 'Send email verification'}
        </button>
      </section>

      <p className="mt-6">Already have an account?</p>
      <p className="mt-2">
        <a className="underline underline-offset-4" href="/login?return_to=%2Finvitations%2Fcontinue">
          Sign in, then accept
        </a>
      </p>
    </div>
  )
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
