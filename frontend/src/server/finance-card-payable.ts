import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { csrfCookieName, fetchAuthed, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'
import type { PayableDetail } from './finance-payables'
import type { FinanceCard } from './finance-cards'

export function amountMinor(input: string, scale: number, es: boolean): bigint | null {
 const decimal = es ? ',' : '.'
 const group = es ? '.' : ','
 const parts = input.trim().split(decimal)
 if (parts.length > 2 || (parts.length === 2 && (!parts[1] || parts[1].length > scale || !/^\d+$/.test(parts[1])))) return null
 const whole = parts[0]
 if (!(whole.includes(group) ? /^\d{1,3}(?:[.,]\d{3})+$/.test(whole) : /^\d+$/.test(whole))) return null
 return BigInt(whole.split(group).join('') + (parts[1] ?? '').padEnd(scale, '0'))
}
export function formatMinor(amount: bigint, scale: number, es: boolean): string {
 const digits = amount.toString().padStart(scale + 1, '0')
 return scale ? `${digits.slice(0, -scale)}${es ? ',' : '.'}${digits.slice(-scale)}` : digits
}

export const handleCardPayableForm = createServerOnlyFn(async (request: Request, workspace: string, id: string): Promise<Response> => {
 const workspaceId = parseWorkspaceParam(workspace, { safe: true })
 const detailPath = `/workspaces/${encodeURIComponent(workspace)}/finance/payables/${encodeURIComponent(id)}`
 const positionAsOf = new URL(request.url).searchParams.get('positionAsOf')
 const path = positionAsOf ? `${detailPath}?positionAsOf=${encodeURIComponent(positionAsOf)}` : detailPath
 const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
 const cookies = getCookies(); const session = cookies[sessionCookieName]
 const signedOut = requireSessionRedirect({ session, returnTo: path, headers }); if (signedOut) return signedOut
 if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', { status: 403, headers })
 let form: FormData; try { form = await request.formData() } catch { return new Response('Invalid request.', { status: 400, headers }) }
 const value = (name: string) => { const v = form.get(name); return typeof v === 'string' ? v : '' }
 const csrf = value('csrf'); if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Request denied.', { status: 403, headers })
 const es = value('locale') === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
 const correction = value('kind') === 'cardPurchaseCorrection'
 const keys = ['csrf','kind','locale','operationKey','purchaseId','cardId','amount','currency','effectiveOn','reference','reason','expectedOutstandingMinor','expectedCardRevision']
 const hidden = () => keys.map(key => hiddenField(key,value(key))).join('')
 const auth = { session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
 const base = `/_internal/ui/v1/workspaces/${workspaceId}/finance/payables/${encodeURIComponent(id)}`
 const page = (title: string, content: string, status = 200) => retryPage({ lang: es ? 'es' : 'en', title, content, backLink: { href: path, label: t('Cancel and return to bill','Cancelar y volver a la factura') }, status, headers, focusTitle: true })
 const input = (name: string, label: string, type = 'text', required = true) => `<p><label>${escapeHTML(label)} <input name="${name}" type="${type}" value="${escapeHTML(value(name))}"${required ? ' required' : ''}></label></p>`
 const edit = async (message: string, status = 200) => {
  let options = ''
  if (!correction) {
   try {
    const response = await fetchAuthed(auth,{path:`/_internal/ui/v1/workspaces/${workspaceId}/finance/cards`,method:'GET'})
    if (response.ok) {
     const data: { cards: FinanceCard[] } = await response.json()
     options = data.cards.filter(card => card.currency === value('currency')).map(card => `<option value="${escapeHTML(card.id)}"${card.id === value('cardId') ? ' selected' : ''}>${escapeHTML(card.name)} · ${escapeHTML(card.currency)}</option>`).join('')
    } else if (value('cardId')) options = `<option value="${escapeHTML(value('cardId'))}" selected>${t('Previously selected card (unavailable)','Tarjeta seleccionada anteriormente (no disponible)')}</option>`
   } catch {
    if (value('cardId')) options = `<option value="${escapeHTML(value('cardId'))}" selected>${t('Previously selected card (unavailable)','Tarjeta seleccionada anteriormente (no disponible)')}</option>`
   }
  }
  const cardSelect = `<p><label>${t('Card','Tarjeta')} <select name="cardId" required><option value="">${t('Select card','Selecciona tarjeta')}</option>${options}</select></label></p>`
  return page(correction ? t('Correct card purchase','Corregir compra con tarjeta') : t('Card purchase','Compra con tarjeta'), `<p role="alert">${escapeHTML(message)}</p><form method="post" action="${escapeHTML(path)}">${keys.filter(key => !['amount','effectiveOn','reference','reason', ...(correction ? [] : ['cardId'])].includes(key)).map(key => hiddenField(key,value(key))).join('')}${correction ? '' : cardSelect + input('amount',t('Amount','Importe')) + input('reference',t('Unique purchase reference','Referencia única de compra'))}${input('effectiveOn',t('Effective date','Fecha efectiva'),'date')}${input('reason',t('Reason (required for historical dates)','Motivo (obligatorio para fechas anteriores)'),'text',correction)}<button name="step" value="review">${t('Review','Revisar')}</button></form>`,status)
 }
 const unknown = () => page(t('Result unknown','Resultado desconocido'), `<p role="alert">${t('The result is unknown. Retry the same request to avoid duplication.','Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.')}</p><form method="post" action="${escapeHTML(path)}">${hidden()}<button name="step" value="confirm">${t('Retry the same request','Reintentar la misma solicitud')}</button></form>`,502)
 if (value('step') === 'confirm') {
  const body = correction ? { effectiveOn:value('effectiveOn'),reason:value('reason'),operationKey:value('operationKey'),expectedOutstandingMinor:value('expectedOutstandingMinor'),expectedCardRevision:Number(value('expectedCardRevision')) } : { cardId:value('cardId'),amount:value('amount'),currency:value('currency'),effectiveOn:value('effectiveOn'),reference:value('reference'),reason:value('reason'),operationKey:value('operationKey'),expectedOutstandingMinor:value('expectedOutstandingMinor'),expectedCardRevision:Number(value('expectedCardRevision')) }
  const endpoint = correction ? `${base}/card-purchases/${encodeURIComponent(value('purchaseId'))}/corrections` : `${base}/card-purchases`
  try {
   const response = await fetchAuthed(auth, { path:endpoint, method:'POST', csrf, body:JSON.stringify(body) })
   if (response.status >= 500) return unknown()
   if (!response.ok) return edit(response.status === 409 ? t('The bill or card changed, or the reference is already used. Review current values and your draft.','La factura o tarjeta cambió, o la referencia ya se usó. Revisa los valores actuales y el borrador.') : t('Could not save. Check your details and permissions; your draft is retained.','No se pudo guardar. Revisa los datos y permisos; se conserva el borrador.'),response.status)
   const result: { id?: string } = await response.json(); if (!result.id) return unknown()
   return new Response(null,{status:303,headers:{...headers,Location:`${path}${positionAsOf ? '&' : '?'}saved=1`}})
  } catch { return unknown() }
 }
 if (value('step') === 'start' && !correction) {
  try {
   const [billResponse, cardsResponse] = await Promise.all([
    fetchAuthed(auth,{path:base,method:'GET'}),
    fetchAuthed(auth,{path:`/_internal/ui/v1/workspaces/${workspaceId}/finance/cards`,method:'GET'}),
   ])
   if (!billResponse.ok || !cardsResponse.ok) return edit(t('Bill or cards are unavailable. Your draft is retained.','La factura o las tarjetas no están disponibles. Se conserva el borrador.'),!billResponse.ok ? billResponse.status : cardsResponse.status)
   const detail: PayableDetail = await billResponse.json()
   if (!detail.canCardPurchase || detail.payable.status === 'paid' || detail.payable.status === 'canceled') return edit(t('You cannot purchase this bill with a card.','No puedes comprar esta factura con tarjeta.'),403)
   const cards: { cards: FinanceCard[] } = await cardsResponse.json()
   form.set('currency',detail.payable.currency)
   const options = cards.cards.filter(card => card.currency === detail.payable.currency).map(card => `<option value="${escapeHTML(card.id)}">${escapeHTML(card.name)} · ${escapeHTML(card.currency)}</option>`).join('')
   return page(t('Record card purchase','Registrar compra con tarjeta'), `<p>${t('Current amount due','Importe pendiente actual')}: ${escapeHTML(detail.payable.outstanding)} ${escapeHTML(detail.payable.currency)}</p><p>${t('The bill is settled against card liability. No bank account moves.','La factura se liquida contra la deuda de la tarjeta. No hay movimientos bancarios.')}</p><form method="post" action="${escapeHTML(path)}">${keys.filter(key => !['cardId','amount','effectiveOn','reference','reason'].includes(key)).map(key => hiddenField(key,value(key))).join('')}<p><label>${t('Card','Tarjeta')} <select name="cardId" required><option value="">${t('Select card','Selecciona tarjeta')}</option>${options}</select></label></p>${input('amount',t('Amount','Importe'))}${input('reference',t('Unique purchase reference','Referencia única de compra'))}${input('effectiveOn',t('Effective date','Fecha efectiva'),'date')}${input('reason',t('Reason (required for historical dates)','Motivo (obligatorio para fechas anteriores)'),'text',false)}<button name="step" value="review">${t('Review card purchase','Revisar compra con tarjeta')}</button></form>`)
  } catch { return edit(t('Bill or cards are unavailable. Your draft is retained.','La factura o las tarjetas no están disponibles. Se conserva el borrador.'),502) }
 }
 if (value('step') === 'edit') return edit(t('Edit your draft.','Edita el borrador.'))
 if (value('step') !== 'review') return edit(t('Review the draft before confirming.','Revisa el borrador antes de confirmar.'),400)
 if (!value('effectiveOn') || (correction ? !value('reason').trim() : !value('amount').trim() || !value('reference').trim())) return edit(t('Complete the required fields.','Completa los campos obligatorios.'),422)
 try {
  const response = await fetchAuthed(auth,{path:base,method:'GET'}); if (!response.ok) return edit(t('Bill unavailable. Your draft is retained.','Factura no disponible. Se conserva el borrador.'),response.status)
  const detail: PayableDetail = await response.json()
  if (correction ? !detail.canCorrect : !detail.canCardPurchase) return edit(t('You cannot perform this action.','No puedes realizar esta acción.'),403)
  const source = correction ? detail.cardPurchases.find(item => item.id === value('purchaseId') && !item.corrected) : undefined
  if (correction && !source) return edit(t('This purchase cannot be corrected.','Esta compra no se puede corregir.'),409)
  const cardId = source?.cardId ?? value('cardId')
  const cardResponse = await fetchAuthed(auth,{path:`/_internal/ui/v1/workspaces/${workspaceId}/finance/cards/${encodeURIComponent(cardId)}`,method:'GET'})
  if (!cardResponse.ok) return edit(t('Card unavailable. Your draft is retained.','Tarjeta no disponible. Se conserva el borrador.'),cardResponse.status)
  const cardData: { card: FinanceCard } = await cardResponse.json(); const card = cardData.card
  const supplierResponse = await fetchAuthed(auth,{path:`/_internal/ui/v1/workspaces/${workspaceId}/finance/suppliers/${encodeURIComponent(detail.payable.supplierId)}`,method:'GET'})
  if (!supplierResponse.ok) return edit(t('Supplier unavailable. Your draft is retained.','Proveedor no disponible. Se conserva el borrador.'),supplierResponse.status)
  const supplier: { supplier: { name: string } } = await supplierResponse.json()
  if (card.currency !== detail.payable.currency || (!correction && value('currency') !== detail.payable.currency)) return edit(t('Card and bill currencies must match.','Las monedas de la tarjeta y factura deben coincidir.'),409)
  const date = value('effectiveOn')
  const parsedDate = new Date(`${date}T00:00:00Z`)
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date) || Number.isNaN(parsedDate.valueOf()) || parsedDate.toISOString().slice(0,10) !== date || date < card.openingOn || date < (source?.effectiveOn ?? detail.payable.effectiveOn) || date > card.liabilityAsOf) return edit(t('Choose a valid date on or after the bill and card opening dates, and not after today.','Elige una fecha válida igual o posterior a la factura y apertura de la tarjeta, y no posterior a hoy.'),422)
  if (!correction && date < card.liabilityAsOf && !value('reason').trim()) return edit(t('Enter a reason for a historical purchase.','Introduce un motivo para la compra histórica.'),422)
  const decimal = es ? ',' : '.'
  const scale = detail.payable.amount.split(decimal)[1]?.length ?? 0
  const amount = amountMinor(source?.amount ?? value('amount'),scale,es)
  const current = amountMinor(card.currentLiability.replace(`${card.currency} `,''),scale,es)
  if (amount === null || amount <= 0n || current === null || (!correction && amount > BigInt(detail.payable.outstandingMinor)) || (correction && amount > current) || current + (correction ? -amount : amount) > 9223372036854775807n) return edit(t('Enter a valid amount within the amount due and card liability limits.','Introduce un importe válido dentro de los límites pendientes y de la tarjeta.'),422)
  const resulting = `${card.currency} ${formatMinor(current + (correction ? -amount : amount),scale,es)}`
  form.set('cardId',card.id); form.set('expectedCardRevision',String(card.revision)); form.set('expectedOutstandingMinor',detail.payable.outstandingMinor)
  const rows = [[t('Supplier','Proveedor'),supplier.supplier.name],[t('Card','Tarjeta'),card.name],[`${t('Card liability as of','Deuda de la tarjeta al')} ${card.liabilityAsOf}`,card.currentLiability],[t('Resulting card liability','Deuda resultante de la tarjeta'),resulting],[t('Current bill amount due','Importe pendiente actual'),`${detail.payable.outstanding} ${detail.payable.currency}`],[t('Amount','Importe'),`${source?.amount ?? value('amount')} ${detail.payable.currency}`],[t('Purchase reference','Referencia de compra'),source?.reference ?? value('reference')],[t('Effective date','Fecha efectiva'),value('effectiveOn')],[t('Reason','Motivo'),value('reason')]].map(([label,v]) => `<dt>${escapeHTML(label)}</dt><dd>${escapeHTML(v)}</dd>`).join('')
  return page(t('Review before confirming','Revisa antes de confirmar'),`<dl>${rows}</dl><p>${correction ? t('This compensating correction restores the bill amount and reduces card liability. The original purchase remains in history.','Esta corrección compensatoria restituye el importe de la factura y reduce la deuda de la tarjeta. La compra original permanece en el historial.') : t('This reduces the bill amount due and increases card liability. No bank account moves.','Esto reduce el importe pendiente y aumenta la deuda de la tarjeta. No hay movimientos bancarios.')}</p><form method="post" action="${escapeHTML(path)}">${hidden()}<button name="step" value="confirm">${t('Confirm','Confirmar')}</button> <button name="step" value="edit">${t('Edit draft','Editar borrador')}</button></form>`)
 } catch { return edit(t('Current details are unavailable. Your draft is retained.','Los datos actuales no están disponibles. Se conserva el borrador.'),502) }
})
