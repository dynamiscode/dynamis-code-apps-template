import { expect, mock, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

let search, data
const useParams = () => ({ workspaceId: '1', cardId: '2' })
mock.module('@tanstack/react-router', () => ({
  getRouteApi: () => ({ useLoaderData: () => ({ shell: { user: { locale: 'es' } } }) }),
  useParams,
  createFileRoute: () => options => ({
    options,
    useSearch: () => search,
    useLoaderData: () => ({ status: 'ok', csrf: 'test', data }),
    useParams,
  }),
  useNavigate: () => () => {},
  useRouter: () => ({}),
  Link: ({ href, children }) => createElement('a', { href }, children),
}))
mock.module('../../../../../lib/auth-redirects', () => ({ goToLogin() {}, throwSignedOut() {} }))
mock.module('../../../../../server/finance-cards', () => ({ loadCardDetail() {}, reviewCard() {}, saveCard() {} }))
mock.module('../../../../../server/finance-card-statement', () => ({ loadCardStatementForm() {}, previewCardStatement() {}, saveCardStatement() {} }))
const { Route } = await import('./$cardId.tsx')

function render(params, write = true) {
  search = params
  data = {
    card: { name: 'Visa', currentLiability: '12,00', openingAmount: '10,00', currency: 'EUR' },
    canPay: write, canConfirmStatement: write, canCorrect: write,
    corrections: [], cardPurchases: [], statements: [], payments: [],
  }
  return renderToStaticMarkup(createElement(Route.options.component))
}

test('card activity has no active forms and keeps the selected history', () => {
  const activity = render({ activity: 'payments' })
  expect(activity).toContain('Pagos registrados')
  expect(activity).not.toContain('Extractos comparados')
  expect(activity).not.toContain('<form')
  expect(activity).toContain('record-card-payment')
})

test('statement starts without adjustment or correction and rejects unauthorized deep links', () => {
  const statement = render({ action: 'statement' })
  expect(statement).toContain('statement-balance')
  expect(statement).not.toContain('statement-adjustment')
  expect(statement).not.toContain('correction-amount')
  expect(render({ action: 'correction' })).toContain('correction-amount')
  for (const action of ['statement', 'payment', 'correction']) {
    const denied = render({ action }, false)
    expect(denied).toContain('Acción no disponible')
    expect(denied).not.toContain('<form')
  }
})
