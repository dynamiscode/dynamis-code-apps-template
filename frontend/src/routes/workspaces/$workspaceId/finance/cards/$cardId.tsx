import { formatTime, useLocale } from '../../../../../lib/locale'
import { Fragment, useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, useNavigate, useRouter } from '@tanstack/react-router'
import { z } from 'zod'
import { reviewCard, saveCard, loadCardDetail, type CardDraft, type CardReview } from '../../../../../server/finance-cards'
import { loadCardStatementForm, previewCardStatement, saveCardStatement, type CardStatementDraft, type CardStatementKind, type CardStatementReview } from '../../../../../server/finance-card-statement'
import { goToLogin, throwSignedOut } from '../../../../../lib/auth-redirects'
import { Button } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { FinanceEvidence } from '../../../../../components/FinanceEvidence'
import { detailQuery, obligationsSearch, ObligationsReturn } from '../../../../../components/finance-obligations-return'
import { comparisonSearch, ComparisonReturn } from '../../../../../components/finance-comparison-return'
import { InternalLink as Link } from '../-internal-link'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/cards/$cardId')({
  validateSearch: z.object({ action: z.enum(['payment', 'statement', 'correction']).optional().catch(undefined), activity: z.enum(['purchases', 'payments', 'statements', 'adjustments']).optional().catch(undefined), ...obligationsSearch, ...comparisonSearch, saved: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined), positionAsOf: z.string().optional().catch(undefined) }),
  staleTime: 0,
  loaderDeps: ({ search }) => ({ query: detailQuery(search) }),
  loader: async ({ deps, params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadCardDetail({ data: { workspaceId, cardId: params.cardId } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/cards/${encodeURIComponent(params.cardId)}${deps.query}` })
    return result
  },
  component: CardPage,
})

function CardPage() {
  const pageLocale = useLocale()
  const result = Route.useLoaderData()
  const { workspaceId, cardId } = Route.useParams()
  const search = Route.useSearch()
  const navigate = useNavigate()
  const router = useRouter()
  const back = `/workspaces/${encodeURIComponent(workspaceId)}/finance/cards`
  if (result.status !== 'ok') return <div><h1>Card unavailable</h1><p>You cannot view this card, or it does not exist.</p>{!search.obligationsKind && <Link href={back}>Back to cards</Link>}<ObligationsReturn workspaceId={workspaceId} search={search} locale={pageLocale}/>{search.positionAsOf && <p><Link href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/position?${new URLSearchParams({ asOf: search.positionAsOf })}`}>Back to financial position</Link></p>}</div>
  const { card, corrections, cardPurchases, cardCredits, payments, statements, canCorrect, canPay, canConfirmStatement } = result.data
  const locale = pageLocale
  const es = locale === 'es'
  const positionQuery = search.positionAsOf ? `?${new URLSearchParams({ positionAsOf: search.positionAsOf })}` : ''
  const contextParams = new URLSearchParams()
  for (const [key, value] of Object.entries(search)) {
    if (value && key !== 'action' && key !== 'saved') contextParams.set(key, String(value))
  }
  const returnHref = `${back}/${encodeURIComponent(cardId)}${contextParams.size ? `?${contextParams}` : ''}`
  const csrf = result.csrf ?? ''
  const saveAndReload = async (saved: string) => {
    await router.invalidate()
    void navigate({ to: '/workspaces/$workspaceId/finance/cards/$cardId', params: { workspaceId, cardId }, search: { ...search, action: undefined, activity: undefined, saved } })
  }
  const accountHref = (accountId: string, movementId?: string) => `/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts/${encodeURIComponent(accountId)}${positionQuery}${movementId ? `#movement-${encodeURIComponent(movementId)}` : ''}`
  const payableHref = (payableId: string) => `/workspaces/${encodeURIComponent(workspaceId)}/finance/payables/${encodeURIComponent(payableId)}${positionQuery}`
  const { action, activity } = search
  const choose = (next: typeof action) => navigate({ to: '.', search: { ...search, action: next, saved: undefined } })
  return <div className="space-y-6">{!search.obligationsKind && <Link href={back}>{es ? 'Volver a tarjetas' : 'Back to cards'}</Link>}<ComparisonReturn workspaceId={workspaceId} search={search} locale={locale}/><ObligationsReturn workspaceId={workspaceId} search={search} locale={locale}/>{search.positionAsOf && <p><Link href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/position?${new URLSearchParams({ asOf: search.positionAsOf })}`}>{es ? 'Volver a situación financiera' : 'Back to financial position'}</Link></p>}<h1 className="text-2xl font-bold">{card.name}</h1>
    {search.saved === '1' && <p role="status">{es ? 'Tarjeta guardada.' : 'Card saved.'}</p>}
    {search.saved === 'payment' && <p role="status">{es ? 'Pago registrado. Esto no confirma la liquidación bancaria. Puedes comparar un extracto por separado; cancelar o salir no revierte el pago.' : 'Payment recorded. This does not confirm bank settlement. You can compare a statement separately; canceling or leaving will not reverse the payment.'}</p>}
    {search.saved === 'statement' && <p role="status">{es ? 'Comparación de extracto registrada.' : 'Statement comparison recorded.'}</p>}
    <p>{es ? 'Deuda al' : 'Liability as of'} {card.liabilityAsOf} · <strong className="text-xl tabular-nums">{card.currentLiability} {card.currency}</strong></p>
    {action === 'payment' ? canPay && csrf && <PaymentSection key={returnHref} workspaceId={Number(workspaceId)} cardId={cardId} csrf={csrf} operationKey={result.paymentKey} locale={locale} returnHref={returnHref} onSaved={() => saveAndReload('payment')} />
      : action === 'statement' ? canConfirmStatement && csrf && <StatementSection key={returnHref} workspaceId={Number(workspaceId)} cardId={cardId} csrf={csrf} operationKey={result.statementKey} locale={locale} returnHref={returnHref} categories={result.categories} onSaved={() => saveAndReload('statement')} />
      : action === 'correction' ? canCorrect && csrf && <CorrectionSection key={returnHref} workspaceId={Number(workspaceId)} cardId={cardId} csrf={csrf} operationKey={result.operationKey} locale={locale} returnHref={returnHref} onSaved={() => saveAndReload('1')} />
      : <>
    <div className="flex flex-wrap gap-2">
      {canPay && csrf && <Button id="record-card-payment" onClick={() => void choose('payment')}>{es ? 'Registrar pago' : 'Record payment'}</Button>}
      {canConfirmStatement && csrf && <Button variant="outline" onClick={() => void choose('statement')}>{es ? 'Comparar extracto' : 'Compare statement'}</Button>}
    </div>
    <details className="space-y-3">
      <summary className="cursor-pointer">{es ? 'Apertura y opciones' : 'Opening and options'}</summary>
      <p>{card.openingOn} · {card.openingAmount} {card.currency} · {card.openingReason}</p>
      {canCorrect && csrf && <Button variant="outline" onClick={() => void choose('correction')}>{es ? 'Corregir deuda inicial' : 'Correct opening liability'}</Button>}
    <FinanceEvidence workspaceId={workspaceId} locale={locale} reference={card.openingReference} evidenceFileId={card.evidenceFileId} evidenceAvailable={card.evidenceAvailable} />
    </details>
    <label>{es ? 'Actividad' : 'Activity'}
      <select className="ml-2 min-h-11 rounded border bg-background px-3" value={activity ?? ''} onChange={event => void navigate({ to: '.', search: { ...search, activity: (event.target.value || undefined) as typeof activity } })}>
        <option value="">{es ? 'Toda' : 'All'}</option>
        {cardPurchases && <option value="purchases">{es ? 'Compras' : 'Purchases'}</option>}
        {payments && <option value="payments">{es ? 'Pagos' : 'Payments'}</option>}
        {statements && <option value="statements">{es ? 'Extractos' : 'Statements'}</option>}
        <option value="adjustments">{es ? 'Ajustes' : 'Adjustments'}</option>
      </select>
    </label>
    {(!activity || activity === 'purchases') && cardPurchases && <section className="space-y-3">
      <h2 className="text-xl font-semibold">{es ? 'Compras con tarjeta' : 'Card purchases'}</h2>
      {cardPurchases.length === 0 ? <p>{es ? 'No hay compras con tarjeta registradas.' : 'No card purchases recorded.'}</p> : <ul className="space-y-3">{cardPurchases.map(purchase => <li key={purchase.id}>
        <p><Link href={payableHref(purchase.payableId)}>{es ? 'Factura del proveedor' : 'Supplier bill'}</Link> · {purchase.reference} · {purchase.amount} {purchase.currency} · {purchase.effectiveOn}</p>
        <p>{es ? 'Importe restante a acreditar' : 'Remaining creditable amount'}: {purchase.creditable} {purchase.currency}{purchase.creditableMinor === '0' && ` · ${es ? 'Totalmente acreditada' : 'Fully credited'}`}</p>
        {purchase.corrected && <p>{es ? 'Corregida' : 'Corrected'} · {purchase.correctionOn} · {purchase.correctionReason}</p>}
      </li>)}</ul>}
      {cardCredits && cardCredits.length > 0 && <><h3 className="text-lg font-semibold">{es ? 'Créditos del proveedor' : 'Supplier credits'}</h3><ul className="space-y-3">{cardCredits.map(credit => <li key={credit.id}>
        <p><Link href={`${payableHref(credit.payableId)}#purchase-${encodeURIComponent(credit.purchaseId)}`}>{es ? 'Compra original' : 'Original purchase'}</Link> · {credit.reference} · {credit.amount} {credit.currency} · {credit.effectiveOn} · {credit.status === 'pending_review' ? (es ? 'Pendiente de revisión' : 'Pending review') : (es ? 'Aplicado' : 'Applied')}</p>
        <p>{es ? 'Registrado' : 'Recorded'}: <time dateTime={credit.createdAt}>{formatTime(pageLocale, credit.createdAt)}</time></p>
      </li>)}</ul></>}
    </section>}
    {(!activity || activity === 'adjustments') && <section className="space-y-3"><h2 className="text-xl font-semibold">{es ? 'Correcciones' : 'Corrections'}</h2>{corrections.length === 0 ? <p>{es ? 'No hay correcciones.' : 'No corrections yet.'}</p> : <ul className="space-y-3">{corrections.map(correction => <li key={correction.id}><p>{correction.effectiveOn} — {es ? 'Ajuste' : 'Adjustment'}: {correction.amount}</p><p>{correction.reason}</p><p>{es ? 'Registrada' : 'Recorded'}: <time dateTime={correction.createdAt}>{formatTime(pageLocale, correction.createdAt)}</time></p></li>)}</ul>}</section>}
    {(!activity || activity === 'payments') && payments && <section className="space-y-3"><h2 className="text-xl font-semibold">{es ? 'Pagos registrados' : 'Recorded payments'}</h2>{payments.length === 0 ? <p>{es ? 'No hay pagos registrados.' : 'No payments recorded.'}</p> : <ul className="space-y-3">{payments.map(payment => <li key={payment.id}><p>{payment.effectiveOn} · {payment.amount} {payment.currency} · {es ? 'Referencia (solo texto)' : 'Reference (text only)'}: {payment.reference}</p><p>{es ? 'Cuenta' : 'Account'}: <Link className="underline underline-offset-2" href={accountHref(payment.accountId, payment.movementId)}>{payment.accountId}</Link> · {es ? 'Registrado' : 'Recorded'}: <time dateTime={payment.createdAt}>{formatTime(pageLocale, payment.createdAt)}</time></p>{payment.reason && <p>{payment.reason}</p>}</li>)}</ul>}</section>}
    {(!activity || activity === 'statements') && statements && <section className="space-y-3"><h2 className="text-xl font-semibold">{es ? 'Extractos comparados' : 'Statement comparisons'}</h2><p>{es ? 'Las referencias de extracto son referencias de texto y no verifican un documento original.' : 'Statement references are text references and do not verify an original document.'}</p>{statements.length === 0 ? <p>{es ? 'No hay extractos comparados.' : 'No statements compared.'}</p> : <ul className="space-y-3">{statements.map(statement => <li key={statement.id}><p>{statement.statementOn} · {statement.reference}</p><dl><dt>{es ? 'Saldo calculado' : 'Calculated balance'}</dt><dd>{statement.calculatedBalance}</dd><dt>{es ? 'Saldo del emisor' : 'Issuer balance'}</dt><dd>{statement.issuerBalance}</dd><dt>{es ? 'Diferencia' : 'Difference'}</dt><dd>{statement.difference}</dd><dt>{es ? 'Crédito disponible' : 'Available credit'}</dt><dd>{statement.availableCredit || '—'}</dd><dt>{es ? 'Tasa anual informativa' : 'Informational annual rate'}</dt><dd>{statement.annualRate || '—'}</dd><dt>{es ? 'Pago mínimo informativo' : 'Informational minimum payment'}</dt><dd>{statement.minimumPayment || '—'}</dd><dt>{es ? 'Vencimiento' : 'Due date'}</dt><dd>{statement.dueOn || '—'}</dd></dl>{statement.adjustmentType && <p>{es ? 'Ajuste registrado' : 'Recorded adjustment'}: {statement.adjustmentType === 'interest' ? (es ? 'Interés' : 'Interest') : statement.adjustmentType === 'fee' ? (es ? 'Comisión' : 'Fee') : statement.adjustmentType === 'charge_correction' ? (es ? 'Corrección de cargo' : 'Charge correction') : statement.adjustmentType} · {statement.reason}</p>}{statement.categoryId && <p>{es ? 'Categoría de gasto' : 'Expense category'}: {result.categories?.find(category => category.id === statement.categoryId)?.name || statement.categoryId} · {es ? 'Clasificación del gasto' : 'Expense classification'}: {statement.classification === 'fixed' ? (es ? 'Fijo' : 'Fixed') : statement.classification === 'variable' ? 'Variable' : statement.classification}</p>}<p>{es ? 'Registrado' : 'Recorded'}: <time dateTime={statement.createdAt}>{formatTime(pageLocale, statement.createdAt)}</time></p></li>)}</ul>}</section>}
    </>}
    {action && (!csrf || (action === 'payment' ? !canPay : action === 'statement' ? !canConfirmStatement : !canCorrect)) && <p role="alert">{es ? 'Acción no disponible.' : 'Action unavailable.'} <Link href={returnHref}>{es ? 'Volver' : 'Back'}</Link></p>}
  </div>
}

