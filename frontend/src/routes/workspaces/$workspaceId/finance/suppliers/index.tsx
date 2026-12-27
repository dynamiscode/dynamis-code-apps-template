import { useLocale } from '../../../../../lib/locale'
import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { loadSupplierList } from '../../../../../server/finance-suppliers'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { InternalLink as Link } from '../-internal-link'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/suppliers/')({
  validateSearch: z.object({ archived: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined) }),
  loaderDeps: ({ search }) => ({ archived: search.archived === '1' }),
  staleTime: 0,
  loader: async ({ params, deps }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadSupplierList({ data: { workspaceId, archived: deps.archived } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/suppliers` })
    return result
  },
  component: SuppliersPage,
})
function SuppliersPage() {
  const pageLocale = useLocale()
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const archived = Route.useSearch().archived === '1'
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance/suppliers`
  const query = archived ? '?archived=1' : ''
  if (result.status !== 'ok') return <div><h1>Suppliers</h1><p>You do not have permission to view suppliers in this workspace.</p></div>
  const es = pageLocale === 'es'
  return <div className="space-y-6"><div className="flex flex-wrap items-center justify-between gap-3"><h1 className="text-2xl font-bold">{es ? 'Proveedores' : 'Suppliers'}</h1>{result.data.canCreate && <Link className={buttonVariants()} href={`${base}/new${query}`}>{es ? 'Crear proveedor' : 'Create supplier'}</Link>}</div>
    <nav aria-label={es ? 'Estado del proveedor' : 'Supplier status'}><Link href={base} activeOptions={{ exact: true }} aria-current={!archived ? 'page' : undefined}>{es ? 'Activos' : 'Active'}</Link>{' · '}<Link href={`${base}?archived=1`} activeOptions={{ exact: true }} aria-current={archived ? 'page' : undefined}>{es ? 'Archivados' : 'Archived'}</Link></nav>
    {!result.data.canRead ? <p>{es ? 'Puedes crear proveedores, pero no verlos.' : 'You can create suppliers, but cannot view them.'}</p> : result.data.suppliers.length === 0 ? <p>{archived ? (es ? 'No hay proveedores archivados.' : 'No archived suppliers.') : (es ? 'No hay proveedores todavía.' : 'No suppliers yet.')}</p> : <ul className="space-y-3">{result.data.suppliers.map(supplier => <li key={supplier.id}><Link href={`${base}/${encodeURIComponent(supplier.id)}${query}`}>{supplier.name}</Link></li>)}</ul>}
  </div>
}
