import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { acceptCustomerGrant, loadCustomerGrantPage, reviewCustomerGrant } from '../server/customer-grant'

export const Route = createFileRoute('/customer-grants')({
  loader: () => loadCustomerGrantPage(),
  head: () => ({ meta: [{ title: 'Customer access' }] }),
  component: CustomerGrantPage,
})

function CustomerGrantPage() {
  const { signedIn, csrf } = Route.useLoaderData()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [review, setReview] = useState<{ workspaceName: string; clientName: string; email: string; code: string } | null>(null)
  const [accepted, setAccepted] = useState(false)
  const errorRef = useRef<HTMLParagraphElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  async function onReview(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    const form = new FormData(event.currentTarget)
    const code = String(form.get('code') ?? '').trim()
    setError(null)
    setBusy(true)
    try {
      const outcome = await reviewCustomerGrant({ data: { csrf, code } })
      if (outcome.status >= 200 && outcome.status < 300 && outcome.review) {
        setReview({ ...outcome.review, code })
        return
      }
      setError('This request could not be completed. Check the details and try again, or ask staff for a new invitation.')
    } catch {
      setError('This request could not be completed. Check the details and try again, or ask staff for a new invitation.')
    } finally { setBusy(false) }
  }
  async function onAccept() {
    if (!review || busy) return
    setError(null)
    setBusy(true)
    try {
      const outcome = await acceptCustomerGrant({ data: { csrf, code: review.code } })
      if (outcome.status >= 200 && outcome.status < 300) { setAccepted(true); setReview(null); return }
      setError('This request could not be completed. Check the details and try again, or ask staff for a new invitation.')
    } catch {
      setError('This request could not be completed. Check the details and try again, or ask staff for a new invitation.')
    } finally { setBusy(false) }
  }
  return <main className="mx-auto w-full max-w-xl px-4 py-8">
    <h1 className="text-2xl font-bold">Customer access</h1>
    <p className="mt-3">Use the invitation code provided by staff. You must sign in and verify the invited email address before reviewing the invitation.</p>
    {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="mt-4 outline-none">{error}</p> : null}
    {accepted ? <div className="mt-6 space-y-3" role="status">
      <p>Customer access accepted. This does not grant workspace membership.</p>
      <p><a href="/">Home</a></p>
    </div> : review ? <section className="mt-6 space-y-4" aria-labelledby="customer-grant-review-heading">
      <h2 id="customer-grant-review-heading" className="text-xl font-semibold">Review customer access</h2>
      <p>Review these details before accepting.</p>
      <dl><dt>Workspace</dt><dd>{review.workspaceName}</dd><dt>Client</dt><dd>{review.clientName}</dd><dt>Verified email</dt><dd>{review.email}</dd></dl>
      <p>This grants access only to your linked client record, not workspace membership or staff permissions.</p>
      <div className="flex flex-wrap items-center gap-4">
        <button type="button" disabled={busy} onClick={() => void onAccept()} className="min-h-11 rounded-md border border-input px-4">{busy ? 'Saving…' : 'Accept customer access'}</button>
        <button type="button" disabled={busy} onClick={() => { setReview(null); setError(null) }} className="underline underline-offset-4">Cancel</button>
      </div>
    </section> : signedIn ? <form className="mt-6 flex flex-col items-start gap-3" noValidate onSubmit={(event) => void onReview(event)}>
      <label htmlFor="invitation-code">Invitation code</label>
      <input id="invitation-code" name="code" autoComplete="off" required className="min-h-11 w-full rounded-md border border-input bg-background px-3" />
      <button type="submit" disabled={busy} className="min-h-11 rounded-md border border-input px-4">{busy ? 'Reviewing…' : 'Review invitation'}</button>
    </form> : <p className="mt-6"><a className="underline" href="/login?return_to=%2Fcustomer-grants">Sign in to continue</a></p>}
  </main>
}
