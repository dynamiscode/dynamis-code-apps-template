import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Alert } from './ui/alert'
import { Button } from './ui/button'
import { headingPageClass } from '../lib/table-classes'

const genericSuccess = 'Your request has been received. If this link was still valid, promotional email permission has been withdrawn.'

function WithdrawalCard({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="withdrawal-heading" className="rounded-2xl bg-background shadow-card">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h1 id="withdrawal-heading" className={headingPageClass}>{title}</h1>
          {children}
        </div>
      </section>
    </div>
  )
}

export function PromotionalWithdrawalForm({ pathToken }: { pathToken?: string }) {
  const [ready, setReady] = useState(false)
  const [token, setToken] = useState('')
  const [busy, setBusy] = useState(false)
  const [done, setDone] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const successRef = useRef<HTMLDivElement>(null)
  const errorRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (pathToken !== undefined) {
      setToken(pathToken)
      setReady(true)
      return
    }
    const readFragment = () => {
      try {
        const raw = window.location.hash.replace(/^#/, '')
        setToken(raw ? decodeURIComponent(raw) : '')
      } catch {
        setToken('')
      }
      setReady(true)
    }
    readFragment()
    window.addEventListener('hashchange', readFragment)
    return () => window.removeEventListener('hashchange', readFragment)
  }, [pathToken])

  useEffect(() => {
    if (done) successRef.current?.focus()
  }, [done])

  useEffect(() => {
    if (error) errorRef.current?.focus()
  }, [error])

  async function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy || !token) return
    setBusy(true)
    setError(null)
    try {
      const response = await fetch('/unsubscribe', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
        body: JSON.stringify({ token }),
        cache: 'no-store',
      })
      if (response.ok) {
        setDone(true)
        setToken('')
        window.history.replaceState(null, '', '/unsubscribe')
        return
      }
      setError(response.status === 429 ? 'Too many requests. Please try again later.' : 'Unable to complete your request. Please try again.')
    } catch {
      setError('Unable to complete your request. Please try again.')
    } finally {
      setBusy(false)
    }
  }

  if (!ready) {
    return <WithdrawalCard title="Promotional email"><p>Loading…</p></WithdrawalCard>
  }
  if (!token && !done) {
    return (
      <WithdrawalCard title="Link unavailable">
        <p className="mt-2">Open the link from your promotional email to continue.</p>
      </WithdrawalCard>
    )
  }
  if (done) {
    return (
      <WithdrawalCard title="Promotional email">
        <Alert ref={successRef} tabIndex={-1} role="status" variant="success" className="mt-4 outline-none">
          <span>{genericSuccess}</span>
        </Alert>
      </WithdrawalCard>
    )
  }
  return (
    <WithdrawalCard title="Withdraw promotional email permission">
      <p className="mt-2">Purpose: promotional email.</p>
      <p className="mt-2">Confirm that you want to withdraw permission to receive promotional email at the address this link was sent to.</p>
      <p className="mt-2">This withdraws only the current promotional email permission. A later permission grant is not affected.</p>
      {error ? (
        <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="mt-4 outline-none">
          <span>{error}</span>
        </Alert>
      ) : null}
      <form className="mt-4" onSubmit={submit} aria-busy={busy}>
        <Button type="submit" className="min-h-11 w-full sm:w-auto" disabled={busy}>
          {busy ? 'Withdrawing…' : 'Withdraw promotional email permission'}
        </Button>
      </form>
    </WithdrawalCard>
  )
}
