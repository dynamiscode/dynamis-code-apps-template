import { useLocale } from '../lib/locale'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { acceptCustomerGrant, loadCustomerGrantPage, reviewCustomerGrant } from '../server/customer-grant'

export const Route = createFileRoute('/customer-grants')({
  loader: () => loadCustomerGrantPage(),
  head: () => ({ meta: [{ title: 'Customer access' }] }),
  component: CustomerGrantPage,
})

function CustomerGrantPage() {
  const es = useLocale() === 'es'
  const failure = es ? 'Revisa los datos e inténtalo de nuevo o solicita otra invitación.' : 'Check your details and try again or request a new invitation.'
  const { signedIn, csrf } = Route.useLoaderData()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [review, setReview] = useState<{ workspaceName: string; clientName: string; email: string; code: string } | null>(null)
  const [result, setResult] = useState<'accepted' | 'unknown' | null>(null)
  const headingRef = useRef<HTMLHeadingElement>(null)
  useEffect(() => { headingRef.current?.focus() }, [review, result])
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
      setError(failure)
    } catch {
      setError(failure)
    } finally { setBusy(false) }
  }
  async function onAccept() {
    if (!review || busy) return
    setError(null)
    setBusy(true)
    try {
      const outcome = await acceptCustomerGrant({ data: { csrf, code: review.code } })
      if (outcome.status >= 200 && outcome.status < 300) setResult('accepted')
      else if (outcome.status >= 500) setResult('unknown')
      else { setError(failure); return }
    } catch {
      setResult('unknown')
    } finally { setBusy(false) }
    setReview(null)
  }
  return <main className="mx-auto w-full max-w-xl px-4 py-8">
    <h1 className="text-2xl font-bold">{es ? 'Acceso de cliente' : 'Customer access'}</h1>
    {!review && !result && <p className="mt-3">{es ? 'Inicia sesión y verifica el correo invitado. Luego introduce el código que te entregó el equipo.' : 'Sign in and verify the invited email address. Then enter the code provided by staff.'}</p>}
    {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="mt-4 text-destructive">{error}</p> : null}
    {result ? <div className="mt-6 space-y-3" role="status">
      <h2 ref={headingRef} tabIndex={-1} className="text-xl font-semibold">{result === 'accepted'
        ? (es ? 'Acceso de cliente aceptado' : 'Customer access accepted')
        : (es ? 'No pudimos confirmar el acceso' : 'We couldn’t confirm access')}</h2>
      {result === 'accepted'
        ? <p>{es ? 'Solo puedes acceder a tu ficha.' : 'Access is limited to your linked client record.'}</p>
        : <p>{es ? 'Es posible que ya tengas acceso. Revisa el espacio de trabajo de la invitación en Mis reservas. Si tienes dudas, consulta al personal antes de volver a usar el código.' : 'You may already have access. Check the invited workspace in My bookings. If you’re unsure, contact staff before using the code again.'}</p>}
      <p><a className="inline-flex min-h-11 items-center rounded-md bg-primary px-4 font-semibold text-primary-foreground" href="/my-bookings">{es ? 'Mis reservas' : 'My bookings'}</a></p>
      <p><a className="inline-flex min-h-11 items-center underline underline-offset-4" href="/">{es ? 'Inicio' : 'Home'}</a></p>
    </div> : review ? <section className="mt-6 space-y-4" aria-labelledby="customer-grant-review-heading">
      <h2 ref={headingRef} tabIndex={-1} id="customer-grant-review-heading" className="text-xl font-semibold">{es ? 'Revisar acceso de cliente' : 'Review customer access'}</h2>
      <p>{es ? 'Revisa estos datos antes de aceptar.' : 'Review the details before accepting.'}</p>
      <dl className="grid gap-2 border-y border-border py-4 wrap-anywhere sm:grid-cols-2 [&_dt]:text-muted-foreground [&_dd]:font-semibold"><dt>{es ? 'Espacio de trabajo' : 'Workspace'}</dt><dd>{review.workspaceName}</dd><dt>{es ? 'Cliente' : 'Client'}</dt><dd>{review.clientName}</dd><dt>{es ? 'Correo verificado' : 'Verified email'}</dt><dd>{review.email}</dd></dl>
      <p>{es ? 'Solo tendrás acceso a tu ficha de cliente. La invitación no concede permisos del personal.' : 'Access is limited to your linked client record. This invitation grants no staff permissions.'}</p>
      <div className="flex flex-wrap items-center gap-4">
        <button type="button" disabled={busy} onClick={() => void onAccept()} className="min-h-11 rounded-md bg-primary px-4 font-semibold text-primary-foreground">{busy ? (es ? 'Guardando…' : 'Saving…') : (es ? 'Aceptar acceso de cliente' : 'Accept customer access')}</button>
        <button type="button" disabled={busy} onClick={() => { setReview(null); setError(null) }} className="min-h-11 underline underline-offset-4">{es ? 'Cancelar' : 'Cancel'}</button>
      </div>
    </section> : signedIn ? <form method="post" className="mt-6 flex flex-col items-start gap-3" noValidate onSubmit={(event) => void onReview(event)}>
      <label htmlFor="invitation-code">{es ? 'Código de invitación' : 'Invitation code'}</label>
      <input id="invitation-code" autoFocus readOnly={busy} name="code" autoCapitalize="none" spellCheck={false} autoComplete="off" required className="min-h-11 w-full rounded-md border border-input bg-background px-3" />
      <button type="submit" disabled={busy} className="min-h-11 rounded-md bg-primary px-4 font-semibold text-primary-foreground">{busy ? (es ? 'Revisando…' : 'Reviewing…') : (es ? 'Revisar invitación' : 'Review invitation')}</button>
    </form> : <p className="mt-6"><a className="underline" href="/login?return_to=%2Fcustomer-grants">{es ? 'Inicia sesión para continuar' : 'Sign in to continue'}</a></p>}
  </main>
}
