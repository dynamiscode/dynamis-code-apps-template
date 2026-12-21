import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { loadAuthedGet } from './private-ui'
import { clearSessionCookies } from './session'

export type ObligationLaterPayment = { effectiveOn: string; amountMinor: string; kind: string }
export type ObligationBill = { id: string; supplierName: string; documentNumber: string; effectiveOn: string; dueOn: string; amountMinor: string; status: string; settledAfterCutoff: boolean; settledOn?: string; laterPayments: ObligationLaterPayment[] }
export type ObligationBillGroup = { currency: string; decimals: number; amountMinor: string; items: ObligationBill[] }
export type ObligationCard = { id: string; name: string; effectiveOn: string; amountMinor: string; status: string; laterPayments: ObligationLaterPayment[] }
export type ObligationCardGroup = { currency: string; decimals: number; amountMinor: string; items: ObligationCard[] }
export type ObligationLoan = { id: string; counterparty: string; effectiveOn: string; amountMinor: string; status: string; laterPayments: ObligationLaterPayment[] }
export type ObligationLoanGroup = { currency: string; decimals: number; amountMinor: string; items: ObligationLoan[] }
export type ObligationUpcoming = { kind: string; sourceId: string; installmentId?: string; name: string; documentNumber?: string; reference?: string; dueOn: string; scheduledMinor: string; principalMinor: string }
export type ObligationUpcomingGroup = { currency: string; decimals: number; scheduledMinor: string; items: ObligationUpcoming[] }
export type ObligationsReport = { status: 'available' | 'restricted' | 'unresolved'; cutoff: string; upcomingThrough: string; locale: string; supplierBills: ObligationBillGroup[]; cardDebt: ObligationCardGroup[]; loans: ObligationLoanGroup[]; upcoming: ObligationUpcomingGroup[] }
type Failure = { status: 'unresolved' | 'invalid' | 'unavailable' }

export const loadObligations = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; cutoff: string }) => input)
  .handler(async ({ data, context }) => loadAuthedGet<ObligationsReport, false, Failure>(context, {
    path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/obligations?${new URLSearchParams({ cutoff: data.cutoff })}`,
    deniedStatuses: [403],
    mapStatus: status => status === 409 ? 'unresolved' : status === 422 ? 'invalid' : status >= 500 ? 'unavailable' : null,
    errorMessage: 'Unable to load obligations',
  }, { onUnauthorized: () => clearSessionCookies() }))
