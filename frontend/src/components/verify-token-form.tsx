import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { Alert } from './ui/alert'
import { buttonVariants } from './ui/button'
import { busyFormOptions, useAppForm } from '../lib/app-form'
import { CardShell, StatePage } from '../lib/state-page'

// Normalized completion outcome shared by both verify flows. Per-flow
// server results map onto this in the route: `created` carries the
// post-completion href (and, invitation-only, notificationFailed).
export type VerifyTokenCompleteOutcome =
  | { outcome: 'created'; href: string; notificationFailed?: boolean }
  | { outcome: 'token_invalid' }
  | { outcome: 'password_invalid'; detail: string }
  | { outcome: 'error'; detail: string | undefined }

export interface VerifyTokenFormProps {
  token: string
  valid: boolean
  email: string
  headingId: string
  title: string
  unavailableMessage: string
  failedMessage: string
  formAction: string
  complete: (token: string, password: string) => Promise<VerifyTokenCompleteOutcome>
  showLoginLinkInUnavailable?: boolean
  unavailableHeadingClassName?: string
  unavailableHeadingTabIndex?: number
  unavailableFocusOnMount?: boolean
  notice?: { title: string; text: string; linkLabel: string }
  footer?: ReactNode
}

function UnavailableStatePage({ headingId, unavailableMessage, showLoginLinkInUnavailable, unavailableHeadingClassName, unavailableHeadingTabIndex, unavailableFocusOnMount }: Pick<VerifyTokenFormProps, 'headingId' | 'unavailableMessage' | 'showLoginLinkInUnavailable' | 'unavailableHeadingClassName' | 'unavailableHeadingTabIndex' | 'unavailableFocusOnMount'>) {
  return (
    <StatePage headingId={headingId} title="Workspace invitation" text={unavailableMessage} headingClassName={unavailableHeadingClassName} headingTabIndex={unavailableHeadingTabIndex} focusOnMount={unavailableFocusOnMount}>
      {showLoginLinkInUnavailable ? <p className="mt-4"><Link className="underline" to="/login">Back to sign in</Link></p> : null}
      <p className="mt-4"><Link className="underline" to="/">Home</Link></p>
    </StatePage>
  )
}

export function VerifyTokenForm(props: VerifyTokenFormProps) {
  if (!props.valid) {
    return <UnavailableStatePage {...props} />
  }
  return <VerifyTokenFormInner {...props} />
}

function VerifyTokenFormInner({ token, email, headingId, title, unavailableMessage, failedMessage, formAction, complete, showLoginLinkInUnavailable, unavailableHeadingClassName, unavailableHeadingTabIndex, unavailableFocusOnMount, notice, footer }: VerifyTokenFormProps) {
  const [formError, setFormError] = useState<string | null>(null)
  const [passwordError, setPasswordError] = useState<string | null>(null)
  const [unavailable, setUnavailable] = useState(false)
  const [noticeShown, setNoticeShown] = useState(false)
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
        const result = await complete(token, value.password)
        switch (result.outcome) {
          case 'created':
            if (result.notificationFailed) {
              setNoticeShown(true)
              return
            }
            window.location.href = result.href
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
    return <UnavailableStatePage headingId={headingId} unavailableMessage={unavailableMessage} showLoginLinkInUnavailable={showLoginLinkInUnavailable} unavailableHeadingClassName={unavailableHeadingClassName} unavailableHeadingTabIndex={unavailableHeadingTabIndex} unavailableFocusOnMount={unavailableFocusOnMount} />
  }

  if (noticeShown && notice) {
    return (
      <CardShell headingId={headingId} title={notice.title}>
            <p className="mt-2">{notice.text}</p>
            <p className="mt-4">
              <Link className={buttonVariants()} to="/">
                {notice.linkLabel}
              </Link>
            </p>
      </CardShell>
    )
  }

  return (
    <CardShell headingId={headingId} title={title}>
          {email ? <p className="mt-2">Invitation email: {email}</p> : null}

          {formError ? (
            <Alert ref={formErrorRef} tabIndex={-1} role="alert" variant="destructive" className="mt-4 outline-none">
              <span>{formError}</span>
            </Alert>
          ) : null}

          <form className="mt-4" method="post" action={formAction} onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} aria-busy={submitting}>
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
              {title}
            </form.SubmitButton>
          </form>
          {footer}
    </CardShell>
  )
}
