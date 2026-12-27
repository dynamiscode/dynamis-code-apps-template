import { ReviewDetails } from '../../../../../components/TaskReview'
import { useEffect, useMemo, useRef, useState, type FormEvent, type ReactNode, type RefObject } from 'react'
import { createFileRoute, defer } from '@tanstack/react-router'
import { z } from 'zod'
import { submitPayable, loadPayable, loadPayableOptions, type CardPurchase, type CardPurchaseCredit, type Payable, type PayableAction, type PayableDetail, type PayableDetailRow, type PayableReview } from '../../../../../server/finance-payables'
import { loadFinanceList } from '../../../../../server/finance-accounts'
import { startCardPurchase, previewCardPurchase, saveCardPurchase, type CardPurchaseDraft, type CardPurchaseReview, type CardPurchaseStartOutcome } from '../../../../../server/finance-card-payable'
import { startCardCredit, previewCardCredit, saveCardCredit, type CardCreditDraft, type CardCreditReview, type CardCreditStartOutcome } from '../../../../../server/finance-card-credit'
import { loadSupplierDetail } from '../../../../../server/finance-suppliers'
import { throwSignedOut, goToLogin } from '../../../../../lib/auth-redirects'
import { isDeferredRedirectMarker, normalizeDeferredRedirect } from '../../../../../lib/deferred-redirect'
import { Button } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { closingSearch, ClosingReturn } from '../../../../../components/finance-closing-return'
import { comparisonSearch, ComparisonReturn } from '../../../../../components/finance-comparison-return'
import { FinanceEvidence } from '../../../../../components/FinanceEvidence'
import { obligationsSearch, ObligationsReturn } from '../../../../../components/finance-obligations-return'
import { useLocale } from '../../../../../lib/locale'
import { DeferredSection } from '../../../../../components/DeferredSection'
import { controlClass, focusRingClass } from '../../../../../components/ui/class-names'
import { InternalLink as Link } from '../-internal-link'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/payables/$payableId')({
  validateSearch: z.object({ ...closingSearch,  ...comparisonSearch, ...obligationsSearch, filter: z.enum(['open','paid','canceled','all']).optional().catch(undefined), saved: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined), positionAsOf: z.string().optional().catch(undefined) }),
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/payables/${encodeURIComponent(params.payableId)}`
    const result = await loadPayable({ data: { workspaceId, id: params.payableId } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo })
    if (result.status !== 'ok') return result
    return {
      ...result,
      accounts: defer(normalizeDeferredRedirect(loadPayableAccounts(workspaceId, returnTo))),
      supplier: defer(normalizeDeferredRedirect(loadPayableSupplier(workspaceId, result.data.payable.supplierId, returnTo))),
      options: defer(normalizeDeferredRedirect(loadPayableOptions({ data: { workspaceId } }))),
    }
  },
  component: Page,
})
type AccountOption = { id: string; name: string; balance: string; currency: string }
type CategoryOption = { id: string; name: string }
type MethodOption = { id: string; name: string }
type PaymentOptions = { categories: CategoryOption[]; methods: MethodOption[] }
type PaymentData = { accounts: AccountOption[]; options: PaymentOptions }
type LoaderOk = { status: 'ok'; data: PayableDetail; csrf: string | null; operationKey: string; accounts: Promise<AccountOption[]>; supplier: Promise<string>; options: Promise<PaymentOptions> }
type SearchState = { saved?: string; positionAsOf?: string; obligationsCutoff?: string }
type SavedSearch = { positionAsOf?: string; obligationsCutoff?: string }

function loadPayableSupplier(workspaceId: number, supplierId: string, returnTo: string): Promise<string> {
  return loadSupplierDetail({ data: { workspaceId, supplierId } }).then(supplier => {
    if (supplier.status === 'signed-out') throwSignedOut({ returnTo })
    return supplier.status === 'ok' ? supplier.data.supplier.name : ''
  })
}

function loadPayableAccounts(workspaceId: number, returnTo: string): Promise<AccountOption[]> {
  return loadFinanceList({ data: { workspaceId, archived: false } }).then(accounts => {
    if (accounts.status === 'signed-out') throwSignedOut({ returnTo })
    return accounts.status === 'ok' ? accounts.data.accounts : []
  })
}

export function combinePayment([accounts, options]: [AccountOption[], PaymentOptions]): PaymentData {
  if (isDeferredRedirectMarker(accounts)) return accounts as unknown as PaymentData
  if (isDeferredRedirectMarker(options)) return options as unknown as PaymentData
  return { accounts, options }
}

function Page() {
  const result = Route.useLoaderData()
  const { workspaceId, payableId } = Route.useParams()
  const search = Route.useSearch()
  const pageLocale = useLocale()
  const back = `/workspaces/${encodeURIComponent(workspaceId)}/finance/payables`
  const closingBack = <><ClosingReturn workspaceId={workspaceId} search={search} locale={pageLocale}/><ComparisonReturn workspaceId={workspaceId} search={search} locale={pageLocale}/></>
  if (result.status !== 'ok') return <div><h1>{pageLocale === 'es' ? 'Factura no disponible' : 'Bill unavailable'}</h1><p>{pageLocale === 'es' ? 'No puedes ver esta factura o no existe.' : 'You cannot view this bill, or it does not exist.'}</p><Link href={back}>{pageLocale === 'es' ? 'Volver a cuentas por pagar' : 'Back to payables'}</Link>{closingBack}<ObligationsReturn workspaceId={workspaceId} search={{ obligationsCutoff: search.obligationsCutoff }} locale={pageLocale}/></div>
  return <PayableContent result={result} workspaceId={workspaceId} payableId={payableId} search={search} pageLocale={pageLocale} back={search.filter ? `${back}?filter=${search.filter}` : back} closingBack={closingBack} />
}

function PayableContent({ result, workspaceId, payableId, search, pageLocale, back, closingBack }: { result: LoaderOk; workspaceId: string; payableId: string; search: SearchState; pageLocale: string; back: string; closingBack: ReactNode }) {
  const { payable, payments } = result.data
  const locale = pageLocale
  const es = locale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const originalBill = result.data.revisions.find(revision => revision.revision === 1)
  const status: Record<string, string> = { open: t('Open','Abierta'), due: t('Due','Vence hoy'), overdue: t('Overdue','Vencida'), partial: t('Partially paid','Pago parcial'), paid: t('Paid','Pagada'), canceled: t('Canceled','Cancelada') }
  const positionQuery = search.positionAsOf ? `?${new URLSearchParams({ positionAsOf: search.positionAsOf })}` : ''
  const accountHref = (accountId: string, movementId?: string) => `/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts/${encodeURIComponent(accountId)}${positionQuery}${movementId ? `#movement-${encodeURIComponent(movementId)}` : ''}`
  const savedSearch: SavedSearch = { positionAsOf: search.positionAsOf, obligationsCutoff: search.obligationsCutoff }
  const csrf = result.csrf ?? ''
  const returnTo = `/workspaces/${encodeURIComponent(workspaceId)}/finance/payables/${encodeURIComponent(payableId)}`
  const paymentPromise = useMemo(() => Promise.all([result.accounts, result.options]).then(combinePayment), [result.accounts, result.options])
  return <div className="max-w-2xl space-y-6"><Link href={back}>{t('Back to payables','Volver a cuentas por pagar')}</Link>{closingBack}<ObligationsReturn workspaceId={workspaceId} search={{ obligationsCutoff: search.obligationsCutoff }} locale={pageLocale}/>{search.positionAsOf && <p><Link href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/position?asOf=${encodeURIComponent(search.positionAsOf)}`}>{t('Back to financial position','Volver a la posición financiera')}</Link></p>}<h1 className="text-2xl font-bold">{t('Supplier bill','Factura del proveedor')}</h1>{search.saved === '1' && <p role="status">{t('Saved.','Guardado.')}</p>}<dl><dt>{t('Supplier','Proveedor')}</dt><dd><DeferredSection promise={result.supplier} retry={() => loadPayableSupplier(Number(workspaceId), payable.supplierId, returnTo)} loadingLabel={t('Loading supplier…','Cargando proveedor…')} errorMessage={t('Supplier name could not be loaded.','No se pudo cargar el proveedor.')} retryLabel={t('Try again','Volver a intentar')} fallback={<span role="status" aria-busy="true">{t('Loading supplier…','Cargando proveedor…')}</span>}>{(supplier) => supplier}</DeferredSection></dd>{payable.documentNumber && <><dt>{t('Document number','Número de documento')}</dt><dd>{payable.documentNumber}</dd></>}<dt>{t('Effective date','Fecha efectiva')}</dt><dd>{payable.effectiveOn}</dd><dt>{t('Due date','Vencimiento')}</dt><dd>{payable.dueOn}</dd><dt>{t('Amount','Importe')}</dt><dd>{payable.amount} {payable.currency}</dd><dt>{t('Amount due','Importe pendiente')}</dt><dd>{payable.outstanding} {payable.currency}</dd><dt>{t('Status','Estado')}</dt><dd>{status[payable.status] ?? payable.status}</dd></dl><FinanceEvidence workspaceId={workspaceId} locale={locale} reference={payable.documentNumber} referenceLabel={t('Bill reference (text only)','Referencia de la factura (solo texto)')} />
    {result.data.canPay && payable.status !== 'paid' && payable.status !== 'canceled' && csrf && <DeferredSection promise={paymentPromise} retry={() => Promise.all([loadPayableAccounts(Number(workspaceId), returnTo), loadPayableOptions({ data: { workspaceId: Number(workspaceId) } })]).then(combinePayment)} loadingLabel={t('Loading payment accounts and methods…','Cargando cuentas y métodos de pago…')} errorMessage={t('Payment options could not be loaded.','No se pudieron cargar las cuentas y métodos de pago.')} retryLabel={t('Try again','Volver a intentar')}>{({ accounts, options }) => <PaymentSection workspaceId={workspaceId} payableId={payableId} payable={payable} accounts={accounts} methods={options.methods} csrf={csrf} locale={locale === 'es' ? 'es' : 'en'} operationKey={result.operationKey} savedSearch={savedSearch} />}</DeferredSection>}
    {originalBill && <section className="space-y-3"><h2 className="text-xl font-semibold">{t('Original bill','Factura original')}</h2><p>{t('For a supplier expense, this bill is the expense record. Inventory purchases are recognized separately.','Para un gasto de proveedor, esta factura es el registro del gasto. Las compras de inventario se reconocen por separado.')}</p><dl><dt>{t('Original amount','Importe original')}</dt><dd>{originalBill.amount}</dd><dt>{t('Original effective date','Fecha efectiva original')}</dt><dd>{originalBill.effectiveOn}</dd></dl></section>}
    <section className="space-y-3"><h2 className="text-xl font-semibold">{t('Supplier credit history','Historial de créditos del proveedor')}</h2>{result.data.credits.length === 0 ? <p>{t('No supplier credits recorded.','No hay créditos del proveedor registrados.')}</p> : <ul className="space-y-4 break-words">{result.data.credits.map(credit => <li key={credit.id}><p>{credit.reference} · {credit.amount} {credit.currency} · {credit.effectiveOn} · {credit.status === 'pending_review' ? t('Pending review','Pendiente de revisión') : t('Applied','Aplicado')} {credit.corrected && `· ${t('Corrected','Corregido')}`}</p><p>{t('Recorded','Registrado')}: {credit.createdAt}</p>{credit.corrected && <p>{t('Correction date','Fecha de corrección')}: {credit.correctionOn} · {t('Reason','Motivo')}: {credit.correctionReason}</p>}{result.data.canCorrect && !credit.corrected && csrf && <CreditCorrectionForm workspaceId={workspaceId} payableId={payableId} creditId={credit.id} payable={payable} csrf={csrf} locale={locale === 'es' ? 'es' : 'en'} operationKey={result.operationKey} savedSearch={savedSearch} />}</li>)}</ul>}</section>
    {result.data.canCredit && csrf && <section className="space-y-3"><h2 className="text-xl font-semibold">{t('Supplier credit','Crédito del proveedor')}</h2><SupplierCreditFlow workspaceId={workspaceId} payableId={payableId} payable={payable} csrf={csrf} locale={locale === 'es' ? 'es' : 'en'} operationKey={result.operationKey} savedSearch={savedSearch}/></section>}
    <section className="space-y-3">
      <h2 className="text-xl font-semibold">{t('Card purchases','Compras con tarjeta')}</h2>
      {search.saved === 'credit' && <p role="status">{t('Supplier credit recorded against the card purchase.','Crédito del proveedor registrado contra la compra con tarjeta.')}</p>}
      {result.data.cardPurchases.length === 0 ? <p>{t('No card purchases recorded.','No hay compras con tarjeta registradas.')}</p> : <ul className="space-y-4 break-words">{result.data.cardPurchases.map(purchase => <CardPurchaseItem key={purchase.id} workspaceId={workspaceId} payableId={payableId} payable={payable} purchase={purchase} credits={(result.data.cardCredits ?? []).filter(credit => credit.purchaseId === purchase.id)} csrf={csrf} locale={locale === 'es' ? 'es' : 'en'} positionAsOf={search.positionAsOf} canCorrect={result.data.canCorrect} canCredit={result.data.canCredit} />)}</ul>}
    </section>
    {result.data.canCardPurchase && payable.status !== 'paid' && payable.status !== 'canceled' && csrf && <NewCardPurchaseSection workspaceId={workspaceId} payableId={payableId} payable={payable} csrf={csrf} locale={locale === 'es' ? 'es' : 'en'} positionAsOf={search.positionAsOf} />}
    <section className="space-y-3"><h2 className="text-xl font-semibold">{t('Payment history','Historial de pagos')}</h2>{payments.length === 0 ? <p>{t('No payments recorded.','No hay pagos registrados.')}</p> : <ul className="space-y-4 break-words">{payments.map(payment => <li key={payment.id}>{payment.effectiveOn}: {payment.amount} {payable.currency} · {t('Account','Cuenta')}: {payment.accountName ? <Link className="underline underline-offset-2" href={accountHref(payment.accountId, payment.movementId)}>{payment.accountName}</Link> : t('Unavailable','No disponible')}{payment.transactionId && <> · <Link className="underline underline-offset-2" href={`/workspaces/${encodeURIComponent(workspaceId)}/transactions?details=${encodeURIComponent(payment.transactionId)}`}>{t('View transaction','Ver transacción')}</Link></>} {payment.corrected && <p>{t('Corrected','Corregido')} · {payment.correctionOn} · {payment.reason} {payment.reversalId && <Link className="underline" href={accountHref(payment.accountId, payment.reversalId)}>{t('View correction','Ver corrección')}</Link>}</p>}{result.data.canCorrect && !payment.corrected && csrf && <details><summary className="cursor-pointer py-3">{t('Correct payment','Corregir pago')}</summary><PaymentCorrectionForm workspaceId={workspaceId} payableId={payableId} paymentId={payment.id} payable={payable} csrf={csrf} locale={locale === 'es' ? 'es' : 'en'} operationKey={result.operationKey} savedSearch={savedSearch} /></details>}</li>)}</ul>}</section>
    <details className="space-y-3"><summary className="cursor-pointer py-3 font-semibold">{t('Bill history','Historial de la factura')}</summary><ul className="space-y-4 break-words">{result.data.revisions.map(revision => <li key={revision.revision}>{revision.createdAt}: {t('Bill effective date','Fecha efectiva de la factura')} {revision.effectiveOn} {revision.reason} {revision.canceled && t('Canceled','Cancelada')}{revision.revision > 1 && <><p>{t('Correction effective date','Fecha efectiva de la corrección')}: {revision.correctionOn ?? t('Unknown — historical totals unavailable','Desconocida — totales históricos no disponibles')}</p>{revision.correctionOn === null && result.data.canCorrect && csrf && <ResolveCorrectionForm workspaceId={workspaceId} payableId={payableId} revisionNumber={revision.revision} payable={payable} csrf={csrf} locale={locale === 'es' ? 'es' : 'en'} operationKey={result.operationKey} savedSearch={savedSearch} />}</>}</li>)}</ul></details>
    {result.data.canCorrect && payable.status !== 'canceled' && csrf && <details className="space-y-3"><summary className="cursor-pointer py-3 font-semibold">{t('Correct or cancel bill','Corregir o cancelar factura')}</summary>
      {result.data.inventoryPurchase ? <p>{t('Review the original inventory purchase to correct this bill.', 'Revisa la compra de inventario original para corregir esta factura.')}</p> : <>
      {(payments.length > 0 || result.data.cardPurchases.length > 0 || result.data.credits.length > 0) && <p>{t('Check payments, purchases and credits first. Historical allocations can prevent cancellation or a reduction.', 'Revisa primero los pagos, compras y créditos. Los importes aplicados en el historial pueden impedir la cancelación o una reducción.')}</p>}
      <DeferredSection promise={result.options} retry={() => loadPayableOptions({ data: { workspaceId: Number(workspaceId) } })} loadingLabel={t('Loading bill correction options…','Cargando opciones de corrección…')} errorMessage={t('Bill correction options could not be loaded.','No se pudieron cargar las opciones de corrección.')} retryLabel={t('Try again','Volver a intentar')}>{(options) => <BillCorrectionSection workspaceId={workspaceId} payableId={payableId} payable={payable} categories={options.categories} csrf={csrf} locale={locale === 'es' ? 'es' : 'en'} operationKey={result.operationKey} savedSearch={savedSearch} />}</DeferredSection></>}</details>}
  </div>
}

