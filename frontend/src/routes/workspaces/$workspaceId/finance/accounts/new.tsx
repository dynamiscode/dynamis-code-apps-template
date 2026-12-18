import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { handleFinanceForm, loadFinanceList } from '../../../../../server/finance-accounts'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/accounts/new')({
  validateSearch: z.object({ archived: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined), page: z.coerce.number().int().min(1).max(10000).optional().catch(undefined) }),
  server: { handlers: { POST: ({ request, params }) => handleFinanceForm(request, params.workspaceId) } },
  staleTime: 0,
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadFinanceList({ data: { workspaceId, archived: false } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/accounts/new` })
    return result
  },
  component: NewAccountPage,
})

function NewAccountPage() {
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts`
  const params = new URLSearchParams()
  if (search.archived === '1') params.set('archived', '1')
  if ((search.page ?? 1) > 1) params.set('page', String(search.page))
  const back = `${base}${params.toString() ? `?${params}` : ''}`
  if (result.status !== 'ok' || !result.data.canCreate || !result.csrf) return <div><h1>Create account</h1><p>You do not have permission to create an account.</p><a href={back}>Back to accounts</a></div>
  const es = result.data.locale === 'es'
  return <div className="space-y-6 max-w-xl"><a href={back}>{es ? 'Volver a cuentas' : 'Back to accounts'}</a><h1 className="text-2xl font-bold">{es ? 'Crear cuenta' : 'Create account'}</h1>
    <form method="post" className="space-y-4"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="operationKey" value={result.operationKey}/><input type="hidden" name="locale" value={es ? 'es' : 'en'}/><input type="hidden" name="returnArchived" value={search.archived === '1' ? '1' : ''}/><input type="hidden" name="returnPage" value={search.page ?? 1}/>
      <div><label htmlFor="account-name">{es ? 'Nombre' : 'Name'}</label><Input id="account-name" name="name" maxLength={200} required /></div>
      <div><label htmlFor="account-currency">{es ? 'Moneda' : 'Currency'}</label><select id="account-currency" name="currency" className="min-h-11 w-full rounded border bg-background px-3" required defaultValue=""><option value="">{es ? 'Selecciona una moneda' : 'Choose a currency'}</option>{result.data.currencies.map(c => <option key={c.Code} value={c.Code}>{c.Code} ({c.Decimals} {es ? 'decimales' : 'decimal places'})</option>)}</select></div>
      <div><label htmlFor="account-amount">{es ? 'Saldo inicial' : 'Opening balance'}</label><Input id="account-amount" name="amount" inputMode="decimal" required aria-describedby="amount-hint"/><p id="amount-hint">{es ? 'Introduce un importe no negativo con la precisión de la moneda seleccionada.' : 'Enter a nonnegative amount using the selected currency precision.'}</p></div>
      <div><label htmlFor="account-date">{es ? 'Fecha efectiva' : 'Effective date'}</label><Input id="account-date" name="effectiveOn" type="date" required /></div>
      <div><label htmlFor="account-reference">{es ? 'Referencia de respaldo' : 'Support reference'}</label><Input id="account-reference" name="reference" maxLength={1000} required aria-describedby="reference-hint"/><p id="reference-hint">{es ? 'Indica una referencia externa. Esto no verifica el documento.' : 'Enter an external reference. This does not verify the document.'}</p></div>
      <button className={buttonVariants()} type="submit">{es ? 'Crear cuenta' : 'Create account'}</button>
    </form>
  </div>
}
