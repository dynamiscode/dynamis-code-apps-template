import { receivableClientLabel } from '../../../../lib/receivable-client-label'
import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Dialog } from '../../../../components/ui/dialog'
import { useLocale } from '../../../../lib/locale'
import { loadFinanceList } from '../../../../server/finance-accounts'
import { loadCardList } from '../../../../server/finance-cards'
import { loadPayables } from '../../../../server/finance-payables'
import { loadReceivables } from '../../../../server/finance-receivables'
import { loadSupplierList } from '../../../../server/finance-suppliers'
import { InternalLink as Link } from './-internal-link'

const titles = {
  accounts: ['Accounts', 'Cuentas'],
  cards: ['Cards', 'Tarjetas'],
  receivables: ['Receivables', 'Por cobrar'],
  payables: ['Payables', 'Por pagar'],
}
type Kind = keyof typeof titles

async function loadRows(workspaceId: number, kind: Kind, es: boolean, page: number) {
  const data = { workspaceId }
  if (kind === 'accounts') {
    const result = await loadFinanceList({ data: { workspaceId, archived: false, page } })
    if (result.status !== 'ok' || !result.data.canRead) return null
    const rows = result.data.accounts.map(a => ({ id: a.id, name: a.name, note: '', amount: a.balance }))
    return { rows, hasNext: result.data.hasNext }
  }
  if (kind === 'cards') {
    const result = await loadCardList({ data })
    if (result.status !== 'ok') return null
    const rows = result.data.cards.map(c => ({ id: c.id, name: c.name, note: (es ? 'Deuda al ' : 'Debt as of ') + c.liabilityAsOf, amount: c.currentLiability + ' ' + c.currency }))
    return { rows, hasNext: false }
  }
  if (kind === 'receivables') {
    const result = await loadReceivables({ data: { workspaceId, page, asOf: '' } })
    if (result.status !== 'ok' || !result.data.canRead) return null
    const states: Record<string, string> = { partial: 'Parcial', paid: 'Pagada', open: 'Abierta', due: 'Vence hoy', overdue: 'Vencida', canceled: 'Cancelada' }
    const rows = result.data.receivables.filter(r => !['paid', 'canceled'].includes(r.status)).map(r => ({
      id: r.id, name: receivableClientLabel(r, es), amount: r.amount,
      note: [es ? states[r.status] ?? 'Por conciliar' : r.status, r.dueOn].filter(Boolean).join(' · '),
    }))
    return { rows, hasNext: result.data.hasNext }
  }
  const result = await loadPayables({ data })
  if (result.status !== 'ok') return null
  const suppliers = await loadSupplierList({ data: { workspaceId, archived: false } }).catch(() => null)
  const names = new Map(suppliers?.status === 'ok' && suppliers.data.canRead ? suppliers.data.suppliers.map(s => [s.id, s.name]) : [])
  const rows = result.data.payables.filter(b => !['paid', 'canceled'].includes(b.status))
    .sort((a,b) => a.dueOn.localeCompare(b.dueOn))
    .map(b => ({ id: b.id, name: [names.get(b.supplierId) ?? (es ? 'Factura' : 'Bill'), b.documentNumber].filter(Boolean).join(' · '),
      note: b.dueOn, amount: b.outstanding + ' ' + b.currency }))
  return { rows, hasNext: false }
}

export function MoneyList({ kind, workspaceId }: { kind: Kind; workspaceId: string }) {
  const [open, setOpen] = useState(false)
  const es = useLocale() === 'es'
  const title = titles[kind][es ? 1 : 0]
  return <>
    <button type="button" className="min-h-10 text-sm underline underline-offset-4" aria-haspopup="dialog" onClick={() => setOpen(true)}>
      {kind === 'accounts' ? (es ? 'Ver cuentas' : 'View accounts') : title}
    </button>
    {open && <Dialog open surface="panel" size="form" title={title} closeLabel={es ? 'Cerrar' : 'Close'} onClose={() => setOpen(false)}>
      <MoneyRows kind={kind} workspaceId={workspaceId} es={es} />
    </Dialog>}
  </>
}

export function MoneyRows({ kind, workspaceId, es }: { kind: Kind; workspaceId: string; es: boolean }) {
  const base = '/workspaces/' + encodeURIComponent(workspaceId) + '/finance/' + kind
  const [page, setPage] = useState(1)
  const query = useQuery({
    queryKey: ['money-list', workspaceId, kind, es, page],
    queryFn: () => loadRows(Number(workspaceId), kind, es, page),
    retry: false, gcTime: 0, staleTime: 0,
  })
  return <div className="space-y-4">
    {query.isPending ? <p role="status">{es ? 'Cargando…' : 'Loading…'}</p>
      : !query.data || query.isError ? <p role="alert">{es ? 'Lista no disponible.' : 'List unavailable.'}{' '}
      <button type="button" className="min-h-11 underline" disabled={query.isFetching} onClick={() => void query.refetch()}>
        {es ? 'Reintentar' : 'Retry'}
      </button></p>
      : !query.data.rows.length ? <p>{kind === 'receivables'
        ? (es ? 'No hay cobros pendientes en esta página.' : 'No pending collections on this page.')
        : (es ? 'Sin registros para mostrar.' : 'No records to show.')}</p>
      : <>
        {kind === 'receivables' && <p className="text-sm">{es ? 'Importe original de cada documento' : 'Original document amounts'}</p>}
        {kind === 'accounts' && <p className="text-sm">{es ? 'Cuentas activas' : 'Active accounts'}</p>}
        <ul>{query.data.rows.map(row => <li key={row.id} className="even:bg-muted/50">
          <Link href={base + '/' + encodeURIComponent(row.id)} className="flex flex-wrap items-center justify-between gap-2 p-3 hover:underline">
            <span className="min-w-0 break-words">{row.name}<small className="block text-muted-foreground">{row.note}</small></span>
            <strong className="ml-auto tabular-nums">{row.amount}</strong>
          </Link>
        </li>)}</ul>
      </>}
    {(page > 1 || query.data?.hasNext) && <div className="flex items-center gap-3">
      <button type="button" className="min-h-11 underline" disabled={page === 1} onClick={() => setPage(page - 1)}>{es ? 'Anterior' : 'Previous'}</button>
      <span role="status">{es ? 'Página' : 'Page'} {page}</span>
      <button type="button" className="min-h-11 underline" disabled={!query.data?.hasNext} onClick={() => setPage(page + 1)}>{es ? 'Siguiente' : 'Next'}</button>
    </div>}
    <Link className="inline-block py-2 underline" href={base + (page > 1 ? '?page=' + page : '')}>{es ? 'Abrir lista completa' : 'Open full list'}</Link>
  </div>
}
