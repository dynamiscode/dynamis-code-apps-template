import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type {
  ClientsContext,
  EngagementsContext,
  FilesListContext,
  PostSelectView,
  TransactionsContext,
  WorkspaceHome,
  WorkspaceSchedulingContext,
} from './private-ui-types'
import { loadAuthedGet, type PrivateUIContext } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

// Additive dashboard extras (null = unknown/unavailable): the home payload
// itself carries no client/engagement totals, file count, money totals, or
// upcoming booking, so the handler fetches them from the existing list
// endpoints. Null never reads as zero and never a fabricated number.
//  - fileCount: FilesListContext.total at limit=1.
//  - moneyMonth: TransactionsContext.summary is server-aggregated
//    (GROUP BY currency/direction over the same from/to filter), so a
//    current-month fetch is bounded by currency count, not entry count.
//    Net is in-minus-out for the workspace default currency; when the
//    default has no rows but exactly one currency does, that currency is
//    used; multiple currencies without a default row stay null (unknown).
//  - nextBooking: earliest 'booked' booking at/after now in the workspace
//    time zone (startInput is wall-clock "YYYY-MM-DDTHH:MM" in that zone,
//    so now is formatted into the same zone and string-compared).
export type WorkspaceHomeMoneyMonth = {
  netMinor: number
  currency: string
  decimals: number | null
}

export type WorkspaceHomeNextBooking = {
  title: string
  startInput: string
  endLabel: string
  resourceName: string
  engagementLabel?: string
}

export type WorkspaceHomeExtras = {
  fileCount: number | null
  moneyMonth: WorkspaceHomeMoneyMonth | null
  nextBooking: WorkspaceHomeNextBooking | null
}

// Additive counts (null = unknown/unavailable): the home payload itself
// carries no client/engagement totals, so the handler fetches them from
// the existing list endpoints. Null never reads as zero.
export type WorkspaceHomeLoadResult = PostSelectView<{
  home: WorkspaceHome
  clientCount: number | null
  engagementCount: number | null
} & WorkspaceHomeExtras>

