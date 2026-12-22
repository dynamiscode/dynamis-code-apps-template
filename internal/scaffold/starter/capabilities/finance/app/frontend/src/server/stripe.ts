import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { fetchAuthed, loadAuthedGet, publicOrigin } from './private-ui'
import { text, type FlowLocale } from './stock-shared'
import type { Receivable } from './finance-receivables'
import { receiptPath, type ReceiptContext } from './finance-receipts'

export type StripeSettings = {
  connection: { connected: boolean; accountId: string; environment: string }
  reviews: { id: number; objectType: string; objectId: string; amountMinor: number | null; currency: string; providerStatus: string; reconciliationStatus: string; reviewNote: string; eventCreated: string; stripeAccountId: string; environment: string; latestEventId: string; alreadyLinked: boolean; reconciliationRequired: boolean; linkedReceivableId: string | null }[]
  canManage: boolean
  canRead: boolean
  canReconcile: boolean
  unresolvedProviderRecords: boolean
  page: number
  hasNext: boolean
}

export type StripeReceivablesPage = { receivables: Receivable[]; canRead: boolean; page: number; hasNext: boolean }

export type StripeMutationResult = {
  status: number
  ok: boolean
  message?: string
  signedOut?: boolean
  webhookURL?: string
  events?: string[]
  retryConfirm?: boolean
}

export type StripeEvidenceDraft = {
  accountId: string
  environment: string
  objectType: string
  objectId: string
  eventId: string
  paymentIntentId: string
  evidenceReference: string
  reason: string
}

export type StripeMatchDraft = {
  receivableId: string
  amount: string
  currency: string
  collectedOn: string
  reason: string
  operationKey: string
}

export type StripeMatchPageResult =
  | { status: 200; review: StripeSettings['reviews'][number]; receivables: StripeReceivablesPage }
  | { status: number; message: string }

export type StripeMatchReview = {
  review: { objectType: string; objectId: string; stripeAccountId: string; environment: string; eventCreated: string; providerStatus: string; amountMinor: number; currency: string; reviewNote: string }
  receivable: { clientId: string; amount: string; currency: string; dueOn: string }
  draft: { amount: string; currency: string; collectedOn: string; reason: string }
  outstanding: string
  outstandingCurrency: string
  latestEventId: string
  expectedOutstandingMinor: string
  message: string
}

export type StripeMatchReviewResult =
  | { status: 200; review: StripeMatchReview }
  | { status: number; message: string }

const base = (workspaceId: number) => `/_internal/ui/v1/workspaces/${workspaceId}/stripe`
const receivablesPath = (workspaceId: number) => `/_internal/ui/v1/workspaces/${workspaceId}/finance/receivables`

const evidenceFields: (keyof StripeEvidenceDraft)[] = ['accountId', 'environment', 'objectType', 'objectId', 'eventId', 'paymentIntentId', 'evidenceReference', 'reason']

