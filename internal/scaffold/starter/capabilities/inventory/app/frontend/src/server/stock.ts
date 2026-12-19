import { createServerFn } from '@tanstack/react-start'
import { fetchAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'

export type StockView = {
  canEnable: boolean
  canAdjust: boolean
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
    return response.json() as Promise<StockView>
  })