function savedUrl(workspaceId: string, payableId: string, saved: string, positionAsOf?: string) {
  const query = new URLSearchParams()
  if (positionAsOf) query.set('positionAsOf', positionAsOf)
  query.set('saved', saved)
  return `/workspaces/${encodeURIComponent(workspaceId)}/finance/payables/${encodeURIComponent(payableId)}?${query}`
}

function actionSavedUrl(workspaceId: string, id: string, savedSearch: SavedSearch) {
  const query = new URLSearchParams({ saved: '1' })
  if (savedSearch.positionAsOf) query.set('positionAsOf', savedSearch.positionAsOf)
  if (savedSearch.obligationsCutoff) query.set('obligationsCutoff', savedSearch.obligationsCutoff)
  return `/workspaces/${encodeURIComponent(workspaceId)}/finance/payables/${encodeURIComponent(id)}?${query}`
}

type PayableActionState = {
  values: Record<string, string>
  setValue: (key: string, value: string) => void
  phase: 'form' | 'review' | 'unknown'
  setPhase: (phase: 'form' | 'review' | 'unknown') => void
  review: PayableReview | null
  setReview: (review: PayableReview | null) => void
  unknown: { message: string; details: PayableDetailRow[] } | null
  setUnknown: (unknown: { message: string; details: PayableDetailRow[] } | null) => void
  error: string | null
  setError: (error: string | null) => void
  busy: boolean
  alertRef: RefObject<HTMLDivElement | null>
  run: (step: 'review' | 'confirm') => Promise<void>
  es: boolean
}

