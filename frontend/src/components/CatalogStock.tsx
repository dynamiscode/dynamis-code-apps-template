import { useEffect, useRef, useState, type FormEvent } from 'react'
import { buttonVariants } from './ui/button'
import { NATIVE_FIELD_CLASS as FIELD_CLASS } from '../lib/app-form'
import { formLabelClass, headingSectionClass } from '../lib/table-classes'
import { goToLogin } from '../lib/auth-redirects'
import { loadStock, enableStock, reviewStockAdjustment, adjustStock, type StockView, type StockAdjustmentReview } from '../server/stock'
import { CatalogStockFlow, type StockFlow } from './CatalogStockFlows'

function money(minor: string, decimals: number): string {
  const negative = minor.startsWith('-')
  const digits = (negative ? minor.slice(1) : minor).padStart(decimals + 1, '0')
  const whole = decimals ? digits.slice(0, -decimals) : digits
  return `${negative ? '-' : ''}${whole}${decimals ? `.${digits.slice(-decimals)}` : ''}`
}

const newKey = () => globalThis.crypto?.randomUUID?.() ?? `${Date.now()}-${Math.random()}`

function unresolved(status: number, retry: boolean) {
  if (status === 403 || status === 404) return retry
  return ![400, 409, 422].includes(status)
}

type StockProps = {
  actorId: string | number | undefined
  view: StockView | null; entryId: string; entryName: string; archived: boolean; csrf: string; locale: string; basePath: string
}

export function CatalogStock(props: StockProps) {
  return <ItemStock key={`${props.actorId}:${props.basePath.split('?')[0]}:${props.entryId}`} {...props} />
}

