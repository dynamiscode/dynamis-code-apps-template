import { expect, mock, test } from 'bun:test'
import { chromium } from 'playwright'

let mutationStatus = 201
let previewStatus = 200
let historyAvailable = true
let stockStatus = 200
let canConsume = true
const requests = []
const original = { id: 1, quantity: 2, effectiveOn: '2026-12-01', reason: 'Supplies', categoryId: 'category', classification: 'variable', amounts: [{ currency: 'USD', amountMinor: '1250' }] }
mock.module('@tanstack/react-start/server', () => ({ getCookies: () => ({ session: 'session', csrf: 'token' }) }))
mock.module('./private-ui', () => ({
  publicOrigin: 'https://example.test', sessionCookieName: 'session', csrfCookieName: 'csrf',
  fetchAuthed: async (_context, request) => {
    requests.push(request)
    if (request.path.endsWith('/preview')) return Response.json(previewStatus === 200 ? { amounts: [{ currency: 'USD', amountMinor: '9007199254740993' }, { currency: 'JPY', amountMinor: '3' }], stock: { unit: 'item', quantity: 3, revision: 5 } } : { code: 'inventory_backdated_cost_conflict' }, { status: previewStatus })
    if (request.method === 'POST') return Response.json(mutationStatus === 201 ? { id: 'new' } : { code: 'inventory_backdated_cost_conflict' }, { status: mutationStatus })
    if (request.path.endsWith('/shell-context')) return Response.json({ user: { theme: 'dark' } })
    if (request.path.endsWith('/stock')) return stockStatus === 200 ? Response.json({ canConsume, stock: { unit: 'item', quantity: 5, revision: 4 } }) : new Response(null, { status: stockStatus })
    if (request.path.endsWith('/categories')) return Response.json({ canRead: true, categories: [{ id: 'category', name: 'Supplies', archived: false }] })
    if (request.path.endsWith('/currencies')) return Response.json({ canRead: true, currencies: [{ code: 'USD', decimals: 2 }, { code: 'JPY', decimals: 0 }] })
    if (request.path.endsWith('/consumptions')) return historyAvailable ? Response.json({ consumptions: [original] }) : new Response(null, { status: 503 })
    return new Response(null, { status: 404 })
  },
}))
const { handleConsumptionMutation } = await import('./consumption-native')
const fields = { csrf: 'token', locale: 'en', entry: 'item', operationKey: 'operation', quantity: '2', effectiveOn: '2026-12-02', reason: 'Use supplies', categoryId: 'category', classification: 'variable' }
const submit = extra => { const form = new FormData(); for (const [key, value] of Object.entries({ ...fields, ...extra })) form.set(key, value); return handleConsumptionMutation(new Request('https://example.test/workspaces/1/catalog', { method: 'POST', headers: { origin: 'https://example.test' } }), '1', form) }

test('review previews exact FIFO amounts and confirm records classified consumption', async () => {
  requests.length = 0
  const review = await submit({ action: 'consumption-review' })
  const html = await review.text()
  expect(html).toContain('90071992547409.93 USD')
  expect(html).toContain('3 JPY')
  expect(html).toContain('<dt>Current stock</dt><dd>5 item</dd>')
  expect(html).toContain('<dt>Resulting stock</dt><dd>3 item</dd>')
  expect(html).toContain('<dt>Stock revision</dt><dd>4</dd>')
  expect(html).toContain('name="expectedRevision" value="4"')
  expect(requests.filter(item => item.method === 'POST').map(item => item.path)).toEqual(['/_internal/ui/v1/workspaces/1/catalog/item/stock/consumptions/preview'])
  expect(JSON.parse(requests.find(item => item.path.endsWith('/preview')).body)).toEqual({ quantity: 2, effectiveOn: '2026-12-02', reason: 'Use supplies', categoryId: 'category', classification: 'variable', expectedRevision: 4 })
  const success = await submit({ action: 'consumption-confirm', expectedRevision: '4' })
  expect(await success.text()).toContain('classified expense were recorded')
  expect(JSON.parse(requests.findLast(item => item.method === 'POST' && !item.path.endsWith('/preview')).body)).toEqual({ quantity: 2, effectiveOn: '2026-12-02', reason: 'Use supplies', categoryId: 'category', classification: 'variable', expectedRevision: 4, operationKey: 'operation' })
})

