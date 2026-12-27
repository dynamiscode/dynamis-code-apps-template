export const reportLabels = new Map([
  ['date', 'Fecha'], ['kind', 'Tipo'], ['sourceId', 'Origen'], ['accountId', 'Cuenta de origen'],
  ['currency', 'Moneda'], ['amount', 'Importe'], ['status', 'Estado'], ['reference', 'Referencia'],
  ['method', 'Método'], ['createdAt', 'Registrado'], ['sourceType', 'Tipo de origen'], ['recordId', 'Registro'],
  ['name', 'Nombre'], ['category', 'Categoría'], ['classification', 'Clasificación'], ['support', 'Respaldo'],
  ['documentNumber', 'Documento'], ['reason', 'Motivo'], ['dueOn', 'Vencimiento'], ['installmentId', 'Cuota'],
  ['scheduled', 'Importe previsto'], ['principal', 'Capital'], ['effectiveOn', 'Fecha efectiva'], ['supplier', 'Proveedor'],
  ['outstanding', 'Saldo pendiente'], ['origin', 'Origen'], ['movementId', 'Movimiento'], ['account', 'Cuenta'],
  ['direction', 'Dirección'], ['description', 'Descripción'], ['counterparty', 'Contraparte'], ['corrected', 'Corregido'],
  ['period', 'Período'], ['start', 'Inicio'], ['end', 'Fin'], ['group', 'Concepto'], ['sourceCount', 'Orígenes'],
  ['entryId', 'Artículo'], ['unit', 'Unidad'], ['quantity', 'Cantidad'], ['threshold', 'Mínimo'], ['lowStock', 'Existencias bajas'],
  ['unitCost', 'Costo unitario'], ['totalCost', 'Costo total'], ['costStatus', 'Estado del costo'], ['price', 'Precio de venta'],
  ['priceMode', 'Tipo de precio'], ['priceCurrency', 'Moneda del precio'], ['priceVariant', 'Variante'],
])

export const translatedColumns = new Set(['kind', 'status', 'sourceType', 'classification', 'support', 'origin', 'direction', 'corrected', 'period', 'group', 'lowStock', 'costStatus', 'priceMode'])

export const reportValues = new Map([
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
