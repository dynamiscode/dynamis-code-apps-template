import { createServerFn } from '@tanstack/react-start'
import { fetchAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import type { CurrencySettingsContext, ExpenseCategoriesContext } from './private-ui-types'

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
