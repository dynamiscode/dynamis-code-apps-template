import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader } from '@tanstack/react-start/server'
import { sessionMiddleware } from './middleware'
import { clearSessionOn401, loadAuthedGet, privateUIFetch, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type ReportColumn = { key: string; kind: 'text' | 'identifier' | 'number' | 'date' }
export type ReportData = {
  report: string
  title: string
  scope: string
  role: string
  generatedAt: string
  columns: ReportColumn[]
  rows: string[][]
  totalRows: number
  locale: string
}
type Failure = { status: 'denied' | 'invalid' | 'conflict' | 'unavailable' }

export const loadFinanceReport = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; report: string; query: string }) => input)
  .handler(async ({ data, context }) => loadAuthedGet<ReportData, false, Failure>(context, {
    path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/reports/${encodeURIComponent(data.report)}${data.query ? `?${data.query}` : ''}`,
    deniedStatuses: [403, 404],
    mapStatus: status => status === 422 || status === 400 ? 'invalid' : status === 409 ? 'conflict' : status >= 500 ? 'unavailable' : null,
    errorMessage: 'Unable to load report',
  }, { onUnauthorized: () => clearSessionCookies() }))

export const fetchFinanceReportDownload = createServerOnlyFn(async (workspaceId: number, report: string, query: string): Promise<Response> => {
  const response = await privateUIFetch({
    path: `/_internal/ui/v1/workspaces/${workspaceId}/finance/reports/${encodeURIComponent(report)}/export${query ? `?${query}` : ''}`,
    method: 'GET',
    session: getCookies()[sessionCookieName],
    requestId: getRequestHeader('x-request-id'),
  })
  clearSessionOn401(response, clearSessionCookies)
  return response
})
