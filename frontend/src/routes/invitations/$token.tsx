import { useEffect, useRef, useState } from 'react'
import { createFileRoute, Link, Outlet, useMatches } from '@tanstack/react-router'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { loadInvitationLanding, sendInvitationVerification } from '../../server/invitation-landing'
import { beginInvitationContinuation } from '../../server/invitation-continuation'
import { StatePage } from '../../lib/state-page'
import { loginReturnTo } from '../../lib/auth-redirects'
import { headingPageClass } from '../../lib/table-classes'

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
    return <StatePage headingId="invitation-heading" title="Workspace invitation" text={unavailableMessage}><p className="mt-4"><Link className="underline" to="/login">Back to sign in</Link></p><p className="mt-4"><Link className="underline" to="/">Home</Link></p></StatePage>
  }
  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="invitation-heading" className="border-t border-border bg-background">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <p className="eyebrow">Workspace invitation</p>
          <h1 id="invitation-heading" className={headingPageClass}>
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
    return <StatePage headingId="invitation-heading" title="Workspace invitation" text={unavailableMessage}><p className="mt-4"><Link className="underline" to="/login">Back to sign in</Link></p><p className="mt-4"><Link className="underline" to="/">Home</Link></p></StatePage>
  }

  return (
    <div className="mt-6">
      {error ? (
        <Alert ref={errorRef} role="alert" tabIndex={-1} variant="destructive" className="mb-4">
          <span>{error}</span>
        </Alert>
      ) : null}
      <p>
        <Button type="button" className="min-h-11 w-full" disabled={busy} onClick={onAccept}>
          Accept invitation
        </Button>
      </p>
      <p className="mt-4">
        <Link className="underline" to="/account">
          Verify your account email
        </Link>
      </p>
    </div>
  )
}


function UnauthenticatedNextSteps({ email }: { email: string }) {
  const { token } = Route.useParams()
  const [formError, setFormError] = useState<string | null>(null)
  const [unavailable, setUnavailable] = useState(false)
  const [sent, setSent] = useState(false)
  const [submitting, setSubmitting] = useState<'verify' | 'login' | null>(null)
  const submittingRef = useRef(false)
  const formErrorRef = useRef<HTMLDivElement>(null)
  const sentRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (formError) formErrorRef.current?.focus()
  }, [formError])

  useEffect(() => {
    if (sent) sentRef.current?.focus()
  }, [sent])

  async function startInvitation(action: 'verify' | 'login') {
    if (submittingRef.current) return
    setFormError(null)
    submittingRef.current = true
    setSubmitting(action)
    try {
      if (action === 'login') {
        const handoff = await beginInvitationContinuation({ data: { token } })
        if (handoff.outcome === 'token_invalid') {
          setUnavailable(true)
          return
        }
        if (handoff.outcome === 'error') {
          setFormError(handoff.detail ?? 'Unable to continue. Please try again.')
          return
        }
        window.location.assign(loginReturnTo('/invitations/continue'))
        return
      }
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
      setFormError('Unable to continue. Please try again.')
    } finally {
      submittingRef.current = false
      setSubmitting(null)
    }
  }

  if (unavailable) {
    return <StatePage headingId="invitation-heading" title="Workspace invitation" text={unavailableMessage}><p className="mt-4"><Link className="underline" to="/login">Back to sign in</Link></p><p className="mt-4"><Link className="underline" to="/">Home</Link></p></StatePage>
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
        <Alert ref={formErrorRef} tabIndex={-1} role="alert" variant="destructive" className="outline-none">
          <span>{formError}</span>
        </Alert>
      ) : null}

      <section aria-labelledby="new-account-heading" className="mt-4">
        <h2 id="new-account-heading" className="text-xl font-bold">
          New account
        </h2>
        <p className="mt-2">If you already have an account for the invited email, sign in instead of creating another account.</p>
        <Button type="button" disabled={submitting !== null} onClick={() => startInvitation('verify')} className="mt-4 min-h-11 w-full">
          {submitting === 'verify' ? 'Sending verification…' : 'Send email verification'}
        </Button>
      </section>

      <p className="mt-6">Already have an account?</p>
      <p className="mt-2">
        <Button type="button" variant="outline" disabled={submitting !== null} onClick={() => startInvitation('login')} className="min-h-11 w-full">
          {submitting === 'login' ? 'Opening sign-in…' : 'Sign in to review the invitation'}
        </Button>
      </p>
    </div>
  )
}