export const loadStripeSettings = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; page: number; reviewId: number; receivablePage: number }) => input)
  .handler(async ({ data, context }) => {
    const result = await loadAuthedGet<StripeSettings>(context, { path: `${base(data.workspaceId)}?page=${data.page}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load Stripe settings' }, { onUnauthorized: () => clearSessionCookies() })
    if (result.status !== 'ok') return result
    const selected = result.data.reviews.find(review => review.id === data.reviewId)
    const receivables = selected && result.data.canReconcile
      ? await loadAuthedGet<StripeReceivablesPage>(context, { path: `${receivablesPath(data.workspaceId)}?${new URLSearchParams({ asOf: '', page: String(data.receivablePage) })}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load receivables' }, { onUnauthorized: () => clearSessionCookies() }).catch(() => null)
      : null
    if (receivables?.status === 'signed-out') return receivables
    return { ...result, csrf: context.csrfCookie, receivables: receivables?.status === 'ok' && receivables.data.canRead ? receivables.data : null, operationKey: crypto.randomUUID() }
  })

export const connectStripe = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; csrf: string; environment: string; apiKey: string; webhookSecret: string; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<StripeMutationResult> => {
    const t = (en: string, es: string) => text(data.locale, en, es)
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.environment || !data.apiKey || !data.webhookSecret) {
      return { status: 422, ok: false, message: t('Failed: complete all required fields and try again.', 'Falló: completa todos los campos obligatorios e inténtalo de nuevo.') }
    }
    try {
      const response = await fetchAuthed(context, { path: base(data.workspaceId), method: 'POST', csrf: data.csrf, body: JSON.stringify({ environment: data.environment, apiKey: data.apiKey, webhookSecret: data.webhookSecret }) })
      if (response.status === 401) { clearSessionCookies(); return { status: 401, ok: false, signedOut: true } }
      if (!response.ok) {
        return {
          status: response.status, ok: false,
          message: response.status >= 500
            ? t('Outcome unknown. Review the current settings before trying again.', 'Resultado desconocido. Revisa la configuración actual antes de volver a intentarlo.')
            : t('Failed: the request was not accepted. Review your permissions and details before trying again.', 'Falló: la solicitud no fue aceptada. Revisa tus permisos y datos antes de volver a intentarlo.'),
        }
      }
      const result: { endpointToken?: unknown } = await response.json().catch(() => ({}))
      if (typeof result.endpointToken !== 'string' || !result.endpointToken) {
        return { status: 502, ok: false, message: t('Outcome unknown. Review the current connection before trying again.', 'Resultado desconocido. Revisa la conexión actual antes de volver a intentarlo.') }
      }
      return {
        status: 200, ok: true,
        message: t('Connection confirmed. Save this webhook URL now; it is not shown again here.', 'Conexión confirmada. Guarda esta URL del webhook ahora; aquí no se volverá a mostrar.'),
        webhookURL: `${context.origin ?? publicOrigin}/webhooks/stripe/${encodeURIComponent(result.endpointToken)}`,
        events: ['payment_intent.succeeded', 'refund.created', 'refund.updated', 'refund.failed', 'charge.dispute.created', 'charge.dispute.closed'],
      }
    } catch {
      return { status: 502, ok: false, message: t('Outcome unknown. Review the current settings before trying again.', 'Resultado desconocido. Revisa la configuración actual antes de volver a intentarlo.') }
    }
  })

export const disconnectStripe = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; csrf: string; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<StripeMutationResult> => {
    const t = (en: string, es: string) => text(data.locale, en, es)
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1) return { status: 400, ok: false, message: t('Failed: the request was not accepted. Review your permissions and details before trying again.', 'Falló: la solicitud no fue aceptada. Revisa tus permisos y datos antes de volver a intentarlo.') }
    try {
      const response = await fetchAuthed(context, { path: `${base(data.workspaceId)}/disconnect`, method: 'POST', csrf: data.csrf })
      if (response.status === 401) { clearSessionCookies(); return { status: 401, ok: false, signedOut: true } }
      if (!response.ok) {
        return {
          status: response.status, ok: false,
          message: response.status >= 500
            ? t('Outcome unknown. Review the current settings before trying again.', 'Resultado desconocido. Revisa la configuración actual antes de volver a intentarlo.')
            : t('Failed: the request was not accepted. Review your permissions and details before trying again.', 'Falló: la solicitud no fue aceptada. Revisa tus permisos y datos antes de volver a intentarlo.'),
        }
      }
      return { status: response.status, ok: true }
    } catch {
      return { status: 502, ok: false, message: t('Outcome unknown. Review the current settings before trying again.', 'Resultado desconocido. Revisa la configuración actual antes de volver a intentarlo.') }
    }
  })

