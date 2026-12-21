import { createFileRoute } from '@tanstack/react-router'
import { PromotionalWithdrawalForm } from '../components/PromotionalWithdrawalForm'
import { handlePromotionalWithdrawal } from '../server/promotional-withdrawal'

export const Route = createFileRoute('/unsubscribe_')({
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
  component: UnsubscribePage,
})

function UnsubscribePage() {
  return <PromotionalWithdrawalForm />
}