export const loadWorkspaceHome = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceHomeLoadResult> => {
    const result = await loadAuthedGet<WorkspaceHome>(
      context,
      {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/home`,
        deniedStatuses: [403],
        errorMessage: 'Unable to load workspace home',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    const totalAll = async <T extends { totalAll: number }>(path: string, deniedStatuses: number[]) => {
      try {
        const count = await loadAuthedGet<T>(
          context,
          { path, deniedStatuses, errorMessage: 'Unable to load workspace counts' },
          { onUnauthorized: () => clearSessionCookies() },
        )
        return count.status === 'ok' ? count.data.totalAll : null
      } catch {
        return null
      }
    }
    const [clientCount, engagementCount] = await Promise.all([
      totalAll<ClientsContext>(`/_internal/ui/v1/workspaces/${data.workspaceId}/clients?limit=1`, [403, 404]),
      totalAll<EngagementsContext>(`/_internal/ui/v1/workspaces/${data.workspaceId}/engagements`, [403, 404]),
    ])
    const extras = await loadDashboardExtras(context, data.workspaceId)
    return { status: 'ok', home: result.data, clientCount, engagementCount, ...extras }
  })

// Current-month bounds (UTC calendar month) for the money summary fetch.
function currentMonthBounds(now = new Date()): { from: string; to: string } {
  const year = now.getUTCFullYear()
  const month = now.getUTCMonth()
  const mm = String(month + 1).padStart(2, '0')
  const lastDay = String(new Date(Date.UTC(year, month + 1, 0)).getUTCDate()).padStart(2, '0')
  return { from: `${year}-${mm}-01`, to: `${year}-${mm}-${lastDay}` }
}

// Wall-clock "YYYY-MM-DDTHH:MM" for `date` in `timeZone`, matching the
// scheduling startInput format so the two string-compare correctly.
function wallClock(timeZone: string, date = new Date()): string {
  const parts = new Intl.DateTimeFormat('en', {
    timeZone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(date)
  const part = (type: string) => parts.find((p) => p.type === type)?.value ?? ''
  return `${part('year')}-${part('month')}-${part('day')}T${part('hour')}:${part('minute')}`
}

async function loadDashboardExtras(
  context: PrivateUIContext,
  workspaceId: number,
): Promise<WorkspaceHomeExtras> {
  const get = async <T,>(path: string): Promise<T | null> => {
    try {
      const res = await loadAuthedGet<T>(
        context,
        { path, deniedStatuses: [403, 404], errorMessage: 'Unable to load workspace home extras' },
        { onUnauthorized: () => clearSessionCookies() },
      )
      return res.status === 'ok' ? res.data : null
    } catch {
      return null
    }
  }
  const moneyMonth = async (): Promise<WorkspaceHomeMoneyMonth | null> => {
    const { from, to } = currentMonthBounds()
    const ctx = await get<TransactionsContext>(
      `/_internal/ui/v1/workspaces/${workspaceId}/transactions?from=${from}&to=${to}&limit=1`,
    )
    const rows = ctx?.summary ?? []
    if (!ctx || rows.length === 0) return null
    const currencies = [...new Set(rows.map((row) => row.currency))]
    const currency = currencies.includes(ctx.defaultCurrency)
      ? ctx.defaultCurrency
      : currencies.length === 1
        ? currencies[0]!
        : null
    if (!currency) return null
    let netMinor = 0
    for (const row of rows) {
      if (row.currency !== currency) continue
      if (row.direction === 'in') netMinor += row.amountMinor
      else if (row.direction === 'out') netMinor -= row.amountMinor
    }
    const decimals = ctx.currencies.find((c) => c.code === currency)?.decimals ?? null
    return { netMinor, currency, decimals }
  }
  const nextBooking = async (): Promise<WorkspaceHomeNextBooking | null> => {
    const ctx = await get<WorkspaceSchedulingContext>(
      `/_internal/ui/v1/workspaces/${workspaceId}/scheduling`,
    )
    if (!ctx || !ctx.schedulingEnabled || !ctx.canReadBookings) return null
    let nowWall: string
    try {
      nowWall = wallClock(ctx.timeZone)
    } catch {
      return null
    }
    let best: WorkspaceHomeNextBooking | null = null
    for (const resource of ctx.resources) {
      for (const booking of resource.bookings) {
        if (booking.status !== 'booked') continue
        if (booking.startInput < nowWall) continue
        if (best && booking.startInput >= best.startInput) continue
        best = {
          title: booking.entryName,
          startInput: booking.startInput,
          endLabel: booking.endLabel,
          resourceName: resource.name,
          ...(booking.engagementLabel ? { engagementLabel: booking.engagementLabel } : {}),
        }
      }
    }
    return best
  }
  const [files, money, booking] = await Promise.all([
    get<FilesListContext>(`/_internal/ui/v1/workspaces/${workspaceId}/files?limit=1`),
    moneyMonth(),
    nextBooking(),
  ])
  return { fileCount: files?.total ?? null, moneyMonth: money, nextBooking: booking }
}

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no WorkspaceHome exists.
export type WorkspaceHomeView = PostSelectView<{
  home: WorkspaceHome
  clientCount: number | null
  engagementCount: number | null
} & WorkspaceHomeExtras>

// QUERY-07/10/14/17: shared key+fn for loader prefetch and component
// suspense read. Server identity is workspaceId only (loader input has no
// filters/page); key holds no session/CSRF/token values.
export function workspaceHomeOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-home', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceHome({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceHomeView =>
      result.status === 'ok'
        ? {
            status: 'ok',
            home: result.home,
            clientCount: result.clientCount,
            engagementCount: result.engagementCount,
            fileCount: result.fileCount,
            moneyMonth: result.moneyMonth,
            nextBooking: result.nextBooking,
          }
        : result,
  })
}