export const reconcileStripeReview = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; csrf: string; reviewId: string; status: string; note: string; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<StripeMutationResult> => {
    const t = (en: string, es: string) => text(data.locale, en, es)
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !/^[1-9][0-9]*$/.test(data.reviewId) || !data.status) {
      return { status: 422, ok: false, message: t('Failed: complete all required fields and try again.', 'Falló: completa todos los campos obligatorios e inténtalo de nuevo.') }
    }
    try {
      const response = await fetchAuthed(context, { path: `${base(data.workspaceId)}/reviews/${encodeURIComponent(data.reviewId)}/reconcile`, method: 'POST', csrf: data.csrf, body: JSON.stringify({ status: data.status, note: data.note }) })
      if (response.status === 401) { clearSessionCookies(); return { status: 401, ok: false, signedOut: true } }
      if (!response.ok) {
        return {
          status: response.status, ok: false,
          message: response.status >= 500
            ? t('Outcome unknown. Review the current settings before trying again.', 'Resultado desconocido. Revisa la configuración actual antes de volver a intentarlo.')
            : t('Failed: the request was not accepted. Review your permissions and details before trying again.', 'Falló: la solicitud no fue aceptada. Revisa tus permisos y datos antes de volver a intentarlo.'),
        }
      }
      return { status: response.status, ok: true }
    } catch {
      return { status: 502, ok: false, message: t('Outcome unknown. Review the current settings before trying again.', 'Resultado desconocido. Revisa la configuración actual antes de volver a intentarlo.') }
    }
  })

export const reviewStripeEvidence = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; draft: StripeEvidenceDraft; operationKey: string; locale: FlowLocale }) => input)
  .handler(async ({ data }): Promise<StripeMutationResult> => {
    const t = (en: string, es: string) => text(data.locale, en, es)
    if (!data.operationKey || evidenceFields.some(name => !data.draft[name].trim())) {
      return { status: 422, ok: false, message: t('Complete all evidence fields.', 'Completa todos los campos de evidencia.') }
    }
    return { status: 200, ok: true, message: t('Review the evidence before confirming. This does not record a financial settlement.', 'Revisa la evidencia antes de confirmar. Esto no registra una liquidación financiera.') }
  })

export const submitStripeEvidence = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; csrf: string; draft: StripeEvidenceDraft; operationKey: string; attested: boolean; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<StripeMutationResult> => {
    const t = (en: string, es: string) => text(data.locale, en, es)
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.operationKey || evidenceFields.some(name => !data.draft[name].trim())) {
      return { status: 422, ok: false, message: t('Complete all evidence fields.', 'Completa todos los campos de evidencia.'), retryConfirm: true }
    }
    if (!data.attested) return { status: 422, ok: false, message: t('Confirm that you independently verified the evidence.', 'Confirma que verificaste la evidencia de forma independiente.'), retryConfirm: true }
    try {
      const body = { ...Object.fromEntries(evidenceFields.map(name => [name, data.draft[name]])), operationKey: data.operationKey, attested: true }
      const response = await fetchAuthed(context, { path: `${base(data.workspaceId)}/review-evidence`, method: 'POST', csrf: data.csrf, body: JSON.stringify(body) })
      if (response.status === 401) { clearSessionCookies(); return { status: 401, ok: false, signedOut: true } }
      if (!response.ok) {
        return {
          status: response.status, ok: false, retryConfirm: response.status >= 500,
          message: response.status >= 500
            ? t('Outcome unknown. Retry the same confirmation.', 'Resultado desconocido. Reintenta la misma confirmación.')
            : t('The evidence could not be accepted.', 'No se pudo aceptar la evidencia.'),
        }
      }
      return { status: response.status, ok: true, message: t('Evidence recorded. This does not record a financial settlement.', 'Evidencia registrada. Esto no registra una liquidación financiera.') }
    } catch {
      return { status: 502, ok: false, retryConfirm: true, message: t('Outcome unknown. Retry the same confirmation.', 'Resultado desconocido. Reintenta la misma confirmación.') }
    }
  })

