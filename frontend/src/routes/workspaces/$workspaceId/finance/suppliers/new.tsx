import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { handleSupplierForm, loadSupplierList } from '../../../../../server/finance-suppliers'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/suppliers/new')({
  validateSearch: z.object({ archived: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined) }),
  server: { handlers: { POST: ({ request, params }) => handleSupplierForm(request, params.workspaceId) } },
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
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const archived = Route.useSearch().archived === '1'
  const back = `/workspaces/${encodeURIComponent(workspaceId)}/finance/suppliers${archived ? '?archived=1' : ''}`
  if (result.status !== 'ok' || !result.data.canCreate || !result.csrf) return <div><h1>Create supplier</h1><p>You do not have permission to create a supplier.</p><a href={back}>Back to suppliers</a></div>
  const es = result.data.locale === 'es'
  return <div className="max-w-xl space-y-6"><a href={back}>{es ? 'Volver a proveedores' : 'Back to suppliers'}</a><h1 className="text-2xl font-bold">{es ? 'Crear proveedor' : 'Create supplier'}</h1>
    <form method="post" className="space-y-4"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="locale" value={es ? 'es' : 'en'}/><input type="hidden" name="returnArchived" value={archived ? '1' : ''}/>
      <div><label htmlFor="supplier-name">{es ? 'Nombre' : 'Name'}</label><Input id="supplier-name" name="name" maxLength={200} required /></div>
      <div><label htmlFor="supplier-email">{es ? 'Correo electrónico' : 'Email'}</label><Input id="supplier-email" name="email" type="email" /></div>
      <div><label htmlFor="supplier-phone">{es ? 'Teléfono' : 'Phone'}</label><Input id="supplier-phone" name="phone" type="tel" /></div>
      <div><label htmlFor="supplier-notes">{es ? 'Notas' : 'Notes'}</label><textarea id="supplier-notes" name="notes" className="min-h-24 w-full rounded border bg-background px-3 py-2" /></div>
      <button className={buttonVariants()} type="submit">{es ? 'Crear proveedor' : 'Create supplier'}</button>
    </form></div>
}
