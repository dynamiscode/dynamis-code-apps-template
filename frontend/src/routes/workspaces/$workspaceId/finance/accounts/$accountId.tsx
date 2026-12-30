import { sourceKindLabel } from '../../../../../lib/finance-source'
import { ResponsiveRow, ResponsiveTable } from '../../../../../components/ResponsiveTable'
import { Dialog } from '../../../../../components/ui/dialog'
import { formLabelClass } from '../../../../../lib/table-classes'
import { uncertainWrite } from '../../../../../lib/transaction-flow'
import { accountPreview } from '../../../../../lib/account-preview'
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
import { ServerColumnSelector, visibleColumnPrefs, type ListColumnsState } from '../../../../../components/ColumnSelector'
import { loadWorkspaceListColumns } from '../../../../../server/list-views'
import { useLocale } from '../../../../../lib/locale'
import { InternalLink as Link } from '../-internal-link'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/accounts/$accountId')({
  validateSearch: z.object({ ...closingSearch, ...comparisonSearch, positionAsOf: z.string().optional().catch(undefined), archived: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined), saved: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined), movementSaved: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined), page: z.coerce.number().int().min(1).max(10000).optional().catch(undefined) }),
  staleTime: 0,
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const, columns: null }
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/accounts/${encodeURIComponent(params.accountId)}`
    const [result, columnsResult] = await Promise.all([
      loadFinanceDetail({ data: { workspaceId, accountId: params.accountId } }).catch(() => ({ status: 'failed' as const })),
      loadWorkspaceListColumns({ data: { workspaceId, list: 'finance.account_movements' } }).catch(() => ({ status: 'failed' as const })),
    ])
    if (result.status === 'signed-out' || columnsResult.status === 'signed-out') throwSignedOut({ returnTo })
    if (result.status === 'denied' || columnsResult.status === 'denied') return { status: 'denied' as const, columns: null }
    if (columnsResult.status !== 'ok') return { status: 'failed' as const, columns: null }
    return { ...result, columns: columnsResult.columns }
  },
  component: AccountPage,
})

type MovementTrigger = { direction?: 'in' | 'out'; movementId?: string }
type TransferTrigger = { sourceAccountId?: string; transferId?: string; destinationAccountId?: string }
type TransferResult = { sourceAccountId: string; id: string; sourceMovementId: string; destinationMovementId: string; correction: boolean; destinationAccountId: string }

function AccountPage() {
  const { workspaceId, accountId } = Route.useParams()
  return <AccountContent key={workspaceId + '/' + accountId} />
}

function AccountContent() {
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
  const [columns, setColumns] = useState<ListColumnsState | null>(result.columns)
  useEffect(() => { setColumns(result.columns) }, [result.columns])
  const workspaceNumber = Number(workspaceId)
  const params = new URLSearchParams()
  if (search.archived === '1') params.set('archived', '1')
  if ((search.page ?? 1) > 1) params.set('page', String(search.page))
  const back = `/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts${params.toString() ? `?${params}` : ''}`
  const locale = pageLocale
  const es = locale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  async function refreshAccount() {
    setRefreshing(true)
    try {
      await router.invalidate({ sync: true })
    } finally {
      setRefreshing(false)
    }
  }
  const movements = result.status === 'ok' ? result.data.movements : []
  const lastScrolledHash = useRef<string | null>(null)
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
  function movementLink(targetAccount: string, movementId: string, label: string, source = false) {
    const path = `/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts/${encodeURIComponent(targetAccount)}`
    const hash = `#movement-${encodeURIComponent(movementId)}`
    const query = source ? '?movementSaved=1' : ''
    const className = 'underline underline-offset-2'
    if (targetAccount === accountId && !movements.some(row => row.id === movementId)) {
      if (refreshing) return <span role="status">{es ? 'Actualizando movimientos…' : 'Refreshing movements…'}</span>
      if (result.status === 'failed') return null
      // A hash-only change cannot fetch a row still missing after refresh.
      return <a className={className} href={`${path}${query}${source ? '&' : '?'}movement=${encodeURIComponent(movementId)}${hash}`}>{label}</a>
    }
    return <Link className={className} href={`${path}${query}${hash}`}>{label}</Link>
  }
  const receipt = transferResult && <section aria-live="polite" className="max-w-xl space-y-2 [overflow-wrap:anywhere]">
    <h2 className="text-xl font-semibold">{transferResult.correction ? 'Transfer corrected' : 'Transfer recorded'}</h2>
    <p role="status">{transferResult.correction ? 'The compensating transfer was recorded.' : 'The transfer was recorded.'}</p>
    <p>Transfer: {transferResult.id}</p>
    <ul className="space-y-1">
      <li>{movementLink(transferResult.sourceAccountId, transferResult.sourceMovementId, 'View source movement', true)}</li>
      <li>{movementLink(transferResult.destinationAccountId, transferResult.destinationMovementId, 'View destination movement')}</li>
    </ul>
  </section>
  if (result.status === 'failed' || (transferResult && refreshing && result.status === 'ok')) return <div className="space-y-4">
    <Link href={back}>{t('Back to accounts', 'Volver a cuentas')}</Link>
    {receipt}
    {result.status === 'failed' && <>
      <p role="alert">{t('Could not load the balance and movements.', 'No se pudieron cargar el saldo y los movimientos.')}</p>
      <Button type="button" disabled={refreshing} onClick={refreshAccount}>{t('Retry loading movements', 'Reintentar cargar movimientos')}</Button>
    </>}
  </div>
  if (result.status !== 'ok') return <div><h1>{pageLocale === 'es' ? 'Cuenta no disponible' : 'Account unavailable'}</h1><p>{pageLocale === 'es' ? 'No puedes ver esta cuenta o no existe.' : 'You cannot view this account, or it does not exist.'}</p><Link href={back}>{pageLocale === 'es' ? 'Volver a cuentas' : 'Back to accounts'}</Link><ClosingReturn workspaceId={workspaceId} search={search} locale={pageLocale}/></div>
  const { account, canUpdate, canRecord, canCorrect: canCorrectAllowed, canTransfer, canCorrectTransfer } = result.data
  const csrf = result.csrf ?? ''
  const accountPath = `/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts/${encodeURIComponent(accountId)}`
  const returnHref = `${accountPath}${params.toString() ? `?${params}` : ''}`
  const canCorrect = canCorrectAllowed && !refreshing
  const openMovement = (trigger: MovementTrigger) => { setMovementTrigger(trigger); setTransferTrigger(null); setPanelKey(previous => previous + 1) }
  const movementColumnOptions = [
    { key: 'date', label: es ? 'Fecha' : 'Date' },
    { key: 'source', label: es ? 'Origen' : 'Source' },
    { key: 'concept', label: es ? 'Concepto' : 'Concept' },
    { key: 'category', label: es ? 'Categoría' : 'Category' },
    { key: 'amount', label: es ? 'Importe' : 'Amount' },
  ]
  const movementColumns = [
    ...visibleColumnPrefs(movementColumnOptions, columns, columns?.fixed ?? ['concept']),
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
  return <div className="space-y-6"><Link href={back}>{es ? 'Volver a cuentas' : 'Back to accounts'}</Link><ClosingReturn workspaceId={workspaceId} search={search} locale={locale}/><ComparisonReturn workspaceId={workspaceId} search={search} locale={locale}/>{search.positionAsOf && <p><Link href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/position?${new URLSearchParams({ asOf: search.positionAsOf })}`}>{es ? 'Volver a situación financiera' : 'Back to financial position'}</Link></p>}
    <header className="space-y-1 [overflow-wrap:anywhere]">
      <h1 className="text-2xl font-bold">{account.name}</h1>
      <p>{t('Current balance', 'Saldo actual')} <strong className="text-xl tabular-nums">{account.balance}</strong></p>
    </header>
    {search.saved === '1' && <p role="status">{es ? 'Cuenta guardada.' : 'Account saved.'}</p>}
    {search.movementSaved === '1' && <p role="status">{es ? 'Movimiento guardado.' : 'Movement saved.'}</p>}
    <p><Link href={`/workspaces/${workspaceId}/finance/reports?${new URLSearchParams({ report: 'ledger-movements', accountId })}`}>{es ? 'Ver libro de la cuenta' : 'View account ledger'}</Link></p>
    <Link href={`/workspaces/${workspaceId}/finance/closing?accountId=${encodeURIComponent(accountId)}&period=day`}>{es ? 'Cuadrar caja' : 'Cash closing'}</Link>
    {canUpdate && csrf && <AccountUpdateSection key={account.revision} workspaceId={Number(workspaceId)} accountId={accountId} csrf={csrf} operationKey={result.operationKey} account={account} locale={locale} onSaved={onAccountSaved} />}
    {!account.archived && canRecord && csrf && <div className="flex flex-wrap gap-2"><Button type="button" name="movementAction" value="start-in" onClick={() => openMovement({ direction: 'in' })}>{es ? 'Registrar ingreso' : 'Record money in'}</Button><Button type="button" name="movementAction" value="start-out" onClick={() => openMovement({ direction: 'out' })}>{es ? 'Registrar gasto' : 'Record money out'}</Button></div>}
    {!account.archived && canTransfer && csrf && <div><Button type="button" variant="outline" name="transferAction" value="start" onClick={() => openTransfer({})}>{es ? 'Transferir fondos' : 'Transfer funds'}</Button></div>}
    {movementTrigger && <MovementPanel key={`movement-${panelKey}`} workspaceId={Number(workspaceId)} accountId={accountId} account={account} returnHref={returnHref} csrf={csrf} trigger={movementTrigger} onSaved={onMovementSaved} onCancel={() => setMovementTrigger(null)} />}
    {transferTrigger && <TransferPanel key={`transfer-${panelKey}`} workspaceId={Number(workspaceId)} accountId={transferTrigger.sourceAccountId ?? accountId} moneyLocale={result.data.locale} returnHref={returnHref} csrf={csrf} trigger={transferTrigger} onRecorded={async (saved, review) => {
      if (!saved.result) return
      setTransferTrigger(null)
      setTransferResult({ sourceAccountId: review.source.id, id: saved.result.id, sourceMovementId: saved.result.sourceMovementId, destinationMovementId: saved.result.destinationMovementId, correction: review.correction, destinationAccountId: review.destination.id })
      await refreshAccount()
    }} onCancel={() => setTransferTrigger(null)} />}
    {receipt}
    <p>{account.archived ? (es ? 'Archivada' : 'Archived') : (es ? 'Activa' : 'Active')}</p>
    <dl><dt>{es ? 'Saldo inicial' : 'Opening balance'}</dt><dd>{account.openingAmount}</dd><dt>{es ? 'Fecha efectiva' : 'Effective date'}</dt><dd>{account.openingOn}</dd></dl>
    <FinanceEvidence workspaceId={workspaceId} locale={locale} reference={account.openingReference} />
    <section id="movements">
      <h2 className="text-xl font-semibold">{es ? 'Movimientos' : 'Movements'}</h2>
      {movements.length === 0 ? <p>{es ? 'No hay movimientos todavía.' : 'No movements yet.'}</p> : <>
        {columns && <div className="mb-2 flex flex-wrap items-center gap-2">
          <ServerColumnSelector
            workspaceId={workspaceNumber}
            listKey="finance.account_movements"
            csrf={csrf}
            columns={columns}
            options={movementColumnOptions}
            fixedKeys={['concept']}
            locale={es ? 'es' : 'en'}
            panelId="finance-account-movements-columns"
            onColumnsChange={setColumns}
          />
        </div>}
        <ResponsiveTable name={es ? 'Movimientos' : 'Movements'} columns={movementColumns}>
          {movements.map((movement) => {
            const cells = {
              date: movement.date,
              source: movement.sourceType === 'provider_settlement' && movement.settlementId ? <Link href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/settlements/${encodeURIComponent(movement.settlementId)}${search.positionAsOf ? `?${new URLSearchParams({ positionAsOf: search.positionAsOf })}` : ''}`}>{es ? 'Liquidación bancaria' : 'Bank settlement'}</Link>
                : movement.sourceType === 'direct' && movement.direction === 'out' ? t('Account expense', 'Gasto de cuenta')
                : movement.sourceType === 'direct_correction' ? t('Movement correction', 'Corrección de movimiento')
                : sourceKindLabel(movement.sourceType, t),
              concept: <>{movement.description || `${es ? 'Movimiento' : 'Movement'} #${movement.id}`}{movement.counterparty && <p>{es ? 'Contraparte' : 'Counterparty'}: {movement.counterparty}</p>}{movement.reference && <p>{es ? 'Referencia (solo texto)' : 'Reference (text only)'}: {movement.reference}</p>}{movement.reason && <p>{es ? 'Motivo' : 'Reason'}: {movement.reason}</p>}</>,
              category: movement.category,
              amount: movement.amount,
              actions: <div className="flex flex-wrap items-center gap-2 [&_a]:underline [&_button]:h-auto [&_button]:whitespace-normal">
                {movement.originalMovementId ? <span> {movements.some((original) => original.id === movement.originalMovementId) ? <a href={`#movement-${encodeURIComponent(movement.originalMovementId)}`}>{es ? 'Ver movimiento original' : 'View original movement'}</a> : <span>{es ? 'Movimiento original' : 'Original movement'}: {movement.originalMovementId}</span>}</span> : null}
                {movement.transactionId && <Link href={`/workspaces/${encodeURIComponent(workspaceId)}/transactions?details=${encodeURIComponent(movement.transactionId)}`}>{es ? 'Ver transacción' : 'View transaction'}</Link>}
                {movement.transferId && movement.counterpartAccountId && movement.counterpartMovementId && <Link href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts/${encodeURIComponent(movement.counterpartAccountId)}#movement-${encodeURIComponent(movement.counterpartMovementId)}`}>{es ? 'Ver otro movimiento' : 'View other movement'}</Link>}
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
  const [blocked, setBlocked] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const alertRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error) alertRef.current?.focus() }, [error])
  const submit = async (event: FormEvent, archive = false) => {
    event.preventDefault()
    if (busy || blocked) return
    setError(null); setBusy(true)
    try {
      const outcome = await saveFinanceAccount({ data: { workspaceId, accountId, csrf, locale: es ? 'es' : 'en', operationKey, name: archive ? account.name : name, archived: archive ? !account.archived : account.archived, revision: account.revision } })
      if (outcome.status === 'saved') { onSaved(); return }
      if (outcome.statusCode === 401) { goToLogin(`/workspaces/${encodeURIComponent(String(workspaceId))}/finance/accounts/${encodeURIComponent(accountId)}`); return }
      if (uncertainWrite(outcome.statusCode)) throw new Error()
      setError(outcome.message)
    } catch {
      setBlocked(true)
      setError(es ? 'El resultado es desconocido. Comprueba la cuenta antes de continuar.' : 'The result is unknown. Check the account before continuing.')
    } finally { setBusy(false) }
  }
  return <details className="max-w-xl space-y-3"><summary className="cursor-pointer font-semibold">{es ? 'Cambiar cuenta' : 'Change account'}</summary>
    {error && <div ref={alertRef} tabIndex={-1} role="alert" id="account-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}
    <form className="space-y-3" onSubmit={event => { void submit(event) }}>
      <div><label htmlFor="account-name">{es ? 'Nombre' : 'Name'}</label><Input id="account-name" name="name" value={name} maxLength={200} required aria-describedby={error ? 'account-error' : undefined} onChange={event => setName(event.target.value)} /></div>
      <Button type="submit" disabled={busy || blocked} aria-busy={busy || undefined}>{es ? 'Guardar cambios' : 'Save changes'}</Button>
    </form>
    <form className="space-y-2" onSubmit={event => void submit(event, true)}>
      <p>{es ? 'El historial se conserva. Solo las cuentas activas admiten nuevos movimientos.' : 'History is retained. Only active accounts can receive new movements.'}</p>
      <Button type="submit" variant="outline" disabled={busy || blocked || name !== account.name}>{account.archived ? (es ? 'Reactivar cuenta' : 'Reactivate account') : (es ? 'Archivar cuenta' : 'Archive account')}</Button>
    </form>
  </details>
}

