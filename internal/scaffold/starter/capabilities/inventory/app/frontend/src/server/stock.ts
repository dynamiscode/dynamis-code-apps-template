import { createServerFn } from '@tanstack/react-start'
import { fetchAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'

export type StockView = {
  canEnable: boolean
  canAdjust: boolean
  canConsume?: boolean
  uncostedQuantity?: number
  saleHistory?: { canSell: boolean; canCorrect: boolean; sales: { id: string; movementId: string; correctionOf: string; quantity: number; agreedPriceMinor: string; currency: string; currencyDecimals: number; effectiveOn: string; reason: string }[] }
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
      const sales = await fetchAuthed(context, {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/catalog/${encodeURIComponent(data.entryId)}/sales`, method: 'GET',
      }).catch(() => null)
      if (sales?.ok) view.saleHistory = await sales.json()
    }
    return view
  })