function ReviewRows({ rows }: { rows: { label: string; value: string }[] }) {
  return <dl className="grid gap-x-6 gap-y-1 sm:grid-cols-2 [&_dt]:text-muted-foreground [&_dd]:mb-2 [&_dd]:break-words [&_dd]:font-medium">{rows.map((row, index) => <Fragment key={`${row.label}-${index}`}><dt>{row.label}</dt><dd>{row.value}</dd></Fragment>)}</dl>
}

function CorrectionSection({ workspaceId, cardId, csrf, operationKey, locale, returnHref, onSaved }: { workspaceId: number; cardId: string; csrf: string; operationKey: string; locale: string; returnHref: string; onSaved: () => void }) {
  const es = locale === 'es'
  const [draft, setDraft] = useState({ amount: '', effectiveOn: '', reason: '' })
  const [review, setReview] = useState<CardReview | null>(null)
  const [unknown, setUnknown] = useState(false)
  const [failure, setFailure] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const alertRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (failure) alertRef.current?.focus() }, [failure])
  const cardDraft = (): CardDraft => ({ name: '', currency: '', amount: draft.amount, openingOn: '', effectiveOn: draft.effectiveOn, reference: '', reason: draft.reason, attested: false, evidenceFileId: '', operationKey })
  const reviewDraft = async (event?: FormEvent) => {
    event?.preventDefault()
    if (busy) return
    setFailure(null); setBusy(true)
    try {
      const outcome = await reviewCard({ data: { workspaceId, cardId, csrf, locale: es ? 'es' : 'en', draft: cardDraft() } })
      if (outcome.status === 'review') { setReview(outcome.review); setUnknown(false); return }
      if (outcome.statusCode === 401) { goToLogin(returnHref); return }
      setFailure(outcome.message)
    } catch { setFailure(es ? 'Los datos de la tarjeta no están disponibles. Se conserva el borrador.' : 'Card details are unavailable. Your draft is retained.') } finally { setBusy(false) }
  }
  const confirm = async () => {
    if (busy || unknown || !review) return
    setFailure(null); setBusy(true)
    try {
      const outcome = await saveCard({ data: { workspaceId, cardId, csrf, locale: es ? 'es' : 'en', draft: cardDraft(), preconditions: review.preconditions } })
      if (outcome.status === 'saved') { setDraft({ amount: '', effectiveOn: '', reason: '' }); setReview(null); setUnknown(false); setFailure(null); onSaved(); return }
      if (outcome.status === 'unknown') { setUnknown(true); setFailure(es ? 'Resultado sin confirmar. Revisa el historial antes de volver a registrar la operación.' : 'Result unconfirmed. Check the history before recording this operation again.'); return }
      if (outcome.statusCode === 401) { goToLogin(returnHref); return }
      setReview(null); setUnknown(false); setFailure(outcome.message)
    } catch { setUnknown(true); setFailure(es ? 'Resultado sin confirmar. Revisa el historial antes de volver a registrar la operación.' : 'Result unconfirmed. Check the history before recording this operation again.') } finally { setBusy(false) }
  }
  const editDraft = () => { setReview(null); setUnknown(false); setFailure(null) }
  const cancel = () => { setDraft({ amount: '', effectiveOn: '', reason: '' }); setReview(null); setUnknown(false); setFailure(null) }
  return <section className="max-w-xl space-y-3">
    <Link href={returnHref} onClick={cancel}>{es ? 'Cancelar y volver a la tarjeta' : 'Cancel and return to card'}</Link>
    <h2 className="text-xl font-semibold">{review ? (es ? 'Revisar corrección' : 'Review correction') : (es ? 'Corregir deuda inicial' : 'Correct opening liability')}</h2>
    {failure && <div ref={alertRef} tabIndex={-1} role="alert" id="correction-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{failure}</div>}
    {review ? <>
      {unknown ? null : <>
        {review.cardName && <p>{es ? 'Tarjeta' : 'Card'}: {review.cardName}</p>}
        {review.notices.map(notice => <p key={notice}>{notice}</p>)}
        <ReviewRows rows={review.previewRows} />
        <ReviewRows rows={review.rows} />
        {review.notes.map(note => <p key={note}>{note}</p>)}
        <div className="flex flex-wrap gap-2"><Button type="button" name="cardAction" value="confirm" disabled={busy} onClick={() => { void confirm() }}>{es ? 'Confirmar corrección' : 'Confirm correction'}</Button><Button type="button" variant="outline" name="cardAction" value="edit" disabled={busy} onClick={editDraft}>{es ? 'Editar borrador' : 'Edit draft'}</Button></div>
      </>}
    </> : <form className="space-y-4" onSubmit={event => { void reviewDraft(event) }}>
      <p>{es ? 'Introduce la deuda inicial corregida, no la diferencia.' : 'Enter the corrected opening liability, not the difference.'}</p>
      <div><label htmlFor="correction-amount">{es ? 'Deuda inicial corregida' : 'Corrected opening liability'}</label><Input id="correction-amount" name="amount" inputMode="decimal" required aria-describedby={failure ? 'correction-error' : undefined} value={draft.amount} onChange={event => setDraft(previous => ({ ...previous, amount: event.target.value }))} /></div>
      <div><label htmlFor="correction-date">{es ? 'Fecha efectiva' : 'Effective date'}</label><Input id="correction-date" name="effectiveOn" type="date" required aria-describedby={failure ? 'correction-error' : undefined} value={draft.effectiveOn} onChange={event => setDraft(previous => ({ ...previous, effectiveOn: event.target.value }))} /></div>
      <div><label htmlFor="correction-reason">{es ? 'Motivo' : 'Reason'}</label><Input id="correction-reason" name="reason" required aria-describedby={failure ? 'correction-error' : undefined} value={draft.reason} onChange={event => setDraft(previous => ({ ...previous, reason: event.target.value }))} /></div>
      <Button type="submit" name="cardAction" value="review" disabled={busy} aria-busy={busy || undefined}>{es ? 'Revisar corrección' : 'Review correction'}</Button>
    </form>}
  </section>
}