export const loadStripeMatchPage = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; page: number; reviewId: string; receivablePage: number; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<StripeMatchPageResult> => {
    const t = (en: string, es: string) => text(data.locale, en, es)
    const page = Number.isInteger(data.page) && data.page > 0 && data.page <= 10000 ? data.page : 1
    const receivablePage = Number.isInteger(data.receivablePage) && data.receivablePage >= 1 && data.receivablePage <= 10000 ? data.receivablePage : 1
    try {
      const [reviewResponse, listResponse] = await Promise.all([
        fetchAuthed(context, { method: 'GET', path: `${base(data.workspaceId)}?page=${page}` }),
        fetchAuthed(context, { method: 'GET', path: `${receivablesPath(data.workspaceId)}?${new URLSearchParams({ asOf: '', page: String(receivablePage) })}` }),
      ])
      if (reviewResponse.status === 401 || listResponse.status === 401) clearSessionCookies()
      if (!reviewResponse.ok || !listResponse.ok) return { status: 403, message: t('The review or receivables could not be loaded. Your draft is retained.', 'No se pudo cargar la revisión o las cuentas por cobrar. Se conserva el borrador.') }
      const reviewData: StripeSettings = await reviewResponse.json()
      const list: StripeReceivablesPage = await listResponse.json()
      const review = reviewData.reviews.find(item => String(item.id) === data.reviewId)
      if (!reviewData.canRead || !reviewData.canReconcile || !list.canRead || !review || review.alreadyLinked || review.amountMinor === null || review.objectType !== 'payment_intent' || review.providerStatus !== 'succeeded') {
        return { status: 403, message: t('This review cannot be matched.', 'Esta revisión no se puede vincular.') }
      }
      return { status: 200, review, receivables: list }
    } catch {
      return { status: 502, message: t('The review or receivables could not be loaded. Your draft is retained.', 'No se pudo cargar la revisión o las cuentas por cobrar. Se conserva el borrador.') }
    }
  })

export const reviewStripeMatch = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; page: number; reviewId: string; receivablePage: number; draft: StripeMatchDraft; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<StripeMatchReviewResult> => {
    const { draft, locale } = data
    const t = (en: string, es: string) => text(locale, en, es)
    const page = Number.isInteger(data.page) && data.page > 0 && data.page <= 10000 ? data.page : 1
    const receivablePage = Number.isInteger(data.receivablePage) && data.receivablePage > 0 && data.receivablePage <= 10000 ? data.receivablePage : 1
    const fields = ['receivableId', 'amount', 'currency', 'collectedOn', 'reason', 'operationKey'] as const
    if (!/^[1-9][0-9]*$/.test(data.reviewId) || fields.some(field => !draft[field].trim())) {
      return { status: 422, message: t('Complete all fields before reviewing the match.', 'Completa todos los campos antes de revisar la coincidencia.') }
    }
    try {
      const [reviewResponse, receivableResponse, receiptResponse] = await Promise.all([
        fetchAuthed(context, { method: 'GET', path: `${base(data.workspaceId)}?page=${page}` }),
        fetchAuthed(context, { method: 'GET', path: `${receivablesPath(data.workspaceId)}/${encodeURIComponent(draft.receivableId)}?asOf=` }),
        fetchAuthed(context, { method: 'GET', path: `${receiptPath(data.workspaceId, draft.receivableId)}?asOf=&accountId=` }),
      ])
      if (reviewResponse.status === 401 || receivableResponse.status === 401 || receiptResponse.status === 401) clearSessionCookies()
      if (!reviewResponse.ok || !receivableResponse.ok || !receiptResponse.ok) return { status: 403, message: t('The review or receivable is unavailable. Return to the review and try again.', 'La revisión o cuenta por cobrar no está disponible. Vuelve a la revisión e inténtalo de nuevo.') }
      const reviewData: StripeSettings = await reviewResponse.json()
      const receivableData: { receivable: Receivable } = await receivableResponse.json()
      const receiptData: ReceiptContext = await receiptResponse.json()
      const review = reviewData.reviews.find(item => String(item.id) === data.reviewId)
      if (!review || !reviewData.canRead || !reviewData.canReconcile || !receivableData.receivable) return { status: 403, message: t('The review or receivable is unavailable.', 'La revisión o cuenta por cobrar no está disponible.') }
      if (review.alreadyLinked || !review.latestEventId || review.amountMinor === null || review.objectType !== 'payment_intent' || review.providerStatus !== 'succeeded') {
        return { status: 409, message: t('This record cannot be matched. Return to the review queue.', 'Este registro no se puede vincular. Vuelve a la cola de revisión.') }
      }
      if (receiptData.reconciliationRequired || receiptData.outstandingMinor === null || receiptData.outstanding === null) {
        return { status: 409, message: t('The receivable needs reconciliation before it can be matched.', 'La cuenta por cobrar requiere conciliación antes de poder vincularse.') }
      }
      const receivable = receivableData.receivable
      return {
        status: 200,
        review: {
          review: { objectType: review.objectType, objectId: review.objectId, stripeAccountId: review.stripeAccountId, environment: review.environment, eventCreated: review.eventCreated, providerStatus: review.providerStatus, amountMinor: review.amountMinor, currency: review.currency, reviewNote: review.reviewNote },
          receivable: { clientId: String(receivable.clientId), amount: receivable.amount, currency: receivable.currency, dueOn: receivable.dueOn },
          draft: { amount: draft.amount, currency: draft.currency, collectedOn: draft.collectedOn, reason: draft.reason },
          outstanding: receiptData.outstanding,
          outstandingCurrency: receiptData.currency,
          latestEventId: review.latestEventId,
          expectedOutstandingMinor: receiptData.outstandingMinor,
          message: t('Check both records and the amount before confirming. This records a provider collection, not a bank deposit.', 'Revisa ambos registros y el importe antes de confirmar. Esto registra un cobro del proveedor, no un depósito bancario.'),
        },
      }
    } catch {
      return { status: 502, message: t('The records could not be loaded. Try reviewing again.', 'No se pudieron cargar los registros. Intenta revisar de nuevo.') }
    }
  })

