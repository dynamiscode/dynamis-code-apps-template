import { createServerFn } from '@tanstack/react-start'
import { fetchAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { text, validDate, type FlowLocale } from './stock-shared'
import type { StockView } from './stock'
import type { CurrencySettingsContext, ExpenseCategoriesContext } from './private-ui-types'

type Consumption = { id: number; movementId: number; correctionOf?: number; quantity: number; effectiveOn: string; reason: string; categoryId: string; classification: string; amounts: { currency: string; amountMinor: string }[] }

export type ConsumptionDraft = {
  consumptionId: string
  quantity: string
  effectiveOn: string
  reason: string
  categoryId: string
  classification: string
}

export type ConsumptionContext = {
  stock: { quantity: number; unit: string; revision: number }
  categories: { id: string; name: string }[]
  originals: { id: number; quantity: number; effectiveOn: string; reason: string }[]
}

export type ConsumptionLoadResult = { status: 200; context: ConsumptionContext } | { status: number; message: string }

export type ConsumptionReview = {
  original: { effectiveOn: string; reason: string } | null
  details: [string, string][]
  amounts: string[]
  note: string
  expectedRevision: number
  correction: boolean
}

export type ConsumptionReviewResult =
  | { status: 200; review: ConsumptionReview }
  | { status: number; message: string }

export type ConsumptionConfirmResult = {
  status: number
  ok: boolean
  unknown: boolean
  message?: string
}

type ConsumptionData = {
  stock: NonNullable<StockView['stock']>
  categories: { id: string; name: string }[]
  originals: ConsumptionContext['originals']
  consumptions: Consumption[]
  currencies: { code: string; decimals: number }[]
}

async function readConsumptionData(context: Parameters<typeof fetchAuthed>[0], workspaceId: number, entryId: string, locale: FlowLocale): Promise<{ ok: true; data: ConsumptionData } | { ok: false; status: number; message: string }> {
  const api = `/_internal/ui/v1/workspaces/${workspaceId}`
  const path = `${api}/catalog/${encodeURIComponent(entryId)}/stock/consumptions`
  let readDenied = false
  const read = async <T,>(url: string): Promise<T | null> => {
    try {
      const response = await fetchAuthed(context, { path: url, method: 'GET' })
      if (response.status === 401) { clearSessionCookies(); readDenied = true }
      if (response.status === 401 || response.status === 403) readDenied = true
      return response.ok ? await response.json() as T : null
    } catch {
      return null
    }
  }
  const [stock, categories, history, currencies] = await Promise.all([
    read<StockView>(`${api}/catalog/${encodeURIComponent(entryId)}/stock`),
    read<ExpenseCategoriesContext>(`${api}/settings/transactions/categories`),
    read<{ consumptions: Consumption[] }>(path),
    read<CurrencySettingsContext>(`${api}/settings/currencies`),
  ])
  if (!stock?.stock || stock.canConsume !== true || !categories?.canRead || !history || !currencies?.canRead) {
    const denied = readDenied || (stock?.stock && stock.canConsume !== true) || categories?.canRead === false || currencies?.canRead === false
    return { ok: false, status: denied ? 403 : 503, message: text(locale, 'Required details or permissions are unavailable.', 'Los datos o permisos necesarios no están disponibles.') }
  }
  const consumptions = Array.isArray(history.consumptions) ? history.consumptions : []
  const activeCategories = categories.categories.filter(item => !item.archived).map(item => ({ id: item.id, name: item.name }))
  const originals = consumptions.filter(item => !item.correctionOf && !consumptions.some(correction => correction.correctionOf === item.id))
    .map(item => ({ id: item.id, quantity: item.quantity, effectiveOn: item.effectiveOn, reason: item.reason }))
  return { ok: true, data: { stock: stock.stock, categories: activeCategories, originals, consumptions, currencies: currencies.currencies } }
}

export const loadConsumptionContext = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<ConsumptionLoadResult> => {
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.entryId) return { status: 400, message: text(data.locale, 'Invalid request.', 'Solicitud no válida.') }
    const loaded = await readConsumptionData(context, data.workspaceId, data.entryId, data.locale)
    if (!loaded.ok) return { status: loaded.status, message: loaded.message }
    return { status: 200, context: { stock: loaded.data.stock, categories: loaded.data.categories, originals: loaded.data.originals } }
  })

