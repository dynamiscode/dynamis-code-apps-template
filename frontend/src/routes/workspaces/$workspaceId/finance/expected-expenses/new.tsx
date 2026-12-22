import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, defer, useNavigate } from '@tanstack/react-router'
import { submitExpectedExpense, loadExpectedExpenses, type ExpectedExpenseReview } from '../../../../../server/finance-expected-expenses'
import { loadSupplierList } from '../../../../../server/finance-suppliers'
import { loadFinanceList } from '../../../../../server/finance-accounts'
import { throwSignedOut, goToLogin } from '../../../../../lib/auth-redirects'
import { normalizeDeferredRedirect } from '../../../../../lib/deferred-redirect'
import { DeferredSection } from '../../../../../components/DeferredSection'
import { Button } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { controlClass, focusRingClass } from '../../../../../components/ui/class-names'
import { InternalLink as Link } from '../-internal-link'

function loadExpectedExpenseOptions(workspaceId: number, returnTo: string) {
 return Promise.all([
  loadSupplierList({ data: { workspaceId, archived: false } }),
  loadFinanceList({ data: { workspaceId, archived: false } }),
 ]).then(([suppliers, accounts]) => {
  if (suppliers.status === 'signed-out' || accounts.status === 'signed-out') throwSignedOut({ returnTo })
  return {
   suppliers: suppliers.status === 'ok' ? suppliers.data.suppliers : [],
   currencies: accounts.status === 'ok' ? accounts.data.currencies : [],
  }
 })
}