function PaymentSection({ workspaceId, cardId, csrf, operationKey, locale, returnHref, onSaved }: { workspaceId: number; cardId: string; csrf: string; operationKey: string; locale: string; returnHref: string; onSaved: () => void }) {
  const es = locale === 'es'
  const [started, setStarted] = useState(false)
  const [accounts, setAccounts] = useState<{ id: string; name: string; currency: string }[]>([])
  const [warning, setWarning] = useState<string | null>(null)
  const [draft, setDraft] = useState({ accountId: '', amount: '', effectiveOn: '', reference: '', reason: '' })
  const [review, setReview] = useState<CardStatementReview | null>(null)
  const [unknown, setUnknown] = useState(false)
  const [failure, setFailure] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const alertRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (failure) alertRef.current?.focus() }, [failure])
  const start = async () => {
    if (busy) return
    setFailure(null); setBusy(true)
    try {
      const outcome = await loadCardStatementForm({ data: { workspaceId, cardId, kind: 'cardPayment', locale: es ? 'es' : 'en' } })
      if (outcome.status === 'ok') {
        setAccounts(outcome.accounts ?? []); setWarning(outcome.warning ?? null); setStarted(true); return
      }
      if (outcome.statusCode === 401) { goToLogin(returnHref); return }
      setFailure(outcome.message)
    } catch { setFailure(es ? 'Los datos de la tarjeta no están disponibles.' : 'Card details are unavailable.') } finally { setBusy(false) }
  }
  useEffect(() => { void start() }, [workspaceId, cardId])
  const statementDraft = (): CardStatementDraft => ({ ...draft, operationKey })
  const reviewDraft = async (event?: FormEvent) => {
    event?.preventDefault()
    if (busy) return
    setFailure(null); setBusy(true)
    try {
      const outcome = await previewCardStatement({ data: { workspaceId, cardId, csrf, locale: es ? 'es' : 'en', kind: 'cardPayment', draft: statementDraft() } })
      if (outcome.status === 'review') { setReview(outcome.review); setUnknown(false); return }
      if (outcome.statusCode === 401) { goToLogin(returnHref); return }
      setFailure(outcome.message)
    } catch { setFailure(es ? 'La vista previa no está disponible. Se conserva el borrador.' : 'Preview is unavailable. Your draft is retained.') } finally { setBusy(false) }
  }
  const confirm = async () => {
    if (busy || unknown || !review) return
    setFailure(null); setBusy(true)
    try {
      const outcome = await saveCardStatement({ data: { workspaceId, cardId, csrf, locale: es ? 'es' : 'en', kind: 'cardPayment', draft: statementDraft(), preconditions: review.preconditions } })
      if (outcome.status === 'saved') { setDraft({ accountId: '', amount: '', effectiveOn: '', reference: '', reason: '' }); setReview(null); setUnknown(false); setFailure(null); setStarted(false); setWarning(null); onSaved(); return }
      if (outcome.status === 'unknown') { setUnknown(true); setFailure(es ? 'Resultado sin confirmar. Revisa el historial antes de volver a registrar la operación.' : 'Result unconfirmed. Check the history before recording this operation again.'); return }
      if (outcome.statusCode === 401) { goToLogin(returnHref); return }
      setReview(null); setUnknown(false); setFailure(outcome.message)
    } catch { setUnknown(true); setFailure(es ? 'Resultado sin confirmar. Revisa el historial antes de volver a registrar la operación.' : 'Result unconfirmed. Check the history before recording this operation again.') } finally { setBusy(false) }
  }
  const editDraft = () => { setReview(null); setUnknown(false); setFailure(null) }
  const cancel = () => { setStarted(false); setDraft({ accountId: '', amount: '', effectiveOn: '', reference: '', reason: '' }); setReview(null); setUnknown(false); setFailure(null); setWarning(null) }
  const selectedAvailable = accounts.some(account => account.id === draft.accountId)
  return <section className="max-w-xl space-y-3">
    <Link href={returnHref} onClick={cancel}>{es ? 'Cancelar y volver a la tarjeta' : 'Cancel and return to card'}</Link>
    <h2 className="text-xl font-semibold">{es ? 'Registrar pago de tarjeta' : 'Record card payment'}</h2>
    <p>{es ? 'Registra el pago después de realizarlo. Esta acción no envía dinero al emisor.' : 'Record the payment after making it. This action does not send money to the issuer.'}</p>
    {failure && <div ref={alertRef} tabIndex={-1} role="alert" id="payment-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{failure}</div>}
    {warning && <p role="alert">{warning}</p>}
    {!started ? failure ? <Button type="button" name="step" value="start" disabled={busy} onClick={() => { void start() }}>{es ? 'Registrar pago' : 'Record payment'}</Button> : <p role="status">{es ? 'Cargando cuentas…' : 'Loading accounts…'}</p> : review ? <>
      {unknown ? null : <>
        {review.needsAdjustment && review.adjustmentAlert && <p role="alert">{review.adjustmentAlert}</p>}
        <p>{es ? 'Moneda' : 'Currency'}: {review.currency}</p>
        <ReviewRows rows={review.rows} />
        <p>{review.note}</p>
        <div className="flex flex-wrap gap-2"><Button type="button" name="step" value="confirm" disabled={busy} onClick={() => { void confirm() }}>{es ? 'Confirmar' : 'Confirm'}</Button><Button type="button" variant="outline" name="step" value="edit" disabled={busy} onClick={editDraft}>{es ? 'Editar borrador' : 'Edit draft'}</Button></div>
      </>}
    </> : <form className="space-y-4" onSubmit={event => { void reviewDraft(event) }}>
      <div><label htmlFor="payment-account">{es ? 'Cuenta bancaria' : 'Bank account'}</label><select id="payment-account" name="accountId" required className="min-h-11 w-full rounded border bg-background px-3" aria-describedby={failure ? 'payment-error' : undefined} value={draft.accountId} onChange={event => setDraft(previous => ({ ...previous, accountId: event.target.value }))}><option value="">{es ? 'Selecciona una cuenta' : 'Select an account'}</option>{accounts.map(account => <option key={account.id} value={account.id}>{account.name} · {account.currency}</option>)}{draft.accountId && !selectedAvailable && <option value={draft.accountId}>{es ? 'Cuenta seleccionada anteriormente (no disponible)' : 'Previously selected account (unavailable)'}</option>}</select></div>
      <div><label htmlFor="payment-amount">{es ? 'Importe del pago' : 'Payment amount'}</label><Input id="payment-amount" name="amount" inputMode="decimal" required aria-describedby={failure ? 'payment-error' : undefined} value={draft.amount} onChange={event => setDraft(previous => ({ ...previous, amount: event.target.value }))} /></div>
      <div><label htmlFor="payment-date">{es ? 'Fecha del pago' : 'Payment date'}</label><Input id="payment-date" name="effectiveOn" type="date" required aria-describedby={failure ? 'payment-error' : undefined} value={draft.effectiveOn} onChange={event => setDraft(previous => ({ ...previous, effectiveOn: event.target.value }))} /></div>
      <div><label htmlFor="payment-reference">{es ? 'Referencia del pago' : 'Payment reference'}</label><Input id="payment-reference" name="reference" required aria-describedby={failure ? 'payment-error' : undefined} value={draft.reference} onChange={event => setDraft(previous => ({ ...previous, reference: event.target.value }))} /></div>
      <div><label htmlFor="payment-reason">{es ? 'Motivo (si es obligatorio)' : 'Reason (if required)'}</label><Input id="payment-reason" name="reason" value={draft.reason} onChange={event => setDraft(previous => ({ ...previous, reason: event.target.value }))} /></div>
      <Button type="submit" name="step" value="review" disabled={busy} aria-busy={busy || undefined}>{es ? 'Revisar' : 'Review'}</Button>
    </form>}
  </section>
}