export const confirmStripeMatch = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; csrf: string; reviewId: string; draft: StripeMatchDraft; latestEventId: string; expectedOutstandingMinor: string; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<StripeMutationResult> => {
    const { draft, locale } = data
    const t = (en: string, es: string) => text(locale, en, es)
    const fields = ['receivableId', 'amount', 'currency', 'collectedOn', 'reason', 'operationKey'] as const
    if (!/^[1-9][0-9]*$/.test(data.reviewId) || fields.some(field => !draft[field].trim())) {
      return { status: 422, ok: false, retryConfirm: false, message: t('Complete all fields before reviewing the match.', 'Completa todos los campos antes de revisar la coincidencia.') }
    }
    if (!data.latestEventId || !data.expectedOutstandingMinor) {
      return { status: 422, ok: false, retryConfirm: false, message: t('Review the records again before confirming.', 'Revisa los registros de nuevo antes de confirmar.') }
    }
    const body = {
      receivableId: draft.receivableId, amount: draft.amount, currency: draft.currency, collectedOn: draft.collectedOn,
      reason: draft.reason, operationKey: draft.operationKey, latestEventId: data.latestEventId, expectedOutstandingMinor: data.expectedOutstandingMinor,
    }
    try {
      const response = await fetchAuthed(context, { path: `${base(data.workspaceId)}/reviews/${encodeURIComponent(data.reviewId)}/match`, method: 'POST', csrf: data.csrf, body: JSON.stringify(body) })
      if (response.status === 401) { clearSessionCookies(); return { status: 401, ok: false, signedOut: true } }
      if (!response.ok) {
        return {
          status: response.status, ok: false, retryConfirm: response.status >= 500,
          message: response.status >= 500
            ? t('The outcome is unknown. Retry this same confirmation to avoid duplicates.', 'Se desconoce el resultado. Reintenta esta misma confirmación para evitar duplicados.')
            : t('The match was not accepted. Check the details and permissions, then review again.', 'No se aceptó la coincidencia. Comprueba los datos y permisos y vuelve a revisar.'),
        }
      }
      return { status: response.status, ok: true }
    } catch {
      return { status: 502, ok: false, retryConfirm: true, message: t('The outcome is unknown. Retry this same confirmation to avoid duplicates.', 'Se desconoce el resultado. Reintenta esta misma confirmación para evitar duplicados.') }
    }
  })
