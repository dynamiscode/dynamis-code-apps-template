import { createFileRoute } from '@tanstack/react-router'
import { PromotionalWithdrawalForm } from '../../components/PromotionalWithdrawalForm'
import { handlePromotionalWithdrawal } from '../../server/promotional-withdrawal'

export const Route = createFileRoute('/unsubscribe/$token')({
  head: () => ({
    meta: [
      { title: 'Promotional email permission' },
      { name: 'referrer', content: 'no-referrer' },
    ],
  }),
  headers: () => ({
    'Referrer-Policy': 'no-referrer',
    'Cache-Control': 'private, no-store',
  }),
  server: { handlers: { POST: ({ request }) => handlePromotionalWithdrawal(request) } },
  component: LegacyUnsubscribePage,
})

function LegacyUnsubscribePage() {
  const { token } = Route.useParams()
  return <PromotionalWithdrawalForm pathToken={token} />
}
