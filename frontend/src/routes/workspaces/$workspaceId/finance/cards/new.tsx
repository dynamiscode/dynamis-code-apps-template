import { createFileRoute } from '@tanstack/react-router'
import { handleCardForm, loadCardList } from '../../../../../server/finance-cards'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/cards/new')({
  server: { handlers: { POST: ({ request, params }) => handleCardForm(request, params.workspaceId) } },
  staleTime: 0,
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadCardList({ data: { workspaceId } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/cards/new` })
    return result
  },
  component: NewCardPage,
})

function NewCardPage() {
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance/cards`
  if (result.status !== 'ok' || !result.data.canCreate || !result.csrf) return <div><h1>Create card</h1><p>You do not have permission to create a card.</p><a href={base}>Back to cards</a></div>
  const es = result.data.locale === 'es'
  return <div className="max-w-xl space-y-6"><a href={base}>{es ? 'Volver a tarjetas' : 'Back to cards'}</a><h1 className="text-2xl font-bold">{es ? 'Crear tarjeta' : 'Create card'}</h1>
    <form method="post" className="space-y-4"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="operationKey" value={result.operationKey}/><input type="hidden" name="locale" value={es ? 'es' : 'en'}/>
      <div><label htmlFor="card-name">{es ? 'Nombre' : 'Name'}</label><Input id="card-name" name="name" required maxLength={200}/></div>
      <div><label htmlFor="card-currency">{es ? 'Código de moneda' : 'Currency code'}</label><Input id="card-currency" name="currency" required maxLength={3} autoCapitalize="characters" /></div>
      <div><label htmlFor="card-amount">{es ? 'Deuda inicial' : 'Opening liability'}</label><Input id="card-amount" name="amount" inputMode="decimal" required aria-describedby="card-amount-hint"/><p id="card-amount-hint">{es ? 'Introduce un importe no negativo con la precisión de la moneda.' : 'Enter a nonnegative amount using the currency precision.'}</p></div>
      <div><label htmlFor="card-date">{es ? 'Fecha efectiva' : 'Effective date'}</label><Input id="card-date" name="openingOn" type="date" required/></div>
      <div><label htmlFor="card-reference">{es ? 'Referencia de respaldo' : 'Support reference'}</label><Input id="card-reference" name="reference" required aria-describedby="card-reference-hint"/><p id="card-reference-hint">{es ? 'Una referencia de texto no verifica el documento original.' : 'A text reference does not verify the original document.'}</p></div>
      <div><label htmlFor="card-reason">{es ? 'Motivo' : 'Reason'}</label><Input id="card-reason" name="reason" required/></div>
      <div><label htmlFor="card-evidence">{es ? 'ID del archivo de evidencia (opcional)' : 'Evidence file ID (optional)'}</label><Input id="card-evidence" name="evidenceFileId"/></div>
      <label className="flex items-start gap-2"><input type="checkbox" name="attested" value="1" required/>{es ? 'Declaro que la deuda inicial tiene respaldo.' : 'I attest that the opening liability is supported.'}</label>
      <button className={buttonVariants()} name="cardAction" value="review">{es ? 'Revisar' : 'Review'}</button>
    </form>
  </div>
}
