import { createServerFn } from '@tanstack/react-start'
import { fetchAuthed, mutateAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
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

const base = (workspace: number, payableId: string) => `/_internal/ui/v1/workspaces/${workspace}/finance/payables/${encodeURIComponent(payableId)}`

function translator(locale?: string) {
 const es = locale === 'es'
 return (en: string, spanish: string) => es ? spanish : en
}

export type CardPurchaseDraft = {
  kind: 'cardPurchase' | 'cardPurchaseCorrection'
  purchaseId?: string
  cardId: string
  amount: string
  currency: string
  effectiveOn: string
  reference: string
  reason: string
  operationKey: string
}

export type CardPurchasePreconditions = { expectedOutstandingMinor: string; expectedCardRevision: number }

export type CardPurchaseStartOutcome =
  | { status: 'ok'; data: { payableId: string; outstanding: string; currency: string; cards: { id: string; name: string; currency: string }[]; operationKey: string } }
  | { status: 'error'; statusCode: number; message: string }

export type CardPurchaseReview = {
  rows: [label: string, value: string][]
  explanation: string
  preconditions: CardPurchasePreconditions
}

export type CardPurchaseReviewOutcome =
  | { status: 'review'; review: CardPurchaseReview; operationKey: string }
  | { status: 'error'; statusCode: number; message: string }

export type CardPurchaseSaveOutcome =
  | { status: 'saved'; id: string }
  | { status: 'error'; statusCode: number; message: string }
  | { status: 'unknown'; statusCode: number; message: string }

export const startCardPurchase = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; payableId: string; csrf?: string; locale: string }) => input)
  .handler(async ({ data, context }): Promise<CardPurchaseStartOutcome> => {
    const t = translator(data.locale)
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1) return { status: 'error', statusCode: 403, message: t('Request denied.', 'Solicitud denegada.') }
    try {
      const [billResponse, cardsResponse] = await Promise.all([
        fetchAuthed(context, { path: base(data.workspaceId, data.payableId), method: 'GET' }),
        fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/cards`, method: 'GET' }),
      ])
      if (!billResponse.ok || !cardsResponse.ok) {
        return { status: 'error', statusCode: !billResponse.ok ? billResponse.status : cardsResponse.status, message: t('Bill or cards are unavailable. Your draft is retained.', 'La factura o las tarjetas no están disponibles. Se conserva el borrador.') }
      }
      const detail: PayableDetail = await billResponse.json()
      if (!detail.canCardPurchase || detail.payable.status === 'paid' || detail.payable.status === 'canceled') {
        return { status: 'error', statusCode: 403, message: t('You cannot purchase this bill with a card.', 'No puedes comprar esta factura con tarjeta.') }
      }
      const cards: { cards: FinanceCard[] } = await cardsResponse.json()
      return {
        status: 'ok',
        data: {
          payableId: data.payableId,
          outstanding: detail.payable.outstanding,
          currency: detail.payable.currency,
          cards: cards.cards.filter(card => card.currency === detail.payable.currency).map(card => ({ id: card.id, name: card.name, currency: card.currency })),
          operationKey: crypto.randomUUID(),
        },
      }
    } catch {
      return { status: 'error', statusCode: 502, message: t('Bill or cards are unavailable. Your draft is retained.', 'La factura o las tarjetas no están disponibles. Se conserva el borrador.') }
    }
  })

export const previewCardPurchase = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; payableId: string; csrf: string; locale: string; draft: CardPurchaseDraft }) => input)
  .handler(async ({ data, context }): Promise<CardPurchaseReviewOutcome> => {
    const t = translator(data.locale)
    const es = data.locale === 'es'
    const draft = data.draft
    const correction = draft.kind === 'cardPurchaseCorrection'
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.csrf || data.csrf !== context.csrfCookie) {
      return { status: 'error', statusCode: 403, message: t('Request denied.', 'Solicitud denegada.') }
    }
    if (!draft.effectiveOn || (correction ? !draft.reason.trim() : !draft.amount.trim() || !draft.reference.trim())) {
      return { status: 'error', statusCode: 422, message: t('Complete the required fields.', 'Completa los campos obligatorios.') }
    }
    const fail = (statusCode: number, message: string): CardPurchaseReviewOutcome => ({ status: 'error', statusCode, message })
    try {
      const response = await fetchAuthed(context, { path: base(data.workspaceId, data.payableId), method: 'GET' })
      if (!response.ok) return fail(response.status, t('Bill unavailable. Your draft is retained.', 'Factura no disponible. Se conserva el borrador.'))
      const detail: PayableDetail = await response.json()
      if (correction ? !detail.canCorrect : !detail.canCardPurchase) return fail(403, t('You cannot perform this action.', 'No puedes realizar esta acción.'))
      const source = correction ? detail.cardPurchases.find(item => item.id === draft.purchaseId && !item.corrected) : undefined
      if (correction && !source) return fail(409, t('This purchase cannot be corrected.', 'Esta compra no se puede corregir.'))
      const cardId = source?.cardId ?? draft.cardId
      const cardResponse = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/cards/${encodeURIComponent(cardId)}`, method: 'GET' })
      if (!cardResponse.ok) return fail(cardResponse.status, t('Card unavailable. Your draft is retained.', 'Tarjeta no disponible. Se conserva el borrador.'))
      const cardData: { card: FinanceCard } = await cardResponse.json()
      const card = cardData.card
      const supplierResponse = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/suppliers/${encodeURIComponent(detail.payable.supplierId)}`, method: 'GET' })
      if (!supplierResponse.ok) return fail(supplierResponse.status, t('Supplier unavailable. Your draft is retained.', 'Proveedor no disponible. Se conserva el borrador.'))
      const supplier: { supplier: { name: string } } = await supplierResponse.json()
      if (card.currency !== detail.payable.currency || (!correction && draft.currency !== detail.payable.currency)) {
        return fail(409, t('Card and bill currencies must match.', 'Las monedas de la tarjeta y factura deben coincidir.'))
      }
      const date = draft.effectiveOn
      const parsedDate = new Date(`${date}T00:00:00Z`)
      if (!/^\d{4}-\d{2}-\d{2}$/.test(date) || Number.isNaN(parsedDate.valueOf()) || parsedDate.toISOString().slice(0, 10) !== date || date < card.openingOn || date < (source?.effectiveOn ?? detail.payable.effectiveOn) || date > card.liabilityAsOf) {
        return fail(422, t('Choose a valid date on or after the bill and card opening dates, and not after today.', 'Elige una fecha válida igual o posterior a la factura y apertura de la tarjeta, y no posterior a hoy.'))
      }
      if (!correction && date < card.liabilityAsOf && !draft.reason.trim()) return fail(422, t('Enter a reason for a historical purchase.', 'Introduce un motivo para la compra histórica.'))
      const decimal = es ? ',' : '.'
      const scale = detail.payable.amount.split(decimal)[1]?.length ?? 0
      const amount = amountMinor(source?.amount ?? draft.amount, scale, es)
      const current = amountMinor(card.currentLiability.replace(`${card.currency} `, ''), scale, es)
      if (amount === null || amount <= 0n || current === null || (!correction && amount > BigInt(detail.payable.outstandingMinor)) || (correction && amount > current) || current + (correction ? -amount : amount) > 9223372036854775807n) {
        return fail(422, t('Enter a valid amount within the amount due and card liability limits.', 'Introduce un importe válido dentro de los límites pendientes y de la tarjeta.'))
      }
      const resulting = `${card.currency} ${formatMinor(current + (correction ? -amount : amount), scale, es)}`
      const rows: [string, string][] = [
        [t('Supplier', 'Proveedor'), supplier.supplier.name],
        [t('Card', 'Tarjeta'), card.name],
        [`${t('Card liability as of', 'Deuda de la tarjeta al')} ${card.liabilityAsOf}`, card.currentLiability],
        [t('Resulting card liability', 'Deuda resultante de la tarjeta'), resulting],
        [t('Current bill amount due', 'Importe pendiente actual'), `${detail.payable.outstanding} ${detail.payable.currency}`],
        [t('Amount', 'Importe'), `${source?.amount ?? draft.amount} ${detail.payable.currency}`],
        [t('Purchase reference', 'Referencia de compra'), source?.reference ?? draft.reference],
        [t('Effective date', 'Fecha efectiva'), draft.effectiveOn],
        [t('Reason', 'Motivo'), draft.reason],
      ]
      return {
        status: 'review',
        operationKey: draft.operationKey,
        review: {
          rows,
          explanation: correction
            ? t('This compensating correction restores the bill amount and reduces card liability. The original purchase remains in history.', 'Esta corrección compensatoria restituye el importe de la factura y reduce la deuda de la tarjeta. La compra original permanece en el historial.')
            : t('This reduces the bill amount due and increases card liability. No bank account moves.', 'Esto reduce el importe pendiente y aumenta la deuda de la tarjeta. No hay movimientos bancarios.'),
          preconditions: { expectedOutstandingMinor: detail.payable.outstandingMinor, expectedCardRevision: card.revision },
        },
      }
    } catch {
      return fail(502, t('Current details are unavailable. Your draft is retained.', 'Los datos actuales no están disponibles. Se conserva el borrador.'))
    }
  })

export const saveCardPurchase = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; payableId: string; csrf: string; locale?: string; draft: CardPurchaseDraft; preconditions: CardPurchasePreconditions }) => input)
  .handler(async ({ data, context }): Promise<CardPurchaseSaveOutcome> => {
    const t = translator(data.locale)
    const correction = data.draft.kind === 'cardPurchaseCorrection'
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.csrf || data.csrf !== context.csrfCookie) {
      return { status: 'error', statusCode: 403, message: t('Request denied.', 'Solicitud denegada.') }
    }
    const body = correction
      ? { effectiveOn: data.draft.effectiveOn, reason: data.draft.reason, operationKey: data.draft.operationKey, expectedOutstandingMinor: data.preconditions.expectedOutstandingMinor, expectedCardRevision: Number(data.preconditions.expectedCardRevision) }
      : { cardId: data.draft.cardId, amount: data.draft.amount, currency: data.draft.currency, effectiveOn: data.draft.effectiveOn, reference: data.draft.reference, reason: data.draft.reason, operationKey: data.draft.operationKey, expectedOutstandingMinor: data.preconditions.expectedOutstandingMinor, expectedCardRevision: Number(data.preconditions.expectedCardRevision) }
    const endpoint = correction ? `${base(data.workspaceId, data.payableId)}/card-purchases/${encodeURIComponent(data.draft.purchaseId ?? '')}/corrections` : `${base(data.workspaceId, data.payableId)}/card-purchases`
    const unknown = (): CardPurchaseSaveOutcome => ({ status: 'unknown', statusCode: 502, message: t('The result is unknown. Retry the same request to avoid duplication.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.') })
    try {
      const outcome = await mutateAuthed<{ id?: string }>(context, { path: endpoint, csrf: data.csrf, body }, { onUnauthorized: () => clearSessionCookies() })
      if (outcome.status >= 500) return unknown()
      if (outcome.status >= 200 && outcome.status < 300) {
        if (!outcome.result?.id) return unknown()
        return { status: 'saved', id: outcome.result.id }
      }
      const message = outcome.status === 409
        ? t('The bill or card changed, or the reference is already used. Review current values and your draft.', 'La factura o tarjeta cambió, o la referencia ya se usó. Revisa los valores actuales y el borrador.')
        : t('Could not save. Check your details and permissions; your draft is retained.', 'No se pudo guardar. Revisa los datos y permisos; se conserva el borrador.')
      return { status: 'error', statusCode: outcome.status, message }
    } catch {
      return unknown()
    }
  })
