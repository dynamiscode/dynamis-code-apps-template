import { uncertainWrite } from '../../../../../lib/transaction-flow'
import { useLocale } from '../../../../../lib/locale'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { z } from 'zod'
import { saveFinanceAccount, loadFinanceList } from '../../../../../server/finance-accounts'
import { throwSignedOut, goToLogin } from '../../../../../lib/auth-redirects'
import { Button } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { InternalLink as Link } from '../-internal-link'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/accounts/new')({
  validateSearch: z.object({ archived: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined), page: z.coerce.number().int().min(1).max(10000).optional().catch(undefined) }),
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
  const pageLocale = useLocale()
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const navigate = useNavigate()
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts`
  const params = new URLSearchParams()
  if (search.archived === '1') params.set('archived', '1')
  if ((search.page ?? 1) > 1) params.set('page', String(search.page))
  const back = `${base}${params.toString() ? `?${params}` : ''}`
  const [values, setValues] = useState({ name: '', currency: '', amount: '', effectiveOn: '', reference: '' })
  const [failure, setFailure] = useState<string | null>(null)
  const [blocked, setBlocked] = useState(false)
  const [busy, setBusy] = useState(false)
  const alertRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (failure) alertRef.current?.focus() }, [failure])
  if (result.status !== 'ok' || !result.data.canCreate || !result.csrf) return <div><h1>Create account</h1><p>You do not have permission to create an account.</p><Link href={back}>Back to accounts</Link></div>
  const es = pageLocale === 'es'
  const submit = async (event: FormEvent) => {
    event.preventDefault()
    if (busy || blocked) return
    setFailure(null)
    setBusy(true)
    try {
      const outcome = await saveFinanceAccount({ data: { workspaceId: Number(workspaceId), csrf: result.csrf ?? '', locale: es ? 'es' : 'en', operationKey: result.operationKey, ...values } })
      if (outcome.status === 'saved') {
        const destinationSearch = { archived: search.archived, page: search.page, saved: '1' }
        if (outcome.id) {
          void navigate({ to: '/workspaces/$workspaceId/finance/accounts/$accountId', params: { workspaceId, accountId: outcome.id }, search: destinationSearch })
        } else {
          void navigate({ to: '/workspaces/$workspaceId/finance/accounts', params: { workspaceId }, search: destinationSearch })
        }
        return
      }
      if (outcome.statusCode === 401) {
        goToLogin(`/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts/new`)
        return
      }
      if (uncertainWrite(outcome.statusCode)) throw new Error()
      setFailure(outcome.message)
    } catch {
      setBlocked(true)
      setFailure(es ? 'El resultado es desconocido. Comprueba la lista de cuentas antes de continuar.' : 'The result is unknown. Check the account list before continuing.')
    } finally {
      setBusy(false)
    }
  }
  return <div className="space-y-6 max-w-xl"><Link href={back}>{es ? 'Volver a cuentas' : 'Back to accounts'}</Link><h1 className="text-2xl font-bold">{es ? 'Crear cuenta' : 'Create account'}</h1>
    {failure && <div ref={alertRef} tabIndex={-1} role="alert" id="finance-error" className="rounded-md border border-destructive bg-destructive/10 px-4 py-3 outline-none">{failure}</div>}
    {!result.data.currencies.length && <p role="status">{es ? 'Se necesita una moneda habilitada para abrir la cuenta.' : 'An enabled currency is required to open an account.'}</p>}
    <form className="space-y-4" onSubmit={event => { void submit(event) }}>
      <div><label htmlFor="account-name">{es ? 'Nombre' : 'Name'}</label><Input id="account-name" name="name" maxLength={200} required aria-describedby={failure ? 'finance-error' : undefined} value={values.name} onChange={event => setValues(previous => ({ ...previous, name: event.target.value }))} /></div>
      <div><label htmlFor="account-currency">{es ? 'Moneda' : 'Currency'}</label><select id="account-currency" name="currency" className="min-h-11 w-full rounded border bg-background px-3" required aria-describedby={failure ? 'finance-error' : undefined} value={values.currency} onChange={event => setValues(previous => ({ ...previous, currency: event.target.value }))}><option value="">{es ? 'Selecciona una moneda' : 'Choose a currency'}</option>{result.data.currencies.map(c => <option key={c.Code} value={c.Code}>{c.Code} ({c.Decimals} {es ? 'decimales' : 'decimal places'})</option>)}</select></div>
      <div><label htmlFor="account-amount">{es ? 'Saldo inicial' : 'Opening balance'}</label><Input id="account-amount" name="amount" inputMode="decimal" required aria-describedby={failure ? 'amount-hint finance-error' : 'amount-hint'} value={values.amount} onChange={event => setValues(previous => ({ ...previous, amount: event.target.value }))} /><p id="amount-hint">{es ? 'Este saldo fija el punto de partida de la cuenta. Puede ser cero y no cuenta como ingreso.' : 'This sets the starting balance. It can be zero and does not count as income.'}</p></div>
      <div><label htmlFor="account-date">{es ? 'Fecha efectiva' : 'Effective date'}</label><Input id="account-date" name="effectiveOn" type="date" required aria-describedby={failure ? 'finance-error' : undefined} value={values.effectiveOn} onChange={event => setValues(previous => ({ ...previous, effectiveOn: event.target.value }))} /></div>
      <div><label htmlFor="account-reference">{es ? 'Referencia de respaldo' : 'Support reference'}</label><Input id="account-reference" name="reference" maxLength={1000} required aria-describedby={failure ? 'reference-hint finance-error' : 'reference-hint'} value={values.reference} onChange={event => setValues(previous => ({ ...previous, reference: event.target.value }))} /><p id="reference-hint">{es ? 'Indica una referencia externa. Esto no verifica el documento.' : 'Enter an external reference. This does not verify the document.'}</p></div>
      <Button type="submit" disabled={busy || blocked || !result.data.currencies.length} aria-busy={busy || undefined}>{es ? 'Crear cuenta' : 'Create account'}</Button>
    </form>
  </div>
}