function usePayableAction(args: { workspaceId: string; payableId: string; csrf: string; locale: 'en' | 'es'; operationKey: string; action: PayableAction; initialValues: Record<string, string>; savedSearch: SavedSearch }): PayableActionState {
  const [values, setValues] = useState<Record<string, string>>(args.initialValues)
  const [phase, setPhase] = useState<'form' | 'review' | 'unknown'>('form')
  const [review, setReview] = useState<PayableReview | null>(null)
  const [unknown, setUnknown] = useState<{ message: string; details: PayableDetailRow[] } | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const alertRef = useRef<HTMLDivElement>(null)
  const es = args.locale === 'es'
  useEffect(() => { if (error || unknown) alertRef.current?.focus() }, [error, unknown])
  const returnTo = `/workspaces/${encodeURIComponent(args.workspaceId)}/finance/payables/${encodeURIComponent(args.payableId)}${args.savedSearch.positionAsOf || args.savedSearch.obligationsCutoff ? `?${new URLSearchParams({ ...(args.savedSearch.positionAsOf ? { positionAsOf: args.savedSearch.positionAsOf } : {}), ...(args.savedSearch.obligationsCutoff ? { obligationsCutoff: args.savedSearch.obligationsCutoff } : {}) })}` : ''}`
  const run = async (step: 'review' | 'confirm') => {
    if (busy) return
    setError(null); setBusy(true)
    try {
      const outcome = await submitPayable({ data: { workspaceId: Number(args.workspaceId), id: args.payableId, csrf: args.csrf, locale: args.locale, action: args.action, step, operationKey: args.operationKey, values } })
      if (outcome.status === 'saved') {
        window.location.assign(actionSavedUrl(args.workspaceId, outcome.id, args.savedSearch))
      } else if (outcome.status === 'review') {
        setValues(outcome.values); setUnknown(null); setReview(outcome.review); setPhase('review')
      } else if (outcome.status === 'edit') {
        setValues(outcome.values); setReview(null); setUnknown(null); setPhase('form'); setError(outcome.message)
      } else if (outcome.status === 'unknown') {
        setValues(outcome.values); setReview(null); setUnknown({ message: outcome.message, details: outcome.details }); setPhase('unknown')
      } else if (outcome.status === 'signed-out') {
        goToLogin(returnTo)
      } else {
        setUnknown(null); setPhase('form'); setError(outcome.message)
      }
    } catch {
      if (step === 'confirm') {
        setUnknown({ message: es ? 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.' : 'The result is unknown. Retry the same request to avoid duplication.', details: [] }); setPhase('unknown')
      } else setError(es ? 'La revisión no está disponible. Se conserva el borrador.' : 'Review is unavailable. Your draft is retained.')
    } finally { setBusy(false) }
  }
  const setValue = (key: string, value: string) => setValues(previous => ({ ...previous, [key]: value }))
  return { values, setValue, phase, setPhase, review, setReview, unknown, setUnknown, error, setError, busy, alertRef, run, es }
}

function PayableAlert({ error, alertRef }: { error: string | null; alertRef: RefObject<HTMLDivElement | null> }) {
  if (!error) return null
  return <div ref={alertRef} tabIndex={-1} role="alert" id="payable-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>
}

function PayableReviewView({ review, error, alertRef, busy, es, onConfirm, onEdit }: { review: PayableReview; error: string | null; alertRef: RefObject<HTMLDivElement | null>; busy: boolean; es: boolean; onConfirm: () => void; onEdit: () => void }) {
  const t = (en: string, spanish: string) => es ? spanish : en
  return <div className="space-y-4">
    <h3 className="text-lg font-semibold">{t('Review before confirming', 'Revisa antes de confirmar')}</h3>
    <PayableAlert error={error} alertRef={alertRef} />
    <p>{`${t('Supplier','Proveedor')}: ${review.supplierName}. ${t('Current amount due','Importe pendiente actual')}: ${review.outstanding} ${review.currency}.`}</p>
    <ReviewDetails rows={review.details} />
    {review.accountSummary && <p>{review.accountSummary}</p>}
    {review.creditReview?.due && <p>{review.creditReview.due.label}: {review.creditReview.due.amount} {review.creditReview.due.currency}.</p>}
    {review.creditReview && <p>{review.creditReview.message}</p>}
    <p>{review.explanation}</p>
    <div className="flex flex-wrap gap-3">
      <Button className="min-h-11" type="button" name="step" value="confirm" disabled={busy} onClick={onConfirm}>{t('Confirm','Confirmar')}</Button>
      <Button className="min-h-11" type="button" name="step" value="edit" variant="outline" disabled={busy} onClick={onEdit}>{t('Edit draft','Editar borrador')}</Button>
    </div>
  </div>
}

function PayableUnknownView({ unknown, alertRef, es }: { unknown: { message: string; details: PayableDetailRow[] }; alertRef: RefObject<HTMLDivElement | null>; es: boolean }) {
  const t = (en: string, spanish: string) => es ? spanish : en
  return <div className="space-y-4">
    <h3 className="text-lg font-semibold">{t('Result unknown', 'Resultado desconocido')}</h3>
    <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{t('Check the bill history before taking another action. Nothing will be resubmitted.', 'Verifica el historial de la factura antes de continuar. No se reenviará la operación.')}</div>
    <dl className="grid gap-3 break-words">{unknown.details.map((row, index) => <div key={`${row.label}-${index}`}><dt className="font-medium">{row.label}</dt><dd>{row.value}</dd></div>)}</dl>
    <Button type="button" onClick={() => window.location.reload()}>{t('Check bill history','Verificar historial de la factura')}</Button>
  </div>
}

function ReviewOrForm({ actionState, es, onConfirm, onEdit }: { actionState: PayableActionState; es: boolean; onConfirm: () => void; onEdit: () => void }) {
  const { phase, review, unknown, error, alertRef, busy } = actionState
  if (phase === 'unknown' && unknown) return <PayableUnknownView unknown={unknown} alertRef={alertRef} es={es} />
  if (phase === 'review' && review) return <PayableReviewView review={review} error={error} alertRef={alertRef} busy={busy} es={es} onConfirm={onConfirm} onEdit={onEdit} />
  return null
}

const FIELD_LABEL_CLASS = 'grid gap-1 font-medium'

function PaymentSection({ workspaceId, payableId, payable, accounts, methods, csrf, locale, operationKey, savedSearch }: { workspaceId: string; payableId: string; payable: Payable; accounts: AccountOption[]; methods: MethodOption[]; csrf: string; locale: 'en' | 'es'; operationKey: string; savedSearch: SavedSearch }) {
  const act = usePayableAction({ workspaceId, payableId, csrf, locale, operationKey, action: 'payment', initialValues: { accountId: '', amount: '', currency: payable.currency, effectiveOn: '', categoryId: payable.categoryId, methodId: '', reason: '', revision: String(payable.revision), expectedOutstandingMinor: payable.outstandingMinor }, savedSearch })
  const es = locale === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
  const editing = act.phase === 'form'
  const onEdit = () => { act.setReview(null); act.setPhase('form'); act.setError(null) }
  return <section id="record-payment" className="space-y-3">
    <h2 className="text-xl font-semibold">{t('Record payment','Registrar pago')}</h2>
    {act.phase === 'form' && act.error && <h3 className="text-lg font-semibold">{t('Review your draft','Revisa el borrador')}</h3>}
    <ReviewOrForm actionState={act} es={es} onConfirm={() => { void act.run('confirm') }} onEdit={onEdit} />
    {editing && <>
      {act.error && <PayableAlert error={act.error} alertRef={act.alertRef} />}
      <form className="space-y-3" onSubmit={event => { event.preventDefault(); void act.run('review') }}>
        <input type="hidden" name="kind" value="payment" />
        <div><label className={FIELD_LABEL_CLASS} htmlFor="payment-accountId">{t('Account','Cuenta')}</label><select id="payment-accountId" name="accountId" required aria-describedby={act.error ? 'payable-error' : undefined} className={`min-h-10 w-full pointer-coarse:min-h-11 ${controlClass} ${focusRingClass}`} value={act.values.accountId} onChange={event => act.setValue('accountId', event.target.value)}><option value="">{t('Select account','Selecciona cuenta')}</option>{accounts.filter(a => a.currency === payable.currency).map(a => <option value={a.id} key={a.id}>{a.name} — {a.balance} {a.currency}</option>)}</select></div>
        <Button type="button" variant="outline" disabled={act.busy} onClick={() => act.setValue('amount', payable.outstanding)}>{t('Use full balance','Usar saldo completo')} · {payable.outstanding} {payable.currency}</Button>
        <div><label className={FIELD_LABEL_CLASS} htmlFor="payment-amount">{t('Amount (full or partial)','Importe (total o parcial)')}</label><Input id="payment-amount" name="amount" inputMode="decimal" required aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.amount} onChange={event => act.setValue('amount', event.target.value)} /></div>
        <div><label className={FIELD_LABEL_CLASS} htmlFor="payment-effectiveOn">{t('Payment date','Fecha de pago')}</label><Input id="payment-effectiveOn" name="effectiveOn" type="date" required aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.effectiveOn} onChange={event => act.setValue('effectiveOn', event.target.value)} /></div>
        <div><label className={FIELD_LABEL_CLASS} htmlFor="payment-methodId">{t('Payment method','Método de pago')}</label><select id="payment-methodId" name="methodId" required aria-describedby={act.error ? 'payable-error' : undefined} className={`min-h-10 w-full pointer-coarse:min-h-11 ${controlClass} ${focusRingClass}`} value={act.values.methodId} onChange={event => act.setValue('methodId', event.target.value)}><option value="">{t('Select method','Selecciona método')}</option>{methods.map(m => <option value={m.id} key={m.id}>{m.name}</option>)}</select></div>
        <div><label className={FIELD_LABEL_CLASS} htmlFor="payment-reason">{t('Reason for backdating','Motivo de fecha anterior')}</label><Input id="payment-reason" name="reason" aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.reason} onChange={event => act.setValue('reason', event.target.value)} /></div>
        <Button className="min-h-11" type="submit" name="step" value="review" disabled={act.busy}>{t('Review payment','Revisar pago')}</Button>
      </form>
    </>}
  </section>
}

