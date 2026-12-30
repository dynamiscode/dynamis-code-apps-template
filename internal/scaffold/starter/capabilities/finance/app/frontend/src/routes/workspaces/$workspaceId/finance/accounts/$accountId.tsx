import { sourceKindLabel } from '../../../../../lib/finance-source'
import { ResponsiveRow, ResponsiveTable } from '../../../../../components/ResponsiveTable'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, useLocation, useNavigate, useRouter } from '@tanstack/react-router'
import { z } from 'zod'
import { saveFinanceAccount, loadFinanceDetail } from '../../../../../server/finance-accounts'
import { loadMovementForm, previewMovement, saveMovement, type MovementDraft, type MovementFormContext, type MovementReview } from '../../../../../server/finance-movements'
import { loadTransferForm, previewTransfer, saveTransfer, type TransferFormContext, type TransferReview, type TransferSaveResult } from '../../../../../server/finance-transfers'
import { goToLogin, throwSignedOut } from '../../../../../lib/auth-redirects'
import { Button } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { closingSearch, ClosingReturn } from '../../../../../components/finance-closing-return'
import { comparisonSearch, ComparisonReturn } from '../../../../../components/finance-comparison-return'
import { FinanceEvidence } from '../../../../../components/FinanceEvidence'
import { useLocale } from '../../../../../lib/locale'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/accounts/$accountId')({
  validateSearch: z.object({ ...closingSearch, ...comparisonSearch, positionAsOf: z.string().optional().catch(undefined), archived: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined), saved: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined), movementSaved: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined), page: z.coerce.number().int().min(1).max(10000).optional().catch(undefined) }),
  staleTime: 0,
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadFinanceDetail({ data: { workspaceId, accountId: params.accountId } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/accounts/${encodeURIComponent(params.accountId)}` })
    return result
  },
  component: AccountPage,
})

type MovementTrigger = { direction?: 'in' | 'out'; movementId?: string }
type TransferTrigger = { transferId?: string; destinationAccountId?: string }
type TransferResult = { id: string; sourceMovementId: string; destinationMovementId: string; correction: boolean; destinationAccountId: string }

function AccountPage() {
  const result = Route.useLoaderData()
  const { workspaceId, accountId } = Route.useParams()
  const search = Route.useSearch()
  const pageLocale = useLocale()
  const navigate = useNavigate()
  const router = useRouter()
  const hash = useLocation({ select: (location) => location.hash })
  const [movementTrigger, setMovementTrigger] = useState<MovementTrigger | null>(null)
  const [transferTrigger, setTransferTrigger] = useState<TransferTrigger | null>(null)
  const [transferResult, setTransferResult] = useState<TransferResult | null>(null)
  const [panelKey, setPanelKey] = useState(0)
  const [refreshing, setRefreshing] = useState(false)
  const lastScrolledHash = useRef<string | null>(null)
  const movements = result.status === 'ok' ? result.data.movements : []
  useEffect(() => {
    if (!hash) { lastScrolledHash.current = null; return }
    if (lastScrolledHash.current === hash) return
    let targetId: string
    try { targetId = decodeURIComponent(window.location.hash.slice(1)) } catch { return }
    const target = document.getElementById(targetId)
    if (!target) return
    lastScrolledHash.current = hash
    target.scrollIntoView({ block: 'nearest' })
  }, [hash, movements])
  const params = new URLSearchParams()
  if (search.archived === '1') params.set('archived', '1')
  if ((search.page ?? 1) > 1) params.set('page', String(search.page))
  const back = `/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts${params.toString() ? `?${params}` : ''}`
  if (result.status !== 'ok') return <div><h1>{pageLocale === 'es' ? 'Cuenta no disponible' : 'Account unavailable'}</h1><p>{pageLocale === 'es' ? 'No puedes ver esta cuenta o no existe.' : 'You cannot view this account, or it does not exist.'}</p><a href={back}>{pageLocale === 'es' ? 'Volver a cuentas' : 'Back to accounts'}</a><ClosingReturn workspaceId={workspaceId} search={search} locale={pageLocale}/></div>
  const { account, canUpdate, canRecord, canCorrect: canCorrectAllowed, canTransfer, canCorrectTransfer, locale } = result.data
  const es = locale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const csrf = result.csrf ?? ''
  const accountPath = `/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts/${encodeURIComponent(accountId)}`
  const returnHref = `${accountPath}${params.toString() ? `?${params}` : ''}`
  const canCorrect = canCorrectAllowed && !refreshing
  const openMovement = (trigger: MovementTrigger) => { setMovementTrigger(trigger); setTransferTrigger(null); setPanelKey(previous => previous + 1) }
  const movementColumns = [
    { key: 'date', label: es ? 'Fecha' : 'Date' },
    { key: 'source', label: es ? 'Origen' : 'Source' },
    { key: 'concept', label: es ? 'Concepto' : 'Concept' },
    { key: 'category', label: es ? 'Categoría' : 'Category' },
    { key: 'amount', label: es ? 'Importe' : 'Amount' },
    { key: 'actions', label: es ? 'Acciones' : 'Actions' },
  ]
  const openTransfer = (trigger: TransferTrigger) => { setTransferTrigger(trigger); setMovementTrigger(null); setPanelKey(previous => previous + 1) }
  const onMovementSaved = async () => {
    setMovementTrigger(null)
    setRefreshing(true)
    try {
      await router.invalidate()
      if (search.movementSaved !== '1') {
        await navigate({ to: '/workspaces/$workspaceId/finance/accounts/$accountId', params: { workspaceId, accountId }, search: { ...search, movementSaved: '1' }, hash: 'movements' })
      }
    } finally {
      setRefreshing(false)
    }
  }
  const onAccountSaved = async () => {
    await router.invalidate()
    void navigate({ to: '/workspaces/$workspaceId/finance/accounts/$accountId', params: { workspaceId, accountId }, search: { ...search, saved: '1' } })
  }
  const destinationPath = transferResult?.destinationAccountId ? `/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts/${encodeURIComponent(transferResult.destinationAccountId)}` : ''
  return <div className="space-y-6"><a href={back}>{es ? 'Volver a cuentas' : 'Back to accounts'}</a><ClosingReturn workspaceId={workspaceId} search={search} locale={locale}/><ComparisonReturn workspaceId={workspaceId} search={search} locale={locale}/>{search.positionAsOf && <p><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/position?${new URLSearchParams({ asOf: search.positionAsOf })}`}>{es ? 'Volver a situación financiera' : 'Back to financial position'}</a></p>}
    <header className="space-y-1 [overflow-wrap:anywhere]">
      <h1 className="text-2xl font-bold">{account.name}</h1>
      <p>{t('Current balance', 'Saldo actual')} <strong className="text-xl tabular-nums">{account.balance}</strong></p>
    </header>
    {search.saved === '1' && <p role="status">{es ? 'Cuenta guardada.' : 'Account saved.'}</p>}
    {search.movementSaved === '1' && <p role="status">{es ? 'Movimiento guardado.' : 'Movement saved.'}</p>}
    {canUpdate && csrf && <AccountUpdateSection key={account.revision} workspaceId={Number(workspaceId)} accountId={accountId} csrf={csrf} operationKey={result.operationKey} account={account} locale={locale} onSaved={onAccountSaved} />}
    {canRecord && csrf && <div className="flex flex-wrap gap-2"><Button type="button" name="movementAction" value="start-in" onClick={() => openMovement({ direction: 'in' })}>{es ? 'Registrar ingreso' : 'Record money in'}</Button><Button type="button" name="movementAction" value="start-out" onClick={() => openMovement({ direction: 'out' })}>{es ? 'Registrar gasto' : 'Record money out'}</Button></div>}
    {canTransfer && csrf && <div><Button type="button" variant="outline" name="transferAction" value="start" onClick={() => openTransfer({})}>{es ? 'Transferir fondos' : 'Transfer funds'}</Button></div>}
    {movementTrigger && <MovementPanel key={`movement-${panelKey}`} workspaceId={Number(workspaceId)} accountId={accountId} account={account} returnHref={returnHref} csrf={csrf} trigger={movementTrigger} onSaved={onMovementSaved} onCancel={() => setMovementTrigger(null)} />}
    {transferTrigger && <TransferPanel key={`transfer-${panelKey}`} workspaceId={Number(workspaceId)} accountId={accountId} returnHref={returnHref} csrf={csrf} trigger={transferTrigger} onRecorded={async (saved, review) => { if (!saved.result) return; setTransferResult({ id: saved.result.id, sourceMovementId: saved.result.sourceMovementId, destinationMovementId: saved.result.destinationMovementId, correction: review.correction, destinationAccountId: review.destination.id }); setTransferTrigger(null); await router.invalidate() }} onCancel={() => setTransferTrigger(null)} />}
    {transferResult && <section aria-live="polite" className="max-w-xl space-y-2"><h2 className="text-xl font-semibold">{transferResult.correction ? 'Transfer corrected' : 'Transfer recorded'}</h2><p role="status">{transferResult.correction ? 'The compensating transfer was recorded.' : 'The transfer was recorded.'}</p><p>Transfer: {transferResult.id}</p><ul className="space-y-1"><li><a className="underline underline-offset-2" href={`${accountPath}?movementSaved=1#movement-${encodeURIComponent(transferResult.sourceMovementId)}`}>View source movement</a></li><li><a className="underline underline-offset-2" href={`${destinationPath}#movement-${encodeURIComponent(transferResult.destinationMovementId)}`}>View destination movement</a></li></ul></section>}
    <p>{account.archived ? (es ? 'Archivada' : 'Archived') : (es ? 'Activa' : 'Active')}</p>
    <dl><dt>{es ? 'Saldo inicial' : 'Opening balance'}</dt><dd>{account.openingAmount}</dd><dt>{es ? 'Fecha efectiva' : 'Effective date'}</dt><dd>{account.openingOn}</dd></dl>
    <FinanceEvidence workspaceId={workspaceId} locale={locale} reference={account.openingReference} />
    <section id="movements">
      <h2 className="text-xl font-semibold">{es ? 'Movimientos' : 'Movements'}</h2>
      {movements.length === 0 ? <p>{es ? 'No hay movimientos todavía.' : 'No movements yet.'}</p> : <>
        <ResponsiveTable name={es ? 'Movimientos' : 'Movements'} columns={movementColumns}>
          {movements.map((movement) => {
            const cells = {
              date: movement.date,
              source: movement.sourceType === 'provider_settlement' && movement.settlementId ? <a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/settlements/${encodeURIComponent(movement.settlementId)}${search.positionAsOf ? `?${new URLSearchParams({ positionAsOf: search.positionAsOf })}` : ''}`}>{es ? 'Liquidación bancaria' : 'Bank settlement'}</a>
                : movement.sourceType === 'direct' && movement.direction === 'out' ? t('Account expense', 'Gasto de cuenta')
                : movement.sourceType === 'direct_correction' ? t('Movement correction', 'Corrección de movimiento')
                : sourceKindLabel(movement.sourceType, t),
              concept: <>{movement.description || `${es ? 'Movimiento' : 'Movement'} #${movement.id}`}{movement.counterparty && <p>{es ? 'Contraparte' : 'Counterparty'}: {movement.counterparty}</p>}{movement.reference && <p>{es ? 'Referencia (solo texto)' : 'Reference (text only)'}: {movement.reference}</p>}{movement.reason && <p>{es ? 'Motivo' : 'Reason'}: {movement.reason}</p>}</>,
              category: movement.category,
              amount: movement.amount,
              actions: <div className="flex flex-wrap items-center gap-2 [&_a]:underline [&_button]:h-auto [&_button]:whitespace-normal">
                {movement.originalMovementId ? <span> {movements.some((original) => original.id === movement.originalMovementId) ? <a href={`#movement-${encodeURIComponent(movement.originalMovementId)}`}>{es ? 'Ver movimiento original' : 'View original movement'}</a> : <span>{es ? 'Movimiento original' : 'Original movement'}: {movement.originalMovementId}</span>}</span> : null}
                {movement.transactionId && <a href={`/workspaces/${encodeURIComponent(workspaceId)}/transactions?details=${encodeURIComponent(movement.transactionId)}`}>{es ? 'Ver transacción' : 'View transaction'}</a>}
                {movement.transferId && movement.counterpartAccountId && movement.counterpartMovementId && <a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts/${encodeURIComponent(movement.counterpartAccountId)}#movement-${encodeURIComponent(movement.counterpartMovementId)}`}>{es ? 'Ver otro movimiento' : 'View other movement'}</a>}
                {movement.corrected && <span>{es ? ' Corregido' : ' Corrected'}</span>}
                {canCorrectTransfer && csrf && movement.transferId && movement.direction === 'out' && !movement.originalMovementId && !movement.corrected && <Button type="button" variant="outline" name="transferAction" value="start-correction" onClick={() => openTransfer({ transferId: movement.transferId, destinationAccountId: movement.counterpartAccountId })}>{es ? 'Corregir transferencia' : 'Correct transfer'}</Button>}
                {canCorrect && csrf && movement.sourceType === 'direct' && !movement.corrected && <Button type="button" variant="outline" name="movementAction" value="start-correction" onClick={() => openMovement({ movementId: movement.id })}>{es ? 'Corregir' : 'Correct'}</Button>}
              </div>,
            }
            return <ResponsiveRow key={movement.id} id={`movement-${movement.id}`} columns={movementColumns}
              cells={cells} rowHeader="concept" numeric={['amount']} />
          })}
        </ResponsiveTable>
      </>}
    </section>
  </div>
}

