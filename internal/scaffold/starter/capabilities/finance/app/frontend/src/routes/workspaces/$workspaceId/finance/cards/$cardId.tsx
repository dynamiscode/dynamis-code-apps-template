import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { handleCardForm, loadCardDetail } from '../../../../../server/finance-cards'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/cards/$cardId')({
  validateSearch: z.object({ saved: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined) }),
  server: { handlers: { POST: ({ request, params }) => handleCardForm(request, params.workspaceId, params.cardId) } },
  staleTime: 0,
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadCardDetail({ data: { workspaceId, cardId: params.cardId } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/cards/${encodeURIComponent(params.cardId)}` })
    return result
  },
  component: CardPage,
})

function CardPage() {
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const back = `/workspaces/${encodeURIComponent(workspaceId)}/finance/cards`
  if (result.status !== 'ok') return <div><h1>Card unavailable</h1><p>You cannot view this card, or it does not exist.</p><a href={back}>Back to cards</a></div>
  const { card, corrections, cardPurchases, canCorrect, locale } = result.data
  const es = locale === 'es'
  return <div className="space-y-6"><a href={back}>{es ? 'Volver a tarjetas' : 'Back to cards'}</a><h1 className="text-2xl font-bold">{card.name}</h1>
    {search.saved === '1' && <p role="status">{es ? 'Tarjeta guardada.' : 'Card saved.'}</p>}
    <dl><dt>{es ? 'Moneda' : 'Currency'}</dt><dd>{card.currency}</dd><dt>{es ? 'Deuda al' : 'Liability as of'} {card.liabilityAsOf}</dt><dd>{card.currentLiability}</dd><dt>{es ? 'Deuda inicial' : 'Opening liability'}</dt><dd>{card.openingAmount}</dd><dt>{es ? 'Fecha efectiva' : 'Effective date'}</dt><dd>{card.openingOn}</dd><dt>{es ? 'Referencia de respaldo' : 'Support reference'}</dt><dd>{card.openingReference}</dd><dt>{es ? 'Motivo' : 'Reason'}</dt><dd>{card.openingReason}</dd></dl>
    <p>{es ? 'Una referencia de texto no verifica el documento original.' : 'A text reference does not verify the original document.'}</p>
    {card.evidenceAvailable === false && <p role="status">{es ? 'El archivo de evidencia vinculado ya no está disponible.' : 'The linked evidence file is no longer available.'}</p>}
    {cardPurchases && <section className="space-y-3"><h2 className="text-xl font-semibold">{es ? 'Compras con tarjeta' : 'Card purchases'}</h2>{cardPurchases.length === 0 ? <p>{es ? 'No hay compras con tarjeta registradas.' : 'No card purchases recorded.'}</p> : <ul className="space-y-3">{cardPurchases.map(purchase => <li key={purchase.id}><p><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/payables/${encodeURIComponent(purchase.payableId)}`}>{es ? 'Factura del proveedor' : 'Supplier bill'}</a> · {purchase.reference} · {purchase.amount} {purchase.currency} · {purchase.effectiveOn}</p>{purchase.corrected && <p>{es ? 'Corregida' : 'Corrected'} · {purchase.correctionOn} · {purchase.correctionReason}</p>}</li>)}</ul>}</section>}
    <section className="space-y-3"><h2 className="text-xl font-semibold">{es ? 'Correcciones' : 'Corrections'}</h2>{corrections.length === 0 ? <p>{es ? 'No hay correcciones.' : 'No corrections yet.'}</p> : <ul className="space-y-3">{corrections.map(correction => <li key={correction.id}><p>{correction.effectiveOn} — {es ? 'Ajuste' : 'Adjustment'}: {correction.amount}</p><p>{correction.reason}</p><p>{es ? 'Registrada' : 'Recorded'}: {correction.createdAt}</p></li>)}</ul>}</section>
    {canCorrect && result.csrf && <section className="max-w-xl space-y-3"><h2 className="text-xl font-semibold">{es ? 'Corregir deuda inicial' : 'Correct opening liability'}</h2><p>{es ? 'Introduce la deuda inicial corregida, no la diferencia.' : 'Enter the corrected opening liability, not the difference.'}</p><form method="post" className="space-y-4"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="operationKey" value={result.operationKey}/><input type="hidden" name="locale" value={es ? 'es' : 'en'}/><input type="hidden" name="revision" value={card.revision}/><div><label htmlFor="correction-amount">{es ? 'Deuda inicial corregida' : 'Corrected opening liability'}</label><Input id="correction-amount" name="amount" inputMode="decimal" required/></div><div><label htmlFor="correction-date">{es ? 'Fecha efectiva' : 'Effective date'}</label><Input id="correction-date" name="effectiveOn" type="date" required/></div><div><label htmlFor="correction-reason">{es ? 'Motivo' : 'Reason'}</label><Input id="correction-reason" name="reason" required/></div><button className={buttonVariants()} name="cardAction" value="review">{es ? 'Revisar corrección' : 'Review correction'}</button></form></section>}
  </div>
}
