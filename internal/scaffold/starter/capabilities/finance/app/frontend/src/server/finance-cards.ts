import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { z } from 'zod'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { csrfCookieName, fetchAuthed, loadAuthedGet, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'

export type FinanceCard = { id: string; name: string; currency: string; openingOn: string; openingAmount: string; currentLiability: string; liabilityAsOf: string; openingReference: string; openingReason: string; createdAt: string; revision: number; evidenceFileId?: string; evidenceAvailable?: boolean }
type CardList = { cards: FinanceCard[]; canCreate: boolean; locale: string }
type CardDetail = { card: FinanceCard; corrections: { id: string; amount: string; effectiveOn: string; reason: string; createdAt: string }[]; cardPurchases?: { id: string; payableId: string; reference: string; amount: string; amountMinor: string; creditableMinor: string; creditable: string; currency: string; effectiveOn: string; corrected: boolean; hasCredits: boolean; correctionOn?: string; correctionReason?: string }[]; cardCredits?: { id: string; cardId: string; purchaseId: string; payableId: string; supplierId: string; amount: string; amountMinor: string; currency: string; effectiveOn: string; reference: string; reason: string; status: string; createdAt: string }[]; payments?: { id: string; accountId: string; movementId?: string; amount: string; currency: string; effectiveOn: string; reference: string; reason: string; createdAt: string }[]; statements?: { id: string; statementOn: string; calculatedBalance: string; issuerBalance: string; difference: string; availableCredit: string; annualRate: string; minimumPayment: string | null; dueOn: string; reference: string; adjustmentType: string; categoryId: string; classification: string; reason: string; createdAt: string }[]; canCorrect: boolean; canPay: boolean; canConfirmStatement: boolean; locale: string }
const base = (workspace: number) => `/_internal/ui/v1/workspaces/${workspace}/finance/cards`

export const loadCardList = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }) => {
    const result = await loadAuthedGet<CardList>(context, { path: base(data.workspaceId), deniedStatuses: [403, 404], errorMessage: 'Unable to load cards' }, { onUnauthorized: () => clearSessionCookies() })
    return result.status === 'ok' ? { status: 'ok' as const, data: result.data, csrf: context.csrfCookie, operationKey: crypto.randomUUID() } : result
  })

export const loadCardDetail = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; cardId: string }) => input)
  .handler(async ({ data, context }) => {
    const result = await loadAuthedGet<CardDetail>(context, { path: `${base(data.workspaceId)}/${encodeURIComponent(data.cardId)}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load card' }, { onUnauthorized: () => clearSessionCookies() })
    if (result.status !== 'ok') return result
    let categories: { id: string; name: string; archived: boolean }[] | null = null
    if (result.data.canConfirmStatement || result.data.statements?.some(statement => statement.categoryId)) {
      try {
        const response = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/transactions/categories`, method: 'GET' })
        if (response.status === 401) {
          clearSessionCookies()
          return { status: 'signed-out' as const }
        }
        if (response.ok) {
          const parsed = z.object({ categories: z.array(z.object({ id: z.string(), name: z.string(), archived: z.boolean() })) }).safeParse(await response.json())
          if (parsed.success) categories = parsed.data.categories
        }
      } catch { /* The card remains available without category names. */ }
    }
    return { status: 'ok' as const, data: result.data, categories, csrf: context.csrfCookie, operationKey: crypto.randomUUID(), paymentKey: crypto.randomUUID(), statementKey: crypto.randomUUID() }
  })

