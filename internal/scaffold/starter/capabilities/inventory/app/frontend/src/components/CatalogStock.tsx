import { buttonVariants } from './ui/button'
import { FIELD_CLASS } from '../lib/app-form'
import { formLabelClass, headingSectionClass } from '../lib/table-classes'
import type { StockView } from '../server/stock'

function money(minor: string, decimals: number): string {
  const negative = minor.startsWith('-')
  const digits = (negative ? minor.slice(1) : minor).padStart(decimals + 1, '0')
  const whole = decimals ? digits.slice(0, -decimals) : digits
  return `${negative ? '-' : ''}${whole}${decimals ? `.${digits.slice(-decimals)}` : ''}`
}

export function CatalogStock({ view, entryId, archived, csrf, locale, basePath, saved }: {
  view: StockView | null; entryId: string; archived: boolean; csrf: string; locale: string; basePath: string; saved: boolean
}) {
  if (!view) return null
  const es = locale === 'es'
  const stock = view.stock
  const labels = es ? {
    title: 'Existencias', untracked: 'Sin seguimiento', quantity: 'Cantidad disponible', zero: 'Sin existencias', low: 'Existencias bajas',
    enable: 'Activar seguimiento', unit: 'Unidad', opening: 'Cantidad inicial', threshold: 'Umbral de existencias bajas (opcional)',
    date: 'Fecha', adjust: 'Ajustar existencias', change: 'Cambio en unidades (positivo o negativo)', reason: 'Motivo', review: 'Revisar ajuste',
    history: 'Historial de movimientos', empty: 'Aún no hay movimientos.', saved: 'Existencias guardadas.',
  } : {
    title: 'Stock', untracked: 'Not tracked', quantity: 'Available quantity', zero: 'Out of stock', low: 'Low stock',
    enable: 'Enable tracking', unit: 'Unit', opening: 'Opening quantity', threshold: 'Low-stock threshold (optional)',
    date: 'Date', adjust: 'Adjust stock', change: 'Change in units (positive or negative)', reason: 'Reason', review: 'Review adjustment',
    history: 'Movement history', empty: 'No movements yet.', saved: 'Stock saved.',
  }
  const fields = <><input type="hidden" name="csrf" value={csrf} /><input type="hidden" name="locale" value={locale} /><input type="hidden" name="entry" value={entryId} /></>
  const financePath = basePath.split('?')[0].replace(/\/catalog$/, '/finance')
  return <section className="mt-6" aria-labelledby="catalog-stock-title">
    <h3 id="catalog-stock-title" className={headingSectionClass}>{labels.title}</h3>
    {saved ? <p role="status">{labels.saved}</p> : null}
    {!stock ? <p>{labels.untracked}</p> : <>
      <p>{labels.quantity}: <strong>{stock.quantity} {stock.unit}</strong></p>
      {view.uncostedQuantity !== undefined ? <p>{es ? 'Unidades sin costo' : 'Uncosted units'}: <strong>{view.uncostedQuantity} {stock.unit}</strong></p> : null}
      {stock.quantity === 0 ? <p>{labels.zero}</p> : null}
      {stock.threshold !== null && stock.quantity <= stock.threshold ? <p>{labels.low}</p> : null}
    </>}
    {!stock && view.canEnable && !archived ? <details className="mt-3">
      <summary className={buttonVariants({ variant: 'secondary', className: 'min-h-11 w-fit cursor-pointer' })}>{labels.enable}</summary>
      <form method="post" action={basePath} className="mt-3 flex max-w-md flex-col gap-3">
        {fields}<input type="hidden" name="action" value="stock-enable" />
        <label className={formLabelClass}>{labels.unit}<input className={FIELD_CLASS} name="unit" required maxLength={50} /></label>
        <label className={formLabelClass}>{labels.opening}<input className={FIELD_CLASS} name="quantity" type="number" min="0" step="1" required /></label>
        <label className={formLabelClass}>{labels.threshold}<input className={FIELD_CLASS} name="threshold" type="number" min="0" step="1" /></label>
        <label className={formLabelClass}>{labels.date}<input className={FIELD_CLASS} name="effectiveOn" type="date" required /></label>
        <button type="submit" className={buttonVariants({ className: 'min-h-11 w-fit' })}>{labels.enable}</button>
      </form>
    </details> : null}
    {stock && view.uncostedQuantity !== undefined && !archived ? <form method="post" action={basePath} className="mt-3">
      {fields}<button name="action" value="cost-lot-start" className={buttonVariants({ variant: 'secondary', className: 'min-h-11 w-fit' })}>{es ? 'Gestionar costos de existencias' : 'Manage stock costs'}</button>
    </form> : null}
    {stock && view.canPurchase && !archived ? <form method="post" action={basePath} className="mt-3">
      {fields}<button name="action" value="purchase-start" className={buttonVariants({ variant: 'secondary', className: 'min-h-11 w-fit' })}>{es ? 'Registrar compra' : 'Record purchase'}</button>
    </form> : null}
    {stock && view.canConsume && !archived ? <form method="post" action={basePath} className="mt-3">
      {fields}<button name="action" value="consumption-start" className={buttonVariants({ variant: 'secondary', className: 'min-h-11 w-fit' })}>{es ? 'Registrar o corregir consumo' : 'Record or correct consumption'}</button>
    </form> : null}
    {stock && view.saleHistory?.canSell && !archived ? <form method="post" action={basePath} className="mt-3">
      {fields}<button name="action" value="sale-start" className={buttonVariants({ variant: 'secondary', className: 'min-h-11 w-fit' })}>{es ? 'Registrar venta' : 'Record sale'}</button>
    </form> : null}
    {stock && view.canAdjust && !archived ? <details className="mt-3">
      <summary className={buttonVariants({ variant: 'secondary', className: 'min-h-11 w-fit cursor-pointer' })}>{labels.adjust}</summary>
      <form method="post" action={basePath} className="mt-3 flex max-w-md flex-col gap-3">
        {fields}<input type="hidden" name="action" value="stock-review" />
        <label className={formLabelClass}>{labels.change}<input className={FIELD_CLASS} name="quantity" type="number" step="1" required /></label>
        <label className={formLabelClass}>{labels.date}<input className={FIELD_CLASS} name="effectiveOn" type="date" required /></label>
        <label className={formLabelClass}>{labels.reason}<textarea className={FIELD_CLASS} name="reason" required maxLength={1000} /></label>
        <button type="submit" className={buttonVariants({ className: 'min-h-11 w-fit' })}>{labels.review}</button>
      </form>
    </details> : null}
    {stock ? <><h4 className="mt-4 font-semibold">{labels.history}</h4>{view.movements.length ? <ul className="mt-2 space-y-2">{view.movements.map((movement) => <li key={movement.id} id={`movement-${movement.id}`}><time dateTime={movement.effectiveOn}>{movement.effectiveOn}</time> — {movement.quantity > 0 ? '+' : ''}{movement.quantity} {stock.unit}{movement.reason ? ` — ${movement.reason}` : ''}</li>)}</ul> : <p>{labels.empty}</p>}</> : null}
    {stock && view.consumptionHistory ? <section aria-label={es ? 'Historial de consumo' : 'Consumption history'}>
      <h4 className="mt-4 font-semibold">{es ? 'Historial de consumo' : 'Consumption history'}</h4>
      {view.consumptionHistory.consumptions.length ? <ul className="mt-2 space-y-4">{view.consumptionHistory.consumptions.map(consumption => {
        const history = view.consumptionHistory!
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
    {stock && view.saleHistory ? <section aria-label={es ? 'Ventas' : 'Sales'}>
      <h4 className="mt-4 font-semibold">{es ? 'Ventas' : 'Sales'}</h4>
      {view.saleHistory.sales.length ? <ul className="mt-2 space-y-4">{view.saleHistory.sales.map(sale => {
        const totalMinor = sale.totalMinor ?? sale.saleValueMinor ?? (BigInt(sale.agreedPriceMinor) * BigInt(sale.quantity)).toString()
        const amount = money(sale.agreedPriceMinor, sale.currencyDecimals)
        const saleValue = money(totalMinor, sale.currencyDecimals)
        const corrected = view.saleHistory?.sales.some(candidate => candidate.correctionOf === sale.id)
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
          {view.saleHistory?.canCorrect && !sale.correctionOf && !corrected ? <form method="post" action={basePath}>{fields}<input type="hidden" name="saleId" value={sale.id} /><button name="action" value="sale-correction-start" className={buttonVariants({ variant: 'secondary', className: 'min-h-11 w-fit' })}>{es ? 'Cancelar venta' : 'Cancel sale'}</button></form> : null}
        </li>
      })}</ul> : <p>{es ? 'Aún no hay ventas.' : 'No sales yet.'}</p>}
    </section> : null}
    {stock && view.canReadPurchases ? <section aria-label={es ? 'Compras' : 'Purchases'}>
      <h4 className="mt-4 font-semibold">{es ? 'Compras' : 'Purchases'}</h4>
      {view.purchases.length ? <ul className="mt-2 space-y-4">{view.purchases.map(purchase => {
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