function StatementSection({ workspaceId, cardId, csrf, operationKey, locale, returnHref, categories, onSaved }: { workspaceId: number; cardId: string; csrf: string; operationKey: string; locale: string; returnHref: string; categories: { id: string; name: string; archived: boolean }[] | null; onSaved: () => void }) {
  const es = locale === 'es'
  const [draft, setDraft] = useState({ statementOn: '', issuerBalance: '', availableCredit: '', annualRate: '', minimumPayment: '', dueOn: '', reference: '', adjustmentType: '', categoryId: '', classification: '', reason: '' })
  const [difference, setDifference] = useState('')
  const [review, setReview] = useState<CardStatementReview | null>(null)
  const [unknown, setUnknown] = useState(false)
  const [failure, setFailure] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const alertRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (failure) alertRef.current?.focus() }, [failure])
  const kind: CardStatementKind = 'cardStatement'
  const statementDraft = (): CardStatementDraft => ({ ...draft, operationKey })
  const reviewDraft = async (event?: FormEvent) => {
    event?.preventDefault()
    if (busy) return
    setFailure(null); setBusy(true)
    try {
      const outcome = await previewCardStatement({ data: { workspaceId, cardId, csrf, locale: es ? 'es' : 'en', kind, draft: statementDraft() } })
      if (outcome.status === 'review') { setReview(outcome.review); setUnknown(false); return }
      if (outcome.statusCode === 401) { goToLogin(returnHref); return }
      setFailure(outcome.message)
    } catch { setFailure(es ? 'La vista previa no está disponible. Se conserva el borrador.' : 'Preview is unavailable. Your draft is retained.') } finally { setBusy(false) }
  }
  const confirm = async () => {
    if (busy || unknown || !review) return
    setFailure(null); setBusy(true)
    try {
      const outcome = await saveCardStatement({ data: { workspaceId, cardId, csrf, locale: es ? 'es' : 'en', kind, draft: statementDraft(), preconditions: review.preconditions } })
      if (outcome.status === 'saved') { setDraft({ statementOn: '', issuerBalance: '', availableCredit: '', annualRate: '', minimumPayment: '', dueOn: '', reference: '', adjustmentType: '', categoryId: '', classification: '', reason: '' }); setReview(null); setUnknown(false); setFailure(null); onSaved(); return }
      if (outcome.status === 'unknown') { setUnknown(true); setFailure(es ? 'Resultado sin confirmar. Revisa el historial antes de volver a registrar la operación.' : 'Result unconfirmed. Check the history before recording this operation again.'); return }
      if (outcome.statusCode === 401) { goToLogin(returnHref); return }
      setReview(null); setUnknown(false); setFailure(outcome.message)
    } catch { setUnknown(true); setFailure(es ? 'Resultado sin confirmar. Revisa el historial antes de volver a registrar la operación.' : 'Result unconfirmed. Check the history before recording this operation again.') } finally { setBusy(false) }
  }
  const editDraft = () => { setReview(null); setUnknown(false); setFailure(null) }
  const editStatement = () => {
    setDifference('')
    setDraft(previous => ({ ...previous, adjustmentType: '', categoryId: '', classification: '', reason: '' }))
    editDraft()
  }
  const cancel = () => { setDraft({ statementOn: '', issuerBalance: '', availableCredit: '', annualRate: '', minimumPayment: '', dueOn: '', reference: '', adjustmentType: '', categoryId: '', classification: '', reason: '' }); setReview(null); setUnknown(false); setFailure(null) }
  const setField = (key: keyof typeof draft, value: string) => setDraft(previous => ({ ...previous, [key]: value }))
  return <section className="max-w-3xl space-y-3">
    <Link href={returnHref} onClick={cancel}>{es ? 'Cancelar y volver a la tarjeta' : 'Cancel and return to card'}</Link>
    <h2 className="text-xl font-semibold">{es ? 'Comparar extracto' : 'Compare statement'}</h2>
    <p>{es ? 'Opcional: comparar no registra ni revierte un pago. La tasa y el pago mínimo son informativos; el mínimo no es el capital total.' : 'Optional: comparison does not record or reverse a payment. The rate and minimum payment are informational; the minimum is not the full principal.'}</p>
    {failure && <div ref={alertRef} tabIndex={-1} role="alert" id="statement-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{failure}</div>}
    {review ? <>
      {unknown ? null : <>
        <h3 className="text-lg font-semibold">{es ? 'Revisa antes de confirmar' : 'Review before confirming'}</h3>
        <p>{es ? 'Moneda' : 'Currency'}: {review.currency}</p>
        <ReviewRows rows={review.rows} />
        <p>{review.note}</p>
        {review.needsAdjustment && review.adjustmentAlert && <p role="alert">{review.adjustmentAlert}</p>}
        <div className="flex flex-wrap gap-2">{review.needsAdjustment && <Button type="button" onClick={() => { setDifference(review.difference ?? ''); editDraft() }}>{es ? 'Explicar diferencia' : 'Explain difference'}</Button>}{!review.needsAdjustment && <Button type="button" name="step" value="confirm" disabled={busy} onClick={() => { void confirm() }}>{es ? 'Confirmar' : 'Confirm'}</Button>}<Button type="button" variant="outline" name="step" value="edit" disabled={busy} onClick={editStatement}>{es ? 'Editar borrador' : 'Edit draft'}</Button></div>
      </>}
    </> : <form className="grid gap-4 sm:grid-cols-2" onSubmit={event => { void reviewDraft(event) }}>
      {!difference ? <>
      <div><label htmlFor="statement-date">{es ? 'Fecha del extracto' : 'Statement date'}</label><Input id="statement-date" name="statementOn" type="date" required aria-describedby={failure ? 'statement-error' : undefined} value={draft.statementOn} onChange={event => setField('statementOn', event.target.value)} /></div>
      <div><label htmlFor="statement-balance">{es ? 'Saldo del emisor' : 'Issuer balance'}</label><Input id="statement-balance" name="issuerBalance" inputMode="decimal" required aria-describedby={failure ? 'statement-error' : undefined} value={draft.issuerBalance} onChange={event => setField('issuerBalance', event.target.value)} /></div>
      <div><label htmlFor="statement-credit">{es ? 'Crédito disponible' : 'Available credit'}</label><Input id="statement-credit" name="availableCredit" inputMode="decimal" required aria-describedby={failure ? 'statement-error' : undefined} value={draft.availableCredit} onChange={event => setField('availableCredit', event.target.value)} /></div>
      <div><label htmlFor="statement-rate">{es ? 'Tasa anual (informativa)' : 'Annual rate (informational)'}</label><Input id="statement-rate" name="annualRate" inputMode="decimal" value={draft.annualRate} onChange={event => setField('annualRate', event.target.value)} /></div>
      <div><label htmlFor="statement-minimum">{es ? 'Pago mínimo del emisor (informativo)' : 'Issuer minimum payment (informational)'}</label><Input id="statement-minimum" name="minimumPayment" inputMode="decimal" value={draft.minimumPayment} onChange={event => setField('minimumPayment', event.target.value)} /></div>
      <div><label htmlFor="statement-due">{es ? 'Fecha de vencimiento del mínimo' : 'Minimum payment due date'}</label><Input id="statement-due" name="dueOn" type="date" value={draft.dueOn} onChange={event => setField('dueOn', event.target.value)} /></div>
      <div><label htmlFor="statement-reference">{es ? 'Referencia de respaldo' : 'Support reference'}</label><Input id="statement-reference" name="reference" required aria-describedby={failure ? 'statement-error' : undefined} value={draft.reference} onChange={event => setField('reference', event.target.value)} /></div>
      </> : <>
      <Button type="button" variant="outline" onClick={editStatement}>{es ? 'Editar extracto' : 'Edit statement'}</Button>
      <p>{es ? 'Diferencia pendiente' : 'Pending difference'} · <strong>{difference}</strong></p>
      <div><label htmlFor="statement-adjustment">{es ? 'Tipo de ajuste, si es necesario' : 'Adjustment type, if needed'}</label><select id="statement-adjustment" name="adjustmentType" required className="min-h-11 w-full rounded border bg-background px-3" value={draft.adjustmentType} onChange={event => setDraft({ ...draft, adjustmentType: event.target.value, categoryId: '', classification: '' })}><option value="">{es ? 'Ninguno' : 'None'}</option>{!difference.startsWith('-') && <><option value="interest">{es ? 'Interés' : 'Interest'}</option><option value="fee">{es ? 'Comisión' : 'Fee'}</option></>}<option value="charge_correction">{es ? 'Corrección de cargo' : 'Charge correction'}</option></select></div>
      {(draft.adjustmentType === 'interest' || draft.adjustmentType === 'fee') && (categories ? <>
        <p>{es ? 'Los intereses y comisiones requieren una categoría y clasificación de gasto. Déjalas vacías para una corrección de cargo o saldos iguales.' : 'Interest and fees require an expense category and classification. Leave both blank for a charge correction or matching balance.'}</p>
        <div><label htmlFor="statement-category">{es ? 'Categoría de gasto' : 'Expense category'}</label><select required id="statement-category" name="categoryId" className="min-h-11 w-full rounded border bg-background px-3" value={draft.categoryId} onChange={event => setField('categoryId', event.target.value)}><option value="">{es ? 'Ninguna' : 'None'}</option>{categories.filter(category => !category.archived).map(category => <option key={category.id} value={category.id}>{category.name}</option>)}</select></div>
        <div><label htmlFor="statement-classification">{es ? 'Clasificación del gasto' : 'Expense classification'}</label><select required id="statement-classification" name="classification" className="min-h-11 w-full rounded border bg-background px-3" value={draft.classification} onChange={event => setField('classification', event.target.value)}><option value="">{es ? 'Ninguna' : 'None'}</option><option value="fixed">{es ? 'Fijo' : 'Fixed'}</option><option value="variable">Variable</option></select></div>
      </> : <p role="status">{es ? 'Las categorías de gasto no están disponibles. Puedes continuar y editar la comparación si es necesario.' : 'Expense categories are unavailable. You can continue and edit the comparison if needed.'}</p>)}
      <div><label htmlFor="statement-reason">{es ? 'Motivo de la diferencia' : 'Mismatch reason'}</label><Input id="statement-reason" name="reason" required value={draft.reason} onChange={event => setField('reason', event.target.value)} /></div>
      </>}
      <Button type="submit" name="step" value="review" disabled={busy} aria-busy={busy || undefined}>{es ? 'Revisar comparación' : 'Review comparison'}</Button>
    </form>}
  </section>
}
