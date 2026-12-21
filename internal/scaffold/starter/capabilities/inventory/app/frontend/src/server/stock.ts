import { createServerFn } from '@tanstack/react-start'
import { fetchAuthed, mutateAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { validDate } from './stock-shared'
import type { CurrencySettingsContext, ExpenseCategoriesContext, MutationOutcome } from './private-ui-types'

export type StockView = {
  canEnable: boolean
  canAdjust: boolean
  canConsume?: boolean
  consumptionHistory?: {
    consumptions: { id: number; movementId: number; correctionOf?: number; quantity: number; effectiveOn: string; reason: string; categoryId: string; classification: string; amounts: { currency: string; amountMinor: string }[] }[]
    categories: { id: string; name: string }[]
    currencies: { code: string; decimals: number }[]
  }
  uncostedQuantity?: number
  saleHistory?: { canSell: boolean; canCorrect: boolean; canReceipt?: boolean; sales: { id: string; movementId: string; correctionOf: string; quantity: number; agreedPriceMinor: string; saleValueMinor?: string; totalMinor?: string; marginMinor?: string | null; costAmounts?: { currency: string; currencyDecimals?: number; amountMinor: string }[]; currency: string; currencyDecimals: number; effectiveOn: string; reason: string; supportReference?: string; hasReceipt?: boolean; receipt?: { id: string; accountId: string; accountName: string; directId: string; movementId: string; transactionId: string; amountMinor: string; currency: string; currencyDecimals: number; effectiveOn: string; paymentMethod: string; supportReference: string; correctionOf: string } | null }[] }
  canPurchase: boolean
  canReadPurchases: boolean
  purchases: { id: string; quantity: number; unitCostMinor: string; currency: string; currencyDecimals: number; effectiveOn: string; supplierId: string; supplierName: string; reference: string; payableId: string; accountId: string; accountMovementId: string }[]
  stock: { unit: string; quantity: number; threshold: number | null; revision: number } | null
  movements: { id: number; quantity: number; effectiveOn: string; reason: string; createdAt: string }[]
}

export const loadStock = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string }) => input)
  .handler(async ({ data, context }): Promise<StockView | null> => {
    const response = await fetchAuthed(context, {
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/catalog/${encodeURIComponent(data.entryId)}/stock`, method: 'GET',
    })
    if (response.status === 403 || response.status === 404) return null
    if (!response.ok) throw new Error('Unable to load stock')
    const view: StockView = await response.json()
    if (view.stock && view.canAdjust) {
      const costs = await fetchAuthed(context, {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/catalog/${encodeURIComponent(data.entryId)}/stock/cost-lots`, method: 'GET',
      }).catch(() => null)
      if (costs?.ok) {
        const result: unknown = await costs.json().catch(() => null)
        if (result && typeof result === 'object' && 'uncostedQuantity' in result && typeof result.uncostedQuantity === 'number' && Number.isSafeInteger(result.uncostedQuantity) && result.uncostedQuantity >= 0) view.uncostedQuantity = result.uncostedQuantity
      }
    }
    if (view.stock) {
      const history = await fetchAuthed(context, {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/catalog/${encodeURIComponent(data.entryId)}/stock/consumptions`, method: 'GET',
      }).catch(() => null)
      if (history?.ok) {
        const result: { consumptions: NonNullable<StockView['consumptionHistory']>['consumptions'] } | null = await history.json().catch(() => null)
        if (result && Array.isArray(result.consumptions)) {
          const [categoryResponse, currencyResponse] = result.consumptions.length ? await Promise.all([
            fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/transactions/categories`, method: 'GET' }).catch(() => null),
            fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/currencies`, method: 'GET' }).catch(() => null),
          ]) : [null, null]
          const categories: ExpenseCategoriesContext | null = categoryResponse?.ok ? await categoryResponse.json().catch(() => null) : null
          const currencies: CurrencySettingsContext | null = currencyResponse?.ok ? await currencyResponse.json().catch(() => null) : null
          view.consumptionHistory = {
            consumptions: result.consumptions,
            categories: categories?.canRead ? categories.categories : [],
            currencies: currencies?.canRead ? currencies.currencies : [],
          }
        }
      }
    }
    if (view.stock) {
      const sales = await fetchAuthed(context, {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/catalog/${encodeURIComponent(data.entryId)}/sales`, method: 'GET',
      }).catch(() => null)
      if (sales?.ok) view.saleHistory = await sales.json()
    }
    return view
  })