export const handleCardForm = createServerOnlyFn(async (request: Request, workspace: string, cardId?: string): Promise<Response> => {
  const workspaceId = parseWorkspaceParam(workspace, { safe: true })
  const listPath = `/workspaces/${encodeURIComponent(workspace)}/finance/cards`
  const requestQuery = new URL(request.url).searchParams
  const positionAsOf = requestQuery.get('positionAsOf')
  const obligationsCutoff = requestQuery.get('obligationsCutoff')
  const contextQuery = new URLSearchParams()
  if (positionAsOf) contextQuery.set('positionAsOf', positionAsOf)
  if (obligationsCutoff) contextQuery.set('obligationsCutoff', obligationsCutoff)
  const context = contextQuery.toString()
  const detailPath = cardId ? `${listPath}/${encodeURIComponent(cardId)}` : `${listPath}/new`
  const returnPath = context ? `${detailPath}?${context}` : detailPath
  const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  const signedOut = requireSessionRedirect({ session, returnTo: returnPath, headers })
  if (signedOut) return signedOut
  if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid request.', { status: 400, headers }) }
  const value = (name: string) => { const entry = form.get(name); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Request denied.', { status: 403, headers })
  const es = value('locale') === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const action = value('cardAction')
  const keys = cardId ? ['amount', 'effectiveOn', 'reason', 'operationKey', 'revision', 'locale'] : ['name', 'currency', 'amount', 'openingOn', 'reference', 'reason', 'attested', 'evidenceFileId', 'operationKey', 'locale']
  const hidden = () => hiddenField('csrf', csrf) + keys.map(key => hiddenField(key, value(key))).join('')
  const page = (title: string, content: string, status = 200) => retryPage({ lang: es ? 'es' : 'en', title, content, backLink: { href: escapeHTML(cardId ? returnPath : listPath), label: t('Cancel and return to cards', 'Cancelar y volver a tarjetas') }, status, headers, focusTitle: true })
  const input = (key: string, label: string, type = 'text', required = true) => `<p><label>${label} <input name="${key}" type="${type}" value="${escapeHTML(value(key))}"${required ? ' required' : ''}></label></p>`
  const edit = (message = '', status = 200) => page(cardId ? t('Correct opening liability', 'Corregir deuda inicial') : t('Create card', 'Crear tarjeta'), `${message ? `<p role="alert">${escapeHTML(message)}</p>` : ''}<form method="post" action="${escapeHTML(returnPath)}">${hiddenField('csrf', csrf)}${hiddenField('operationKey', value('operationKey'))}${hiddenField('revision', value('revision'))}${hiddenField('locale', value('locale'))}${cardId ? '' : input('name', t('Name', 'Nombre')) + input('currency', t('Currency code', 'Código de moneda'))}${input('amount', cardId ? t('Corrected opening liability', 'Deuda inicial corregida') : t('Opening liability', 'Deuda inicial'))}${input(cardId ? 'effectiveOn' : 'openingOn', t('Effective date', 'Fecha efectiva'), 'date')}${cardId ? '' : input('reference', t('Support reference', 'Referencia de respaldo'))}${input('reason', t('Reason', 'Motivo'))}${cardId ? '' : input('evidenceFileId', t('Evidence file ID (optional)', 'ID del archivo de evidencia (opcional)'), 'text', false) + `<p><label><input type="checkbox" name="attested" value="1"${value('attested') === '1' ? ' checked' : ''} required> ${t('I attest that the opening liability is supported.', 'Declaro que la deuda inicial tiene respaldo.')}</label></p>`}<button name="cardAction" value="review">${t('Review', 'Revisar')}</button></form>`, status)
  const auth = { session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
  const api = `${base(workspaceId)}${cardId ? `/${encodeURIComponent(cardId)}` : ''}`
  if (action === 'confirm') {
    const evidenceFileId = value('evidenceFileId').trim()
    const body = cardId ? { amount: value('amount'), locale: value('locale'), effectiveOn: value('effectiveOn'), reason: value('reason'), operationKey: value('operationKey'), revision: Number(value('revision')) } : { name: value('name'), currency: value('currency'), amount: value('amount'), locale: value('locale'), openingOn: value('openingOn'), reference: value('reference'), reason: value('reason'), attested: value('attested') === '1', ...(evidenceFileId ? { evidenceFileId } : {}), operationKey: value('operationKey') }
    try {
      const response = await fetchAuthed(auth, { path: cardId ? `${api}/corrections` : api, method: 'POST', csrf, body: JSON.stringify(body) })
      if (response.ok) {
        const result: { id?: string } = await response.json()
        const destination = cardId || result.id
        const destinationQuery = new URLSearchParams(contextQuery)
        destinationQuery.set('saved', '1')
        if (destination) return new Response(null, { status: 303, headers: { ...headers, Location: `${listPath}/${encodeURIComponent(destination)}?${destinationQuery}` } })
      }
      if (response.status >= 500 || response.ok) return page(t('Result unknown', 'Resultado desconocido'), `<p role="alert">${t('The result is unknown. Retry the same request to avoid a duplicate.', 'El resultado es desconocido. Reintenta la misma solicitud para evitar duplicados.')}</p><form method="post" action="${escapeHTML(returnPath)}">${hidden()}<button name="cardAction" value="confirm">${t('Retry same request', 'Reintentar la misma solicitud')}</button></form>`, 502)
      return edit(response.status === 409 ? t('The card changed or this request conflicts. Keep your draft and review the current card before retrying.', 'La tarjeta cambió o la solicitud entra en conflicto. Conserva el borrador y revisa la tarjeta actual antes de reintentar.') : response.status === 403 ? t('You do not have permission to save this card. Your draft is retained.', 'No tienes permiso para guardar esta tarjeta. Se conserva el borrador.') : response.status === 401 ? t('Your session ended. Keep your draft and sign in again before retrying.', 'Tu sesión terminó. Conserva el borrador e inicia sesión antes de reintentar.') : t('Check the amount, date and required details. Your draft is retained.', 'Revisa el importe, la fecha y los datos requeridos. Se conserva el borrador.'), response.status)
    } catch { return page(t('Result unknown', 'Resultado desconocido'), `<p role="alert">${t('The result is unknown. Retry the same request to avoid a duplicate.', 'El resultado es desconocido. Reintenta la misma solicitud para evitar duplicados.')}</p><form method="post" action="${escapeHTML(returnPath)}">${hidden()}<button name="cardAction" value="confirm">${t('Retry same request', 'Reintentar la misma solicitud')}</button></form>`, 502) }
  }
  if (action === 'edit') return edit()
  if (action !== 'review') return edit(t('Review your draft before confirming.', 'Revisa el borrador antes de confirmar.'), 400)
  if (!value('amount').trim() || !value(cardId ? 'effectiveOn' : 'openingOn') || !value('reason').trim() || (!cardId && (!value('name').trim() || !value('currency').trim() || !value('reference').trim() || value('attested') !== '1'))) return edit(t('Complete the required fields and attestation.', 'Completa los campos obligatorios y la declaración.'), 422)
  let current = ''
  try {
    const response = await fetchAuthed(auth, { path: api, method: 'GET' })
    if (!response.ok) return edit(t('Card details are unavailable. Your draft is retained.', 'Los datos de la tarjeta no están disponibles. Se conserva el borrador.'), response.status)
    const data: CardList | CardDetail = await response.json()
    if (cardId ? !('canCorrect' in data && data.canCorrect) : !('canCreate' in data && data.canCreate)) return edit(t('You do not have permission to save this card. Your draft is retained.', 'No tienes permiso para guardar esta tarjeta. Se conserva el borrador.'), 403)
    if ('card' in data) {
      form.set('revision', String(data.card.revision))
      const previewResponse = await fetchAuthed(auth, { path: `${api}/corrections/preview`, method: 'POST', csrf, body: JSON.stringify({ amount: value('amount'), locale: value('locale'), effectiveOn: value('effectiveOn'), reason: value('reason'), operationKey: value('operationKey'), revision: data.card.revision }) })
      if (!previewResponse.ok) return edit(previewResponse.status === 409 ? t('The card changed or a later-dated correction exists. Review the card and choose a date on or after its latest correction before retrying.', 'La tarjeta cambió o existe una corrección posterior. Revisa la tarjeta y elige una fecha igual o posterior a su última corrección antes de reintentar.') : previewResponse.status === 422 ? t('Check the amount, date and required details. Your draft is retained.', 'Revisa el importe, la fecha y los datos requeridos. Se conserva el borrador.') : t('The correction preview is unavailable. Your draft is retained.', 'La vista previa de la corrección no está disponible. Se conserva el borrador.'), previewResponse.status)
      const parsed = z.object({ revision: z.number().int(), original: z.string().min(1), currentRecorded: z.string().min(1), proposedRecorded: z.string().min(1), delta: z.string().min(1), beforeEffective: z.string().min(1), afterEffective: z.string().min(1), currency: z.string().min(1), effectiveOn: z.string().min(1) }).safeParse(await previewResponse.json())
      if (!parsed.success || parsed.data.revision !== data.card.revision || parsed.data.effectiveOn !== value('effectiveOn') || parsed.data.currency !== data.card.currency) return edit(t('The correction preview is unavailable. Your draft is retained.', 'La vista previa de la corrección no está disponible. Se conserva el borrador.'), 502)
      const preview = parsed.data
      const previewRows = [
        [t('Original opening liability', 'Deuda inicial original'), preview.original],
        [t('Recorded opening component before correction (all recorded adjustments)', 'Componente inicial registrado antes de la corrección (todos los ajustes registrados)'), preview.currentRecorded],
        [t('Recorded opening component after correction (all recorded adjustments)', 'Componente inicial registrado después de la corrección (todos los ajustes registrados)'), preview.proposedRecorded],
        [t('Compensating adjustment', 'Ajuste compensatorio'), preview.delta],
        [t('Opening component before correction on the effective date', 'Componente inicial antes de la corrección en la fecha efectiva'), preview.beforeEffective],
        [t('Opening component after correction on the effective date', 'Componente inicial después de la corrección en la fecha efectiva'), preview.afterEffective],
      ].map(([label, amount]) => `<dt>${escapeHTML(label)}</dt><dd>${escapeHTML(amount)}</dd>`).join('')
      current = `<p>${t('Card', 'Tarjeta')}: ${escapeHTML(data.card.name)}</p><p>${t('Recorded totals include every recorded adjustment, including future-dated adjustments; they are not the balance as of today.', 'Los totales registrados incluyen todos los ajustes registrados, incluso los de fecha futura; no son el saldo a la fecha de hoy.')}</p><dl>${previewRows}</dl><p>${t('Previous adjustments', 'Ajustes anteriores')}: ${data.corrections.length ? data.corrections.map(item => `${escapeHTML(item.effectiveOn)}: ${escapeHTML(item.amount)}`).join('; ') : t('None', 'Ninguno')}.</p>`
    }
  } catch { return edit(t('Card details are unavailable. Your draft is retained.', 'Los datos de la tarjeta no están disponibles. Se conserva el borrador.'), 502) }
  const rows = (cardId ? [['amount', t('Corrected opening liability', 'Deuda inicial corregida')], ['effectiveOn', t('Effective date', 'Fecha efectiva')], ['reason', t('Reason', 'Motivo')]] : [['name', t('Name', 'Nombre')], ['currency', t('Currency', 'Moneda')], ['amount', t('Opening liability', 'Deuda inicial')], ['openingOn', t('Effective date', 'Fecha efectiva')], ['reference', t('Support reference', 'Referencia de respaldo')], ['reason', t('Reason', 'Motivo')], ['evidenceFileId', t('Evidence file ID', 'ID del archivo de evidencia')]]).map(([key, label]) => `<dt>${label}</dt><dd>${escapeHTML(value(key) || t('None', 'Ninguno'))}</dd>`).join('')
  return page(cardId ? t('Review correction', 'Revisar corrección') : t('Review card', 'Revisar tarjeta'), `${current}<dl>${rows}</dl>${cardId ? `<p>${t('This records an adjustment effective on the selected date; the original opening liability remains unchanged.', 'Esto registra un ajuste con la fecha efectiva seleccionada; la deuda inicial original permanece sin cambios.')}</p>` : `<p>${t('You attested that the opening liability is supported. A text reference does not verify the original document.', 'Declaraste que la deuda inicial tiene respaldo. Una referencia de texto no verifica el documento original.')}</p>`}<form method="post" action="${escapeHTML(returnPath)}">${hidden()}<button name="cardAction" value="confirm">${cardId ? t('Confirm correction', 'Confirmar corrección') : t('Create card', 'Crear tarjeta')}</button> <button name="cardAction" value="edit">${t('Edit draft', 'Editar borrador')}</button></form>`)
})
