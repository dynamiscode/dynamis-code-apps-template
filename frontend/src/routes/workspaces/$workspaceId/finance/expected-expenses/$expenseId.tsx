import { ReviewActions, ReviewDetails } from '../../../../../components/TaskReview'
import { formatTime, useLocale } from '../../../../../lib/locale'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { z } from 'zod'
import { submitExpectedExpense, loadExpectedExpense, type ExpectedExpenseReview } from '../../../../../server/finance-expected-expenses'
import { loadExpenseCategories } from '../../../../../server/expense-categories'
import { loadSupplierDetail } from '../../../../../server/finance-suppliers'
import { throwSignedOut, goToLogin } from '../../../../../lib/auth-redirects'
import { Button } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { controlClass, focusRingClass } from '../../../../../components/ui/class-names'
import { InternalLink as Link } from '../-internal-link'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/expected-expenses/$expenseId')({
 validateSearch: z.object({ saved: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined) }),
 loader: async ({ params }) => {
  const workspaceId = Number(params.workspaceId)
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
  const result = await loadExpectedExpense({ data: { workspaceId, id: params.expenseId } })
  if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/expected-expenses/${encodeURIComponent(params.expenseId)}` })
  if (result.status !== 'ok') return result
  const [supplier, options] = await Promise.all([
   loadSupplierDetail({ data: { workspaceId, supplierId: result.data.expectedExpense.supplierId } }),
   result.data.canConvert ? loadExpenseCategories({ data: { workspaceId } }) : null,
  ])
  if (options?.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${workspaceId}/finance/expected-expenses/${encodeURIComponent(params.expenseId)}` })
  const access = options?.status === 'ok' && options.context.canRead ? options.context : null
  return {
   ...result, supplier: supplier.status === 'ok' ? supplier.data.supplier.name : result.data.expectedExpense.supplierId,
   categories: access?.categories.filter(category => !category.archived) ?? [],
   canCreateCategory: access?.canCreate ?? false,
  }
 },
 component: Page,
})
function Page() {
 const pageLocale = useLocale()
 const result = Route.useLoaderData(); const { workspaceId, expenseId } = Route.useParams(); const navigate = useNavigate(); const search = Route.useSearch()
 const back = `/workspaces/${encodeURIComponent(workspaceId)}/finance/expected-expenses`
 const es = result.status === 'ok' && pageLocale === 'es'
 const t = (en: string, spanish: string) => es ? spanish : en
 const expense = result.status === 'ok' ? result.data.expectedExpense : null
 const [values, setValues] = useState<Record<string, string>>({ amount: expense?.amount ?? '', currency: expense?.currency ?? '', effectiveOn: '', dueOn: expense?.dueOn ?? '', documentNumber: '', categoryId: '', classification: 'fixed', reason: '' })
 const [phase, setPhase] = useState<'summary' | 'form' | 'review'>('summary')
 const [review, setReview] = useState<ExpectedExpenseReview | null>(null)
 const [unknown, setUnknown] = useState<{ message: string; details: { label: string; value: string }[] } | null>(null)
 const [error, setError] = useState<{ message: string; focus?: string } | null>(null)
 const [busy, setBusy] = useState(false)
 const alertRef = useRef<HTMLDivElement>(null)
 useEffect(() => { if (error) { if (error.focus === 'dueOn') document.getElementById('dueOn')?.focus(); else alertRef.current?.focus() } else if (unknown) alertRef.current?.focus() }, [error, unknown])
 if (result.status !== 'ok' || !expense) return <div><h1>Expected expense unavailable</h1><p>You cannot view this forecast, or it does not exist.</p><Link href={back}>Back to expected expenses</Link></div>
 const { locale } = result.data
 const isSpanish = locale === 'es'
 const csrf = result.csrf ?? ''
 const returnTo = `/workspaces/${encodeURIComponent(workspaceId)}/finance/expected-expenses/${encodeURIComponent(expenseId)}`
 const submit = async (step: 'review' | 'confirm', event?: FormEvent) => {
  event?.preventDefault()
  if (busy) return
  setError(null); setUnknown(null); setBusy(true)
  try {
   const outcome = await submitExpectedExpense({ data: { workspaceId: Number(workspaceId), id: expenseId, csrf, locale: isSpanish ? 'es' : 'en', step, operationKey: result.operationKey, values } })
   if (outcome.status === 'saved') {
    void navigate({ to: '/workspaces/$workspaceId/finance/payables/$payableId', params: { workspaceId, payableId: outcome.id }, search: { saved: '1' } })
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
 const canConvert = result.data.canConvert && !expense.payableId && Boolean(result.csrf)
 return <div className="max-w-2xl space-y-6"><Link href={back}>{t('Back to expected expenses', 'Volver a gastos previstos')}</Link><h1>{expense.concept}</h1>{search.saved === '1' && <p role="status">{t('Forecast saved.', 'Previsión guardada.')}</p>}<dl><dt>{t('Supplier', 'Proveedor')}</dt><dd>{result.supplier}</dd><dt>{t('Expected amount', 'Importe previsto')}</dt><dd>{expense.amount} {expense.currency}</dd><dt>{t('Expected due date', 'Vencimiento previsto')}</dt><dd>{expense.dueOn}</dd><dt>{t('Status', 'Estado')}</dt><dd>{expense.status === 'converted' ? t('Converted', 'Convertido') : t('Expected', 'Previsto')}</dd><dt>{t('Created', 'Creado')}</dt><dd><time dateTime={expense.createdAt}>{formatTime(pageLocale, expense.createdAt)}</time></dd></dl>
  {expense.payableId ? <p><Link href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/payables/${encodeURIComponent(expense.payableId)}`}>{t('View supplier bill', 'Ver factura del proveedor')}</Link></p> : <p>{t('This forecast has not recognized an expense or created a payable.', 'Esta previsión no ha reconocido un gasto ni creado una cuenta por pagar.')}</p>}
  {canConvert && phase === 'summary' && (result.categories.length > 0
   ? <Button type="button" onClick={() => setPhase('form')}>{t('Convert to bill','Convertir en factura')}</Button>
   : <section className="space-y-3">
    <h2 className="font-semibold">{t('Convert to bill', 'Convertir en factura')}</h2>
    <p>{result.canCreateCategory
     ? t('Create an expense category, then return here to check for it.', 'Crea una categoría de gasto y vuelve aquí para comprobar que esté disponible.')
     : t('Ask a workspace administrator to make an expense category available for this bill.', 'Pide a un administrador del espacio de trabajo que habilite una categoría de gasto para esta factura.')}</p>
    <div className="flex flex-wrap gap-3">
     {result.canCreateCategory && <a className="inline-flex min-h-11 items-center underline" href={`/workspaces/${encodeURIComponent(workspaceId)}/settings/transactions/categories`} target="_blank" rel="noopener">{t('Manage expense categories (new tab)', 'Administrar categorías de gastos (otra pestaña)')}</a>}
     <Button type="button" variant="outline" onClick={() => window.location.replace(returnTo)}>{t('Check categories', 'Comprobar categorías')}</Button>
    </div>
   </section>)}
  {canConvert && unknown && <section className="space-y-4"><h2>{t('Convert to supplier bill', 'Convertir en factura de proveedor')}</h2><h3>{t('Result unknown', 'Resultado desconocido')}</h3>
   <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{t('Verify the forecast before continuing. Nothing will be resubmitted.', 'Verifica la previsión antes de continuar. No se reenviará la operación.')}</div>
   {unknown.details.length > 0 && <dl className="grid gap-3 break-words">{unknown.details.map(row => <div key={row.label}><dt className="font-medium">{row.label}</dt><dd>{row.value}</dd></div>)}</dl>}
   <Button type="button" onClick={() => window.location.assign(returnTo)}>{t('Check forecast','Verificar previsión')}</Button>
  </section>}
  {canConvert && !unknown && phase === 'review' && review && <section className="space-y-4"><h2>{t('Review before confirming', 'Revisa antes de confirmar')}</h2>
   <p>{review.explanation}</p>
   <p>{t('Estimate','Estimación')} · {expense.amount} {expense.currency} ({expense.dueOn}) → {t('Actual bill','Factura real')} · {values.amount} {values.currency} ({values.dueOn})</p>
   {error && <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error.message}</div>}
   <ReviewDetails rows={review.details} />
   <ReviewActions busy={busy} confirmLabel={t('Confirm', 'Confirmar')} editLabel={t('Edit draft', 'Editar borrador')} onConfirm={() => void submit('confirm')} onEdit={() => { setReview(null); setPhase('form'); setError(null) }} />
  </section>}
  {canConvert && !unknown && phase === 'form' && <section className="space-y-4"><h2>{t('Convert to supplier bill', 'Convertir en factura de proveedor')}</h2><p>{t('Review actual bill details before recognition. No payment is recorded.', 'Revisa los datos reales de la factura antes de reconocerla. No se registra ningún pago.')}</p>
   {error && <h3 className="text-lg font-semibold">{t('Review your draft', 'Revisa el borrador')}</h3>}
   {error && <div ref={alertRef} tabIndex={-1} role="alert" id="expense-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error.message}</div>}
   <form className="space-y-4" onSubmit={event => { void submit('review', event) }}>
    <div><label className="grid gap-1 font-medium" htmlFor="amount">{t('Actual amount', 'Importe real')}</label><Input id="amount" name="amount" inputMode="decimal" required aria-describedby={error ? 'expense-error' : undefined} value={values.amount} onChange={event => setValue('amount', event.target.value)} /></div>
    <div><label className="grid gap-1 font-medium" htmlFor="currency">{t('Currency', 'Moneda')}</label><Input id="currency" name="currency" required aria-describedby={error ? 'expense-error' : undefined} value={values.currency} onChange={event => setValue('currency', event.target.value)} /></div>
    <div><label className="grid gap-1 font-medium" htmlFor="effectiveOn">{t('Issue date', 'Fecha de emisión')}</label><Input id="effectiveOn" name="effectiveOn" type="date" required aria-describedby={error ? 'expense-error' : undefined} value={values.effectiveOn} onChange={event => setValue('effectiveOn', event.target.value)} /></div>
    <div><label className="grid gap-1 font-medium" htmlFor="dueOn">{t('Due date', 'Vencimiento')}</label><Input id="dueOn" name="dueOn" type="date" required aria-invalid={error?.focus === 'dueOn' ? true : undefined} aria-describedby={error ? 'expense-error' : undefined} value={values.dueOn} onChange={event => setValue('dueOn', event.target.value)} /></div>
    <div><label className="grid gap-1 font-medium" htmlFor="documentNumber">{t('Document number', 'Número de documento')}</label><Input id="documentNumber" name="documentNumber" required aria-describedby={error ? 'expense-error' : undefined} value={values.documentNumber} onChange={event => setValue('documentNumber', event.target.value)} /></div>
    <div><label className="grid gap-1 font-medium" htmlFor="categoryId">{t('Expense category', 'Categoría de gasto')}</label><select id="categoryId" name="categoryId" className={`min-h-10 w-full pointer-coarse:min-h-11 ${controlClass} ${focusRingClass}`} required aria-describedby={error ? 'expense-error' : undefined} value={values.categoryId} onChange={event => setValue('categoryId', event.target.value)}><option value="">{t('Select category', 'Selecciona categoría')}</option>{result.categories.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}</select></div>
    <div><label className="grid gap-1 font-medium" htmlFor="classification">{t('Classification', 'Clasificación')}</label><select id="classification" name="classification" className={`min-h-10 w-full pointer-coarse:min-h-11 ${controlClass} ${focusRingClass}`} value={values.classification} onChange={event => setValue('classification', event.target.value)}><option value="fixed">{t('Fixed', 'Fijo')}</option><option value="variable">{t('Variable', 'Variable')}</option></select></div>
    <div><label className="grid gap-1 font-medium" htmlFor="reason">{t('Reason for backdating', 'Motivo de fecha anterior')}</label><Input id="reason" name="reason" aria-describedby={error ? 'expense-error' : undefined} value={values.reason} onChange={event => setValue('reason', event.target.value)} /></div>
    <Button className="min-h-11" type="submit" disabled={busy}>{error ? t('Review', 'Revisar') : t('Review conversion', 'Revisar conversión')}</Button>
    <Button type="button" variant="outline" disabled={busy} onClick={() => setPhase('summary')}>{t('Back to forecast','Volver a la previsión')}</Button>
   </form>
  </section>}
 </div>
}
