import { createFileRoute } from '@tanstack/react-router'
import { fetchFinanceReportDownload } from '../../../../server/finance-reports'

const REPORT_IDS = new Set(['payments', 'expenses', 'upcoming-obligations', 'supplier-bills', 'ledger-movements', 'cash-closing', 'current-inventory'])

export const Route = createFileRoute('/workspaces/$workspaceId/finance/reports_/download')({
  server: {
    handlers: {
      GET: async ({ params, request }) => {
        const workspaceId = Number(params.workspaceId)
        if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) {
          return new Response(null, { status: 400, headers: { 'Cache-Control': 'no-store' } })
        }
        const url = new URL(request.url)
        const report = url.searchParams.get('report') ?? 'payments'
        if (!REPORT_IDS.has(report)) return new Response(null, { status: 400, headers: { 'Cache-Control': 'no-store' } })
        const query = new URLSearchParams(url.searchParams)
        query.delete('report')
        query.delete('page')
        query.delete('exportError')
        const response = await fetchFinanceReportDownload(workspaceId, report, query.toString()).catch(() => new Response(null, { status: 503 }))
        if (response.ok && response.headers.get('content-type')?.split(';')[0] === 'text/csv') {
          const headers = new Headers({ 'Cache-Control': 'private, no-store' })
          for (const name of ['content-type', 'content-disposition', 'content-length', 'x-content-type-options', 'x-report-role', 'x-report-report']) {
            const value = response.headers.get(name)
            if (value) headers.set(name, value)
          }
          return new Response(response.body, { status: response.status, headers })
        }
        if (request.headers.get('sec-fetch-dest') === 'document') {
          let failure = response.status === 401 ? 'signed-out' : response.status === 403 || response.status === 404 ? 'denied' : response.status === 422 || response.status === 400 ? 'invalid' : response.status >= 500 ? 'unavailable' : 'unresolved'
          if (response.status === 409) {
            const problem = await response.clone().json().catch(() => null) as { code?: string } | null
            failure = problem?.code === 'report-limit' ? 'limit' : problem?.code === 'report-unresolved' ? 'unresolved' : 'conflict'
          }
          const back = new URLSearchParams(url.searchParams)
          back.set('report', report)
          back.set('exportError', failure)
          return new Response(null, { status: 303, headers: { Location: `/workspaces/${workspaceId}/finance/reports?${back}`, 'Cache-Control': 'no-store' } })
        }
        return new Response(null, { status: response.ok ? 502 : response.status, headers: { 'Cache-Control': 'no-store' } })
      },
    },
  },
})
