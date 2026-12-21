import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { loadAuthedGet } from './private-ui'
import { clearSessionCookies } from './session'

type Source = { id: string; name: string; date?: string; documentNumber?: string; amount: string; direction?: string }
type PositionRow = { amount: string; sources: Source[] }
type ExpenseAmounts = { registeredMinor: string; paidMinor: string; outstandingMinor: string }
type ExpenseGroup = ExpenseAmounts & { classification: 'fixed' | 'variable'; sources: (ExpenseAmounts & { id: string; name: string; documentNumber: string; sourceType?: string; settlementId?: string; catalogEntryId?: string })[] }
export type PositionReport = { asOf: string; locale: string; currencies: { currency: string; decimals?: number; accounts: PositionRow; receivables: PositionRow; payables: PositionRow; cards: PositionRow; debts: PositionRow; expenses?: ExpenseGroup[]; cardExpenses?: { id: string; cardId: string; cardName: string; categoryId: string; categoryName: string; classification: 'fixed' | 'variable'; adjustmentType: 'interest' | 'fee'; effectiveOn: string; amountMinor: string }[] }[] }
type Failure = { status: 'unresolved' | 'invalid' | 'unavailable' }

export const loadFinancialPosition = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; asOf: string }) => input)
  .handler(async ({ data, context }) => loadAuthedGet<PositionReport, false, Failure>(context, {
    path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/position?${new URLSearchParams({ asOf: data.asOf })}`,
    deniedStatuses: [403],
    mapStatus: status => status === 409 ? 'unresolved' : status === 422 ? 'invalid' : status >= 500 ? 'unavailable' : null,
    errorMessage: 'Unable to load financial position',
  }, { onUnauthorized: () => clearSessionCookies() }))
