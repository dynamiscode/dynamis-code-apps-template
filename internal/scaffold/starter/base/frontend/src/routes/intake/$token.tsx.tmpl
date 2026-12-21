import { useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { PublicIntake } from '../../components/PublicIntake'
import { publicIntakeOptions } from '../../server/intake'
import { RoutePending } from '../../lib/route-boundaries'

export const Route = createFileRoute('/intake/$token')({
  validateSearch: (search: Record<string, unknown>) => ({
    ...(typeof search.entry === 'string' || typeof search.entry === 'number' ? { entry: String(search.entry) } : {}),
    ...(typeof search.price === 'string' || typeof search.price === 'number' ? { price: String(search.price) } : {}),
  }),
  loader: ({ params, context }) => context.queryClient.query(publicIntakeOptions(params.token)),
  pendingComponent: RoutePending,
  head: () => ({
    meta: [
      { title: 'Contact us' },
      { name: 'referrer', content: 'no-referrer' },
    ],
  }),
  headers: () => ({
    'Referrer-Policy': 'no-referrer',
    'Cache-Control': 'private, no-store',
  }),
  component: PublicIntakePage,
})

function PublicIntakePage() {
  const loaderData = Route.useLoaderData()
  const { token } = Route.useParams()
  const search = Route.useSearch()
  const { data: queryData } = useSuspenseQuery(publicIntakeOptions(token))
  return <PublicIntake mode="path" token={token} initial={queryData ?? loaderData} entry={search.entry ?? ''} price={search.price ?? ''} />
}
