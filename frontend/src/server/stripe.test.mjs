import { beforeEach, describe, expect, mock, test } from 'bun:test'

const requests = []
let postStatus = 200
let postBody = {}
let matchReviewStatus = 200
const review = { id: 7, objectType: 'payment_intent', objectId: 'pi_pending', amountMinor: 1000, currency: 'usd', providerStatus: 'succeeded', reconciliationStatus: 'unknown', reviewNote: '', eventCreated: '2021-01-01', stripeAccountId: 'acct', environment: 'test', latestEventId: 'evt', alreadyLinked: false, reconciliationRequired: false, linkedReceivableId: null }
const receivable = { id: 'r1', clientId: 3, engagementId: null, amount: '100.00', currency: 'USD', issueOn: '2020-01-01', dueOn: '', status: 'open', asOf: '', revision: 1 }

mock.module('@tanstack/react-start', () => ({
  createServerFn: () => ({ middleware() { return this }, validator() { return this }, handler(fn) { return fn } }),
}))
mock.module('./middleware', () => ({ sessionMiddleware: () => {} }))
mock.module('./session', () => ({ clearSessionCookies: () => {} }))
mock.module('./private-ui', () => ({
  publicOrigin: 'https://example.test',
  readProblem: async (response) => response.json().catch(() => null),
  loadAuthedGet: async () => ({ status: 'ok', data: { connection: { connected: false, accountId: '', environment: '' }, reviews: [review], canManage: true, canRead: true, canReconcile: true, unresolvedProviderRecords: false, page: 1, hasNext: false } }),
  fetchAuthed: async (_context, request) => {
    requests.push(request)
    if (request.method === 'POST') {
      postBody = request.body ? JSON.parse(request.body) : null
      if (request.path.endsWith('/match') && matchReviewStatus !== 200) return Response.json({}, { status: matchReviewStatus })
      if (request.path.endsWith('/match')) return new Response(null, { status: 200 })
      if (postStatus >= 400) return Response.json({}, { status: postStatus })
      if (request.path.endsWith('/stripe')) return Response.json({ endpointToken: 'token value' })
      return new Response(null, { status: postStatus })
    }
    if (request.path.includes('/finance/receivables/r1/receipts')) return Response.json({ receipts: [], outstanding: '100.00', outstandingMinor: '10000', reconciliationRequired: false, currency: 'USD', canRecord: true, canCorrect: true })
    if (request.path.includes('/finance/receivables/r1')) return Response.json({ receivable })
    if (request.path.includes('/finance/receivables?')) return Response.json({ receivables: [receivable], canRead: true, page: 1, hasNext: false })
    if (request.path.includes('/stripe?')) return Response.json({ connection: { connected: false, accountId: '', environment: '' }, reviews: [review], canManage: true, canRead: true, canReconcile: true, unresolvedProviderRecords: false, page: 1, hasNext: false })
    return new Response(null, { status: 404 })
  },
}))
const { connectStripe, disconnectStripe, reconcileStripeReview, reviewStripeEvidence, submitStripeEvidence, loadStripeMatchPage, reviewStripeMatch, confirmStripeMatch } = await import('./stripe')
const context = { session: 'session', csrfCookie: 'token', origin: 'https://example.test', requestId: 'r1' }

beforeEach(() => { requests.length = 0; postStatus = 200; postBody = {}; matchReviewStatus = 200 })