function ItemStock({ view, entryId, entryName, archived, csrf, locale, basePath }: StockProps) {
  const es = locale === 'es'
  const labels = es ? {
    title: 'Existencias', untracked: 'Sin seguimiento', quantity: 'Cantidad disponible', zero: 'Sin existencias', low: 'Existencias bajas',
    enable: 'Activar seguimiento', unit: 'Unidad', opening: 'Cantidad inicial', threshold: 'Umbral de existencias bajas (opcional)',
    date: 'Fecha', adjust: 'Ajustar existencias', change: 'Cambio en unidades (positivo o negativo)', reason: 'Motivo', review: 'Revisar ajuste',
    history: 'Historial de movimientos', empty: 'Aún no hay movimientos.', saved: 'Existencias guardadas.',
    unknown: 'No sabemos si se guardó. Reintenta la misma solicitud para evitar duplicados.',
    denied: 'Permiso denegado. Aún se desconoce el resultado original.', replay: 'Reintentar la misma solicitud',
    confirm: 'Confirmar ajuste', cancel: 'Cancelar', retry: 'Revisar de nuevo', current: 'Existencias actuales', resulting: 'Existencias resultantes',
    invalid: 'Introduce un cambio entero distinto de cero, una fecha y un motivo. Las existencias no pueden ser negativas.',
    conflict: 'Las existencias cambiaron. Revisa el ajuste con la cantidad actual antes de confirmarlo.',
    forbidden: 'No tienes permiso para modificar las existencias.', failure: 'No se pudo completar la solicitud. Revisa los datos y vuelve a intentarlo.',
  } : {
    title: 'Stock', untracked: 'Not tracked', quantity: 'Available quantity', zero: 'Out of stock', low: 'Low stock',
    enable: 'Enable tracking', unit: 'Unit', opening: 'Opening quantity', threshold: 'Low-stock threshold (optional)',
    date: 'Date', adjust: 'Adjust stock', change: 'Change in units (positive or negative)', reason: 'Reason', review: 'Review adjustment',
    history: 'Movement history', empty: 'No movements yet.', saved: 'Stock saved.',
    unknown: 'We could not confirm the save. Retry the same request to avoid duplicates.',
    denied: 'Permission denied. The original result is still unknown.', replay: 'Retry same request',
    confirm: 'Confirm adjustment', cancel: 'Cancel', retry: 'Review again', current: 'Current stock', resulting: 'Resulting stock',
    invalid: 'Enter a nonzero whole-unit change, a date and a reason. Stock cannot be negative.',
    conflict: 'Stock changed. Review the adjustment against the current quantity before confirming.',
    forbidden: 'You do not have permission to change stock.', failure: 'The request could not be completed. Check the details and try again.',
  }
  const workspaceId = Number(/\/workspaces\/(\d+)/.exec(basePath)?.[1] ?? 0)
  const financePath = basePath.split('?')[0].replace(/\/catalog$/, '/finance')
  const [currentView, setCurrentView] = useState(view)
  const [source, setSource] = useState(view)
  const readId = useRef(0)
  const [savedNow, setSavedNow] = useState(false)
  const [refreshState, setRefreshState] = useState<'idle' | 'loading' | 'failed'>('idle')
  if (view !== source) {
    setSource(view)
    setCurrentView(view)
    setRefreshState('idle')
  }
  useEffect(() => { readId.current++ }, [view])
  const [flows, setFlows] = useState<Array<{ id: string; flow: StockFlow; saleId?: string; completed?: boolean; receiptAccess?: boolean }>>([])
  const [activeId, setActiveId] = useState('')
  const origin = useRef<HTMLElement | null>(null)
  function closeFlow(discard = false) {
    setFlows(current => current.filter(item => item.id !== activeId || !(discard || item.completed)))
    setActiveId('')
    origin.current?.focus()
  }
  const [enableDraft, setEnableDraft] = useState({ unit: '', quantity: '', threshold: '', effectiveOn: '' })
  const [enableError, setEnableError] = useState<string | null>(null)
  const [enableBusy, setEnableBusy] = useState(false)
  const [pendingEnable, setPendingEnable] = useState<(typeof enableDraft & { operationKey: string }) | null>(null)
  const [adjustOpen, setAdjustOpen] = useState(false)
  const [adjustDraft, setAdjustDraft] = useState({ quantity: '', effectiveOn: '', reason: '' })
  const [adjustReview, setAdjustReview] = useState<Extract<StockAdjustmentReview, { status: 200 }>['review'] | null>(null)
  const [adjustError, setAdjustError] = useState<string | null>(null)
  const [adjustBusy, setAdjustBusy] = useState(false)
  const [pendingAdjustment, setPendingAdjustment] = useState<(typeof adjustDraft & { operationKey: string; expectedRevision: number }) | null>(null)
  const enableErrorRef = useRef<HTMLDivElement>(null)
  const adjustErrorRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (enableError) enableErrorRef.current?.focus() }, [enableError])
  useEffect(() => { if (adjustError) adjustErrorRef.current?.focus() }, [adjustError])

  if (!currentView && !savedNow && !pendingEnable && !pendingAdjustment && !flows.length) return null
  const stock = currentView?.stock
  const receiptAccess = currentView?.saleHistory?.canReceipt
  const lostReceiptAccess = !receiptAccess && flows.some(item => item.receiptAccess)
  const allowed = {
    'cost-lot': currentView?.canAdjust && currentView.uncostedQuantity !== undefined,
    purchase: currentView?.canPurchase && currentView.canReadPurchases,
    consumption: currentView?.canConsume,
    sale: currentView?.saleHistory?.canSell && !lostReceiptAccess,
    'sale-correction': currentView?.saleHistory?.canCorrect && !lostReceiptAccess,
  }
  const restricted = !currentView || (pendingAdjustment && !currentView.canAdjust) ||
    (pendingEnable && !currentView.canEnable) || flows.some(({ flow }) => !stock || !allowed[flow])
  function launcher(flow: StockFlow, label: string, resume: string, saleId?: string) {
    if (!stock || archived || !allowed[flow]) return null
    const existing = flows.find(item => item.flow === flow && item.saleId === saleId)
    const action = existing?.completed ? `${es ? 'Ver resultado' : 'View result'} · ${label}` : existing && existing.id !== activeId ? resume : label
    return <button type="button" value={`${flow}-start`} className={buttonVariants({ variant: 'secondary', className: 'mt-3 min-h-11 h-auto max-w-full whitespace-normal' })}
      onClick={event => {
        origin.current = event.currentTarget
        const next = existing ?? { id: newKey(), flow, saleId, receiptAccess: (flow === 'sale' || flow === 'sale-correction') && receiptAccess }
        if (!existing) setFlows(current => [...current, next])
        setActiveId(next.id)
      }}>{action}</button>
  }

  async function refresh() {
    const id = ++readId.current
    setRefreshState('loading')
    try {
      const fresh = await loadStock({ data: { workspaceId, entryId } })
      if (id !== readId.current) return
      setCurrentView(fresh)
      setRefreshState('idle')
    } catch { if (id === readId.current) setRefreshState('failed') }
  }

  function statusMessage(status: number): string {
    return status === 409 ? labels.conflict : status === 403 ? labels.forbidden : status === 400 || status === 422 ? labels.invalid : labels.failure
  }

  async function submitEnable(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (enableBusy) return
    setSavedNow(false)
    setEnableError(null); setEnableBusy(true)
    const request = pendingEnable ?? { ...enableDraft, operationKey: newKey() }
    try {
      const outcome = await enableStock({ data: {
        workspaceId, entryId, csrf, ...request,
        quantity: Number(request.quantity),
        threshold: request.threshold.trim() === '' ? null : Number(request.threshold),
      } })
      if (outcome.status === 401) { goToLogin(basePath); return }
      if (outcome.status >= 200 && outcome.status < 300) {
        setEnableDraft({ unit: '', quantity: '', threshold: '', effectiveOn: '' })
        setPendingEnable(null)
        setSavedNow(true)
        await refresh()
        return
      }
      if (unresolved(outcome.status, !!pendingEnable)) {
        setPendingEnable(request)
        setEnableError(outcome.status === 403 ? labels.denied : labels.unknown)
        return
      }
      setPendingEnable(null)
      setEnableError(statusMessage(outcome.status))
    } catch { setPendingEnable(request); setEnableError(labels.unknown) }
    finally { setEnableBusy(false) }
  }

  async function submitAdjustReview() {
    if (adjustBusy) return
    setSavedNow(false)
    setAdjustError(null); setAdjustBusy(true)
    try {
      const outcome = await reviewStockAdjustment({ data: { workspaceId, entryId, quantity: Number(adjustDraft.quantity), effectiveOn: adjustDraft.effectiveOn, reason: adjustDraft.reason } })
      if ('review' in outcome) { setAdjustReview(outcome.review); return }
      if (outcome.status === 401) { goToLogin(basePath); return }
      setAdjustError(statusMessage(outcome.status))
    } catch { setAdjustError(labels.failure) }
    finally { setAdjustBusy(false) }
  }

  async function submitAdjustConfirm() {
    if (!adjustReview || adjustBusy) return
    setAdjustError(null); setAdjustBusy(true)
    const request = pendingAdjustment ?? { ...adjustDraft, expectedRevision: adjustReview.revision, operationKey: newKey() }
    try {
      const outcome = await adjustStock({ data: { workspaceId, entryId, csrf, ...request, quantity: Number(request.quantity) } })
      if (outcome.status === 401) { goToLogin(basePath); return }
      if (outcome.status >= 200 && outcome.status < 300) {
        setAdjustReview(null); setAdjustDraft({ quantity: '', effectiveOn: '', reason: '' }); setPendingAdjustment(null); setAdjustOpen(false); setSavedNow(true)
        await refresh()
        return
      }
      if (unresolved(outcome.status, !!pendingAdjustment)) {
        setPendingAdjustment(request)
        setAdjustError(outcome.status === 403 ? labels.denied : labels.unknown)
        return
      }
      setPendingAdjustment(null)
      setAdjustReview(null)
      setAdjustError(statusMessage(outcome.status))
    } catch { setPendingAdjustment(request); setAdjustError(labels.unknown) }
    finally { setAdjustBusy(false) }
  }

  return <section className="mt-6" aria-labelledby="catalog-stock-title">
    <h3 id="catalog-stock-title" className={headingSectionClass}>{labels.title}</h3>
    {savedNow ? <p role="status">{labels.saved}</p> : null}
    {restricted || refreshState === 'failed' ? <div role="alert">
      {restricted ? <p>{es ? 'Algunos datos no están disponibles.' : 'Some details are unavailable.'}</p>
        : <p>{es ? 'No se pudieron actualizar las existencias. La cantidad puede estar desactualizada.' : 'Could not refresh stock. The count may be out of date.'}</p>}
      {restricted && flows.some(item => item.completed) && <p>{es ? 'Operación confirmada.' : 'Operation confirmed.'}</p>}
      <button type="button" disabled={refreshState === 'loading'} className={buttonVariants({ variant: 'secondary', className: 'min-h-11' })} onClick={() => void refresh()}>{es ? 'Actualizar existencias' : 'Refresh stock'}</button>
    </div> : null}
    {!stock ? currentView && refreshState === 'idle' && <p>{labels.untracked}</p> : <>
      <p>{labels.quantity}: <strong>{stock.quantity} {stock.unit}</strong></p>
      {currentView.uncostedQuantity !== undefined ? <p>{es ? 'Unidades sin costo' : 'Uncosted units'}: <strong>{currentView.uncostedQuantity} {stock.unit}</strong></p> : null}
      {stock.quantity === 0 ? <p>{labels.zero}</p> : null}
      {stock.threshold !== null && stock.quantity <= stock.threshold ? <p>{labels.low}</p> : null}
    </>}
    {(!stock || pendingEnable) && refreshState === 'idle' && currentView?.canEnable && !archived ? <details className="mt-3" open={!!pendingEnable}>
      <summary className={buttonVariants({ variant: 'secondary', className: 'min-h-11 w-fit cursor-pointer' })}>{labels.enable}</summary>
      <form className="mt-3 flex max-w-md flex-col gap-3" noValidate onSubmit={(event) => void submitEnable(event)}>
        {enableError ? <div ref={enableErrorRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none"><p>{enableError}</p></div> : null}
        <label className={formLabelClass}>{labels.unit}<input disabled={enableBusy || !!pendingEnable} className={FIELD_CLASS} name="unit" required maxLength={50} value={enableDraft.unit} onChange={(event) => setEnableDraft(current => ({ ...current, unit: event.target.value }))} /></label>
        <label className={formLabelClass}>{labels.opening}<input disabled={enableBusy || !!pendingEnable} className={FIELD_CLASS} name="quantity" type="number" min="0" step="1" required value={enableDraft.quantity} onChange={(event) => setEnableDraft(current => ({ ...current, quantity: event.target.value }))} /></label>
        <label className={formLabelClass}>{labels.threshold}<input disabled={enableBusy || !!pendingEnable} className={FIELD_CLASS} name="threshold" type="number" min="0" step="1" value={enableDraft.threshold} onChange={(event) => setEnableDraft(current => ({ ...current, threshold: event.target.value }))} /></label>
        <label className={formLabelClass}>{labels.date}<input disabled={enableBusy || !!pendingEnable} className={FIELD_CLASS} name="effectiveOn" type="date" required value={enableDraft.effectiveOn} onChange={(event) => setEnableDraft(current => ({ ...current, effectiveOn: event.target.value }))} /></label>
        <button type="submit" disabled={enableBusy} className={buttonVariants({ className: 'min-h-11 w-fit' })}>{pendingEnable ? labels.replay : labels.enable}</button>
      </form>
    </details> : null}
    {launcher('cost-lot', es ? 'Gestionar costos de existencias' : 'Manage stock costs', es ? 'Retomar costos' : 'Resume stock costs')}
    {launcher('purchase', es ? 'Registrar compra' : 'Record purchase', es ? 'Retomar compra' : 'Resume purchase')}
    {launcher('consumption', es ? 'Registrar o corregir consumo' : 'Record or correct consumption', es ? 'Retomar consumo' : 'Resume consumption')}
    {launcher('sale', es ? 'Registrar venta' : 'Record sale', es ? 'Retomar venta' : 'Resume sale')}
    {workspaceId > 0 && !archived && flows.map(({ id, flow, saleId }) =>
      <CatalogStockFlow key={id} active={id === activeId && !!stock && !!allowed[flow]} flow={flow} saleId={saleId} workspaceId={workspaceId}
        entryId={entryId} entryName={entryName} csrf={csrf} locale={locale} basePath={basePath} financePath={financePath}
        onClose={() => closeFlow()} onDiscard={() => closeFlow(true)} onChanged={() => {
          setFlows(current => current.map(item => item.id === id ? { ...item, completed: true } : item))
          void refresh()
        }} />)}
    {stock && currentView.canAdjust && !archived ? <details className="mt-3" open={adjustOpen} onToggle={(event) => setAdjustOpen(event.currentTarget.open)}>
      <summary className={buttonVariants({ variant: 'secondary', className: 'min-h-11 w-fit cursor-pointer' })}>{labels.adjust}</summary>
      {adjustReview ? <div className="mt-3 flex max-w-md flex-col gap-3">
        <h4 className="font-semibold">{labels.review}</h4>
        {adjustError ? <div ref={adjustErrorRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none"><p>{adjustError}</p></div> : null}
        <dl className="grid gap-2">
          <div><dt className="font-medium">{labels.current}</dt><dd>{adjustReview.current} {adjustReview.unit}</dd></div>
          <div><dt className="font-medium">{labels.change}</dt><dd>{adjustReview.quantity > 0 ? '+' : ''}{adjustReview.quantity}</dd></div>
          <div><dt className="font-medium">{labels.resulting}</dt><dd>{adjustReview.resulting} {adjustReview.unit}</dd></div>
          <div><dt className="font-medium">{labels.date}</dt><dd>{adjustReview.effectiveOn}</dd></div>
          <div><dt className="font-medium">{labels.reason}</dt><dd>{adjustReview.reason}</dd></div>
        </dl>
        <div className="flex flex-wrap gap-2">
          <button type="button" disabled={adjustBusy} className={buttonVariants({ className: 'min-h-11 w-fit' })} onClick={() => void submitAdjustConfirm()}>{pendingAdjustment ? labels.replay : labels.confirm}</button>
          <button type="button" disabled={adjustBusy || !!pendingAdjustment} className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-fit' })} onClick={() => { setAdjustReview(null); setAdjustError(null); setAdjustOpen(false) }}>{labels.cancel}</button>
        </div>
      </div> : <form className="mt-3 flex max-w-md flex-col gap-3" noValidate onSubmit={(event) => { event.preventDefault(); void submitAdjustReview() }}>
        {adjustError ? <div ref={adjustErrorRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none"><p>{adjustError}</p></div> : null}
        <label className={formLabelClass}>{labels.change}<input disabled={adjustBusy} className={FIELD_CLASS} name="quantity" type="number" step="1" required value={adjustDraft.quantity} onChange={(event) => setAdjustDraft(current => ({ ...current, quantity: event.target.value }))} /></label>
        <label className={formLabelClass}>{labels.date}<input disabled={adjustBusy} className={FIELD_CLASS} name="effectiveOn" type="date" required value={adjustDraft.effectiveOn} onChange={(event) => setAdjustDraft(current => ({ ...current, effectiveOn: event.target.value }))} /></label>
        <label className={formLabelClass}>{labels.reason}<textarea disabled={adjustBusy} className={FIELD_CLASS} name="reason" required maxLength={1000} value={adjustDraft.reason} onChange={(event) => setAdjustDraft(current => ({ ...current, reason: event.target.value }))} /></label>
        <button type="submit" disabled={adjustBusy} className={buttonVariants({ className: 'min-h-11 w-fit' })}>{adjustError ? labels.retry : labels.review}</button>
      </form>}
    </details> : null}
    {stock ? <><h4 className="mt-4 font-semibold">{labels.history}</h4>{currentView.movements.length ? <ul className="mt-2 space-y-2">{currentView.movements.map((movement) => <li key={movement.id} id={`movement-${movement.id}`}><time dateTime={movement.effectiveOn}>{movement.effectiveOn}</time> — {movement.quantity > 0 ? '+' : ''}{movement.quantity} {stock.unit}{movement.reason ? ` — ${movement.reason}` : ''}</li>)}</ul> : <p>{labels.empty}</p>}</> : null}
    {stock && currentView.consumptionHistory ? <section aria-label={es ? 'Historial de consumo' : 'Consumption history'}>
      <h4 className="mt-4 font-semibold">{es ? 'Historial de consumo' : 'Consumption history'}</h4>
      {currentView.consumptionHistory.consumptions.length ? <ul className="mt-2 space-y-4">{currentView.consumptionHistory.consumptions.map(consumption => {
        const history = currentView.consumptionHistory!
        const category = history.categories.find(item => item.id === consumption.categoryId)
        const corrected = history.consumptions.some(item => item.correctionOf === consumption.id)
        return <li key={consumption.id} id={`consumption-${consumption.id}`}>
          <p>{consumption.correctionOf ? (es ? 'Corrección compensatoria' : 'Compensating correction') : corrected ? (es ? 'Consumo corregido' : 'Corrected consumption') : (es ? 'Consumo' : 'Consumption')} — <time dateTime={consumption.effectiveOn}>{consumption.effectiveOn}</time> — {consumption.quantity} {stock.unit}</p>
          {consumption.correctionOf ? <p><a href={`#consumption-${consumption.correctionOf}`}>{es ? 'Ver consumo original' : 'View original consumption'}</a></p> : null}
          <p>{es ? 'Motivo' : 'Reason'}: {consumption.reason}</p>
          <p>{es ? 'Categoría de gasto' : 'Expense category'}: {category?.name ?? consumption.categoryId}</p>
          <p>{es ? 'Clasificación' : 'Classification'}: {consumption.classification === 'fixed' ? (es ? 'Fijo' : 'Fixed') : consumption.classification === 'variable' ? (es ? 'Variable' : 'Variable') : consumption.classification}</p>
          <p>{es ? 'Costo FIFO' : 'FIFO cost'}:</p>
          <ul>{consumption.amounts.map(amount => {
            const decimals = history.currencies.find(currency => currency.code === amount.currency)?.decimals
            if (decimals === undefined || !Number.isSafeInteger(decimals) || decimals < 0 || decimals > 18) return <li key={amount.currency}>{amount.amountMinor} {amount.currency} {es ? 'unidades menores' : 'minor units'}</li>
            const digits = amount.amountMinor.padStart(decimals + 1, '0')
            const formatted = decimals ? `${digits.slice(0, -decimals)}${es ? ',' : '.'}${digits.slice(-decimals)}` : digits
            return <li key={amount.currency}>{formatted} {amount.currency}</li>
          })}</ul>
          <p><a href={`#movement-${consumption.movementId}`}>{es ? 'Ver movimiento' : 'View movement'}</a></p>
        </li>
      })}</ul> : <p>{es ? 'Aún no hay consumos.' : 'No consumption recorded yet.'}</p>}
    </section> : null}
    {stock && currentView.saleHistory ? <section aria-label={es ? 'Ventas' : 'Sales'}>
      <h4 className="mt-4 font-semibold">{es ? 'Ventas' : 'Sales'}</h4>
      {currentView.saleHistory.sales.length ? <ul className="mt-2 space-y-4">{currentView.saleHistory.sales.map(sale => {
        const totalMinor = sale.totalMinor ?? sale.saleValueMinor ?? (BigInt(sale.agreedPriceMinor) * BigInt(sale.quantity)).toString()
        const amount = money(sale.agreedPriceMinor, sale.currencyDecimals)
        const saleValue = money(totalMinor, sale.currencyDecimals)
        const corrected = currentView.saleHistory?.sales.some(candidate => candidate.correctionOf === sale.id)
        const receipt = sale.receipt
        return <li key={sale.id} id={`sale-${sale.id}`}>
          <p><time dateTime={sale.effectiveOn}>{sale.effectiveOn}</time> — {sale.quantity} {stock.unit} — {saleValue} {sale.currency}</p>
          <p>{es ? 'Precio unitario acordado' : 'Agreed unit price'}: {amount} {sale.currency}</p>
          <p>{sale.correctionOf ? (es ? 'Cancelación compensatoria' : 'Compensating cancellation') : corrected ? (es ? 'Cancelada' : 'Canceled') : (es ? 'Venta' : 'Sale')} · <a href={`#movement-${sale.movementId}`}>{es ? 'Ver movimiento' : 'View movement'}</a></p>
          {sale.reason ? <p>{es ? 'Motivo' : 'Reason'}: {sale.reason}</p> : null}
          {sale.supportReference ? <p>{es ? 'Referencia de respaldo' : 'Support reference'}: {sale.supportReference}</p> : null}
          {sale.costAmounts ? <p>{es ? 'Costo FIFO' : 'FIFO cost'}: {(sale.costAmounts ?? []).length ? sale.costAmounts.map(cost => <span key={cost.currency}>{money(cost.amountMinor, cost.currencyDecimals ?? sale.currencyDecimals)} {cost.currency} </span>) : '—'}</p> : null}
          {sale.costAmounts && sale.marginMinor !== undefined ? <p>{es ? 'Margen bruto' : 'Gross margin'}: {sale.marginMinor === null ? (es ? 'No disponible entre monedas' : 'Unavailable across currencies') : `${money(sale.marginMinor, sale.currencyDecimals)} ${sale.currency}`}</p> : null}
          {receipt ? <p>{receipt.correctionOf ? (es ? 'Reversión de recibo' : 'Receipt reversal') : (es ? 'Recibo' : 'Receipt')}: {money(receipt.amountMinor, receipt.currencyDecimals)} {receipt.currency} · {receipt.accountName} · {receipt.paymentMethod} · <a href={`${financePath}/accounts/${encodeURIComponent(receipt.accountId)}#movement-${encodeURIComponent(receipt.movementId)}`}>{es ? 'Ver movimiento de cuenta' : 'View account movement'}</a></p> : sale.hasReceipt ? <p>{es ? 'Detalles del recibo restringidos' : 'Receipt details restricted'}</p> : null}
          {!sale.correctionOf && (!corrected || flows.some(item => item.saleId === sale.id && item.completed)) ? launcher('sale-correction', es ? 'Cancelar venta' : 'Cancel sale', es ? 'Retomar cancelación' : 'Resume cancellation', sale.id) : null}
        </li>
      })}</ul> : <p>{es ? 'Aún no hay ventas.' : 'No sales yet.'}</p>}
    </section> : null}
    {stock && currentView.canReadPurchases ? <section aria-label={es ? 'Compras' : 'Purchases'}>
      <h4 className="mt-4 font-semibold">{es ? 'Compras' : 'Purchases'}</h4>
      {currentView.purchases.length ? <ul className="mt-2 space-y-4">{currentView.purchases.map(purchase => {
        const digits = purchase.unitCostMinor.padStart(purchase.currencyDecimals + 1, '0')
        const cost = purchase.currencyDecimals ? `${digits.slice(0, -purchase.currencyDecimals)}.${digits.slice(-purchase.currencyDecimals)}` : digits
        return <li key={purchase.id}>
          <p><time dateTime={purchase.effectiveOn}>{purchase.effectiveOn}</time> — {purchase.quantity} {stock.unit}</p>
          <p>{es ? 'Costo unitario' : 'Unit cost'}: {cost} {purchase.currency}</p>
          <p>{es ? 'Proveedor' : 'Supplier'}: <a href={`${financePath}/suppliers/${encodeURIComponent(purchase.supplierId)}`}>{purchase.supplierName}</a></p>
          <p>{es ? 'Referencia de respaldo' : 'Support reference'}: {purchase.reference || (es ? 'Ninguna' : 'None')}</p>
          <p><a href={`${financePath}/payables/${encodeURIComponent(purchase.payableId)}`}>{es ? 'Ver factura del proveedor' : 'View supplier bill'}</a>{purchase.accountId && purchase.accountMovementId ? <> · <a href={`${financePath}/accounts/${encodeURIComponent(purchase.accountId)}#movement-${encodeURIComponent(purchase.accountMovementId)}`}>{es ? 'Ver movimiento de cuenta' : 'View account movement'}</a></> : null}</p>
        </li>
      })}</ul> : <p>{es ? 'Aún no hay compras.' : 'No purchases yet.'}</p>}
    </section> : null}
  </section>
}