function MovementPanel({ workspaceId, accountId, account, returnHref, csrf: routeCsrf, trigger, onSaved, onCancel }: { workspaceId: number; accountId: string; account: { name: string; balance: string; currency: string }; returnHref: string; csrf: string; trigger: MovementTrigger; onSaved: () => void; onCancel: () => void }) {
  const es = useLocale() === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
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
      if (outcome.uncertain || uncertainWrite(outcome.status)) { setUnknown(true); setError(t('The result is unknown. Check the same request before starting another.', 'Resultado desconocido. Comprueba la misma solicitud antes de iniciar otra.')); return }
      setReview(null); setUnknown(false); setError(outcome.message ?? t('You cannot record this movement. Your draft is retained.', 'No se pudo registrar el movimiento. Conservamos el borrador.'))
    } catch { setUnknown(true); setError(t('The result is unknown. Check the same request before starting another.', 'Resultado desconocido. Comprueba la misma solicitud antes de iniciar otra.')) } finally { setBusy(false) }
  }
  const editDraft = () => { setReview(null); setUnknown(false); setError(null) }
  if (!draft) return <section className="max-w-xl space-y-3"><Link href={returnHref} onClick={onCancel}>{t('Cancel and return to account', 'Cancelar y volver a la cuenta')}</Link>{error && <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}</section>
  const correction = context?.correction ?? false
  return <Dialog surface="panel" open size="form" onClose={onCancel} preventClose={busy} closeOnBackdropClick={false}
    closeLabel={t('Close', 'Cerrar')}
    title={correction ? t('Correct movement', 'Corregir movimiento') : draft.direction === 'out' ? t('Record money out', 'Registrar gasto') : t('Record money in', 'Registrar ingreso')}>
    <section className="space-y-4">
    {!busy && <Link href={returnHref} onClick={onCancel}>{t('Cancel and return to account', 'Cancelar y volver a la cuenta')}</Link>}
    {error && <div ref={alertRef} tabIndex={-1} role="alert" id="movement-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}
    {review ? <>
      {unknown ? <a href={returnHref + '#movements'}>{t('Check account history before continuing', 'Comprueba el historial antes de continuar')}</a> : <>
        <p>{t('Account', 'Cuenta')}: {review.account.name}. {t('Current balance', 'Saldo actual')}: {review.account.balance}.</p>
        <p>{review.correction ? `${t("Correct", "Corregir")} ${review.movement?.description ?? ''}: ${review.movement?.amount ?? ''}. ${t("Reason", "Motivo")}: ${review.reason}.` : `${review.direction === 'in' ? t('Money in', 'Ingreso') : t('Money out', 'Gasto')}: ${review.amount} ${review.account.currency}. ${review.description}.`}</p>
        <p>{t('Date', 'Fecha')}: {review.effectiveOn}. {es ? (review.correction ? `El movimiento compensatorio revierte el importe original y ${review.movement?.direction === 'in' ? 'reduce' : 'aumenta'} el saldo.` : `El saldo ${review.direction === 'in' ? 'aumentará' : 'disminuirá'} por este importe.`) : review.correction ? `The compensating movement reverses the original amount and will ${review.movement?.direction === 'in' ? 'decrease' : 'increase'} this balance.` : `The balance will ${review.direction === 'in' ? 'increase' : 'decrease'} by this amount.`}</p>
        {!review.correction && <p>{t('Category', 'Categoría')}: {review.category || t('None', 'Ninguno')}. {t('Counterparty', 'Contraparte')}: {review.counterparty || t('None', 'Ninguno')}. {t('Support reference', 'Referencia de respaldo')}: {review.reference || t('None', 'Ninguno')}. {t('Payment method', 'Método de pago')}: {review.paymentMethod || t('None', 'Ninguno')}.</p>}
        <div className="flex flex-wrap gap-2"><Button type="button" name="movementAction" value="confirm" disabled={busy} onClick={() => { void confirm() }}>{t('Confirm movement', 'Confirmar movimiento')}</Button><Button type="button" variant="outline" name="movementAction" value="edit" disabled={busy} onClick={editDraft}>{t('Edit draft', 'Editar borrador')}</Button></div>
      </>}
    </> : <form className="grid gap-4 sm:grid-cols-2" onSubmit={event => { void reviewDraft(event) }}>
      <p className="sm:col-span-2">{t('Account', 'Cuenta')}: {context?.account.name ?? account.name}. {t('Current balance', 'Saldo actual')}: {context?.account.balance ?? account.balance}.</p>
      {correction ? <>
        <div><label className={formLabelClass} htmlFor="movement-effectiveOn">{t('Correction date', 'Fecha de corrección')}</label><Input id="movement-effectiveOn" name="effectiveOn" type="date" required aria-describedby={error ? 'movement-error' : undefined} value={field('effectiveOn')} onChange={event => setField('effectiveOn', event.target.value)} /></div>
        <div><label className={formLabelClass} htmlFor="movement-reason">{t('Reason', 'Motivo')}</label><Input id="movement-reason" name="reason" required aria-describedby={error ? 'movement-error' : undefined} value={field('reason')} onChange={event => setField('reason', event.target.value)} /></div>
      </> : <>
        <p className="text-sm text-muted-foreground sm:col-span-2">{t('This entry changes the account balance and appears in Transactions. Record it only once.', 'Este registro cambia el saldo de la cuenta y aparece en Movimientos. Regístralo una sola vez.')}</p>
        <div><label className={formLabelClass} htmlFor="movement-amount">{t('Amount', 'Importe')} ({context?.account.currency ?? account.currency})</label><Input id="movement-amount" name="amount" inputMode="decimal" required aria-describedby={error ? 'movement-error' : undefined} value={field('amount')} onChange={event => setField('amount', event.target.value)} /></div>
        <div><label className={formLabelClass} htmlFor="movement-date">{t('Date', 'Fecha')}</label><Input id="movement-date" name="effectiveOn" type="date" required aria-describedby={error ? 'movement-error' : undefined} value={field('effectiveOn')} onChange={event => setField('effectiveOn', event.target.value)} /></div>
        <div><label className={formLabelClass} htmlFor="movement-description">{t('Concept', 'Concepto')}</label><Input id="movement-description" name="description" required aria-describedby={error ? 'movement-error' : undefined} value={field('description')} onChange={event => setField('description', event.target.value)} /></div>
        {draft.direction === 'out' ? <div><label className={formLabelClass} htmlFor="movement-category">{t('Expense category', 'Categoría del gasto')}</label><select id="movement-category" name="categoryId" required className="min-h-11 w-full rounded border bg-background px-3" aria-describedby={error ? 'movement-error' : undefined} value={field('categoryId')} onChange={event => setField('categoryId', event.target.value)}><option value="">{t('Select an option', 'Elige una opción')}</option>{context?.categories.filter(item => !item.archived).map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></div> : <div><label className={formLabelClass} htmlFor="movement-receiptCategory">{t('Receipt category', 'Categoría del ingreso')}</label><Input id="movement-receiptCategory" name="receiptCategory" required aria-describedby={error ? 'movement-error' : undefined} value={field('receiptCategory')} onChange={event => setField('receiptCategory', event.target.value)} /></div>}
        <div><label className={formLabelClass} htmlFor="movement-counterparty">{t('Counterparty', 'Contraparte')}</label><Input id="movement-counterparty" name="counterparty" value={field('counterparty')} onChange={event => setField('counterparty', event.target.value)} /></div>
        <div><label className={formLabelClass} htmlFor="movement-reference">{t('Support reference', 'Referencia de respaldo')}</label><Input id="movement-reference" name="reference" value={field('reference')} onChange={event => setField('reference', event.target.value)} /></div>
        <div><label className={formLabelClass} htmlFor="movement-paymentMethod">{t('Payment method', 'Método de pago')}</label><select id="movement-paymentMethod" name="paymentMethod" required className="min-h-11 w-full rounded border bg-background px-3" aria-describedby={error ? 'movement-error' : undefined} value={field('paymentMethod')} onChange={event => setField('paymentMethod', event.target.value)}><option value="">{t('Select an option', 'Elige una opción')}</option>{context?.methods.filter(item => item.enabled).map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></div>
      </>}
      <Button type="submit" className="sm:col-span-2" name="movementAction" value="review" disabled={busy} aria-busy={busy || undefined}>{t('Review', 'Revisar')}</Button>
    </form>}
    </section>
  </Dialog>
}

function TransferPanel({ moneyLocale, workspaceId, accountId, returnHref, csrf: routeCsrf, trigger, onRecorded, onCancel }: { workspaceId: number; accountId: string; moneyLocale: string; returnHref: string; csrf: string; trigger: TransferTrigger; onRecorded: (saved: TransferSaveResult, review: TransferReview) => void; onCancel: () => void }) {
  const es = useLocale() === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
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
        setError(t('No matching accounts yet. Check the currency and try again.', 'Aún no hay cuentas disponibles. Comprueba la moneda y vuelve a intentarlo.'))
        return
      }
      setContext(loaded.context)
      setCsrf(loaded.csrf ?? routeCsrf)
      setOperationKey(loaded.context.operationKey)
      requestAnimationFrame(() => document.getElementById('transfer-destination')?.focus())
    } catch {
      setError(t('Could not refresh accounts. Try again.', 'No se pudieron actualizar las cuentas. Inténtalo de nuevo.'))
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
      if (outcome.uncertain || uncertainWrite(outcome.status)) { setUnknown(true); setError(t('The result is unknown. Check the same request before starting another.', 'Resultado desconocido. Comprueba la misma solicitud antes de iniciar otra.')); return }
      setReview(null); setUnknown(false); setError(outcome.message ?? t('You cannot submit this transfer. Your draft is retained.', 'No se pudo transferir. Conservamos el borrador.'))
    } catch { setUnknown(true); setError(t('The result is unknown. Check the same request before starting another.', 'Resultado desconocido. Comprueba la misma solicitud antes de iniciar otra.')) } finally { setBusy(false) }
  }
  const editDraft = () => { setReview(null); setUnknown(false); setError(null) }
  if (!context) return <section className="max-w-xl space-y-3"><Link href={returnHref} onClick={onCancel}>{t('Cancel and return to account', 'Cancelar y volver a la cuenta')}</Link>{error && <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}</section>
  const correction = context.correction
  const change = correction ? review?.movement?.amount : amount
  const sourceAfter = review && change && accountPreview(review.source.balance, [change], moneyLocale, correction)
  const destinationAfter = review && change && accountPreview(review.destination.balance, [change], moneyLocale, !correction)
  return <section className="max-w-xl space-y-3">
    <Link href={returnHref} onClick={onCancel}>{t('Cancel and return to account', 'Cancelar y volver a la cuenta')}</Link>
    <h2 className="text-xl font-semibold">{correction ? t('Correct transfer', 'Corregir transferencia') : t('Transfer funds', 'Transferir fondos')}</h2>
    {error && <div ref={alertRef} tabIndex={-1} role="alert" id="transfer-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}
    {review ? <>
      {unknown ? <a href={returnHref + '#movements'}>{t('Check account history before continuing', 'Comprueba el historial antes de continuar')}</a> : <>
        <p>{t('Source', 'Origen')}: {review.source.name}. {t('Current balance', 'Saldo actual')}: {review.source.balance}{sourceAfter && ` → ${sourceAfter}`}.</p>
        <p>{t('Destination', 'Destino')}: {review.destination.name}. {t('Current balance', 'Saldo actual')}: {review.destination.balance}{destinationAfter && ` → ${destinationAfter}`}.</p>
        <p>{es ? (review.correction
          ? `Movimiento original: ${review.movement?.amount ?? ''}. La corrección invierte ambos efectos. El saldo de ${review.source.name} ${review.movement?.direction === 'out' ? 'aumentará' : 'disminuirá'} y el de ${review.destination.name} ${review.movement?.direction === 'out' ? 'disminuirá' : 'aumentará'} por el mismo importe. Motivo: ${review.reason}.`
          : `El saldo de ${review.source.name} disminuirá en ${review.amount}. El de ${review.destination.name} aumentará en ${review.amount}.`)
          : review.correction ? `Original source movement: ${review.movement?.amount ?? ''}. The correction reverses both effects: ${review.source.name} will ${review.movement?.direction === 'out' ? 'increase' : 'decrease'} and ${review.destination.name} will ${review.movement?.direction === 'out' ? 'decrease' : 'increase'} by the same amount. Reason: ${review.reason}.` : `${review.source.name} will decrease by ${review.amount}. ${review.destination.name} will increase by ${review.amount}.`}</p>
        <p>{t('Date', 'Fecha')}: {review.effectiveOn}.</p>
        <div className="flex flex-wrap gap-2"><Button type="button" name="transferAction" value="confirm" disabled={busy} onClick={() => { void confirm() }}>{t('Confirm transfer', 'Confirmar transferencia')}</Button><Button type="button" variant="outline" name="transferAction" value="edit" disabled={busy} onClick={editDraft}>{t('Edit draft', 'Editar borrador')}</Button></div>
      </>}
    </> : <form className="space-y-3" onSubmit={event => { void reviewTransfer(event) }}>
      <p>{t('Source account', 'Cuenta de origen')}: {context.source.name}. {t('Current balance', 'Saldo actual')}: {context.source.balance}.</p>
      {correction ? <>
        <div><label htmlFor="transfer-effectiveOn">{t('Correction date', 'Fecha de corrección')}</label><Input id="transfer-effectiveOn" name="effectiveOn" type="date" required aria-describedby={error ? 'transfer-error' : undefined} value={effectiveOn} onChange={event => setEffectiveOn(event.target.value)} /></div>
        <div><label htmlFor="transfer-reason">{t('Reason', 'Motivo')}</label><Input id="transfer-reason" name="reason" required aria-describedby={error ? 'transfer-error' : undefined} value={reason} onChange={event => setReason(event.target.value)} /></div>
      </> : <>
        <div><label htmlFor="transfer-destination">{t('Destination account', 'Cuenta de destino')}</label><select id="transfer-destination" name="destinationAccountId" required className="min-h-11 w-full rounded border bg-background px-3" aria-describedby={error ? 'transfer-error' : undefined} value={destinationAccountId} onChange={event => setDestinationAccountId(event.target.value)}><option value="">{t('Select an account', 'Elige una cuenta')}</option>{context.destinationAccounts.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></div>
        {context.destinationAccounts.length === 0 && <div className="space-y-2">
          <p>{t('You need another active account in', 'Necesitas otra cuenta activa en')} {context.source.currency}. {t('Create one or ask an administrator, then refresh this list.', 'Crea una o pídesela a un administrador y actualiza la lista.')}</p>
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            <a className="inline-flex min-h-11 items-center underline" href={`/workspaces/${workspaceId}/finance/accounts`} target="_blank" rel="noopener noreferrer">{t('Open accounts in a new tab', 'Abrir cuentas en otra pestaña')}</a>
            <Button type="button" variant="outline" disabled={busy} aria-busy={busy} onClick={refreshAccounts}>{t('Refresh accounts', 'Actualizar cuentas')}</Button>
          </div>
        </div>}
        <div><label htmlFor="transfer-amount">{t('Amount', 'Importe')} ({context.source.currency})</label><Input id="transfer-amount" name="amount" inputMode="decimal" required aria-describedby={error ? 'transfer-error' : undefined} value={amount} onChange={event => setAmount(event.target.value)} /></div>
        <div><label htmlFor="transfer-date">{t('Date', 'Fecha')}</label><Input id="transfer-date" name="effectiveOn" type="date" required aria-describedby={error ? 'transfer-error' : undefined} value={effectiveOn} onChange={event => setEffectiveOn(event.target.value)} /></div>
      </>}
      <Button type="submit" name="transferAction" value="review" disabled={busy || (!correction && !context.destinationAccounts.length)} aria-busy={busy || undefined}>{t('Review transfer', 'Revisar transferencia')}</Button>
    </form>}
  </section>
}