describe('stripe server functions', () => {
  test('connect validates fields, forwards the secret body and returns the webhook URL', async () => {
    const invalid = await connectStripe({ context, data: { workspaceId: 1, csrf: 'token', environment: '', apiKey: '', webhookSecret: '', locale: 'en' } })
    expect(invalid.status).toBe(422)
    expect(requests).toHaveLength(0)
    const connected = await connectStripe({ context, data: { workspaceId: 1, csrf: 'token', environment: 'test', apiKey: 'rk_test', webhookSecret: 'whsec', locale: 'en' } })
    expect(connected.ok).toBe(true)
    expect(connected.webhookURL).toBe('https://example.test/webhooks/stripe/token%20value')
    expect(connected.events).toContain('payment_intent.succeeded')
    expect(postBody).toEqual({ environment: 'test', apiKey: 'rk_test', webhookSecret: 'whsec' })
    await disconnectStripe({ context, data: { workspaceId: 1, csrf: 'token', locale: 'en' } })
    expect(requests.at(-1).path).toBe('/_internal/ui/v1/workspaces/1/stripe/disconnect')
    await reconcileStripeReview({ context, data: { workspaceId: 1, csrf: 'token', reviewId: '7', status: 'reviewed', note: 'checked', locale: 'en' } })
    expect(requests.at(-1).path).toBe('/_internal/ui/v1/workspaces/1/stripe/reviews/7/reconcile')
    expect(postBody).toEqual({ status: 'reviewed', note: 'checked' })
  })

  test('evidence review validates fields and confirmation sends operation key and attestation', async () => {
    const draft = { accountId: 'acct', environment: 'test', objectType: 'charge', objectId: 'ch', eventId: 'evt', paymentIntentId: 'pi', evidenceReference: 'ref', reason: 'reason' }
    const missing = await reviewStripeEvidence({ context, data: { workspaceId: 1, draft: { ...draft, accountId: '' }, operationKey: 'op', locale: 'en' } })
    expect(missing.status).toBe(422)
    const reviewResult = await reviewStripeEvidence({ context, data: { workspaceId: 1, draft, operationKey: 'op', locale: 'en' } })
    expect(reviewResult.status).toBe(200)
    const unconfirmed = await submitStripeEvidence({ context, data: { workspaceId: 1, csrf: 'token', draft, operationKey: 'op', attested: false, locale: 'en' } })
    expect(unconfirmed.status).toBe(422)
    expect(requests).toHaveLength(0)
    const accepted = await submitStripeEvidence({ context, data: { workspaceId: 1, csrf: 'token', draft, operationKey: 'op', attested: true, locale: 'en' } })
    expect(accepted.ok).toBe(true)
    expect(postBody).toEqual({ ...draft, operationKey: 'op', attested: true })
    expect(requests[0].path).toBe('/_internal/ui/v1/workspaces/1/stripe/review-evidence')
    postStatus = 400
    const rejected = await submitStripeEvidence({ context, data: { workspaceId: 1, csrf: 'token', draft, operationKey: 'op', attested: true, locale: 'en' } })
    expect(rejected.ok).toBe(false)
    expect(rejected.retryConfirm).toBe(false)
    postStatus = 503
    const unknown = await submitStripeEvidence({ context, data: { workspaceId: 1, csrf: 'token', draft, operationKey: 'op', attested: true, locale: 'en' } })
    expect(unknown.retryConfirm).toBe(true)
  })

  test('match page, review and confirmation preserve the operation key and confirmation contract', async () => {
    const page = await loadStripeMatchPage({ context, data: { workspaceId: 1, page: 1, reviewId: '7', receivablePage: 1, locale: 'en' } })
    expect(page.status).toBe(200)
    expect(page.receivables.receivables[0].id).toBe('r1')
    const draft = { receivableId: 'r1', amount: '10.00', currency: 'usd', collectedOn: '2021-01-01', reason: 'Historical', operationKey: 'operation' }
    const reviewed = await reviewStripeMatch({ context, data: { workspaceId: 1, page: 1, reviewId: '7', receivablePage: 1, draft, locale: 'en' } })
    expect(reviewed.status).toBe(200)
    expect(reviewed.review.latestEventId).toBe('evt')
    expect(reviewed.review.expectedOutstandingMinor).toBe('10000')
    expect(reviewed.review.outstanding).toBe('100.00')
    const confirmed = await confirmStripeMatch({ context, data: { workspaceId: 1, csrf: 'token', reviewId: '7', draft, latestEventId: 'evt', expectedOutstandingMinor: '10000', locale: 'en' } })
    expect(confirmed.ok).toBe(true)
    const post = requests.findLast(item => item.method === 'POST')
    expect(post.path).toBe('/_internal/ui/v1/workspaces/1/stripe/reviews/7/match')
    expect(postBody).toEqual({ receivableId: 'r1', amount: '10.00', currency: 'usd', collectedOn: '2021-01-01', reason: 'Historical', operationKey: 'operation', latestEventId: 'evt', expectedOutstandingMinor: '10000' })
    matchReviewStatus = 503
    const unknown = await confirmStripeMatch({ context, data: { workspaceId: 1, csrf: 'token', reviewId: '7', draft, latestEventId: 'evt', expectedOutstandingMinor: '10000', locale: 'en' } })
    expect(unknown.retryConfirm).toBe(true)
    const missing = await confirmStripeMatch({ context, data: { workspaceId: 1, csrf: 'token', reviewId: '7', draft, latestEventId: '', expectedOutstandingMinor: '', locale: 'en' } })
    expect(missing.status).toBe(422)
  })
})
