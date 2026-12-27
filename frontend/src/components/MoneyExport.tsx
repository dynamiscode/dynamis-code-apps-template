import { useState } from 'react'
import { Download } from 'lucide-react'
import { loadWorkspaceTransactions } from '../server/workspace-transactions'
import { loadFinancialPosition } from '../server/finance-position'
import { transactionPages, moneySheets } from '../lib/money-workbook'

export function MoneyExport({
  workspaceId,
  es,
  includeBalances,
  range,
}: {
  workspaceId: number
  es: boolean
  includeBalances: boolean
  range: { from?: string; to?: string }
}) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function download() {
    if (busy) return
    setBusy(true)
    setError('')
    try {
      const data = await transactionPages(workspaceId, async (page) => {
        const result = await loadWorkspaceTransactions({
          data: { workspaceId, ...range, page, limit: 100, sort: 'date', order: 'desc' },
        })
        if (result.status !== 'ok') throw Error('access')
        return result.transactions
      })
      const position = includeBalances ? await loadFinancialPosition({ data: { workspaceId, asOf: '' } }) : null
      if (position && position.status !== 'ok') throw Error('position')
      const balances = position?.data.currencies
        .filter((c) => c.accounts.sources.length)
        .map((c) => ({ currency: c.currency, amount: c.accounts.amount }))
      const { default: write } = await import('write-excel-file/browser')
      await write(moneySheets(data, es, balances, range, position?.data.asOf)).toFile('dinero-' + data.today + '.xlsx')
    } catch (reason) {
      setError(
        reason instanceof RangeError && reason.message === 'limit'
          ? es
            ? 'El historial supera los 10 000 movimientos. Usa los filtros de Informes.'
            : 'Over 10,000 transactions. Use report filters.'
          : es
            ? 'No pudimos confirmar todos los datos. Actualiza e inténtalo de nuevo.'
            : 'Unable to verify all records. Refresh and try again.',
      )
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="text-sm">
      <button
        type="button"
        disabled={busy}
        onClick={download}
        className="flex min-h-11 items-center gap-2 rounded-md border border-border px-3 font-medium hover:bg-muted"
      >
        <Download size={16} aria-hidden="true" />
        {busy ? (es ? 'Preparando…' : 'Preparing…') : es ? 'Exportar a Excel' : 'Export to Excel'}
      </button>
      {error && <p role="alert">{error}</p>}
    </div>
  )
}