function BillCorrectionSection({ workspaceId, payableId, payable, categories, csrf, locale, operationKey, savedSearch }: { workspaceId: string; payableId: string; payable: Payable; categories: CategoryOption[]; csrf: string; locale: 'en' | 'es'; operationKey: string; savedSearch: SavedSearch }) {
  const act = usePayableAction({ workspaceId, payableId, csrf, locale, operationKey, action: 'billCorrection', initialValues: { amount: payable.amount, currency: payable.currency, effectiveOn: payable.effectiveOn, correctionOn: '', dueOn: payable.dueOn, categoryId: payable.categoryId, reason: '', cancel: '', revision: String(payable.revision), expectedOutstandingMinor: payable.outstandingMinor }, savedSearch })
  const es = locale === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
  const editing = act.phase === 'form'
  const onEdit = () => { act.setReview(null); act.setPhase('form'); act.setError(null) }
  return <section className="space-y-3">
    <h2 className="text-xl font-semibold">{t('Correct bill','Corregir factura')}</h2>
    {editing && act.error && <h3 className="text-lg font-semibold">{t('Review your draft','Revisa el borrador')}</h3>}
    <ReviewOrForm actionState={act} es={es} onConfirm={() => { void act.run('confirm') }} onEdit={onEdit} />
    {editing && <>
      {act.error && <PayableAlert error={act.error} alertRef={act.alertRef} />}
      <form className="space-y-3" onSubmit={event => { event.preventDefault(); void act.run('review') }}>
        <input type="hidden" name="kind" value="billCorrection" />
        <div><label className={FIELD_LABEL_CLASS} htmlFor="bill-amount">{t('Amount','Importe')}</label><Input id="bill-amount" name="amount" required aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.amount} onChange={event => act.setValue('amount', event.target.value)} /></div>
        <div><label className={FIELD_LABEL_CLASS} htmlFor="bill-currency">{t('Currency','Moneda')}</label><Input id="bill-currency" name="currency" required aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.currency} onChange={event => act.setValue('currency', event.target.value)} /></div>
        <div><label className={FIELD_LABEL_CLASS} htmlFor="bill-categoryId">{t('Expense category','Categoría de gasto')}</label><select id="bill-categoryId" name="categoryId" required aria-describedby={act.error ? 'payable-error' : undefined} className={`min-h-10 w-full pointer-coarse:min-h-11 ${controlClass} ${focusRingClass}`} value={act.values.categoryId} onChange={event => act.setValue('categoryId', event.target.value)}>{categories.map(c => <option value={c.id} key={c.id}>{c.name}</option>)}</select></div>
        <div><label className={FIELD_LABEL_CLASS} htmlFor="bill-effectiveOn">{t('Bill effective date','Fecha efectiva de la factura')}</label><Input id="bill-effectiveOn" name="effectiveOn" type="date" required aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.effectiveOn} onChange={event => act.setValue('effectiveOn', event.target.value)} /></div>
        <div><label className={FIELD_LABEL_CLASS} htmlFor="bill-correctionOn">{t('Correction effective date','Fecha efectiva de la corrección')}</label><Input id="bill-correctionOn" name="correctionOn" type="date" required aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.correctionOn} onChange={event => act.setValue('correctionOn', event.target.value)} /></div>
        <div><label className={FIELD_LABEL_CLASS} htmlFor="bill-dueOn">{t('Due date','Vencimiento')}</label><Input id="bill-dueOn" name="dueOn" type="date" required aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.dueOn} onChange={event => act.setValue('dueOn', event.target.value)} /></div>
        <div><label className={FIELD_LABEL_CLASS} htmlFor="bill-reason">{t('Reason','Motivo')}</label><Input id="bill-reason" name="reason" required aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.reason} onChange={event => act.setValue('reason', event.target.value)} /></div>
        <label className="flex min-h-11 items-center gap-2 font-medium" htmlFor="bill-cancel"><input id="bill-cancel" type="checkbox" name="cancel" value="1" checked={act.values.cancel === '1'} onChange={event => act.setValue('cancel', event.target.checked ? '1' : '')} /> {t('Cancel bill','Cancelar factura')}</label>
        <Button className="min-h-11" type="submit" name="step" value="review" disabled={act.busy}>{t('Review correction','Revisar corrección')}</Button>
      </form>
    </>}
  </section>
}

function CreditCorrectionForm({ workspaceId, payableId, creditId, payable, csrf, locale, operationKey, savedSearch }: { workspaceId: string; payableId: string; creditId: string; payable: Payable; csrf: string; locale: 'en' | 'es'; operationKey: string; savedSearch: SavedSearch }) {
  const act = usePayableAction({ workspaceId, payableId, csrf, locale, operationKey, action: 'creditCorrection', initialValues: { creditId, effectiveOn: '', reason: '', revision: String(payable.revision), expectedOutstandingMinor: payable.outstandingMinor }, savedSearch })
  const es = locale === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
  const onEdit = () => { act.setReview(null); act.setPhase('form'); act.setError(null) }
  if (act.phase !== 'form') return <ReviewOrForm actionState={act} es={es} onConfirm={() => { void act.run('confirm') }} onEdit={onEdit} />
  return <div className="mt-3 space-y-3">
    {act.error && <h3 className="text-lg font-semibold">{t('Review your draft','Revisa el borrador')}</h3>}
    {act.error && <PayableAlert error={act.error} alertRef={act.alertRef} />}
    <form className="space-y-3" onSubmit={event => { event.preventDefault(); void act.run('review') }}>
      <input type="hidden" name="kind" value="creditCorrection" />
      <input type="hidden" name="creditId" value={creditId} />
      <div><label className={FIELD_LABEL_CLASS} htmlFor={`credit-${creditId}-effectiveOn`}>{t('Correction date','Fecha de corrección')}</label><Input id={`credit-${creditId}-effectiveOn`} name="effectiveOn" type="date" required aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.effectiveOn} onChange={event => act.setValue('effectiveOn', event.target.value)} /></div>
      <div><label className={FIELD_LABEL_CLASS} htmlFor={`credit-${creditId}-reason`}>{t('Reason','Motivo')}</label><Input id={`credit-${creditId}-reason`} name="reason" required aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.reason} onChange={event => act.setValue('reason', event.target.value)} /></div>
      <Button className="min-h-11" type="submit" name="step" value="review" disabled={act.busy}>{t('Review correction','Revisar corrección')}</Button>
    </form>
  </div>
}