export const reviewConsumption = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; csrf: string; draft: ConsumptionDraft; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<ConsumptionReviewResult> => {
    const { draft, locale } = data
    const t = (en: string, es: string) => text(locale, en, es)
    const loaded = await readConsumptionData(context, data.workspaceId, data.entryId, locale)
    if (!loaded.ok) return { status: loaded.status, message: text(locale, 'Required details or permissions are unavailable. Your draft is preserved below.', 'Los datos o permisos necesarios no están disponibles. Tu borrador se conserva a continuación.') }
    const { stock, categories, consumptions, currencies } = loaded.data
    const api = `/_internal/ui/v1/workspaces/${data.workspaceId}`
    const path = `${api}/catalog/${encodeURIComponent(data.entryId)}/stock/consumptions`
    const correctedIds = new Set(consumptions.filter(item => item.correctionOf).map(item => item.correctionOf))
    const selected = consumptions.find(item => String(item.id) === draft.consumptionId && !item.correctionOf && !correctedIds.has(item.id))
    const quantity = Number(draft.quantity)
    const date = draft.effectiveOn
    const fail = (status: number, message: string): ConsumptionReviewResult => ({ status, message })
    if (!validDate(date) || !draft.reason.trim() || (draft.consumptionId && !selected) || (!draft.consumptionId && (!Number.isSafeInteger(quantity) || quantity < 1 || !categories.some(item => item.id === draft.categoryId) || !['fixed', 'variable'].includes(draft.classification)))) {
      return fail(422, t('Enter a valid date and reason. For a new consumption, enter positive whole units and select an active category and classification.', 'Introduce una fecha válida y un motivo. Para un consumo nuevo, introduce unidades enteras positivas y selecciona una categoría activa y clasificación.'))
    }
    let amounts = selected?.amounts
    let resultingStock = selected ? stock.quantity + selected.quantity : undefined
    if (!selected) {
      let preview: Response
      try {
        preview = await fetchAuthed(context, {
          path: `${path}/preview`, method: 'POST', csrf: data.csrf,
          body: JSON.stringify({ quantity, effectiveOn: date, reason: draft.reason, categoryId: draft.categoryId, classification: draft.classification, expectedRevision: stock.revision }),
        })
      } catch {
        return fail(503, t('Unable to preview FIFO costs. Your draft is preserved; try again.', 'No se pudieron previsualizar los costos FIFO. Tu borrador se conserva; inténtalo de nuevo.'))
      }
      if (preview.status === 401) clearSessionCookies()
      if (!preview.ok) return fail(preview.status, preview.status === 409
        ? t('Stock or FIFO history changed, units are uncosted, or a later allocation prevents this date. Review stock costs, choose a later date, or reconcile inventory history.', 'Las existencias o el historial FIFO cambiaron, hay unidades sin costo o una asignación posterior impide esta fecha. Revisa los costos, elige una fecha posterior o concilia el historial de inventario.')
        : t('Unable to preview FIFO costs. Review your details and try again.', 'No se pudieron previsualizar los costos FIFO. Revisa los datos e inténtalo de nuevo.'))
      const result: { amounts?: Consumption['amounts']; stock?: StockView['stock'] } = await preview.json().catch(() => ({}))
      if (!result.stock || result.stock.unit !== stock.unit) return fail(409, t('Stock details are unavailable. Your draft is preserved; review again.', 'Los datos de existencias no están disponibles. Tu borrador se conserva; vuelve a revisar.'))
      resultingStock = result.stock.quantity
      amounts = result.amounts
    }
    if (!Array.isArray(amounts) || !amounts.length || amounts.some(amount => !/^\d+$/.test(amount.amountMinor) || !currencies.some(currency => currency.code === amount.currency && Number.isSafeInteger(currency.decimals) && currency.decimals >= 0))) {
      return fail(503, t('Currency precision or FIFO cost is unavailable. Your draft is preserved.', 'La precisión de moneda o el costo FIFO no están disponibles. Tu borrador se conserva.'))
    }
    const formatted = amounts.map(amount => {
      const precision = currencies.find(currency => currency.code === amount.currency)!.decimals
      const digits = amount.amountMinor.padStart(precision + 1, '0')
      const value = precision ? `${digits.slice(0, -precision)}${locale === 'es' ? ',' : '.'}${digits.slice(-precision)}` : digits
      return `${value} ${amount.currency}`
    })
    if (resultingStock === undefined || !Number.isSafeInteger(resultingStock) || resultingStock < 0) return fail(409, t('The resulting stock cannot be represented safely. Review current stock and your draft.', 'Las existencias resultantes no se pueden representar de forma segura. Revisa las existencias actuales y tu borrador.'))
    const category = categories.find(item => item.id === (selected?.categoryId ?? draft.categoryId))
    const details: [string, string][] = [
      [t('Action', 'Acción'), selected ? t('Correct consumption', 'Corregir consumo') : t('Record consumption', 'Registrar consumo')],
      [t('Quantity', 'Cantidad'), String(selected?.quantity ?? quantity)],
      [t('Current stock', 'Existencias actuales'), `${stock.quantity} ${stock.unit}`],
      [t('Resulting stock', 'Existencias resultantes'), `${resultingStock} ${stock.unit}`],
      [t('Stock revision', 'Revisión de existencias'), String(stock.revision)],
      [t('Effective date', 'Fecha efectiva'), date],
      [t('Reason', 'Motivo'), draft.reason],
      [t('Expense category', 'Categoría de gasto'), category?.name ?? selected?.categoryId ?? ''],
      [t('Classification', 'Clasificación'), selected?.classification ?? draft.classification],
    ]
    return {
      status: 200,
      review: {
        original: selected ? { effectiveOn: selected.effectiveOn, reason: selected.reason } : null,
        details,
        amounts: formatted,
        note: selected
          ? t('This reverses the original consumption and its classified expense.', 'Esto revierte el consumo original y su gasto clasificado.')
          : t('The expense uses dated FIFO stock costs. Confirmation checks the stock revision again.', 'El gasto usa costos FIFO fechados. La confirmación comprueba de nuevo la revisión de existencias.'),
        expectedRevision: stock.revision,
        correction: Boolean(selected),
      },
    }
  })

