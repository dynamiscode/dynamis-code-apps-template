import { expect, mock, test } from 'bun:test'
import { chromium } from 'playwright'

let postStatus = 201
let fileResult = { canRead: true, files: [{ id: 'abc123', name: 'Receipt' }], total: 1, page: 1, limit: 100 }
const lotResult = { uncostedQuantity: 3, stock: { revision: 4, unit: 'item' }, currencies: [{ code: 'USD', decimals: 2 }], sources: [{ movementId: 11, kind: 'opening', effectiveOn: '2026-01-01', reason: 'opening', quantity: 3, availableQuantity: 1 }, { movementId: 12, kind: 'adjustment', effectiveOn: '2026-01-02', reason: 'count', quantity: 2, availableQuantity: 2 }], lots: [{ id: 7, quantity: 2, acquiredOn: '2026-01-01', reference: 'receipt', reason: 'Original reason', currency: 'USD', unitCostMinor: '125', evidenceAvailable: false, sources: [{ movementId: 11, quantity: 2 }] }] }
const requests = []
mock.module('@tanstack/react-start/server', () => ({ getCookies: () => ({ session: 'session', csrf: 'token' }) }))
mock.module('./private-ui', () => ({
  publicOrigin: 'https://example.test', sessionCookieName: 'session', csrfCookieName: 'csrf',
  fetchAuthed: async (_context, request) => {
    requests.push(request)
    if (request.method === 'POST') {
      const body = JSON.parse(request.body)
      if (!request.path.endsWith('/corrections') && 'effectiveOn' in body) return new Response(null, { status: 400 })
      return new Response(null, { status: postStatus })
    }
    if (request.path.includes('/files?')) return fileResult === null ? new Response(null, { status: 404 }) : Response.json(fileResult)
    return Response.json(lotResult)
  },
}))
const { handleCostLotMutation } = await import('./cost-lot-native')
const fields = { csrf: 'token', locale: 'en', entry: 'item', operationKey: 'operation', quantity: '2', unitCost: '1.25', currency: 'USD', acquiredOn: '2026-01-01', reference: 'receipt', reason: 'opening stock', attested: 'yes', 'source-11': '1', 'source-12': '1' }
const submit = extra => { const form = new FormData(); for (const [key, value] of Object.entries({ ...fields, ...extra })) form.set(key, value); return handleCostLotMutation(new Request('https://example.test/workspaces/1/catalog', { method: 'POST', headers: { origin: 'https://example.test' } }), '1', form) }

test('review requires attestation and preserves a valid draft without recording', async () => {
  requests.length = 0
  const invalid = await submit({ action: 'cost-lot-review', attested: '' })
  expect(invalid.status).toBe(422)
  expect(await invalid.text()).toContain('value="1.25"')
  const review = await submit({ action: 'cost-lot-review' })
  const html = await review.text()
  expect(html).toContain('Review stock cost')
  expect(html).toContain('name="expectedRevision" value="4"')
  expect(requests.some(request => request.method === 'POST')).toBe(false)
  const edit = await (await submit({ action: 'cost-lot-start', evidenceFileId: 'abc123' })).text()
  expect(edit).toContain('Receipt (abc123)')
  expect(edit).toContain('value="abc123" selected')
  expect(edit).toContain('Evidence unavailable')
})

test('unavailable or malformed files preserve the draft without presenting a chooser', async () => {
  fileResult = null
  const unavailable = await (await submit({ action: 'cost-lot-edit', evidenceFileId: 'abc123' })).text()
  expect(unavailable).toContain('value="abc123" selected')
  expect(unavailable).toContain('Remove evidence')
  expect(unavailable).toContain('value="1.25"')
  fileResult = { canRead: true, files: null, total: 1, page: 1, limit: 100 }
  const malformed = await (await submit({ action: 'cost-lot-review', evidenceFileId: 'abc123' })).text()
  expect(malformed).toContain('value="abc123" selected')
  expect(malformed).toContain('Remove evidence')
  expect(malformed).toContain('value="1.25"')
  fileResult = { canRead: true, files: [{ id: 'abc123', name: 'Receipt' }], total: 1, page: 1, limit: 100 }
})

test('correction review shows the original and proposed details', async () => {
  const response = await submit({ action: 'cost-lot-review', lotId: '7', effectiveOn: '2026-02-01', unitCost: '2.50' })
  const html = await response.text()
  expect(html).toContain('Current lot')
  expect(html).toContain('1.25 USD')
  expect(html).toContain('Original reason')
  expect(html).toContain('Evidence unavailable')
  expect(html).toContain('Proposed correction')
  expect(html).toContain('2.50 USD')
  expect(html).toContain('2026-02-01')
})

test('correction review uses each configured currency precision without rounding int64 costs', async () => {
  const original = { ...lotResult.lots[0] }
  const currencies = lotResult.currencies
  try {
    lotResult.currencies = [{ code: 'USD', decimals: 3 }, { code: 'JPY', decimals: 2 }, { code: 'CAD', decimals: 0 }]
    for (const { currency, minor, current, proposedCurrency, proposed } of [
      { currency: 'CAD', minor: '125', current: '125 CAD', proposedCurrency: 'USD', proposed: '1.250' },
      { currency: 'JPY', minor: '125', current: '1.25 JPY', proposedCurrency: 'CAD', proposed: '2' },
      { currency: 'USD', minor: '9223372036854775807', current: '9223372036854775.807 USD', proposedCurrency: 'JPY', proposed: '2.50' },
      { currency: 'USD', minor: '1', current: '0.001 USD', proposedCurrency: 'USD', proposed: '0.010' },
      { currency: 'CAD', minor: '9223372036854775807', current: '9223372036854775807 CAD', proposedCurrency: 'USD', proposed: '9223372036854775.807' },
    ]) {
      Object.assign(lotResult.lots[0], { currency, unitCostMinor: minor })
      const response = await submit({ action: 'cost-lot-review', lotId: '7', effectiveOn: '2026-02-01', currency: proposedCurrency, unitCost: proposed })
      expect(response.status).toBe(200)
      const html = await response.text()
      const [currentSection, proposedSection] = html.split('Proposed correction')
      expect(currentSection).toContain(current)
      expect(proposedSection).toContain(`${proposed} ${proposedCurrency}`)
    }
  } finally {
    Object.assign(lotResult.lots[0], original)
    lotResult.currencies = currencies
  }
})

