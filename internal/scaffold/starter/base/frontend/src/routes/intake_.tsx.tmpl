import { createFileRoute } from '@tanstack/react-router'
import { PublicIntake } from '../components/PublicIntake'

export const Route = createFileRoute('/intake_')({
  validateSearch: (search: Record<string, unknown>) => ({
    entry: typeof search.entry === 'string' || typeof search.entry === 'number' ? String(search.entry) : '',
    price: typeof search.price === 'string' || typeof search.price === 'number' ? String(search.price) : '',
  }),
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
  component: FragmentIntakePage,
})

function FragmentIntakePage() {
  const search = Route.useSearch()
  return <PublicIntake mode="fragment" entry={search.entry} price={search.price} />
}