function PaymentCorrectionForm({ workspaceId, payableId, paymentId, payable, csrf, locale, operationKey, savedSearch }: { workspaceId: string; payableId: string; paymentId: string; payable: Payable; csrf: string; locale: 'en' | 'es'; operationKey: string; savedSearch: SavedSearch }) {
  const act = usePayableAction({ workspaceId, payableId, csrf, locale, operationKey, action: 'paymentCorrection', initialValues: { paymentId, effectiveOn: '', reason: '', revision: String(payable.revision), expectedOutstandingMinor: payable.outstandingMinor }, savedSearch })
  const es = locale === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
  const onEdit = () => { act.setReview(null); act.setPhase('form'); act.setError(null) }
  if (act.phase !== 'form') return <ReviewOrForm actionState={act} es={es} onConfirm={() => { void act.run('confirm') }} onEdit={onEdit} />
  return <div className="mt-3 space-y-3">
    {act.error && <h3 className="text-lg font-semibold">{t('Review your draft','Revisa el borrador')}</h3>}
    {act.error && <PayableAlert error={act.error} alertRef={act.alertRef} />}
    <form className="space-y-3" onSubmit={event => { event.preventDefault(); void act.run('review') }}>
      <input type="hidden" name="kind" value="paymentCorrection" />
      <input type="hidden" name="paymentId" value={paymentId} />
      <div><label className={FIELD_LABEL_CLASS} htmlFor={`payment-${paymentId}-effectiveOn`}>{t('Correction date','Fecha de corrección')}</label><Input id={`payment-${paymentId}-effectiveOn`} name="effectiveOn" type="date" required aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.effectiveOn} onChange={event => act.setValue('effectiveOn', event.target.value)} /></div>
      <div><label className={FIELD_LABEL_CLASS} htmlFor={`payment-${paymentId}-reason`}>{t('Reason','Motivo')}</label><Input id={`payment-${paymentId}-reason`} name="reason" required aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.reason} onChange={event => act.setValue('reason', event.target.value)} /></div>
      <Button className="min-h-11" type="submit" name="step" value="review" disabled={act.busy}>{t('Review correction','Revisar corrección')}</Button>
    </form>
  </div>
}

function ResolveCorrectionForm({ workspaceId, payableId, revisionNumber, payable, csrf, locale, operationKey, savedSearch }: { workspaceId: string; payableId: string; revisionNumber: number; payable: Payable; csrf: string; locale: 'en' | 'es'; operationKey: string; savedSearch: SavedSearch }) {
  const act = usePayableAction({ workspaceId, payableId, csrf, locale, operationKey, action: 'resolveCorrectionDate', initialValues: { targetRevision: String(revisionNumber), correctionOn: '', reason: '', revision: String(payable.revision), expectedOutstandingMinor: payable.outstandingMinor }, savedSearch })
  const es = locale === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
  const onEdit = () => { act.setReview(null); act.setPhase('form'); act.setError(null) }
  if (act.phase !== 'form') return <ReviewOrForm actionState={act} es={es} onConfirm={() => { void act.run('confirm') }} onEdit={onEdit} />
  return <div className="mt-3 space-y-3">
    {act.error && <h3 className="text-lg font-semibold">{t('Review your draft','Revisa el borrador')}</h3>}
    {act.error && <PayableAlert error={act.error} alertRef={act.alertRef} />}
    <form className="space-y-3" onSubmit={event => { event.preventDefault(); void act.run('review') }}>
      <input type="hidden" name="kind" value="resolveCorrectionDate" />
      <input type="hidden" name="targetRevision" value={revisionNumber} />
      <div><label className={FIELD_LABEL_CLASS} htmlFor={`revision-${revisionNumber}-correctionOn`}>{t('Correction effective date','Fecha efectiva de la corrección')}</label><Input id={`revision-${revisionNumber}-correctionOn`} name="correctionOn" type="date" required aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.correctionOn} onChange={event => act.setValue('correctionOn', event.target.value)} /></div>
      <div><label className={FIELD_LABEL_CLASS} htmlFor={`revision-${revisionNumber}-reason`}>{t('Reason for resolution','Motivo de la resolución')}</label><Input id={`revision-${revisionNumber}-reason`} name="reason" required aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.reason} onChange={event => act.setValue('reason', event.target.value)} /></div>
      <Button className="min-h-11" type="submit" name="step" value="review" disabled={act.busy}>{t('Review resolution','Revisar resolución')}</Button>
    </form>
  </div>
}

function SupplierCreditFlow({ workspaceId, payableId, payable, csrf, locale, operationKey, savedSearch }: { workspaceId: string; payableId: string; payable: Payable; csrf: string; locale: 'en' | 'es'; operationKey: string; savedSearch: SavedSearch }) {
  const [started, setStarted] = useState(false)
  const [notice, setNotice] = useState<string | null>(null)
  const act = usePayableAction({ workspaceId, payableId, csrf, locale, operationKey, action: 'credit', initialValues: { reference: '', amount: '', currency: payable.currency, effectiveOn: '', reason: '', attested: '', revision: String(payable.revision), expectedOutstandingMinor: payable.outstandingMinor }, savedSearch })
  const es = locale === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
  if (!started) return <form onSubmit={event => { event.preventDefault(); setStarted(true); setNotice(t('Enter the supplier credit details.', 'Introduce los datos del crédito del proveedor.')) }}><input type="hidden" name="kind" value="credit" /><Button className="min-h-11" type="submit" name="step" value="start" disabled={act.busy}>{t('Record supplier credit','Registrar crédito del proveedor')}</Button></form>
  const onEdit = () => { act.setReview(null); act.setPhase('form'); act.setError(null); setNotice(t('Edit your draft.', 'Edita el borrador.')) }
  return <div className="space-y-3">
    <ReviewOrForm actionState={act} es={es} onConfirm={() => { void act.run('confirm') }} onEdit={onEdit} />
    {act.phase === 'form' && <>
      {notice && <p className="rounded-md border border-border-strong bg-surface px-4 py-3">{notice}</p>}
      {act.error && <PayableAlert error={act.error} alertRef={act.alertRef} />}
      <form className="space-y-3" onSubmit={event => { event.preventDefault(); void act.run('review') }}>
        <input type="hidden" name="kind" value="credit" />
        <div><label className={FIELD_LABEL_CLASS} htmlFor="credit-reference">{t('Supplier credit reference','Referencia del crédito del proveedor')}</label><Input id="credit-reference" name="reference" required aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.reference} onChange={event => act.setValue('reference', event.target.value)} /></div>
        <div><label className={FIELD_LABEL_CLASS} htmlFor="credit-amount">{t('Amount','Importe')}</label><Input id="credit-amount" name="amount" required aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.amount} onChange={event => act.setValue('amount', event.target.value)} /></div>
        <p>{t('Currency','Moneda')}: {payable.currency}</p>
        <div><label className={FIELD_LABEL_CLASS} htmlFor="credit-effectiveOn">{t('Effective date','Fecha efectiva')}</label><Input id="credit-effectiveOn" name="effectiveOn" type="date" required aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.effectiveOn} onChange={event => act.setValue('effectiveOn', event.target.value)} /></div>
        <div><label className={FIELD_LABEL_CLASS} htmlFor="credit-reason">{t('Reason','Motivo')}</label><Input id="credit-reason" name="reason" aria-describedby={act.error ? 'payable-error' : undefined} value={act.values.reason} onChange={event => act.setValue('reason', event.target.value)} /></div>
        <label className="flex min-h-11 items-center gap-2 font-medium" htmlFor="credit-attested"><input id="credit-attested" className="h-5 w-5" type="checkbox" name="attested" value="1" required checked={act.values.attested === '1'} onChange={event => act.setValue('attested', event.target.checked ? '1' : '')} /> {t('I attest that this supplier credit is valid','Confirmo que este crédito del proveedor es válido')}</label>
        <div className="flex flex-wrap gap-3"><Button className="min-h-11" type="submit" name="step" value="review" disabled={act.busy}>{t('Review draft','Revisar borrador')}</Button><Button className="min-h-11" type="button" variant="outline" disabled={act.busy} onClick={() => { setStarted(false); setNotice(null); act.setPhase('form'); act.setReview(null); act.setError(null) }}>{t('Cancel','Cancelar')}</Button></div>
      </form>
    </>}
  </div>
}

type PurchaseStartData = Extract<CardPurchaseStartOutcome, { status: 'ok' }>['data']