export const enableStock = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; csrf: string; unit: string; quantity: number; threshold: number | null; effectiveOn: string; operationKey: string }) => input)
  .handler(async ({ data, context }): Promise<MutationOutcome<{ revision?: number }>> => {
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.entryId || !data.unit.trim() || !Number.isSafeInteger(data.quantity) || data.quantity < 0
      || (data.threshold !== null && (!Number.isSafeInteger(data.threshold) || data.threshold < 0)) || !validDate(data.effectiveOn) || !data.operationKey) {
      return { status: 422, result: null, problem: null }
    }
    try {
      return await mutateAuthed<{ revision?: number }>(context, {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/catalog/${encodeURIComponent(data.entryId)}/stock/enable`,
        csrf: data.csrf,
        body: { unit: data.unit, quantity: data.quantity, threshold: data.threshold, effectiveOn: data.effectiveOn, operationKey: data.operationKey },
      }, { onUnauthorized: () => clearSessionCookies() })
    } catch {
      return { status: 503, result: null, problem: null }
    }
  })

export type StockAdjustmentReview =
  | { status: 200; review: { current: number; unit: string; quantity: number; resulting: number; effectiveOn: string; reason: string; revision: number } }
  | { status: number }

export const reviewStockAdjustment = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; quantity: number; effectiveOn: string; reason: string }) => input)
  .handler(async ({ data, context }): Promise<StockAdjustmentReview> => {
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.entryId || !Number.isSafeInteger(data.quantity) || data.quantity === 0 || !validDate(data.effectiveOn) || !data.reason.trim()) {
      return { status: 422 }
    }
    try {
      const response = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/catalog/${encodeURIComponent(data.entryId)}/stock`, method: 'GET' })
      if (response.status === 401) { clearSessionCookies(); return { status: 401 } }
      if (!response.ok) return { status: response.status === 403 ? 403 : 503 }
      const view: StockView = await response.json()
      if (!view.canAdjust || !view.stock) return { status: 403 }
      const resulting = view.stock.quantity + data.quantity
      if (!Number.isSafeInteger(resulting) || resulting < 0) return { status: 422 }
      return { status: 200, review: { current: view.stock.quantity, unit: view.stock.unit, quantity: data.quantity, resulting, effectiveOn: data.effectiveOn, reason: data.reason, revision: view.stock.revision } }
    } catch {
      return { status: 503 }
    }
  })

export const adjustStock = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; csrf: string; quantity: number; effectiveOn: string; reason: string; expectedRevision: number; operationKey: string }) => input)
  .handler(async ({ data, context }): Promise<MutationOutcome<{ revision?: number }>> => {
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.entryId || !Number.isSafeInteger(data.quantity) || data.quantity === 0
      || !validDate(data.effectiveOn) || !data.reason.trim() || !Number.isSafeInteger(data.expectedRevision) || data.expectedRevision < 0 || !data.operationKey) {
      return { status: 422, result: null, problem: null }
    }
    try {
      return await mutateAuthed<{ revision?: number }>(context, {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/catalog/${encodeURIComponent(data.entryId)}/stock/adjustments`,
        csrf: data.csrf,
        body: { quantity: data.quantity, effectiveOn: data.effectiveOn, reason: data.reason, operationKey: data.operationKey, expectedRevision: data.expectedRevision },
      }, { onUnauthorized: () => clearSessionCookies() })
    } catch {
      return { status: 503, result: null, problem: null }
    }
  })
