import { ResponsiveRow, ResponsiveTable } from '../../../../../components/ResponsiveTable'
import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { loadFinanceList } from '../../../../../server/finance-accounts'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { FeatureSettingsLink } from '../../../../../settings/FeatureSettingsLink'

const flag = z.union([z.string(), z.number()]).transform(String).optional().catch(undefined)
const searchSchema = z.object({ archived: flag, saved: flag, page: z.coerce.number().int().min(1).max(10000).optional().catch(undefined) })
export const Route = createFileRoute('/workspaces/$workspaceId/finance/accounts/')({
  validateSearch: searchSchema,
  loaderDeps: ({ search }) => ({ archived: search.archived === '1', page: search.page ?? 1 }),
  staleTime: 0,
  loader: async ({ params, deps }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadFinanceList({ data: { workspaceId, archived: deps.archived, page: deps.page } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/accounts` })
    return result
  },
  component: AccountsPage,
})

function AccountsPage() {
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const archived = search.archived === '1'
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts`
  const listParams = new URLSearchParams()
  if (archived) listParams.set('archived', '1')
  if ((search.page ?? 1) > 1) listParams.set('page', String(search.page))
  const context = listParams.toString() ? `?${listParams}` : ''
  if (result.status !== 'ok') return <div><h1>Accounts</h1><p>You do not have permission to view accounts in this workspace.</p></div>
  const es = result.data.locale === 'es'
  const visibleColumns = [
    { key: 'name', label: es ? 'Nombre' : 'Name' },
    { key: 'currency', label: es ? 'Moneda' : 'Currency' },
    { key: 'balance', label: es ? 'Saldo actual' : 'Current balance' },
    { key: 'status', label: es ? 'Estado' : 'Status' },
  ]
  return <div className="space-y-6">
    <div className="flex flex-wrap items-center justify-between gap-3"><h1 className="text-2xl font-bold">{es ? 'Cuentas' : 'Accounts'}</h1><div className="flex flex-wrap items-center gap-2"><FeatureSettingsLink workspaceId={String(workspaceId)} scope="finance" />{result.data.canCreate && <a className={buttonVariants()} href={`${base}/new${context}`}>{es ? 'Crear cuenta' : 'Create account'}</a>}</div></div>
    {search.saved === '1' && <p role="status">{es ? 'Cuenta guardada.' : 'Account saved.'}</p>}
    <nav aria-label={es ? 'Estado de la cuenta' : 'Account status'}><a href={base} aria-current={!archived ? 'page' : undefined}>{es ? 'Activas' : 'Active'}</a>{' · '}<a href={`${base}?archived=1`} aria-current={archived ? 'page' : undefined}>{es ? 'Archivadas' : 'Archived'}</a></nav>
    {!result.data.canRead ? <p>{es ? 'Puedes crear cuentas, pero no verlas.' : 'You can create accounts, but cannot view them.'}</p> : result.data.accounts.length === 0 ? <p>{archived ? (es ? 'No hay cuentas archivadas.' : 'No archived accounts.') : (es ? 'No hay cuentas todavía.' : 'No accounts yet.')}</p> : (
      <ResponsiveTable name={es ? 'Cuentas' : 'Accounts'} columns={visibleColumns}>
        {result.data.accounts.map(account => {
          const cells = {
            name: <a href={`${base}/${encodeURIComponent(account.id)}${context}`}>{account.name}</a>,
            currency: account.currency,
            balance: account.balance,
            status: account.archived ? (es ? 'Archivada' : 'Archived') : (es ? 'Activa' : 'Active'),
          }
          return <ResponsiveRow key={account.id} columns={visibleColumns} cells={cells} rowHeader="name" numeric={['balance']} />
        })}
      </ResponsiveTable>
    )}
    {result.data.canRead && (result.data.page > 1 || result.data.hasNext) && <nav aria-label={es ? 'Páginas de cuentas' : 'Account pages'} className="flex gap-4">{result.data.page > 1 && <a href={`${base}?${new URLSearchParams({ ...(archived ? { archived: '1' } : {}), page: String(result.data.page - 1) })}`}>{es ? 'Anterior' : 'Previous'}</a>}<span>{es ? 'Página' : 'Page'} {result.data.page}</span>{result.data.hasNext && <a href={`${base}?${new URLSearchParams({ ...(archived ? { archived: '1' } : {}), page: String(result.data.page + 1) })}`}>{es ? 'Siguiente' : 'Next'}</a>}</nav>}
  </div>
}