function NewCardPurchaseSection({ workspaceId, payableId, payable, csrf, locale, positionAsOf }: { workspaceId: string; payableId: string; payable: Payable; csrf: string; locale: 'en' | 'es'; positionAsOf?: string }) {
  const es = locale === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
  const [startData, setStartData] = useState<PurchaseStartData | null>(null)
  const [phase, setPhase] = useState<'idle' | 'form' | 'review' | 'unknown'>('idle')
  const [values, setValues] = useState({ cardId: '', amount: '', reference: '', effectiveOn: '', reason: '' })
  const [operationKey, setOperationKey] = useState('')
  const [savedDraft, setSavedDraft] = useState<CardPurchaseDraft | null>(null)
  const [review, setReview] = useState<CardPurchaseReview | null>(null)
  const [unknownMsg, setUnknownMsg] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const alertRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error || unknownMsg) alertRef.current?.focus() }, [error, unknownMsg])
  const returnTo = `/workspaces/${encodeURIComponent(workspaceId)}/finance/payables/${encodeURIComponent(payableId)}${positionAsOf ? `?positionAsOf=${encodeURIComponent(positionAsOf)}` : ''}`
  const cancel = () => { setPhase('idle'); setStartData(null); setReview(null); setSavedDraft(null); setUnknownMsg(null); setError(null) }
  const start = async (event?: FormEvent) => {
    event?.preventDefault()
    if (busy) return
    setError(null); setBusy(true)
    try {
      const outcome = await startCardPurchase({ data: { workspaceId: Number(workspaceId), payableId, csrf, locale } })
      if (outcome.status === 'ok') {
        setStartData(outcome.data); setOperationKey(outcome.data.operationKey); setValues({ cardId: '', amount: '', reference: '', effectiveOn: '', reason: '' }); setPhase('form')
      } else setError(outcome.message)
    } catch { setError(t('Bill or cards are unavailable. Your draft is retained.', 'La factura o las tarjetas no están disponibles. Se conserva el borrador.')) } finally { setBusy(false) }
  }
  const preview = async (event?: FormEvent) => {
    event?.preventDefault()
    if (busy || !startData) return
    setError(null); setBusy(true)
    const draft: CardPurchaseDraft = { kind: 'cardPurchase', cardId: values.cardId, amount: values.amount, currency: payable.currency, effectiveOn: values.effectiveOn, reference: values.reference, reason: values.reason, operationKey }
    try {
      const outcome = await previewCardPurchase({ data: { workspaceId: Number(workspaceId), payableId, csrf, locale, draft } })
      if (outcome.status === 'review') {
        setOperationKey(outcome.operationKey); setSavedDraft({ ...draft, operationKey: outcome.operationKey }); setReview(outcome.review); setPhase('review')
      } else { setError(outcome.message); setPhase('form') }
    } catch { setError(t('Current details are unavailable. Your draft is retained.', 'Los datos actuales no están disponibles. Se conserva el borrador.')); setPhase('form') } finally { setBusy(false) }
  }
  const save = async () => {
    if (busy || !savedDraft || !review) return
    setError(null); setBusy(true)
    try {
      const outcome = await saveCardPurchase({ data: { workspaceId: Number(workspaceId), payableId, csrf, locale, draft: savedDraft, preconditions: review.preconditions } })
      if (outcome.status === 'saved') window.location.assign(savedUrl(workspaceId, payableId, '1', positionAsOf))
      else if (outcome.status === 'unknown') { setUnknownMsg(outcome.message); setPhase('unknown') }
      else { setError(outcome.message); setPhase('form'); setReview(null); setSavedDraft(null) }
    } catch { setUnknownMsg(t('The result is unknown. Retry the same request to avoid duplication.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.')); setPhase('unknown') } finally { setBusy(false) }
  }
  const row = (label: string, value: string) => <div key={label}><dt className="font-medium">{label}</dt><dd>{value}</dd></div>
  return <section className="space-y-3">
    <h2 className="text-xl font-semibold">{t('Purchase with card','Comprar con tarjeta')}</h2>
    <p>{t('A purchase reduces this bill and increases card debt without withdrawing money from a bank account.', 'La compra reduce el saldo de la factura y aumenta la deuda de la tarjeta sin retirar dinero del banco.')}</p>
    <p>{t('The bill is settled against the card liability. No bank account moves.','La factura se liquida contra la deuda de la tarjeta. No hay movimientos bancarios.')}</p>
    {phase === 'idle' && <form onSubmit={event => { void start(event) }}><input type="hidden" name="kind" value="cardPurchase" /><Button className="min-h-11" type="submit" name="step" value="start" disabled={busy}>{t('Record card purchase','Registrar compra con tarjeta')}</Button></form>}
    {phase === 'idle' && error && <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}
    {phase === 'form' && startData && <>
      <h3 className="text-lg font-semibold">{t('Record card purchase','Registrar compra con tarjeta')}</h3>
      {!error && <p>{t('Current amount due','Importe pendiente actual')}: {startData.outstanding} {startData.currency}</p>}
      {error && <div ref={alertRef} tabIndex={-1} role="alert" id="card-purchase-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}
      <p><Link className="underline underline-offset-4" href={returnTo} onClick={cancel}>{t('Cancel and return to bill','Cancelar y volver a la factura')}</Link></p>
      <form className="space-y-3" onSubmit={event => { void preview(event) }}>
        <input type="hidden" name="kind" value="cardPurchase" />
        <div><label className={FIELD_LABEL_CLASS} htmlFor="card-purchase-cardId">{t('Card','Tarjeta')}</label><select id="card-purchase-cardId" name="cardId" required aria-describedby={error ? 'card-purchase-error' : undefined} className={`min-h-10 w-full pointer-coarse:min-h-11 ${controlClass} ${focusRingClass}`} value={values.cardId} onChange={event => setValues(previous => ({ ...previous, cardId: event.target.value }))}><option value="">{t('Select card','Selecciona tarjeta')}</option>{startData.cards.filter(card => card.currency === payable.currency).map(card => <option key={card.id} value={card.id}>{card.name} · {card.currency}</option>)}</select></div>
        <div><label className={FIELD_LABEL_CLASS} htmlFor="card-purchase-amount">{t('Amount','Importe')}</label><Input id="card-purchase-amount" name="amount" inputMode="decimal" required aria-describedby={error ? 'card-purchase-error' : undefined} value={values.amount} onChange={event => setValues(previous => ({ ...previous, amount: event.target.value }))} /></div>
        <div><label className={FIELD_LABEL_CLASS} htmlFor="card-purchase-reference">{t('Unique purchase reference','Referencia única de compra')}</label><Input id="card-purchase-reference" name="reference" required aria-describedby={error ? 'card-purchase-error' : undefined} value={values.reference} onChange={event => setValues(previous => ({ ...previous, reference: event.target.value }))} /></div>
        <div><label className={FIELD_LABEL_CLASS} htmlFor="card-purchase-effectiveOn">{t('Effective date','Fecha efectiva')}</label><Input id="card-purchase-effectiveOn" name="effectiveOn" type="date" required aria-describedby={error ? 'card-purchase-error' : undefined} value={values.effectiveOn} onChange={event => setValues(previous => ({ ...previous, effectiveOn: event.target.value }))} /></div>
        <div><label className={FIELD_LABEL_CLASS} htmlFor="card-purchase-reason">{t('Reason (required for historical dates)','Motivo (obligatorio para fechas anteriores)')}</label><Input id="card-purchase-reason" name="reason" aria-describedby={error ? 'card-purchase-error' : undefined} value={values.reason} onChange={event => setValues(previous => ({ ...previous, reason: event.target.value }))} /></div>
        <Button className="min-h-11" type="submit" name="step" value="review" disabled={busy}>{t('Review','Revisar')}</Button>
      </form>
    </>}
    {phase === 'review' && review && <>
      <h3 className="text-lg font-semibold">{t('Review before confirming','Revisa antes de confirmar')}</h3>
      {error && <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}
      <dl className="grid gap-3 break-words">{review.rows.map(([label, value]) => row(label, value))}</dl>
      <p>{review.explanation}</p>
      <p><Link className="underline underline-offset-4" href={returnTo} onClick={cancel}>{t('Cancel and return to bill','Cancelar y volver a la factura')}</Link></p>
      <div className="flex flex-wrap gap-3"><Button className="min-h-11" type="button" name="step" value="confirm" disabled={busy} onClick={() => { void save() }}>{t('Confirm','Confirmar')}</Button><Button className="min-h-11" type="button" name="step" value="edit" variant="outline" disabled={busy} onClick={() => { setPhase('form'); setReview(null); setError(null); setSavedDraft(null) }}>{t('Edit draft','Editar borrador')}</Button></div>
    </>}
    {phase === 'unknown' && unknownMsg && <>
      <h3 className="text-lg font-semibold">{t('Result unknown','Resultado desconocido')}</h3>
      <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{t('Check the bill history before taking another action. Nothing will be resubmitted.', 'Verifica el historial de la factura antes de continuar. No se reenviará la operación.')}</div>
      {review && <dl className="grid gap-3 break-words">{review.rows.map(([label, value]) => row(label, value))}</dl>}
    <Button type="button" onClick={() => window.location.reload()}>{t('Check bill history','Verificar historial de la factura')}</Button>
    </>}
  </section>
}

