import { getCookies } from '@tanstack/react-start/server'
import { csrfCookieName, fetchAuthed, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, localeFromForm, parseWorkspaceParam, requireSessionRedirect, getShellOrNull } from './native-form'

type LotSource = { movementId: number; quantity: number }
type CostSource = { movementId: number; kind: string; effectiveOn: string; reason: string; quantity: number; availableQuantity: number }
type CostLots = { uncostedQuantity: number; stock: { revision: number; unit: string }; currencies: { code: string; decimals: number }[]; sources: CostSource[]; lots: { id: number; quantity: number; unitCostMinor: string; currency: string; acquiredOn: string; reference: string; reason: string; evidenceAvailable?: boolean; sources: LotSource[] | null }[] }

export async function handleCostLotMutation(request: Request, rawWorkspaceId: string, form: FormData): Promise<Response> {
  const headers = { ...SECURITY_HEADERS, 'Content-Type': 'text/html; charset=utf-8', 'Content-Security-Policy': "default-src 'none'; style-src 'self'; font-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'" }
  const workspaceId = parseWorkspaceParam(rawWorkspaceId, { safe: true })
  if (workspaceId === null) return new Response('Invalid workspace', { status: 400, headers })
  const value = (name: string) => { const item = form.get(name); return typeof item === 'string' ? item : '' }
  const entry = value('entry')
  const filters = new URLSearchParams()
  const incoming = new URL(request.url).searchParams
  for (const key of ['includeArchived', 'sort', 'direction']) { const item = incoming.get(key); if (item) filters.set(key, item) }
  const base = `/workspaces/${encodeURIComponent(rawWorkspaceId)}/catalog`
  const actionURL = filters.size ? `${base}?${filters}` : base
  filters.set('entry', entry)
  const itemURL = `${base}?${filters}`
  const cookies = getCookies()
  const signedOut = requireSessionRedirect({ session: cookies[sessionCookieName], returnTo: itemURL, headers })
  if (signedOut) return signedOut
  if (!checkOrigin(request) || !value('csrf') || value('csrf') !== cookies[csrfCookieName]) return new Response('Forbidden', { status: 403, headers })
  const action = value('action')
  if (!entry || !['cost-lot-start', 'cost-lot-edit', 'cost-lot-review', 'cost-lot-confirm'].includes(action)) return new Response('Invalid form', { status: 400, headers })
  const es = localeFromForm(form) === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const context = { session: cookies[sessionCookieName], origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
  const api = `/_internal/ui/v1/workspaces/${workspaceId}/catalog/${encodeURIComponent(entry)}/stock/cost-lots`
  const operationKey = value('operationKey') || crypto.randomUUID()
  const fields = ['lotId', 'quantity', 'unitCost', 'currency', 'acquiredOn', 'effectiveOn', 'reference', 'reason', 'evidenceFileId', 'attested']
  const common = hiddenField('csrf', value('csrf')) + hiddenField('locale', es ? 'es' : 'en') + hiddenField('entry', entry) + hiddenField('operationKey', operationKey)
  const sourceFields = () => Array.from(form.entries()).filter(([key, item]) => /^source-\d+$/.test(key) && typeof item === 'string').map(([key, item]) => [key, String(item)] as const)
  const hidden = () => common + fields.map(name => hiddenField(name, value(name))).join('') + sourceFields().map(([key, item]) => hiddenField(key, item)).join('') + hiddenField('expectedRevision', value('expectedRevision'))
  const fieldClass = 'min-h-11 w-full min-w-0 max-w-full rounded-md border border-border-strong bg-surface px-3 py-2 text-base focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2'
  const buttonClass = 'min-h-11 w-fit max-w-full rounded-md bg-primary px-4 py-2 font-medium text-primary-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2'
  const page = async (title: string, content: string, status = 200) => {
    const shell = await getShellOrNull(context, workspaceId)
    const theme = shell?.user?.theme === 'light' ? 'brand-light' : shell?.user?.theme === 'dark' ? 'brand-dark' : 'brand'
    const html = `<!doctype html><html lang="${es ? 'es' : 'en'}" data-theme="${theme}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escapeHTML(title)}</title><link rel="stylesheet" href="/workspaces/${workspaceId}/engagements/actions/recovery-style"></head><body class="min-h-screen bg-background text-foreground"><main class="mx-auto flex w-full max-w-2xl flex-col gap-6 break-words p-4"><h1 class="text-2xl font-semibold" tabindex="-1" autofocus>${escapeHTML(title)}</h1>${content}<p><a class="text-primary underline underline-offset-4" href="${escapeHTML(itemURL)}">${t('Back to item', 'Volver al elemento')}</a></p></main></body></html>`
    return new Response(html, { status, headers })
  }
  const formAction = escapeHTML(actionURL)
  const unknown = () => page(t('Result unknown', 'Resultado desconocido'), `<p role="alert">${t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.')}</p><form method="post" action="${formAction}">${hidden()}<button class="${buttonClass}" name="action" value="cost-lot-confirm">${t('Retry same request', 'Reintentar la misma solicitud')}</button></form>`, 503)
  let error = ''
  let status = 200
  if (action === 'cost-lot-confirm') {
    const lotId = value('lotId')
    const sources = sourceFields().filter(([, quantity]) => quantity !== '' && quantity !== '0').map(([key, quantity]) => ({ movementId: Number(key.slice(7)), quantity: Number(quantity) }))
    const body = { quantity: Number(value('quantity')), unitCost: value('unitCost'), currency: value('currency'), locale: es ? 'es' : 'en', acquiredOn: value('acquiredOn'), reference: value('reference'), reason: value('reason'), evidenceFileId: value('evidenceFileId'), attested: value('attested') === 'yes', expectedRevision: Number(value('expectedRevision')), operationKey, sources, ...(lotId ? { effectiveOn: value('effectiveOn') } : {}) }
    let response: Response
    try { response = await fetchAuthed(context, { path: lotId ? `${api}/${encodeURIComponent(lotId)}/corrections` : api, method: 'POST', csrf: value('csrf'), body: JSON.stringify(body) }) } catch { return unknown() }
    if (response.ok) return page(t('Stock cost recorded', 'Costo de existencias registrado'), `<p role="status">${t('The stock cost was recorded.', 'Se registró el costo de existencias.')}</p>`)
    if (response.status >= 500) return unknown()
    status = response.status
    error = response.status === 409 ? t('Stock or this lot changed, or the lot was consumed. Review the current details before trying again.', 'Las existencias o el lote cambiaron, o el lote fue consumido. Revisa los datos actuales antes de volver a intentarlo.') : response.status === 403 ? t('You do not have permission to record stock costs.', 'No tienes permiso para registrar costos de existencias.') : t('The details could not be recorded. Review the fields and try again.', 'No se pudieron registrar los datos. Revisa los campos y vuelve a intentarlo.')
  }
  const response = await fetchAuthed(context, { path: api, method: 'GET' }).catch(() => null)
  if (!response?.ok) return page(t('Stock costs unavailable', 'Costos de existencias no disponibles'), `<p role="alert">${response?.status === 403 ? t('You do not have permission to view stock costs.', 'No tienes permiso para ver los costos de existencias.') : t('Unable to load stock costs. Try again.', 'No se pudieron cargar los costos. Inténtalo de nuevo.')}</p><form method="post" action="${formAction}">${hidden()}<button name="action" value="cost-lot-edit">${t('Retry with draft', 'Reintentar con borrador')}</button></form>`, response?.status ?? 503)
  const lots: CostLots = await response.json()
  const files: { id: string; name: string }[] = []
  let filesAvailable = true
  for (let pageNumber = 1; ; pageNumber++) {
    const fileResponse = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${workspaceId}/files?limit=100&page=${pageNumber}`, method: 'GET' }).catch(() => null)
    if (!fileResponse?.ok) { filesAvailable = false; break }
    const filePage: unknown = await fileResponse.json().catch(() => null)
    if (!filePage || typeof filePage !== 'object' || !('canRead' in filePage) || filePage.canRead !== true || !('files' in filePage) || !Array.isArray(filePage.files) || !('total' in filePage) || typeof filePage.total !== 'number' || !Number.isSafeInteger(filePage.total) || filePage.total < 0 || !('page' in filePage) || filePage.page !== pageNumber || !('limit' in filePage) || typeof filePage.limit !== 'number' || !Number.isSafeInteger(filePage.limit) || filePage.limit < 1 || filePage.files.some(file => !file || typeof file !== 'object' || typeof file.id !== 'string' || typeof file.name !== 'string')) { filesAvailable = false; break }
    files.push(...filePage.files)
    if (files.length >= filePage.total) break
    if (filePage.files.length === 0) { filesAvailable = false; break }
  }
  const input = (name: string, label: string, type = 'text', extra = '') => {
    if (name !== 'evidenceFileId') return `<p><label class="grid gap-1 font-medium">${escapeHTML(label)} <input class="${fieldClass}" name="${name}" type="${type}" value="${escapeHTML(value(name))}" ${extra}></label></p>`
    if (!filesAvailable) return value(name) ? `<p role="alert">${t('The selected evidence file cannot be checked right now. Remove it or retry later.', 'No se puede comprobar el archivo de respaldo seleccionado. Elimínalo o vuelve a intentarlo más tarde.')}</p><label class="grid gap-1 font-medium">${t('Evidence', 'Respaldo')} <select class="${fieldClass}" name="${name}"><option value="${escapeHTML(value(name))}" selected>${escapeHTML(value(name))}</option><option value="">${t('Remove evidence', 'Eliminar respaldo')}</option></select></label>` : ''
    const missing = value(name) && !files.some(file => file.id === value(name)) ? `<option value="${escapeHTML(value(name))}" selected>${t('Unavailable file', 'Archivo no disponible')}: ${escapeHTML(value(name))}</option>` : ''
    return `<p><label class="grid gap-1 font-medium">${t('Existing evidence file (optional)', 'Archivo existente de respaldo (opcional)')} <select class="${fieldClass}" name="${name}"><option value="">${t('None', 'Ninguno')}</option>${missing}${files.map(file => `<option value="${escapeHTML(file.id)}"${file.id === value(name) ? ' selected' : ''}>${escapeHTML(file.name)} (${escapeHTML(file.id)})</option>`).join('')}</select></label></p>`
  }
  const missingLot = value('lotId') && !lots.lots.some(lot => String(lot.id) === value('lotId'))
  const evidenceStatus = (available: boolean | undefined) => available === true ? t('Evidence available', 'Respaldo disponible') : available === false ? t('Evidence unavailable', 'Respaldo no disponible') : t('No evidence', 'Sin respaldo')
  const options = `<option value="">${t('Record uncosted units', 'Registrar unidades sin costo')}</option>` + (missingLot ? `<option value="${escapeHTML(value('lotId'))}" selected>${t('Unavailable lot', 'Lote no disponible')}: ${escapeHTML(value('lotId'))}</option>` : '') + lots.lots.map(lot => `<option value="${lot.id}"${value('lotId') === String(lot.id) ? ' selected' : ''}>${escapeHTML(lot.acquiredOn)} — ${lot.quantity} ${escapeHTML(lots.stock.unit)} — ${escapeHTML(lot.reference)} — ${evidenceStatus(lot.evidenceAvailable)}${!lot.sources?.length ? ` — ${t('Source unresolved', 'Origen sin resolver')}` : ''}</option>`).join('')
  const selectedLot = lots.lots.find(lot => String(lot.id) === value('lotId'))
  const sources = lots.sources ?? []
  const sourceInputs = sources.map(source => {
    const name = `source-${source.movementId}`
    return `<div class="grid gap-2 rounded-md border border-border-strong p-4"><p id="${name}-description">${escapeHTML(source.effectiveOn)} — ${escapeHTML(source.kind)} — ${escapeHTML(source.reason)}. ${t('Movement', 'Movimiento')} ${source.movementId}: ${source.quantity} ${escapeHTML(lots.stock.unit)}; ${t('unallocated', 'sin asignar')}: ${source.availableQuantity}</p><label class="grid gap-1 font-medium">${t('Quantity from movement', 'Cantidad del movimiento')} ${source.movementId} <input class="${fieldClass}" name="${name}" aria-describedby="${name}-description" type="number" min="0" step="1" inputmode="numeric" value="${escapeHTML(value(name))}"></label></div>`
  }).join('')
  const missingSources = sourceFields().filter(([name, amount]) => amount !== '' && amount !== '0' && !sources.some(source => `source-${source.movementId}` === name))
  const missingSourceInputs = missingSources.map(([name, amount]) => `<p role="alert">${t('Movement no longer available', 'Movimiento ya no disponible')}: ${escapeHTML(name.slice(7))} <label>${t('Quantity from unavailable movement', 'Cantidad del movimiento no disponible')} ${escapeHTML(name.slice(7))} <input class="${fieldClass}" type="number" min="0" step="1" name="${escapeHTML(name)}" value="${escapeHTML(amount)}"></label></p>`).join('')
  const edit = (message = '', code = 200) => page(t('Stock costs', 'Costos de existencias'), `${message ? `<p class="rounded-md border border-destructive bg-destructive/10 p-4" role="alert">${escapeHTML(message)}</p>` : ''}<p>${t('Uncosted units', 'Unidades sin costo')}: ${lots.uncostedQuantity} ${escapeHTML(lots.stock.unit)}</p><p>${t('Correct only an unconsumed lot. Corrections do not change stock quantity. Lots marked source unresolved have no verified source; past consumption remains unresolved.', 'Corrige solo un lote no consumido. Las correcciones no cambian las existencias. Los lotes con origen sin resolver no tienen origen verificado; el consumo pasado sigue sin resolver.')}</p><form class="grid gap-4" method="post" action="${formAction}">${common}<p><label class="grid gap-1 font-medium">${t('Action', 'Acción')} <select class="${fieldClass}" name="lotId">${options}</select></label></p>${input('quantity', t('Whole units', 'Unidades enteras'), 'number', 'min="1" step="1" required')}${input('unitCost', t('Unit cost', 'Costo unitario'), 'text', 'inputmode="decimal" required')}${input('currency', t('Currency code', 'Código de moneda'), 'text', 'required')}${input('acquiredOn', t('Acquisition date', 'Fecha de adquisición'), 'date', 'required')}${input('effectiveOn', t('Correction effective date (required for corrections)', 'Fecha efectiva de corrección (obligatoria para correcciones)'), 'date')}${input('reference', t('Reference', 'Referencia'), 'text', 'required')}${input('reason', t('Reason', 'Motivo'), 'text', 'required')}${input('evidenceFileId', t('Existing evidence file ID (optional)', 'ID de archivo existente de respaldo (opcional)'), 'number', 'min="1" step="1"')}<fieldset class="grid gap-3"><legend class="text-lg font-semibold">${t('Source movements', 'Movimientos de origen')}</legend><p>${t('Allocate the lot quantity among source movements. For corrections, the current lot’s allocation is also available.', 'Asigna la cantidad del lote entre movimientos de origen. Para correcciones, también está disponible la asignación del lote actual.')}</p>${sourceInputs || `<p>${t('No source movements available.', 'No hay movimientos de origen disponibles.')}</p>`}${missingSourceInputs}</fieldset><p><label><input name="attested" type="checkbox" value="yes"${value('attested') === 'yes' ? ' checked' : ''} required> ${t('I attest that these details are accurate.', 'Declaro que estos datos son correctos.')}</label></p><button class="${buttonClass}" name="action" value="cost-lot-review">${t('Review', 'Revisar')}</button></form>`, code)
  if (action !== 'cost-lot-review') return edit(error, status)
  const quantity = Number(value('quantity'))
  const evidence = value('evidenceFileId')
  const allocations = sourceFields().filter(([, amount]) => amount !== '' && amount !== '0')
  const sourcesValid = allocations.length > 0 && missingSources.length === 0 && allocations.every(([name, amount]) => {
    const source = sources.find(item => `source-${item.movementId}` === name)
    const parsed = Number(amount)
    const existing = selectedLot?.sources?.find(item => `source-${item.movementId}` === name)?.quantity ?? 0
    return !!source && /^\d+$/.test(amount) && Number.isSafeInteger(parsed) && parsed > 0 && parsed <= source.availableQuantity + existing
  }) && allocations.reduce((sum, [, amount]) => sum + Number(amount), 0) === quantity
  const currencyCode = value('currency').trim().toUpperCase()
  const currency = lots.currencies?.find(item => item.code === currencyCode)
  const originalCurrency = selectedLot && lots.currencies?.find(item => item.code === selectedLot.currency)
  if (!currency || (selectedLot && !originalCurrency)) return edit(t('Currency precision is unavailable. Check the workspace currency settings before reviewing this cost.', 'La precisión de la moneda no está disponible. Revisa la configuración de monedas del espacio de trabajo antes de revisar este costo.'), 422)
  const separator = es ? ',' : '.'
  const amountParts = value('unitCost').trim().split(separator)
  const proposedCost = currency && amountParts.length <= 2 && /^\d+$/.test(amountParts[0]) && (amountParts.length === 1 || (currency.decimals > 0 && /^\d+$/.test(amountParts[1]) && amountParts[1].length <= currency.decimals))
    ? `${amountParts[0]}${currency.decimals ? separator + (amountParts[1] ?? '').padEnd(currency.decimals, '0') : ''}` : ''
  const valid = Number.isSafeInteger(quantity) && quantity > 0 && !!proposedCost && /[1-9]/.test(value('unitCost')) && (!selectedLot || !!originalCurrency) && !!value('acquiredOn') && !!value('reference').trim() && !!value('reason').trim() && value('attested') === 'yes' && (!evidence || (filesAvailable && files.some(file => file.id === evidence))) && (!value('lotId') || (lots.lots.some(lot => String(lot.id) === value('lotId')) && !!value('effectiveOn')))
  if (!valid || !sourcesValid) return edit(t('Enter all required details and allocate the exact lot quantity to available source movements. Corrections also require an effective date.', 'Introduce todos los datos obligatorios y asigna la cantidad exacta del lote a movimientos de origen disponibles. Las correcciones también requieren fecha efectiva.'), 422)
  form.set('expectedRevision', String(lots.stock.revision))
  const details = [[t('Lot', 'Lote'), value('lotId') || t('Uncosted units', 'Unidades sin costo')], [t('Quantity', 'Cantidad'), value('quantity')], [t('Unit cost', 'Costo unitario'), `${proposedCost} ${currencyCode}`], [t('Acquisition date', 'Fecha de adquisición'), value('acquiredOn')], [t('Correction effective date', 'Fecha efectiva de corrección'), value('effectiveOn')], [t('Reference', 'Referencia'), value('reference')], [t('Reason', 'Motivo'), value('reason')], [t('Evidence file ID', 'ID de archivo de respaldo'), evidence]].map(([label, text]) => `<dt>${escapeHTML(label)}</dt><dd>${escapeHTML(text || '—')}</dd>`).join('')
  const sourceDetails = allocations.map(([name, amount]) => {
    const source = sources.find(item => `source-${item.movementId}` === name)
    return source ? `<li>${escapeHTML(source.effectiveOn)} — ${escapeHTML(source.kind)} — ${escapeHTML(source.reason)} (${t('movement', 'movimiento')} ${source.movementId}): ${escapeHTML(amount)} ${escapeHTML(lots.stock.unit)}</li>` : ''
  }).join('')
  const original = selectedLot
  const digits = original && originalCurrency ? original.unitCostMinor.padStart(originalCurrency.decimals + 1, '0') : ''
  const originalCost = originalCurrency?.decimals ? `${digits.slice(0, -originalCurrency.decimals)}${separator}${digits.slice(-originalCurrency.decimals)}` : digits
  const originalDetails = original ? `<h2 class="text-xl font-semibold">${t('Current lot', 'Lote actual')}</h2><dl><dt>${t('Quantity', 'Cantidad')}</dt><dd>${original.quantity}</dd><dt>${t('Unit cost', 'Costo unitario')}</dt><dd>${escapeHTML(originalCost)} ${escapeHTML(original.currency)}</dd><dt>${t('Acquisition date', 'Fecha de adquisición')}</dt><dd>${escapeHTML(original.acquiredOn)}</dd><dt>${t('Reference', 'Referencia')}</dt><dd>${escapeHTML(original.reference)}</dd><dt>${t('Reason', 'Motivo')}</dt><dd>${escapeHTML(original.reason)}</dd><dt>${t('Evidence', 'Respaldo')}</dt><dd>${evidenceStatus(original.evidenceAvailable)}</dd><dt>${t('Current sources', 'Orígenes actuales')}</dt><dd>${original.sources?.length ? original.sources.map(source => `${t('Movement', 'Movimiento')} ${source.movementId}: ${source.quantity}`).join(', ') : t('Unresolved', 'Sin resolver')}</dd></dl><h2 class="text-xl font-semibold">${t('Proposed correction', 'Corrección propuesta')}</h2>` : ''
  return page(t('Review stock cost', 'Revisar costo de existencias'), `${originalDetails}<dl>${details}</dl><h2 class="text-xl font-semibold">${t('Source allocations', 'Asignaciones de origen')}</h2><ul class="grid gap-2">${sourceDetails}</ul><p>${t('You attest that these details are accurate.', 'Declaras que estos datos son correctos.')}</p><form class="flex flex-wrap gap-3" method="post" action="${formAction}">${hidden()}<button class="${buttonClass}" name="action" value="cost-lot-confirm">${t('Confirm', 'Confirmar')}</button> <button class="${buttonClass}" name="action" value="cost-lot-edit">${t('Edit draft', 'Editar borrador')}</button></form>`)
}