export const confirmConsumption = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; csrf: string; draft: ConsumptionDraft; expectedRevision: number; operationKey: string; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<ConsumptionConfirmResult> => {
    const { draft, locale } = data
    const t = (en: string, es: string) => text(locale, en, es)
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.entryId || !data.operationKey || !Number.isSafeInteger(data.expectedRevision) || data.expectedRevision < 0) {
      return { status: 422, ok: false, unknown: false, message: t('The consumption could not be recorded. Review the details and try again.', 'No se pudo registrar el consumo. Revisa los datos e inténtalo de nuevo.') }
    }
    const api = `/_internal/ui/v1/workspaces/${data.workspaceId}`
    const path = `${api}/catalog/${encodeURIComponent(data.entryId)}/stock/consumptions`
    const correction = draft.consumptionId
    const body = correction
      ? { effectiveOn: draft.effectiveOn, reason: draft.reason, expectedRevision: data.expectedRevision, operationKey: data.operationKey }
      : { quantity: Number(draft.quantity), effectiveOn: draft.effectiveOn, reason: draft.reason, categoryId: draft.categoryId, classification: draft.classification, expectedRevision: data.expectedRevision, operationKey: data.operationKey }
    let response: Response
    try {
      response = await fetchAuthed(context, { path: correction ? `${path}/${encodeURIComponent(correction)}/corrections` : path, method: 'POST', csrf: data.csrf, body: JSON.stringify(body) })
    } catch {
      return { status: 502, ok: false, unknown: true, message: t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.') }
    }
    if (response.status === 401) clearSessionCookies()
    if (response.ok) {
      return {
        status: response.status, ok: true, unknown: false,
        message: correction ? t('The consumption was corrected.', 'Se corrigió el consumo.') : t('The consumption and classified expense were recorded.', 'Se registraron el consumo y el gasto clasificado.'),
      }
    }
    if (response.status >= 500) return { status: response.status, ok: false, unknown: true, message: t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.') }
    return {
      status: response.status, ok: false, unknown: false,
      message: response.status === 409
        ? t('Stock or FIFO history changed, the units are uncosted, or a later allocation prevents this backdated change. Review current stock and costs; choose a later date or reconcile inventory history, then review again.', 'Las existencias o el historial FIFO cambiaron, las unidades no tienen costo o una asignación posterior impide este cambio con fecha anterior. Revisa las existencias y los costos actuales; elige una fecha posterior o concilia el historial de inventario y vuelve a revisar.')
        : response.status === 403 ? t('You do not have permission to record this consumption.', 'No tienes permiso para registrar este consumo.') : t('The consumption could not be recorded. Review the details and try again.', 'No se pudo registrar el consumo. Revisa los datos e inténtalo de nuevo.'),
    }
  })
