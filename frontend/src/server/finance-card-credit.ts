import { createServerFn } from '@tanstack/react-start'
import { fetchAuthed, mutateAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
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

const base = (workspace: number, payableId: string) => `/_internal/ui/v1/workspaces/${workspace}/finance/payables/${encodeURIComponent(payableId)}`

function translator(locale?: string) {
  const es = locale === 'es'
  return (en: string, spanish: string) => es ? spanish : en
}

export type CardCreditDraft = {
  purchaseId: string
  amount: string
  reference: string
  effectiveOn: string
  reason: string
  operationKey: string
}

export type CardCreditPreconditions = { expectedCreditableMinor: string; expectedCardRevision: number }

export type CardCreditStartOutcome =
  | { status: 'ok'; data: { operationKey: string; rows: [label: string, value: string][]; explanation?: string; canSubmit: boolean } }
  | { status: 'error'; statusCode: number; message: string }

export type CardCreditReview = {
  rows: [label: string, value: string][]
  explanation: string
  preconditions: CardCreditPreconditions
}

export type CardCreditReviewOutcome =
  | { status: 'review'; review: CardCreditReview; operationKey: string }
  | { status: 'error'; statusCode: number; message: string }

export type CardCreditSaveOutcome =
  | { status: 'saved'; id: string }
  | { status: 'error'; statusCode: number; message: string }
  | { status: 'unknown'; statusCode: number; message: string }

function contextRows(t: (en: string, spanish: string) => string, es: boolean, purchase: CardPurchase, card: FinanceCard, credits: CardPurchaseCredit[], remainingMinor: bigint, supplierName = ''): [string, string][] {
  const scale = purchase.amount.split(es ? ',' : '.')[1]?.length ?? 0
  const statusLabel = (status: string) => status === 'pending_review' ? t('Pending review', 'Pendiente de revisión') : t('Applied', 'Aplicado')
  const creditRows = credits.length === 0
    ? t('No prior credits recorded.', 'No hay créditos previos registrados.')
    : credits.map(credit => `${credit.reference} · ${credit.amount} ${credit.currency} · ${credit.effectiveOn} · ${statusLabel(credit.status)}`).join('; ')
  return [
    [t('Card', 'Tarjeta'), `${card.name} · ${card.currency}`],
    ...(supplierName ? [[t('Supplier', 'Proveedor'), supplierName] as [string, string]] : []),
    [t('Original purchase', 'Compra original'), `${purchase.reference} · ${purchase.amount} ${purchase.currency} · ${purchase.effectiveOn}`],
    [t('Prior credits', 'Créditos previos'), creditRows],
    [t('Remaining creditable amount', 'Importe restante a acreditar'), `${formatMinor(remainingMinor, scale, es)} ${purchase.currency}`],
  ]
}

export const startCardCredit = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; payableId: string; purchaseId: string; csrf?: string; locale: string }) => input)
  .handler(async ({ data, context }): Promise<CardCreditStartOutcome> => {
    const t = translator(data.locale)
    const es = data.locale === 'es'
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1) return { status: 'error', statusCode: 403, message: t('Request denied.', 'Solicitud denegada.') }
    if (!data.purchaseId) return { status: 'error', statusCode: 404, message: t('This card purchase is unavailable.', 'Esta compra con tarjeta no está disponible.') }
    const fail = (statusCode: number, message: string): CardCreditStartOutcome => ({ status: 'error', statusCode, message })
    let response: Response
    try { response = await fetchAuthed(context, { path: base(data.workspaceId, data.payableId), method: 'GET' }) } catch { return fail(502, t('Current bill is unavailable. Your draft is retained.', 'La factura actual no está disponible. Se conserva el borrador.')) }
    if (!response.ok) return fail(response.status === 403 ? 403 : 502, t('Current bill is unavailable.', 'La factura actual no está disponible.'))
    const detail: PayableDetail = await response.json()
    if (!detail.canCredit) return fail(403, t('You cannot record a supplier credit.', 'No puedes registrar un crédito del proveedor.'))
    const purchase = detail.cardPurchases.find(item => item.id === data.purchaseId)
    if (!purchase) return fail(404, t('This card purchase is unavailable.', 'Esta compra con tarjeta no está disponible.'))
    let cardResponse: Response
    try { cardResponse = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/cards/${encodeURIComponent(purchase.cardId)}`, method: 'GET' }) } catch { return fail(502, t('Card details are unavailable. Your draft is retained.', 'Los datos de la tarjeta no están disponibles. Se conserva el borrador.')) }
    if (!cardResponse.ok) return fail(403, t('You cannot record a credit for this card.', 'No puedes registrar un crédito para esta tarjeta.'))
    const cardData: CardDetailResponse = await cardResponse.json()
    if (!cardData.canPay) return fail(403, t('You cannot record a credit for this card.', 'No puedes registrar un crédito para esta tarjeta.'))
    const credits = (detail.cardCredits ?? []).filter(item => item.purchaseId === purchase.id)
    const remaining = BigInt(purchase.creditableMinor)
    if (purchase.corrected) return fail(409, t('A corrected purchase cannot receive a credit.', 'Una compra corregida no puede recibir un crédito.'))
    if (remaining <= 0n) return fail(409, t('This purchase is fully credited. No further supplier credit can be recorded.', 'Esta compra está totalmente acreditada. No se puede registrar otro crédito del proveedor.'))
    return {
      status: 'ok',
      data: {
        operationKey: crypto.randomUUID(),
        rows: contextRows(t, es, purchase, cardData.card, credits, remaining),
        canSubmit: true,
      },
    }
  })

export const previewCardCredit = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; payableId: string; csrf: string; locale: string; draft: CardCreditDraft }) => input)
  .handler(async ({ data, context }): Promise<CardCreditReviewOutcome> => {
    const t = translator(data.locale)
    const es = data.locale === 'es'
    const draft = data.draft
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.csrf || data.csrf !== context.csrfCookie) {
      return { status: 'error', statusCode: 403, message: t('Request denied.', 'Solicitud denegada.') }
    }
    if (!draft.amount.trim() || !draft.reference.trim() || !draft.effectiveOn) {
      return { status: 'error', statusCode: 422, message: t('Complete the required fields.', 'Completa los campos obligatorios.') }
    }
    const fail = (statusCode: number, message: string): CardCreditReviewOutcome => ({ status: 'error', statusCode, message })
    let detailResponse: Response
    try { detailResponse = await fetchAuthed(context, { path: base(data.workspaceId, data.payableId), method: 'GET' }) } catch { return fail(502, t('Current bill is unavailable. Your draft is retained.', 'La factura actual no está disponible. Se conserva el borrador.')) }
    if (!detailResponse.ok) return fail(detailResponse.status === 403 ? 403 : 502, t('Current bill is unavailable. Your draft is retained.', 'La factura actual no está disponible. Se conserva el borrador.'))
    const detail: PayableDetail = await detailResponse.json()
    if (!detail.canCredit) return fail(403, t('You cannot perform this action.', 'No puedes realizar esta acción.'))
    const purchase = detail.cardPurchases.find(item => item.id === draft.purchaseId)
    if (!purchase) return fail(404, t('This card purchase is unavailable.', 'Esta compra con tarjeta no está disponible.'))
    if (purchase.corrected) return fail(409, t('A corrected purchase cannot receive a credit.', 'Una compra corregida no puede recibir un crédito.'))
    let cardResponse: Response
    try { cardResponse = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/cards/${encodeURIComponent(purchase.cardId)}`, method: 'GET' }) } catch { return fail(502, t('Card details are unavailable. Your draft is retained.', 'Los datos de la tarjeta no están disponibles. Se conserva el borrador.')) }
    if (!cardResponse.ok) return fail(cardResponse.status === 403 ? 403 : 502, t('Card details are unavailable. Your draft is retained.', 'Los datos de la tarjeta no están disponibles. Se conserva el borrador.'))
    const cardData: CardDetailResponse = await cardResponse.json()
    if (!cardData.canPay) return fail(403, t('You cannot perform this action.', 'No puedes realizar esta acción.'))
    let supplierResponse: Response
    try { supplierResponse = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/suppliers/${encodeURIComponent(detail.payable.supplierId)}`, method: 'GET' }) } catch { return fail(502, t('Supplier unavailable. Your draft is retained.', 'Proveedor no disponible. Se conserva el borrador.')) }
    if (!supplierResponse.ok) return fail(supplierResponse.status === 403 ? 403 : supplierResponse.status, t('Supplier unavailable. Your draft is retained.', 'Proveedor no disponible. Se conserva el borrador.'))
    const supplier: { supplier: { name: string } } = await supplierResponse.json()
    const credits = (detail.cardCredits ?? []).filter(item => item.purchaseId === purchase.id)
    const scale = purchase.amount.split(es ? ',' : '.')[1]?.length ?? 0
    const amount = amountMinor(draft.amount, scale, es)
    const remaining = BigInt(purchase.creditableMinor)
    const contextSummary = contextRows(t, es, purchase, cardData.card, credits, remaining, supplier.supplier.name)
    const date = draft.effectiveOn
    const parsedDate = new Date(`${date}T00:00:00Z`)
    if (!/^\d{4}-\d{2}-\d{2}$/.test(date) || Number.isNaN(parsedDate.valueOf()) || parsedDate.toISOString().slice(0, 10) !== date || date < purchase.effectiveOn || date < cardData.card.openingOn || date > cardData.card.liabilityAsOf) {
      return fail(422, t('Choose a valid effective date on or after the purchase and card opening dates, and not after today.', 'Elige una fecha efectiva válida igual o posterior a la compra y apertura de la tarjeta, y no posterior a hoy.'))
    }
    if (date < cardData.card.liabilityAsOf && !draft.reason.trim()) return fail(422, t('Enter a reason for a historical credit.', 'Introduce un motivo para el crédito histórico.'))
    if (amount === null || amount <= 0n || amount > remaining) return fail(422, t('Enter a valid amount within the remaining creditable amount.', 'Introduce un importe válido dentro del importe restante a acreditar.'))
    const body = { amount: draft.amount, effectiveOn: draft.effectiveOn, reference: draft.reference, reason: draft.reason, operationKey: draft.operationKey, expectedCreditableMinor: purchase.creditableMinor, expectedCardRevision: cardData.card.revision }
    const previewOutcome = await mutateAuthed<CreditPreviewResponse>(context, { path: `${base(data.workspaceId, data.payableId)}/card-purchases/${encodeURIComponent(purchase.id)}/credits/preview`, csrf: data.csrf, body }, { onUnauthorized: () => clearSessionCookies() }).catch(() => null)
    if (!previewOutcome) return fail(502, t('Current details are unavailable. Your draft is retained.', 'Los datos actuales no están disponibles. Se conserva el borrador.'))
    if (previewOutcome.status < 200 || previewOutcome.status >= 300) {
      const message = previewOutcome.status === 409
        ? t('The purchase, card, or prior credits changed, or this reference cannot be used. Review current values and your draft.', 'La compra, la tarjeta o los créditos previos cambiaron, o esta referencia no se puede usar. Revisa los valores actuales y el borrador.')
        : previewOutcome.status === 403
          ? t('You do not have permission for this action.', 'No tienes permiso para esta acción.')
          : t('Check the details and try again.', 'Revisa los datos e inténtalo de nuevo.')
      return fail(previewOutcome.status, message)
    }
    const preview = previewOutcome.result
    if (!preview) return fail(502, t('Current details are unavailable. Your draft is retained.', 'Los datos actuales no están disponibles. Se conserva el borrador.'))
    const before = BigInt(preview.creditableBeforeMinor)
    const after = BigInt(preview.creditableAfterMinor)
    const cardBefore = BigInt(preview.cardBeforeMinor)
    const cardAfter = BigInt(preview.cardAfterMinor)
    const expenseReduction = BigInt(preview.expenseReductionMinor)
    const pending = preview.status === 'pending_review'
    const statusLabel = (status: string) => status === 'pending_review' ? t('Pending review', 'Pendiente de revisión') : t('Applied', 'Aplicado')
    const reviewRows: [string, string][] = [
      [t('Credit amount', 'Importe del crédito'), `${formatMinor(BigInt(preview.amountMinor), scale, es)} ${preview.currency}`],
      [t('Credit-note reference', 'Referencia de la nota de crédito'), draft.reference],
      [t('Effective date', 'Fecha efectiva'), date],
      ...(draft.reason.trim() ? [[t('Reason', 'Motivo'), draft.reason] as [string, string]] : []),
      [t('Remaining creditable before', 'Restante a acreditar antes'), `${formatMinor(before, scale, es)} ${preview.currency}`],
      [t('Remaining creditable after', 'Restante a acreditar después'), `${formatMinor(after, scale, es)} ${preview.currency}`],
      [t('Card liability before', 'Deuda de la tarjeta antes'), `${formatMinor(cardBefore, scale, es)} ${preview.currency}`],
      [t('Card liability after', 'Deuda de la tarjeta después'), `${formatMinor(cardAfter, scale, es)} ${preview.currency}`],
      [t('Recognized expense reduction', 'Reducción del gasto reconocido'), `${formatMinor(expenseReduction, scale, es)} ${preview.currency}`],
      [t('Status', 'Estado'), statusLabel(preview.status)],
    ]
    return {
      status: 'review',
      operationKey: draft.operationKey,
      review: {
        rows: [...contextSummary, ...reviewRows],
        explanation: pending
          ? t('This credit will be held pending review. Card debt, recognized expense and bank cash are unchanged until review.', 'Este crédito quedará pendiente de revisión. La deuda de la tarjeta, el gasto reconocido y el efectivo bancario no cambian hasta la revisión.')
          : t('This reduces card debt and recognized supplier expense on the effective date. Bank cash is unchanged; no bank account moves.', 'Esto reduce la deuda de la tarjeta y el gasto del proveedor reconocido en la fecha efectiva. El efectivo bancario no cambia; no hay movimientos bancarios.'),
        preconditions: { expectedCreditableMinor: purchase.creditableMinor, expectedCardRevision: cardData.card.revision },
      },
    }
  })

export const saveCardCredit = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; payableId: string; csrf: string; locale?: string; draft: CardCreditDraft; preconditions: CardCreditPreconditions }) => input)
  .handler(async ({ data, context }): Promise<CardCreditSaveOutcome> => {
    const t = translator(data.locale)
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.csrf || data.csrf !== context.csrfCookie) {
      return { status: 'error', statusCode: 403, message: t('Request denied.', 'Solicitud denegada.') }
    }
    if (!data.draft.amount.trim() || !data.draft.reference.trim() || !data.draft.effectiveOn) {
      return { status: 'error', statusCode: 422, message: t('Complete the required fields.', 'Completa los campos obligatorios.') }
    }
    if (!data.draft.operationKey || !data.preconditions.expectedCreditableMinor || data.preconditions.expectedCardRevision === undefined) {
      return { status: 'error', statusCode: 400, message: t('Review the credit before confirming.', 'Revisa el crédito antes de confirmar.') }
    }
    const body = { amount: data.draft.amount, effectiveOn: data.draft.effectiveOn, reference: data.draft.reference, reason: data.draft.reason, operationKey: data.draft.operationKey, expectedCreditableMinor: data.preconditions.expectedCreditableMinor, expectedCardRevision: Number(data.preconditions.expectedCardRevision) }
    const unknown = (): CardCreditSaveOutcome => ({ status: 'unknown', statusCode: 502, message: t('The result is unknown. Retry the same request to avoid duplication.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.') })
    try {
      const outcome = await mutateAuthed<{ id?: string }>(context, { path: `${base(data.workspaceId, data.payableId)}/card-purchases/${encodeURIComponent(data.draft.purchaseId)}/credits`, csrf: data.csrf, body }, { onUnauthorized: () => clearSessionCookies() })
      if (outcome.status >= 500) return unknown()
      if (outcome.status >= 200 && outcome.status < 300) {
        if (!outcome.result?.id) return unknown()
        return { status: 'saved', id: outcome.result.id }
      }
      const message = outcome.status === 409
        ? t('The purchase, card, or prior credits changed, or this reference cannot be used. Review current values and your draft.', 'La compra, la tarjeta o los créditos previos cambiaron, o esta referencia no se puede usar. Revisa los valores actuales y el borrador.')
        : outcome.status === 403
          ? t('You do not have permission for this action.', 'No tienes permiso para esta acción.')
          : t('Check the details and try again.', 'Revisa los datos e inténtalo de nuevo.')
      return { status: 'error', statusCode: outcome.status, message }
    } catch {
      return unknown()
    }
  })
