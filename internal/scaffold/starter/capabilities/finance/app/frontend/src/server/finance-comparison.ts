import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { fetchAuthed, loadAuthedGet } from './private-ui'
import { clearSessionCookies } from './session'

export type ComparisonSource = {
  id: string; kind: string; name?: string; effectiveOn: string; amountMinor: string; currency?: string
  classification?: string; reference?: string; reason?: string; documentNumber?: string; corrected?: boolean
  entryId?: string; parentId?: string; sourceId?: string; accountId?: string; movementId?: string; transactionId?: string
}
export type ComparisonRow = { amountMinor: string; sources: ComparisonSource[] }
export type ComparisonCurrency = {
  currency: string; decimals: number
  recognized: { sales: ComparisonRow; fixedExpenses: ComparisonRow; variableExpenses: ComparisonRow; otherCosts: ComparisonRow; totalExpenses: ComparisonRow; operatingResult: ComparisonRow }
  cashFlow: { receipts: ComparisonRow; payments: ComparisonRow; net: ComparisonRow }
}
export type ComparisonReport = { status: 'available' | 'restricted' | 'unresolved'; period: string; start: string; end: string; currency?: string; currencies: ComparisonCurrency[]; locale: string }
type Failure = { status: 'invalid' | 'unresolved' | 'unavailable' }

export const loadComparison = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; period: string; start: string; end: string; currency: string }) => input)
  .handler(async ({ data, context }) => {
    const options = { onUnauthorized: () => clearSessionCookies() }
    const query = new URLSearchParams({ period: data.period })
    if (data.start) query.set('start', data.start)
    if (data.end) query.set('end', data.end)
    if (data.currency) query.set('currency', data.currency)
    const result = await loadAuthedGet<ComparisonReport, false, Failure>(context, {
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/comparison?${query}`,
      deniedStatuses: [403],
      mapStatus: status => status === 409 ? 'unresolved' : status === 422 || status === 400 ? 'invalid' : status >= 500 ? 'unavailable' : null,
      errorMessage: 'Unable to load comparison',
    }, options)
    if (result.status !== 'ok') return { result, currencies: [] as string[] }
    let currencies: string[] = []
    const response = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/currencies`, method: 'GET' }).catch(() => null)
    if (response?.ok) {
      const body = await response.json().catch(() => null) as { currencies?: { code?: string }[] } | null
      if (Array.isArray(body?.currencies)) currencies = body.currencies.map(item => typeof item.code === 'string' ? item.code : '').filter(code => code !== '')
    }
    if (currencies.length === 0) currencies = [...new Set(result.data.currencies.map(group => group.currency))]
    for (const code of [data.currency, result.data.currency ?? '']) {
      const upper = code.toUpperCase()
      if (upper && !currencies.includes(upper)) currencies.push(upper)
    }
    currencies.sort()
    return { result, currencies }
  })
