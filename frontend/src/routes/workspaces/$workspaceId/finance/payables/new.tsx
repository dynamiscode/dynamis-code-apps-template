import { z } from 'zod'
import { useLocale } from '../../../../../lib/locale'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, defer, useNavigate } from '@tanstack/react-router'
import { submitPayable, loadPayables, loadPayableOptions, type PayableDetailRow } from '../../../../../server/finance-payables'
import { loadSupplierList, saveSupplier } from '../../../../../server/finance-suppliers'
import { loadFinanceList } from '../../../../../server/finance-accounts'
import { throwSignedOut, goToLogin } from '../../../../../lib/auth-redirects'
import { normalizeDeferredRedirect } from '../../../../../lib/deferred-redirect'
import { DeferredSection } from '../../../../../components/DeferredSection'
import { Button, buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { controlClass, focusRingClass } from '../../../../../components/ui/class-names'
import { InternalLink as Link } from '../-internal-link'

function loadPayableFormOptions(workspaceId: number, returnTo: string) {
  return Promise.all([
    loadSupplierList({ data: { workspaceId, archived: false } }),
    loadFinanceList({ data: { workspaceId, archived: false } }),
    loadPayableOptions({ data: { workspaceId } }),
  ]).then(([suppliers, accounts, options]) => {
    if (suppliers.status === 'signed-out' || accounts.status === 'signed-out') throwSignedOut({ returnTo })
    return {
      suppliers: suppliers.status === 'ok' && suppliers.data.canRead ? suppliers.data.suppliers : [],
      canCreateSupplier: suppliers.status === 'ok' && suppliers.data.canRead && suppliers.data.canCreate,
      currencies: accounts.status === 'ok' ? accounts.data.currencies : [],
      categories: options.categories,
    }
  })
}

export const Route = createFileRoute('/workspaces/$workspaceId/finance/payables/new')({
  validateSearch: z.object({ filter: z.enum(['open', 'paid', 'canceled', 'all']).optional().catch(undefined) }),
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/payables/new`
    const result = await loadPayables({ data: { workspaceId } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo })
    if (result.status !== 'ok') return result
    return { ...result, options: defer(normalizeDeferredRedirect(loadPayableFormOptions(workspaceId, returnTo))) }
  },
  component: Page,
})
function Page() {
  const pageLocale = useLocale()
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const navigate = useNavigate()
  const { filter } = Route.useSearch()
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance/payables`
  const back = filter ? `${base}?filter=${filter}` : base
  const [values, setValues] = useState<Record<string, string>>({ supplierId: '', documentNumber: '', amount: '', currency: '', effectiveOn: '', dueOn: '', categoryId: '', classification: 'variable', reason: '' })
  const [query, setQuery] = useState('')
  const [added, setAdded] = useState<{ id: string; name: string }[]>([])
  const [supplierUnknown, setSupplierUnknown] = useState('')
  const [refreshed, setRefreshed] = useState<typeof added | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [unknown, setUnknown] = useState<PayableDetailRow[] | null>(null)
  const [busy, setBusy] = useState(false)
  const alertRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error || unknown) alertRef.current?.focus() }, [error, unknown])
  if (result.status !== 'ok' || !result.data.canCreate || !result.csrf) return <div><h1>Supplier bill unavailable</h1><Link href={back}>Back to payables</Link></div>
  const es = pageLocale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const setValue = (key: string, value: string) => setValues(previous => ({ ...previous, [key]: value }))
  const duplicates = result.data.payables.filter(bill => bill.supplierId === values.supplierId && values.documentNumber.trim() && bill.documentNumber?.toLowerCase() === values.documentNumber.trim().toLowerCase())
  const createSupplier = async () => {
    const name = query.trim()
    if (busy || !name || supplierUnknown) return
    setBusy(true)
    setError(null)
    try {
      const outcome = await saveSupplier({ data: { workspaceId: Number(workspaceId), csrf: result.csrf ?? '', locale: es ? 'es' : 'en', returnArchived: false, action: 'save', revision: 0, name } })
      if (outcome.status === 'saved' && outcome.id) {
        setAdded(previous => [...previous, { id: outcome.id!, name }])
        setValue('supplierId', outcome.id)
        setQuery('')
      } else if (outcome.status === 'signed-out') goToLogin(`${base}/new`)
      else if (outcome.status === 'unknown' || outcome.status === 'saved') setSupplierUnknown(name)
      else setError(outcome.message)
    } catch { setSupplierUnknown(name) }
    finally { setBusy(false) }
  }
  const refreshSuppliers = async () => {
    if (busy) return
    setBusy(true)
    setError(null)
    setValue('supplierId', '')
    setRefreshed([])
    try {
      const list = await loadSupplierList({ data: { workspaceId: Number(workspaceId), archived: false } })
      if (list.status === 'signed-out') return goToLogin(`${base}/new`)
      if (list.status !== 'ok' || !list.data.canRead) {
        setError(t('Suppliers are unavailable.', 'Los proveedores no están disponibles.'))
        return
      }
      setRefreshed(list.data.suppliers)
      document.getElementById('supplierId')?.focus()
    } catch {
      setError(t('Could not refresh suppliers. Try again.', 'No se pudieron actualizar los proveedores. Inténtalo de nuevo.'))
    } finally { setBusy(false) }
  }
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (busy) return
    const supplier = event.currentTarget.querySelector<HTMLSelectElement>('#supplierId')?.selectedOptions[0]?.text
    const submitted = [
      { label: t('Supplier', 'Proveedor'), value: supplier ?? values.supplierId },
      { label: t('Document number', 'Número de documento'), value: values.documentNumber || '—' },
      { label: t('Amount', 'Importe'), value: `${values.amount} ${values.currency}` },
      { label: t('Effective date', 'Fecha efectiva'), value: values.effectiveOn },
      { label: t('Due date', 'Vencimiento'), value: values.dueOn },
    ]
    setError(null); setUnknown(null); setBusy(true)
    try {
      const outcome = await submitPayable({ data: { workspaceId: Number(workspaceId), csrf: result.csrf ?? '', locale: es ? 'es' : 'en', action: 'create', step: 'confirm', operationKey: result.operationKey, values } })
      if (outcome.status === 'saved') {
        void navigate({ to: '/workspaces/$workspaceId/finance/payables/$payableId', params: { workspaceId, payableId: outcome.id }, search: { filter, saved: '1' } })
      } else if (outcome.status === 'unknown') {
        setUnknown(submitted)
      } else if (outcome.status === 'edit') {
        setValues(outcome.values); setError(outcome.message)
      } else if (outcome.status === 'signed-out') {
        goToLogin(`/workspaces/${encodeURIComponent(workspaceId)}/finance/payables/new`)
      } else if (outcome.status === 'denied') {
        setError(outcome.message)
      } else {
        setError(t('Check the details and try again.', 'Revisa los datos e inténtalo de nuevo.'))
      }
    } catch {
      setUnknown(submitted)
    } finally { setBusy(false) }
  }
  if (unknown) return <div className="max-w-xl space-y-6"><Link href={back}>{t('Back to payables', 'Volver a cuentas por pagar')}</Link><h1 className="text-2xl font-semibold">{t('Supplier bill creation unconfirmed', 'Registro de factura de proveedor sin confirmar')}</h1>
    <div ref={alertRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{t('Check the bill list before continuing. No new request will be sent.', 'Verifica la lista de facturas antes de continuar. No se reenviará la operación.')}</div>
    <dl className="grid gap-3 break-words">{unknown.map(row => <div key={row.label}><dt className="font-medium">{row.label}</dt><dd>{row.value}</dd></div>)}</dl>
    <a className={buttonVariants({ className: 'min-h-11' })} href={`${base}?filter=all`} target="_blank" rel="noopener">{t('Check all bills (new tab)', 'Ver todas las facturas (otra pestaña)')}</a>
  </div>
  return <div className="max-w-xl space-y-6"><Link href={back}>{t('Back to payables', 'Volver a cuentas por pagar')}</Link><h1>{t('Record supplier bill', 'Registrar factura del proveedor')}</h1><p>{t('A bill records an expense on its effective date. It does not record a payment.', 'La factura registra un gasto en su fecha efectiva. No registra un pago.')}</p>
    {error && <div ref={alertRef} tabIndex={-1} role="alert" id="payable-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{error}</div>}
    <DeferredSection promise={result.options} retry={() => loadPayableFormOptions(Number(workspaceId), `/workspaces/${encodeURIComponent(workspaceId)}/finance/payables/new`)} loadingLabel={t('Loading supplier, currency and category options…', 'Cargando proveedores, monedas y categorías…')} errorMessage={t('Supplier, currency and category options could not be loaded.', 'No se pudieron cargar los proveedores, monedas y categorías.')} retryLabel={t('Try again', 'Volver a intentar')}>
      {({ suppliers, currencies, categories, canCreateSupplier }) => {
        const matches = (refreshed ?? [...suppliers, ...added]).filter(s => s.name.toLowerCase().includes(query.trim().toLowerCase()))
        return <>
        <label className="block">{t('Find supplier by name','Buscar proveedor por nombre')}
          <Input type="search" maxLength={200} disabled={busy} value={query} onChange={event => { setQuery(event.target.value); setValue('supplierId', '') }} />
        </label>
        {supplierUnknown && !values.supplierId && <section className="space-y-2 rounded-md border px-4 py-3">
          <div role="alert" className="break-words">
            <h2 className="text-lg font-semibold">{t('Supplier creation unconfirmed', 'Creación de proveedor sin confirmar')}</h2>
            <strong>{supplierUnknown}</strong>
            <p>{t('Check Suppliers first. If the supplier is missing and you have permission, create it there. Return here, refresh the list and select the supplier.', 'Revisa primero Proveedores. Si el proveedor no aparece y tienes permiso, créalo allí. Vuelve aquí, actualiza la lista y selecciona el proveedor.')}</p>
          </div>
          <div><a className="inline-flex min-h-11 items-center underline" href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/suppliers`} target="_blank" rel="noopener">{t('Check suppliers (new tab)', 'Ver proveedores (otra pestaña)')}</a></div>
          <Button type="button" className="min-h-11" disabled={busy} onClick={() => void refreshSuppliers()}>{t('Refresh suppliers', 'Actualizar proveedores')}</Button>
          {refreshed && !busy && !error && <p role="status">{matches.length} {t('matches', 'coincidencias')}</p>}
        </section>}
        <form className="space-y-4" onSubmit={event => { void submit(event) }}>
        <div><label htmlFor="supplierId">{t('Supplier', 'Proveedor')}</label><select id="supplierId" name="supplierId" className={`min-h-10 w-full pointer-coarse:min-h-11 ${controlClass} ${focusRingClass}`} required aria-describedby={error ? 'payable-error' : undefined} value={values.supplierId} onChange={event => setValue('supplierId', event.target.value)}><option value="">{t('Select supplier', 'Selecciona proveedor')}</option>{matches.map(s => <option key={s.id} value={s.id}>{s.name}</option>)}</select></div>
        {canCreateSupplier && query.trim() && !supplierUnknown && <div>
          <p role="status">{matches.length} {t('matches. Check before creating.', 'coincidencias. Revisa antes de crear.')}</p>
          <Button variant="outline" type="button" disabled={busy} onClick={() => void createSupplier()}>{t('Create and select','Crear y seleccionar')} «{query.trim()}»</Button>
        </div>}
        <label className="block">{t('Document number','Número de documento')}<Input name="documentNumber" maxLength={200} value={values.documentNumber} onChange={event => setValue('documentNumber', event.target.value)} /></label>
        {duplicates.length > 0 && <p role="alert">
          {t('Possible duplicate', 'Posible duplicado')}
          {duplicates.map(bill => <a key={bill.id} className="flex min-h-11 items-center underline [overflow-wrap:anywhere]" href={`${base}/${encodeURIComponent(bill.id)}`} target="_blank" rel="noopener">
            {bill.documentNumber} · {bill.effectiveOn} · {bill.amount} {bill.currency} {t('(new tab)', '(otra pestaña)')}
          </a>)}
        </p>}
        <div><label htmlFor="amount">{t('Amount', 'Importe')}</label><Input id="amount" name="amount" inputMode="decimal" required aria-describedby={error ? 'payable-error' : undefined} value={values.amount} onChange={event => setValue('amount', event.target.value)} /></div>
        <div><label htmlFor="currency">{t('Currency', 'Moneda')}</label><select id="currency" name="currency" className={`min-h-10 w-full pointer-coarse:min-h-11 ${controlClass} ${focusRingClass}`} required aria-describedby={error ? 'payable-error' : undefined} value={values.currency} onChange={event => setValue('currency', event.target.value)}><option value="">{t('Select currency', 'Selecciona moneda')}</option>{currencies.map(c => <option key={c.Code} value={c.Code}>{c.Code}</option>)}</select></div>
        <div><label htmlFor="categoryId">{t('Expense category', 'Categoría de gasto')}</label><select id="categoryId" name="categoryId" className={`min-h-10 w-full pointer-coarse:min-h-11 ${controlClass} ${focusRingClass}`} required aria-describedby={error ? 'payable-error' : undefined} value={values.categoryId} onChange={event => setValue('categoryId', event.target.value)}><option value="">{t('Select category', 'Selecciona categoría')}</option>{categories.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}</select></div>
        <div><label htmlFor="classification">{t('Classification', 'Clasificación')}</label><select id="classification" name="classification" className={`min-h-10 w-full pointer-coarse:min-h-11 ${controlClass} ${focusRingClass}`} value={values.classification} onChange={event => setValue('classification', event.target.value)}><option value="fixed">{t('Fixed', 'Fijo')}</option><option value="variable">{t('Variable', 'Variable')}</option></select></div>
        <div><label htmlFor="effectiveOn">{t('Effective date', 'Fecha efectiva')}</label><Input id="effectiveOn" name="effectiveOn" type="date" required aria-describedby={error ? 'payable-error' : undefined} value={values.effectiveOn} onChange={event => setValue('effectiveOn', event.target.value)} /></div>
        <div><label htmlFor="dueOn">{t('Due date', 'Vencimiento')}</label><Input id="dueOn" name="dueOn" type="date" required aria-describedby={error ? 'payable-error' : undefined} value={values.dueOn} onChange={event => setValue('dueOn', event.target.value)} /></div>
        <div><label htmlFor="reason">{t('Reason for backdating', 'Motivo de fecha anterior')}</label><Input id="reason" name="reason" aria-describedby={error ? 'payable-error' : undefined} value={values.reason} onChange={event => setValue('reason', event.target.value)} /></div>
        <Button className="min-h-11" type="submit" disabled={busy}>{t('Save bill', 'Guardar factura')}</Button>
      </form></>}}
    </DeferredSection></div>
}
