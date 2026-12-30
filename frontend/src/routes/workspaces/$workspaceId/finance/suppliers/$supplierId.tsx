import { useLocale } from '../../../../../lib/locale'
import { useQuery } from '@tanstack/react-query'
import { loadWorkspaceClients } from '../../../../../server/clients'
import { useEffect, useRef, useState, type FormEvent, type RefObject } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { z } from 'zod'
import { saveSupplier, loadSupplierDetail } from '../../../../../server/finance-suppliers'
import { loadDebts, loadDebt } from '../../../../../server/finance-debts'
import { loadPayables } from '../../../../../server/finance-payables'
import { throwSignedOut, goToLogin } from '../../../../../lib/auth-redirects'
import { Button } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { controlClass, focusRingClass } from '../../../../../components/ui/class-names'
import { InternalLink as Link } from '../-internal-link'

const flag = z.union([z.string(), z.number()]).transform(String).optional().catch(undefined)
export const Route = createFileRoute('/workspaces/$workspaceId/finance/suppliers/$supplierId')({
  validateSearch: z.object({ archived: flag, saved: flag }),
  staleTime: 0,
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadSupplierDetail({ data: { workspaceId, supplierId: params.supplierId } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/suppliers/${encodeURIComponent(params.supplierId)}` })
    if (result.status !== 'ok') return result
    let debtHistory = null
    try {
      const debts = await loadDebts({ data: { workspaceId } })
      if (debts.status === 'ok' && debts.data.canRead) {
        const related = debts.data.debts.filter(debt => debt.supplierId === params.supplierId)
        const details = await Promise.all(related.map(debt => loadDebt({ data: { workspaceId, id: String(debt.id) } })))
        if (!details.some(detail => detail.status !== 'ok')) debtHistory = details.flatMap(detail => detail.status === 'ok' ? [detail.data] : [])
      }
    } catch { debtHistory = null }
    const bills = await loadPayables({ data: { workspaceId } }).catch(() => null)
    return { ...result, debtHistory, bills: bills?.status === 'ok' ? bills.data.payables.filter(item => item.supplierId === params.supplierId) : null }
  },
  component: SupplierPage,
})
type SaveFailure = { kind: 'error' | 'unknown'; message: string; allowRetry: boolean }
function SupplierSaveError({ failure, errorRef, es }: { failure: SaveFailure | null; errorRef: RefObject<HTMLDivElement | null>; es: boolean }) {
  if (!failure) return null
  return <div ref={errorRef} tabIndex={-1} role="alert" id="supplier-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">
    {failure.kind === 'unknown' && <p className="font-medium">{es ? 'Resultado del proveedor desconocido' : 'Supplier result unknown'}</p>}
    <p>{failure.message}</p>
  </div>
}
function LinkClientForm({ workspaceId, supplierId, revision, archived, csrf, locale }: { workspaceId: string; supplierId: string; revision: number; archived: boolean; csrf: string; locale: 'en' | 'es' }) {
  const navigate = useNavigate()
  const es = locale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const [clientId, setClientId] = useState('')
  const [q, setQuery] = useState('')
  const [page, setPage] = useState(1)
  const clients = useQuery({
    queryKey: ['supplier-clients', workspaceId, supplierId, q, page],
    enabled: Boolean(q.trim()),
    gcTime: 0,
    retry: false,
    queryFn: async () => {
      const result = await loadWorkspaceClients({ data: { workspaceId: Number(workspaceId), q, page } })
      return result.status === 'ok' ? result.clients : null
    },
  })
  const list = clients.data
  const selected = list?.clients.find(client => client.id === clientId)
  const [failure, setFailure] = useState<SaveFailure | null>(null)
  const [busy, setBusy] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (failure) errorRef.current?.focus() }, [failure])
  const submit = async (event: FormEvent) => {
    event.preventDefault()
    if (!selected || busy || (failure && !failure.allowRetry)) return
    setFailure(null); setBusy(true)
    try {
      const outcome = await saveSupplier({ data: { workspaceId: Number(workspaceId), supplierId, csrf, locale, returnArchived: archived, action: 'link', revision, clientId } })
      if (outcome.status === 'saved') {
        setFailure(null)
        void navigate({ to: '/workspaces/$workspaceId/finance/suppliers/$supplierId', params: { workspaceId, supplierId }, search: { saved: '1', ...(outcome.archived ? { archived: '1' } : {}) } })
      } else if (outcome.status === 'error' || outcome.status === 'unknown') {
        setFailure({ kind: outcome.status, message: outcome.message, allowRetry: outcome.status === 'error' && outcome.allowRetry })
      } else if (outcome.status === 'signed-out') {
        goToLogin(`/workspaces/${encodeURIComponent(workspaceId)}/finance/suppliers/${encodeURIComponent(supplierId)}`)
      } else {
        setFailure({ kind: 'error', message: outcome.message, allowRetry: false })
      }
    } catch {
      setFailure({ kind: 'unknown', message: t('The result is unknown. Check the supplier list before submitting again.', 'Se desconoce el resultado. Revisa la lista de proveedores antes de volver a enviar.'), allowRetry: false })
    } finally { setBusy(false) }
  }
  return <form className="space-y-3" onSubmit={event => { void submit(event) }}>
    <SupplierSaveError failure={failure} errorRef={errorRef} es={es} />
    <label className="block">{t('Find a client','Buscar cliente')}
      <Input type="search" value={q} disabled={busy} onChange={event => { setQuery(event.target.value); setPage(1); setClientId('') }} />
    </label>
    {q.trim() && (clients.isPending ? <p role="status">{t('Searching…','Buscando…')}</p> : !list ? <p role="alert">{t('Clients unavailable','Clientes no disponibles')}</p> : <>
      {!list.clients.length && <p role="status">{t('No matches','Sin coincidencias')}</p>}
      {list.clients.map(client => <label key={client.id} className="flex min-h-11 items-center gap-2 break-words">
        <input type="radio" name="clientId" disabled={busy} required checked={client.id === clientId} value={client.id} onChange={() => setClientId(client.id)} />
        {client.displayName} · {client.email || client.phone} · {client.id}
      </label>)}
      {page > 1 && <Button type="button" disabled={busy} onClick={() => { setPage(page - 1); setClientId('') }}>{t('Previous','Anterior')}</Button>}
      {page * list.limit < list.total && <Button type="button" disabled={busy} onClick={() => { setPage(page + 1); setClientId('') }}>{t('Next','Siguiente')}</Button>}
    </>)}
    <p>{t('Linking keeps balances and permissions separate.', 'El vínculo mantiene separados los saldos y los permisos.')}</p>
    {(!failure || failure.allowRetry) && <Button className="min-h-11" type="submit" disabled={busy || !selected}>{failure ? t('Try again', 'Reintentar') : es ? 'Vincular cliente' : 'Link client'}</Button>}
  </form>
}
function EditSupplierForm({ workspaceId, supplierId, supplier, revision, archived, csrf, locale }: { workspaceId: string; supplierId: string; supplier: { name: string; email: string; phone: string; notes: string; archived: boolean }; revision: number; archived: boolean; csrf: string; locale: 'en' | 'es' }) {
  const navigate = useNavigate()
  const es = locale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const [values, setValues] = useState({ name: supplier.name, email: supplier.email, phone: supplier.phone, notes: supplier.notes, archived: supplier.archived ? '1' : '0' })
  const [failure, setFailure] = useState<SaveFailure | null>(null)
  const [busy, setBusy] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (failure) errorRef.current?.focus() }, [failure])
  const submit = async (event: FormEvent) => {
    event.preventDefault()
    if (busy || (failure && !failure.allowRetry)) return
    setFailure(null); setBusy(true)
    try {
      const outcome = await saveSupplier({ data: { workspaceId: Number(workspaceId), supplierId, csrf, locale, returnArchived: archived, action: 'save', revision, name: values.name, email: values.email, phone: values.phone, notes: values.notes, archived: values.archived === '1' } })
      if (outcome.status === 'saved') {
        setFailure(null)
        void navigate({ to: '/workspaces/$workspaceId/finance/suppliers/$supplierId', params: { workspaceId, supplierId }, search: { saved: '1', ...(outcome.archived ? { archived: '1' } : {}) } })
      } else if (outcome.status === 'error' || outcome.status === 'unknown') {
        setFailure({ kind: outcome.status, message: outcome.message, allowRetry: outcome.status === 'error' && outcome.allowRetry })
      } else if (outcome.status === 'signed-out') {
        goToLogin(`/workspaces/${encodeURIComponent(workspaceId)}/finance/suppliers/${encodeURIComponent(supplierId)}`)
      } else {
        setFailure({ kind: 'error', message: outcome.message, allowRetry: false })
      }
    } catch {
      setFailure({ kind: 'unknown', message: t('The result is unknown. Check the supplier list before submitting again.', 'Se desconoce el resultado. Revisa la lista de proveedores antes de volver a enviar.'), allowRetry: false })
    } finally { setBusy(false) }
  }
  const setValue = (key: keyof typeof values, value: string) => setValues(previous => ({ ...previous, [key]: value }))
  return <form className="space-y-4" onSubmit={event => { void submit(event) }}>
    <SupplierSaveError failure={failure} errorRef={errorRef} es={es} />
    <div><label htmlFor="supplier-name">{es ? 'Nombre' : 'Name'}</label><Input id="supplier-name" name="name" maxLength={200} required aria-describedby={failure ? 'supplier-error' : undefined} value={values.name} onChange={event => setValue('name', event.target.value)} /></div>
    <div><label htmlFor="supplier-email">{es ? 'Correo electrónico' : 'Email'}</label><Input id="supplier-email" name="email" type="email" aria-describedby={failure ? 'supplier-error' : undefined} value={values.email} onChange={event => setValue('email', event.target.value)} /></div>
    <div><label htmlFor="supplier-phone">{es ? 'Teléfono' : 'Phone'}</label><Input id="supplier-phone" name="phone" type="tel" aria-describedby={failure ? 'supplier-error' : undefined} value={values.phone} onChange={event => setValue('phone', event.target.value)} /></div>
    <div><label htmlFor="supplier-notes">{es ? 'Notas' : 'Notes'}</label><textarea id="supplier-notes" name="notes" aria-describedby={failure ? 'supplier-error' : undefined} className={`min-h-24 w-full pointer-coarse:min-h-11 ${controlClass} ${focusRingClass}`} value={values.notes} onChange={event => setValue('notes', event.target.value)} /></div>
    <details className="space-y-2"><summary className="cursor-pointer py-3">{supplier.archived ? t('Reactivate supplier','Reactivar proveedor') : t('Archive supplier','Archivar proveedor')}</summary>
    <div><label htmlFor="supplier-status">{es ? 'Estado' : 'Status'}</label><select id="supplier-status" name="archived" className={`min-h-10 w-full pointer-coarse:min-h-11 ${controlClass} ${focusRingClass}`} value={values.archived} onChange={event => setValue('archived', event.target.value)}><option value="0">{es ? 'Activo' : 'Active'}</option><option value="1">{es ? 'Archivado' : 'Archived'}</option></select></div>
    <p>{t('Archived suppliers keep their bills and debts. Reactivate to use for new bills.', 'Al archivar se conservan las facturas y deudas. Reactiva para registrar nuevas facturas.')}</p></details>
    {(!failure || failure.allowRetry) && <Button className="min-h-11" type="submit" disabled={busy}>{failure ? t('Try again', 'Reintentar') : es ? 'Guardar cambios' : 'Save changes'}</Button>}
  </form>
}
function SupplierPage() {
  const locale = useLocale()
  const result = Route.useLoaderData()
  const { workspaceId, supplierId } = Route.useParams()
  const search = Route.useSearch()
  const back = `/workspaces/${encodeURIComponent(workspaceId)}/finance/suppliers${search.archived === '1' ? '?archived=1' : ''}`
  if (result.status !== 'ok') return <div><h1>Supplier unavailable</h1><p>You cannot view this supplier, or it does not exist.</p><Link href={back}>Back to suppliers</Link></div>
  const { supplier, links, canUpdate, canLink } = result.data
  const es = locale === 'es'
  const statuses: Record<string,string> = es
    ? { open: 'Abierta', due: 'Vence hoy', overdue: 'Vencida', partial: 'Pago parcial', paid: 'Pagada', canceled: 'Cancelada' }
    : { open: 'Open', due: 'Due today', overdue: 'Overdue', partial: 'Partially paid', paid: 'Paid', canceled: 'Canceled' }
  return <div className="max-w-2xl space-y-6"><Link href={back}>{es ? 'Volver a proveedores' : 'Back to suppliers'}</Link><h1 className="text-2xl font-bold">{supplier.name}</h1>
    {search.saved === '1' && <p role="status">{es ? 'Proveedor guardado.' : 'Supplier saved.'}</p>}
    <p>{supplier.archived ? (es ? 'Archivado' : 'Archived') : (es ? 'Activo' : 'Active')}</p>
    <dl className="space-y-2"><dt>{es ? 'Correo electrónico' : 'Email'}</dt><dd>{supplier.email || '—'}</dd><dt>{es ? 'Teléfono' : 'Phone'}</dt><dd>{supplier.phone || '—'}</dd><dt>{es ? 'Notas' : 'Notes'}</dt><dd className="whitespace-pre-wrap">{supplier.notes || '—'}</dd></dl>
    {result.debtHistory !== null && result.debtHistory !== undefined && <section className="space-y-3"><h2 className="text-xl font-semibold">{es ? 'Deudas vinculadas' : 'Linked debts'}</h2>{result.debtHistory.length === 0 ? <p>{es ? 'No hay deudas vinculadas.' : 'No linked debts.'}</p> : <ul className="space-y-4">{[...result.debtHistory].sort((a,b) => Number(a.debt.outstandingMinor === '0') - Number(b.debt.outstandingMinor === '0')).map(({debt, history}) => <li key={debt.id}><Link href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/debts/${debt.id}`}>{debt.direction === 'owe' ? (es ? 'Debemos' : 'We owe') : (es ? 'Nos deben' : 'Owed to us')} · {debt.outstanding} {debt.currency}</Link><p>{debt.outstandingMinor === '0' ? (es ? 'Saldada' : 'Settled') : (es ? 'Activa' : 'Active')}</p><h3>{es ? 'Pagos del principal' : 'Principal repayments'}</h3>{history.length === 0 ? <p>{es ? 'Sin pagos registrados.' : 'No repayments recorded.'}</p> : <ul>{history.map(payment => <li key={payment.id}>{payment.effectiveOn} · {payment.amount} {debt.currency} · {es ? 'Movimiento' : 'Movement'} {payment.movementId}{payment.reversed && (es ? ' · Revertido' : ' · Reversed')}</li>)}</ul>}</li>)}</ul>}</section>}
    {result.bills !== null && <section className="space-y-3"><h2 className="text-xl font-semibold">{es ? 'Facturas del proveedor' : 'Supplier bills'}</h2>{result.bills.length ? <ul>{[...result.bills].sort((a,b) => a.status.localeCompare(b.status)).map(bill => (
      <li key={bill.id}>
        <Link className="flex min-h-11 flex-wrap items-center gap-x-2 py-2 [overflow-wrap:anywhere]" href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/payables/${encodeURIComponent(bill.id)}`}>
          {bill.documentNumber && <strong className="underline">{bill.documentNumber}</strong>}
          <span>{bill.dueOn} — {bill.outstanding} {bill.currency} — {statuses[bill.status] ?? bill.status}</span>
        </Link>
      </li>
    ))}</ul> : <p>{es ? 'No hay facturas visibles.' : 'No visible bills.'}</p>}</section>}
    <section className="space-y-3"><h2 className="text-xl font-semibold">{es ? 'Clientes vinculados' : 'Linked clients'}</h2>{links.length ? <ul className="space-y-2">{links.map(link => <li key={link.clientId}><Link href={`/workspaces/${encodeURIComponent(workspaceId)}/clients/${encodeURIComponent(link.clientId)}`}>{link.name}</Link></li>)}</ul> : <p>{es ? 'No hay vínculos visibles.' : 'No visible links.'}</p>}
      {canLink && result.csrf && <LinkClientForm key={`${workspaceId}-${supplierId}-${supplier.revision}`} workspaceId={workspaceId} supplierId={supplierId} revision={supplier.revision} archived={search.archived === '1'} csrf={result.csrf} locale={locale === 'es' ? 'es' : 'en'} />}
    </section>
    {canUpdate && result.csrf && <section className="space-y-3"><h2 className="text-xl font-semibold">{es ? 'Editar proveedor' : 'Edit supplier'}</h2><EditSupplierForm key={`${workspaceId}-${supplierId}-${supplier.revision}`} workspaceId={workspaceId} supplierId={supplierId} supplier={supplier} revision={supplier.revision} archived={search.archived === '1'} csrf={result.csrf} locale={locale === 'es' ? 'es' : 'en'} /></section>}
  </div>
}
