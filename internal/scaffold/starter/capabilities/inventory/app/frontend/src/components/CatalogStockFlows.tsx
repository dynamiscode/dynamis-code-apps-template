import { useEffect, useRef, useState, type ReactNode, type RefObject } from 'react'
import { buttonVariants } from './ui/button'
import { NATIVE_FIELD_CLASS as FIELD_CLASS } from '../lib/app-form'
import { goToLogin } from '../lib/auth-redirects'
import { settingsPageHref } from '../settings/hrefs'
import { loadPurchaseContext, reviewPurchase, confirmPurchase, type PurchaseContext, type PurchaseDraft, type PurchaseReview } from '../server/purchase'
import { loadConsumptionContext, reviewConsumption, confirmConsumption, type ConsumptionContext, type ConsumptionDraft, type ConsumptionReview } from '../server/consumption'
import { loadCostLotContext, reviewCostLot, confirmCostLot, type CostLotContext, type CostLotDraft, type CostLotReview } from '../server/cost-lot'
import { loadSaleContext, reviewSale, confirmSale, type SaleContext, type SaleDraft, type SaleReview } from '../server/sale'

export type StockFlow = 'purchase' | 'consumption' | 'cost-lot' | 'sale' | 'sale-correction'

type FlowProps = {
  flow: StockFlow
  saleHistory?: SaleContext['history']
  refreshStock?: () => void
  active: boolean
  onDiscard: () => void
  saleId?: string
  workspaceId: number
  entryId: string
  csrf: string
  locale: string
  basePath: string
  financePath: string
  onClose: () => void
  onChanged: () => void
}

const newKey = () => globalThis.crypto?.randomUUID?.() ?? `${Date.now()}-${Math.random()}`

function ErrorAlert({ message, field, errorRef, locale }: { message: string | null; field?: string; errorRef: RefObject<HTMLDivElement | null>; locale?: string }) {
  if (!message) return null
  return <div ref={errorRef} tabIndex={-1} role="alert" autoFocus className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">
    <p>{message}</p>
    {field ? <p><a className="text-primary underline underline-offset-4" href={`#${field}`}>{locale === 'es' ? 'Ir al campo' : 'Go to field'}</a></p> : null}
  </div>
}

function PanelShell({ discard, title, children, onClose, closeLabel }: { discard?: ReactNode; title: string; children: ReactNode; onClose: () => void; closeLabel: string }) {
  return <section className="mt-4 grid gap-4 rounded-md border border-border p-4" aria-label={title}>
    <div className="flex flex-wrap items-center justify-between gap-2">
      <h4 className="text-lg font-semibold">{title}</h4>
      <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-fit' })} onClick={onClose}>{closeLabel}</button>
    </div>
    {children}
    {discard}
  </section>
}

