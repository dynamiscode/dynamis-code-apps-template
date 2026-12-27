import { useLocale } from '../../../../../lib/locale'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { z } from 'zod'
import { saveSupplier, loadSupplierList } from '../../../../../server/finance-suppliers'
import { throwSignedOut, goToLogin } from '../../../../../lib/auth-redirects'
import { Button } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { controlClass, focusRingClass } from '../../../../../components/ui/class-names'
import { InternalLink as Link } from '../-internal-link'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/suppliers/new')({
  validateSearch: z.object({ archived: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined) }),
  staleTime: 0,
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadSupplierList({ data: { workspaceId, archived: false } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/suppliers/new` })
    return result
  },
  component: NewSupplierPage,
})
function NewSupplierPage() {
  const pageLocale = useLocale()
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const navigate = useNavigate()
  const archived = Route.useSearch().archived === '1'
  const back = `/workspaces/${encodeURIComponent(workspaceId)}/finance/suppliers${archived ? '?archived=1' : ''}`
  const [values, setValues] = useState({ name: '', email: '', phone: '', notes: '' })
  const [failure, setFailure] = useState<{ kind: 'error' | 'unknown'; message: string; allowRetry: boolean } | null>(null)
  const [busy, setBusy] = useState(false)
  const alertRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (failure) alertRef.current?.focus() }, [failure])
  if (result.status !== 'ok' || !result.data.canCreate || !result.csrf) return <div><h1>Create supplier</h1><p>You do not have permission to create a supplier.</p><Link href={back}>Back to suppliers</Link></div>
  const es = pageLocale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const submit = async (event?: FormEvent) => {
    event?.preventDefault()
    if (busy || (failure && !failure.allowRetry)) return
    setFailure(null); setBusy(true)
    try {
      const outcome = await saveSupplier({ data: { workspaceId: Number(workspaceId), csrf: result.csrf ?? '', locale: es ? 'es' : 'en', returnArchived: archived, action: 'save', revision: 0, ...values, archived: false } })
      if (outcome.status === 'saved') {
        if (outcome.id) {
          void navigate({ to: '/workspaces/$workspaceId/finance/suppliers/$supplierId', params: { workspaceId, supplierId: outcome.id }, search: { saved: '1', ...(outcome.archived ? { archived: '1' } : {}) } })
        } else {
          void navigate({ to: '/workspaces/$workspaceId/finance/suppliers', params: { workspaceId }, search: outcome.archived ? { archived: '1' } : {} })
        }
      } else if (outcome.status === 'error' || outcome.status === 'unknown') {
        setFailure({ kind: outcome.status, message: outcome.message, allowRetry: outcome.allowRetry })
      } else if (outcome.status === 'signed-out') {
        goToLogin(`/workspaces/${encodeURIComponent(workspaceId)}/finance/suppliers/new`)
      } else {
        setFailure({ kind: 'error', message: outcome.message, allowRetry: false })
      }
    } catch {
      setFailure({ kind: 'unknown', message: t('The result is unknown. Check the supplier list before submitting again.', 'Se desconoce el resultado. Revisa la lista de proveedores antes de volver a enviar.'), allowRetry: false })
    } finally { setBusy(false) }
  }
  return <div className="max-w-xl space-y-6"><Link href={back}>{es ? 'Volver a proveedores' : 'Back to suppliers'}</Link><h1 className="text-2xl font-bold">{failure?.kind === 'unknown' ? t('Supplier result unknown', 'Resultado del proveedor desconocido') : failure ? t('Supplier not saved', 'Proveedor no guardado') : es ? 'Crear proveedor' : 'Create supplier'}</h1>
    {failure && <div ref={alertRef} tabIndex={-1} role="alert" id="supplier-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{failure.message}</div>}
    <form className="space-y-4" onSubmit={event => { void submit(event) }}>
      <div><label htmlFor="supplier-name">{es ? 'Nombre' : 'Name'}</label><Input id="supplier-name" name="name" maxLength={200} required aria-describedby={failure ? 'supplier-error' : undefined} value={values.name} onChange={event => setValues(previous => ({ ...previous, name: event.target.value }))} /></div>
      <div><label htmlFor="supplier-email">{es ? 'Correo electrónico' : 'Email'}</label><Input id="supplier-email" name="email" type="email" aria-describedby={failure ? 'supplier-error' : undefined} value={values.email} onChange={event => setValues(previous => ({ ...previous, email: event.target.value }))} /></div>
      <div><label htmlFor="supplier-phone">{es ? 'Teléfono' : 'Phone'}</label><Input id="supplier-phone" name="phone" type="tel" aria-describedby={failure ? 'supplier-error' : undefined} value={values.phone} onChange={event => setValues(previous => ({ ...previous, phone: event.target.value }))} /></div>
      <div><label htmlFor="supplier-notes">{es ? 'Notas' : 'Notes'}</label><textarea id="supplier-notes" name="notes" aria-describedby={failure ? 'supplier-error' : undefined} className={`min-h-24 w-full pointer-coarse:min-h-11 ${controlClass} ${focusRingClass}`} value={values.notes} onChange={event => setValues(previous => ({ ...previous, notes: event.target.value }))} /></div>
      {(!failure || failure.allowRetry) && <Button className="min-h-11" type="submit" disabled={busy}>{es ? 'Crear proveedor' : 'Create supplier'}</Button>}
    </form></div>
}