function AccountUpdateSection({ workspaceId, accountId, csrf, operationKey, account, locale, onSaved }: { workspaceId: number; accountId: string; csrf: string; operationKey: string; account: { name: string; archived: boolean; revision: number }; locale: string; onSaved: () => void }) {
  const es = locale === 'es'
  const [name, setName] = useState(account.name)
  const [archived, setArchived] = useState(account.archived ? '1' : '0')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const alertRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error) alertRef.current?.focus() }, [error])
  const submit = async (event: FormEvent) => {
    event.preventDefault()
    if (busy) return
    setError(null); setBusy(true)
    try {
      const outcome = await saveFinanceAccount({ data: { workspaceId, accountId, csrf, locale: es ? 'es' : 'en', operationKey, name, archived: archived === '1', revision: account.revision } })
      if (outcome.status === 'saved') { onSaved(); return }
      if (outcome.statusCode === 401) { goToLogin(`/workspaces/${encodeURIComponent(String(workspaceId))}/finance/accounts/${encodeURIComponent(accountId)}`); return }
      setError(outcome.message)
    } catch {
      setError(es ? 'El resultado es desconocido. Reintenta con el mismo formulario para evitar duplicados.' : 'The result is unknown. Retry using the same form to avoid a duplicate.')
    } finally { setBusy(false) }
  }
  return <details className="max-w-xl space-y-3"><summary className="cursor-pointer font-semibold">{es ? 'Cambiar cuenta' : 'Change account'}</summary>
    {error && <div ref={alertRef} tabIndex={-1} role="alert" id="account-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}
    <form className="space-y-3" onSubmit={event => { void submit(event) }}>
      <div><label htmlFor="account-name">{es ? 'Nombre' : 'Name'}</label><Input id="account-name" name="name" value={name} maxLength={200} required aria-describedby={error ? 'account-error' : undefined} onChange={event => setName(event.target.value)} /></div>
      <div><label htmlFor="account-status">{es ? 'Estado' : 'Status'}</label><select id="account-status" name="archived" className="min-h-11 w-full rounded border bg-background px-3" value={archived} aria-describedby={error ? 'account-error' : undefined} onChange={event => setArchived(event.target.value)}><option value="0">{es ? 'Activa' : 'Active'}</option><option value="1">{es ? 'Archivada' : 'Archived'}</option></select></div>
      <Button type="submit" disabled={busy} aria-busy={busy || undefined}>{es ? 'Guardar cambios' : 'Save changes'}</Button>
    </form>
  </details>
}