export const Route = createFileRoute('/workspaces/$workspaceId/finance/expected-expenses/new')({
 loader: async ({ params }) => {
  const workspaceId = Number(params.workspaceId)
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
  const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/expected-expenses/new`
  const result = await loadExpectedExpenses({ data: { workspaceId } })
  if (result.status === 'signed-out') throwSignedOut({ returnTo })
  if (result.status !== 'ok') return result
  return { ...result, options: defer(normalizeDeferredRedirect(loadExpectedExpenseOptions(workspaceId, returnTo))) }
 },
 component: Page,
})
function Page() {
 const result = Route.useLoaderData(); const { workspaceId } = Route.useParams(); const navigate = useNavigate(); const back = `/workspaces/${encodeURIComponent(workspaceId)}/finance/expected-expenses`
 const es = result.status === 'ok' && result.data.locale === 'es'
 const t = (en: string, spanish: string) => es ? spanish : en
 const [values, setValues] = useState<Record<string, string>>({ supplierId: '', concept: '', amount: '', currency: '', dueOn: '' })
 const [phase, setPhase] = useState<'form' | 'review'>('form')
 const [review, setReview] = useState<ExpectedExpenseReview | null>(null)
 const [unknown, setUnknown] = useState<{ message: string; details: { label: string; value: string }[] } | null>(null)
 const [error, setError] = useState<{ message: string; focus?: string } | null>(null)
 const [busy, setBusy] = useState(false)
 const alertRef = useRef<HTMLDivElement>(null)
 useEffect(() => { if (error) { if (error.focus === 'dueOn') document.getElementById('dueOn')?.focus(); else alertRef.current?.focus() } else if (unknown) alertRef.current?.focus() }, [error, unknown])
 if (result.status !== 'ok' || !result.data.canCreate || !result.csrf) return <div><h1>Expected expense unavailable</h1><Link href={back}>Back to expected expenses</Link></div>
 const csrf = result.csrf ?? ''
 const returnTo = `/workspaces/${encodeURIComponent(workspaceId)}/finance/expected-expenses/new`
 const submit = async (step: 'review' | 'confirm', event?: FormEvent) => {
  event?.preventDefault()
  if (busy) return
  setError(null); setUnknown(null); setBusy(true)
  try {
   const outcome = await submitExpectedExpense({ data: { workspaceId: Number(workspaceId), csrf, locale: es ? 'es' : 'en', step, operationKey: result.operationKey, values } })
   if (outcome.status === 'saved') {
    void navigate({ to: '/workspaces/$workspaceId/finance/expected-expenses/$expenseId', params: { workspaceId, expenseId: outcome.id }, search: { saved: '1' } })
   } else if (outcome.status === 'review') {
    setValues(outcome.values); setReview(outcome.review); setPhase('review')
   } else if (outcome.status === 'edit') {
    setValues(outcome.values); setPhase('form'); setError({ message: outcome.message, focus: outcome.focus })
   } else if (outcome.status === 'unknown') {
    setValues(outcome.values); setUnknown({ message: outcome.message, details: outcome.details })
   } else if (outcome.status === 'signed-out') {
    goToLogin(returnTo)
   } else {
    setPhase('form'); setError({ message: outcome.message })
   }
  } catch {
   if (step === 'confirm') setUnknown({ message: t('The result is unknown. Retry the same request to avoid duplication.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.'), details: [] })
   else setError({ message: t('Review is unavailable. Your draft is retained.', 'La revisión no está disponible. Se conserva el borrador.') })
  } finally { setBusy(false) }
 }
 const setValue = (key: string, value: string) => setValues(previous => ({ ...previous, [key]: value }))
 if (unknown) return <div className="max-w-xl space-y-6"><Link href={back}>{t('Back to expected expenses', 'Volver a gastos previstos')}</Link><h1>{t('Result unknown', 'Resultado desconocido')}</h1>
  <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{unknown.message}</div>
  {unknown.details.length > 0 && <dl className="grid gap-3 break-words">{unknown.details.map(row => <div key={row.label}><dt className="font-medium">{row.label}</dt><dd>{row.value}</dd></div>)}</dl>}
  <div className="flex flex-wrap gap-3"><Button className="min-h-11" type="button" disabled={busy} onClick={() => { void submit('confirm') }}>{t('Retry the same request', 'Reintentar la misma solicitud')}</Button><Link className="min-h-11 py-2 underline underline-offset-4" href={back}>{t('Return', 'Volver')}</Link></div>
 </div>
 if (phase === 'review' && review) return <div className="max-w-xl space-y-6"><Link href={back}>{t('Back to expected expenses', 'Volver a gastos previstos')}</Link><h1>{t('Review before confirming', 'Revisa antes de confirmar')}</h1>
  <p>{review.explanation}</p>
  {error && <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error.message}</div>}
  <dl className="grid gap-3 break-words">{review.details.map(row => <div key={row.label}><dt className="font-medium">{row.label}</dt><dd>{row.value}</dd></div>)}</dl>
  <div className="flex flex-wrap gap-3"><Button className="min-h-11" type="button" disabled={busy} onClick={() => { void submit('confirm') }}>{t('Confirm', 'Confirmar')}</Button><Button className="min-h-11" type="button" variant="outline" disabled={busy} onClick={() => { setReview(null); setPhase('form'); setError(null) }}>{t('Edit draft', 'Editar borrador')}</Button></div>
 </div>
 return <div className="max-w-xl space-y-6"><Link href={back}>{t('Back to expected expenses', 'Volver a gastos previstos')}</Link><h1>{t('Plan an expense', 'Prever un gasto')}</h1><p>{t('Planning does not recognize an expense or create a payable.', 'La previsión no reconoce un gasto ni crea una cuenta por pagar.')}</p>
  {error && <h2 className="text-lg font-semibold">{t('Review your draft', 'Revisa el borrador')}</h2>}
  {error && <div ref={alertRef} tabIndex={-1} role="alert" id="expense-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error.message}</div>}
  <DeferredSection promise={result.options} retry={() => loadExpectedExpenseOptions(Number(workspaceId), returnTo)} loadingLabel={t('Loading supplier and currency options…', 'Cargando proveedores y monedas…')} errorMessage={t('Supplier and currency options could not be loaded.', 'No se pudieron cargar los proveedores y monedas.')} retryLabel={t('Try again', 'Volver a intentar')}>
   {({ suppliers, currencies }) => <form className="space-y-4" onSubmit={event => { void submit('review', event) }}>
    <div><label htmlFor="supplierId">{t('Supplier', 'Proveedor')}</label><select id="supplierId" name="supplierId" className={`min-h-10 w-full pointer-coarse:min-h-11 ${controlClass} ${focusRingClass}`} required aria-describedby={error ? 'expense-error' : undefined} value={values.supplierId} onChange={event => setValue('supplierId', event.target.value)}><option value="">{t('Select supplier', 'Selecciona proveedor')}</option>{suppliers.map(s => <option key={s.id} value={s.id}>{s.name}</option>)}</select></div>
    <div><label htmlFor="concept">{t('Concept', 'Concepto')}</label><Input id="concept" name="concept" required aria-describedby={error ? 'expense-error' : undefined} value={values.concept} onChange={event => setValue('concept', event.target.value)} /></div>
    <div><label htmlFor="amount">{t('Expected amount', 'Importe previsto')}</label><Input id="amount" name="amount" inputMode="decimal" required aria-describedby={error ? 'expense-error' : undefined} value={values.amount} onChange={event => setValue('amount', event.target.value)} /></div>
    <div><label htmlFor="currency">{t('Currency', 'Moneda')}</label><select id="currency" name="currency" className={`min-h-10 w-full pointer-coarse:min-h-11 ${controlClass} ${focusRingClass}`} required aria-describedby={error ? 'expense-error' : undefined} value={values.currency} onChange={event => setValue('currency', event.target.value)}><option value="">{t('Select currency', 'Selecciona moneda')}</option>{currencies.map(c => <option key={c.Code} value={c.Code}>{c.Code}</option>)}</select></div>
    <div><label htmlFor="dueOn">{t('Expected due date', 'Vencimiento previsto')}</label><Input id="dueOn" name="dueOn" type="date" required aria-invalid={error?.focus === 'dueOn' ? true : undefined} aria-describedby={error ? 'expense-error' : undefined} value={values.dueOn} onChange={event => setValue('dueOn', event.target.value)} /></div>
    <Button className="min-h-11" type="submit" disabled={busy}>{error ? t('Review', 'Revisar') : t('Review forecast', 'Revisar previsión')}</Button>
   </form>}
  </DeferredSection></div>
}
