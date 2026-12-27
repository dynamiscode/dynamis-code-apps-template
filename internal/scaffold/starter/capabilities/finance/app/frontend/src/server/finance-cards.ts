import { createServerFn } from '@tanstack/react-start'
import { z } from 'zod'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { fetchAuthed, loadAuthedGet, mutateAuthed } from './private-ui'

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

export type CardDraft = {
  name: string
  currency: string
  amount: string
  openingOn: string
  effectiveOn: string
  reference: string
  reason: string
  attested: boolean
  evidenceFileId: string
  operationKey: string
}

export type CardReviewRow = { label: string; value: string }

export type CardReview = {
  cardName: string | null
  notices: string[]
  previewRows: CardReviewRow[]
  rows: CardReviewRow[]
  notes: string[]
  preconditions: { revision?: number }
}

export type CardReviewOutcome =
  | { status: 'review'; review: CardReview }
  | { status: 'error'; statusCode: number; message: string }

export const reviewCard = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; cardId?: string; csrf: string; locale: string; draft: CardDraft }) => input)
  .handler(async ({ data, context }): Promise<CardReviewOutcome> => {
    const es = data.locale === 'es'
    const t = (en: string, spanish: string) => es ? spanish : en
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.csrf || data.csrf !== context.csrfCookie) {
      return { status: 'error', statusCode: 403, message: t('Request denied.', 'Solicitud denegada.') }
    }
    const { draft, cardId } = data
    if (!draft.amount.trim() || !(cardId ? draft.effectiveOn : draft.openingOn) || !draft.reason.trim() || (!cardId && (!draft.name.trim() || !draft.currency.trim() || !draft.reference.trim() || !draft.attested))) {
      return { status: 'error', statusCode: 422, message: t('Complete the required fields and attestation.', 'Completa los campos obligatorios y la declaración.') }
    }
    const api = `${base(data.workspaceId)}${cardId ? `/${encodeURIComponent(cardId)}` : ''}`
    const fail = (status: number, message: string): CardReviewOutcome => ({ status: 'error', statusCode: status, message })
    try {
      const response = await fetchAuthed(context, { path: api, method: 'GET' })
      if (!response.ok) return fail(response.status, t('Card details are unavailable. Your draft is retained.', 'Los datos de la tarjeta no están disponibles. Se conserva el borrador.'))
      const current: CardList | CardDetail = await response.json()
      if (cardId ? !('canCorrect' in current && current.canCorrect) : !('canCreate' in current && current.canCreate)) {
        return fail(403, t('You do not have permission to save this card. Your draft is retained.', 'No tienes permiso para guardar esta tarjeta. Se conserva el borrador.'))
      }
      let evidenceName = ''
      if (!cardId && draft.evidenceFileId) {
        const file = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/files/${encodeURIComponent(draft.evidenceFileId)}`, method: 'GET' })
        const details = file.ok && z.object({ fileId: z.literal(draft.evidenceFileId), workspaceId: z.literal(data.workspaceId), name: z.string().min(1) }).safeParse(await file.json())
        if (!details || !details.success) return fail(file.ok ? 502 : file.status, t('Cannot access this file. Choose another file or remove the link.', 'No se puede acceder a este archivo. Elige otro o quita el vínculo.'))
        evidenceName = details.data.name
      }
      const rows: CardReviewRow[] = (cardId
        ? [['amount', t('Corrected opening liability', 'Deuda inicial corregida')], ['effectiveOn', t('Effective date', 'Fecha efectiva')], ['reason', t('Reason', 'Motivo')]]
        : [['name', t('Name', 'Nombre')], ['currency', t('Currency', 'Moneda')], ['amount', t('Opening liability', 'Deuda inicial')], ['openingOn', t('Effective date', 'Fecha efectiva')], ['reference', t('Support reference', 'Referencia de respaldo')], ['reason', t('Reason', 'Motivo')], ['evidenceFileId', t('Supporting file', 'Archivo de respaldo')]]
      ).map(([key, label]) => {
        const raw = key === 'name' ? draft.name : key === 'currency' ? draft.currency : key === 'amount' ? draft.amount : key === 'openingOn' ? draft.openingOn : key === 'effectiveOn' ? draft.effectiveOn : key === 'reference' ? draft.reference : key === 'reason' ? draft.reason : evidenceName
        return { label, value: raw || t('None', 'Ninguno') }
      })
      if (!cardId) {
        return {
          status: 'review',
          review: {
            cardName: null,
            notices: [],
            previewRows: [],
            rows,
            notes: [t('You attested that the opening liability is supported. A text reference does not verify the original document.', 'Declaraste que la deuda inicial tiene respaldo. Una referencia de texto no verifica el documento original.')],
            preconditions: {},
          },
        }
      }
      if (!('card' in current)) return fail(502, t('The correction preview is unavailable. Your draft is retained.', 'La vista previa de la corrección no está disponible. Se conserva el borrador.'))
      const revision = current.card.revision
      const previewResponse = await fetchAuthed(context, { path: `${api}/corrections/preview`, method: 'POST', csrf: data.csrf, body: { amount: draft.amount, locale: data.locale, effectiveOn: draft.effectiveOn, reason: draft.reason, operationKey: draft.operationKey, revision } })
      if (!previewResponse.ok) {
        const message = previewResponse.status === 409
          ? t('The card changed or a later-dated correction exists. Review the card and choose a date on or after its latest correction before retrying.', 'La tarjeta cambió o existe una corrección posterior. Revisa la tarjeta y elige una fecha igual o posterior a su última corrección antes de reintentar.')
          : previewResponse.status === 422
            ? t('Check the amount, date and required details. Your draft is retained.', 'Revisa el importe, la fecha y los datos requeridos. Se conserva el borrador.')
            : t('The correction preview is unavailable. Your draft is retained.', 'La vista previa de la corrección no está disponible. Se conserva el borrador.')
        return fail(previewResponse.status, message)
      }
      const parsed = z.object({ revision: z.number().int(), original: z.string().min(1), currentRecorded: z.string().min(1), proposedRecorded: z.string().min(1), delta: z.string().min(1), beforeEffective: z.string().min(1), afterEffective: z.string().min(1), currency: z.string().min(1), effectiveOn: z.string().min(1) }).safeParse(await previewResponse.json())
      if (!parsed.success || parsed.data.revision !== revision || parsed.data.effectiveOn !== draft.effectiveOn || parsed.data.currency !== current.card.currency) {
        return fail(502, t('The correction preview is unavailable. Your draft is retained.', 'La vista previa de la corrección no está disponible. Se conserva el borrador.'))
      }
      const preview = parsed.data
      const previewRows: CardReviewRow[] = [
        { label: t('Original opening liability', 'Deuda inicial original'), value: preview.original },
        { label: t('Recorded opening component before correction (all recorded adjustments)', 'Componente inicial registrado antes de la corrección (todos los ajustes registrados)'), value: preview.currentRecorded },
        { label: t('Recorded opening component after correction (all recorded adjustments)', 'Componente inicial registrado después de la corrección (todos los ajustes registrados)'), value: preview.proposedRecorded },
        { label: t('Compensating adjustment', 'Ajuste compensatorio'), value: preview.delta },
        { label: t('Opening component before correction on the effective date', 'Componente inicial antes de la corrección en la fecha efectiva'), value: preview.beforeEffective },
        { label: t('Opening component after correction on the effective date', 'Componente inicial después de la corrección en la fecha efectiva'), value: preview.afterEffective },
      ]
      const previous = current.corrections.length ? current.corrections.map(item => `${item.effectiveOn}: ${item.amount}`).join('; ') : t('None', 'Ninguno')
      return {
        status: 'review',
        review: {
          cardName: current.card.name,
          notices: [
            t('Recorded totals include every recorded adjustment, including future-dated adjustments; they are not the balance as of today.', 'Los totales registrados incluyen todos los ajustes registrados, incluso los de fecha futura; no son el saldo a la fecha de hoy.'),
            `${t('Previous adjustments', 'Ajustes anteriores')}: ${previous}.`,
          ],
          previewRows,
          rows,
          notes: [t('This records an adjustment effective on the selected date; the original opening liability remains unchanged.', 'Esto registra un ajuste con la fecha efectiva seleccionada; la deuda inicial original permanece sin cambios.')],
          preconditions: { revision },
        },
      }
    } catch {
      return fail(502, t('Card details are unavailable. Your draft is retained.', 'Los datos de la tarjeta no están disponibles. Se conserva el borrador.'))
    }
  })

export type SaveCardInput = {
  workspaceId: number
  cardId?: string
  csrf: string
  locale: string
  draft: CardDraft
  preconditions: { revision?: number }
}

export type CardSaveOutcome =
  | { status: 'saved'; id: string }
  | { status: 'error'; statusCode: number; message: string }
  | { status: 'unknown'; statusCode: number; message: string }

export const saveCard = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: SaveCardInput) => input)
  .handler(async ({ data, context }): Promise<CardSaveOutcome> => {
    const es = data.locale === 'es'
    const t = (en: string, spanish: string) => es ? spanish : en
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.csrf || data.csrf !== context.csrfCookie) {
      return { status: 'error', statusCode: 403, message: t('Request denied.', 'Solicitud denegada.') }
    }
    const api = `${base(data.workspaceId)}${data.cardId ? `/${encodeURIComponent(data.cardId)}` : ''}`
    const evidenceFileId = data.draft.evidenceFileId.trim()
    const body = data.cardId
      ? { amount: data.draft.amount, locale: data.locale, effectiveOn: data.draft.effectiveOn, reason: data.draft.reason, operationKey: data.draft.operationKey, revision: Number(data.preconditions.revision) }
      : { name: data.draft.name, currency: data.draft.currency, amount: data.draft.amount, locale: data.locale, openingOn: data.draft.openingOn, reference: data.draft.reference, reason: data.draft.reason, attested: data.draft.attested === true, ...(evidenceFileId ? { evidenceFileId } : {}), operationKey: data.draft.operationKey }
    const unknown = (): CardSaveOutcome => ({ status: 'unknown', statusCode: 502, message: t('The result is unknown. Retry the same request to avoid a duplicate.', 'El resultado es desconocido. Reintenta la misma solicitud para evitar duplicados.') })
    try {
      const outcome = await mutateAuthed<{ id?: string }>(
        context,
        { path: data.cardId ? `${api}/corrections` : api, csrf: data.csrf, body },
        { onUnauthorized: () => clearSessionCookies() },
      )
      if (outcome.status >= 500) return unknown()
      if (outcome.status >= 200 && outcome.status < 300) {
        const destination = data.cardId || outcome.result?.id
        return destination ? { status: 'saved', id: destination } : unknown()
      }
      const message = outcome.status === 409
        ? t('The card changed or this request conflicts. Keep your draft and review the current card before retrying.', 'La tarjeta cambió o la solicitud entra en conflicto. Conserva el borrador y revisa la tarjeta actual antes de reintentar.')
        : outcome.status === 403
          ? t('You do not have permission to save this card. Your draft is retained.', 'No tienes permiso para guardar esta tarjeta. Se conserva el borrador.')
          : outcome.status === 401
            ? t('Your session ended. Keep your draft and sign in again before retrying.', 'Tu sesión terminó. Conserva el borrador e inicia sesión antes de reintentar.')
            : t('Check the amount, date and required details. Your draft is retained.', 'Revisa el importe, la fecha y los datos requeridos. Se conserva el borrador.')
      return { status: 'error', statusCode: outcome.status, message }
    } catch {
      return unknown()
    }
  })
