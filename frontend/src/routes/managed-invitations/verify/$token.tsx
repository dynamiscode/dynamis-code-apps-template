import { useEffect, useRef, useState } from 'react'
import { useSuspenseQuery } from '@tanstack/react-query'
import { Link, createFileRoute } from '@tanstack/react-router'
import { Alert } from '../../../components/ui/alert'
import { busyFormOptions, useAppForm } from '../../../lib/app-form'
import { completeManagedInvitationProof, managedInvitationProofOptions } from '../../../server/managed-invitation-proof'
import { RoutePending } from '../../../lib/route-boundaries'
import { StatePage } from '../../../lib/state-page'
import { loginReturnTo } from '../../../lib/auth-redirects'
import { headingPageClass } from '../../../lib/table-classes'

const unavailableMessage =
  'This invitation is unavailable. Ask the sender for a new invitation.'
const failedMessage =
  'The account could not be created. The link may have expired or the account may already exist.'


export const Route = createFileRoute('/managed-invitations/verify/$token')({
  // Keep the private API adapter out of the client bundle.
  server: { handlers: { POST: async ({ request, params }) => (await import('../../../server/native-invitation-proof')).handleNativeInvitationProof(request, params.token, true) } },
  // QUERY-17: critical page data, awaited via queryClient.query; a failed
  // load propagates to the error boundary as before.
  loader: ({ params, context }) => context.queryClient.query(managedInvitationProofOptions(params.token)),
  pendingComponent: RoutePending,
  head: () => ({ meta: [{ title: 'Workspace invitation' }] }),
  component: ManagedInvitationProofPage,
})

function ManagedInvitationProofPage() {
  const loaderData = Route.useLoaderData()
  const { token } = Route.useParams()
  // QUERY-10: useSuspenseQuery over same options loader prefetched via
  // queryClient.query (mandatory, awaited). Signed-out/invalid resolved
  // values unchanged; loader data kept only as pre-hydration fallback.
  const { data: queryData } = useSuspenseQuery(managedInvitationProofOptions(token))
  const { valid, email } = queryData ?? loaderData
  if (!valid) {
    return <StatePage headingId="managed-invitation-heading" title="Workspace invitation" text={unavailableMessage} headingClassName={`${headingPageClass} outline-none`} headingTabIndex={-1} focusOnMount><p className="mt-4"><Link className="underline" to="/">Home</Link></p></StatePage>
  }
  return <ProofForm email={email ?? ''} />
}


function ProofForm({ email }: { email: string }) {
  const { token } = Route.useParams()
  const [formError, setFormError] = useState<string | null>(null)
  const [passwordError, setPasswordError] = useState<string | null>(null)
  const [unavailable, setUnavailable] = useState(false)
  const submittingRef = useRef(false)
  const formErrorRef = useRef<HTMLDivElement>(null)

  const [submitBusy, setSubmitBusyState] = useState<string | null>(null)
  const setBusyKey = (key: string | null) => { if (!submittingRef.current) setSubmitBusyState(key) }
  const form = useAppForm(busyFormOptions({
    busyKey: 'submit', setBusy: setBusyKey,
    defaultValues: { password: '' },
    onSubmit: async (value) => {
      if (submittingRef.current) return
      submittingRef.current = true
      setFormError(null)
      setPasswordError(null)
      try {
        const result = await completeManagedInvitationProof({ data: { token, password: value.password } })
        switch (result.outcome) {
          case 'created':
            window.location.href = result.signedIn
              ? '/managed-invitations/continue'
              : loginReturnTo('/managed-invitations/continue')
            return
          case 'token_invalid':
            setUnavailable(true)
            return
          case 'password_invalid':
            setPasswordError(result.detail)
            document.getElementById('password')?.focus()
            return
          default:
            setFormError(result.detail ?? failedMessage)
        }
      } catch {
        setFormError(failedMessage)
      } finally {
        submittingRef.current = false
      }
    },
  }))
  const submitting = submitBusy !== null

  useEffect(() => {
    if (formError) formErrorRef.current?.focus()
  }, [formError])

  if (unavailable) {
    return <StatePage headingId="managed-invitation-heading" title="Workspace invitation" text={unavailableMessage} headingClassName={`${headingPageClass} outline-none`} headingTabIndex={-1} focusOnMount><p className="mt-4"><Link className="underline" to="/">Home</Link></p></StatePage>
  }

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="managed-invitation-heading" className="rounded-2xl bg-background shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h1 id="managed-invitation-heading" className={headingPageClass}>
            Create account
          </h1>
          {email ? <p className="mt-2">Invitation email: {email}</p> : null}

          {formError ? (
            <Alert ref={formErrorRef} tabIndex={-1} role="alert" variant="destructive" className="mt-4 outline-none">
              <span>{formError}</span>
            </Alert>
          ) : null}

          <form className="mt-4" method="post" action={`/managed-invitations/verify/${encodeURIComponent(token)}`} onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} aria-busy={submitting}>
            <form.AppField name="password" listeners={{ onChange: () => setPasswordError(null) }}>
              {(field) => (
                <field.TextField
                  type="password"
                  required
                  minLength={12}
                  maxLength={1024}
                  autoComplete="new-password"
                  label="Password"
                  labelClassName="mt-4 block pb-1 text-sm font-semibold"
                  help="The password must be 12 to 1024 UTF-8 bytes."
                  helpId="password-hint"
                  helpClassName="mt-1 block text-sm"
                  error={passwordError}
                  errorClassName="mt-1 block text-sm"
                  className="min-h-11 w-full"
                />
              )}
            </form.AppField>

            <form.SubmitButton className="mt-6 min-h-11 w-full" pendingChildren="Creating account…">
              Create account
            </form.SubmitButton>
          </form>
        </div>
      </section>
    </div>
  )
}
