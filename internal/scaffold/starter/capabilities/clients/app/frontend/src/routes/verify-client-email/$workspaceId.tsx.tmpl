import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { cardClass } from '../../components/ui/card'
import { completeClientEmailVerification } from '../../server/client-email-verification'

export const Route = createFileRoute('/verify-client-email/$workspaceId')({
  head: () => ({ meta: [{ title: 'Verify your email address' }] }),
  component: VerifyClientEmailPage,
})

function VerifyClientEmailPage() {
  const { workspaceId } = Route.useParams()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [verified, setVerified] = useState(false)
  const errorRef = useRef<HTMLParagraphElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    const form = new FormData(event.currentTarget)
    const code = String(form.get('code') ?? '')
    setError(null)
    setBusy(true)
    try {
      const result = await completeClientEmailVerification({ data: { workspaceId, code } })
      if (result.ok) { setVerified(true); return }
      setError(result.forbidden ? 'This request is not available.' : result.limited ? 'Too many requests. Please try again later.' : 'The code could not be verified. Request another code and try again.')
    } catch {
      setError('The code could not be verified. Request another code and try again.')
    } finally { setBusy(false) }
  }
  return (
    <main className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="verify-client-email-heading" className={`${cardClass} p-6`}>
        <h1 id="verify-client-email-heading" className="text-2xl font-bold">Verify your email address</h1>
        {verified ? <p role="status" className="mt-4">Your email address was verified.</p> : <>
          <p>Enter the verification code sent to your email. Codes expire after 24 hours.</p>
          {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="mt-4 outline-none">{error}</p> : null}
          <form className="mt-4 space-y-4" noValidate onSubmit={(event) => void onSubmit(event)}>
            <div>
              <label htmlFor="code" className="block font-medium">Verification code</label>
              <input id="code" name="code" type="text" autoComplete="off" required maxLength={43} className="mt-1 w-full rounded-md border px-3 py-2" />
            </div>
            <button type="submit" disabled={busy} className="rounded-md bg-primary px-4 py-2 text-primary-foreground">Verify email</button>
          </form>
        </>}
      </section>
    </main>
  )
}
