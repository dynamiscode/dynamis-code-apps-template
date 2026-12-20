import { getCookies } from '@tanstack/react-start/server'
import { csrfCookieName, fetchAuthed, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, localeFromForm, parseWorkspaceParam, requireSessionRedirect, getShellOrNull } from './native-form'
import type { StockView } from './stock'
import type { CurrencySettingsContext, ExpenseCategoriesContext } from './private-ui-types'

type Consumption = { id: number; quantity: number; effectiveOn: string; reason: string; categoryId: string; classification: string; amounts: { currency: string; amountMinor: string }[]; correctionOf?: number }

export async function handleConsumptionMutation(request: Request, rawWorkspaceId: string, form: FormData): Promise<Response> {
  const headers = { ...SECURITY_HEADERS, 'Content-Type': 'text/html; charset=utf-8', 'Content-Security-Policy': "default-src 'none'; style-src 'self'; font-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'" }
  const workspaceId = parseWorkspaceParam(rawWorkspaceId, { safe: true })
  if (workspaceId === null) return new Response('Invalid workspace', { status: 400, headers })
  const value = (name: string) => { const item = form.get(name); return typeof item === 'string' ? item : '' }
  const entry = value('entry')
  const action = value('action')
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
  if (!entry || !['consumption-start', 'consumption-edit', 'consumption-review', 'consumption-confirm'].includes(action)) return new Response('Invalid form', { status: 400, headers })
  const es = localeFromForm(form) === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const context = { session: cookies[sessionCookieName], origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
  const api = `/_internal/ui/v1/workspaces/${workspaceId}`
  const path = `${api}/catalog/${encodeURIComponent(entry)}/stock/consumptions`
  const operationKey = value('operationKey') || crypto.randomUUID()
  const fields = ['consumptionId', 'quantity', 'effectiveOn', 'reason', 'categoryId', 'classification', 'expectedRevision']
  const common = hiddenField('csrf', value('csrf')) + hiddenField('locale', es ? 'es' : 'en') + hiddenField('entry', entry) + hiddenField('operationKey', operationKey)
  const hidden = () => common + fields.map(name => hiddenField(name, value(name))).join('')
  const fieldClass = 'min-h-11 w-full min-w-0 max-w-full rounded-md border border-border-strong bg-surface px-3 py-2 text-base focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2'
  const buttonClass = 'min-h-11 w-fit max-w-full rounded-md bg-primary px-4 py-2 font-medium text-primary-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2'
  const page = async (title: string, content: string, status = 200) => {
    const shell = await getShellOrNull(context, workspaceId)
    const theme = shell?.user?.theme === 'light' ? 'brand-light' : shell?.user?.theme === 'dark' ? 'brand-dark' : 'brand'
    return new Response(`<!doctype html><html lang="${es ? 'es' : 'en'}" data-theme="${theme}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escapeHTML(title)}</title><link rel="stylesheet" href="/workspaces/${workspaceId}/engagements/actions/recovery-style"></head><body class="min-h-screen bg-background text-foreground"><main class="mx-auto flex w-full max-w-2xl flex-col gap-6 break-words p-4"><h1 class="text-2xl font-semibold" tabindex="-1" autofocus>${escapeHTML(title)}</h1>${content}<p><a class="text-primary underline underline-offset-4" href="${escapeHTML(itemURL)}">${t('Back to item', 'Volver al elemento')}</a></p></main></body></html>`, { status, headers })
  }
  const unknown = () => page(t('Result unknown', 'Resultado desconocido'), `<p role="alert">${t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.')}</p><form method="post" action="${escapeHTML(actionURL)}">${hidden()}<button class="${buttonClass}" name="action" value="consumption-confirm">${t('Retry same request', 'Reintentar la misma solicitud')}</button></form>`, 503)
  let error = ''
  let errorStatus = 200
  if (action === 'consumption-confirm') {
    const correction = value('consumptionId')
    const body = correction
      ? { effectiveOn: value('effectiveOn'), reason: value('reason'), expectedRevision: Number(value('expectedRevision')), operationKey }
      : { quantity: Number(value('quantity')), effectiveOn: value('effectiveOn'), reason: value('reason'), categoryId: value('categoryId'), classification: value('classification'), expectedRevision: Number(value('expectedRevision')), operationKey }
    let response: Response
    try { response = await fetchAuthed(context, { path: correction ? `${path}/${encodeURIComponent(correction)}/corrections` : path, method: 'POST', csrf: value('csrf'), body: JSON.stringify(body) }) } catch { return unknown() }
    if (response.ok) return page(t('Stock consumption recorded', 'Consumo de existencias registrado'), `<p role="status">${correction ? t('The consumption was corrected.', 'Se corrigió el consumo.') : t('The consumption and classified expense were recorded.', 'Se registraron el consumo y el gasto clasificado.')}</p>`)
    if (response.status >= 500) return unknown()
    errorStatus = response.status
    error = response.status === 409
      ? t('Stock or FIFO history changed, the units are uncosted, or a later allocation prevents this backdated change. Review current stock and costs; choose a later date or reconcile inventory history, then review again.', 'Las existencias o el historial FIFO cambiaron, las unidades no tienen costo o una asignación posterior impide este cambio con fecha anterior. Revisa las existencias y los costos actuales; elige una fecha posterior o concilia el historial de inventario y vuelve a revisar.')
      : response.status === 403 ? t('You do not have permission to record this consumption.', 'No tienes permiso para registrar este consumo.') : t('The consumption could not be recorded. Review the details and try again.', 'No se pudo registrar el consumo. Revisa los datos e inténtalo de nuevo.')
  }
  let readDenied = false
  const read = async <T,>(url: string): Promise<T | null> => {
    try {
      const response = await fetchAuthed(context, { path: url, method: 'GET' })
      if (response.status === 401 || response.status === 403) readDenied = true
      return response.ok ? await response.json() as T : null
    } catch { return null }
  }
  const [stock, categories, history, currencies] = await Promise.all([
    read<StockView>(`${api}/catalog/${encodeURIComponent(entry)}/stock`),
    read<ExpenseCategoriesContext>(`${api}/settings/transactions/categories`),
    read<{ consumptions: Consumption[] }>(path),
    read<CurrencySettingsContext>(`${api}/settings/currencies`),
  ])
  if (!stock?.stock || stock.canConsume !== true || !categories?.canRead || !history || !currencies?.canRead) {
    const draft = fields.map(name => `<dt>${escapeHTML(name)}</dt><dd>${escapeHTML(value(name))}</dd>`).join('')
    const denied = readDenied || (stock?.stock && stock.canConsume !== true) || categories?.canRead === false || currencies?.canRead === false
    const status = denied ? 403 : errorStatus !== 200 ? errorStatus : 503
    return page(t('Consumption unavailable', 'Consumo no disponible'), `<p role="alert">${t('Required details or permissions are unavailable. Your draft is preserved below.', 'Los datos o permisos necesarios no están disponibles. Tu borrador se conserva a continuación.')}</p><dl class="grid gap-3">${draft}</dl><form method="post" action="${escapeHTML(actionURL)}">${hidden()}<button class="${buttonClass}" name="action" value="consumption-edit">${t('Retry with draft', 'Reintentar con borrador')}</button></form>`, status)
  }
  const categoryOptions = categories.categories.filter(item => !item.archived)
  const originals = history.consumptions.filter(item => !item.correctionOf && !history.consumptions.some(correction => correction.correctionOf === item.id))
  const selected = originals.find(item => String(item.id) === value('consumptionId'))
  const input = (name: string, label: string, type: string, extra = '') => `<label class="grid gap-1 font-medium">${escapeHTML(label)} <input class="${fieldClass}" id="${name}" name="${name}" type="${type}" value="${escapeHTML(value(name))}" ${extra}></label>`
  const edit = (message = '', status = 200) => page(t('Record or correct consumption', 'Registrar o corregir consumo'), `${message ? `<p role="alert" class="rounded-md border border-destructive bg-destructive/10 p-4">${escapeHTML(message)}</p>` : ''}<p>${t('Available stock', 'Existencias disponibles')}: ${stock.stock!.quantity} ${escapeHTML(stock.stock!.unit)}</p><form class="grid gap-4" method="post" action="${escapeHTML(actionURL)}">${common}<label class="grid gap-1 font-medium">${t('Action', 'Acción')} <select class="${fieldClass}" name="consumptionId"><option value="">${t('Record consumption', 'Registrar consumo')}</option>${value('consumptionId') && !selected ? `<option value="${escapeHTML(value('consumptionId'))}" selected>${t('Unavailable consumption', 'Consumo no disponible')}</option>` : ''}${originals.map(item => `<option value="${item.id}"${String(item.id) === value('consumptionId') ? ' selected' : ''}>${escapeHTML(item.effectiveOn)} — ${item.quantity} ${escapeHTML(stock.stock!.unit)} — ${escapeHTML(item.reason)}</option>`).join('')}</select></label><p>${t('To correct a consumption, select it above. Corrections reverse the original consumption and its expense.', 'Para corregir un consumo, selecciónalo arriba. Las correcciones revierten el consumo original y su gasto.')}</p>${input('quantity', t('Whole units (new consumption only)', 'Unidades enteras (solo para consumo nuevo)'), 'number', 'min="1" step="1"')}${input('effectiveOn', t('Effective date', 'Fecha efectiva'), 'date', 'required')}${input('reason', t('Reason', 'Motivo'), 'text', 'required maxlength="1000"')}<label class="grid gap-1 font-medium">${t('Expense category (new consumption only)', 'Categoría de gasto (solo para consumo nuevo)')} <select class="${fieldClass}" id="categoryId" name="categoryId"><option value="">${t('Select', 'Seleccionar')}</option>${value('categoryId') && !categoryOptions.some(item => item.id === value('categoryId')) ? `<option value="${escapeHTML(value('categoryId'))}" selected>${t('Unavailable category', 'Categoría no disponible')}</option>` : ''}${categoryOptions.map(item => `<option value="${escapeHTML(item.id)}"${item.id === value('categoryId') ? ' selected' : ''}>${escapeHTML(item.name)}</option>`).join('')}</select></label><label class="grid gap-1 font-medium">${t('Expense classification (new consumption only)', 'Clasificación del gasto (solo para consumo nuevo)')} <select class="${fieldClass}" name="classification"><option value="">${t('Select', 'Seleccionar')}</option><option value="fixed"${value('classification') === 'fixed' ? ' selected' : ''}>${t('Fixed', 'Fijo')}</option><option value="variable"${value('classification') === 'variable' ? ' selected' : ''}>${t('Variable', 'Variable')}</option></select></label><button class="${buttonClass}" name="action" value="consumption-review">${t('Review', 'Revisar')}</button></form>`, status)
  if (action !== 'consumption-review') return edit(error, errorStatus)
  const quantity = Number(value('quantity'))
  const date = value('effectiveOn')
  const validDate = /^\d{4}-\d{2}-\d{2}$/.test(date) && !Number.isNaN(Date.parse(`${date}T00:00:00Z`)) && new Date(`${date}T00:00:00Z`).toISOString().slice(0, 10) === date
  if (!validDate || !value('reason').trim() || (value('consumptionId') && !selected) || (!value('consumptionId') && (!Number.isSafeInteger(quantity) || quantity < 1 || !categoryOptions.some(item => item.id === value('categoryId')) || !['fixed', 'variable'].includes(value('classification'))))) return edit(t('Enter a valid date and reason. For a new consumption, enter positive whole units and select an active category and classification.', 'Introduce una fecha válida y un motivo. Para un consumo nuevo, introduce unidades enteras positivas y selecciona una categoría activa y clasificación.'), 422)
  form.set('expectedRevision', String(stock.stock.revision))
  let amounts = selected?.amounts
  let resultingStock = selected ? stock.stock.quantity + selected.quantity : undefined
  if (!selected) {
    let preview: Response
    try {
      preview = await fetchAuthed(context, { path: `${path}/preview`, method: 'POST', csrf: value('csrf'), body: JSON.stringify({ quantity, effectiveOn: date, reason: value('reason'), categoryId: value('categoryId'), classification: value('classification'), expectedRevision: stock.stock.revision }) })
    } catch {
      return edit(t('Unable to preview FIFO costs. Your draft is preserved; try again.', 'No se pudieron previsualizar los costos FIFO. Tu borrador se conserva; inténtalo de nuevo.'), 503)
    }
    if (!preview.ok) return edit(preview.status === 409 ? t('Stock or FIFO history changed, units are uncosted, or a later allocation prevents this date. Review stock costs, choose a later date, or reconcile inventory history.', 'Las existencias o el historial FIFO cambiaron, hay unidades sin costo o una asignación posterior impide esta fecha. Revisa los costos, elige una fecha posterior o concilia el historial de inventario.') : t('Unable to preview FIFO costs. Review your details and try again.', 'No se pudieron previsualizar los costos FIFO. Revisa los datos e inténtalo de nuevo.'), preview.status)
    const result: { amounts: Consumption['amounts']; stock?: StockView['stock'] } = await preview.json().catch(() => ({ amounts: [] }))
    if (!result.stock || result.stock.unit !== stock.stock.unit) return edit(t('Stock details are unavailable. Your draft is preserved; review again.', 'Los datos de existencias no están disponibles. Tu borrador se conserva; vuelve a revisar.'), 409)
    resultingStock = result.stock.quantity
    amounts = result.amounts
  }
  if (!Array.isArray(amounts) || !amounts.length || amounts.some(amount => !/^\d+$/.test(amount.amountMinor) || !currencies.currencies.some(currency => currency.code === amount.currency && Number.isSafeInteger(currency.decimals) && currency.decimals >= 0))) return edit(t('Currency precision or FIFO cost is unavailable. Your draft is preserved.', 'La precisión de moneda o el costo FIFO no están disponibles. Tu borrador se conserva.'), 503)
  const totals = amounts.map(amount => {
    const precision = currencies.currencies.find(currency => currency.code === amount.currency)!.decimals
    const digits = amount.amountMinor.padStart(precision + 1, '0')
    const formatted = precision ? `${digits.slice(0, -precision)}${es ? ',' : '.'}${digits.slice(-precision)}` : digits
    return `<li>${escapeHTML(formatted)} ${escapeHTML(amount.currency)}</li>`
  }).join('')
  if (resultingStock === undefined || !Number.isSafeInteger(resultingStock) || resultingStock < 0) return edit(t('The resulting stock cannot be represented safely. Review current stock and your draft.', 'Las existencias resultantes no se pueden representar de forma segura. Revisa las existencias actuales y tu borrador.'), 409)
  const category = categoryOptions.find(item => item.id === (selected?.categoryId ?? value('categoryId')))
  const details = [[t('Action', 'Acción'), selected ? t('Correct consumption', 'Corregir consumo') : t('Record consumption', 'Registrar consumo')], [t('Quantity', 'Cantidad'), String(selected?.quantity ?? quantity)], [t('Current stock', 'Existencias actuales'), `${stock.stock.quantity} ${stock.stock.unit}`], [t('Resulting stock', 'Existencias resultantes'), `${resultingStock} ${stock.stock.unit}`], [t('Stock revision', 'Revisión de existencias'), String(stock.stock.revision)], [t('Effective date', 'Fecha efectiva'), date], [t('Reason', 'Motivo'), value('reason')], [t('Expense category', 'Categoría de gasto'), category?.name ?? selected?.categoryId ?? ''], [t('Classification', 'Clasificación'), selected?.classification ?? value('classification')]].map(([label, text]) => `<dt>${escapeHTML(label)}</dt><dd>${escapeHTML(text)}</dd>`).join('')
  const originalDetails = selected ? `<h2 class="text-xl font-semibold">${t('Original consumption', 'Consumo original')}</h2><dl><dt>${t('Date', 'Fecha')}</dt><dd>${escapeHTML(selected.effectiveOn)}</dd><dt>${t('Reason', 'Motivo')}</dt><dd>${escapeHTML(selected.reason)}</dd></dl>` : ''
  return page(t('Review consumption', 'Revisar consumo'), `${originalDetails}<dl class="grid gap-3">${details}</dl><h2 class="text-xl font-semibold">${selected ? t('Original expense to reverse', 'Gasto original a revertir') : t('FIFO expense', 'Gasto FIFO')}</h2><ul>${totals}</ul><p>${selected ? t('This reverses the original consumption and its classified expense.', 'Esto revierte el consumo original y su gasto clasificado.') : t('The expense uses dated FIFO stock costs. Confirmation checks the stock revision again.', 'El gasto usa costos FIFO fechados. La confirmación comprueba de nuevo la revisión de existencias.')}</p><form class="grid gap-4" method="post" action="${escapeHTML(actionURL)}">${hidden()}<button class="${buttonClass}" name="action" value="consumption-confirm">${t('Confirm', 'Confirmar')}</button><button class="${buttonClass}" name="action" value="consumption-edit">${t('Edit draft', 'Editar borrador')}</button></form>`)
}
