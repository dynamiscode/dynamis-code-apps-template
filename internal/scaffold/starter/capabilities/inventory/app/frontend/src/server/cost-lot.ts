import { createServerFn } from '@tanstack/react-start'
import { fetchAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { text, type FlowLocale } from './stock-shared'

export type LotSource = { movementId: number; quantity: number }
export type CostSource = { movementId: number; kind: string; effectiveOn: string; reason: string; quantity: number; availableQuantity: number }
export type CostLots = {
  uncostedQuantity: number
  stock: { revision: number; unit: string }
  currencies: { code: string; decimals: number }[]
  sources: CostSource[]
  lots: { id: number; quantity: number; unitCostMinor: string; currency: string; acquiredOn: string; reference: string; reason: string; evidenceAvailable?: boolean; sources: LotSource[] | null }[]
}

export type CostLotDraft = {
  lotId: string
  quantity: string
  unitCost: string
  currency: string
  acquiredOn: string
  effectiveOn: string
  reference: string
  reason: string
  evidenceFileId: string
  attested: string
  sources: Record<string, string>
}

export type CostLotContext = CostLots & { files: { id: string; name: string }[]; filesAvailable: boolean }

export type CostLotLoadResult = { status: 200; context: CostLotContext } | { status: number; message: string }

export type CostLotReview = {
  original: { entries: [string, string][] } | null
  details: [string, string][]
  sourceDetails: string[]
  expectedRevision: number
  attestedText: string
}

export type CostLotReviewResult =
  | { status: 200; review: CostLotReview }
  | { status: number; message: string }

export type CostLotConfirmResult = {
  status: number
  ok: boolean
  unknown: boolean
  message?: string
}

async function readCostLotContext(context: Parameters<typeof fetchAuthed>[0], workspaceId: number, entryId: string, locale: FlowLocale): Promise<{ ok: true; data: CostLotContext } | { ok: false; status: number; message: string }> {
  const api = `/_internal/ui/v1/workspaces/${workspaceId}/catalog/${encodeURIComponent(entryId)}/stock/cost-lots`
  let response: Response | null = null
  try { response = await fetchAuthed(context, { path: api, method: 'GET' }) } catch { response = null }
  if (response?.status === 401) clearSessionCookies()
  if (!response?.ok) {
    return {
      ok: false,
      status: response?.status ?? 503,
      message: response?.status === 403
        ? text(locale, 'You do not have permission to view stock costs.', 'No tienes permiso para ver los costos de existencias.')
        : text(locale, 'Unable to load stock costs. Try again.', 'No se pudieron cargar los costos. Inténtalo de nuevo.'),
    }
  }
  const lots: CostLots = await response.json()
  const files: { id: string; name: string }[] = []
  let filesAvailable = true
  for (let pageNumber = 1; ; pageNumber++) {
    let fileResponse: Response | null = null
    try { fileResponse = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${workspaceId}/files?limit=100&page=${pageNumber}`, method: 'GET' }) } catch { fileResponse = null }
    if (!fileResponse?.ok) { filesAvailable = false; break }
    const filePage: unknown = await fileResponse.json().catch(() => null)
    if (!filePage || typeof filePage !== 'object' || !('canRead' in filePage) || filePage.canRead !== true || !('files' in filePage) || !Array.isArray(filePage.files) || !('total' in filePage) || typeof filePage.total !== 'number' || !Number.isSafeInteger(filePage.total) || filePage.total < 0 || !('page' in filePage) || filePage.page !== pageNumber || !('limit' in filePage) || typeof filePage.limit !== 'number' || !Number.isSafeInteger(filePage.limit) || filePage.limit < 1 || filePage.files.some(file => !file || typeof file !== 'object' || typeof file.id !== 'string' || typeof file.name !== 'string')) { filesAvailable = false; break }
    files.push(...filePage.files)
    if (files.length >= filePage.total) break
    if (filePage.files.length === 0) { filesAvailable = false; break }
  }
  return { ok: true, data: { ...lots, files, filesAvailable } }
}

export const loadCostLotContext = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<CostLotLoadResult> => {
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.entryId) return { status: 400, message: text(data.locale, 'Invalid request.', 'Solicitud no válida.') }
    const loaded = await readCostLotContext(context, data.workspaceId, data.entryId, data.locale)
    return loaded.ok ? { status: 200, context: loaded.data } : { status: loaded.status, message: loaded.message }
  })

export const reviewCostLot = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; draft: CostLotDraft; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<CostLotReviewResult> => {
    const { draft, locale } = data
    const t = (en: string, es: string) => text(locale, en, es)
    const loaded = await readCostLotContext(context, data.workspaceId, data.entryId, locale)
    if (!loaded.ok) return { status: loaded.status, message: loaded.message }
    const lots = loaded.data
    const { files, filesAvailable } = lots
    const es = locale === 'es'
    const separator = es ? ',' : '.'
    const evidenceStatus = (available: boolean | undefined) => available === true ? t('Evidence available', 'Respaldo disponible') : available === false ? t('Evidence unavailable', 'Respaldo no disponible') : t('No evidence', 'Sin respaldo')
    const selectedLot = lots.lots.find(lot => String(lot.id) === draft.lotId)
    const sources = lots.sources ?? []
    const allocations = Object.entries(draft.sources).filter(([name, amount]) => /^source-\d+$/.test(name) && amount !== '' && amount !== '0')
    const missingSources = Object.entries(draft.sources).filter(([name, amount]) => /^source-\d+$/.test(name) && amount !== '' && amount !== '0' && !sources.some(source => `source-${source.movementId}` === name))
    const quantity = Number(draft.quantity)
    const evidence = draft.evidenceFileId
    const sourcesValid = allocations.length > 0 && missingSources.length === 0 && allocations.every(([name, amount]) => {
      const source = sources.find(item => `source-${item.movementId}` === name)
      const parsed = Number(amount)
      const existing = selectedLot?.sources?.find(item => `source-${item.movementId}` === name)?.quantity ?? 0
      return !!source && /^\d+$/.test(amount) && Number.isSafeInteger(parsed) && parsed > 0 && parsed <= source.availableQuantity + existing
    }) && allocations.reduce((sum, [, amount]) => sum + Number(amount), 0) === quantity
    const currencyCode = draft.currency.trim().toUpperCase()
    const currency = lots.currencies?.find(item => item.code === currencyCode)
    const originalCurrency = selectedLot && lots.currencies?.find(item => item.code === selectedLot.currency)
    if (!currency || (selectedLot && !originalCurrency)) {
      return { status: 422, message: t('Currency precision is unavailable. Check the workspace currency settings before reviewing this cost.', 'La precisión de la moneda no está disponible. Revisa la configuración de monedas del espacio de trabajo antes de revisar este costo.') }
    }
    const amountParts = draft.unitCost.trim().split(separator)
    const proposedCost = currency && amountParts.length <= 2 && /^\d+$/.test(amountParts[0]) && (amountParts.length === 1 || (currency.decimals > 0 && /^\d+$/.test(amountParts[1]) && amountParts[1].length <= currency.decimals))
      ? `${amountParts[0]}${currency.decimals ? separator + (amountParts[1] ?? '').padEnd(currency.decimals, '0') : ''}` : ''
    const valid = Number.isSafeInteger(quantity) && quantity > 0 && !!proposedCost && /[1-9]/.test(draft.unitCost) && (!selectedLot || !!originalCurrency) && !!draft.acquiredOn && !!draft.reference.trim() && !!draft.reason.trim() && draft.attested === 'yes' && (!evidence || (filesAvailable && files.some(file => file.id === evidence))) && (!draft.lotId || (lots.lots.some(lot => String(lot.id) === draft.lotId) && !!draft.effectiveOn))
    if (!valid || !sourcesValid) {
      return { status: 422, message: t('Enter all required details and allocate the exact lot quantity to available source movements. Corrections also require an effective date.', 'Introduce todos los datos obligatorios y asigna la cantidad exacta del lote a movimientos de origen disponibles. Las correcciones también requieren fecha efectiva.') }
    }
    const details: [string, string][] = [
      [t('Lot', 'Lote'), draft.lotId || t('Uncosted units', 'Unidades sin costo')],
      [t('Quantity', 'Cantidad'), draft.quantity],
      [t('Unit cost', 'Costo unitario'), `${proposedCost} ${currencyCode}`],
      [t('Acquisition date', 'Fecha de adquisición'), draft.acquiredOn],
      ...(selectedLot ? [[t('Correction effective date', 'Fecha efectiva de corrección'), draft.effectiveOn] as [string, string]] : []),
      [t('Reference', 'Referencia'), draft.reference],
      [t('Reason', 'Motivo'), draft.reason],
      [t('Evidence file ID', 'ID de archivo de respaldo'), evidence],
    ]
    const sourceDetails = allocations.map(([name, amount]) => {
      const source = sources.find(item => `source-${item.movementId}` === name)
      return source ? `${source.effectiveOn} — ${source.kind} — ${source.reason} (${t('movement', 'movimiento')} ${source.movementId}): ${amount} ${lots.stock.unit}` : ''
    }).filter(Boolean)
    const original = selectedLot
    const digits = original && originalCurrency ? original.unitCostMinor.padStart(originalCurrency.decimals + 1, '0') : ''
    const originalCost = originalCurrency?.decimals ? `${digits.slice(0, -originalCurrency.decimals)}${separator}${digits.slice(-originalCurrency.decimals)}` : digits
    return {
      status: 200,
      review: {
        original: original && originalCurrency ? {
          entries: [
            [t('Quantity', 'Cantidad'), String(original.quantity)],
            [t('Unit cost', 'Costo unitario'), `${originalCost} ${original.currency}`],
            [t('Acquisition date', 'Fecha de adquisición'), original.acquiredOn],
            [t('Reference', 'Referencia'), original.reference],
            [t('Reason', 'Motivo'), original.reason],
            [t('Evidence', 'Respaldo'), evidenceStatus(original.evidenceAvailable)],
            [t('Current sources', 'Orígenes actuales'), original.sources?.length ? original.sources.map(source => `${t('Movement', 'Movimiento')} ${source.movementId}: ${source.quantity}`).join(', ') : t('Unresolved', 'Sin resolver')],
          ],
        } : null,
        details,
        sourceDetails,
        expectedRevision: lots.stock.revision,
        attestedText: t('You attest that these details are accurate.', 'Declaras que estos datos son correctos.'),
      },
    }
  })

export const confirmCostLot = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; csrf: string; draft: CostLotDraft; expectedRevision: number; operationKey: string; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<CostLotConfirmResult> => {
    const { draft, locale } = data
    const t = (en: string, es: string) => text(locale, en, es)
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.entryId || !data.operationKey || !Number.isSafeInteger(data.expectedRevision) || data.expectedRevision < 0) {
      return { status: 422, ok: false, unknown: false, message: t('The details could not be recorded. Review the fields and try again.', 'No se pudieron registrar los datos. Revisa los campos y vuelve a intentarlo.') }
    }
    const api = `/_internal/ui/v1/workspaces/${data.workspaceId}/catalog/${encodeURIComponent(data.entryId)}/stock/cost-lots`
    const lotId = draft.lotId
    const sources = Object.entries(draft.sources).filter(([name, quantity]) => /^source-\d+$/.test(name) && quantity !== '' && quantity !== '0')
      .map(([name, quantity]) => ({ movementId: Number(name.slice(7)), quantity: Number(quantity) }))
    const body = {
      quantity: Number(draft.quantity), unitCost: draft.unitCost, currency: draft.currency, locale,
      acquiredOn: draft.acquiredOn, reference: draft.reference, reason: draft.reason, evidenceFileId: draft.evidenceFileId,
      attested: draft.attested === 'yes', expectedRevision: data.expectedRevision, operationKey: data.operationKey, sources,
      ...(lotId ? { effectiveOn: draft.effectiveOn } : {}),
    }
    let response: Response
    try {
      response = await fetchAuthed(context, { path: lotId ? `${api}/${encodeURIComponent(lotId)}/corrections` : api, method: 'POST', csrf: data.csrf, body: JSON.stringify(body) })
    } catch {
      return { status: 502, ok: false, unknown: true, message: t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.') }
    }
    if (response.status === 401) clearSessionCookies()
    if (response.ok) return { status: response.status, ok: true, unknown: false, message: t('The stock cost was recorded.', 'Se registró el costo de existencias.') }
    if (response.status >= 500) return { status: response.status, ok: false, unknown: true, message: t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.') }
    return {
      status: response.status, ok: false, unknown: false,
      message: response.status === 409
        ? t('Stock or this lot changed, or the lot was consumed. Review the current details before trying again.', 'Las existencias o el lote cambiaron, o el lote fue consumido. Revisa los datos actuales antes de volver a intentarlo.')
        : response.status === 403 ? t('You do not have permission to record stock costs.', 'No tienes permiso para registrar costos de existencias.') : t('The details could not be recorded. Review the fields and try again.', 'No se pudieron registrar los datos. Revisa los campos y vuelve a intentarlo.'),
    }
  })
