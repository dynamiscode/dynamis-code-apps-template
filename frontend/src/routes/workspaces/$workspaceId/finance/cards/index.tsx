import { useLocale } from '../../../../../lib/locale'
import { createFileRoute } from '@tanstack/react-router'
import { loadCardList } from '../../../../../server/finance-cards'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { InternalLink as Link } from '../-internal-link'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/cards/')({
  staleTime: 0,
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadCardList({ data: { workspaceId } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/cards` })
    return result
  },
  component: CardsPage,
})

function CardsPage() {
  const pageLocale = useLocale()
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance/cards`
  if (result.status !== 'ok') return <div><h1>Cards unavailable</h1><p>You do not have permission to view cards in this workspace.</p></div>
  const es = pageLocale === 'es'
  return <div className="space-y-6"><div className="flex flex-wrap items-center justify-between gap-3"><h1 className="text-2xl font-bold">{es ? 'Tarjetas' : 'Cards'}</h1>{result.data.canCreate && <Link className={buttonVariants()} href={`${base}/new`}>{es ? 'Crear tarjeta' : 'Create card'}</Link>}</div>
    {result.data.cards.length === 0 ? <p>{es ? 'No hay tarjetas todavía.' : 'No cards yet.'}</p> : <ul className="space-y-3">{result.data.cards.map(card => <li key={card.id}><Link href={`${base}/${encodeURIComponent(card.id)}`}>{card.name}</Link><span> — {card.currency}</span></li>)}</ul>}
  </div>
}
