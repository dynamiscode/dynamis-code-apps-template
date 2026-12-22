const DUMMY_ORIGIN = 'http://report-return.invalid'

export function FinanceReportReturn({ workspaceId, reportReturn, locale }: { workspaceId: string; reportReturn?: string; locale: string }) {
  if (!reportReturn || reportReturn.length > 2048 || reportReturn.includes('\\')) return null
  for (const char of reportReturn) {
    if (char < ' ' || char === '\x7f') return null
  }
  let parsed: URL
  try {
    parsed = new URL(reportReturn, DUMMY_ORIGIN)
  } catch {
    return null
  }
  const expected = `/workspaces/${encodeURIComponent(workspaceId)}/finance/reports`
  if (parsed.origin !== DUMMY_ORIGIN || parsed.pathname !== expected) return null
  const href = `${parsed.pathname}${parsed.search}`
  return <p><a href={href}>{locale === 'es' ? 'Volver al informe' : 'Back to report'}</a></p>
}
