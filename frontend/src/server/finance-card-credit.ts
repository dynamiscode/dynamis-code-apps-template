import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { csrfCookieName, fetchAuthed, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'
import { amountMinor, formatMinor } from './finance-card-payable'
import type { CardPurchase, CardPurchaseCredit, PayableDetail } from './finance-payables'
import type { FinanceCard } from './finance-cards'

type CardDetailResponse = { card: FinanceCard; canPay?: boolean }

type CreditPreviewResponse = {
  amountMinor: string
  currency: string
  status: string
  creditableBeforeMinor: string
  creditableAfterMinor: string
  cardBeforeMinor: string
  cardAfterMinor: string
  expenseReductionMinor: string
}

export const handleCardPurchaseCreditForm = createServerOnlyFn(async (request: Request, workspace: string, payableId: string): Promise<Response> => {
  const workspaceId = parseWorkspaceParam(workspace, { safe: true })
  const detailPath = `/workspaces/${encodeURIComponent(workspace)}/finance/payables/${encodeURIComponent(payableId)}`
  const positionAsOf = new URL(request.url).searchParams.get('positionAsOf')
  const path = positionAsOf ? `${detailPath}?positionAsOf=${encodeURIComponent(positionAsOf)}` : detailPath
  const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  const signedOut = requireSessionRedirect({ session, returnTo: path, headers })
  if (signedOut) return signedOut
  if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid request.', { status: 400, headers }) }
  const value = (name: string) => { const entry = form.get(name); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName] || value('kind') !== 'cardPurchaseCredit') return new Response('Request denied.', { status: 403, headers })
  const es = value('locale') === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const keys = ['csrf', 'kind', 'locale', 'operationKey', 'purchaseId', 'amount', 'reference', 'effectiveOn', 'reason', 'expectedCreditableMinor', 'expectedCardRevision']
  const editable = ['amount', 'reference', 'effectiveOn', 'reason']
  const hidden = () => keys.map(key => hiddenField(key, value(key))).join('')
  const hiddenExcept = (names: string[]) => keys.filter(key => !names.includes(key)).map(key => hiddenField(key, value(key))).join('')
  const auth = { session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
  const base = `/_internal/ui/v1/workspaces/${workspaceId}/finance/payables/${encodeURIComponent(payableId)}`
  const page = (title: string, content: string, status = 200) => retryPage({ lang: es ? 'es' : 'en', title, content, backLink: { href: escapeHTML(path), label: t('Cancel and return to bill', 'Cancelar y volver a la factura') }, status, headers, focusTitle: true })
  const statusLabel = (status: string) => status === 'pending_review' ? t('Pending review', 'Pendiente de revisión') : t('Applied', 'Aplicado')
  const input = (name: string, label: string, type = 'text', required = true, extra = '') => `<p><label>${escapeHTML(label)} <input name="${name}" type="${type}" value="${escapeHTML(value(name))}"${required ? ' required' : ''}${extra}></label></p>`
  const contextHTML = (purchase: CardPurchase, card: FinanceCard, credits: CardPurchaseCredit[], remainingMinor: bigint, supplierName = '') => {
    const scale = purchase.amount.split(es ? ',' : '.')[1]?.length ?? 0
    const creditRows = credits.length === 0
      ? `<p>${t('No prior credits recorded.', 'No hay créditos previos registrados.')}</p>`
      : `<ul>${credits.map(credit => `<li>${escapeHTML(credit.reference)} · ${escapeHTML(credit.amount)} ${escapeHTML(credit.currency)} · ${escapeHTML(credit.effectiveOn)} · ${escapeHTML(statusLabel(credit.status))}</li>`).join('')}</ul>`
    return `<dl><dt>${t('Card', 'Tarjeta')}</dt><dd>${escapeHTML(card.name)} · ${escapeHTML(card.currency)}</dd>${supplierName ? `<dt>${t('Supplier', 'Proveedor')}</dt><dd>${escapeHTML(supplierName)}</dd>` : ''}<dt>${t('Original purchase', 'Compra original')}</dt><dd>${escapeHTML(purchase.reference)} · ${escapeHTML(purchase.amount)} ${escapeHTML(purchase.currency)} · ${escapeHTML(purchase.effectiveOn)}</dd><dt>${t('Prior credits', 'Créditos previos')}</dt><dd>${creditRows}</dd><dt>${t('Remaining creditable amount', 'Importe restante a acreditar')}</dt><dd>${escapeHTML(formatMinor(remainingMinor, scale, es))} ${escapeHTML(purchase.currency)}</dd></dl>`
  }
  const edit = (message: string, status = 200, context = '') => page(
    t('Record supplier credit', 'Registrar crédito del proveedor'),
    `${message ? `<p role="alert">${escapeHTML(message)}</p>` : ''}${context}<form method="post" action="${escapeHTML(path)}">${hiddenExcept(editable)}${input('amount', t('Amount', 'Importe'), 'text', true, ' inputmode="decimal" autocomplete="off"')}${input('reference', t('Credit-note reference', 'Referencia de la nota de crédito'), 'text', true, ' maxlength="200" autocomplete="off"')}${input('effectiveOn', t('Effective date', 'Fecha efectiva'), 'date')}${input('reason', t('Reason (required for dates before today)', 'Motivo (obligatorio para fechas anteriores a hoy)'), 'text', false, ' maxlength="1000"')}<button name="step" value="review">${t('Review credit', 'Revisar crédito')}</button></form>`,
    status,
  )
  const unknown = () => page(
    t('Result unknown', 'Resultado desconocido'),
    `<p role="alert">${t('The result is unknown. Retry the same request to avoid duplication.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.')}</p><form method="post" action="${escapeHTML(path)}">${hidden()}<button name="step" value="confirm">${t('Retry the same request', 'Reintentar la misma solicitud')}</button></form>`,
    502,
  )
  const step = value('step')
  if (step === 'edit') return edit('', 200)
  if (step === 'start') {
    if (!value('purchaseId')) return page(t('Card purchase unavailable', 'Compra con tarjeta no disponible'), `<p role="alert">${t('This card purchase is unavailable.', 'Esta compra con tarjeta no está disponible.')}</p>`, 404)
    form.set('operationKey', value('operationKey') || crypto.randomUUID())
    let response: Response
    try { response = await fetchAuthed(auth, { path: base, method: 'GET' }) } catch { return edit(t('Current bill is unavailable. Your draft is retained.', 'La factura actual no está disponible. Se conserva el borrador.'), 502) }
    if (!response.ok) return page(t('Card purchase unavailable', 'Compra con tarjeta no disponible'), `<p role="alert">${t('Current bill is unavailable.', 'La factura actual no está disponible.')}</p>`, response.status === 403 ? 403 : 502)
    const detail: PayableDetail = await response.json()
    if (!detail.canCredit) return page(t('Permission denied', 'Permiso denegado'), `<p role="alert">${t('You cannot record a supplier credit.', 'No puedes registrar un crédito del proveedor.')}</p>`, 403)
    const purchase = detail.cardPurchases.find(item => item.id === value('purchaseId'))
    if (!purchase) return page(t('Card purchase unavailable', 'Compra con tarjeta no disponible'), `<p role="alert">${t('This card purchase is unavailable.', 'Esta compra con tarjeta no está disponible.')}</p>`, 404)
    let cardResponse: Response
    try { cardResponse = await fetchAuthed(auth, { path: `/_internal/ui/v1/workspaces/${workspaceId}/finance/cards/${encodeURIComponent(purchase.cardId)}`, method: 'GET' }) } catch { return edit(t('Card details are unavailable. Your draft is retained.', 'Los datos de la tarjeta no están disponibles. Se conserva el borrador.'), 502) }
    if (!cardResponse.ok) return page(t('Permission denied', 'Permiso denegado'), `<p role="alert">${t('You cannot record a credit for this card.', 'No puedes registrar un crédito para esta tarjeta.')}</p>`, 403)
    const cardData: CardDetailResponse = await cardResponse.json()
    if (!cardData.canPay) return page(t('Permission denied', 'Permiso denegado'), `<p role="alert">${t('You cannot record a credit for this card.', 'No puedes registrar un crédito para esta tarjeta.')}</p>`, 403)
    const credits = (detail.cardCredits ?? []).filter(item => item.purchaseId === purchase.id)
    const remaining = BigInt(purchase.creditableMinor)
    const context = contextHTML(purchase, cardData.card, credits, remaining)
    if (purchase.corrected) return page(t('Card purchase unavailable', 'Compra con tarjeta no disponible'), `${context}<p role="alert">${t('A corrected purchase cannot receive a credit.', 'Una compra corregida no puede recibir un crédito.')}</p>`, 409)
    if (remaining <= 0n) return page(t('Fully credited', 'Totalmente acreditada'), `${context}<p role="status">${t('This purchase is fully credited. No further supplier credit can be recorded.', 'Esta compra está totalmente acreditada. No se puede registrar otro crédito del proveedor.')}</p>`, 409)
    return page(t('Record supplier credit', 'Registrar crédito del proveedor'), `${context}<form method="post" action="${escapeHTML(path)}">${hiddenExcept(editable)}${input('amount', t('Amount', 'Importe'), 'text', true, ' inputmode="decimal" autocomplete="off"')}${input('reference', t('Credit-note reference', 'Referencia de la nota de crédito'), 'text', true, ' maxlength="200" autocomplete="off"')}${input('effectiveOn', t('Effective date', 'Fecha efectiva'), 'date')}${input('reason', t('Reason (required for dates before today)', 'Motivo (obligatorio para fechas anteriores a hoy)'), 'text', false, ' maxlength="1000"')}<button name="step" value="review">${t('Review credit', 'Revisar crédito')}</button></form>`, 200)
  }
  if (step !== 'review' && step !== 'confirm') return edit(t('Review the draft before confirming.', 'Revisa el borrador antes de confirmar.'), 400)
  if (!value('amount').trim() || !value('reference').trim() || !value('effectiveOn')) return edit(t('Complete the required fields.', 'Completa los campos obligatorios.'), 422)
  if (step === 'confirm') {
    if (!value('operationKey') || !value('expectedCreditableMinor') || !value('expectedCardRevision')) return edit(t('Review the credit before confirming.', 'Revisa el crédito antes de confirmar.'), 400)
    const body = { amount: value('amount'), effectiveOn: value('effectiveOn'), reference: value('reference'), reason: value('reason'), operationKey: value('operationKey'), expectedCreditableMinor: value('expectedCreditableMinor'), expectedCardRevision: Number(value('expectedCardRevision')) }
    try {
      const response = await fetchAuthed(auth, { path: `${base}/card-purchases/${encodeURIComponent(value('purchaseId'))}/credits`, method: 'POST', csrf, body: JSON.stringify(body) })
      if (response.status >= 500) return unknown()
      if (!response.ok) return edit(response.status === 409 ? t('The purchase, card, or prior credits changed, or this reference cannot be used. Review current values and your draft.', 'La compra, la tarjeta o los créditos previos cambiaron, o esta referencia no se puede usar. Revisa los valores actuales y el borrador.') : response.status === 403 ? t('You do not have permission for this action.', 'No tienes permiso para esta acción.') : t('Check the details and try again.', 'Revisa los datos e inténtalo de nuevo.'), response.status)
      const result: { id?: string } = await response.json()
      if (!result.id) return unknown()
      return new Response(null, { status: 303, headers: { ...headers, Location: `${path}${positionAsOf ? '&' : '?'}saved=credit` } })
    } catch { return unknown() }
  }
  let detailResponse: Response
  try { detailResponse = await fetchAuthed(auth, { path: base, method: 'GET' }) } catch { return edit(t('Current bill is unavailable. Your draft is retained.', 'La factura actual no está disponible. Se conserva el borrador.'), 502) }
  if (!detailResponse.ok) return edit(t('Current bill is unavailable. Your draft is retained.', 'La factura actual no está disponible. Se conserva el borrador.'), detailResponse.status === 403 ? 403 : 502)
  const detail: PayableDetail = await detailResponse.json()
  if (!detail.canCredit) return edit(t('You cannot perform this action.', 'No puedes realizar esta acción.'), 403)
  const purchase = detail.cardPurchases.find(item => item.id === value('purchaseId'))
  if (!purchase) return edit(t('This card purchase is unavailable.', 'Esta compra con tarjeta no está disponible.'), 404)
  if (purchase.corrected) return edit(t('A corrected purchase cannot receive a credit.', 'Una compra corregida no puede recibir un crédito.'), 409)
  let cardResponse: Response
  try { cardResponse = await fetchAuthed(auth, { path: `/_internal/ui/v1/workspaces/${workspaceId}/finance/cards/${encodeURIComponent(purchase.cardId)}`, method: 'GET' }) } catch { return edit(t('Card details are unavailable. Your draft is retained.', 'Los datos de la tarjeta no están disponibles. Se conserva el borrador.'), 502) }
  if (!cardResponse.ok) return edit(t('Card details are unavailable. Your draft is retained.', 'Los datos de la tarjeta no están disponibles. Se conserva el borrador.'), cardResponse.status === 403 ? 403 : 502)
  const cardData: CardDetailResponse = await cardResponse.json()
  if (!cardData.canPay) return edit(t('You cannot perform this action.', 'No puedes realizar esta acción.'), 403)
  let supplierResponse: Response
  try { supplierResponse = await fetchAuthed(auth, { path: `/_internal/ui/v1/workspaces/${workspaceId}/finance/suppliers/${encodeURIComponent(detail.payable.supplierId)}`, method: 'GET' }) } catch { return edit(t('Supplier unavailable. Your draft is retained.', 'Proveedor no disponible. Se conserva el borrador.'), 502) }
  if (!supplierResponse.ok) return edit(t('Supplier unavailable. Your draft is retained.', 'Proveedor no disponible. Se conserva el borrador.'), supplierResponse.status === 403 ? 403 : supplierResponse.status)
  const supplier: { supplier: { name: string } } = await supplierResponse.json()
  const credits = (detail.cardCredits ?? []).filter(item => item.purchaseId === purchase.id)
  const scale = purchase.amount.split(es ? ',' : '.')[1]?.length ?? 0
  const amount = amountMinor(value('amount'), scale, es)
  const remaining = BigInt(purchase.creditableMinor)
  const context = contextHTML(purchase, cardData.card, credits, remaining, supplier.supplier.name)
  const date = value('effectiveOn')
  const parsedDate = new Date(`${date}T00:00:00Z`)
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date) || Number.isNaN(parsedDate.valueOf()) || parsedDate.toISOString().slice(0, 10) !== date || date < purchase.effectiveOn || date < cardData.card.openingOn || date > cardData.card.liabilityAsOf) {
    return edit(t('Choose a valid effective date on or after the purchase and card opening dates, and not after today.', 'Elige una fecha efectiva válida igual o posterior a la compra y apertura de la tarjeta, y no posterior a hoy.'), 422, context)
  }
  if (date < cardData.card.liabilityAsOf && !value('reason').trim()) return edit(t('Enter a reason for a historical credit.', 'Introduce un motivo para el crédito histórico.'), 422, context)
  if (amount === null || amount <= 0n || amount > remaining) return edit(t('Enter a valid amount within the remaining creditable amount.', 'Introduce un importe válido dentro del importe restante a acreditar.'), 422, context)
  form.set('expectedCreditableMinor', purchase.creditableMinor)
  form.set('expectedCardRevision', String(cardData.card.revision))
  const body = { amount: value('amount'), effectiveOn: value('effectiveOn'), reference: value('reference'), reason: value('reason'), operationKey: value('operationKey'), expectedCreditableMinor: value('expectedCreditableMinor'), expectedCardRevision: Number(value('expectedCardRevision')) }
  let previewResponse: Response
  try {
    previewResponse = await fetchAuthed(auth, { path: `${base}/card-purchases/${encodeURIComponent(purchase.id)}/credits/preview`, method: 'POST', csrf, body: JSON.stringify(body) })
  } catch { return edit(t('Current details are unavailable. Your draft is retained.', 'Los datos actuales no están disponibles. Se conserva el borrador.'), 502, context) }
  if (!previewResponse.ok) {
    const message = previewResponse.status === 409 ? t('The purchase, card, or prior credits changed, or this reference cannot be used. Review current values and your draft.', 'La compra, la tarjeta o los créditos previos cambiaron, o esta referencia no se puede usar. Revisa los valores actuales y el borrador.') : previewResponse.status === 403 ? t('You do not have permission for this action.', 'No tienes permiso para esta acción.') : t('Check the details and try again.', 'Revisa los datos e inténtalo de nuevo.')
    return edit(message, previewResponse.status, previewResponse.status === 403 ? '' : context)
  }
  const preview: CreditPreviewResponse = await previewResponse.json()
  const before = BigInt(preview.creditableBeforeMinor)
  const after = BigInt(preview.creditableAfterMinor)
  const cardBefore = BigInt(preview.cardBeforeMinor)
  const cardAfter = BigInt(preview.cardAfterMinor)
  const expenseReduction = BigInt(preview.expenseReductionMinor)
  const pending = preview.status === 'pending_review'
  const review = `<dl><dt>${t('Credit amount', 'Importe del crédito')}</dt><dd>${escapeHTML(formatMinor(BigInt(preview.amountMinor), scale, es))} ${escapeHTML(preview.currency)}</dd><dt>${t('Credit-note reference', 'Referencia de la nota de crédito')}</dt><dd>${escapeHTML(value('reference'))}</dd><dt>${t('Effective date', 'Fecha efectiva')}</dt><dd>${escapeHTML(date)}</dd>${value('reason').trim() ? `<dt>${t('Reason', 'Motivo')}</dt><dd>${escapeHTML(value('reason'))}</dd>` : ''}<dt>${t('Remaining creditable before', 'Restante a acreditar antes')}</dt><dd>${escapeHTML(formatMinor(before, scale, es))} ${escapeHTML(preview.currency)}</dd><dt>${t('Remaining creditable after', 'Restante a acreditar después')}</dt><dd>${escapeHTML(formatMinor(after, scale, es))} ${escapeHTML(preview.currency)}</dd><dt>${t('Card liability before', 'Deuda de la tarjeta antes')}</dt><dd>${escapeHTML(formatMinor(cardBefore, scale, es))} ${escapeHTML(preview.currency)}</dd><dt>${t('Card liability after', 'Deuda de la tarjeta después')}</dt><dd>${escapeHTML(formatMinor(cardAfter, scale, es))} ${escapeHTML(preview.currency)}</dd><dt>${t('Recognized expense reduction', 'Reducción del gasto reconocido')}</dt><dd>${escapeHTML(formatMinor(expenseReduction, scale, es))} ${escapeHTML(preview.currency)}</dd><dt>${t('Status', 'Estado')}</dt><dd>${escapeHTML(statusLabel(preview.status))}</dd></dl>`
  const explanation = pending
    ? `<p>${t('This credit will be held pending review. Card debt, recognized expense and bank cash are unchanged until review.', 'Este crédito quedará pendiente de revisión. La deuda de la tarjeta, el gasto reconocido y el efectivo bancario no cambian hasta la revisión.')}</p>`
    : `<p>${t('This reduces card debt and recognized supplier expense on the effective date. Bank cash is unchanged; no bank account moves.', 'Esto reduce la deuda de la tarjeta y el gasto del proveedor reconocido en la fecha efectiva. El efectivo bancario no cambia; no hay movimientos bancarios.')}</p>`
  return page(t('Review before confirming', 'Revisa antes de confirmar'), `${context}${review}${explanation}<form method="post" action="${escapeHTML(path)}">${hidden()}<button name="step" value="confirm">${t('Confirm', 'Confirmar')}</button> <button name="step" value="edit">${t('Edit draft', 'Editar borrador')}</button></form>`)
})