function CardPurchaseItem({ workspaceId, payableId, payable, purchase, credits, csrf, locale, positionAsOf, canCorrect, canCredit }: { workspaceId: string; payableId: string; payable: Payable; purchase: CardPurchase; credits: CardPurchaseCredit[]; csrf: string; locale: 'en' | 'es'; positionAsOf?: string; canCorrect: boolean; canCredit: boolean }) {
  const es = locale === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
  const positionQuery = positionAsOf ? `?${new URLSearchParams({ positionAsOf })}` : ''
  return <li id={`purchase-${purchase.id}`} className="space-y-3">
    <p><Link href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/cards/${encodeURIComponent(purchase.cardId)}${positionQuery}`}>{t('Card','Tarjeta')}</Link> · {purchase.reference} · {purchase.amount} {purchase.currency} · {purchase.effectiveOn}{purchase.corrected && ` · ${t('Corrected','Corregida')}`}</p>
    <p>{purchase.reason}</p>
    <p>{t('Remaining creditable amount','Importe restante a acreditar')}: {purchase.creditable} {purchase.currency}{purchase.creditableMinor === '0' && ` · ${t('Fully credited','Totalmente acreditada')}`}</p>
    {credits.length > 0 && <ul className="space-y-2">{credits.map(credit => <li key={credit.id}><p>{credit.reference} · {credit.amount} {credit.currency} · {credit.effectiveOn} · {credit.status === 'pending_review' ? t('Pending review','Pendiente de revisión') : t('Applied','Aplicado')}</p><p>{t('Recorded','Registrado')}: {credit.createdAt}</p></li>)}</ul>}
    {credits.length > 0 && <p>{t('An applied credit reduces card debt and recognized expense without moving bank cash. A pending credit changes no balances.','Un crédito aplicado reduce la deuda de la tarjeta y el gasto reconocido sin mover efectivo bancario. Un crédito pendiente no cambia saldos.')}</p>}
    {canCorrect && !purchase.corrected && !purchase.hasCredits && csrf && <CardPurchaseCorrectionForm workspaceId={workspaceId} payableId={payableId} payable={payable} purchaseId={purchase.id} csrf={csrf} locale={locale} positionAsOf={positionAsOf} />}
    {canCredit && csrf && !purchase.corrected && purchase.creditableMinor !== '0' && <CardCreditFlow workspaceId={workspaceId} payableId={payableId} purchaseId={purchase.id} csrf={csrf} locale={locale} positionAsOf={positionAsOf} />}
  </li>
}

function CardPurchaseCorrectionForm({ workspaceId, payableId, payable, purchaseId, csrf, locale, positionAsOf }: { workspaceId: string; payableId: string; payable: Payable; purchaseId: string; csrf: string; locale: 'en' | 'es'; positionAsOf?: string }) {
  const es = locale === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
  const [values, setValues] = useState({ effectiveOn: '', reason: '' })
  const [phase, setPhase] = useState<'form' | 'review' | 'unknown'>('form')
  const [operationKey, setOperationKey] = useState<string>(crypto.randomUUID())
  const [draft, setDraft] = useState<CardPurchaseDraft | null>(null)
  const [review, setReview] = useState<CardPurchaseReview | null>(null)
  const [unknownMsg, setUnknownMsg] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const alertRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error || unknownMsg) alertRef.current?.focus() }, [error, unknownMsg])
  const preview = async (event?: FormEvent) => {
    event?.preventDefault()
    if (busy) return
    setError(null); setBusy(true)
    const nextDraft: CardPurchaseDraft = { kind: 'cardPurchaseCorrection', purchaseId, cardId: '', amount: '', currency: payable.currency, effectiveOn: values.effectiveOn, reference: '', reason: values.reason, operationKey }
    try {
      const outcome = await previewCardPurchase({ data: { workspaceId: Number(workspaceId), payableId, csrf, locale, draft: nextDraft } })
      if (outcome.status === 'review') {
        setOperationKey(outcome.operationKey); setDraft({ ...nextDraft, operationKey: outcome.operationKey }); setReview(outcome.review); setPhase('review'); setError(null)
      } else { setPhase('form'); setError(outcome.message); setReview(null) }
    } catch { setPhase('form'); setError(t('Current details are unavailable. Your draft is retained.', 'Los datos actuales no están disponibles. Se conserva el borrador.')) } finally { setBusy(false) }
  }
  const save = async () => {
    if (busy || !draft || !review) return
    setError(null); setBusy(true)
    try {
      const outcome = await saveCardPurchase({ data: { workspaceId: Number(workspaceId), payableId, csrf, locale, draft, preconditions: review.preconditions } })
      if (outcome.status === 'saved') window.location.assign(savedUrl(workspaceId, payableId, '1', positionAsOf))
      else if (outcome.status === 'unknown') { setUnknownMsg(outcome.message); setPhase('unknown') }
      else { setError(outcome.message); setPhase('form'); setReview(null); setDraft(null) }
    } catch { setUnknownMsg(t('The result is unknown. Retry the same request to avoid duplication.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.')); setPhase('unknown') } finally { setBusy(false) }
  }
  if (phase === 'review' && review) return <div className="space-y-3">
    <h3 className="text-lg font-semibold">{t('Review before confirming','Revisa antes de confirmar')}</h3>
    {error && <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}
    <dl className="grid gap-3 break-words">{review.rows.map(([label, value], index) => <div key={`${label}-${index}`}><dt className="font-medium">{label}</dt><dd>{value}</dd></div>)}</dl>
    <p>{review.explanation}</p>
    <div className="flex flex-wrap gap-3"><Button className="min-h-11" type="button" name="step" value="confirm" disabled={busy} onClick={() => { void save() }}>{t('Confirm','Confirmar')}</Button><Button className="min-h-11" type="button" name="step" value="edit" variant="outline" disabled={busy} onClick={() => { setPhase('form'); setReview(null); setError(null); setDraft(null) }}>{t('Edit draft','Editar borrador')}</Button></div>
  </div>
  if (phase === 'unknown' && unknownMsg) return <div className="space-y-3">
    <h3 className="text-lg font-semibold">{t('Result unknown','Resultado desconocido')}</h3>
    <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{t('Check the bill history before taking another action. Nothing will be resubmitted.', 'Verifica el historial de la factura antes de continuar. No se reenviará la operación.')}</div>
    {review && <dl className="grid gap-3 break-words">{review.rows.map(([label, value], index) => <div key={`${label}-${index}`}><dt className="font-medium">{label}</dt><dd>{value}</dd></div>)}</dl>}
    <Button type="button" onClick={() => window.location.reload()}>{t('Check bill history','Verificar historial de la factura')}</Button>
  </div>
  return <div className="space-y-3">
    <h3 className="text-lg font-semibold">{t('Correct card purchase','Corregir compra con tarjeta')}</h3>
    {error && <div ref={alertRef} tabIndex={-1} role="alert" id={`purchase-${purchaseId}-error`} className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}
    <form className="space-y-3" onSubmit={event => { void preview(event) }}>
      <input type="hidden" name="kind" value="cardPurchaseCorrection" />
      <input type="hidden" name="purchaseId" value={purchaseId} />
      <div><label className={FIELD_LABEL_CLASS} htmlFor={`purchase-${purchaseId}-effectiveOn`}>{t('Correction date','Fecha de corrección')}</label><Input id={`purchase-${purchaseId}-effectiveOn`} name="effectiveOn" type="date" required aria-describedby={error ? `purchase-${purchaseId}-error` : undefined} value={values.effectiveOn} onChange={event => setValues(previous => ({ ...previous, effectiveOn: event.target.value }))} /></div>
      <div><label className={FIELD_LABEL_CLASS} htmlFor={`purchase-${purchaseId}-reason`}>{t('Reason','Motivo')}</label><Input id={`purchase-${purchaseId}-reason`} name="reason" required aria-describedby={error ? `purchase-${purchaseId}-error` : undefined} value={values.reason} onChange={event => setValues(previous => ({ ...previous, reason: event.target.value }))} /></div>
      <Button className="min-h-11" type="submit" name="step" value="review" disabled={busy}>{t('Review correction','Revisar corrección')}</Button>
    </form>
  </div>
}

function CardCreditFlow({ workspaceId, payableId, purchaseId, csrf, locale, positionAsOf }: { workspaceId: string; payableId: string; purchaseId: string; csrf: string; locale: 'en' | 'es'; positionAsOf?: string }) {
  const es = locale === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
  const [startData, setStartData] = useState<Extract<CardCreditStartOutcome, { status: 'ok' }>['data'] | null>(null)
  const [started, setStarted] = useState(false)
  const [phase, setPhase] = useState<'form' | 'review' | 'unknown'>('form')
  const [values, setValues] = useState({ amount: '', reference: '', effectiveOn: '', reason: '' })
  const [operationKey, setOperationKey] = useState('')
  const [draft, setDraft] = useState<CardCreditDraft | null>(null)
  const [review, setReview] = useState<CardCreditReview | null>(null)
  const [unknownMsg, setUnknownMsg] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const alertRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error || unknownMsg) alertRef.current?.focus() }, [error, unknownMsg])
  const start = async (event?: FormEvent) => {
    event?.preventDefault()
    if (busy) return
    setError(null); setBusy(true)
    try {
      const outcome = await startCardCredit({ data: { workspaceId: Number(workspaceId), payableId, purchaseId, csrf, locale } })
      if (outcome.status === 'ok') { setStartData(outcome.data); setOperationKey(outcome.data.operationKey); setStarted(true); setPhase('form'); setValues({ amount: '', reference: '', effectiveOn: '', reason: '' }) }
      else setError(outcome.message)
    } catch { setError(t('Current bill is unavailable. Your draft is retained.', 'La factura actual no está disponible. Se conserva el borrador.')) } finally { setBusy(false) }
  }
  const preview = async (event?: FormEvent) => {
    event?.preventDefault()
    if (busy || !startData) return
    setError(null); setBusy(true)
    const nextDraft: CardCreditDraft = { purchaseId, amount: values.amount, reference: values.reference, effectiveOn: values.effectiveOn, reason: values.reason, operationKey }
    try {
      const outcome = await previewCardCredit({ data: { workspaceId: Number(workspaceId), payableId, csrf, locale, draft: nextDraft } })
      if (outcome.status === 'review') {
        setOperationKey(outcome.operationKey); setDraft({ ...nextDraft, operationKey: outcome.operationKey }); setReview(outcome.review); setPhase('review'); setError(null)
      } else { setPhase('form'); setError(outcome.message); setReview(null) }
    } catch { setPhase('form'); setError(t('Current details are unavailable. Your draft is retained.', 'Los datos actuales no están disponibles. Se conserva el borrador.')) } finally { setBusy(false) }
  }
  const save = async () => {
    if (busy || !draft || !review) return
    setError(null); setBusy(true)
    try {
      const outcome = await saveCardCredit({ data: { workspaceId: Number(workspaceId), payableId, csrf, locale, draft, preconditions: review.preconditions } })
      if (outcome.status === 'saved') window.location.assign(savedUrl(workspaceId, payableId, 'credit', positionAsOf))
      else if (outcome.status === 'unknown') { setUnknownMsg(outcome.message); setPhase('unknown') }
      else { setError(outcome.message); setPhase('form'); setReview(null); setDraft(null) }
    } catch { setUnknownMsg(t('The result is unknown. Retry the same request to avoid duplication.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.')); setPhase('unknown') } finally { setBusy(false) }
  }
  if (!started) return <div className="space-y-2">
    <form onSubmit={event => { void start(event) }}><input type="hidden" name="kind" value="cardPurchaseCredit" /><input type="hidden" name="purchaseId" value={purchaseId} /><Button className="min-h-11" type="submit" name="step" value="start" disabled={busy}>{t('Record supplier credit','Registrar crédito del proveedor')}</Button></form>
    {error && <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}
  </div>
  const rows = startData?.rows ?? []
  if (phase === 'review' && review) return <div className="space-y-3">
    <h3 className="text-lg font-semibold">{t('Review before confirming','Revisa antes de confirmar')}</h3>
    {error && <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}
    <input type="hidden" name="kind" value="cardPurchaseCredit" />
    <input type="hidden" name="purchaseId" value={purchaseId} />
    <input type="hidden" name="operationKey" value={operationKey} />
    <input type="hidden" name="expectedCreditableMinor" value={review.preconditions.expectedCreditableMinor} />
    <input type="hidden" name="expectedCardRevision" value={review.preconditions.expectedCardRevision} />
    <input type="hidden" name="amount" value={draft?.amount ?? values.amount} />
    <input type="hidden" name="reference" value={draft?.reference ?? values.reference} />
    <input type="hidden" name="effectiveOn" value={draft?.effectiveOn ?? values.effectiveOn} />
    <input type="hidden" name="reason" value={draft?.reason ?? values.reason} />
    <dl className="grid gap-3 break-words">{review.rows.map(([label, value], index) => <div key={`${label}-${index}`}><dt className="font-medium">{label}</dt><dd>{value}</dd></div>)}</dl>
    <p>{review.explanation}</p>
    <div className="flex flex-wrap gap-3"><Button className="min-h-11" type="button" name="step" value="confirm" disabled={busy} onClick={() => { void save() }}>{t('Confirm','Confirmar')}</Button><Button className="min-h-11" type="button" name="step" value="edit" variant="outline" disabled={busy} onClick={() => { setPhase('form'); setReview(null); setError(null); setDraft(null) }}>{t('Edit draft','Editar borrador')}</Button></div>
  </div>
  if (phase === 'unknown' && unknownMsg) return <div className="space-y-3">
    <h3 className="text-lg font-semibold">{t('Result unknown','Resultado desconocido')}</h3>
    <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{t('Check the bill history before taking another action. Nothing will be resubmitted.', 'Verifica el historial de la factura antes de continuar. No se reenviará la operación.')}</div>
    {review && <dl className="grid gap-3 break-words">{review.rows.map(([label, value], index) => <div key={`${label}-${index}`}><dt className="font-medium">{label}</dt><dd>{value}</dd></div>)}</dl>}
    <input type="hidden" name="reference" value={draft?.reference ?? values.reference} />
    <input type="hidden" name="amount" value={draft?.amount ?? values.amount} />
    <input type="hidden" name="effectiveOn" value={draft?.effectiveOn ?? values.effectiveOn} />
    <input type="hidden" name="reason" value={draft?.reason ?? values.reason} />
    <Button type="button" onClick={() => window.location.reload()}>{t('Check bill history','Verificar historial de la factura')}</Button>
  </div>
  return <div className="space-y-3">
    <h3 className="text-lg font-semibold">{t('Record supplier credit','Registrar crédito del proveedor')}</h3>
    {rows.length > 0 && <dl className="grid gap-3 break-words">{rows.map(([label, value], index) => <div key={`${label}-${index}`}><dt className="font-medium">{label}</dt><dd>{value}</dd></div>)}</dl>}
    {error && <div ref={alertRef} tabIndex={-1} role="alert" id={`credit-${purchaseId}-error`} className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}
    <form className="space-y-3" onSubmit={event => { void preview(event) }}>
      <input type="hidden" name="kind" value="cardPurchaseCredit" />
      <input type="hidden" name="purchaseId" value={purchaseId} />
      <div><label className={FIELD_LABEL_CLASS} htmlFor={`credit-${purchaseId}-amount`}>{t('Amount','Importe')}</label><Input id={`credit-${purchaseId}-amount`} name="amount" inputMode="decimal" autoComplete="off" required aria-describedby={error ? `credit-${purchaseId}-error` : undefined} value={values.amount} onChange={event => setValues(previous => ({ ...previous, amount: event.target.value }))} /></div>
      <div><label className={FIELD_LABEL_CLASS} htmlFor={`credit-${purchaseId}-reference`}>{t('Credit-note reference','Referencia de la nota de crédito')}</label><Input id={`credit-${purchaseId}-reference`} name="reference" maxLength={200} autoComplete="off" required aria-describedby={error ? `credit-${purchaseId}-error` : undefined} value={values.reference} onChange={event => setValues(previous => ({ ...previous, reference: event.target.value }))} /></div>
      <div><label className={FIELD_LABEL_CLASS} htmlFor={`credit-${purchaseId}-effectiveOn`}>{t('Effective date','Fecha efectiva')}</label><Input id={`credit-${purchaseId}-effectiveOn`} name="effectiveOn" type="date" required aria-describedby={error ? `credit-${purchaseId}-error` : undefined} value={values.effectiveOn} onChange={event => setValues(previous => ({ ...previous, effectiveOn: event.target.value }))} /></div>
      <div><label className={FIELD_LABEL_CLASS} htmlFor={`credit-${purchaseId}-reason`}>{t('Reason (required for dates before today)','Motivo (obligatorio para fechas anteriores a hoy)')}</label><Input id={`credit-${purchaseId}-reason`} name="reason" maxLength={1000} aria-describedby={error ? `credit-${purchaseId}-error` : undefined} value={values.reason} onChange={event => setValues(previous => ({ ...previous, reason: event.target.value }))} /></div>
      <div className="flex flex-wrap gap-3"><Button className="min-h-11" type="submit" name="step" value="review" disabled={busy || !startData?.canSubmit}>{t('Review credit','Revisar crédito')}</Button><Button className="min-h-11" type="button" variant="outline" disabled={busy} onClick={() => { setStarted(false); setStartData(null); setPhase('form'); setReview(null); setError(null) }}>{t('Cancel','Cancelar')}</Button></div>
    </form>
  </div>
}