function PurchaseFlow({ entryName, active, onDiscard, workspaceId, entryId, csrf, locale, financePath, basePath, onClose, onChanged }: Omit<FlowProps, 'flow' | 'saleId'> & { entryName: string }) {
  const es = locale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const [loading, setLoading] = useState(true)
  const [context, setContext] = useState<PurchaseContext | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [values, setDraft] = useState<PurchaseDraft>({ supplierId: '', quantity: '', unitCost: '', currency: '', effectiveOn: '', reference: '', dueOn: '', accountId: '', categoryId: '', paymentMethod: '', reason: '' })
  const [payNow, setPayNow] = useState(false)
  const { dueOn, accountId, paymentMethod, ...common } = values
  const draft: PurchaseDraft = payNow ? { ...common, accountId, paymentMethod } : { ...common, dueOn }
  function changePayment(now: boolean) {
    setPayNow(now)
    setError(null)
    setErrorField(undefined)
  }
  const [error, setError] = useState<string | null>(null)
  const [errorField, setErrorField] = useState<string | undefined>()
  const [review, setReview] = useState<PurchaseReview | null>(null)
  const [stage, setStage] = useState<'edit' | 'review' | 'unknown' | 'success'>('edit')
  const [busy, setBusy] = useState(false)
  const [operationKey, setOperationKey] = useState('')
  const [result, setResult] = useState<{ purchaseId: string; payableId: string; accountMovementId: string } | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  async function load() {
    setLoading(true); setLoadError(null)
    try {
      const loaded = await loadPurchaseContext({ data: { workspaceId, entryId, locale: es ? 'es' : 'en' } })
      if ('context' in loaded) setContext(loaded.context)
      else if (loaded.status === 401) goToLogin(basePath)
      else setLoadError(loaded.message)
    } catch { setLoadError(t('Purchase details or required permissions are unavailable.', 'Los datos o permisos necesarios no están disponibles.')) }
    finally { setLoading(false) }
  }
  useEffect(() => { void load() }, [])

  const update = (key: keyof PurchaseDraft, value: string) => setDraft(current => ({ ...current, [key]: value }))
  async function submitReview() {
    if (busy) return
    setError(null); setErrorField(undefined); setBusy(true)
    try {
      const outcome = await reviewPurchase({ data: { workspaceId, entryId, draft, locale: es ? 'es' : 'en' } })
      if ('review' in outcome) { setReview(outcome.review); setStage('review'); return }
      if (outcome.status === 401) { goToLogin(basePath); return }
      setError(outcome.message); setErrorField(outcome.field)
    } catch { setError(t('The purchase could not be reviewed. Try again.', 'No se pudo revisar la compra. Inténtalo de nuevo.')) }
    finally { setBusy(false) }
  }
  async function submitConfirm() {
    if (!review || busy) return
    setError(null); setErrorField(undefined); setBusy(true)
    const key = operationKey || newKey()
    if (!operationKey) setOperationKey(key)
    try {
      const outcome = await confirmPurchase({ data: { workspaceId, entryId, csrf, draft, expectedRevision: review.expectedRevision, operationKey: key, locale: es ? 'es' : 'en' } })
      if (outcome.status === 401) { goToLogin(basePath); return }
      if (outcome.ok && outcome.purchaseId) { setResult({ purchaseId: outcome.purchaseId, payableId: outcome.payableId ?? '', accountMovementId: outcome.accountMovementId ?? '' }); setStage('success'); onChanged(); return }
      if (outcome.unknown || stage === 'unknown') { setStage('unknown'); setError(outcome.message ?? null); return }
      setOperationKey('')
      setStage('edit'); setError(outcome.message ?? null); setErrorField(outcome.field)
    } catch { setStage('unknown'); setError(t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.')) }
    finally { setBusy(false) }
  }

  if (!active) return null
  const discard = <button type="button" disabled={busy} className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-fit' })} onClick={onDiscard}>{t('Discard draft', 'Descartar borrador')}</button>
  if (loading) return <PanelShell title={t('Record purchase', 'Registrar compra')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}><p>{t('Loading…', 'Cargando…')}</p></PanelShell>
  if (loadError || !context) return <PanelShell title={t('Record purchase', 'Registrar compra')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
    <p role="alert">{loadError ?? t('Purchase details or required permissions are unavailable.', 'Los datos o permisos necesarios no están disponibles.')}</p>
    <button type="button" value="purchase-edit" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-fit' })} onClick={() => void load()}>{t('Retry', 'Reintentar')}</button>
  </PanelShell>
  if (stage === 'success' && result) return <PanelShell title={t('Purchase recorded', 'Compra registrada')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
    <p role="status">{t('The purchase and stock lot were recorded.', 'Se registraron la compra y el lote de existencias.')}</p>
    <dl className="grid gap-3 break-words"><dt>{t('Quantity', 'Cantidad')}</dt><dd>{draft.quantity}</dd><dt>{t('Unit cost', 'Costo unitario')}</dt><dd>{draft.unitCost} {draft.currency}</dd></dl>
    <ul className="grid gap-2">
      {result.payableId ? <li><a className="text-primary underline underline-offset-4" href={`${financePath}/payables/${encodeURIComponent(result.payableId)}`}>{t('View supplier bill', 'Ver factura del proveedor')}</a></li> : null}
      {result.accountMovementId && draft.accountId ? <li><a className="text-primary underline underline-offset-4" href={`${financePath}/accounts/${encodeURIComponent(draft.accountId)}#movement-${encodeURIComponent(result.accountMovementId)}`}>{t('View account movement', 'Ver movimiento de cuenta')}</a></li> : null}
      <li><a className="text-primary underline underline-offset-4" href={basePath}>{t('View item and stock', 'Ver elemento y existencias')}</a></li>
    </ul>
  </PanelShell>
  if (stage === 'unknown') return <PanelShell title={t('Purchase result unknown', 'Resultado de la compra desconocido')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
    {review && <dl className="grid gap-3 break-words">{review.details.map(([label, value]) => <div key={label}><dt className="font-medium">{label}</dt><dd>{value || '—'}</dd></div>)}</dl>}
    <ErrorAlert message={error} errorRef={errorRef} />
    <button type="button" value="purchase-confirm" disabled={busy} className={buttonVariants({ className: 'min-h-11 w-fit' })} onClick={() => void submitConfirm()}>{t('Retry same request', 'Reintentar la misma solicitud')}</button>
  </PanelShell>
  if (stage === 'review' && review) return <PanelShell discard={discard} title={t('Review purchase', 'Revisar compra')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
    <p className="font-semibold [overflow-wrap:anywhere]">{entryName}</p>
    <dl className="grid gap-3 break-words">{review.details.map(([label, value]) => <div key={label}><dt className="font-medium">{label}</dt><dd>{value || '—'}</dd></div>)}</dl>
    <p>{review.note}</p>
    <ErrorAlert message={error} errorRef={errorRef} />
    <div className="flex flex-wrap gap-3">
      <button type="button" value="purchase-confirm" disabled={busy} className={buttonVariants({ className: 'min-h-11 w-fit' })} onClick={() => void submitConfirm()}>{t('Confirm purchase', 'Confirmar compra')}</button>
      <button type="button" value="purchase-edit" disabled={busy} className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-fit' })} onClick={() => { setError(null); setErrorField(undefined); setStage('edit') }}>{t('Edit draft', 'Editar borrador')}</button>
    </div>
  </PanelShell>
  const workspacePath = basePath.split('?')[0].replace(/\/catalog$/, '')
  const setup = (kind: 'supplier' | 'category', options: PurchaseContext['suppliers']) => {
    const supplier = kind === 'supplier'
    const createHref = supplier ? `${workspacePath}/finance/suppliers/new` : settingsPageHref(String(workspaceId), 'expenseCategories')
    if (!options.canCreate || !createHref) return null
    return <a className="text-primary underline underline-offset-4" href={createHref} target="_blank" rel="noopener">{supplier ? t('Create a supplier', 'Crear proveedor') : t('Create an expense category', 'Crear categoría de gasto')}</a>
  }
  const supplierLink = setup('supplier', context.suppliers)
  const categoryLink = setup('category', context.categories)
  const decimals = context.currencies.find(item => item.code === draft.currency)?.decimals
  const missing = !context.suppliers.active.length || !context.categories.active.length
  return <PanelShell discard={discard} title={t('Record purchase', 'Registrar compra')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
    <ErrorAlert message={error} field={errorField} errorRef={errorRef} locale={locale} />
    <fieldset disabled={busy} className="min-w-0">
    <form className="grid gap-4" onSubmit={(event) => { event.preventDefault(); void submitReview() }}>
      <fieldset className="grid min-w-0 gap-3">
        <legend className="mb-2 font-semibold [overflow-wrap:anywhere]">{entryName} · {context.stock.quantity} {context.stock.unit}</legend>
        <label className="grid min-w-0 gap-1 font-medium">{t('Whole units', 'Unidades enteras')}<input id="quantity" name="quantity" type="number" min="1" step="1" required className={FIELD_CLASS} value={draft.quantity} onChange={(event) => update('quantity', event.target.value)} /></label>
        <div className="grid grid-cols-2 gap-2">
          <label className="grid min-w-0 gap-1 font-medium">{t('Unit cost', 'Costo unitario')}<input id="unitCost" aria-describedby={decimals === undefined ? undefined : "purchase-precision"} name="unitCost" type="text" inputMode="decimal" required className={FIELD_CLASS} value={draft.unitCost} onChange={(event) => update('unitCost', event.target.value)} /></label>
          <label className="grid min-w-0 gap-1 font-medium">{t('Currency', 'Moneda')}<select id="currency" name="currency" required className={FIELD_CLASS} value={draft.currency} onChange={(event) => update('currency', event.target.value)}><option value="">{t('Select', 'Seleccionar')}</option>{context.currencies.map(item => <option key={item.code} value={item.code}>{item.code}</option>)}</select></label>
        </div>
        {decimals !== undefined && <p id="purchase-precision" className="text-sm text-muted-foreground">{t('Maximum decimal places', 'Máximo de decimales')}: {decimals}</p>}
        <label className="grid min-w-0 gap-1 font-medium">{t('Purchase date', 'Fecha de compra')}<input id="effectiveOn" name="effectiveOn" type="date" required className={FIELD_CLASS} value={draft.effectiveOn} onChange={(event) => update('effectiveOn', event.target.value)} /></label>
        <label className="grid min-w-0 gap-1 font-medium">{t('Supplier', 'Proveedor')}<select id="supplierId" name="supplierId" required className={FIELD_CLASS} value={draft.supplierId} onChange={(event) => update('supplierId', event.target.value)}><option value="">{t('Select', 'Seleccionar')}</option>{draft.supplierId && !context.suppliers.active.some(item => item.id === draft.supplierId) ? <option value={draft.supplierId}>{t('Unavailable', 'No disponible')}: {draft.supplierId}</option> : null}{context.suppliers.active.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label>
        <label className="grid min-w-0 gap-1 font-medium">{t('Expense category', 'Categoría de gasto')}<select id="categoryId" name="categoryId" required className={FIELD_CLASS} value={draft.categoryId} onChange={(event) => update('categoryId', event.target.value)}><option value="">{t('Select', 'Seleccionar')}</option>{draft.categoryId && !context.categories.active.some(item => item.id === draft.categoryId) ? <option value={draft.categoryId}>{t('Unavailable', 'No disponible')}: {draft.categoryId}</option> : null}{context.categories.active.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label>
        {missing && <p role="status">{t('An active supplier and expense category are required. Ask for help if you cannot create them.', 'Necesitas un proveedor y una categoría de gasto activos. Pide ayuda si no puedes crearlos.')}</p>}
        {(supplierLink || categoryLink || missing) && <details open={missing}>
          <summary className="cursor-pointer text-primary underline">{t('Supplier and category setup', 'Configurar proveedor y categoría')}</summary>
          <div className="grid gap-2 py-2">
            {supplierLink}{categoryLink}
            {(supplierLink || categoryLink) && <p>{t('Links open in a new tab. Return here and refresh to keep your draft.', 'Los enlaces se abren en otra pestaña. Vuelve aquí y actualiza las opciones para conservar el borrador.')}</p>}
            <button type="button" value="purchase-edit" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-fit' })} onClick={() => void load()}>{t('Refresh options', 'Actualizar opciones')}</button>
          </div>
        </details>}
        <label className="grid min-w-0 gap-1 font-medium">{t('External support reference (optional)', 'Referencia externa de respaldo (opcional)')}<input id="reference" name="reference" type="text" className={FIELD_CLASS} value={draft.reference} onChange={(event) => update('reference', event.target.value)} /></label>
        <label className="grid min-w-0 gap-1 font-medium">{t('Reason (required for a backdated purchase)', 'Motivo (obligatorio para una compra con fecha anterior)')}<input id="reason" name="reason" type="text" className={FIELD_CLASS} value={draft.reason} onChange={(event) => update('reason', event.target.value)} /></label>
      </fieldset>
      <fieldset className="grid min-w-0 gap-3">
        <legend className="font-semibold">{t('Payment', 'Pago')}</legend>
        <div className="flex flex-wrap gap-x-4">
          <label className="flex min-h-11 items-center gap-2"><input type="radio" name="payment" value="later" checked={!payNow} onChange={() => changePayment(false)} />{t('Pay later', 'Pagar después')}</label>
          <label className="flex min-h-11 items-center gap-2"><input type="radio" name="payment" value="now" checked={payNow} onChange={() => changePayment(true)} />{t('Pay now', 'Pagar ahora')}</label>
        </div>
        {payNow ? <>
          <label className="grid min-w-0 gap-1 font-medium">{t('Account', 'Cuenta')}<select id="accountId" name="accountId" required className={FIELD_CLASS} value={draft.accountId} onChange={(event) => update('accountId', event.target.value)}><option value="">{t('Select', 'Seleccionar')}</option>{draft.accountId && !context.accounts.some(item => item.id === draft.accountId) ? <option value={draft.accountId}>{t('Unavailable', 'No disponible')}: {draft.accountId}</option> : null}{context.accounts.map(item => <option key={item.id} value={item.id}>{item.name} ({item.currency})</option>)}</select></label>
          <label className="grid min-w-0 gap-1 font-medium">{t('Payment method', 'Método de pago')}<select id="paymentMethod" name="paymentMethod" required className={FIELD_CLASS} value={draft.paymentMethod} onChange={(event) => update('paymentMethod', event.target.value)}><option value="">{t('Select', 'Seleccionar')}</option>{draft.paymentMethod && !context.methods.some(item => item.id === draft.paymentMethod) ? <option value={draft.paymentMethod}>{t('Unavailable', 'No disponible')}: {draft.paymentMethod}</option> : null}{context.methods.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label>
        </> : <label className="grid min-w-0 gap-1 font-medium">{t('Due date', 'Vencimiento')}<input id="dueOn" name="dueOn" required type="date" className={FIELD_CLASS} value={draft.dueOn} onChange={(event) => update('dueOn', event.target.value)} /></label>}
      </fieldset>
      <button type="submit" value="purchase-review" disabled={busy} className={buttonVariants({ className: 'min-h-11 w-fit' })}>{t('Review purchase', 'Revisar compra')}</button>
    </form>
    </fieldset>
  </PanelShell>
}

function ConsumptionFlow({ active, onDiscard, workspaceId, entryId, csrf, locale, basePath, onClose, onChanged }: Omit<FlowProps, 'flow' | 'saleId' | 'financePath'>) {
  const es = locale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const [loading, setLoading] = useState(true)
  const [context, setContext] = useState<ConsumptionContext | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [consumptionId, setConsumptionId] = useState('')
  const [drafts, setDrafts] = useState<Record<string, ConsumptionDraft>>({})
  const draft = drafts[consumptionId] ?? { consumptionId, quantity: '', effectiveOn: '', reason: '', categoryId: '', classification: '' }
  const original = context?.originals.find(item => String(item.id) === consumptionId)
  const [error, setError] = useState<string | null>(null)
  const [review, setReview] = useState<ConsumptionReview | null>(null)
  const [stage, setStage] = useState<'edit' | 'review' | 'unknown' | 'success'>('edit')
  const [busy, setBusy] = useState(false)
  const [operationKey, setOperationKey] = useState('')
  const [successMessage, setSuccessMessage] = useState('')
  const errorRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  async function load() {
    setLoading(true); setLoadError(null)
    try {
      const loaded = await loadConsumptionContext({ data: { workspaceId, entryId, locale: es ? 'es' : 'en' } })
      if ('context' in loaded) setContext(loaded.context)
      else if (loaded.status === 401) goToLogin(basePath)
      else setLoadError(loaded.message)
    } catch { setLoadError(t('Required details or permissions are unavailable.', 'Los datos o permisos necesarios no están disponibles.')) }
    finally { setLoading(false) }
  }
  useEffect(() => { void load() }, [])

  const update = (key: keyof ConsumptionDraft, value: string) => {
    setDrafts(current => ({ ...current, [consumptionId]: { ...(current[consumptionId] ?? draft), [key]: value } }))
  }
  async function submitReview() {
    if (busy) return
    setError(null); setBusy(true)
    try {
      const outcome = await reviewConsumption({ data: { workspaceId, entryId, csrf, draft, locale: es ? 'es' : 'en' } })
      if ('review' in outcome) { setReview(outcome.review); setStage('review'); return }
      if (outcome.status === 401) { goToLogin(basePath); return }
      setError(outcome.message)
    } catch { setError(t('Unable to preview FIFO costs. Your draft is preserved; try again.', 'No se pudieron previsualizar los costos FIFO. Tu borrador se conserva; inténtalo de nuevo.')) }
    finally { setBusy(false) }
  }
  async function submitConfirm() {
    if (!review || busy) return
    setError(null); setBusy(true)
    const key = operationKey || newKey()
    if (!operationKey) setOperationKey(key)
    try {
      const outcome = await confirmConsumption({ data: { workspaceId, entryId, csrf, draft, expectedRevision: review.expectedRevision, operationKey: key, locale: es ? 'es' : 'en' } })
      if (outcome.status === 401) { goToLogin(basePath); return }
      if (outcome.ok) { setSuccessMessage(outcome.message ?? ''); setStage('success'); onChanged(); return }
      if (outcome.unknown || stage === 'unknown') { setStage('unknown'); setError(outcome.message ?? null); return }
      setOperationKey('')
      setStage('edit'); setError(outcome.message ?? null)
    } catch { setStage('unknown'); setError(t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.')) }
    finally { setBusy(false) }
  }

  if (!active) return null
  const discard = <button type="button" disabled={busy} className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-fit' })} onClick={onDiscard}>{t('Discard draft', 'Descartar borrador')}</button>
  if (loading) return <PanelShell title={t('Record or correct consumption', 'Registrar o corregir consumo')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}><p>{t('Loading…', 'Cargando…')}</p></PanelShell>
  if (loadError || !context) return <PanelShell title={t('Consumption unavailable', 'Consumo no disponible')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
    <p role="alert">{loadError ?? t('Required details or permissions are unavailable.', 'Los datos o permisos necesarios no están disponibles.')}</p>
    <button type="button" value="consumption-edit" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-fit' })} onClick={() => void load()}>{t('Retry with draft', 'Reintentar con borrador')}</button>
  </PanelShell>
  if (stage === 'success') return <PanelShell title={t('Stock consumption recorded', 'Consumo de existencias registrado')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}><p role="status">{successMessage}</p></PanelShell>
  if (stage === 'unknown') return <PanelShell title={t('Result unknown', 'Resultado desconocido')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
    {review && <dl className="grid gap-3 break-words">{review.details.map(([label, value]) => <div key={label}><dt className="font-medium">{label}</dt><dd>{value || '—'}</dd></div>)}</dl>}
    <ErrorAlert message={error} errorRef={errorRef} />
    <button type="button" value="consumption-confirm" disabled={busy} className={buttonVariants({ className: 'min-h-11 w-fit' })} onClick={() => void submitConfirm()}>{t('Retry same request', 'Reintentar la misma solicitud')}</button>
  </PanelShell>
  if (stage === 'review' && review) return <PanelShell discard={discard} title={t('Review consumption', 'Revisar consumo')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
    {review.original ? <section><h5 className="font-semibold">{t('Original consumption', 'Consumo original')}</h5><dl><dt>{t('Date', 'Fecha')}</dt><dd>{review.original.effectiveOn}</dd><dt>{t('Reason', 'Motivo')}</dt><dd>{review.original.reason}</dd></dl></section> : null}
    <dl className="grid gap-3">{review.details.map(([label, value]) => <div key={label}><dt className="font-medium">{label}</dt><dd>{value}</dd></div>)}</dl>
    <h5 className="font-semibold">{review.correction ? t('Original expense to reverse', 'Gasto original a revertir') : t('FIFO expense', 'Gasto FIFO')}</h5>
    <ul className="grid gap-1">{review.amounts.map(line => <li key={line}>{line}</li>)}</ul>
    <p>{review.note}</p>
    <ErrorAlert message={error} errorRef={errorRef} />
    <div className="flex flex-wrap gap-3">
      <button type="button" value="consumption-confirm" disabled={busy} className={buttonVariants({ className: 'min-h-11 w-fit' })} onClick={() => void submitConfirm()}>{t('Confirm', 'Confirmar')}</button>
      <button type="button" value="consumption-edit" disabled={busy} className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-fit' })} onClick={() => { setError(null); setStage('edit') }}>{t('Edit draft', 'Editar borrador')}</button>
    </div>
  </PanelShell>
  return <PanelShell discard={discard} title={t('Record or correct consumption', 'Registrar o corregir consumo')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
    <p>{t('Available stock', 'Existencias disponibles')}: {context.stock.quantity} {context.stock.unit}</p>
    <ErrorAlert message={error} errorRef={errorRef} />
    <fieldset disabled={busy} className="min-w-0">
    <form className="grid gap-4" noValidate onSubmit={(event) => { event.preventDefault(); void submitReview() }}>
      <label className="grid min-w-0 gap-1 font-medium">{t('Action', 'Acción')}<select className={FIELD_CLASS} name="consumptionId" value={draft.consumptionId} onChange={(event) => { setError(null); setConsumptionId(event.target.value) }}><option value="">{t('Record consumption', 'Registrar consumo')}</option>{draft.consumptionId && !original ? <option value={draft.consumptionId}>{t('Unavailable consumption', 'Consumo no disponible')}</option> : null}{context.originals.map(item => <option key={item.id} value={String(item.id)}>{item.effectiveOn} — {item.quantity} {context.stock.unit} — {item.reason}</option>)}</select></label>
      {original ? (
        <section aria-live="polite" className="grid gap-1 wrap-anywhere">
          <h5 className="font-semibold">{t('Original consumption', 'Consumo original')}</h5>
          <p>{original.effectiveOn} — {original.quantity} {context.stock.unit} — {original.reason}</p>
          <p>{t(`Confirming returns ${original.quantity} ${context.stock.unit} to stock and reverses the original expense.`, `Al confirmar, se devuelven ${original.quantity} ${context.stock.unit} al inventario y se revierte el gasto original.`)}</p>
        </section>
      ) : !consumptionId && (
        <>
          <label className="grid gap-1 font-medium">{t('Whole units', 'Unidades enteras')}<input className={FIELD_CLASS} id="quantity" name="quantity" type="number" min="1" step="1" required value={draft.quantity} onChange={(event) => update('quantity', event.target.value)} /></label>
          <label className="grid gap-1 font-medium">{t('Expense category', 'Categoría de gasto')}<select className={FIELD_CLASS} id="categoryId" name="categoryId" required value={draft.categoryId} onChange={(event) => update('categoryId', event.target.value)}><option value="">{t('Select', 'Seleccionar')}</option>{draft.categoryId && !context.categories.some(item => item.id === draft.categoryId) ? <option value={draft.categoryId}>{t('Unavailable category', 'Categoría no disponible')}</option> : null}{context.categories.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label>
          <label className="grid gap-1 font-medium">{t('Expense classification', 'Clasificación del gasto')}<select className={FIELD_CLASS} name="classification" required value={draft.classification} onChange={(event) => update('classification', event.target.value)}><option value="">{t('Select', 'Seleccionar')}</option><option value="fixed">{t('Fixed', 'Fijo')}</option><option value="variable">{t('Variable', 'Variable')}</option></select></label>
        </>
      )}
      <label className="grid gap-1 font-medium">{consumptionId ? t('Correction date', 'Fecha de corrección') : t('Effective date', 'Fecha efectiva')}<input className={FIELD_CLASS} id="effectiveOn" name="effectiveOn" type="date" required value={draft.effectiveOn} onChange={(event) => update('effectiveOn', event.target.value)} /></label>
      <label className="grid gap-1 font-medium">{consumptionId ? t('Reason for correction', 'Motivo de la corrección') : t('Reason', 'Motivo')}<input className={FIELD_CLASS} id="reason" name="reason" type="text" required maxLength={1000} value={draft.reason} onChange={(event) => update('reason', event.target.value)} /></label>
      <button type="submit" value="consumption-review" disabled={busy} className={buttonVariants({ className: 'min-h-11 w-fit' })}>{t('Review', 'Revisar')}</button>
    </form>
    </fieldset>
  </PanelShell>
}

function CostLotFlow({ active, onDiscard, workspaceId, entryId, csrf, locale, basePath, onClose, onChanged }: Omit<FlowProps, 'flow' | 'saleId' | 'financePath'>) {
  const es = locale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const [loading, setLoading] = useState(true)
  const [context, setContext] = useState<CostLotContext | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const emptyDraft: CostLotDraft = { lotId: '', quantity: '', unitCost: '', currency: '', acquiredOn: '', effectiveOn: '', reference: '', reason: '', evidenceFileId: '', attested: '', sources: {} }
  const [draft, setDraft] = useState(emptyDraft)
  const drafts = useRef(new Map<string, CostLotDraft>())
  const [error, setError] = useState<string | null>(null)
  const [review, setReview] = useState<CostLotReview | null>(null)
  const [stage, setStage] = useState<'edit' | 'review' | 'unknown' | 'success'>('edit')
  const [busy, setBusy] = useState(false)
  const [operationKey, setOperationKey] = useState('')
  const errorRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  async function load() {
    setLoading(true); setLoadError(null)
    try {
      const loaded = await loadCostLotContext({ data: { workspaceId, entryId, locale: es ? 'es' : 'en' } })
      if ('context' in loaded) setContext(loaded.context)
      else if (loaded.status === 401) goToLogin(basePath)
      else setLoadError(loaded.message)
    } catch { setLoadError(t('Unable to load stock costs. Try again.', 'No se pudieron cargar los costos. Inténtalo de nuevo.')) }
    finally { setLoading(false) }
  }
  useEffect(() => { void load() }, [])

  const update = (key: Exclude<keyof CostLotDraft, 'sources'>, value: string) => setDraft(current => ({ ...current, [key]: value }))
  const updateSource = (name: string, value: string) => setDraft(current => ({ ...current, sources: { ...current.sources, [name]: value } }))
  function selectLot(lotId: string) {
    drafts.current.set(draft.lotId, { ...draft, attested: '' })
    setDraft(drafts.current.get(lotId) ?? { ...emptyDraft, lotId })
    setError(null)
    setReview(null)
  }
  async function submitReview() {
    if (busy) return
    setError(null); setBusy(true)
    try {
      const outcome = await reviewCostLot({ data: { workspaceId, entryId, draft, locale: es ? 'es' : 'en' } })
      if ('review' in outcome) { setReview(outcome.review); setStage('review'); return }
      if (outcome.status === 401) { goToLogin(basePath); return }
      setError(outcome.message)
    } catch { setError(t('The details could not be recorded. Review the fields and try again.', 'No se pudieron registrar los datos. Revisa los campos y vuelve a intentarlo.')) }
    finally { setBusy(false) }
  }
  async function submitConfirm() {
    if (!review || busy) return
    setError(null); setBusy(true)
    const key = operationKey || newKey()
    if (!operationKey) setOperationKey(key)
    try {
      const outcome = await confirmCostLot({ data: { workspaceId, entryId, csrf, draft, expectedRevision: review.expectedRevision, operationKey: key, locale: es ? 'es' : 'en' } })
      if (outcome.status === 401) { goToLogin(basePath); return }
      if (outcome.ok) { setStage('success'); onChanged(); return }
      if (outcome.unknown || stage === 'unknown') { setStage('unknown'); setError(outcome.message ?? null); return }
      setOperationKey('')
      setStage('edit'); setError(outcome.message ?? null)
    } catch { setStage('unknown'); setError(t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.')) }
    finally { setBusy(false) }
  }

  if (!active) return null
  const discard = <button type="button" disabled={busy} className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-fit' })} onClick={onDiscard}>{t('Discard draft', 'Descartar borrador')}</button>
  if (loading) return <PanelShell title={t('Stock costs', 'Costos de existencias')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}><p>{t('Loading…', 'Cargando…')}</p></PanelShell>
  if (loadError || !context) return <PanelShell title={t('Stock costs unavailable', 'Costos de existencias no disponibles')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
    <p role="alert">{loadError ?? t('Unable to load stock costs. Try again.', 'No se pudieron cargar los costos. Inténtalo de nuevo.')}</p>
    <button type="button" value="cost-lot-edit" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-fit' })} onClick={() => void load()}>{t('Retry with draft', 'Reintentar con borrador')}</button>
  </PanelShell>
  if (stage === 'success') return <PanelShell title={t('Stock cost recorded', 'Costo de existencias registrado')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}><p role="status">{t('The stock cost was recorded.', 'Se registró el costo de existencias.')}</p></PanelShell>
  if (stage === 'unknown') return <PanelShell title={t('Result unknown', 'Resultado desconocido')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
    {review && <dl className="grid gap-3 break-words">{review.details.map(([label, value]) => <div key={label}><dt className="font-medium">{label}</dt><dd>{value || '—'}</dd></div>)}</dl>}
    <ErrorAlert message={error} errorRef={errorRef} />
    <button type="button" value="cost-lot-confirm" disabled={busy} className={buttonVariants({ className: 'min-h-11 w-fit' })} onClick={() => void submitConfirm()}>{t('Retry same request', 'Reintentar la misma solicitud')}</button>
  </PanelShell>
  if (stage === 'review' && review) return <PanelShell discard={discard} title={t('Review stock cost', 'Revisar costo de existencias')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
    {review.original ? <><h5 className="font-semibold">{t('Current lot', 'Lote actual')}</h5><dl className="grid gap-2 break-words">{review.original.entries.map(([label, value]) => <div key={label}><dt className="font-medium">{label}</dt><dd>{value}</dd></div>)}</dl><h5 className="font-semibold">{t('Proposed correction', 'Corrección propuesta')}</h5></> : null}
    <dl className="grid gap-2 break-words">{review.details.map(([label, value]) => <div key={label}><dt className="font-medium">{label}</dt><dd>{value || '—'}</dd></div>)}</dl>
    <h5 className="font-semibold">{t('Source allocations', 'Asignaciones de origen')}</h5>
    <ul className="grid gap-2">{review.sourceDetails.map(line => <li key={line}>{line}</li>)}</ul>
    <p>{review.attestedText}</p>
    <ErrorAlert message={error} errorRef={errorRef} />
    <div className="flex flex-wrap gap-3">
      <button type="button" value="cost-lot-confirm" disabled={busy} className={buttonVariants({ className: 'min-h-11 w-fit' })} onClick={() => void submitConfirm()}>{t('Confirm', 'Confirmar')}</button>
      <button type="button" value="cost-lot-edit" disabled={busy} className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-fit' })} onClick={() => { setError(null); setStage('edit') }}>{t('Edit draft', 'Editar borrador')}</button>
    </div>
  </PanelShell>
  const evidenceStatus = (available: boolean | undefined) => available === true ? t('Evidence available', 'Respaldo disponible') : available === false ? t('Evidence unavailable', 'Respaldo no disponible') : t('No evidence', 'Sin respaldo')
  const sources = context.sources ?? []
  const selectedLot = context.lots.find(lot => String(lot.id) === draft.lotId)
  const currencies = context.currencies ?? []
  const decimals = currencies.find(item => item.code === draft.currency)?.decimals
  const quantity = Number(draft.quantity)
  const allocated = sources.reduce((sum, source) => {
    const amount = draft.sources[`source-${source.movementId}`] || '0'
    return /^\d+$/.test(amount) ? sum + Number(amount) : NaN
  }, 0)
  const remaining = quantity - allocated
  const missingSources = Object.entries(draft.sources).filter(([name, amount]) => /^source-\d+$/.test(name) && amount !== '' && amount !== '0' && !sources.some(source => `source-${source.movementId}` === name))
  const evidenceControl = context.filesAvailable
    ? <p><label className="grid gap-1 font-medium">{t('Existing evidence file (optional)', 'Archivo existente de respaldo (opcional)')}<select className={FIELD_CLASS} name="evidenceFileId" value={draft.evidenceFileId} onChange={(event) => update('evidenceFileId', event.target.value)}><option value="">{t('None', 'Ninguno')}</option>{draft.evidenceFileId && !context.files.some(file => file.id === draft.evidenceFileId) ? <option value={draft.evidenceFileId}>{t('Unavailable file', 'Archivo no disponible')}: {draft.evidenceFileId}</option> : null}{context.files.map(file => <option key={file.id} value={file.id}>{file.name} ({file.id})</option>)}</select></label></p>
    : draft.evidenceFileId ? <p role="alert">{t('The selected evidence file cannot be checked right now. Remove it or retry later.', 'No se puede comprobar el archivo de respaldo seleccionado. Elimínalo o vuelve a intentarlo más tarde.')}</p> : null
  return <PanelShell discard={discard} title={t('Stock costs', 'Costos de existencias')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
    <p>{t('Uncosted units', 'Unidades sin costo')}: {context.uncostedQuantity} {context.stock.unit}</p>
    <p>{t('Correct only an unconsumed lot. Corrections do not change stock quantity. Lots marked source unresolved have no verified source; past consumption remains unresolved.', 'Corrige solo un lote no consumido. Las correcciones no cambian las existencias. Los lotes con origen sin resolver no tienen origen verificado; el consumo pasado sigue sin resolver.')}</p>
    <ErrorAlert message={error} errorRef={errorRef} />
    <fieldset disabled={busy} className="min-w-0">
    <form className="grid gap-4" noValidate onSubmit={(event) => { event.preventDefault(); void submitReview() }}>
      <label className="grid min-w-0 gap-1 font-medium">{t('Action', 'Acción')}<select className={FIELD_CLASS} name="lotId" value={draft.lotId} onChange={(event) => selectLot(event.target.value)}><option value="">{t('Record uncosted units', 'Registrar unidades sin costo')}</option>{draft.lotId && !context.lots.some(lot => String(lot.id) === draft.lotId) ? <option value={draft.lotId}>{t('Unavailable lot', 'Lote no disponible')}: {draft.lotId}</option> : null}{context.lots.map(lot => <option key={lot.id} value={String(lot.id)}>{t('Correct lot', 'Corregir lote')} {lot.id} — {lot.acquiredOn} — {lot.quantity} {context.stock.unit} — {lot.reference} — {evidenceStatus(lot.evidenceAvailable)}{!lot.sources?.length ? ` — ${t('Source unresolved', 'Origen sin resolver')}` : ''}</option>)}</select></label>
      <label className="grid gap-1 font-medium">{t('Whole units', 'Unidades enteras')}<input className={FIELD_CLASS} name="quantity" type="number" min="1" step="1" value={draft.quantity} onChange={(event) => update('quantity', event.target.value)} /></label>
      <label className="grid gap-1 font-medium">{t('Currency', 'Moneda')}<select className={FIELD_CLASS} name="currency" required value={draft.currency} onChange={(event) => update('currency', event.target.value)}>
        <option value="">{t('Select', 'Seleccionar')}</option>
        {currencies.map(item => <option key={item.code} value={item.code}>{item.code}</option>)}
      </select></label>
      {!currencies.length && <p role="alert">{t('No supported currencies available.', 'No hay monedas disponibles.')}</p>}
      <label className="grid gap-1 font-medium">{t('Unit cost', 'Costo unitario')}<input className={FIELD_CLASS} name="unitCost" aria-describedby={decimals === undefined ? undefined : 'cost-precision'} type="text" inputMode="decimal" value={draft.unitCost} onChange={(event) => update('unitCost', event.target.value)} /></label>
      {decimals !== undefined && <p id="cost-precision" className="text-sm text-muted-foreground">{t('Maximum decimal places', 'Máximo de decimales')}: {decimals}</p>}
      <label className="grid gap-1 font-medium">{t('Acquisition date', 'Fecha de adquisición')}<input className={FIELD_CLASS} name="acquiredOn" type="date" value={draft.acquiredOn} onChange={(event) => update('acquiredOn', event.target.value)} /></label>
      {draft.lotId && <label className="grid gap-1 font-medium">{t('Correction effective date', 'Fecha efectiva de corrección')}<input required className={FIELD_CLASS} name="effectiveOn" type="date" value={draft.effectiveOn} onChange={(event) => update('effectiveOn', event.target.value)} /></label>}
      <label className="grid gap-1 font-medium">{t('Reference', 'Referencia')}<input className={FIELD_CLASS} name="reference" type="text" value={draft.reference} onChange={(event) => update('reference', event.target.value)} /></label>
      <label className="grid gap-1 font-medium">{t('Reason', 'Motivo')}<input className={FIELD_CLASS} name="reason" type="text" value={draft.reason} onChange={(event) => update('reason', event.target.value)} /></label>
      {evidenceControl}
      {!context.filesAvailable && draft.evidenceFileId ? <label className="grid gap-1 font-medium">{t('Evidence', 'Respaldo')}<select className={FIELD_CLASS} name="evidenceFileId" value={draft.evidenceFileId} onChange={(event) => update('evidenceFileId', event.target.value)}><option value={draft.evidenceFileId}>{draft.evidenceFileId}</option><option value="">{t('Remove evidence', 'Eliminar respaldo')}</option></select></label> : null}
      <fieldset className="grid gap-3"><legend className="text-lg font-semibold">{t('Source movements', 'Movimientos de origen')}</legend>
        <p>{t('Allocate the lot quantity among source movements. For corrections, the current lot’s allocation is also available.', 'Asigna la cantidad del lote entre movimientos de origen. Para correcciones, también está disponible la asignación del lote actual.')}</p>
        {sources.length ? sources.map(source => {
          const name = `source-${source.movementId}`
          const existing = selectedLot?.sources?.find(item => item.movementId === source.movementId)?.quantity ?? 0
          return <div key={name} className="grid gap-2 rounded-md border border-border-strong p-4">
            <p id={`${name}-description`}>{source.effectiveOn} — {source.kind} — {source.reason}. {t('Movement', 'Movimiento')} {source.movementId}: {source.quantity} {context.stock.unit}; {t('available for this lot', 'disponibles para este lote')}: {source.availableQuantity + existing}</p>
            <label className="grid gap-1 font-medium">{t('Quantity from movement', 'Cantidad del movimiento')} {source.movementId}<input className={FIELD_CLASS} name={name} aria-describedby={`${name}-description`} type="number" min="0" step="1" inputMode="numeric" value={draft.sources[name] ?? ''} onChange={(event) => updateSource(name, event.target.value)} /></label>
          </div>
        }) : <p>{t('No source movements available.', 'No hay movimientos de origen disponibles.')}</p>}
        {missingSources.map(([name, amount]) => <p key={name} role="alert">{t('Movement no longer available', 'Movimiento ya no disponible')}: {name.slice(7)} <label>{t('Quantity from unavailable movement', 'Cantidad del movimiento no disponible')} {name.slice(7)} <input className={FIELD_CLASS} type="number" min="0" step="1" name={name} value={amount} onChange={(event) => updateSource(name, event.target.value)} /></label></p>)}
        <p role="status" className="font-medium">
          {Number.isSafeInteger(quantity) && quantity > 0 && Number.isSafeInteger(allocated)
            ? <>{t('Allocated', 'Asignadas')}: {allocated} {context.stock.unit} · {remaining < 0 ? t('Overallocated', 'En exceso') : t('Remaining', 'Pendientes')}: {Math.abs(remaining)} {context.stock.unit}</>
            : t('Enter whole units to calculate the remaining quantity.', 'Ingresa unidades enteras para calcular la cantidad pendiente.')}
        </p>
      </fieldset>
      <label className="flex min-h-11 items-center gap-2"><input name="attested" type="checkbox" value="yes" checked={draft.attested === 'yes'} onChange={(event) => update('attested', event.target.checked ? 'yes' : '')} /> {t('I attest that these details are accurate.', 'Declaro que estos datos son correctos.')}</label>
      <button type="submit" value="cost-lot-review" disabled={busy} className={buttonVariants({ className: 'min-h-11 w-fit' })}>{t('Review', 'Revisar')}</button>
    </form>
    </fieldset>
  </PanelShell>
}

function SaleFlow({ saleHistory, refreshStock, active, onDiscard, workspaceId, entryId, csrf, locale, basePath, financePath, saleId, correction, onClose, onChanged }: Omit<FlowProps, 'flow'> & { correction: boolean }) {
  const es = locale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const [loading, setLoading] = useState(true)
  const [context, setContext] = useState<SaleContext | null>(null)
  const [refreshedAgainst, setRefreshedAgainst] = useState<typeof saleHistory>()
  const [loadError, setLoadError] = useState<string | null>(null)
  const [draft, setDraft] = useState<SaleDraft>({ priceId: '', quantity: '', agreedPrice: '', currency: '', effectiveOn: '', reason: '', saleId: saleId ?? '', recordReceipt: false, accountId: '', paymentMethod: '', supportReference: '' })
  const [error, setError] = useState<string | null>(null)
  const [errorField, setErrorField] = useState<string | undefined>()
  const [review, setReview] = useState<SaleReview | null>(null)
  const [stage, setStage] = useState<'edit' | 'review' | 'unknown' | 'success'>('edit')
  const [busy, setBusy] = useState(false)
  const [operationKey, setOperationKey] = useState('')
  const [confirmed, setConfirmed] = useState<{ id: string; movementId: string; receipt: { accountId: string; movementId: string } | null } | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  async function load() {
    setLoading(true); setLoadError(null)
    try {
      const loaded = await loadSaleContext({ data: { workspaceId, entryId, saleId: saleId ?? '', correction, locale: es ? 'es' : 'en' } })
      if ('context' in loaded) {
        setContext(loaded.context)
        if (!correction) {
          // A later stock read supersedes permissions from Refresh options.
          if (context) setRefreshedAgainst(saleHistory)
          const prices = loaded.context.item.prices
          const selected = draft.priceId ? prices.find(price => price.id === draft.priceId) : prices[0]
          const unchanged = selected && selected.currency === draft.currency && selected.mode === price?.mode && selected.amount === price.amount
          setDraft({ ...draft, priceId: selected?.id ?? draft.priceId, agreedPrice: unchanged ? draft.agreedPrice : selected?.amount ?? '', currency: selected?.currency ?? '', recordReceipt: draft.recordReceipt && !!loaded.context.history.canReceipt })
          setError(null)
          setErrorField(undefined)
        }
      } else if (loaded.status === 401) goToLogin(basePath)
      else setLoadError(loaded.message)
    } catch { setLoadError(t('Required details or permissions are unavailable.', 'Los datos o permisos necesarios no están disponibles.')) }
    finally { setLoading(false) }
  }
  useEffect(() => { void load() }, [])

  const update = <K extends keyof SaleDraft>(key: K, value: SaleDraft[K]) => setDraft(current => ({ ...current, [key]: value }))
  const price = context?.item.prices.find(item => item.id === draft.priceId)
  const zero = /^0+(?:\.0+)?$/.test(draft.agreedPrice.trim())
  const receiptAccess = saleHistory?.canReceipt === true || (!!saleHistory && refreshedAgainst === saleHistory && !!context?.history.canReceipt)
  const canReceipt = !correction && receiptAccess && context?.history.canReceipt === true
  const receiptSelected = stage === 'edit' ? canReceipt && draft.recordReceipt && !zero : review?.meta.recordReceipt
  const submission = receiptSelected ? draft : { ...draft, recordReceipt: false, accountId: '', paymentMethod: '', supportReference: '' }
  async function submitReview() {
    if (busy) return
    setError(null); setErrorField(undefined); setBusy(true)
    try {
      const outcome = await reviewSale({ data: { workspaceId, entryId, correction, draft: submission, csrf, locale: es ? 'es' : 'en' } })
      if ('review' in outcome) { setReview(outcome.review); setStage('review'); return }
      if (outcome.status === 401) { goToLogin(basePath); return }
      setError(outcome.message); setErrorField(outcome.field)
    } catch { setError(t('Could not load authorized cost and margin. Review the current details and try again.', 'No se pudieron cargar el costo y el margen autorizados. Revisa los datos actuales e inténtalo de nuevo.')) }
    finally { setBusy(false) }
  }
  async function submitConfirm() {
    if (!review || busy) return
    setError(null); setErrorField(undefined); setBusy(true)
    const key = operationKey || newKey()
    if (!operationKey) setOperationKey(key)
    try {
      const outcome = await confirmSale({ data: { workspaceId, entryId, correction, saleId: saleId ?? '', csrf, draft: submission, meta: review.meta, operationKey: key, locale: es ? 'es' : 'en' } })
      if (outcome.status === 401) { goToLogin(basePath); return }
      if (outcome.ok && outcome.sale) { setConfirmed(outcome.sale); setStage('success'); onChanged(); return }
      if (outcome.unknown || stage === 'unknown') { setStage('unknown'); setError(outcome.message ?? null); return }
      setOperationKey('')
      setStage('edit'); setError(outcome.message ?? null); setErrorField(outcome.field)
    } catch { setStage('unknown'); setError(t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.')) }
    finally { setBusy(false) }
  }

  const title = correction ? t('Cancel sale', 'Cancelar venta') : t('Record sale', 'Registrar venta')
  if (!active) return null
  const discard = <button type="button" disabled={busy} className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-fit' })} onClick={onDiscard}>{t('Discard draft', 'Descartar borrador')}</button>
  if (loading) return <PanelShell title={title} onClose={onClose} closeLabel={t('Close', 'Cerrar')}><p>{t('Loading…', 'Cargando…')}</p></PanelShell>
  if (loadError || !context) return <PanelShell title={t('Sale unavailable', 'Venta no disponible')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
    <p role="alert">{loadError ?? t('Required details or permissions are unavailable.', 'Los datos o permisos necesarios no están disponibles.')}</p>
    <button type="button" value={correction ? 'sale-correction-edit' : 'sale-edit'} className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-fit' })} onClick={() => void load()}>{t('Retry', 'Reintentar')}</button>
  </PanelShell>
  if (!receiptAccess && stage !== 'edit' && (review?.meta.recordReceipt || confirmed?.receipt)) {
    return <PanelShell title={title} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
      <p role="status">{stage === 'success' ? t('Operation confirmed.', 'Operación confirmada.') : t('Receipt details restricted', 'Detalles del recibo restringidos')}</p>
      <button type="button" className={buttonVariants({ variant: 'secondary', className: 'min-h-11' })} onClick={refreshStock}>{t('Refresh stock', 'Actualizar existencias')}</button>
      {stage === 'review' && !busy && <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} onClick={() => setStage('edit')}>{t('Edit draft', 'Editar borrador')}</button>}
    </PanelShell>
  }
  if (stage === 'success' && confirmed) {
    const status = correction
      ? t('Sale canceled with a compensating stock and cost movement. Original history is retained.', 'La venta se canceló con un movimiento compensatorio de existencias y costo. Se conserva el historial original.')
      : confirmed.receipt
        ? t('Sale and immediate receipt recorded. Stock was reduced and FIFO cost recognized. The account receipt is not bank settlement evidence.', 'Se registraron la venta y el recibo inmediato. Se redujeron las existencias y se reconoció el costo FIFO. El recibo en la cuenta no es prueba de liquidación bancaria.')
        : t('Sale recorded without a receipt. No payment was recorded.', 'Se registró la venta sin recibo. No se registró ningún pago.')
    return <PanelShell title={t('Sale recorded', 'Venta registrada')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
      <p role="status">{status}</p>
      <ul className="grid gap-2">
        <li><a className="text-primary underline underline-offset-4" href={`${basePath}#sale-${encodeURIComponent(confirmed.id)}`}>{t('View sale', 'Ver venta')}</a></li>
        <li><a className="text-primary underline underline-offset-4" href={`${basePath}#movement-${encodeURIComponent(confirmed.movementId)}`}>{t('View stock movement', 'Ver movimiento de existencias')}</a></li>
        {confirmed.receipt ? <li><a className="text-primary underline underline-offset-4" href={`${financePath}/accounts/${encodeURIComponent(confirmed.receipt.accountId)}#movement-${encodeURIComponent(confirmed.receipt.movementId)}`}>{correction ? t('View account reversal', 'Ver reversión de cuenta') : t('View account receipt', 'Ver recibo de cuenta')}</a></li> : null}
      </ul>
    </PanelShell>
  }
  if (stage === 'unknown') return <PanelShell title={t('Result unknown', 'Resultado desconocido')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
    {review && <dl className="grid gap-3 break-words">{review.details.map(([label, value]) => <div key={label}><dt className="font-medium">{label}</dt><dd>{value || '—'}</dd></div>)}</dl>}
    <ErrorAlert message={error} errorRef={errorRef} />
    <button type="button" value={correction ? 'sale-correction-confirm' : 'sale-confirm'} disabled={busy} className={buttonVariants({ className: 'min-h-11 w-fit' })} onClick={() => void submitConfirm()}>{t('Retry same request', 'Reintentar la misma solicitud')}</button>
  </PanelShell>
  if (stage === 'review' && review) return <PanelShell discard={discard} title={correction ? t('Review cancellation', 'Revisar cancelación') : t('Review sale', 'Revisar venta')} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
    <dl className="grid gap-3 break-words">{review.details.map(([label, value]) => <div key={label}><dt className="font-medium">{label}</dt><dd>{value}</dd></div>)}</dl>
    <p>{review.note}</p>
    <ErrorAlert message={error} errorRef={errorRef} />
    <div className="flex flex-wrap gap-3">
      <button type="button" value={correction ? 'sale-correction-confirm' : 'sale-confirm'} disabled={busy} className={buttonVariants({ className: 'min-h-11 w-fit' })} onClick={() => void submitConfirm()}>{t('Confirm', 'Confirmar')}</button>
      <button type="button" value={correction ? 'sale-correction-edit' : 'sale-edit'} disabled={busy} className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-fit' })} onClick={() => { setError(null); setErrorField(undefined); setStage('edit') }}>{t('Edit draft', 'Editar borrador')}</button>
    </div>
  </PanelShell>
  const current = context.stock
  const accounts = context.accounts.filter(account => account.currency === draft.currency)
  const missingOptions = !accounts.length || !context.methods.length
  const prices = context.item.prices.map(price => <option key={price.id} value={price.id}>{price.mode === 'manual' ? t('Manual price', 'Precio manual') : `${t('Fixed', 'Fijo')} ${price.amount}`} {price.currency} — {price.variant}</option>)
  return <PanelShell discard={discard} title={title} onClose={onClose} closeLabel={t('Close', 'Cerrar')}>
    <ErrorAlert message={error} field={errorField} errorRef={errorRef} locale={locale} />
    <p>{t('Current quantity', 'Cantidad actual')}: {current.quantity} {current.unit}</p>
    {correction && context.original ? <p>{t('Original sale', 'Venta original')}: {context.original.quantity} {current.unit} — {context.original.effectiveOn}</p> : null}
    {!correction && !canReceipt ? <p role="status">{t('Immediate receipt is unavailable for your permissions or workspace setup. You can still record an unpaid sale.', 'El recibo inmediato no está disponible por tus permisos o la configuración del espacio. Aún puedes registrar una venta sin cobro.')}</p> : null}
    <fieldset disabled={busy} className="min-w-0">
    <form className="grid grid-cols-1 gap-4" noValidate onSubmit={(event) => { event.preventDefault(); void submitReview() }}>
      {correction ? null : <>
        <label className="grid grid-cols-1 min-w-0 gap-1 font-medium">{t('Catalog price', 'Precio de catálogo')}<select id="priceId" name="priceId" required className={`${FIELD_CLASS} min-w-0 truncate`} value={draft.priceId} onChange={(event) => {
          const selected = context.item.prices.find(item => item.id === event.target.value)
          if (!selected) return
          setDraft({ ...draft, priceId: selected.id, agreedPrice: selected.amount ?? '', currency: selected.currency })
          setError(null)
        }}>{!price && <option disabled value={draft.priceId}>{t('Price unavailable. Select another price.', 'Precio no disponible. Elige otro precio.')}</option>}{prices}</select></label>
        {price && price.variant.length > 20 && <p className="min-w-0 break-all">{price.variant}</p>}
        <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-fit' })} onClick={() => void load()}>{t('Refresh options', 'Actualizar opciones')}</button>
        <label className="grid min-w-0 gap-1 font-medium">{t('Whole units', 'Unidades enteras')}<input className={FIELD_CLASS} id="quantity" name="quantity" type="number" required min="1" step="1" value={draft.quantity} onChange={(event) => update('quantity', event.target.value)} /></label>
        <label className="grid min-w-0 gap-1 font-medium">{t('Agreed unit price', 'Precio unitario acordado')} {draft.currency}<input disabled={!price} readOnly={price?.mode === 'fixed' && !context.history.canCorrect} className={FIELD_CLASS} id="agreedPrice" name="agreedPrice" type="text" required inputMode="decimal" value={draft.agreedPrice} onChange={(event) => update('agreedPrice', event.target.value)} /></label>
        {price?.mode === 'fixed' && <p>{t('Only owners and admins can change a fixed price, and a reason is required.', 'Solo los propietarios y administradores pueden cambiar un precio fijo y deben indicar un motivo.')}</p>}
      </>}
      <label className="grid min-w-0 gap-1 font-medium">{t('Effective date', 'Fecha efectiva')}<input className={FIELD_CLASS} id="effectiveOn" name="effectiveOn" type="date" required value={draft.effectiveOn} onChange={(event) => update('effectiveOn', event.target.value)} /></label>
      <label className="grid min-w-0 gap-1 font-medium">{correction ? t('Reason', 'Motivo') : t('Reason for a backdated sale or fixed-price override', 'Motivo de venta con fecha anterior o cambio de precio fijo')}<input className={FIELD_CLASS} id="reason" name="reason" type="text" maxLength={1000} required={correction} value={draft.reason} onChange={(event) => update('reason', event.target.value)} /></label>
      {canReceipt && zero && <p role="status">{t('A zero-value sale creates no receipt.', 'Una venta de valor cero no genera recibo.')}</p>}
      {canReceipt && !zero && price ? <fieldset className="grid min-w-0 gap-3"><legend className="font-semibold">{t('Payment', 'Pago')}</legend>
        <label className="flex min-h-11 items-center gap-2"><input type="radio" name="recordReceipt" value="0" checked={!receiptSelected} onChange={() => update('recordReceipt', false)} /> {t('Unpaid sale (no receipt)', 'Venta sin cobro (sin recibo)')}</label>
        <label className="flex min-h-11 items-center gap-2"><input type="radio" name="recordReceipt" value="1" checked={receiptSelected} onChange={(event) => update('recordReceipt', event.target.checked)} /> {t('Record immediate receipt', 'Registrar recibo inmediato')}</label>
        {receiptSelected && <>
        {accounts.length ? <label className="grid min-w-0 gap-1 font-medium">{t('Receipt account', 'Cuenta de recibo')}<select id="accountId" name="accountId" className={FIELD_CLASS} value={draft.accountId} onChange={(event) => update('accountId', event.target.value)}><option value="">{t('Select', 'Seleccionar')}</option>{draft.accountId && !accounts.some(item => item.id === draft.accountId) ? <option value={draft.accountId}>{t('Unavailable', 'No disponible')}: {draft.accountId}</option> : null}{accounts.map(account => <option key={account.id} value={account.id}>{account.name} ({account.currency})</option>)}</select></label> : <p>{t('No active accounts in this currency.', 'No hay cuentas activas en esta moneda.')}{context.canCreateAccount ? <> <a className="text-primary underline underline-offset-4" href={`${basePath.split('?')[0].replace(/\/catalog$/, '')}/finance/accounts/new`} target="_blank" rel="noopener">{t('Create a receipt account', 'Crear cuenta de recibo')}</a>. {t('Opens in a new tab. Return and refresh the options to keep your draft.', 'Se abre en una pestaña nueva. Vuelve y actualiza las opciones para conservar el borrador.')}</> : <> {t('Ask someone with permission to create one, then refresh the options.', 'Pide a una persona con permiso que cree una y actualiza las opciones.')}</>}</p>}
        {context.methods.length ? <label className="grid min-w-0 gap-1 font-medium">{t('Payment method', 'Método de pago')}<select id="paymentMethod" name="paymentMethod" className={FIELD_CLASS} value={draft.paymentMethod} onChange={(event) => update('paymentMethod', event.target.value)}><option value="">{t('Select', 'Seleccionar')}</option>{draft.paymentMethod && !context.methods.some(item => item.id === draft.paymentMethod) ? <option value={draft.paymentMethod}>{t('Unavailable', 'No disponible')}: {draft.paymentMethod}</option> : null}{context.methods.map(method => <option key={method.id} value={method.id}>{method.name}</option>)}</select></label> : <p>{t('No enabled payment methods are available.', 'No hay métodos de pago habilitados disponibles.')}</p>}
        <label className="grid min-w-0 gap-1 font-medium">{t('Support reference (optional)', 'Referencia de respaldo (opcional)')}<input className={FIELD_CLASS} id="supportReference" name="supportReference" type="text" maxLength={1000} value={draft.supportReference} onChange={(event) => update('supportReference', event.target.value)} /></label>
        </>}
      </fieldset> : null}
      <button type="submit" value={correction ? 'sale-correction-review' : 'sale-review'} disabled={busy || (!correction && (!price || (receiptSelected && missingOptions)))} className={buttonVariants({ className: 'min-h-11 w-fit' })}>{t('Review', 'Revisar')}</button>
    </form>
    </fieldset>
  </PanelShell>
}

export function CatalogStockFlow(props: FlowProps & { entryName: string }) {
  if (props.flow === 'purchase') return <PurchaseFlow entryName={props.entryName} active={props.active} onDiscard={props.onDiscard} workspaceId={props.workspaceId} entryId={props.entryId} csrf={props.csrf} locale={props.locale} basePath={props.basePath} financePath={props.financePath} onClose={props.onClose} onChanged={props.onChanged} />
  if (props.flow === 'consumption') return <ConsumptionFlow active={props.active} onDiscard={props.onDiscard} workspaceId={props.workspaceId} entryId={props.entryId} csrf={props.csrf} locale={props.locale} basePath={props.basePath} onClose={props.onClose} onChanged={props.onChanged} />
  if (props.flow === 'cost-lot') return <CostLotFlow active={props.active} onDiscard={props.onDiscard} workspaceId={props.workspaceId} entryId={props.entryId} csrf={props.csrf} locale={props.locale} basePath={props.basePath} onClose={props.onClose} onChanged={props.onChanged} />
  return <SaleFlow saleHistory={props.saleHistory} refreshStock={props.refreshStock} active={props.active} onDiscard={props.onDiscard} workspaceId={props.workspaceId} entryId={props.entryId} csrf={props.csrf} locale={props.locale} basePath={props.basePath} financePath={props.financePath} saleId={props.saleId} correction={props.flow === 'sale-correction'} onClose={props.onClose} onChanged={props.onChanged} />
}
