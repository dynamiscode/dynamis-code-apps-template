const reportLabels = new Map([
  ['date', 'Fecha'], ['kind', 'Tipo'], ['sourceId', 'ID de origen'], ['accountId', 'ID de cuenta'],
  ['currency', 'Moneda'], ['amount', 'Importe'], ['status', 'Estado'], ['reference', 'Referencia'],
  ['method', 'Método'], ['createdAt', 'Registrado'], ['sourceType', 'Tipo de origen'], ['recordId', 'ID de registro'],
  ['name', 'Nombre'], ['category', 'Categoría'], ['classification', 'Clasificación'], ['support', 'Respaldo'],
  ['documentNumber', 'Documento'], ['reason', 'Motivo'], ['dueOn', 'Vencimiento'], ['installmentId', 'ID de cuota'],
  ['scheduled', 'Importe previsto'], ['principal', 'Capital'], ['effectiveOn', 'Fecha efectiva'], ['supplier', 'Proveedor'],
  ['outstanding', 'Saldo pendiente'], ['origin', 'Origen'], ['movementId', 'ID de movimiento'], ['account', 'Cuenta'],
  ['direction', 'Dirección'], ['description', 'Descripción'], ['counterparty', 'Contraparte'], ['corrected', 'Corregido'],
  ['period', 'Período'], ['start', 'Inicio'], ['end', 'Fin'], ['group', 'Concepto'], ['sourceCount', 'Orígenes'],
  ['entryId', 'ID de artículo'], ['unit', 'Unidad'], ['quantity', 'Cantidad'], ['threshold', 'Mínimo'], ['lowStock', 'Existencias bajas'],
  ['unitCost', 'Costo unitario'], ['totalCost', 'Costo total'], ['costStatus', 'Estado del costo'], ['price', 'Precio de venta'],
  ['priceMode', 'Tipo de precio'], ['priceCurrency', 'Moneda del precio'], ['priceVariant', 'Variante'],
])

export const translatedColumns = new Set(['kind', 'status', 'sourceType', 'classification', 'support', 'origin', 'direction', 'corrected', 'period', 'group', 'lowStock', 'costStatus', 'priceMode'])

const reportValues = new Map([
  ['valued', 'Valorado'], ['unavailable', 'No disponible'],
  ['fixed', 'Fijo'], ['variable', 'Variable'], ['unclassified', 'Sin clasificar'], ['unsupported', 'Sin respaldo'], ['supported', 'Con respaldo'],
  ['supplier_bill', 'Factura de proveedor'], ['inventory_purchase', 'Compra de inventario'], ['provider_fee', 'Comisión del procesador'],
  ['inventory_consumption', 'Consumo de inventario'], ['card_interest_fee', 'Intereses y comisiones'], ['debt_installment', 'Cuota de deuda'],
  ['card_statement', 'Extracto de tarjeta'], ['receipt', 'Pago recibido'], ['collection', 'Cobro'], ['collection_reversal', 'Reversión del cobro'],
  ['recorded', 'Registrado'], ['recognized', 'Reconocido'], ['scheduled', 'Programado'], ['open', 'Pendiente'], ['partial', 'Parcial'],
  ['paid', 'Pagado'], ['due', 'Por vencer'], ['overdue', 'Vencido'], ['settled', 'Liquidado'], ['pending', 'Pendiente'],
  ['in', 'Entrada'], ['out', 'Salida'], ['yes', 'Sí'], ['no', 'No'], ['true', 'Sí'], ['false', 'No'],
  ['direct', 'Registro en cuenta'], ['principal', 'Capital'], ['provider_settlement', 'Liquidación del procesador'], ['transfer', 'Transferencia'],
  ['opening', 'Saldo inicial'], ['receipts', 'Cobros'], ['payments', 'Pagos'], ['transfers', 'Transferencias'], ['closing', 'Saldo de cierre'],
  ['day', 'Día'], ['seven', 'Siete días'], ['fifteen', 'Quince días'], ['month', 'Mes'], ['custom', 'Personalizado'],
])

function sentenceCase(value: string) {
  const words = value.replaceAll('_', ' ').replace(/[A-Z]/g, letter => ' ' + letter.toLowerCase())
  return words.charAt(0).toUpperCase() + words.slice(1)
}

export function reportLabel(key: string, locale: string) {
  if (locale === 'es') return reportLabels.get(key) ?? key
  if (key === 'dueOn') return 'Due date'
  if (key === 'effectiveOn') return 'Effective date'
  if (key === 'createdAt') return 'Recorded'
  return sentenceCase(key).replace(/ id$/, ' ID')
}

export function reportValue(value: string, locale: string) {
  return locale === 'es' ? reportValues.get(value) ?? value : sentenceCase(value)
}

export function reportTime(value: string) {
  return /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?Z$/.test(value)
    ? `${value.slice(0, 10)} ${value.slice(11, 19)} UTC`
    : value
}
