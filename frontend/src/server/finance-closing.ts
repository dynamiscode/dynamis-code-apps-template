import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { loadAuthedGet } from './private-ui'
import { clearSessionCookies } from './session'
import type { operations } from './private-ui-schema'

type ClosingChoices = Extract<operations['getFinanceClosing']['responses'][200]['content']['application/json'], { accounts: unknown }>
type ClosingAccountChoice = ClosingChoices['accounts'][number]

type Movement = { id: string; effectiveOn: string; amountMinor: string; sourceType: string; description?: string; corrected: boolean; createdAt: string }
type ClosingRow = { amountMinor: string; sources: Movement[] }
type Obligation = { amountMinor: string; sources: { id: string; name: string; date?: string; amountMinor: string; documentNumber?: string }[] }
export type ClosingReport = { account: { id: string; name: string; currency: string; openingOn: string; openingReference: string }; period: string; start: string; end: string; decimals: number; locale: string; opening: ClosingRow; receipts: ClosingRow; payments: ClosingRow; transfers: ClosingRow; closing: ClosingRow; obligations: { status: 'available' | 'restricted' | 'unresolved'; currencies: { currency: string; decimals: number; receivables: Obligation; payables: Obligation }[] } }
type Failure = { status: 'unresolved' | 'invalid' | 'unavailable' }

export const loadClosing = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; accountId: string; period: string; start: string; end: string }) => input)
  .handler(async ({ data, context }) => {
    const options = { onUnauthorized: () => clearSessionCookies() }
    const base = `/_internal/ui/v1/workspaces/${data.workspaceId}/finance`
    const accounts: ClosingAccountChoice[] = []
    let locale = 'en'
    for (const archived of [false, true]) {
      let page = 1
      for (;;) {
        const query = new URLSearchParams({ choices: '1', page: String(page), ...(archived ? { archived: '1' } : {}) })
        const list = await loadAuthedGet<ClosingChoices, false, Failure>(context, { path: `${base}/closing?${query}`, deniedStatuses: [403], mapStatus: status => status === 409 ? 'unresolved' : status >= 500 ? 'unavailable' : null, errorMessage: 'Unable to load accounts' }, options).catch(() => ({ status: 'unavailable' as const }))
        if (list.status !== 'ok') return { accounts: list, report: null }
        locale = list.data.locale
        accounts.push(...list.data.accounts)
        if (!list.data.hasNext) break
        page++
      }
    }
    const accountResult = { status: 'ok' as const, data: { accounts, locale } }
    if (!data.accountId) return { accounts: accountResult, report: null }
    const query = new URLSearchParams({ accountId: data.accountId, period: data.period, start: data.start, end: data.end })
    const report = await loadAuthedGet<ClosingReport, false, Failure>(context, { path: `${base}/closing?${query}`, deniedStatuses: [403, 404], mapStatus: status => status === 409 ? 'unresolved' : status === 422 || status === 400 ? 'invalid' : status >= 500 ? 'unavailable' : null, errorMessage: 'Unable to load cash closing' }, options).catch(() => ({ status: 'unavailable' as const }))
    return { accounts: accountResult, report }
  })