test('Spanish correction review formats both amounts with commas and preserves the draft', async () => {
  const response = await submit({ action: 'cost-lot-review', lotId: '7', effectiveOn: '2026-02-01', locale: 'es', unitCost: '2,5' })
  expect(response.status).toBe(200)
  const html = await response.text()
  const [currentSection, proposedSection] = html.split('Corrección propuesta')
  expect(currentSection).toContain('1,25 USD')
  expect(proposedSection).toContain('2,50 USD')
  expect(html).toContain('name="unitCost" value="2,5"')
})

test('correction review preserves the draft when either currency precision is unavailable', async () => {
  const currencies = lotResult.currencies
  requests.length = 0
  try {
    for (const available of [
      [{ code: 'CAD', decimals: 0 }],
      [{ code: 'USD', decimals: 2 }],
    ]) {
      lotResult.currencies = available
      const response = await submit({ action: 'cost-lot-review', lotId: '7', effectiveOn: '2026-02-01', currency: 'CAD', unitCost: '2' })
      expect(response.status).toBe(422)
      const html = await response.text()
      expect(html).toMatch(/role="alert"[^>]*>[^<]*(currency|precision)/i)
      expect(html).toContain('value="2"')
      expect(html).toContain('CAD')
      expect(html).toContain('value="operation"')
      expect(html).not.toContain('Proposed correction')
    }
    expect(requests.some(request => request.method === 'POST')).toBe(false)
  } finally {
    lotResult.currencies = currencies
  }
})

test('each source quantity control has a distinct accessible movement name', async () => {
  const response = await submit({ action: 'cost-lot-edit', 'source-99': '3' })
  const browser = await chromium.launch({ headless: true })
  try {
    const page = await browser.newPage()
    await page.setContent(await response.text())
    const first = page.getByRole('spinbutton', { name: /(?=.*quantity)(?=.*\b11\b)/i, description: /(?=.*2026-01-01)(?=.*opening)(?=.*unallocated)(?=.*\b1\b)/i })
    const second = page.getByRole('spinbutton', { name: /(?=.*quantity)(?=.*\b12\b)/i, description: /(?=.*2026-01-02)(?=.*adjustment)(?=.*count)(?=.*unallocated)(?=.*\b2\b)/i })
    const unavailable = page.getByRole('spinbutton', { name: 'Quantity from unavailable movement 99', exact: true })
    expect(await first.count()).toBe(1)
    expect(await second.count()).toBe(1)
    expect(await unavailable.count()).toBe(1)
    expect(await first.getAttribute('name')).toBe('source-11')
    expect(await second.getAttribute('name')).toBe('source-12')
    expect(await unavailable.inputValue()).toBe('3')
    expect(await unavailable.getAttribute('name')).toBe('source-99')
  } finally {
    await browser.close()
  }
})

test('record confirmation sends the create contract without correction-only fields', async () => {
  postStatus = 201
  const response = await submit({ action: 'cost-lot-confirm', expectedRevision: '4' })
  expect(response.status).toBe(200)
  expect(await response.text()).toContain('The stock cost was recorded')
  const request = requests.findLast(item => item.method === 'POST')
  expect(JSON.parse(request.body)).not.toHaveProperty('effectiveOn')
  expect(JSON.parse(request.body).sources).toEqual([{ movementId: 11, quantity: 1 }, { movementId: 12, quantity: 1 }])
})

test('conflict preserves correction draft and operation key', async () => {
  postStatus = 409
  const response = await submit({ action: 'cost-lot-confirm', lotId: '7', effectiveOn: '2026-02-01', expectedRevision: '4' })
  const html = await response.text()
  expect(response.status).toBe(409)
  expect(html).toContain('lot was consumed')
  expect(html).toContain('value="operation"')
  expect(html).toContain('value="1.25"')
  const request = requests.findLast(item => item.method === 'POST')
  expect(request.path).toEndWith('/cost-lots/7/corrections')
  expect(JSON.parse(request.body).attested).toBe(true)
  expect(JSON.parse(request.body).sources).toEqual([{ movementId: 11, quantity: 1 }, { movementId: 12, quantity: 1 }])
})
 
test('review rejects missing or excessive source quantities without posting', async () => {
  requests.length = 0
  for (const extra of [{ 'source-11': '', 'source-12': '' }, { 'source-11': '2', 'source-12': '' }, { 'source-11': '1', 'source-12': '2' }, { 'source-11': '1', 'source-12': '', 'source-99': '1' }]) {
    const response = await submit({ action: 'cost-lot-review', ...extra })
    expect(response.status).toBe(422)
  }
  expect(requests.some(request => request.method === 'POST')).toBe(false)
  const review = await submit({ action: 'cost-lot-review' })
  const html = await review.text()
  expect(html).toContain('name="source-11" value="1"')
  expect(html).toContain('name="source-12" value="1"')
})