function MovementPanel({ workspaceId, accountId, account, returnHref, csrf: routeCsrf, trigger, onSaved, onCancel }: { workspaceId: number; accountId: string; account: { name: string; balance: string; currency: string }; returnHref: string; csrf: string; trigger: MovementTrigger; onSaved: () => void; onCancel: () => void }) {
  const [context, setContext] = useState<MovementFormContext | null>(null)
  const [csrf, setCsrf] = useState(routeCsrf)
  const [draft, setDraft] = useState<MovementDraft | null>(null)
  const [review, setReview] = useState<MovementReview | null>(null)
  const [unknown, setUnknown] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const alertRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error) alertRef.current?.focus() }, [error])
  useEffect(() => {
    let cancelled = false
    void (async () => {
      const loaded = await loadMovementForm({ data: { workspaceId, accountId, direction: trigger.direction, movementId: trigger.movementId } })
      if (cancelled) return
      if (loaded.status === 'signed-out') { goToLogin(returnHref); return }
      if (loaded.status === 'error') { setError(loaded.message); return }
      setCsrf(loaded.csrf ?? routeCsrf)
      setContext(loaded.context)
      setDraft({ direction: loaded.context.direction, amount: '', effectiveOn: '', description: loaded.context.correction ? loaded.context.movement?.description ?? '' : '', categoryId: '', receiptCategory: '', counterparty: '', reference: '', paymentMethod: '', operationKey: loaded.context.operationKey, movementId: loaded.context.movement?.id ?? trigger.movementId ?? '', reason: '' })
    })()
    return () => { cancelled = true }
  }, [workspaceId, accountId, trigger.direction, trigger.movementId, routeCsrf, returnHref])
  type MovementTextField = 'amount' | 'effectiveOn' | 'description' | 'categoryId' | 'receiptCategory' | 'counterparty' | 'reference' | 'paymentMethod' | 'reason'
  const field = (key: MovementTextField) => draft ? draft[key] : ''
  const setField = (key: MovementTextField, value: string) => setDraft(previous => previous ? { ...previous, [key]: value } : previous)
  const payload = () => draft ? { workspaceId, accountId, csrf, direction: draft.direction, amount: draft.amount, effectiveOn: draft.effectiveOn, description: draft.description, categoryId: draft.categoryId, receiptCategory: draft.receiptCategory, counterparty: draft.counterparty, reference: draft.reference, paymentMethod: draft.paymentMethod, operationKey: draft.operationKey, movementId: draft.movementId, reason: draft.reason } : null
  const reviewDraft = async (event?: FormEvent) => {
    event?.preventDefault()
    if (busy || !draft) return
    setError(null); setBusy(true)
    try {
      const data = payload()
      if (!data) return
      const outcome = await previewMovement({ data })
      if (outcome.status === 401) { goToLogin(returnHref); return }
      if (outcome.status !== 200 || !outcome.review) { setError(outcome.message); return }
      setReview(outcome.review); setUnknown(false)
    } catch { setError('Current account details are unavailable. Your draft is retained.') } finally { setBusy(false) }
  }
  const confirm = async () => {
    if (busy || !draft || !review) return
    setError(null); setBusy(true)
    try {
      const data = payload()
      if (!data) return
      const outcome = await saveMovement({ data: { ...data, expectedBalanceMinor: review.expectedBalanceMinor, expectedRevision: review.expectedRevision } })
      if (outcome.status === 401) { goToLogin(returnHref); return }
      if (outcome.status >= 200 && outcome.status < 300 && outcome.result && !outcome.uncertain) { onSaved(); return }
      if (outcome.uncertain) { setUnknown(true); setError(outcome.message ?? 'The result is unknown. Check the same request before starting another.'); return }
      setReview(null); setUnknown(false); setError(outcome.message ?? 'You cannot record this movement. Your draft is retained.')
    } catch { setUnknown(true); setError('The result is unknown. Check the same request before starting another.') } finally { setBusy(false) }
  }
  const editDraft = () => { setReview(null); setUnknown(false); setError(null) }
  if (!draft) return <section className="max-w-xl space-y-3"><a href={returnHref} onClick={onCancel}>Cancel and return to account</a>{error && <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}</section>
  const correction = context?.correction ?? false
  return <section className="max-w-xl space-y-3">
    <a href={returnHref} onClick={onCancel}>Cancel and return to account</a>
    <h2 className="text-xl font-semibold">{correction ? 'Correct movement' : 'Record movement'}</h2>
    {error && <div ref={alertRef} tabIndex={-1} role="alert" id="movement-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}
    {review ? <>
      {unknown ? <>
        <Button type="button" name="movementAction" value="confirm" disabled={busy} onClick={() => { void confirm() }}>Check the same request again</Button>
        <Button type="button" variant="outline" name="movementAction" value="edit" disabled={busy} onClick={editDraft}>Edit draft</Button>
      </> : <>
        <p>Account: {review.account.name}. Current balance: {review.account.balance}.</p>
        <p>{review.correction ? `Correct ${review.movement?.description ?? ''}: ${review.movement?.amount ?? ''}. Reason: ${review.reason}.` : `${review.direction === 'in' ? 'Money in' : 'Money out'}: ${review.amount} ${review.account.currency}. ${review.description}.`}</p>
        <p>Date: {review.effectiveOn}. {review.correction ? `The compensating movement reverses the original amount and will ${review.movement?.direction === 'in' ? 'decrease' : 'increase'} this balance.` : `The balance will ${review.direction === 'in' ? 'increase' : 'decrease'} by this amount.`}</p>
        {!review.correction && <p>Category: {review.category || 'None'}. Counterparty: {review.counterparty || 'None'}. Support reference: {review.reference || 'None'}. Payment method: {review.paymentMethod || 'None'}.</p>}
        <div className="flex flex-wrap gap-2"><Button type="button" name="movementAction" value="confirm" disabled={busy} onClick={() => { void confirm() }}>Confirm movement</Button><Button type="button" variant="outline" name="movementAction" value="edit" disabled={busy} onClick={editDraft}>Edit draft</Button></div>
      </>}
    </> : <form className="space-y-3" onSubmit={event => { void reviewDraft(event) }}>
      <p>Account: {context?.account.name ?? account.name}. Current balance: {context?.account.balance ?? account.balance}.</p>
      {correction ? <>
        <div><label htmlFor="movement-effectiveOn">Correction date</label><Input id="movement-effectiveOn" name="effectiveOn" type="date" required aria-describedby={error ? 'movement-error' : undefined} value={field('effectiveOn')} onChange={event => setField('effectiveOn', event.target.value)} /></div>
        <div><label htmlFor="movement-reason">Reason</label><Input id="movement-reason" name="reason" required aria-describedby={error ? 'movement-error' : undefined} value={field('reason')} onChange={event => setField('reason', event.target.value)} /></div>
      </> : <>
        <p>Direction: {draft.direction === 'out' ? 'Money out' : 'Money in'}</p>
        <div><label htmlFor="movement-amount">Amount ({context?.account.currency ?? account.currency})</label><Input id="movement-amount" name="amount" inputMode="decimal" required aria-describedby={error ? 'movement-error' : undefined} value={field('amount')} onChange={event => setField('amount', event.target.value)} /></div>
        <div><label htmlFor="movement-date">Date</label><Input id="movement-date" name="effectiveOn" type="date" required aria-describedby={error ? 'movement-error' : undefined} value={field('effectiveOn')} onChange={event => setField('effectiveOn', event.target.value)} /></div>
        <div><label htmlFor="movement-description">Concept</label><Input id="movement-description" name="description" required aria-describedby={error ? 'movement-error' : undefined} value={field('description')} onChange={event => setField('description', event.target.value)} /></div>
        {draft.direction === 'out' ? <div><label htmlFor="movement-category">Expense category</label><select id="movement-category" name="categoryId" required className="min-h-11 w-full rounded border bg-background px-3" aria-describedby={error ? 'movement-error' : undefined} value={field('categoryId')} onChange={event => setField('categoryId', event.target.value)}><option value="">Select an option</option>{context?.categories.filter(item => !item.archived).map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></div> : <div><label htmlFor="movement-receiptCategory">Receipt category</label><Input id="movement-receiptCategory" name="receiptCategory" required aria-describedby={error ? 'movement-error' : undefined} value={field('receiptCategory')} onChange={event => setField('receiptCategory', event.target.value)} /></div>}
        <div><label htmlFor="movement-counterparty">Counterparty</label><Input id="movement-counterparty" name="counterparty" value={field('counterparty')} onChange={event => setField('counterparty', event.target.value)} /></div>
        <div><label htmlFor="movement-reference">Support reference</label><Input id="movement-reference" name="reference" value={field('reference')} onChange={event => setField('reference', event.target.value)} /></div>
        <div><label htmlFor="movement-paymentMethod">Payment method</label><select id="movement-paymentMethod" name="paymentMethod" required className="min-h-11 w-full rounded border bg-background px-3" aria-describedby={error ? 'movement-error' : undefined} value={field('paymentMethod')} onChange={event => setField('paymentMethod', event.target.value)}><option value="">Select an option</option>{context?.methods.filter(item => item.enabled).map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></div>
      </>}
      <Button type="submit" name="movementAction" value="review" disabled={busy} aria-busy={busy || undefined}>Review</Button>
    </form>}
  </section>
}

function TransferPanel({ workspaceId, accountId, returnHref, csrf: routeCsrf, trigger, onRecorded, onCancel }: { workspaceId: number; accountId: string; returnHref: string; csrf: string; trigger: TransferTrigger; onRecorded: (saved: TransferSaveResult, review: TransferReview) => void; onCancel: () => void }) {
  const [context, setContext] = useState<TransferFormContext | null>(null)
  const [csrf, setCsrf] = useState(routeCsrf)
  const [destinationAccountId, setDestinationAccountId] = useState('')
  const [amount, setAmount] = useState('')
  const [effectiveOn, setEffectiveOn] = useState('')
  const [reason, setReason] = useState('')
  const [operationKey, setOperationKey] = useState('')
  const [transferId, setTransferId] = useState('')
  const [review, setReview] = useState<TransferReview | null>(null)
  const [unknown, setUnknown] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const alertRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error) alertRef.current?.focus() }, [error])
  useEffect(() => {
    let cancelled = false
    void (async () => {
      const loaded = await loadTransferForm({ data: { workspaceId, accountId, transferId: trigger.transferId } })
      if (cancelled) return
      if (loaded.status === 'signed-out') { goToLogin(returnHref); return }
      if (loaded.status === 'error') { setError(loaded.message); return }
      setCsrf(loaded.csrf ?? routeCsrf)
      setContext(loaded.context)
      setDestinationAccountId(loaded.context.destinationAccountId || trigger.destinationAccountId || '')
      setTransferId(loaded.context.transferId || trigger.transferId || '')
      setOperationKey(loaded.context.operationKey)
      setAmount('')
      setEffectiveOn('')
      setReason('')
    })()
    return () => { cancelled = true }
  }, [workspaceId, accountId, trigger.transferId, trigger.destinationAccountId, routeCsrf, returnHref])
  const payload = () => ({ workspaceId, accountId, csrf, transferId, destinationAccountId, amount: context?.correction ? '' : amount, effectiveOn, reason: context?.correction ? reason : '', operationKey })
  const refreshAccounts = async () => {
    if (busy || !context || context.correction || context.destinationAccounts.length) return
    setError(null)
    setBusy(true)
    try {
      const loaded = await loadTransferForm({ data: { workspaceId, accountId } })
      if (loaded.status === 'signed-out') { goToLogin(returnHref); return }
      if (loaded.status === 'error') { setError(loaded.message); return }
      if (!loaded.context.destinationAccounts.length) {
        setError('No matching accounts yet. Check the currency and try again.')
        return
      }
      setContext(loaded.context)
      setCsrf(loaded.csrf ?? routeCsrf)
      setOperationKey(loaded.context.operationKey)
      requestAnimationFrame(() => document.getElementById('transfer-destination')?.focus())
    } catch {
      setError('Could not refresh accounts. Try again.')
    } finally { setBusy(false) }
  }
  const reviewTransfer = async (event?: FormEvent) => {
    event?.preventDefault()
    if (busy || !context) return
    setError(null); setBusy(true)
    try {
      const outcome = await previewTransfer({ data: payload() })
      if (outcome.status === 401) { goToLogin(returnHref); return }
      if (outcome.status !== 200 || !outcome.review) { setError(outcome.message); return }
      setReview(outcome.review); setUnknown(false)
    } catch { setError('Account details are unavailable. Your draft is retained.') } finally { setBusy(false) }
  }
  const confirm = async () => {
    if (busy || !review) return
    setError(null); setBusy(true)
    try {
      const outcome = await saveTransfer({ data: { ...payload(), expectedBalanceMinor: review.expectedBalanceMinor, expectedRevision: review.expectedRevision, expectedDestinationBalanceMinor: review.expectedDestinationBalanceMinor, expectedDestinationRevision: review.expectedDestinationRevision } })
      if (outcome.status === 401) { goToLogin(returnHref); return }
      if (outcome.status >= 200 && outcome.status < 300 && outcome.result && !outcome.uncertain) { onRecorded(outcome, review); return }
      if (outcome.uncertain) { setUnknown(true); setError(outcome.message ?? 'The result is unknown. Check the same request before starting another.'); return }
      setReview(null); setUnknown(false); setError(outcome.message ?? 'You cannot submit this transfer. Your draft is retained.')
    } catch { setUnknown(true); setError('The result is unknown. Check the same request before starting another.') } finally { setBusy(false) }
  }
  const editDraft = () => { setReview(null); setUnknown(false); setError(null) }
  if (!context) return <section className="max-w-xl space-y-3"><a href={returnHref} onClick={onCancel}>Cancel and return to account</a>{error && <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}</section>
  const correction = context.correction
  return <section className="max-w-xl space-y-3">
    <a href={returnHref} onClick={onCancel}>Cancel and return to account</a>
    <h2 className="text-xl font-semibold">{correction ? 'Correct transfer' : 'Transfer funds'}</h2>
    {error && <div ref={alertRef} tabIndex={-1} role="alert" id="transfer-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}
    {review ? <>
      {unknown ? <>
        <Button type="button" name="transferAction" value="confirm" disabled={busy} onClick={() => { void confirm() }}>Check the same request again</Button>
        <Button type="button" variant="outline" name="transferAction" value="edit" disabled={busy} onClick={editDraft}>Edit draft</Button>
      </> : <>
        <p>Source: {review.source.name}. Current balance: {review.source.balance}.</p>
        <p>Destination: {review.destination.name}. Current balance: {review.destination.balance}.</p>
        <p>{review.correction ? `Original source movement: ${review.movement?.amount ?? ''}. The correction reverses both effects: ${review.source.name} will ${review.movement?.direction === 'out' ? 'increase' : 'decrease'} and ${review.destination.name} will ${review.movement?.direction === 'out' ? 'decrease' : 'increase'} by the same amount. Reason: ${review.reason}.` : `${review.source.name} will decrease by ${review.amount}. ${review.destination.name} will increase by ${review.amount}.`}</p>
        <p>Date: {review.effectiveOn}.</p>
        <div className="flex flex-wrap gap-2"><Button type="button" name="transferAction" value="confirm" disabled={busy} onClick={() => { void confirm() }}>Confirm transfer</Button><Button type="button" variant="outline" name="transferAction" value="edit" disabled={busy} onClick={editDraft}>Edit draft</Button></div>
      </>}
    </> : <form className="space-y-3" onSubmit={event => { void reviewTransfer(event) }}>
      <p>Source account: {context.source.name}. Current balance: {context.source.balance}.</p>
      {correction ? <>
        <div><label htmlFor="transfer-effectiveOn">Correction date</label><Input id="transfer-effectiveOn" name="effectiveOn" type="date" required aria-describedby={error ? 'transfer-error' : undefined} value={effectiveOn} onChange={event => setEffectiveOn(event.target.value)} /></div>
        <div><label htmlFor="transfer-reason">Reason</label><Input id="transfer-reason" name="reason" required aria-describedby={error ? 'transfer-error' : undefined} value={reason} onChange={event => setReason(event.target.value)} /></div>
      </> : <>
        <div><label htmlFor="transfer-destination">Destination account</label><select id="transfer-destination" name="destinationAccountId" required className="min-h-11 w-full rounded border bg-background px-3" aria-describedby={error ? 'transfer-error' : undefined} value={destinationAccountId} onChange={event => setDestinationAccountId(event.target.value)}><option value="">Select an account</option>{context.destinationAccounts.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></div>
        {context.destinationAccounts.length === 0 && <div className="space-y-2">
          <p>{'You need another active account in'} {context.source.currency}. {'Create one or ask an administrator, then refresh this list.'}</p>
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            <a className="inline-flex min-h-11 items-center underline" href={`/workspaces/${workspaceId}/finance/accounts`} target="_blank" rel="noopener noreferrer">{'Open accounts in a new tab'}</a>
            <Button type="button" variant="outline" disabled={busy} aria-busy={busy} onClick={refreshAccounts}>{'Refresh accounts'}</Button>
          </div>
        </div>}
        <div><label htmlFor="transfer-amount">Amount ({context.source.currency})</label><Input id="transfer-amount" name="amount" inputMode="decimal" required aria-describedby={error ? 'transfer-error' : undefined} value={amount} onChange={event => setAmount(event.target.value)} /></div>
        <div><label htmlFor="transfer-date">Date</label><Input id="transfer-date" name="effectiveOn" type="date" required aria-describedby={error ? 'transfer-error' : undefined} value={effectiveOn} onChange={event => setEffectiveOn(event.target.value)} /></div>
      </>}
      <Button type="submit" name="transferAction" value="review" disabled={busy || (!correction && !context.destinationAccounts.length)} aria-busy={busy || undefined}>Review transfer</Button>
    </form>}
  </section>
}