test('backdated conflict preserves draft and gives a recovery path', async () => {
  mutationStatus = 409
  const response = await submit({ action: 'consumption-confirm', expectedRevision: '4' })
  const html = await response.text()
  expect(response.status).toBe(409)
  expect(html).toContain('choose a later date or reconcile inventory history')
  expect(html).toContain('value="Use supplies"')
  expect(html).toContain('value="operation"')
  mutationStatus = 201
})

test('correction review shows original amount and sends reversal without new consumption fields', async () => {
  requests.length = 0
  const review = await submit({ action: 'consumption-review', consumptionId: '1', quantity: '', categoryId: '', classification: '' })
  const html = await review.text()
  expect(html).toContain('Original expense to reverse')
  expect(html).toContain('12.50 USD')
  expect(html).toContain('<dt>Current stock</dt><dd>5 item</dd>')
  expect(html).toContain('<dt>Resulting stock</dt><dd>7 item</dd>')
  expect(html).toContain('<dd>2026-12-01</dd>')
  expect(html).toContain('<dd>Supplies</dd>')
  expect(requests.some(item => item.path.endsWith('/preview'))).toBe(false)
  await submit({ action: 'consumption-confirm', consumptionId: '1', expectedRevision: '4' })
  const post = requests.find(item => item.method === 'POST')
  expect(post.path).toEndWith('/consumptions/1/corrections')
  expect(JSON.parse(post.body)).toEqual({ effectiveOn: '2026-12-02', reason: 'Use supplies', expectedRevision: 4, operationKey: 'operation' })
})

test('unavailable history and invalid quantity preserve draft without writing', async () => {
  historyAvailable = false
  const unavailableResponse = await submit({ action: 'consumption-review' })
  const unavailable = await unavailableResponse.text()
  expect(unavailableResponse.status).toBe(503)
  expect(unavailable).toContain('value="Use supplies"')
  expect(unavailable).toContain('Retry with draft')
  historyAvailable = true
  requests.length = 0
  const invalid = await submit({ action: 'consumption-review', quantity: '1.5' })
  expect(invalid.status).toBe(422)
  expect((await invalid.text())).toContain('value="1.5"')
  expect(requests.some(item => item.method === 'POST')).toBe(false)
})

test('denied and read-only stock access preserve the draft without exposing the form', async () => {
  for (const deniedStatus of [403, 200]) {
    stockStatus = deniedStatus
    canConsume = false
    requests.length = 0
    const response = await submit({ action: 'consumption-start' })
    expect(response.status).toBe(403)
    const html = await response.text()
    expect(html).toContain('value="Use supplies"')
    expect(html).toContain('Retry with draft')
    expect(html).not.toContain('FIFO expense')
    expect(requests.some(item => item.method === 'POST')).toBe(false)
  }
  stockStatus = 503
  canConsume = false
  const unavailableResponse = await submit({ action: 'consumption-start' })
  expect(unavailableResponse.status).toBe(503)
  expect(await unavailableResponse.text()).toContain('Retry with draft')
  stockStatus = 200
  canConsume = true
})

test('native consumption form supports keyboard input without JavaScript on a narrow screen', async () => {
  const html = await (await submit({ action: 'consumption-start' })).text()
  const browser = await chromium.launch({ headless: true })
  try {
    const context = await browser.newContext({ javaScriptEnabled: false, viewport: { width: 360, height: 640 } })
    const page = await context.newPage()
    await page.setContent(html)
    await page.getByLabel('Whole units (new consumption only)').focus()
    await page.keyboard.press('ControlOrMeta+A')
    await page.keyboard.type('3')
    expect(await page.getByLabel('Whole units (new consumption only)').inputValue()).toBe('3')
    expect(await page.getByRole('button', { name: 'Review', exact: true }).count()).toBe(1)
    expect(await page.locator('form').getAttribute('method')).toBe('post')
    await context.close()
  } finally {
    await browser.close()
  }
})
