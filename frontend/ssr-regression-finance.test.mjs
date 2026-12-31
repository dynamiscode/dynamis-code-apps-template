import { waitForSignIn } from './browser-smoke.mjs'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { after, before, test } from 'node:test'
import { DatabaseSync } from 'node:sqlite'
import { createServer, request as httpRequest } from 'node:http'
import { encodeKey } from './ssr-regression-ids.mjs'
import {
  action,
  appFixture,
  assertNoOverflow,
  complete,
  credential,
  go,
  member,
  openPage,
  owner,
  password,
  port,
  setupHarness,
  signIn,
  teardownHarness,
  wait,
  waitVisible,
} from './ssr-regression-harness.mjs'

before(setupHarness)
after(teardownHarness)

function get(dbPath, sql, ...params) {
  const db = new DatabaseSync(dbPath)
  try {
    db.exec('PRAGMA busy_timeout = 5000')
    return db.prepare(sql).get(...params)
  } finally {
    db.close()
  }
}

function run(dbPath, sql, ...params) {
  const db = new DatabaseSync(dbPath)
  try {
    db.exec('PRAGMA busy_timeout = 5000')
    return db.prepare(sql).run(...params)
  } finally {
    db.close()
  }
}

function workspaceId(dbPath) {
  return get(dbPath, `SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id=wm.user_id WHERE u.email=?`, owner).id
}

function setGrants(dbPath, workspace, grants) {
  run(dbPath, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, JSON.stringify(grants), workspace)
}

async function hydrated(page, selector = 'form, main, button, input, select') {
  await page.waitForLoadState('load')
  await page.waitForFunction((query) => {
    const element = document.querySelector(query)
    if (!element) return false
    return Object.keys(element).some((key) => key.startsWith('__reactFiber') || key.startsWith('__reactProps'))
  }, selector, { timeout: 30000 })
}

async function downloadFrom(page, trigger) {
  for (let attempt = 0; ; attempt++) {
    try {
      const [download] = await Promise.all([
        page.waitForEvent('download', { timeout: 15000 }),
        trigger.click(),
      ])
      return download
    } catch (error) {
      if (error.name !== 'TimeoutError' || attempt >= 2) throw error
    }
  }
}

async function selectBalance(page, base, task, record) {
  await go(page, base)
  const trigger = page.getByRole('button', { name: 'Record', exact: true })
  await trigger.click()
  const dialog = page.getByRole('dialog', { name: 'Record an operation' })
  await dialog.getByRole('button', { name: 'Planned expenses, loans and accounts' }).click()
  await dialog.getByRole('link', { name: 'Create account' }).focus()
  await page.keyboard.press('Escape')
  await dialog.waitFor({ state: 'hidden' })
  await wait(page, `document.activeElement?.textContent === 'Record'`, 'Record did not regain focus')
  await trigger.click()
  await dialog.getByRole('button', { name: 'New receivable or bill' }).click()
  await dialog.getByRole('link', { name: task, exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
  await page.getByRole('main').getByRole('link', { name: record }).click()
}

async function createAccount(page, origin, workspace, { name, amount, date, reference = 'Opening evidence' }) {
  return action(page, 'create account', async () => {
    await go(page, `${origin}/workspaces/${workspace}/finance/accounts/new`)
    await page.locator('#account-name').fill(name)
    await page.locator('#account-currency').selectOption({ value: 'USD' })
    await page.locator('#account-amount').fill(amount)
    await page.locator('#account-date').fill(date)
    await page.locator('#account-reference').fill(reference)
    await page.locator('form:has(#account-name) button[type="submit"]').click()
    await wait(page, `document.body.textContent.includes('Account saved.')`, 'account creation failed', 15000)
  })
}

async function sessionCookies(context, origin) {
  const cookies = await context.cookies(origin)
  const session = cookies.find(cookie => cookie.name === 'session')
  const csrf = cookies.find(cookie => cookie.name === 'csrf')
  assert.ok(session && csrf, 'missing session or CSRF cookie')
  return { session, csrf }
}

async function privateApi(context, origin, backend, workspace, path, method, body) {
  const { session, csrf } = await sessionCookies(context, origin)
  const response = await fetch(`${backend}/_internal/ui/v1/workspaces/${workspace}${path}`, {
    method,
    headers: {
      Authorization: `Bearer ${credential}`,
      Accept: 'application/json, application/problem+json',
      Cookie: `session=${session.value}`,
      'X-CSRF-Token': csrf.value,
      Origin: origin,
      'Content-Type': 'application/json',
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  const text = await response.text()
  return { status: response.status, text, json: () => JSON.parse(text) }
}

function receivableProxy(proxyPort, dropCorrection, denySupplier = { value: false }, providerFailure = { value: '' }, dropCredit = { value: false }) {
  let target
  const server = createServer((request, response) => {
    const { pathname, searchParams } = new URL(request.url, 'http://proxy.invalid')
    const creating = request.method === 'POST' && pathname.endsWith('/finance/receivables')
    if (dropCorrection.denyLookup && (
      (pathname.endsWith('/clients') && searchParams.has('q')) ||
      /\/clients\/[^/]+\/detail$/.test(pathname)
    )) {
      response.writeHead(403)
      response.end()
      return
    }
    if (creating && dropCorrection.denyCreate) {
      response.writeHead(403)
      response.end()
      return
    }
    if (pathname.endsWith('/refunds') && ((request.method === 'GET' && providerFailure.refundHeld) || (request.method === 'POST' && providerFailure.refundDenied))) {
      response.writeHead(request.method === 'GET' ? 409 : 403, { 'content-type': 'application/problem+json' })
      response.end(JSON.stringify({ detail: 'private provider evidence' }))
      return
    }
    if (denySupplier.value && request.method === 'GET' && /\/finance\/suppliers\/[^/]+$/.test(pathname)) {
      response.writeHead(403)
      response.end()
      return
    }
    const upstream = new URL(target)
    const proxyRequest = httpRequest({
      hostname: upstream.hostname,
      port: upstream.port,
      path: request.url,
      method: request.method,
      headers: { ...request.headers, host: upstream.host },
    }, upstreamResponse => {
      if (request.method === 'POST' && (pathname.endsWith('/provider-collections') || pathname.endsWith('/refunds')) && upstreamResponse.statusCode === 201 && providerFailure.value) {
        const failure = providerFailure.value
        providerFailure.value = ''
        upstreamResponse.resume()
        if (failure === 'disconnect') response.destroy()
        else {
          response.writeHead(502, { 'content-type': 'text/plain' })
          response.end('bad gateway')
        }
        return
      }
      if (creating && upstreamResponse.statusCode < 300 && dropCorrection.holdCreate) {
        upstreamResponse.resume()
        dropCorrection.holdCreate.resolve(() => response.destroy())
        dropCorrection.holdCreate = null
        return
      }
      if (request.method === 'POST' && pathname.includes('/finance/receivables/') && upstreamResponse.statusCode === 200 && dropCorrection.value) {
        dropCorrection.value = false
        upstreamResponse.resume()
        response.writeHead(502, { 'content-type': 'text/plain' })
        response.end('bad gateway')
        return
      }
      if (request.method === 'POST' && pathname.endsWith('/credits') && upstreamResponse.statusCode === 201 && dropCredit.value) {
        dropCredit.value = false
        upstreamResponse.resume()
        response.writeHead(502, { 'content-type': 'text/plain' })
        response.end('bad gateway')
        return
      }
      response.writeHead(upstreamResponse.statusCode || 502, upstreamResponse.headers)
      upstreamResponse.pipe(response)
    })
    proxyRequest.on('error', () => {
      if (response.headersSent) response.destroy()
      else {
        response.writeHead(502, { 'content-type': 'text/plain' })
        response.end('bad gateway')
      }
    })
    request.pipe(proxyRequest)
  })
  return {
    server,
    url: `http://127.0.0.1:${proxyPort}`,
    setTarget(value) { target = value },
    async close() {
      server.closeAllConnections?.()
      await new Promise(resolve => server.close(resolve))
    },
  }
}

for (const app of ['root', 'generated-finance']) {
  test(`SSR interrupted creation ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      const base = `${origin}/workspaces/${workspace}/finance`
      run(db, `INSERT INTO transactions_expense_categories(workspace_id,name) VALUES (?,'Materials')`, workspace)
      const [admin, setup] = await openPage(1280, 900)
      try {
        await signIn(setup, origin)
        await go(setup, `${base}/suppliers/new`)
        await setup.locator('#supplier-name').fill('Oak supplier')
        await setup.locator('form:has(#supplier-name) button[type="submit"]').click()
        await setup.getByText('Supplier saved.').first().waitFor()
        await createAccount(setup, origin, workspace, { name: 'Till', amount: '100.00', date: '2020-01-01' })
      } finally {
        await admin.close()
      }
      const [context, page] = await openPage(360, 812)
      try {
        const grants = ['workspace:read', 'payables:read', 'payables:create', 'finance_accounts:read', 'finance_accounts:create', 'suppliers:read', 'currencies:read', 'expense_categories:read'].map(Permission => ({ Permission }))
        setGrants(db, workspace, grants)
        await page.route('**/*', route => requestAllowed(route, origin))
        await signIn(page, origin, member)
        for (const bill of [true, false]) {
          setGrants(db, workspace, grants)
          const list = bill ? 'payables' : 'expected-expenses'
          const reference = bill ? 'OAK-123' : 'Rent forecast'
          const start = `${base}/${list}/new${bill ? '?filter=paid' : ''}`
          await go(page, start)
          await hydrated(page, '#supplierId')
          await page.locator('#supplierId').selectOption({ label: 'Oak supplier' })
          await page.locator('#amount').fill('50.00')
          await page.locator('#currency').selectOption('USD')
          await page.locator('#dueOn').fill('2020-02-01')
          if (bill) {
            await page.locator('[name=documentNumber]').fill(reference)
            await page.locator('#categoryId').selectOption({ label: 'Materials' })
            await page.locator('#effectiveOn').fill('2020-01-01')
            await page.locator('#reason').fill('Historical bill')
          } else {
            await page.locator('#concept').fill(reference)
            await page.getByRole('button', { name: 'Review forecast' }).click()
            await page.getByRole('heading', { name: 'Review before confirming' }).waitFor()
          }
          let writes = 0
          let blockBeforeSave = false
          const interrupt = async route => {
            if (route.request().method() !== 'POST') return route.continue()
            writes++
            if (!blockBeforeSave) await route.fetch()
            await route.abort()
          }
          await page.route('**/*', interrupt)
          await page.getByRole('button', { name: bill ? 'Save bill' : 'Confirm', exact: true }).click()
          await page.getByRole('heading', { name: bill ? 'Supplier bill creation unconfirmed' : 'Planned expense creation unconfirmed' }).waitFor()
          for (const width of [360, 1280]) {
            await page.setViewportSize({ width, height: 812 })
            await assertNoOverflow(page, `${list} recovery at ${width}`)
            if (process.env.RECOVERY_SCREENSHOTS) await page.screenshot({ path: `${process.env.RECOVERY_SCREENSHOTS}/${app}-${list}-${width}.png`, fullPage: true })
          }
          const details = await page.locator('main').innerText()
          for (const value of ['Oak supplier', reference, '50.00', 'USD', '2020-02-01']) assert.ok(details.includes(value), details)
          const back = page.getByRole('link', { name: bill ? 'Back to payables' : 'Back to expected expenses' })
          if (bill) assert.match(await back.getAttribute('href'), /filter=paid/)
          setGrants(db, workspace, grants.filter(g => g.Permission !== 'payables:create'))
          const popup = page.waitForEvent('popup')
          await page.getByRole('link', { name: bill ? /Check all bills/ : /Check forecast/ }).click()
          const check = await popup
          await check.getByText(reference, { exact: false }).first().waitFor()
          assert.equal(await check.getByRole('link', { name: bill ? 'Record a supplier bill' : 'Plan an expense' }).count(), 0)
          await check.close()
          assert.equal(writes, 1)
          await page.unroute('**/*', interrupt)
          if (bill) {
            setGrants(db, workspace, grants)
            await go(page, start)
            await hydrated(page, '#supplierId')
            await page.locator('#supplierId').selectOption({ label: 'Oak supplier' })
            await page.locator('[name=documentNumber]').fill(reference.toLowerCase())
            await page.getByText('Possible duplicate').waitFor()
            await page.locator('#amount').fill('82.50')
            const duplicate = page.getByRole('link', { name: /OAK-123.*new tab/ })
            const [detail] = await Promise.all([page.waitForEvent('popup'), duplicate.press('Enter')])
            await detail.getByText(reference, { exact: true }).first().waitFor()
            await detail.close()
            assert.equal(page.url(), start)
            assert.equal(await page.locator('#supplierId option:checked').innerText(), 'Oak supplier')
            assert.equal(await page.locator('[name=documentNumber]').inputValue(), reference.toLowerCase())
            assert.equal(await page.locator('#amount').inputValue(), '82.50')
            setGrants(db, workspace, [...grants, { Permission: 'suppliers:create' }])
            await go(page, start)
            await hydrated(page, '#supplierId')
            await page.locator('[name=documentNumber]').fill('CEDAR-42')
            await page.locator('#amount').fill('32.50')
            const search = page.getByRole('searchbox', { name: 'Find supplier by name' })
            await search.fill('Cedar')
            writes = 0
            await page.route('**/*', interrupt)
            await page.getByRole('button', { name: /Create and select/ }).click()
            await page.getByRole('alert').filter({ hasText: /supplier/i }).first().waitFor()
            for (const width of [360, 1280]) {
              await page.setViewportSize({ width, height: 812 })
              await assertNoOverflow(page, `supplier recovery at ${width}`)
              if (process.env.RECOVERY_SCREENSHOTS) await page.screenshot({ path: `${process.env.RECOVERY_SCREENSHOTS}/${app}-supplier-${width}.png`, fullPage: true })
            }
            assert.equal(await page.getByRole('heading', { name: 'Supplier creation unconfirmed' }).count(), 1)
            await search.clear()
            await page.getByRole('alert').getByText('Cedar', { exact: true }).waitFor()
            setGrants(db, workspace, grants)
            await page.getByRole('button', { name: 'Refresh suppliers' }).click()
            await page.locator('#supplierId:focus').waitFor()
            await page.locator('#supplierId').selectOption({ label: 'Oak supplier' })
            await search.fill('Ced')
            await page.locator('#supplierId').selectOption({ label: 'Cedar' })
            assert.equal(await page.locator('[name=documentNumber]').inputValue(), 'CEDAR-42')
            assert.equal(await page.locator('#amount').inputValue(), '32.50')
            assert.equal(await page.getByRole('button', { name: /Create and select/ }).count(), 0)
            assert.equal(writes, 1)
            setGrants(db, workspace, [...grants, { Permission: 'suppliers:create' }])
            await go(page, start)
            await hydrated(page, '#supplierId')
            await page.locator('[name=documentNumber]').fill('PINE-42')
            await page.locator('#amount').fill('19.50')
            await search.fill('Pine')
            blockBeforeSave = true
            writes = 0
            await page.getByRole('button', { name: /Create and select/ }).click()
            const refresh = page.getByRole('button', { name: 'Refresh suppliers' })
            await refresh.click()
            await page.getByText('0 matches', { exact: true }).waitFor()
            const verify = page.getByRole('link', { name: 'Check suppliers (new tab)' })
            assert.equal(await verify.count(), 1)
            const suppliersTab = page.waitForEvent('popup')
            await verify.click()
            const suppliers = await suppliersTab
            await suppliers.getByRole('link', { name: 'Create supplier' }).click()
            await hydrated(suppliers, '#supplier-name')
            await suppliers.locator('#supplier-name').fill('Pine')
            await suppliers.locator('form:has(#supplier-name) button[type="submit"]').click()
            await suppliers.getByText('Supplier saved.').first().waitFor().catch(async error => {
              throw new Error(await suppliers.locator('main').innerText(), { cause: error })
            })
            await suppliers.close()
            await refresh.click()
            await page.locator('#supplierId').selectOption({ label: 'Pine' })
            assert.equal(await page.locator('[name=documentNumber]').inputValue(), 'PINE-42')
            assert.equal(await page.locator('#amount').inputValue(), '19.50')
            assert.equal(writes, 1)
            await page.unroute('**/*', interrupt)
          }
        }
      } finally {
        await context.close()
      }
    }, true)
  })

  test(`SSR provider refund journey ${app}`, { timeout: 900_000 }, async () => {
    const proxyPort = await port()
    const providerFailure = { value: '' }
    const proxy = receivableProxy(proxyPort, { value: false }, { value: false }, providerFailure)
    await new Promise(resolve => proxy.server.listen(proxyPort, '127.0.0.1', resolve))
    try {
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      const now = new Date().toISOString()
      const client = get(db, `INSERT INTO clients(workspace_id,display_name,version,created_at,updated_at) VALUES(?,'Refund client',1,?,?) RETURNING id`, workspace, now, now).id
      const [context, page] = await openPage(320, 800)
      try {
        await signIn(page, origin)
        await go(page, `${origin}/workspaces/${workspace}/finance/receivables/new?clientId=${client}`)
        await page.locator('#amount').fill('100.00')
        await page.locator('#currency').fill('USD')
        await page.locator('#issue').fill('2020-01-01')
        await page.locator('#reason').fill('Historical obligation')
        await page.locator('form:has(input[name="clientId"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Receivable saved.')`, 'receivable not created')
        await page.getByRole('link', { name: 'Identify a collection', exact: true }).click()
        await hydrated(page, 'form:has(input[name="collectedOn"]) input[name="amount"]')
        await page.locator('input[name="amount"]').fill('40.00')
        await page.locator('input[name="collectedOn"]').fill('2021-01-01')
        await page.locator('input[name="providerReference"]').fill('refund-journey-source')
        await page.locator('input[name="reason"]').fill('Historical collection')
        await page.getByRole('button', { name: 'Review collection' }).click()
        const identifyReview = await page.locator('body').innerText()
        assert.match(identifyReview, /40\.00/, `identify review lost amount:\n${identifyReview.slice(-1200)}`)
        assert.match(identifyReview, /2021-01-01/, `identify review lost date:\n${identifyReview.slice(-1200)}`)
        assert.match(identifyReview, /Historical collection/, `identify review lost reason:\n${identifyReview.slice(-1200)}`)
        await page.getByRole('button', { name: 'Confirm', exact: true }).click()
        await page.waitForFunction(() => document.body.textContent.includes('Collection identified.') || !!document.querySelector('#provider-error'), null, { timeout: 15000 })
        const afterIdentify = await page.locator('body').innerText()
        assert.ok(afterIdentify.includes('Collection identified.'), `collection not identified:\n${afterIdentify.slice(-1500)}`)
        await page.getByRole('button', { name: 'View refunds or record a refund' }).click()
        await wait(page, `document.body.textContent.includes('Remaining refundable amount')`, 'refund form did not load')
        assert.match(await page.locator('body').innerText(), /refund-journey-source/)
        assert.equal(await page.locator('input[name="accountId"]').count(), 0, 'transit refund asks for a bank account')
        await page.locator('#refund-amount').fill('not money')
        await page.locator('#refund-effectiveOn').fill('2020-12-31')
        await page.locator('#refund-reference').fill('R'.repeat(201))
        await page.locator('#refund-reason').fill('Historical refund')
        await page.getByRole('button', { name: 'Review refund' }).click()
        await waitVisible(page, '#refund-amount[aria-invalid="true"]', 'refund amount error missing')
        await complete(page, 'refund error page did not load')
        await waitVisible(page, '#refund-amount:focus', 'first invalid refund field did not receive focus')
        assert.equal(await page.locator('#refund-amount').evaluate(element => document.activeElement === element), true, 'first invalid refund field did not receive focus')
        const summary = page.locator('#refund-errors[role="alert"]')
        for (const [field, message] of [
          ['amount', 'Enter a valid positive refund amount.'],
          ['effectiveOn', 'Enter a valid effective date on or after the collection date.'],
          ['reference', 'Enter a reversal reference of at most 200 characters.'],
        ]) {
          const input = page.locator(`#refund-${field}`)
          const errorId = `refund-${field}-error`
          assert.equal(await input.getAttribute('id'), `refund-${field}`)
          assert.equal(await input.getAttribute('aria-invalid'), 'true')
          assert.equal(await input.getAttribute('aria-describedby'), errorId)
          assert.equal(await page.locator(`#${errorId}`).innerText(), message)
          assert.equal(await summary.locator(`a[href="#refund-${field}"]`).count(), 1)
        }
        assert.equal(await page.locator('#refund-amount').inputValue(), 'not money')
        assert.equal(await page.locator('#refund-effectiveOn').inputValue(), '2020-12-31')
        assert.equal(await page.locator('#refund-reference').inputValue(), 'R'.repeat(201))
        assert.equal(await page.locator('#refund-reason').inputValue(), 'Historical refund')
        await summary.locator('a[href="#refund-amount"]').click()
        assert.equal(await page.locator(':focus').getAttribute('name'), 'amount', 'error link did not focus its field')
        run(db, `UPDATE workspaces SET locale = ? WHERE id = ?`, 'de-DE', workspace)
        await page.locator('#refund-amount').fill('5,001')
        await page.locator('#refund-effectiveOn').fill('2021-01-02')
        await page.locator('#refund-reference').fill('refund-journey-reversal')
        await page.getByRole('button', { name: 'Review refund' }).click()
        await waitVisible(page, '#refund-amount[aria-invalid="true"]', 'localized precision error missing')
        assert.equal(await page.locator('#refund-amount').getAttribute('aria-describedby'), 'refund-amount-error')
        assert.equal(await page.locator('#refund-amount-error').innerText(), 'Enter a valid positive refund amount.')
        assert.equal(await page.locator('#refund-errors[role="alert"] a[href="#refund-amount"]').count(), 1)
        assert.equal(await page.locator('#refund-amount').inputValue(), '5,001')
        await page.locator('#refund-amount').fill('5,00')
        await page.getByRole('button', { name: 'Review refund' }).click()
        await wait(page, `document.body.textContent.includes('Review collection refund')`, 'localized refund review missing')
        assert.match(await page.locator('body').innerText(), /5,00/)
        run(db, `UPDATE workspaces SET locale = ? WHERE id = ?`, 'en', workspace)
        await page.getByRole('button', { name: 'Edit refund' }).click()
        await page.locator('#refund-amount').fill('45.00')
        await page.locator('#refund-amount').focus()
        await page.keyboard.press('Tab')
        assert.equal(await page.locator(':focus').getAttribute('name'), 'effectiveOn')
        await page.locator('#refund-effectiveOn').fill('2021-01-02')
        await page.locator('#refund-reference').fill('refund-journey-reversal')
        await page.locator('#refund-reason').fill('Historical refund')
        await page.getByRole('button', { name: 'Review refund' }).focus()
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('Review collection refund')`, 'refund review missing')
        assert.match(await page.locator('body').innerText(), /No provider refund is initiated/)
        await page.getByRole('button', { name: 'Confirm refund' }).click()
        await wait(page, `document.body.textContent.includes('Refund not saved.')`, 'over-refund was not rejected')
        assert.equal(await page.locator('#refund-amount').inputValue(), '45.00')
        assert.equal(await page.locator('#refund-reference').inputValue(), 'refund-journey-reversal')
        assert.equal(await page.locator('#refund-effectiveOn').inputValue(), '2021-01-02')
        assert.equal(await page.locator('#refund-reason').inputValue(), 'Historical refund')
        assert.equal(await page.locator('[aria-invalid="true"]').count(), 0, 'conflict guessed a field error')
        await page.locator('#refund-amount').fill('5.00')
        await page.getByRole('button', { name: 'Review refund' }).click()
        await wait(page, `document.body.textContent.includes('Review collection refund')`, 'denied refund review missing')
        providerFailure.refundDenied = true
        await page.getByRole('button', { name: 'Confirm refund' }).click()
        await wait(page, `document.body.textContent.includes('Refund not saved.')`, 'denied refund was not reported')
        providerFailure.refundDenied = false
        assert.equal(await page.locator('[aria-invalid="true"]').count(), 0, 'denial guessed a field error')
        assert.doesNotMatch(await page.locator('body').innerText(), /private provider evidence/)
        assert.equal(await page.locator('#refund-reference').inputValue(), 'refund-journey-reversal')
        await page.getByRole('button', { name: 'Review refund' }).click()
        await wait(page, `document.body.textContent.includes('Review collection refund')`, 'held refund review missing')
        providerFailure.refundHeld = true
        await page.getByRole('button', { name: 'Confirm refund' }).click()
        await wait(page, `document.body.textContent.includes('Collection or refund history is unavailable and may require reconciliation.')`, 'held refund was not reported')
        providerFailure.refundHeld = false
        assert.equal(await page.locator('[aria-invalid="true"]').count(), 0, 'hold guessed a field error')
        assert.doesNotMatch(await page.locator('body').innerText(), /private provider evidence|refund-journey-source/)
        assert.equal(await page.locator('#refund-reference').inputValue(), 'refund-journey-reversal')
        await page.getByRole('button', { name: 'Review refund' }).click()
        await wait(page, `document.body.textContent.includes('Review collection refund')`, 'unknown refund review missing')
        const refundReview = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Review collection refund' }) })
        const operationKey = await refundReview.locator('input[name="operationKey"]').inputValue()
        providerFailure.value = 'status'
        await page.getByRole('button', { name: 'Confirm refund' }).click()
        await wait(page, `document.body.textContent.includes('Result unknown')`, 'unknown refund result not reported')
        const refundUnknown = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Result unknown' }) })
        assert.equal(await refundUnknown.locator('input[name="operationKey"]').inputValue(), operationKey)
        assert.equal(await page.getByRole('button', { name: 'Retry the same submission' }).count(), 0, 'unknown result allowed a blind retry')
        await page.getByRole('button', { name: 'Review the same submission after checking history' }).click()
        await wait(page, `document.body.textContent.includes('Review the same refund submission')`, 'recovery review missing')
        assert.match(await page.locator('body').innerText(), /refund-journey-reversal/)
        const refundRecovery = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Review the same refund submission' }) })
        assert.equal(await refundRecovery.locator('input[name="operationKey"]').inputValue(), operationKey)
        await page.getByRole('button', { name: 'Retry the same submission' }).click()
        await wait(page, `document.body.textContent.includes('Collection refund recorded.')`, 'refund retry not acknowledged')
        assert.equal(get(db, `SELECT COUNT(*) AS n FROM finance_provider_refunds WHERE workspace_id=? AND reference='refund-journey-reversal'`, workspace).n, 1)
        const refundedCollection = await page.locator('body').innerText()
        assert.match(refundedCollection, /Reversals/)
        assert.match(refundedCollection, /refund-journey-reversal/)
        assert.match(refundedCollection, /A text reference does not verify the original document\./)
        await page.getByRole('button', { name: 'View refunds or record a refund' }).click()
        await wait(page, `document.body.textContent.includes('refund-journey-reversal')`, 'refund history missing')
        assert.match(await page.locator('body').innerText(), /35[.,]00/)
        await assertNoOverflow(page, 'refund journey overflows at 320px')
      } finally {
        await context.close()
      }
    }, true, { wrapBackend: backend => { proxy.setTarget(backend); return proxy.url } })
    } finally {
      await proxy.close()
    }
  })

  test(`SSR collection history pagination and provider reviews ${app}`, { timeout: 900_000 }, async () => {
    const proxyPort = await port()
    const providerFailure = { value: '' }
    const proxy = receivableProxy(proxyPort, { value: false }, { value: false }, providerFailure)
    await new Promise(resolve => proxy.server.listen(proxyPort, '127.0.0.1', resolve))
    try {
      await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      const now = new Date().toISOString()
      const client = get(db, `INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, 'History client', 1, ?, ?) RETURNING id`, workspace, now, now).id
      const [context, page] = await openPage(390, 844)
      try {
        await signIn(page, origin)
        const base = `${origin}/workspaces/${workspace}/finance`
        await createAccount(page, origin, workspace, { name: 'Cursor bank', amount: '100.00', date: '2020-01-01' })
        await go(page, `${base}/receivables/new?clientId=${client}`)
        await page.locator('#amount').fill('1000.00')
        await page.locator('#currency').fill('USD')
        await page.locator('#issue').fill('2020-01-01')
        await page.locator('#reason').fill('Historical')
        await page.locator('form:has(input[name="clientId"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Receivable saved.')`, 'receivable creation failed')
        const detail = page.url().split('?')[0]
        const receivable = get(db, 'SELECT id FROM finance_receivables WHERE workspace_id = ? ORDER BY id DESC LIMIT 1', workspace).id
        const user = get(db, 'SELECT id FROM users WHERE email = ?', owner).id
        const fixture = new DatabaseSync(db)
        try {
          fixture.exec('PRAGMA busy_timeout = 5000; BEGIN')
          fixture.prepare(`INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES(?, 'acct_synthetic', 'test', 'evt_synthetic', 'payment_intent.succeeded', 'payment_intent', 'pi_matched', '2021', '2021', 1, 'usd', 'succeeded')`).run(workspace)
          fixture.prepare(`INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES(?, 'acct_synthetic', 'test', 'evt_unmatched', 'payment_intent.succeeded', 'payment_intent', 'pi_unmatched', '2021', '2021', 1, 'usd', 'succeeded')`).run(workspace)
          fixture.prepare(`INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,provider_status,reconciliation_status,original_event_id,latest_event_id,created_at,updated_at) VALUES(?, 'acct_synthetic', 'test', 'payment_intent', 'pi_matched', 1, 'usd', 'succeeded', 'reviewed', 'evt_synthetic', 'evt_synthetic', '2021', '2021')`).run(workspace)
          const insert = fixture.prepare(`INSERT INTO finance_provider_collections(id,workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at,stripe_evidence_event_id) VALUES(?,?,?,1,'USD','2021-01-01',?,?,?,?,?,'Historical',?,'synthetic',?,'2021',?)`)
          insert.setReadBigInts(true)
          for (let i = 1; i <= 101; i++) {
            const stripe = i === 1 || i === 101
            insert.run(9007199254740992n + BigInt(i), workspace, receivable, stripe ? 'stripe' : 'manual', stripe ? 'acct_synthetic' : '', stripe ? 'test' : '', stripe ? 'payment_intent' : '', i === 1 ? 'pi_matched' : i === 101 ? 'pi_unmatched' : `history-${i}`, `history-${i}`, user, stripe ? (i === 1 ? 'evt_synthetic' : 'evt_unmatched') : null)
          }
          fixture.exec('COMMIT')
        } finally {
          fixture.close()
        }
        await go(page, detail)
        await page.getByRole('link', { name: /View provider review · pi_matched/ }).click()
        await wait(page, `document.body.textContent.includes('Provider status: succeeded; Review status: reviewed')`, 'matched provider review missing')
        await go(page, page.url())
        await wait(page, `document.body.textContent.includes('Provider status: succeeded; Review status: reviewed')`, 'copied matched review URL lost its review')
        await page.getByRole('link', { name: 'More collection history' }).click()
        await wait(page, `document.body.textContent.includes('pi_unmatched')`, 'next collection history page missing')
        assert.doesNotMatch(await page.locator('body').innerText(), /pi_matched/)
        await go(page, page.url())
        await wait(page, `document.body.textContent.includes('pi_unmatched')`, 'copied history URL lost its cursor')
        await page.getByRole('link', { name: /View provider review · pi_unmatched/ }).click()
        await wait(page, `document.body.textContent.includes('No matching provider review.')`, 'unmatched provider review missing')
        await go(page, page.url())
        await wait(page, `document.body.textContent.includes('No matching provider review.')`, 'copied unmatched review URL lost its review')
        await page.getByRole('link', { name: 'Identify a collection' }).click()
        await page.getByRole('link', { name: 'Cancel and return to receivable' }).click()
        await wait(page, `document.body.textContent.includes('pi_unmatched')`, 'collection history page lost across form navigation')
        await page.getByRole('link', { name: 'Identify a collection' }).click()
        await hydrated(page, 'form:has(input[name="providerReference"])')
        await page.locator('input[name="amount"]').fill('1.00')
        await page.locator('input[name="collectedOn"]').fill('2021-01-02')
        await page.locator('input[name="reason"]').fill('Historical')
        await page.locator('input[name="providerReference"]').fill('cancelled-review')
        await page.getByRole('button', { name: 'Review collection' }).click()
        await page.getByRole('link', { name: 'Cancel', exact: true }).click()
        await wait(page, `document.body.textContent.includes('pi_unmatched')`, 'collection history page lost after reviewing a form')
        await complete(page, 'collection history page did not finish loading')
        await hydrated(page, '#expectedOn')
        await page.locator('#expectedOn').fill('2027-01-01')
        await page.getByRole('button', { name: 'Save expected date' }).click()
        await wait(page, `document.body.textContent.includes('Expected collection date saved.') && document.body.textContent.includes('pi_unmatched')`, 'collection history page lost after schedule update')
        assert.match(await page.locator('section:has(h2:text("Expected collection"))').innerText(), /2027-01-01/)
        await page.locator('summary').filter({ hasText: /^Correct (or cancel )?receivable$/ }).press('Enter')
        await page.locator('#amount').fill('1000.00')
        await page.locator('#currency').fill('USD')
        await page.locator('#correctionOn').fill('2021-02-01')
        await page.locator('#reason').fill('Historical correction')
        await page.getByRole('button', { name: 'Review correction' }).click()
        await page.getByRole('link', { name: 'Return to receivable' }).click()
        await wait(page, `document.body.textContent.includes('pi_unmatched')`, 'collection history page lost after correction review')
        await page.getByRole('link', { name: 'Record receipt' }).click()
        await page.getByRole('link', { name: 'Cursor bank (USD)' }).click()
        await hydrated(page, 'form:has(input[name="reason"]) input[name="amount"]')
        await page.locator('input[name="amount"]').fill('1.00')
        await page.locator('input[name="effectiveOn"]').fill('2021-02-01')
        await page.locator('input[name="reason"]').fill('Historical receipt')
        const method = await page.locator('select[name="paymentMethod"] option:not([disabled])').first().getAttribute('value')
        assert.ok(method, 'fixture payment method missing')
        await page.locator('select[name="paymentMethod"]').selectOption(method)
        await page.getByRole('button', { name: 'Review receipt' }).click()
        await page.getByRole('link', { name: 'Return to receivable' }).click()
        await wait(page, `document.body.textContent.includes('pi_unmatched')`, 'collection history page lost after receipt review')
        await page.getByRole('link', { name: 'First collection history page' }).click()
        await wait(page, `document.body.textContent.includes('pi_matched')`, 'first collection history page missing')
        assert.doesNotMatch(await page.locator('body').innerText(), /pi_unmatched/)
        for (const failure of ['status', 'disconnect']) {
          const reference = `uncertain-${failure}`
          await page.getByRole('link', { name: 'Identify a collection' }).click()
          await hydrated(page, 'form:has(input[name="providerReference"])')
          await page.locator('input[name="amount"]').fill('1.00')
          await page.locator('input[name="collectedOn"]').fill('2021-01-02')
          await page.locator('input[name="reason"]').fill('Historical')
          await page.locator('input[name="providerReference"]').fill(reference)
          await page.getByRole('button', { name: 'Review collection' }).click()
          providerFailure.value = failure
          await page.getByRole('button', { name: 'Confirm', exact: true }).click()
          await wait(page, `document.body.textContent.includes('Result unknown')`, 'ambiguous outcome not reported')
          assert.match(await page.locator('body').innerText(), new RegExp(reference))
          assert.match(await page.locator('body').innerText(), /Do not submit/)
          assert.equal(await page.locator('form').count(), 0, 'ambiguous result offers a resubmission')
          assert.equal(get(db, 'SELECT COUNT(*) AS n FROM finance_provider_collections WHERE workspace_id = ? AND provider_reference = ?', workspace, reference).n, 1)
          await page.getByRole('link', { name: 'Return to receivable history' }).click()
        }
      } finally {
        await context.close()
      }
      }, true, { env: { STRIPE_INTAKE_ENABLED: '1', ENCRYPTION_KEY: 'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=' }, wrapBackend: backend => { proxy.setTarget(backend); return proxy.url } })
    } finally {
      await proxy.close()
    }
  })

  test(`SSR cards journey and authorization ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      setGrants(db, workspace, [
        { Permission: 'workspace:read' },
        { Permission: 'finance_accounts:read' },
        { Permission: 'finance_accounts:create' },
        { Permission: 'currencies:read' },
      ])
      const [context, page] = await openPage(320, 800)
      const [memberContext, memberPage] = await openPage(320, 800)
      try {
        await signIn(page, origin)
        const base = `${origin}/workspaces/${workspace}/finance/cards`
        await go(page, base)
        await wait(page, `document.body.textContent.includes('No cards yet.')`, 'card empty state unavailable')
        await page.getByRole('link', { name: 'Create card', exact: true }).click()
        await hydrated(page, '#card-name')
        await page.locator('#card-name').fill('Travel card')
        if (app === 'root') await page.locator('#card-currency').selectOption('USD')
        else await page.locator('#card-currency').fill('USD')
        await page.locator('#card-amount').fill('25.00')
        await page.locator('#card-date').fill('2024-01-01')
        await page.locator('#card-reference').fill('Opening record')
        await page.locator('#card-reason').fill('Historical opening')
        await page.locator('input[name="attested"]').check()
        await assertNoOverflow(page)
        await page.locator('button[name="cardAction"][value="review"]').click()
        await wait(page, `document.body.textContent.includes('Review card') && document.body.textContent.includes('Travel card')`, 'card review unavailable')
        await page.locator('button[name="cardAction"][value="edit"]').click()
        assert.equal(await page.locator('input[name="name"]').inputValue(), 'Travel card', 'editing lost the draft')
        await page.locator('button[name="cardAction"][value="review"]').click()
        await page.locator('button[name="cardAction"][value="confirm"]').click()
        await wait(page, `document.body.textContent.includes('Card saved.') && document.body.textContent.includes('Travel card')`, 'card was not created')
        const detail = page.url()
        async function openCorrection(target) {
          await target.getByText('Opening and options', { exact: true }).click()
          await target.getByRole('button', { name: 'Correct opening liability' }).click()
        }
        if (app === 'root') await openCorrection(page)
        await page.locator('#correction-amount').fill('30.00')
        await page.locator('#correction-date').fill('2024-01-02')
        await page.locator('#correction-reason').fill('Correct opening record')
        await page.getByRole('button', { name: 'Review correction', exact: true }).focus()
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('Review correction') && document.body.textContent.includes('30.00')`, 'correction review unavailable')
        for (const [label, amount] of [
          ['Original opening liability', '25.00'],
          ['Recorded opening component before correction (all recorded adjustments)', '25.00'],
          ['Recorded opening component after correction (all recorded adjustments)', '30.00'],
          ['Compensating adjustment', '5.00'],
          ['Opening component before correction on the effective date', '25.00'],
          ['Opening component after correction on the effective date', '30.00'],
        ]) {
          const text = await page.locator('dt').filter({ hasText: label }).locator('xpath=following-sibling::dd[1]').innerText()
          assert.match(text, new RegExp(`(^|[^0-9])${amount.replace('.', '\\.')}([^0-9]|$)`), `${label} is incorrect`)
          assert.match(text, /USD/, `${label} is missing its currency`)
        }
        assert.match(await page.locator('body').innerText(), /2024-01-02/)
        assert.match(await page.locator('body').innerText(), /Correct opening record/)
        await assertNoOverflow(page)
        await page.setViewportSize({ width: 1280, height: 800 })
        await assertNoOverflow(page)
        await page.locator('button[name="cardAction"][value="edit"]').focus()
        await page.keyboard.press('Enter')
        assert.equal(await page.locator('#correction-amount').inputValue(), '30.00')
        assert.equal(await page.locator('#correction-date').inputValue(), '2024-01-02')
        assert.equal(await page.locator('#correction-reason').inputValue(), 'Correct opening record')
        await page.locator('button[name="cardAction"][value="review"]').click()
        await page.locator('button[name="cardAction"][value="confirm"]').focus()
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('Correct opening record') && document.body.textContent.includes('Adjustment')`, 'correction was not recorded')
        await page.setViewportSize({ width: 320, height: 800 })
        if (app === 'root') await openCorrection(page)
        await page.locator('#correction-amount').fill('27.00')
        await page.locator('#correction-date').fill('2024-01-01')
        await page.locator('#correction-reason').fill('Earlier draft')
        await page.getByRole('button', { name: 'Review correction', exact: true }).click()
        await wait(page, `document.body.textContent.includes('later-dated correction')`, 'later correction conflict was not explained')
        assert.equal(await page.locator('#correction-amount').inputValue(), '27.00')
        assert.equal(await page.locator('#correction-reason').inputValue(), 'Earlier draft')
        assert.equal(await page.locator('button[name="cardAction"][value="confirm"]').count(), 0, 'conflicting preview allowed confirmation')
        await page.locator('#correction-amount').fill('1.234')
        await page.locator('#correction-date').fill('2024-01-02')
        await page.locator('button[name="cardAction"][value="review"]').click()
        await wait(page, `document.body.textContent.includes('Check the amount')`, 'invalid amount was not rejected during review')
        assert.equal(await page.locator('#correction-amount').inputValue(), '1.234')
        assert.equal(await page.locator('button[name="cardAction"][value="confirm"]').count(), 0, 'invalid preview allowed confirmation')
        await go(page, detail)
        if (app === 'root') await openCorrection(page)
        await page.locator('#correction-amount').fill('35.00')
        await page.locator('#correction-date').fill('2024-01-05')
        await page.locator('#correction-reason').fill('Retained draft')
        await page.getByRole('button', { name: 'Review correction', exact: true }).click()
        const other = await context.newPage()
        try {
          await go(other, detail)
          if (app === 'root') await openCorrection(other)
          await other.locator('#correction-amount').fill('40.00')
          await other.locator('#correction-date').fill('2024-01-04')
          await other.locator('#correction-reason').fill('Concurrent correction')
          await other.getByRole('button', { name: 'Review correction', exact: true }).click()
          await other.locator('button[name="cardAction"][value="confirm"]').click()
          await wait(other, `document.body.textContent.includes('Concurrent correction')`, 'concurrent correction was not recorded')
          await page.locator('button[name="cardAction"][value="confirm"]').click()
          await wait(page, `document.body.textContent.includes('The card changed')`, 'stale correction was not rejected')
          assert.equal(await page.locator('#correction-amount').inputValue(), '35.00', 'stale correction lost its draft')
          await page.locator('button[name="cardAction"][value="review"]').click()
          await wait(page, `document.body.textContent.includes('Previous adjustments')`, 'current adjustments missing from review')
          assert.match(await page.locator('dt').filter({ hasText: 'Compensating adjustment' }).locator('xpath=following-sibling::dd[1]').innerText(), /-.*5\.00/)
          await page.locator('button[name="cardAction"][value="confirm"]').click()
          await wait(page, `document.body.textContent.includes('Retained draft')`, 'recovered correction was not recorded')
        } finally {
          await other.close()
        }
        await go(page, base)
        await wait(page, `document.body.textContent.includes('Travel card')`, 'card missing from list')

        await signIn(memberPage, origin, member)
        for (const path of [base, detail]) {
          await go(memberPage, path)
          assert.match(await memberPage.locator('body').innerText(), /Travel card/, 'authorized member could not read card')
          assert.equal(await memberPage.locator('form:has(input[name="operationKey"])').count(), 0, 'member saw card mutation form')
        }
        await go(memberPage, `${base}/new`)
        assert.doesNotMatch(await memberPage.locator('body').innerText(), /Travel card/)
        assert.equal(await memberPage.locator('form:has(input[name="operationKey"])').count(), 0, 'member could administer cards')
      } finally {
        await memberContext.close()
        await context.close()
      }
    }, true)
  })

  test(`SSR position recognizable sources ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      const now = new Date().toISOString()
      const client = get(db, `INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, 'Position client', 1, ?, ?) RETURNING id`, workspace, now, now).id
      run(db, `INSERT INTO transactions_expense_categories(workspace_id,name) VALUES (?,'Position materials')`, workspace)
      setGrants(db, workspace, [
        { Permission: 'workspace:read' },
        { Permission: 'finance_accounts:read' },
        { Permission: 'transactions:read' },
        { Permission: 'currencies:read' },
      ])
      const [context, page] = await openPage(375, 812)
      const [readerContext, reader] = await openPage(375, 812)
      try {
        await signIn(page, origin)
        const base = `${origin}/workspaces/${workspace}/finance`

        const accountName = 'Position cash InternationalOperationsAndProcurementReserve'
        await createAccount(page, origin, workspace, { name: accountName, amount: '100.00', date: '2024-01-01' })
        const accountPath = new URL(page.url()).pathname

        await go(page, `${base}/suppliers/new`)
        await page.locator('#supplier-name').fill('Position supplier')
        await page.locator('form:has(#supplier-name) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Supplier saved.')`, 'supplier creation failed')
        const supplierID = new URL(page.url()).pathname.split('/').pop()

        await go(page, `${base}/receivables/new?clientId=${client}`)
        await page.locator('#amount').fill('12.34')
        await page.locator('#currency').fill('USD')
        await page.locator('#issue').fill('2024-01-02')
        await page.locator('#due').fill('2024-01-31')
        await page.locator('#reason').fill('Historical agreement')
        await page.locator('form:has(input[name="clientId"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Receivable saved.')`, 'receivable creation failed')
        const receivablePath = new URL(page.url()).pathname

        await go(page, `${base}/payables/new`)
        await page.locator('select[name="supplierId"]').selectOption({ label: 'Position supplier' })
        await page.locator('input[name="amount"]').fill('23.45')
        await page.locator('select[name="currency"]').selectOption('USD')
        await page.locator('select[name="categoryId"]').selectOption({ label: 'Position materials' })
        await page.locator('input[name="effectiveOn"]').fill('2024-01-03')
        await page.locator('input[name="dueOn"]').fill('2024-01-31')
        await page.locator('input[name="reason"]').fill('Historical bill')
        await page.locator('form:has(select[name="supplierId"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Saved.') && document.body.textContent.includes('Supplier bill')`, 'payable creation failed')
        const payablePath = new URL(page.url()).pathname

        await go(page, `${base}/debts/new`)
        if (app === 'root') await page.getByRole('combobox', { name: 'Counterparty' }).selectOption('supplierId')
        await page.locator('#supplierId').fill(supplierID)
        await page.locator('#principal').fill('34.56')
        await page.locator('#currency').fill('USD')
        await page.locator('#startOn').fill('2024-01-04')
        await page.locator('#reason').fill('Historical loan')
        await page.locator('form:has(input[name="principal"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Debt saved.')`, 'debt creation failed')
        const debtPath = new URL(page.url()).pathname

        await go(page, `${base}/cards/new`)
        await page.locator('#card-name').fill('Position card')
        if (app === 'root') await page.locator('#card-currency').selectOption('USD')
        else await page.locator('#card-currency').fill('USD')
        await page.locator('#card-amount').fill('5.00')
        await page.locator('#card-date').fill('2024-01-05')
        await page.locator('#card-reference').fill('Position card reference')
        await page.locator('#card-reason').fill('Historical opening')
        await page.locator('input[name="attested"]').check()
        await page.locator('button[value="review"]').click()
        await page.locator('button[value="confirm"]').click()
        await wait(page, `document.body.textContent.includes('Card saved.')`, 'card creation failed')
        const cardPath = new URL(page.url()).pathname

        const asOf = '2024-02-01'
        const positionURL = `${base}/position?asOf=${asOf}`
        const sources = [
          { heading: 'Account balances', name: accountName, path: accountPath },
          { heading: 'Open receivables', name: 'Position client', detail: '2024-01-02', path: receivablePath },
          { heading: 'Open payables', name: 'Position supplier', detail: '2024-01-03', path: payablePath },
          { heading: 'Principal outstanding', name: 'Position supplier', detail: '2024-01-04', path: debtPath },
          { heading: 'Card liabilities', name: 'Position card', detail: '2024-01-05', path: cardPath },
        ]
        for (const source of sources) {
          await go(page, positionURL)
          const section = page.locator('section').filter({ has: page.getByRole('heading', { name: source.heading, exact: true }) })
          const link = section.getByRole('link', { name: new RegExp(source.name) })
          await link.waitFor({ state: 'visible', timeout: 15000 })
          const table = section.getByRole('table', { name: source.heading })
          assert.ok(await table.evaluate(table => table.scrollWidth <= table.parentElement.clientWidth), `${source.heading} requires horizontal scrolling`)
          if (source.detail) assert.ok((await link.innerText()).includes(source.detail), `${source.heading} link lacks source detail`)
          const href = new URL(await link.getAttribute('href'), origin)
          assert.equal(href.pathname, source.path, `${source.heading} links to the wrong record`)
          assert.equal(href.searchParams.get('positionAsOf'), asOf)
          await link.click()
          await wait(page, `location.pathname === ${JSON.stringify(source.path)}`, `${source.heading} detail did not open`)
          if (source.heading === 'Card liabilities') {
            if (app === 'root') await page.getByText('Opening and options', { exact: true }).click()
            await wait(page, `document.body.innerText.includes('No supporting document is linked.')`, `${source.heading} evidence state missing`)
            const cardText = await page.locator('body').innerText()
            assert.match(cardText, /No supporting document is linked\./)
            assert.match(cardText, /A text reference does not verify the original document\./)
            assert.match(cardText, /Position card reference/)
          }
          await page.getByRole('link', { name: 'Back to financial position', exact: true }).click()
          await wait(page, `location.pathname.endsWith('/finance/position') && document.querySelector('input[name="asOf"][type="date"]')?.value === ${JSON.stringify(asOf)}`, `${source.heading} return lost the report date`)
          assert.equal(new URL(page.url()).searchParams.get('asOf'), asOf, `${source.heading} return lost the report date`)
          assert.equal(await page.locator('input[name="asOf"][type="date"]').inputValue(), asOf)
        }
        const cardID = Number(cardPath.split('/').pop())
        const ownerUserID = get(db, `SELECT id FROM users WHERE email = ?`, owner).id
        const liveFile = get(db, `INSERT INTO files (workspace_id, owner_user_id, object_key, original_name, detected_mime, size, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, 'ready', ?, ?) RETURNING id`, workspace, ownerUserID, 'synthetic-evidence/card-statement.txt', 'synthetic-card-statement.txt', 'application/octet-stream', 12, now, now)
        run(db, `UPDATE finance_cards SET evidence_file_id = ? WHERE id = ?`, liveFile.id, cardID)
        const cardURL = `${origin}${cardPath}?positionAsOf=${asOf}`
        await go(page, cardURL)
        if (app === 'root') await page.getByText('Opening and options', { exact: true }).click()
        const liveFileLink = page.getByRole('link', { name: 'View supporting document', exact: true })
        await liveFileLink.waitFor({ state: 'visible', timeout: 15000 })
        const liveFileShortID = encodeKey('file', liveFile.id)
        assert.equal(await liveFileLink.getAttribute('href'), `/workspaces/${workspace}/files/${liveFileShortID}`)
        const liveEvidenceText = await page.locator('body').innerText()
        assert.ok(liveEvidenceText.includes('Position card reference'))
        assert.match(liveEvidenceText, /A text reference does not verify the original document\./)
        assert.ok(!liveEvidenceText.includes('No supporting document is linked.'))
        const liveBack = new URL(await page.getByRole('link', { name: 'Back to financial position', exact: true }).getAttribute('href'), origin)
        assert.equal(liveBack.pathname, `/workspaces/${workspace}/finance/position`)
        assert.equal(liveBack.searchParams.get('asOf'), asOf)
        await liveFileLink.click()
        await wait(page, `document.body.textContent.includes('synthetic-card-statement.txt') && document.body.textContent.includes('12 bytes')`, 'live evidence file detail missing')
        assert.equal(new URL(page.url()).pathname, `/workspaces/${workspace}/files/${liveFileShortID}`)
        await page.goBack({ waitUntil: 'load' })
        await wait(page, `document.body.textContent.includes('Position card') && document.body.textContent.includes('View supporting document')`, 'back from evidence lost card context')
        assert.equal(new URL(page.url()).pathname, cardPath)
        assert.equal(new URL(page.url()).searchParams.get('positionAsOf'), asOf)
        await page.getByRole('link', { name: 'Back to financial position', exact: true }).click()
        assert.equal(new URL(page.url()).searchParams.get('asOf'), asOf, 'return from card after evidence lost the report date')
        assert.equal(await page.locator('input[name="asOf"]').inputValue(), asOf)

        const foreignWorkspace = get(db, `INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, 'Foreign evidence workspace', now).id
        const foreignFile = get(db, `INSERT INTO files (workspace_id, owner_user_id, object_key, original_name, detected_mime, size, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, 'ready', ?, ?) RETURNING id`, foreignWorkspace, ownerUserID, 'synthetic-evidence/foreign-secret.txt', 'foreign-secret.txt', 'application/octet-stream', 17, now, now)
        run(db, `UPDATE finance_cards SET evidence_file_id = ? WHERE id = ?`, foreignFile.id, cardID)
        await go(page, cardURL)
        if (app === 'root') await page.getByText('Opening and options', { exact: true }).click()
        await wait(page, `document.body.textContent.includes('The linked evidence file is no longer available.')`, 'foreign evidence safe state missing')
        const foreignText = await page.locator('body').innerText()
        assert.ok(!foreignText.includes('foreign-secret.txt'), 'foreign evidence metadata leaked')
        assert.equal(await page.getByRole('link', { name: 'View supporting document', exact: true }).count(), 0)
        assert.match(foreignText, /A text reference does not verify the original document\./)
        const foreignBack = new URL(await page.getByRole('link', { name: 'Back to financial position', exact: true }).getAttribute('href'), origin)
        assert.equal(foreignBack.pathname, `/workspaces/${workspace}/finance/position`)
        assert.equal(foreignBack.searchParams.get('asOf'), asOf)

        run(db, `UPDATE finance_cards SET evidence_file_id = 99999999 WHERE id = ?`, cardID)
        await go(page, cardURL)
        if (app === 'root') await page.getByText('Opening and options', { exact: true }).click()
        await wait(page, `document.body.textContent.includes('The linked evidence file is no longer available.')`, 'unavailable evidence state missing')
        assert.match(await page.locator('body').innerText(), /A text reference does not verify the original document\./)
        const missingBack = new URL(await page.getByRole('link', { name: 'Back to financial position', exact: true }).getAttribute('href'), origin)
        assert.equal(missingBack.pathname, `/workspaces/${workspace}/finance/position`)
        assert.equal(missingBack.searchParams.get('asOf'), asOf)

        run(db, `UPDATE finance_cards SET evidence_file_id = ? WHERE id = ?`, liveFile.id, cardID)
        await signIn(reader, origin, member)
        await go(reader, cardURL)
        if (app === 'root') await reader.getByText('Opening and options', { exact: true }).click()
        await wait(reader, `document.body.textContent.includes('The linked evidence file is no longer available.')`, 'revoked evidence safe state missing')
        const revokedText = await reader.locator('body').innerText()
        assert.ok(!revokedText.includes('synthetic-card-statement.txt'), 'revoked evidence metadata leaked')
        assert.equal(await reader.getByRole('link', { name: 'View supporting document', exact: true }).count(), 0)
        assert.equal(new URL(await reader.getByRole('link', { name: 'Back to financial position', exact: true }).getAttribute('href'), origin).searchParams.get('asOf'), asOf)
        await go(reader, positionURL)
        await wait(reader, `document.body.textContent.includes('complete access to its source records cannot be confirmed')`, 'restricted report was not denied')
        const deniedText = await reader.locator('body').innerText()
        for (const name of ['Position cash', 'Position client', 'Position supplier']) {
          assert.ok(!deniedText.includes(name), `restricted report exposed ${name}`)
        }
      } finally {
        await readerContext.close()
        await context.close()
      }
    }, true)
  })

  test(`SSR settlement recovery and detail ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      const now = new Date().toISOString()
      const client = get(db, `INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, 'Settlement client', 1, ?, ?) RETURNING id`, workspace, now, now).id
      run(db, `INSERT INTO transactions_expense_categories(workspace_id,name) VALUES (?,'Deposit fees')`, workspace)
      const [context, page] = await openPage(390, 844)
      try {
        await signIn(page, origin)
        const base = `${origin}/workspaces/${workspace}/finance`
        await createAccount(page, origin, workspace, { name: 'Settlement bank', amount: '100.00', date: '2020-01-01' })
        await go(page, `${base}/receivables/new?clientId=${client}`)
        await page.locator('#amount').fill('100.00')
        await page.locator('#currency').fill('USD')
        await page.locator('#issue').fill('2020-01-01')
        await page.locator('#reason').fill('Historical')
        await page.locator('form:has(input[name="clientId"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Receivable saved.')`, 'receivable creation failed')
        const receivableUrl = page.url()
        assert.equal(await page.locator('body').innerText().then(text => text.includes('USD 100.00 USD')), false)
        for (const [amount, reference] of [['40.00', 'SYN-A'], ['30.00', 'SYN-B']]) {
          await page.getByRole('link', { name: 'Identify a collection' }).click()
          await hydrated(page, 'form:has(input[name="providerReference"])')
          await page.locator('input[name="amount"]').fill(amount)
          await page.locator('input[name="collectedOn"]').fill('2020-01-03')
          await page.locator('input[name="reason"]').fill('Historical collection')
          await page.locator('input[name="providerReference"]').fill(reference)
          await page.getByRole('button', { name: 'Review collection' }).click()
          await waitVisible(page, page.getByRole('heading', { name: 'Review collection' }), 'collection review missing')
          await page.getByRole('button', { name: 'Confirm', exact: true }).click()
          await wait(page, `document.body.textContent.includes('Collection identified.')`, 'collection was not identified')
        }
        await page.getByRole('link', { name: 'Settle collections' }).click()
        await page.getByRole('link', { name: 'Settlement bank (USD)' }).click()
        await hydrated(page, 'input[name="collectionIds"]')
        await assertNoOverflow(page, 'settlement form overflows at 390px')
        const choices = await page.locator('body').innerText()
        assert.match(choices, /USD 40\.00/)
        assert.match(choices, /USD 30\.00/)
        assert.doesNotMatch(choices, /USD (40|30)\.00 USD/)
        for (const scheme of ['light', 'dark']) {
          run(db, 'UPDATE users SET theme = ? WHERE email = ?', scheme, owner)
          await page.reload()
          assert.equal(await page.locator('html').getAttribute('data-theme'), `brand-${scheme}`)
          assert.equal(await page.locator('input[name="amount"]').evaluate(el => getComputedStyle(el).borderStyle !== 'none'), true, `${scheme} amount control has no border`)
        }
        await hydrated(page, 'input[name="collectionIds"]')
        const controls = page.locator('input[name="collectionIds"]')
        await controls.nth(0).focus()
        await page.keyboard.press('Tab')
        assert.equal(await page.evaluate(() => document.activeElement?.tagName), 'A', 'keyboard did not reach collection link')
        await controls.nth(0).check()
        await controls.nth(1).check()
        await page.locator('input[name="settledOn"]').fill('2020-01-04')
        await page.locator('input[name="reason"]').fill('Historical deposit')
        await page.locator('input[name="amount"]').fill('70.00')
        await page.locator('input[name="feeAmount"]').fill('2.00')
        await page.locator('select[name="feeCategory"]').selectOption({ label: 'Deposit fees' })
        await page.locator('select[name="feeClassification"]').selectOption('variable')
        await page.locator('input[name="feeReference"]').fill('Processor fee')
        await page.locator('input[name="adjustmentAmount"]').fill('1.00')
        await page.locator('input[name="adjustmentCategory"]').fill('Bank rounding')
        await page.locator('input[name="adjustmentReference"]').fill('Rounding')
        await page.locator('input[name="reference"]').fill('SYN-DEPOSIT')
        await page.getByRole('button', { name: 'Review settlement' }).focus()
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('deposit must equal')`, 'unreconciled settlement was not rejected')
        await wait(page, `document.activeElement?.id === 'provider-error'`, 'recovery error did not receive focus')
        assert.equal(await page.locator('#provider-error').getAttribute('role'), 'alert')
        assert.match(await page.locator('#provider-error').innerText(), /deposit must equal/)
        await page.keyboard.press('Tab')
        assert.equal(await page.evaluate(() => document.activeElement?.name), 'settledOn', 'keyboard did not reach the first draft field')
        await assertNoOverflow(page, 'settlement recovery overflows at 390px')
        assert.equal(await page.locator('html').getAttribute('data-theme'), 'brand-dark')
        assert.equal(await page.locator('input[name="amount"]').evaluate(el => getComputedStyle(el).borderStyle !== 'none'), true, 'recovery amount control has no border')
        const recovery = await page.locator('body').innerText()
        assert.match(recovery, /Settlement bank/)
        assert.match(recovery, /SYN-A/)
        assert.match(recovery, /SYN-B/)
        assert.equal(await page.locator('input[name="amount"]').inputValue(), '70.00')
        assert.match(await page.locator('textarea[name="lines"]').inputValue(), /fee \| 2\.00 \| .+ \| variable \| Processor fee/)
        assert.match(await page.locator('textarea[name="lines"]').inputValue(), /adjustment \| 1\.00 \| Bank rounding \| \| Rounding/)
        assert.equal(await page.locator('input[name="accountId"]').getAttribute('type'), 'hidden')
        await page.locator('input[name="amount"]').fill('69.00')
        await page.getByRole('button', { name: 'Review again' }).click()
        await wait(page, `document.body.textContent.includes('Reconciled settlement')`, 'corrected settlement was not reviewed')
        const reconciled = await page.locator('body').innerText()
        assert.match(reconciled, /Processor fee/)
        assert.match(reconciled, /Bank rounding/)
        assert.match(reconciled, /69\.00/)
        assert.equal(await page.locator('body').innerText().then(text => text.includes('USD 70.00 USD')), false)
        await page.getByRole('button', { name: 'Confirm', exact: true }).click()
        await wait(page, `document.body.textContent.includes('Bank settlement recorded.')`, 'settlement was not recorded')
        await page.getByRole('link', { name: 'Settlement 1' }).first().click()
        await wait(page, `document.body.textContent.includes('Bank settlement 1')`, 'settlement detail missing')
        const settlementDetail = await page.locator('body').innerText()
        for (const expected of ['Fees and adjustments', 'Processor fee', 'Bank rounding', 'variable', '69.00']) assert.ok(settlementDetail.includes(expected), `settlement detail missing ${expected}`)
        assert.ok(await page.getByRole('link', { name: 'Settlement bank' }).isVisible())
        assert.ok(await page.getByRole('link', { name: /View (settlement movement|account movements)/ }).isVisible())
        assert.equal(await page.locator('body').innerText().then(text => text.includes('USD 70.00 USD')), false)
        await assertNoOverflow(page, 'settlement detail overflows at 390px')
        await page.setViewportSize({ width: 1280, height: 800 })
        await assertNoOverflow(page, 'settlement detail overflows at 1280px')
        await page.getByRole('link', { name: /View (settlement movement|account movements)/ }).click()
        await wait(page, `document.body.textContent.includes('Current balance') && document.body.textContent.includes('169.00') && document.body.textContent.includes('Bank settlement') && document.body.textContent.includes('69.00')`, 'settlement account balance or movement history missing')
        await go(page, receivableUrl)
        await page.getByRole('button', { name: 'View refunds or record a refund' }).first().click()
        await wait(page, `document.body.textContent.includes('Remaining refundable amount')`, 'settled refund form did not load')
        const account = await page.locator('#refund-accountId').inputValue()
        assert.ok(account, 'settled refund did not prefill its bank account')
        await page.locator('#refund-amount').fill('5.00')
        await page.locator('#refund-effectiveOn').fill('2020-01-03')
        await page.locator('#refund-reference').fill('settled-refund')
        await page.locator('#refund-reason').fill('Historical refund')
        await page.locator('#refund-accountId').fill('0')
        await page.getByRole('button', { name: 'Review refund' }).click()
        await waitVisible(page, '#refund-effectiveOn[aria-invalid="true"]', 'settled refund date error missing')
        await complete(page, 'settled refund error page did not load')
        await waitVisible(page, '#refund-effectiveOn:focus', 'first invalid settled refund field did not receive focus')
        assert.equal(await page.locator('#refund-effectiveOn').evaluate(element => document.activeElement === element), true, 'first invalid settled refund field did not receive focus')
        for (const field of ['effectiveOn', 'accountId']) {
          const input = page.locator(`#refund-${field}`)
          assert.equal(await input.getAttribute('aria-invalid'), 'true')
          assert.equal(await input.getAttribute('aria-describedby'), `refund-${field}-error`)
          assert.ok(await page.locator(`#refund-${field}-error`).isVisible())
          assert.equal(await page.locator(`#refund-errors a[href="#refund-${field}"]`).count(), 1)
        }
        assert.equal(await page.locator('#refund-reference').inputValue(), 'settled-refund')
        assert.equal(await page.locator('#refund-reason').inputValue(), 'Historical refund')
        await page.locator('#refund-effectiveOn').fill('2020-01-05')
        await page.locator('#refund-accountId').fill(account)
        await page.getByRole('button', { name: 'Review refund' }).click()
        await wait(page, `document.body.textContent.includes('Review collection refund')`, 'settled refund review missing')
        run(db, `UPDATE finance_accounts SET revision=revision+1 WHERE workspace_id=? AND name=?`, workspace, 'Settlement bank')
        await page.getByRole('button', { name: 'Confirm refund' }).click()
        await wait(page, `document.body.textContent.includes('Refund not saved.')`, 'stale refund was not rejected')
        assert.equal(await page.locator('[aria-invalid="true"]').count(), 0, 'stale refund guessed a field error')
        assert.equal(await page.locator('#refund-accountId').inputValue(), account)
        assert.equal(await page.locator('#refund-reference').inputValue(), 'settled-refund')
        assert.equal(get(db, `SELECT COUNT(*) AS n FROM finance_provider_refunds WHERE workspace_id=? AND reference='settled-refund'`, workspace).n, 0)
        await page.getByRole('button', { name: 'Review refund' }).click()
        await wait(page, `document.body.textContent.includes('Review collection refund')`, 'settled refund re-review missing')
        await page.getByRole('button', { name: 'Confirm refund' }).click()
        await wait(page, `document.body.textContent.includes('Collection refund recorded.')`, 'settled refund was not recorded')
        assert.equal(get(db, `SELECT COUNT(*) AS n FROM finance_provider_refunds WHERE workspace_id=? AND reference='settled-refund' AND account_id IS NOT NULL AND movement_id IS NOT NULL`, workspace).n, 1)
      } finally {
        await context.close()
      }
    }, true)
  })

  test(`SSR debt journey ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      const [context, page] = await openPage(320, 800)
      try {
        await signIn(page, origin)
        const base = `${origin}/workspaces/${workspace}/finance`

        await go(page, `${base}/suppliers/new`)
        await page.locator('#supplier-name').fill('Debt supplier')
        await page.locator('form:has(#supplier-name) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Supplier saved.')`, 'supplier creation failed')
        const supplierURL = page.url()
        const supplierID = new URL(supplierURL).pathname.split('/').pop()
        assert.ok(supplierID && supplierID !== 'new' && supplierID !== '.', `invalid supplier URL: ${supplierURL}`)

        await createAccount(page, origin, workspace, { name: 'Debt cash', amount: '100.00', date: '2024-01-01' })

        await go(page, `${base}/debts/new`)
        const party = page.getByRole('combobox', { name: 'Counterparty' })
        if (app === 'root') {
          await party.selectOption('clientId')
          await party.focus()
        } else await page.locator('#counterparty').focus()
        await page.keyboard.press('Tab')
        assert.equal(await page.evaluate(() => document.activeElement?.id === 'clientId'), true, 'keyboard did not reach client field')
        if (app === 'root') await party.selectOption('supplierId')
        await page.locator('#supplierId').fill(supplierID)
        await page.locator('#principal').fill('0')
        await page.locator('#currency').fill('USD')
        await page.locator('#startOn').fill('2024-01-01')
        await page.locator('#reason').fill('Historical loan')
        await page.locator('form:has(input[name="principal"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Check the counterparty') && document.querySelector('input[name="supplierId"]').value !== ''`, 'invalid debt draft was not retained')
        await page.locator('input[name="principal"]').fill('12.34')
        await page.locator('form:has(input[name="principal"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Debt saved.') && document.body.textContent.includes('Debt supplier') && document.body.textContent.includes('12.34') && document.body.textContent.includes('We owe')`, 'opening debt was not created')
        const debtURL = page.url()
        await assertNoOverflow(page, 'debt detail overflows at 320px')
        if (app === 'root') await selectBalance(page, base, 'Repay a loan', /Debt supplier/)

        await page.getByRole('link', { name: 'Record a principal movement first', exact: true }).click()
        await page.locator('#accountId').selectOption({ label: 'Debt cash · USD' })
        assert.equal(await page.locator('#direction').inputValue(), 'out', 'repaying an amount we owe should suggest money out')
        await page.locator('#amount').fill('12.34')
        await page.locator('#effectiveOn').fill('2024-01-02')
        await page.locator('#reference').fill('Repayment evidence')
        await page.locator('#reason').fill('Historical repayment')
        await page.locator('button[value="review"]').focus()
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('Review principal movement') && document.body.textContent.includes('Repayment evidence') && document.body.textContent.includes('Historical repayment')`, 'principal movement review missing')
        await assertNoOverflow(page, 'principal review overflows at 320px')
        await page.locator('button[value="save"]').click()
        await wait(page, `document.body.textContent.includes('Record principal repayment') && !!document.querySelector('select[name="movementId"] option:not([disabled])')`, 'principal movement was not available for repayment')

        const movementID = await page.evaluate(() => document.querySelector('#movementId option:not([disabled])').value)
        assert.equal(await page.locator('#movementId').inputValue(), movementID)
        assert.equal(await page.locator('#amount').inputValue(), '12.34')
        await page.getByText('Movement saved. Review and confirm the repayment separately.').waitFor({ timeout: 5000 })
        await go(page, page.url())
        assert.equal(await page.locator('#movementId').inputValue(), '', 'refresh reused a saved movement')
        await page.locator('#movementId').selectOption({ value: movementID })
        assert.equal(await page.locator('#amount').inputValue(), '12.34', 'manual selection did not update the amount')
        await page.locator('#amount').fill('13.00')
        await page.getByRole('button', { name: 'Review repayment' }).click()
        await wait(page, `document.body.textContent.includes('Check the counterparty') && document.querySelector('input[name="amount"]').value === '13.00'`, 'overpayment was not rejected with draft retained')
        await page.locator('input[name="amount"]').fill('12.34')
        await page.getByRole('button', { name: 'Review repayment' }).click()
        await wait(page, `document.body.textContent.includes('Review principal repayment') && document.body.textContent.includes('12.34') && document.body.textContent.includes('0.00')`, 'repayment effect was not reviewed')
        await page.getByRole('button', { name: 'Confirm repayment' }).click()
        await wait(page, `document.body.textContent.includes('Debt saved.') && document.body.textContent.includes('Settled') && document.body.textContent.includes('Principal repayment history') && document.body.textContent.includes('12.34')`, 'repayment was not recorded and settled')
        assert.equal(page.url().split('?')[0], debtURL.split('?')[0], 'repayment returned a different debt')

        await go(page, supplierURL)
        await wait(page, `document.body.textContent.includes('Linked debts') && document.body.textContent.includes('Settled') && document.body.textContent.includes('Principal repayments') && document.body.textContent.includes('12.34')`, 'supplier debt history missing')
        await assertNoOverflow(page, 'supplier history overflows at 320px')
        await page.locator('a:has-text("We owe")').click()
        await wait(page, `document.body.textContent.includes('Principal repayment history') && document.body.textContent.includes('Settled')`, 'supplier history did not open the debt')
      } finally {
        await context.close()
      }
    }, true)
  })

  test(`SSR debt large new loan journey ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      const [context, page] = await openPage(320, 800)
      try {
        await signIn(page, origin)
        const base = `${origin}/workspaces/${workspace}/finance`

        await createAccount(page, origin, workspace, { name: 'Large loan account', amount: '0', date: '2024-01-01' })

        await go(page, `${base}/debts/movement?returnTo=new`)
        await page.locator('#accountId').selectOption({ label: 'Large loan account · USD' })
        await page.locator('#direction').selectOption({ value: 'in' })
        await page.locator('#amount').fill('90071992547409.93')
        await page.locator('#effectiveOn').fill('2024-01-02')
        await page.locator('#reference').fill('Large loan proceeds')
        await page.locator('#reason').fill('Historical loan proceeds')
        await page.locator('button[value="review"]').click()
        await wait(page, `document.body.textContent.includes('Review principal movement') && document.body.textContent.includes('90071992547409.93')`, 'large loan movement was not reviewed exactly')
        await page.locator('button[value="save"]').click()
        await wait(page, `location.pathname.endsWith('/finance/debts/new') && !!document.querySelector('#movementId option[value]:not([value=""])')`, 'loan movement was not available')

        const loanMovement = await page.evaluate(() => document.querySelector('#movementId option[value]:not([value=""])').value)
        await page.locator('#movementId').selectOption({ value: loanMovement })
        await page.locator('#counterparty').fill('Large loan lender')
        await page.locator('#direction').selectOption({ value: 'owe' })
        await page.locator('#principal').fill('90071992547409.93')
        await page.locator('#currency').fill('USD')
        await page.locator('#startOn').fill('2024-01-02')
        await page.locator('#reason').fill('Historical loan')
        await page.locator('form:has(input[name="principal"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Debt saved.') && document.body.textContent.includes('90,071,992,547,409.93') && document.body.textContent.includes('Loan movement')`, 'large linked loan was not displayed exactly')

        await page.getByRole('link', { name: 'Record a principal movement first', exact: true }).click()
        await page.locator('#accountId').selectOption({ label: 'Large loan account · USD' })
        await page.locator('#direction').selectOption({ value: 'out' })
        await page.locator('#amount').fill('90071992547409.93')
        await page.locator('#effectiveOn').fill('2024-01-03')
        await page.locator('#reference').fill('Large loan repayment')
        await page.locator('#reason').fill('Historical repayment')
        await page.locator('button[value="review"]').click()
        await wait(page, `document.body.textContent.includes('Review principal movement') && document.body.textContent.includes('90,071,992,547,409.93')`, 'exact account snapshot was not reviewed')
        await page.locator('button[value="save"]').click()
        await wait(page, `!!document.querySelector('#movementId option:not([disabled])')`, 'large repayment movement was unavailable')

        assert.equal(await page.locator('#amount').inputValue(), '90,071,992,547,409.93', 'repayment amount lost precision')
        await page.getByRole('button', { name: 'Review repayment' }).click()
        await wait(page, `document.body.textContent.includes('Review principal repayment') && document.body.textContent.includes('90,071,992,547,409.93') && document.body.textContent.includes('0.00')`, 'large repayment preview was not exact')
        await page.getByRole('button', { name: 'Confirm repayment' }).click()
        await wait(page, `document.body.textContent.includes('Settled') && document.body.textContent.includes('90,071,992,547,409.93') && document.body.textContent.includes('Principal repayment history')`, 'large repayment did not settle exactly')
      } finally {
        await context.close()
      }
    }, true)
  })

  test(`SSR debt installment and allocation correction journey ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      const [context, page] = await openPage(390, 844)
      const [readerContext, readerPage] = await openPage(390, 844)
      try {
        await signIn(page, origin)
        const base = `${origin}/workspaces/${workspace}/finance`
        await go(page, `${base}/suppliers/new`)
        await page.locator('#supplier-name').fill('Installment supplier')
        await page.locator('form:has(#supplier-name) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Supplier saved.')`, 'supplier creation failed')
        const supplierID = new URL(page.url()).pathname.split('/').pop()
        await createAccount(page, origin, workspace, { name: 'Installment cash', amount: '100.00', date: '2024-01-01' })

        await go(page, `${base}/debts/new`)
        if (app === 'root') await page.getByRole('combobox', { name: 'Counterparty' }).selectOption('supplierId')
        await page.locator('#supplierId').fill(supplierID)
        await page.locator('#principal').fill('100.00')
        await page.locator('#currency').fill('USD')
        await page.locator('#startOn').fill('2024-01-01')
        await page.locator('#reason').fill('Historical loan')
        await page.locator('form:has(input[name="principal"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Debt saved.') && document.body.textContent.includes('Installment supplier') && document.body.textContent.includes('100.00')`, 'debt creation failed')
        const debtURL = page.url().split('?')[0]
        const debtID = new URL(debtURL).pathname.split('/').pop()

        for (const [dueOn, principal] of [['2030-02-01', '40.00'], ['2030-03-01', '20.00']]) {
          if (!(await page.locator('#due-new').isVisible())) await page.getByText('Add installment', { exact: true }).click()
          await waitVisible(page, page.locator('#due-new'), 'installment form unavailable')
          await hydrated(page, '#due-new')
          await wait(page, `document.querySelector('#due-new')?.value === '' && document.querySelector('#principal-new')?.value === ''`, 'installment form did not reset')
          await page.locator('#due-new').fill(dueOn)
          await page.locator('#principal-new').fill(principal)
          await page.getByRole('button', { name: 'Review installment' }).click()
          await wait(page, `document.body.textContent.includes('Review installment') && document.body.textContent.includes('${dueOn}') && document.body.textContent.includes('${principal} USD') && document.body.textContent.includes('This plan does not record a payment or money movement.')`, 'installment review missing', 15000)
          await page.locator('button[value="save"]').click()
          await wait(page, `document.body.textContent.includes('Debt saved.') && document.body.textContent.includes('Due: ${dueOn}') && document.body.textContent.includes('Planned principal: USD ${principal}') && document.body.textContent.includes('Status: planned')`, 'installment was not saved')
          await go(page, `${debtURL}?saved=1`)
        }
        await assertNoOverflow(page, 'debt installment detail overflows at 390px')

        await page.getByRole('link', { name: 'Record a principal movement first', exact: true }).click()
        await page.locator('#accountId').selectOption({ label: 'Installment cash · USD' })
        await page.locator('#direction').selectOption({ value: 'out' })
        await page.locator('#amount').fill('30.00')
        await page.locator('#effectiveOn').fill('2024-01-02')
        await page.locator('#reference').fill('Installment repayment evidence')
        await page.locator('#reason').fill('Historical repayment')
        await page.locator('button[value="review"]').click()
        await wait(page, `document.body.textContent.includes('Review principal movement') && document.body.textContent.includes('Installment repayment evidence')`, 'principal movement review missing')
        await page.locator('button[value="save"]').click()
        await wait(page, `document.body.textContent.includes('Record principal repayment') && !!document.querySelector('#movementId option:not([disabled])')`, 'principal movement unavailable for repayment')
        await hydrated(page, '#movementId')
        const installmentIDs = await page.locator('input[name^="allocation-"]').evaluateAll(inputs => inputs.map(input => input.getAttribute('name').replace('allocation-', '')))
        assert.equal(installmentIDs.length, 2, 'installment allocation inputs missing')
        const [firstID, secondID] = installmentIDs
        const movementID = await page.evaluate(() => document.querySelector('#movementId option:not([disabled])').value)
        await page.locator('#movementId').selectOption({ value: movementID })
        await page.locator('#amount').fill('30.00')
        await page.locator(`#allocation-${firstID}`).fill('25.00')
        await page.getByRole('button', { name: 'Review repayment' }).click()
        await wait(page, `document.body.textContent.includes('Review principal repayment') && document.body.textContent.includes('Installment ${firstID}: 25.00') && document.body.textContent.includes('70.00')`, 'allocation review missing')
        await page.getByRole('button', { name: 'Confirm repayment' }).click()
        await wait(page, `document.body.textContent.includes('Debt saved.') && document.body.textContent.includes('Paid: USD 25.00') && document.body.textContent.includes('Status: partial') && document.body.textContent.includes('Allocation history')`, 'allocated repayment was not recorded')
        await hydrated(page, 'input[id^="correction-"]')
        assert.match(await page.locator('body').innerText(), new RegExp(`Installment ${firstID}: USD 25\\.00`))

        await page.getByText('Correct allocations', { exact: true }).click()
        const firstCorrection = page.locator('input[id^="correction-"]').first()
        const correctionID = await firstCorrection.getAttribute('id')
        const repaymentID = correctionID.split('-')[1]
        await page.locator(`#correction-${repaymentID}-${firstID}`).fill('15.00')
        await page.locator(`#correction-${repaymentID}-${secondID}`).fill('10.00')
        await page.locator(`#reason-${repaymentID}`).fill('Reallocate repayment')
        await page.getByRole('button', { name: 'Review correction' }).click()
        await wait(page, `document.body.textContent.includes('Review allocation correction') && document.body.textContent.includes('Reallocate repayment') && document.body.textContent.includes('15.00') && document.body.textContent.includes('10.00')`, 'allocation correction review missing')
        await page.locator('button[value="save"]').click()
        await wait(page, `document.body.textContent.includes('Debt saved.') && document.body.textContent.includes('Paid: USD 15.00') && document.body.textContent.includes('Paid: USD 10.00') && document.body.textContent.includes('Reallocate repayment')`, 'allocation correction was not saved')
        const corrected = await page.locator('body').innerText()
        assert.match(corrected, /Principal outstanding[\s\S]*70\.00/)
        assert.match(corrected, /Allocation history[\s\S]*Reallocate repayment/)
        assert.match(corrected, new RegExp(`Installment ${secondID}: USD 10\\.00`))
        await assertNoOverflow(page, 'debt correction detail overflows at 390px')

        setGrants(db, workspace, [
          { Permission: 'workspace:read' }, { Permission: 'finance_accounts:read' }, { Permission: 'currencies:read' },
          { Permission: 'clients:read' }, { Permission: 'suppliers:read' }, { Permission: 'transactions:read' },
        ])
        await signIn(readerPage, origin, member)
        await go(readerPage, debtURL)
        await wait(readerPage, `document.body.textContent.includes('Installment supplier') && document.body.textContent.includes('70.00')`, 'read-only debt detail unavailable')
        assert.equal(await readerPage.getByText('Add installment', { exact: true }).count(), 0, 'read-only member saw installment form')
        assert.equal(await readerPage.getByText('Correct allocations', { exact: true }).count(), 0, 'read-only member saw allocation correction')
        assert.equal(await readerPage.getByRole('button', { name: 'Review repayment' }).count(), 0, 'read-only member saw repayment form')
        await assertNoOverflow(readerPage, 'read-only debt detail overflows at 390px')

        setGrants(db, workspace, [{ Permission: 'workspace:read' }])
        await go(readerPage, debtURL)
        await wait(readerPage, `document.body.textContent.includes('Debt unavailable') || document.body.textContent.includes('do not have permission')`, 'denied debt detail not concealed')
        assert.equal((await readerPage.locator('body').innerText()).includes('Installment supplier'), false, 'denied debt detail leaked counterparty')
      } finally {
        await readerContext.close()
        await context.close()
      }
    }, true)
  })

  test(`SSR receipt without expense category access ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      setGrants(db, workspace, [
        { Permission: 'workspace:read' },
        { Permission: 'finance_accounts:read' },
        { Permission: 'finance_accounts:update' },
        { Permission: 'transactions:read' },
        { Permission: 'transactions:create' },
        { Permission: 'currencies:read' },
        { Permission: 'payment_methods:read' },
      ])
      const [ownerContext, ownerPage] = await openPage(320, 800)
      const [memberContext, memberPage] = await openPage(320, 800)
      try {
        await signIn(ownerPage, origin)
        await createAccount(ownerPage, origin, workspace, { name: 'Restricted till', amount: '20.00', date: '2026-01-01' })

        await signIn(memberPage, origin, member)
        await go(memberPage, ownerPage.url())
        await memberPage.locator('button[value="start-out"]').click()
        await wait(memberPage, `document.body.textContent.includes('Expense categories are unavailable')`, 'expense should be denied')
        await memberPage.getByRole('link', { name: 'Cancel and return to account', exact: true }).click()
        await hydrated(memberPage, 'button[value="start-in"]')
        await memberPage.locator('button[value="start-in"]').click()
        await memberPage.locator('input[name="amount"]').fill('7.00')
        await memberPage.locator('input[name="effectiveOn"]').fill('2026-01-02')
        await memberPage.locator('input[name="description"]').fill('Restricted receipt')
        await memberPage.locator('input[name="receiptCategory"]').fill('Sales')
        await memberPage.locator('select[name="paymentMethod"]').selectOption({ value: 'cash' })
        await memberPage.locator('button[value="review"]').click()
        await wait(memberPage, `document.body.textContent.includes('Money in: 7.00 USD. Restricted receipt.')`, 'receipt review unavailable')
        await memberPage.locator('button[value="confirm"]').click()
        await wait(memberPage, `document.body.textContent.includes('Movement saved.') && document.body.textContent.includes('Restricted receipt') && document.body.textContent.includes('27.00')`, 'receipt was not recorded')
      } finally {
        await memberContext.close()
        await ownerContext.close()
      }
    }, true)
  })

  test(`SSR finance movement journey ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      run(db, `INSERT INTO transactions_expense_categories (workspace_id, name) VALUES (?, 'Supplies')`, workspace)
      setGrants(db, workspace, [
        { Permission: 'workspace:read' },
        { Permission: 'finance_accounts:read' },
        { Permission: 'transactions:read' },
        { Permission: 'currencies:read' },
        { Permission: 'payment_methods:read' },
        { Permission: 'expense_categories:read' },
      ])
      const [context, page] = await openPage(320, 800)
      const [readerContext, reader] = await openPage(320, 800)
      try {
        await signIn(page, origin)
        await createAccount(page, origin, workspace, { name: 'Till', amount: '100.00', date: '2026-01-01' })
        const accountURL = page.url()

        await page.locator('button[value="start-in"]').focus()
        await page.keyboard.press('Enter')
        await wait(page, `!!document.querySelector('input[name="amount"]')`, 'income form unavailable')
        await page.locator('input[name="amount"]').fill('0')
        await page.locator('input[name="effectiveOn"]').fill('2026-01-02')
        await page.locator('input[name="description"]').fill('Cash sale')
        await page.locator('input[name="receiptCategory"]').fill('Sales')
        await page.locator('select[name="paymentMethod"]').selectOption({ value: 'cash' })
        await page.locator('button[value="review"]').click()
        await wait(page, `document.body.textContent.includes('positive amount') && document.querySelector('input[name="description"]').value === 'Cash sale'`, 'invalid draft was not retained')
        await page.locator('input[name="amount"]').fill('10.00')
        await page.locator('button[value="review"]').click()
        await wait(page, `document.body.textContent.includes('Money in: 10.00 USD. Cash sale.') && document.body.textContent.includes('The balance will increase')`, 'income review missing')
        await page.getByRole('link', { name: 'Cancel and return to account', exact: true }).click()
        await hydrated(page, 'button[value="start-in"]')
        await wait(page, `document.body.textContent.includes('100.00') && !document.body.textContent.includes('Cash sale')`, 'cancel changed account history')
        await page.locator('button[value="start-in"]').click()
        await page.locator('input[name="amount"]').fill('10.00')
        await page.locator('input[name="effectiveOn"]').fill('2026-01-02')
        await page.locator('input[name="description"]').fill('Cash sale')
        await page.locator('input[name="receiptCategory"]').fill('Sales')
        await page.locator('select[name="paymentMethod"]').selectOption({ value: 'cash' })
        await page.locator('button[value="review"]').click()
        await page.locator('button[value="confirm"]').click()
        await wait(page, `document.body.textContent.includes('Movement saved.') && document.body.textContent.includes('Cash sale')`, 'income not recorded')

        await page.locator('button[value="start-out"]').click()
        await page.locator('input[name="amount"]').fill('5.00')
        await page.locator('input[name="effectiveOn"]').fill('2026-01-03')
        await page.locator('input[name="description"]').fill('Paper')
        await page.locator('select[name="categoryId"]').selectOption({ label: 'Supplies' })
        await page.locator('select[name="paymentMethod"]').selectOption({ value: 'cash' })
        await page.locator('button[value="review"]').click()
        await wait(page, `document.body.textContent.includes('decrease') && document.body.textContent.includes('Supplies')`, 'expense review missing')
        await page.locator('button[value="confirm"]').click()
        await wait(page, `document.body.textContent.includes('Movement saved.') && document.body.textContent.includes('Paper') && document.body.textContent.includes('Cash sale')`, 'expense not recorded')
        const correctionDate = page.locator('input[name="effectiveOn"]')
        for (let attempt = 0; ; attempt++) {
          await page.locator('tr:has-text("Cash sale") button[value="start-correction"]').click()
          try {
            await correctionDate.waitFor({ state: 'visible', timeout: 500 })
            break
          } catch (error) {
            if (error.name !== 'TimeoutError' || attempt >= 29) throw error
          }
        }
        await correctionDate.fill('2026-01-04')
        await page.locator('input[name="reason"]').fill('Wrong sale')
        await page.locator('button[value="review"]').click()
        await wait(page, `document.body.textContent.includes('compensating movement') && document.body.textContent.includes('decrease')`, 'correction review missing')
        await page.locator('button[value="confirm"]').click()
        await wait(page, `document.body.textContent.includes('Wrong sale') && document.body.textContent.includes('View original movement')`, 'correction history missing')

        await page.locator('button[value="start-out"]').click()
        await page.locator('input[name="amount"]').fill('1000.00')
        await page.locator('input[name="effectiveOn"]').fill('2026-01-05')
        await page.locator('input[name="description"]').fill('Too much')
        await page.locator('select[name="categoryId"]').selectOption({ label: 'Supplies' })
        await page.locator('select[name="paymentMethod"]').selectOption({ value: 'cash' })
        await page.locator('button[value="review"]').click()
        await page.locator('button[value="confirm"]').click()
        await wait(page, `document.body.textContent.includes('sufficient funds') && document.querySelector('input[name="description"]').value === 'Too much'`, 'insufficient funds did not retain draft')
        await assertNoOverflow(page, 'movement form overflows at 320px')

        await signIn(reader, origin, member)
        await go(reader, accountURL)
        await wait(reader, `document.body.textContent.includes('Cash sale')`, 'reader could not view history')
        assert.equal(await reader.evaluate(() => !!document.querySelector('button[name="movementAction"]')), false, 'reader can record or correct a movement')
      } finally {
        await readerContext.close()
        await context.close()
      }
    }, true)
  })

  test(`SSR finance transfer journey ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      setGrants(db, workspace, [
        { Permission: 'workspace:read' },
        { Permission: 'finance_accounts:read' },
        { Permission: 'currencies:read' },
      ])
      const [context, page] = await openPage(320, 800)
      const [readerContext, reader] = await openPage(320, 800)
      try {
        await signIn(page, origin)
        await createAccount(page, origin, workspace, { name: 'Transfer till', amount: '100.00', date: '2026-01-01' })
        const sourceURL = page.url()
        await page.locator('button[name="transferAction"][value="start"]').focus()
        await page.keyboard.press('Enter')
        await page.locator('input[name="amount"]').fill('25.00')
        await page.locator('input[name="effectiveOn"]').fill('2026-01-02')
        const refreshAccounts = page.getByRole('button', { name: 'Refresh accounts' })
        await refreshAccounts.click()
        await page.locator('#transfer-error').waitFor()
        const [accounts] = await Promise.all([
          page.waitForEvent('popup'),
          page.getByRole('link', { name: 'Open accounts in a new tab' }).click(),
        ])
        await accounts.getByRole('link', { name: 'Create account', exact: true }).first().waitFor()
        await createAccount(accounts, origin, workspace, { name: 'Transfer bank', amount: '0.00', date: '2026-01-01' })
        await accounts.close()
        await refreshAccounts.click()
        await wait(page, `document.activeElement?.id === 'transfer-destination'`, 'destination did not regain focus')
        const destination = page.locator('#transfer-destination')
        assert.equal(await destination.inputValue(), '')
        assert.equal(await page.locator('#transfer-amount').inputValue(), '25.00')
        assert.equal(await page.locator('#transfer-date').inputValue(), '2026-01-02')
        await destination.selectOption({ label: 'Transfer bank' })
        await page.locator('button[name="transferAction"][value="review"]').click()
        await wait(page, `document.body.textContent.includes('Transfer till') && document.body.textContent.includes('Transfer bank') && document.body.textContent.includes('25.00')`, 'transfer review missing effects')
        let writes = 0
        let dropped = false
        let droppedColumns = false
        const accountId = new URL(sourceURL).pathname.split('/').at(-1)
        let refresh
        const interruptRead = async route => {
          const request = route.request()
          if (request.method() === 'POST') writes++
          if (!writes || request.method() !== 'GET' || request.resourceType() !== 'fetch') return route.continue()
          const url = decodeURIComponent(request.url())
          if (!dropped && url.includes(accountId)) dropped = true
          else if (refresh && !droppedColumns && url.includes('finance.account_movements')) droppedColumns = true
          else return route.continue()
          if (refresh) await refresh.promise
          return route.abort()
        }
        const retryRead = async () => {
          if (app !== 'root') return
          const retry = page.getByRole('button', { name: 'Retry loading movements' })
          await retry.waitFor({ timeout: 10000 })
          assert.ok(dropped)
          if (refresh) assert.ok(droppedColumns)
          const receipt = page.getByText(/^Transfer: .+/)
          const savedId = await receipt.innerText()
          assert.equal(await page.getByText('Current balance', { exact: false }).count(), 0)
          await retry.click()
          await page.getByRole('link', { name: 'View source movement', exact: true }).waitFor()
          assert.equal(await receipt.innerText(), savedId)
          assert.equal(writes, 1)
        }
        if (app === 'root') await page.route('**/*', interruptRead)
        await page.locator('button[name="transferAction"][value="confirm"]').click()
        await retryRead()
        await wait(page, `document.body.textContent.includes('Transfer recorded') && document.body.textContent.includes('View source movement') && document.body.textContent.includes('View destination movement')`, 'transfer confirmation or linked movements missing')
        await page.getByRole('link', { name: 'View source movement', exact: true }).click()
        await hydrated(page, 'button[name="transferAction"][value="start-correction"]')
        await page.locator('button[name="transferAction"][value="start-correction"]').click()
        await page.locator('input[name="effectiveOn"]').fill('2026-01-03')
        await page.locator('input[name="reason"]').fill('Incorrect transfer')
        await page.locator('button[name="transferAction"][value="review"]').click()
        await wait(page, `document.body.textContent.includes('Incorrect transfer') && document.body.textContent.includes('Transfer bank')`, 'correction review missing')
        writes = 0
        dropped = false
        refresh = Promise.withResolvers()
        try {
          await page.locator('button[name="transferAction"][value="confirm"]').click()
          await wait(page, `document.body.textContent.includes('Transfer corrected')`, 'correction not confirmed')
          if (app === 'root') {
            await page.getByText('Refreshing movements…', { exact: true }).waitFor()
            await page.getByRole('link', { name: 'View destination movement', exact: true }).waitFor()
          }
        } finally {
          refresh.resolve()
        }
        await retryRead()
        if (app === 'root') await page.unroute('**/*', interruptRead)
        await page.getByRole('link', { name: 'View source movement', exact: true }).click()
        await hydrated(page, '#movements')
        await complete(page, 'transfer styles not ready')
        const movements = page.getByRole('table', { name: 'Movements' })
        const correction = movements.getByRole('row').filter({ hasText: 'Incorrect transfer' })
        await correction.getByText('Transfer correction', { exact: true }).waitFor()
        const correctionId = await correction.getAttribute('id')
        await page.waitForURL(url => url.hash === '#' + correctionId)
        await wait(page, `document.getElementById(location.hash.slice(1)).getBoundingClientRect().top < innerHeight`, 'correction below viewport')
        await correction.getByText('USD 25.00', { exact: true }).waitFor()
        const original = correction.getByRole('link', { name: 'View original movement' })
        await original.waitFor()
        assert.match(await movements.locator(await original.getAttribute('href')).innerText(), /Corrected/)
        await correction.getByRole('link', { name: 'View other movement' }).waitFor()
        assert.ok(await correction.evaluate(row => [row, ...row.cells, row.closest('table').parentElement]
          .every(element => element.scrollWidth <= element.clientWidth)), 'movement requires horizontal panning')
        await assertNoOverflow(page, 'transfer journey overflows at 320px')

        await page.getByRole('button', { name: 'Compare in table: Movements' }).press('Enter')
        await page.keyboard.press('Tab')
        assert.ok(await movements.evaluate(table => table.parentElement === document.activeElement), 'comparison not keyboard reachable')
        await page.keyboard.press('ArrowRight')
        await wait(page, `document.activeElement.contains(document.querySelector('#movements table')) && document.activeElement.scrollLeft > 0`, 'comparison did not scroll')
        await assertNoOverflow(page, 'movement comparison overflows at 320px')

        await signIn(reader, origin, member)
        await go(reader, sourceURL)
        await hydrated(reader, '#movements')
        await reader.getByText('Transfer correction', { exact: true }).waitFor()
        assert.equal(await reader.evaluate(() => !!document.querySelector('button[name="transferAction"]')), false, 'reader can submit a transfer')
      } finally {
        await readerContext.close()
        await context.close()
      }
    }, true)
  })

  test(`SSR expected expense journey ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      const [context, page] = await openPage(375, 812)
      try {
        await page.route('**/*', route => requestAllowed(route, origin))
        await signIn(page, origin)
        const base = `${origin}/workspaces/${workspace}/finance`
        await go(page, `${base}/suppliers/new`)
        await page.locator('#supplier-name').fill('Forecast supplier')
        await page.locator('form:has(#supplier-name) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Supplier saved.')`, 'supplier creation failed')
        await createAccount(page, origin, workspace, { name: 'Forecast account', amount: '100.00', date: '2020-01-01' })
        await go(page, `${base}/payables`)
        await page.getByRole('link', { name: 'Expected expenses' }).click()
        await page.getByRole('link', { name: 'Plan an expense' }).click()
        await hydrated(page, 'select[name="supplierId"]')
        await page.locator('select[name="supplierId"]').selectOption({ label: 'Forecast supplier' })
        await page.locator('input[name="concept"]').fill('Rent forecast')
        await page.locator('input[name="amount"]').fill('50.00')
        await page.locator('select[name="currency"]').selectOption('USD')
        await page.locator('input[name="dueOn"]').fill('2020-02-01')
        await page.getByRole('button', { name: 'Review forecast' }).click()
        await wait(page, `document.body.textContent.includes('Review before confirming')`, 'forecast review missing')
        assert.equal(await page.locator('dt:has-text("Supplier") + dd').innerText(), 'Forecast supplier', 'forecast review did not show the supplier name')
        await page.getByRole('button', { name: 'Confirm' }).click()
        await wait(page, `document.body.textContent.includes('Forecast saved.') && document.body.textContent.includes('Rent forecast')`, 'forecast creation failed')
        await assertNoOverflow(page, 'forecast detail overflowed at 375px')
        const forecastURL = page.url().split('?')[0]
        assert.equal(await page.getByRole('button', { name: 'Convert to bill' }).count(), 0)
        const setup = page.getByRole('link', { name: 'Manage expense categories (new tab)' })
        assert.equal(await setup.getAttribute('href'), `/workspaces/${workspace}/settings/transactions/categories`)
        assert.equal(await setup.getAttribute('target'), '_blank')
        run(db, `INSERT INTO transactions_expense_categories(workspace_id,name) VALUES (?,'Materials')`, workspace)
        await page.getByRole('button', { name: 'Check categories' }).click()
        await page.getByRole('button', { name: 'Convert to bill' }).waitFor()
        assert.equal(page.url(), forecastURL)
        await go(page, `${base}/payables`)
        await wait(page, `document.body.textContent.includes('No visible supplier bills.')`, 'forecast created a payable')
        await go(page, `${base}/position?asOf=2020-02-01`)
        await wait(page, `document.body.textContent.includes('No recognized expenses for this date.')`, 'forecast appeared as a recognized expense')
        await go(page, forecastURL)
        const conversion = page.locator('form:has(input[name="documentNumber"])')
        assert.equal(await page.locator('html').getAttribute('data-theme'), 'brand')
        for (const theme of ['dark', 'light']) {
          run(db, `UPDATE users SET theme = ? WHERE email = ?`, theme, owner)
          await go(page, forecastURL)
          assert.equal(await conversion.count(), 0, 'conversion opened before choosing it')
          await page.getByRole('button', { name: 'Convert to bill' }).click()
          assert.equal(await page.locator('html').getAttribute('data-theme'), `brand-${theme}`)
          const appearance = await conversion.locator('button[type="submit"]').evaluate(button => {
            const styles = getComputedStyle(button)
            return { primary: getComputedStyle(document.documentElement).getPropertyValue('--shadcn-primary').trim(), background: styles.backgroundColor }
          })
          assert.ok(appearance.primary && appearance.background !== 'rgba(0, 0, 0, 0)', `${theme} theme lacks a visible primary action`)
          await conversion.locator('[name="amount"]').focus()
          await page.keyboard.press('Tab')
          assert.equal(await page.evaluate(() => document.activeElement?.getAttribute('name')), 'currency')
          assert.equal(await page.evaluate(() => document.activeElement?.matches(':focus-visible')), true, `${theme} theme lacks keyboard focus`)
          if (process.env.DCS457_UX_EVIDENCE) await page.screenshot({ path: `${process.env.DCS457_UX_EVIDENCE}/dcs457-${app}-${theme}.png`, fullPage: true })
        }
        const fields = ['amount', 'currency', 'effectiveOn', 'dueOn', 'documentNumber', 'categoryId', 'classification', 'reason']
        const layout = await conversion.locator('label').evaluateAll(labels => labels.map(label => {
          const control = label.control || label.querySelector('input, select')
          const box = label.getBoundingClientRect()
          const style = control && getComputedStyle(control)
          return { top: box.top, bottom: box.bottom, border: style?.borderTopWidth, height: control?.getBoundingClientRect().height }
        }))
        assert.equal(layout.length, fields.length)
        for (let i = 0; i < layout.length; i++) {
          assert.ok(Number.parseFloat(layout[i].border) >= 1 && layout[i].height >= 40, `conversion control ${fields[i]} lacks a visible boundary or usable height`)
          if (i > 0) assert.ok(layout[i].top > layout[i - 1].bottom, `conversion fields ${fields[i - 1]} and ${fields[i]} overlap`)
        }
        await conversion.locator('[name="amount"]').focus()
        for (let i = 1; i < fields.length; i++) {
          let active = fields[i - 1]
          for (let tab = 0; tab < 6 && active === fields[i - 1]; tab++) {
            await page.keyboard.press('Tab')
            active = await page.evaluate(() => document.activeElement?.getAttribute('name'))
          }
          assert.equal(active, fields[i], `keyboard skipped ${fields[i]}`)
        }
        await page.keyboard.press('Tab')
        assert.equal(await page.evaluate(() => document.activeElement?.textContent?.trim()), 'Review conversion')
        assert.equal(await page.evaluate(() => document.activeElement?.matches(':focus-visible')), true, 'review button lacks keyboard focus')
        if (process.env.DCS457_UX_EVIDENCE) await page.screenshot({ path: `${process.env.DCS457_UX_EVIDENCE}/dcs457-${app}-focus.png`, fullPage: true })
        await page.locator('input[name="amount"]').fill('55.00')
        await page.locator('input[name="effectiveOn"]').fill('2020-01-01')
        await page.locator('input[name="documentNumber"]').fill('INV-1')
        await page.locator('select[name="categoryId"]').selectOption({ label: 'Materials' })
        await page.locator('input[name="reason"]').fill('Historical bill')
        await page.locator('input[name="dueOn"]').fill('2019-12-31')
        await page.getByRole('button', { name: 'Review conversion' }).click()
        await wait(page, `document.body.textContent.includes('Review your draft') && document.querySelector('input[name="documentNumber"]')?.value === 'INV-1'`, 'invalid conversion did not retain its draft')
        assert.ok((await page.locator('body').innerText()).includes('Due date must be on or after the issue date.'), 'due date error did not explain the correction')
        await wait(page, `document.activeElement?.getAttribute('name') === 'dueOn'`, 'due date error did not receive focus')
        assert.equal(await page.locator('input[name="dueOn"]').getAttribute('aria-describedby'), 'expense-error')
        assert.equal(await page.locator('select[name="categoryId"] option:checked').innerText(), 'Materials', 'category selection was not retained')
        await assertNoOverflow(page, 'conversion recovery overflowed at 375px')
        assert.equal(await page.locator('html').getAttribute('data-theme'), 'brand-light')
        const recoveryStyle = await page.locator('input[name="dueOn"]').evaluate(input => {
          const style = getComputedStyle(input)
          return { height: input.getBoundingClientRect().height, border: style.borderTopWidth, background: getComputedStyle(document.body).backgroundColor }
        })
        assert.ok(recoveryStyle.height >= 40 && Number.parseFloat(recoveryStyle.border) >= 1, 'recovery field lacks a visible usable control')
        assert.notEqual(recoveryStyle.background, 'rgba(0, 0, 0, 0)', 'recovery page lacks theme colors')
        if (process.env.DCS457_UX_EVIDENCE) await page.screenshot({ path: `${process.env.DCS457_UX_EVIDENCE}/dcs457-${app}-invalid-light.png`, fullPage: true })
        run(db, `UPDATE users SET theme = ? WHERE email = ?`, 'dark', owner)
        await go(page, forecastURL)
        await page.getByRole('button', { name: 'Convert to bill' }).click()
        await page.locator('input[name="amount"]').fill('55.00')
        await page.locator('input[name="effectiveOn"]').fill('2020-01-01')
        await page.locator('input[name="documentNumber"]').fill('INV-1')
        await page.locator('select[name="categoryId"]').selectOption({ label: 'Materials' })
        await page.locator('input[name="reason"]').fill('Historical bill')
        await page.locator('input[name="dueOn"]').fill('2019-12-31')
        await page.getByRole('button', { name: 'Review conversion' }).click()
        await wait(page, `document.body.textContent.includes('Due date must be on or after the issue date.') && document.querySelector('input[name="documentNumber"]')?.value === 'INV-1' && document.querySelector('select[name="categoryId"] option:checked')?.textContent === 'Materials'`, 'dark recovery page unavailable')
        assert.equal(await page.locator('html').getAttribute('data-theme'), 'brand-dark')
        assert.notEqual(await page.locator('body').evaluate(body => getComputedStyle(body).backgroundColor), recoveryStyle.background, 'dark recovery retained the light background')
        await wait(page, `document.activeElement?.getAttribute('name') === 'dueOn'`, 'dark recovery lost error focus')
        assert.equal(await page.locator('select[name="categoryId"] option:checked').innerText(), 'Materials')
        await assertNoOverflow(page, 'dark conversion recovery overflowed at 375px')
        if (process.env.DCS457_UX_EVIDENCE) await page.screenshot({ path: `${process.env.DCS457_UX_EVIDENCE}/dcs457-${app}-invalid-dark.png`, fullPage: true })
        let active = 'dueOn'
        for (let tab = 0; tab < 6 && active === 'dueOn'; tab++) {
          await page.keyboard.press('Tab')
          active = await page.evaluate(() => document.activeElement?.getAttribute('name'))
        }
        assert.equal(active, 'documentNumber', 'keyboard did not leave the invalid due date for the next field')
        await page.locator('input[name="dueOn"]').fill('2020-02-01')
        await page.getByRole('button', { name: 'Review' }).click()
        await wait(page, `document.body.textContent.includes('Review before confirming') && document.body.textContent.includes('INV-1')`, 'conversion review missing')
        assert.equal(await page.locator('dt:has-text("Expense category") + dd').innerText(), 'Materials', 'conversion review did not show the category name')
        await page.getByRole('button', { name: 'Confirm' }).click()
        await wait(page, `document.body.textContent.includes('Supplier bill') && document.body.textContent.includes('55.00 USD')`, 'converted bill missing')
        await go(page, forecastURL)
        await wait(page, `document.body.textContent.includes('Converted')`, 'forecast did not retain conversion')
        assert.equal(await page.getByRole('button', { name: 'Review conversion' }).count(), 0, 'converted forecast offered another conversion')
        await page.getByRole('link', { name: 'View supplier bill' }).click()
        await wait(page, `document.body.textContent.includes('55.00 USD')`, 'linked bill missing')
        await go(page, `${base}/position?asOf=2020-02-01`)
        await wait(page, `document.body.textContent.includes('Fixed expenses') && document.body.textContent.includes('55.00') && document.body.textContent.includes('INV-1')`, 'classified expense totals missing')
        await assertNoOverflow(page, 'expense position overflowed at 375px')
        const expenseLink = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Recognized expenses', exact: true }) }).getByRole('link', { name: 'INV-1' })
        assert.ok((await expenseLink.innerText()).includes('Forecast supplier'), 'recognized expense link lacks supplier name')
        await expenseLink.click()
        await wait(page, `document.body.textContent.includes('55.00 USD') && document.body.textContent.includes('Back to financial position')`, 'expense bill drill-down missing')
      } finally {
        await context.close()
      }
    }, true)
  })

  test(`SSR card payment and statement ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      run(db, `INSERT INTO transactions_expense_categories(workspace_id,name) VALUES (?,'Card fees')`, workspace)
      setGrants(db, workspace, [{ Permission: 'workspace:read' }])
      const [context, page] = await openPage(375, 812)
      const tabTo = async (target, direction = 'Tab') => {
        for (let i = 0; i < 150; i++) {
          await page.keyboard.press(direction)
          if (await target.evaluate(element => element === document.activeElement)) {
            assert.equal(await target.isVisible(), true, 'focused control is not visible')
            return
          }
        }
        assert.fail(`Keyboard traversal did not reach ${await target.getAttribute('name') ?? await target.innerText()}`)
      }
      try {
        await signIn(page, origin)
        await createAccount(page, origin, workspace, { name: 'Payment bank', amount: '100.00', date: '2020-01-01' })
        const base = `${origin}/workspaces/${workspace}/finance`
        await go(page, `${base}/cards/new`)
        await page.locator('#card-name').fill('Statement card')
        if (app === 'root') await page.locator('#card-currency').selectOption('USD')
        else await page.locator('#card-currency').fill('USD')
        await page.locator('#card-amount').fill('40.00')
        await page.locator('#card-date').fill('2020-01-01')
        await page.locator('#card-reference').fill('Opening evidence')
        await page.locator('#card-reason').fill('Historical opening')
        await page.locator('input[name="attested"]').check()
        await page.locator('button[value="review"]').click()
        await page.locator('button[value="confirm"]').click()
        await wait(page, `document.body.textContent.includes('Card saved.')`, 'card creation failed')
        const cardURL = page.url().split('?')[0]
        const start = page.getByRole('button', { name: 'Record payment', exact: true })
        await tabTo(start)
        await page.keyboard.press('Enter')
        await page.getByLabel('Bank account').selectOption({ label: 'Payment bank · USD' })
        await page.getByLabel('Payment amount').fill('10.00')
        assert.equal(await page.getByLabel('Payment amount').getAttribute('inputmode'), 'decimal')
        await page.getByLabel('Payment date').fill('2020-01-02')
        await page.getByLabel('Payment reference').fill('payment-460')
        await page.getByLabel('Reason (if required)').fill('Historical payment')
        await tabTo(page.getByRole('button', { name: 'Review', exact: true }))
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('Account balance after')`, 'payment review missing')
        assert.match(await page.locator('main').innerText(), /Payment bank/)
        assert.match(await page.locator('main').innerText(), /90[.,]00/)
        assert.match(await page.locator('main').innerText(), /30[.,]00/)
        await assertNoOverflow(page, 'payment review overflowed at 375px')
        const other = await context.newPage()
        try {
          await go(other, cardURL)
          await other.getByRole('button', { name: 'Record payment', exact: true }).click()
          await other.getByLabel('Bank account').selectOption({ label: 'Payment bank · USD' })
          await other.getByLabel('Payment amount').fill('1.00')
          await other.getByLabel('Payment date').fill('2020-01-02')
          await other.getByLabel('Payment reference').fill('concurrent-payment')
          await other.getByLabel('Reason (if required)').fill('Historical payment')
          await other.getByRole('button', { name: 'Review', exact: true }).click()
          await other.getByRole('button', { name: 'Confirm', exact: true }).click()
          await wait(other, `document.body.textContent.includes('Payment recorded.')`, 'concurrent payment missing')
        } finally {
          await other.close()
        }
        const confirm = page.getByRole('button', { name: 'Confirm', exact: true })
        await tabTo(confirm)
        await page.keyboard.press('Enter')
        await wait(page, `document.querySelector('#payment-error')?.textContent.includes('may have changed')`, 'stale payment was not rejected')
        assert.match(await page.locator('[role="alert"]:not([data-ui-sdk-announcer])').innerText(), /may have changed/)
        assert.equal(await page.getByLabel('Payment amount').inputValue(), '10.00')
        assert.equal(await page.getByLabel('Payment reference').inputValue(), 'payment-460')
        await tabTo(page.getByRole('button', { name: 'Review', exact: true }))
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('Account balance after')`, 'stale payment did not recover')
        assert.match(await page.locator('main').innerText(), /89[.,]00/)
        assert.match(await page.locator('main').innerText(), /29[.,]00/)
        await tabTo(page.getByRole('button', { name: 'Confirm', exact: true }))
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('Payment recorded.') && document.body.textContent.includes('payment-460')`, 'payment status missing')
        assert.match(await page.locator('main').innerText(), /payment-460/)
        if (app === 'root') await page.getByRole('button', { name: 'Compare statement', exact: true }).click()
        await page.locator('#statement-date').fill('2020-01-03')
        await page.locator('#statement-balance').fill('29.00')
        await page.locator('#statement-credit').fill('invalid')
        await page.locator('#statement-reference').fill('statement-cancel')
        await tabTo(page.getByRole('button', { name: 'Review comparison' }))
        await page.keyboard.press('Enter')
        await wait(page, `document.querySelector('#statement-error')?.textContent.includes('available credit')`, 'invalid statement was not rejected')
        assert.match(await page.locator('[role="alert"]:not([data-ui-sdk-announcer])').innerText(), /available credit/)
        assert.equal(await page.locator('input[name="availableCredit"]').inputValue(), 'invalid')
        assert.equal(await page.locator('input[name="reference"]').inputValue(), 'statement-cancel')
        await page.locator('input[name="availableCredit"]').fill('100.00')
        await tabTo(page.getByRole('button', { name: 'Review comparison' }))
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('Calculated balance')`, 'statement review missing')
        const statementCancel = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Compare statement' }) }).getByRole('link', { name: 'Cancel and return to card' })
        await tabTo(statementCancel, 'Shift+Tab')
        await Promise.all([page.waitForNavigation({ waitUntil: 'load' }), page.keyboard.press('Enter')])
        await hydrated(page, app === 'root' ? '#record-card-payment' : '#statement-date')
        assert.equal(page.url(), cardURL)
        assert.match(await page.locator('main').innerText(), /payment-460/)
        assert.doesNotMatch(await page.locator('main').innerText(), /statement-cancel/)
        if (app === 'root') await page.getByRole('button', { name: 'Compare statement', exact: true }).click()
        await page.locator('#statement-date').fill('2020-01-03')
        await page.locator('#statement-balance').fill('34.00')
        await page.locator('#statement-credit').fill('100.00')
        await page.locator('#statement-reference').fill('statement-460')
        await tabTo(page.getByRole('button', { name: 'Review comparison' }))
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('Explain the difference before confirming.')`, 'mismatch was not explained')
        assert.match(await page.locator('main').innerText(), /5[.,]00/)
        assert.equal(await page.getByRole('button', { name: 'Confirm', exact: true }).count(), 0)
        await tabTo(page.getByRole('button', { name: 'Edit draft' }))
        await page.keyboard.press('Enter')
        await wait(page, `document.querySelector('input[name="issuerBalance"]')?.value === '34.00' && document.querySelector('input[name="reference"]')?.value === 'statement-460'`, 'statement draft was not retained')
        assert.equal(await page.locator('input[name="issuerBalance"]').inputValue(), '34.00')
        assert.equal(await page.locator('input[name="reference"]').inputValue(), 'statement-460')
        if (app === 'root') {
          await page.getByRole('button', { name: 'Review comparison' }).click()
          await page.getByRole('button', { name: 'Explain difference' }).click()
        }
        await page.getByLabel('Adjustment type, if needed').selectOption('fee')
        await page.getByLabel('Expense category').selectOption({ label: 'Card fees' })
        await page.getByLabel('Expense classification').selectOption('variable')
        await page.getByLabel('Mismatch reason').fill('Issuer fee')
        await tabTo(page.getByRole('button', { name: 'Review comparison' }))
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('Difference') && document.body.textContent.includes('Issuer fee')`, 'mismatch review missing')
        assert.match(await page.locator('main').innerText(), /5[.,]00/)
        assert.match(await page.locator('main').innerText(), /Card fees/)
        assert.match(await page.locator('main').innerText(), /Variable/)
        assert.equal(await page.locator('dt:has-text("Adjustment type") + dd').innerText(), 'Fee')
        await tabTo(page.getByRole('button', { name: 'Confirm', exact: true }))
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('Statement comparison recorded.') && document.body.textContent.includes('statement-460')`, 'statement status missing')
        assert.match(await page.locator('main').innerText(), /statement-460/)
        assert.match(await page.locator('main').innerText(), /Issuer fee/)
        assert.match(await page.locator('main').innerText(), /Card fees/)
        assert.match(await page.locator('main').innerText(), /Variable/)
        assert.match(await page.locator('main').innerText(), /\bFee\b/)
        assert.match(await page.locator('main').innerText(), /payment-460/)
        await assertNoOverflow(page, 'card history overflowed at 375px')
        await go(page, `${base}/position?asOf=2020-01-03`)
        const cardExpenses = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Card interest and fees (payment allocation unknown)' }) })
        await waitVisible(page, cardExpenses, 'card expense report missing')
        assert.match(await cardExpenses.innerText(), /Statement card/)
        assert.match(await cardExpenses.innerText(), /Card fees/)
        assert.match(await cardExpenses.innerText(), /Variable/)
        assert.match(await cardExpenses.innerText(), /5[.,]00/)
        assert.doesNotMatch(await cardExpenses.innerText(), /\bPaid\b|\bOutstanding\b/)
        if (app === 'root') {
          assert.equal(await page.getByRole('button', { name: /^Columns:/ }).count(), 3, 'only populated position sections should offer columns')
          assert.equal(await cardExpenses.getByRole('button', { name: /^Columns:/ }).count(), 1)
        }
        const charges = cardExpenses.getByRole('table', { name: /Card interest and fees/ })
        assert.ok(await charges.evaluate(table => table.scrollWidth <= table.parentElement.clientWidth), 'card fees require horizontal scrolling')
        const compare = cardExpenses.getByRole('button', { name: /Compare in table/ })
        await compare.click()
        assert.equal(await compare.getAttribute('aria-pressed'), 'true')
        await compare.click()
        const feeCard = charges.getByRole('link', { name: 'Statement card' })
        assert.equal(new URL(await feeCard.getAttribute('href'), origin).href, `${cardURL}?positionAsOf=2020-01-03`)
        await feeCard.click()
        await page.getByRole('link', { name: 'Back to financial position' }).click()
        await wait(page, `location.pathname.endsWith('/finance/position') && document.querySelector('input[name="asOf"]')?.value === '2020-01-03'`, 'fee return lost the report date')
        if (app === 'root') {
          const balances = page.getByRole('table', { name: 'Account balances' })
          const currency = balances.getByRole('columnheader', { name: 'Currency' })
          await currency.waitFor({ state: 'attached' })
          await page.getByRole('button', { name: 'Columns: Account balances' }).click()
          await page.getByRole('checkbox', { name: 'Currency' }).click()
          await currency.waitFor({ state: 'detached' })
          await go(page, page.url())
          assert.equal(await currency.count(), 0)
          assert.match(await balances.innerText(), /USD 89[.,]00/)
        }
        const [deniedContext, deniedPage] = await openPage(375, 812)
        try {
          await signIn(deniedPage, origin, member)
          await go(deniedPage, cardURL)
          assert.equal(await deniedPage.getByRole('button', { name: 'Record payment', exact: true }).count(), 0)
          assert.equal(await deniedPage.getByRole('button', { name: 'Review comparison' }).count(), 0)
          assert.doesNotMatch(await deniedPage.locator('main').innerText(), /payment-460|statement-460/)
        } finally {
          await deniedContext.close()
        }
      } finally {
        await context.close()
      }
    }, true)
  })

  test(`SSR card payable purchase ${app}`, { timeout: 900_000 }, async () => {
    const proxyPort = await port()
    const denySupplier = { value: false }
    const dropCardCredit = { value: false }
    const proxy = receivableProxy(proxyPort, { value: false }, denySupplier, { value: '' }, dropCardCredit)
    await new Promise(resolve => proxy.server.listen(proxyPort, '127.0.0.1', resolve))
    try {
      let backendURL
      await appFixture(app, false, async (origin, db) => {
        const workspace = workspaceId(db)
        run(db, `INSERT INTO transactions_expense_categories(workspace_id,name) VALUES (?,'Card supplies')`, workspace)
        setGrants(db, workspace, [{ Permission: 'workspace:read' }])
        const [context, page] = await openPage(375, 812)
        const [memberContext, memberPage] = await openPage(375, 812)
        try {
          await signIn(page, origin)
          const base = `${origin}/workspaces/${workspace}/finance`
          await go(page, `${base}/suppliers/new`)
          await page.locator('#supplier-name').fill('Card supplier')
          await page.locator('form:has(#supplier-name) button[type="submit"]').click()
          await wait(page, `document.body.textContent.includes('Supplier saved.')`, 'supplier creation failed')
          await go(page, `${base}/cards/new`)
          await page.locator('#card-name').fill('Purchase card')
        if (app === 'root') await page.locator('#card-currency').selectOption('USD')
        else await page.locator('#card-currency').fill('USD')
          await page.locator('#card-amount').fill('10.00')
          await page.locator('#card-date').fill('2020-01-01')
          await page.locator('#card-reference').fill('Opening evidence')
          await page.locator('#card-reason').fill('Historical opening')
          await page.locator('input[name="attested"]').check()
          await page.locator('button[value="review"]').click()
          await page.locator('button[value="confirm"]').click()
          await wait(page, `document.body.textContent.includes('Card saved.')`, 'card creation failed')
          await go(page, `${base}/payables/new`)
          await page.locator('select[name="supplierId"]').selectOption({ label: 'Card supplier' })
          await page.locator('input[name="amount"]').fill('50.00')
          await page.locator('select[name="currency"]').selectOption('USD')
          await page.locator('select[name="categoryId"]').selectOption({ label: 'Card supplies' })
          await page.locator('input[name="effectiveOn"]').fill('2020-01-01')
          await page.locator('input[name="dueOn"]').fill('2020-01-31')
          await page.locator('input[name="reason"]').fill('Historical bill')
          await page.locator('form:has(select[name="supplierId"]) button[type="submit"]').click()
          await wait(page, `document.body.textContent.includes('Supplier bill') && document.body.textContent.includes('50.00 USD')`, 'bill creation failed')
          const bill = page.url().split('?')[0]
          const contextBill = `${bill}?positionAsOf=2020-01-31`
          await go(page, contextBill)
          const start = page.getByRole('button', { name: 'Record card purchase' })
          await start.focus()
          await page.keyboard.press('Enter')
          await wait(page, `document.body.textContent.includes('Record card purchase') && document.querySelector('#card-purchase-cardId')`, 'dedicated purchase form missing')
          assert.match(await page.locator('main').innerText(), /No bank account moves/)
          assert.equal(await page.getByRole('link', { name: 'Cancel and return to bill' }).getAttribute('href'), `${new URL(bill).pathname}?positionAsOf=2020-01-31`)
          await page.getByRole('link', { name: 'Cancel and return to bill' }).focus()
          await page.keyboard.press('Enter')
          await wait(page, `location.pathname === ${JSON.stringify(new URL(bill).pathname)} && new URLSearchParams(location.search).get('positionAsOf') === '2020-01-31'`, 'cancel link did not return to bill')
          assert.match(page.url(), /positionAsOf=2020-01-31/)
          await hydrated(page, 'form:has(input[name="kind"][value="cardPurchase"]) button[value="start"]')
          await page.getByRole('button', { name: 'Record card purchase' }).click()
          await wait(page, `document.querySelector('#card-purchase-cardId') !== null`, 'dedicated purchase form missing again')
          await page.locator('#card-purchase-cardId').selectOption({ label: 'Purchase card · USD' })
          await page.locator('#card-purchase-amount').fill('20.00')
          await page.locator('#card-purchase-reference').fill('receipt-card-1')
          await page.locator('#card-purchase-effectiveOn').fill('2020-01-02')
          await page.locator('#card-purchase-reason').fill('Historical purchase')
          denySupplier.value = true
          await page.locator('#card-purchase-cardId').locator('xpath=ancestor::form').locator('button[value="review"]').focus()
          await page.keyboard.press('Enter')
          await wait(page, `document.body.textContent.includes('Supplier unavailable.')`, 'denied supplier did not stop review')
          assert.equal(await page.locator('#card-purchase-amount').inputValue(), '20.00', 'denial lost amount')
          assert.equal(await page.locator('#card-purchase-reference').inputValue(), 'receipt-card-1', 'denial lost reference')
          assert.equal(await page.locator('button[value="confirm"]').count(), 0, 'denied draft allowed confirmation')
          denySupplier.value = false
          await page.locator('#card-purchase-cardId').locator('xpath=ancestor::form').locator('button[value="review"]').focus()
          await page.keyboard.press('Enter')
          await wait(page, `document.body.textContent.includes('Review before confirming') && document.body.textContent.includes('Purchase card')`, 'purchase review missing')
          assert.match(await page.locator('main').innerText(), /Card supplier/)
          assert.match(await page.locator('main').innerText(), /increases card liability/)
          assert.match(await page.locator('main').innerText(), /Resulting card liability\s+USD 30\.00/)
          await page.locator('button[value="edit"]').focus()
          await page.keyboard.press('Enter')
          await wait(page, `document.querySelector('#card-purchase-reference')?.value === 'receipt-card-1'`, 'editing lost reference')
          await page.locator('#card-purchase-reference').locator('xpath=ancestor::form').locator('button[value="review"]').click()
          await page.locator('button[value="confirm"]').focus()
          await Promise.all([page.waitForNavigation({ waitUntil: 'load' }), page.keyboard.press('Enter')])
          await wait(page, `document.body.textContent.includes('Saved.') && document.body.textContent.includes('receipt-card-1') && document.body.textContent.includes('30.00 USD')`, 'purchase was not recorded')
          const purchase1ID = get(db, `SELECT id FROM finance_card_payable_purchases WHERE workspace_id=? AND reference=?`, workspace, 'receipt-card-1').id
          const originalBill = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Original bill' }) })
          assert.match(await originalBill.innerText(), /Original amount\s+USD 50\.00/)
          assert.match(await originalBill.innerText(), /Original effective date\s+2020-01-01/)
          assert.match(await originalBill.innerText(), /this bill is the expense record/)
          await page.setViewportSize({ width: 1280, height: 800 })
          assert.equal(await page.evaluate(() => window.innerWidth), 1280, 'wide viewport was not applied')
          await assertNoOverflow(page)
          assert.match(page.url(), /positionAsOf=2020-01-31/)
          await wait(page, `(() => { const link = [...document.querySelectorAll('a')].find(item => item.textContent.trim() === 'Card'); return !!link && Object.keys(link).some(key => key.startsWith('__reactProps')) })()`, 'card link did not hydrate', 15000)
          const cardLink = page.getByRole('link', { name: 'Card', exact: true })
          await cardLink.click()
          await wait(page, `document.body.textContent.includes('30.00') && document.body.textContent.includes('Liability as of')`, 'card liability did not increase', 15000)
          assert.match(await page.locator('main').innerText(), /receipt-card-1/)

          
          await go(page, `${bill}?positionAsOf=2020-01-31`)
          await wait(page, `document.body.textContent.includes('Remaining creditable amount') && document.body.textContent.includes('receipt-card-1')`, 'bill did not show card purchase credit state')
          const creditStart = page.locator('form:has(input[name="kind"][value="cardPurchaseCredit"]) button[value="start"]')
          assert.equal(await creditStart.count(), 1, 'authorized owner saw no card credit action')
          await creditStart.focus()
          await page.keyboard.press('Enter')
          await wait(page, `document.body.textContent.includes('Record supplier credit') && document.body.textContent.includes('Remaining creditable amount') && document.querySelector('#credit-${purchase1ID}-amount')`, 'dedicated credit form missing')
          assert.match(await page.locator('main').innerText(), /Original purchase/)
          assert.match(await page.locator('main').innerText(), /20\.00 USD/)
          assert.match(await page.locator('main').innerText(), /No prior credits recorded/)
          await page.locator(`#credit-${purchase1ID}-amount`).fill('5.00')
          await page.locator(`#credit-${purchase1ID}-reference`).fill('CN-partial')
          await page.locator(`#credit-${purchase1ID}-effectiveOn`).fill('2020-01-01')
          await page.locator(`#credit-${purchase1ID}-reason`).fill('Historical supplier credit')
          await page.locator(`#purchase-${purchase1ID} form:has(input[name="kind"][value="cardPurchaseCredit"]) button[type="submit"]`).click()
          await wait(page, `document.body.textContent.includes('on or after the purchase and card opening dates')`, 'invalid credit date was accepted')
          assert.equal(await page.locator(`#credit-${purchase1ID}-amount`).inputValue(), '5.00', 'invalid credit lost the amount')
          assert.equal(await page.locator(`#credit-${purchase1ID}-reference`).inputValue(), 'CN-partial', 'invalid credit lost the reference')
          assert.equal(await page.locator('button[value="confirm"]').count(), 0, 'invalid credit could be confirmed')
          await page.locator(`#credit-${purchase1ID}-effectiveOn`).fill('2020-01-03')
          await page.locator(`#purchase-${purchase1ID} form:has(input[name="kind"][value="cardPurchaseCredit"]) button[type="submit"]`).focus()
          await page.keyboard.press('Enter')
          await wait(page, `document.body.textContent.includes('Review before confirming')`, 'credit review missing')
          const creditReview = await page.locator('main').innerText()
          assert.match(creditReview, /Card supplier/)
          assert.match(creditReview, /30\.00 USD/)
          assert.match(creditReview, /25\.00 USD/)
          assert.match(creditReview, /5\.00 USD/)
          assert.match(creditReview, /Bank cash is unchanged/)
          await page.locator('button[value="confirm"]').focus()
          await Promise.all([page.waitForNavigation({ waitUntil: 'load' }), page.keyboard.press('Enter')])
          await wait(page, `document.body.textContent.includes('Supplier credit recorded against the card purchase') && document.body.textContent.includes('CN-partial') && document.body.textContent.includes('15.00 USD')`, 'partial credit was not recorded')
          assert.match(page.url(), /positionAsOf=2020-01-31/)
          await hydrated(page, `#purchase-${purchase1ID} form:has(input[name="kind"][value="cardPurchaseCredit"]) button[value="start"]`)
          await page.locator(`#purchase-${purchase1ID} form:has(input[name="kind"][value="cardPurchaseCredit"]) button[value="start"]`).click()
          await wait(page, `document.querySelector('#credit-${purchase1ID}-amount') !== null`, 'credit form did not reopen')
          await page.locator(`#credit-${purchase1ID}-amount`).fill('1.00')
          await page.locator(`#credit-${purchase1ID}-reference`).fill('CN-partial')
          await page.locator(`#credit-${purchase1ID}-effectiveOn`).fill('2020-01-04')
          await page.locator(`#credit-${purchase1ID}-reason`).fill('Historical supplier credit')
          await page.locator(`#purchase-${purchase1ID} form:has(input[name="kind"][value="cardPurchaseCredit"]) button[type="submit"]`).click()
          await wait(page, `document.body.textContent.includes('reference cannot be used')`, 'duplicate credit reference was accepted')
          assert.equal(await page.locator(`#credit-${purchase1ID}-reference`).inputValue(), 'CN-partial', 'duplicate conflict lost the draft')
          assert.equal(await page.locator('button[value="confirm"]').count(), 0, 'duplicate credit could be confirmed')
          await page.locator(`#credit-${purchase1ID}-amount`).fill('15.00')
          await page.locator(`#credit-${purchase1ID}-reference`).fill('CN-full')
          await page.locator(`#credit-${purchase1ID}-effectiveOn`).fill('2020-01-05')
          await page.locator(`#purchase-${purchase1ID} form:has(input[name="kind"][value="cardPurchaseCredit"]) button[type="submit"]`).click()
          await wait(page, `document.body.textContent.includes('Review before confirming')`, 'full credit review missing')
          assert.match(await page.locator('main').innerText(), /25\.00 USD/)
          assert.match(await page.locator('main').innerText(), /10\.00 USD/)
          await page.locator('button[value="confirm"]').click()
          await wait(page, `document.body.textContent.includes('CN-full') && document.body.textContent.includes('Fully credited')`, 'full credit was not recorded')
          await hydrated(page, 'main')
          assert.equal(await page.locator(`#purchase-${purchase1ID} form:has(input[name="kind"][value="cardPurchaseCredit"])`).count(), 0, 'fully credited purchase kept the credit action')
          await page.getByRole('link', { name: 'Card', exact: true }).first().click()
          await wait(page, `document.body.textContent.includes('Supplier credits') && document.body.textContent.includes('CN-partial') && document.body.textContent.includes('CN-full')`, 'card detail missing supplier credits')
          assert.match(await page.locator('main').innerText(), /10\.00/)
          assert.equal(get(db, `SELECT COUNT(*) AS count FROM finance_account_movements WHERE workspace_id=?`, workspace).count, 0, 'card credits moved a bank account')
          assert.equal(get(db, `SELECT COUNT(*) AS count FROM finance_card_payable_credits WHERE workspace_id=?`, workspace).count, 2, 'credit history count mismatch')

          assert.equal(await page.getByRole('link', { name: 'Supplier bill', exact: true }).getAttribute('href'), `${new URL(bill).pathname}?positionAsOf=2020-01-31`, 'card purchase does not link to the bill with preserved context')
          assert.equal(get(db, `SELECT COUNT(*) AS count FROM finance_account_movements WHERE workspace_id=?`, workspace).count, 0, 'card purchase moved a bank account')

          await go(page, `${bill}?positionAsOf=2020-01-31`)
          await page.getByRole('button', { name: 'Record card purchase' }).click()
          await wait(page, `document.body.textContent.includes('Record card purchase') && document.querySelector('#card-purchase-cardId')`, 'second purchase form missing')
          await page.locator('#card-purchase-cardId').selectOption({ label: 'Purchase card · USD' })
          await page.locator('#card-purchase-amount').fill('12.00')
          await page.locator('#card-purchase-reference').fill('receipt-card-2')
          await page.locator('#card-purchase-effectiveOn').fill('2020-01-02')
          await page.locator('#card-purchase-reason').fill('Second historical purchase')
          await page.locator('form:has(input[name="kind"][value="cardPurchase"]) button[type="submit"]').click()
          await wait(page, `document.body.textContent.includes('Review before confirming') && document.body.textContent.includes('receipt-card-2')`, 'second purchase review missing')
          await page.locator('button[value="confirm"]').click()
          await wait(page, `document.body.textContent.includes('Saved.') && document.body.textContent.includes('receipt-card-2')`, 'second card purchase was not recorded')
          const billID = new URL(bill).pathname.split('/').pop()
          const purchase2ID = get(db, `SELECT id FROM finance_card_payable_purchases WHERE workspace_id=? AND reference=?`, workspace, 'receipt-card-2').id
          await hydrated(page, `#purchase-${purchase2ID} form:has(input[name="kind"][value="cardPurchaseCredit"]) button[value="start"]`)
          await page.locator(`#purchase-${purchase2ID} form:has(input[name="kind"][value="cardPurchaseCredit"]) button[value="start"]`).click()
          await wait(page, `document.body.textContent.includes('Record supplier credit') && document.querySelector('#credit-${purchase2ID}-amount')`, 'second card credit form missing')
          await page.locator(`#credit-${purchase2ID}-amount`).fill('4.00')
          await page.locator(`#credit-${purchase2ID}-reference`).fill('CN-card-stale')
          await page.locator(`#credit-${purchase2ID}-effectiveOn`).fill('2020-01-03')
          await page.locator(`#credit-${purchase2ID}-reason`).fill('Historical supplier credit')
          await page.locator(`#purchase-${purchase2ID} form:has(input[name="kind"][value="cardPurchaseCredit"]) button[type="submit"]`).click()
          await wait(page, `document.body.textContent.includes('Review before confirming') && document.body.textContent.includes('CN-card-stale')`, 'stale card credit review missing')
          const expectedCreditableMinor = await page.locator(`#purchase-${purchase2ID} input[name="expectedCreditableMinor"]`).inputValue()
          const expectedCardRevision = Number(await page.locator(`#purchase-${purchase2ID} input[name="expectedCardRevision"]`).inputValue())
          const concurrentCardCredit = await privateApi(context, origin, backendURL, workspace, `/finance/payables/${billID}/card-purchases/${purchase2ID}/credits`, 'POST', { amount: '2.00', effectiveOn: '2020-01-03', reference: 'CN-card-concurrent', reason: 'Concurrent supplier credit', operationKey: 'card-credit-concurrent', expectedCreditableMinor, expectedCardRevision })
          assert.equal(concurrentCardCredit.status, 201, concurrentCardCredit.text)
          await page.locator('button[value="confirm"]').click()
          await wait(page, `document.body.textContent.includes('prior credits changed') && document.querySelector('#credit-${purchase2ID}-reference')?.value === 'CN-card-stale' && document.querySelector('#credit-${purchase2ID}-amount')?.value === '4.00'`, 'stale card credit did not preserve draft')
          assert.equal(await page.locator('button[value="confirm"]').count(), 0, 'stale card credit allowed confirmation')
          assert.equal(get(db, `SELECT COUNT(*) AS count FROM finance_card_payable_credits WHERE workspace_id=? AND reference=?`, workspace, 'CN-card-stale').count, 0, 'stale card credit was recorded before recovery')
          await page.locator(`#purchase-${purchase2ID} form:has(input[name="kind"][value="cardPurchaseCredit"]) button[type="submit"]`).click()
          await wait(page, `document.body.textContent.includes('Review before confirming') && document.body.textContent.includes('Remaining creditable before') && document.body.textContent.includes('10.00 USD') && document.body.textContent.includes('6.00 USD')`, 'stale card credit recovery did not use refreshed balance')
          await page.locator('button[value="confirm"]').click()
          await wait(page, `document.body.textContent.includes('Supplier credit recorded against the card purchase') && document.body.textContent.includes('CN-card-stale') && document.body.textContent.includes('6.00 USD')`, 'stale card credit was not applied after recovery')
          assert.equal(get(db, `SELECT COUNT(*) AS count FROM finance_card_payable_credits WHERE workspace_id=? AND purchase_id=?`, workspace, purchase2ID).count, 2, 'stale recovery count mismatch')

          await hydrated(page, `#purchase-${purchase2ID} form:has(input[name="kind"][value="cardPurchaseCredit"]) button[value="start"]`)
          await page.locator(`#purchase-${purchase2ID} form:has(input[name="kind"][value="cardPurchaseCredit"]) button[value="start"]`).click()
          await wait(page, `document.body.textContent.includes('Record supplier credit') && document.querySelector('#credit-${purchase2ID}-amount')`, 'retry card credit form missing')
          await page.locator(`#credit-${purchase2ID}-amount`).fill('3.00')
          await page.locator(`#credit-${purchase2ID}-reference`).fill('CN-card-retry')
          await page.locator(`#credit-${purchase2ID}-effectiveOn`).fill('2020-01-04')
          await page.locator(`#credit-${purchase2ID}-reason`).fill('Historical supplier credit')
          await page.locator(`#purchase-${purchase2ID} form:has(input[name="kind"][value="cardPurchaseCredit"]) button[type="submit"]`).click()
          await wait(page, `document.body.textContent.includes('Review before confirming') && document.body.textContent.includes('CN-card-retry')`, 'retry card credit review missing')
          dropCardCredit.value = true
          await page.locator('button[value="confirm"]').click()
          await wait(page, `document.body.textContent.includes('Result unknown') && document.body.textContent.includes('Check bill history')`, 'unknown card credit result did not offer verification')
          assert.equal(await page.locator(`#purchase-${purchase2ID} input[name="reference"]:not([type="hidden"])`).count(), 0, 'unknown card credit result offered an editable draft')
          assert.equal(await page.locator(`#purchase-${purchase2ID} input[name="reference"]`).inputValue(), 'CN-card-retry', 'unknown card credit result lost reference')
          assert.equal(get(db, `SELECT COUNT(*) AS count FROM finance_card_payable_credits WHERE workspace_id=? AND reference=?`, workspace, 'CN-card-retry').count, 1, 'unknown card credit result did not reach backend')
          await page.getByRole('button', { name: 'Check bill history' }).focus()
          await Promise.all([page.waitForNavigation({ waitUntil: 'load' }), page.keyboard.press('Enter')])
          await wait(page, `document.body.textContent.includes('CN-card-retry') && document.body.textContent.includes('3.00 USD')`, 'unknown card credit retry did not finish')
          assert.equal(get(db, `SELECT COUNT(*) AS count FROM finance_card_payable_credits WHERE workspace_id=? AND purchase_id=?`, workspace, purchase2ID).count, 3, 'unknown card credit retry duplicated or dropped a credit')
          assert.equal(get(db, `SELECT COUNT(*) AS count FROM finance_account_movements WHERE workspace_id=?`, workspace).count, 0, 'card credit recovery moved a bank account')

          await signIn(memberPage, origin, member)
          await go(memberPage, bill)
          assert.equal(await memberPage.getByRole('button', { name: 'Record card purchase' }).count(), 0, 'unauthorized member saw purchase action')
          assert.equal(await memberPage.locator('form:has(input[name="kind"][value="cardPurchaseCredit"])').count(), 0, 'unauthorized member saw card credit action')
        } finally {
          await memberContext.close()
          await context.close()
        }
      }, true, { wrapBackend: backend => { backendURL = backend; proxy.setTarget(backend); return proxy.url } })
    } finally {
      await proxy.close()
    }
  })

  test(`SSR payables journey ${app}`, { timeout: 900_000 }, async () => {
    const proxyPort = await port()
    const denySupplier = { value: false }
    const proxy = receivableProxy(proxyPort, { value: false }, denySupplier)
    await new Promise(resolve => proxy.server.listen(proxyPort, '127.0.0.1', resolve))
    try {
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      run(db, `INSERT INTO transactions_expense_categories(workspace_id,name) VALUES (?,'Materials')`, workspace)
      const [context, page] = await openPage(375, 812)
      try {
        await page.route('**/*', route => requestAllowed(route, origin))
        await signIn(page, origin)
        const base = `${origin}/workspaces/${workspace}/finance`

        await go(page, `${base}/suppliers/new`)
        await page.locator('#supplier-name').fill('Timber & <supply>')
        await page.locator('form:has(#supplier-name) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Supplier saved.')`, 'supplier creation failed')
        const supplierURL = page.url().split('?')[0]

        await createAccount(page, origin, workspace, { name: 'Payable till', amount: '100.00', date: '2020-01-01' })
        const parsedAccount = new URL(page.url().split('?')[0])
        const accountID = parsedAccount.pathname.split('/').pop()

        await go(page, `${base}/payables?filter=paid`)
        await page.getByRole('link', { name: 'Record a supplier bill' }).click()
        assert.match(await page.getByRole('link', { name: 'Back to payables' }).getAttribute('href'), /filter=paid/)
        await page.locator('select[name="supplierId"]').selectOption({ label: 'Timber & <supply>' })
        await page.locator('input[name="documentNumber"]').fill('TIMBER-124')
        await page.locator('input[name="amount"]').fill('50.00')
        await page.locator('select[name="currency"]').selectOption({ value: 'USD' })
        await page.locator('select[name="categoryId"]').selectOption({ label: 'Materials' })
        await page.locator('input[name="effectiveOn"]').fill('2020-01-01')
        await page.locator('input[name="dueOn"]').fill('2020-01-02')
        await page.locator('input[name="reason"]').fill('Historical supplier bill')
        await page.locator('form:has(select[name="supplierId"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Saved.') && document.body.textContent.includes('Supplier bill') && document.body.textContent.toLowerCase().includes('overdue') && document.body.textContent.includes('50.00 USD')`, 'bill detail did not show overdue balance')
        await assertNoOverflow(page, 'payable detail overflowed at 375px')
        assert.match(await page.getByRole('link', { name: 'Back to payables' }).getAttribute('href'), /filter=paid/)
        const billURL = page.url().split('?')[0]
        await go(page, supplierURL)
        const billLink = page.getByRole('link', { name: /TIMBER-124.*50\.00 USD/ })
        await billLink.waitFor({ timeout: 15000 })
        assert.equal(new URL(await billLink.getAttribute('href'), origin).href, billURL)
        await assertNoOverflow(page, 'supplier bill link overflowed at 375px')

        const fillCredit = async () => {
          await page.locator('form:has(input[name="kind"][value="credit"]) button[value="start"]').click()
          await wait(page, `document.body.textContent.includes('Enter the supplier credit details.')`, 'credit form missing')
          await page.locator('#credit-reference').fill('CN-layout')
          await page.locator('#credit-amount').fill('51.00')
          await page.locator('#credit-effectiveOn').fill('2020-01-02')
          await page.locator('#credit-reason').fill('Historical supplier credit')
          await page.locator('#credit-attested').check()
        }
        const reviewCredit = () => page.locator('form:has(input[name="kind"][value="credit"]) button[type="submit"]').click()
        run(db, `UPDATE users SET theme = ? WHERE email = ?`, 'dark', owner)
        await go(page, `${billURL}?saved=1`)
        await fillCredit()
        denySupplier.value = true
        await reviewCredit()
        await wait(page, `document.body.textContent.includes('Supplier unavailable.')`, 'supplier denial did not stop review')
        assert.equal(await page.locator('html').getAttribute('data-theme'), 'brand-dark')
        const darkBackground = await page.locator('body').evaluate(body => getComputedStyle(body).backgroundColor)
        assert.notEqual(darkBackground, 'rgba(0, 0, 0, 0)', 'dark denial has no theme background')
        assert.ok((await page.locator('#credit-reference').boundingBox()).height >= 40, 'denial input is too short')
        assert.ok((await page.locator('form:has(input[name="kind"][value="credit"]) button[type="submit"]').boundingBox()).height >= 40, 'denial button is too short')
        await page.keyboard.press('Tab')
        assert.equal(await page.locator('#credit-reference').evaluate(element => document.activeElement === element && element.matches(':focus-visible')), true, 'denial does not restore visible keyboard focus to the draft')
        await assertNoOverflow(page, 'supplier denial overflowed')
        if (process.env.DCS476_UX_EVIDENCE) await page.screenshot({ path: `${process.env.DCS476_UX_EVIDENCE}/dcs476-${app}-denial-dark.png`, fullPage: true })
        assert.equal(await page.locator('#credit-reference').inputValue(), 'CN-layout', 'supplier denial lost the draft')
        assert.equal(await page.locator('#credit-amount').inputValue(), '51.00', 'supplier denial lost the amount')
        assert.equal(await page.locator('button[value="confirm"]').count(), 0, 'denied draft allowed confirmation')
        denySupplier.value = false
        run(db, `UPDATE users SET theme = ? WHERE email = ?`, 'light', owner)
        await go(page, `${billURL}?saved=1`)
        await fillCredit()
        await reviewCredit()
        await wait(page, `document.body.textContent.includes('Pending review')`, 'credit review missing')
        assert.match(await page.locator('main').innerText(), /Supplier: Timber & <supply>/, 'credit review omitted supplier name')
        assert.equal(await page.locator('html').getAttribute('data-theme'), 'brand-light')
        assert.notEqual(await page.locator('body').evaluate(body => body ? getComputedStyle(body).backgroundColor : ''), darkBackground, 'light review retained the dark background')
        assert.ok((await page.locator('button[value="confirm"]').boundingBox()).height >= 40, 'review button is too short')
        await assertNoOverflow(page, 'credit review overflowed')
        if (process.env.DCS476_UX_EVIDENCE) await page.screenshot({ path: `${process.env.DCS476_UX_EVIDENCE}/dcs476-${app}-review-light.png`, fullPage: true })
        await page.locator('button[value="confirm"]').click()
        await wait(page, `document.body.textContent.includes('CN-layout') && document.body.textContent.includes('Pending review')`, 'pending credit missing')
        await page.locator('form:has(input[name="kind"][value="creditCorrection"]) button[type="submit"]').waitFor({ state: 'visible' })
        await page.setViewportSize({ width: 390, height: 844 })
        await hydrated(page, '#bill-amount')
        await page.getByText('Correct or cancel bill', { exact: true }).click()
        for (const scheme of ['light', 'dark']) {
          await page.emulateMedia({ colorScheme: scheme })
          if (app === 'root') {
            const summary = page.getByText('Correct or cancel bill', { exact: true })
            if (!await summary.evaluate(element => element.parentElement.open)) await summary.click()
          }
          await assertNoOverflow(page, `payable forms overflow in ${scheme} mode`)
          for (const kind of ['creditCorrection', 'payment', 'billCorrection']) {
            const form = page.locator(`form:has(input[name="kind"][value="${kind}"])`)
            const controls = form.locator('input:not([type="hidden"], [type="checkbox"]), select')
            await controls.first().waitFor({ state: 'visible' })
            for (let index = 0; index < await controls.count(); index++) {
              const control = controls.nth(index)
              const bounds = await control.boundingBox()
              assert.ok(bounds && bounds.width >= 200 && bounds.height >= 40, `${kind} field is not usable in ${scheme} mode: ${JSON.stringify(bounds)}`)
              const style = await control.evaluate(element => {
                const css = getComputedStyle(element)
                return { border: parseFloat(css.borderTopWidth), background: css.backgroundColor }
              })
              assert.ok(style.border > 0 && style.background !== 'rgba(0, 0, 0, 0)', `${kind} field lacks visible control styling in ${scheme} mode`)
            }
            const button = form.locator('button[type="submit"]')
            assert.ok((await button.boundingBox()).height >= 40, `${kind} button is too short`)
          }
        }
        run(db, `UPDATE users SET theme = ? WHERE email = ?`, 'dark', owner)
        await go(page, page.url())
        const creditForm = page.locator('form:has(input[name="kind"][value="creditCorrection"])')
        await creditForm.locator('input[name="effectiveOn"]').focus()
        for (let step = 0; step < 4; step++) {
          await page.keyboard.press('Tab')
          if (await creditForm.locator('input[name="reason"]').evaluate(element => document.activeElement === element)) break
        }
        assert.equal(await creditForm.locator('input[name="reason"]').evaluate(element => document.activeElement === element), true, 'keyboard did not reach credit correction reason')
        await page.keyboard.press('Tab')
        assert.equal(await creditForm.locator('button[type="submit"]').evaluate(element => document.activeElement === element), true, 'keyboard did not reach credit correction review')
        await creditForm.locator('input[name="effectiveOn"]').fill('2020-01-03')
        await creditForm.locator('input[name="reason"]').fill('Correction evidence')
        await creditForm.locator('button[type="submit"]').focus()
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('Review before confirming')`, 'credit correction review missing')
        assert.match(await page.locator('main').innerText(), /Supplier: Timber & <supply>/, 'credit correction review omitted supplier name')
        assert.match(await page.locator('main').innerText(), /Original credit.*Pending review/s, 'correction review omitted readable credit status')
        assert.doesNotMatch(await page.locator('main').innerText(), /pending_review/, 'correction review exposed a raw status')
        assert.equal(await page.locator('html').getAttribute('data-theme'), 'brand-dark')
        assert.ok((await page.locator('button[value="confirm"]').boundingBox()).height >= 40, 'correction review button is too short')
        if (process.env.DCS476_UX_EVIDENCE) await page.screenshot({ path: `${process.env.DCS476_UX_EVIDENCE}/dcs476-${app}-correction-dark.png`, fullPage: true })
        await assertNoOverflow(page, 'credit correction review overflowed at 390px')
        await page.keyboard.press('Tab')
        assert.equal(await page.locator('button[value="confirm"]').evaluate(element => document.activeElement === element && element.matches(':focus-visible')), true, 'correction confirmation lacks visible keyboard focus')
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('Correction date: 2020-01-03') && document.body.textContent.includes('Reason: Correction evidence')`, 'credit correction history missing')
        assert.match(await page.locator('main').innerText(), /CN-layout.*Pending review.*Corrected/s, 'original pending credit history missing')

        assert.equal(get(db, `SELECT COUNT(*) AS count FROM transactions_entries WHERE workspace_id=?`, workspace).count, 0, 'a bill alone created transaction entries')

        const pay = async (amount, effectiveOn, reason) => action(page, 'record payable payment', async () => {
          const form = 'form:has(input[name="kind"][value="payment"])'
          await hydrated(page, `${form} input[name="amount"]`)
          await page.locator('select[name="accountId"]').selectOption({ value: accountID })
          await page.locator(`${form} input[name="amount"]`).fill(amount)
          await page.locator(`${form} input[name="effectiveOn"]`).fill(effectiveOn)
          await page.locator('select[name="methodId"]').selectOption({ value: 'cash' })
          await page.locator(`${form} input[name="reason"]`).fill(reason)
          await page.locator(`${form} button[type="submit"]`).focus()
          await page.keyboard.press('Enter')
          if (amount !== '40.00') await wait(page, `document.body.textContent.includes('Review before confirming')`, 'payment review missing')
        })

        if (app === 'root') await selectBalance(page, base, 'Pay a bill', /Timber & <supply>/)
        await pay('20.00', '2020-01-03', 'Historical partial payment')
        assert.match(await page.locator('main').innerText(), /Due after payment\s+30\.00 USD/)
        await wait(page, `document.body.textContent.includes('Payable till')`, 'payment review did not identify account')
        await page.locator('button[name="step"][value="confirm"]').click()
        await wait(page, `document.body.textContent.includes('Saved.') && document.body.textContent.includes('30.00 USD') && document.body.textContent.includes('20.00 USD')`, 'partial payment balance or history missing')

        await pay('40.00', '2020-01-04', 'Historical overpayment')
        await wait(page, `document.body.textContent.includes('Review your draft') && document.querySelector('input[name="amount"]')?.value === '40.00'`, 'overpayment error did not preserve draft')

        await go(page, billURL)
        await page.locator('select[name="methodId"]').waitFor({ state: 'visible', timeout: 15000 })
        await pay('30.00', '2020-01-05', 'Final historical payment')
        await page.locator('button[name="step"][value="confirm"]').click()
        await wait(page, `document.body.textContent.includes('Saved.') && document.body.textContent.includes('0.00 USD') && document.body.textContent.includes('Paid') && document.body.textContent.includes('30.00 USD')`, 'full payment did not mark bill paid')

        assert.equal(get(db, `SELECT COUNT(*) AS count FROM transactions_entries WHERE workspace_id=?`, workspace).count, 2, 'expected two payment transactions')
      } finally {
        await context.close()
      }
    }, true, { wrapBackend: backend => { proxy.setTarget(backend); return proxy.url } })
    } finally {
      await proxy.close()
    }
  })

  test(`SSR supplier credits journey ${app}`, { timeout: 900_000 }, async () => {
    const proxyPort = await port()
    const dropCredit = { value: false }
    const proxy = receivableProxy(proxyPort, { value: false }, { value: false }, { value: '' }, dropCredit)
    await new Promise(resolve => proxy.server.listen(proxyPort, '127.0.0.1', resolve))
    try {
      let backendURL
      await appFixture(app, false, async (origin, db) => {
        const workspace = workspaceId(db)
        const categoryId = get(db, `INSERT INTO transactions_expense_categories(workspace_id,name) VALUES (?,'Credit materials') RETURNING id`, workspace).id
        const [context, page] = await openPage(390, 844)
        try {
          await signIn(page, origin)
          await page.route('**/*', route => requestAllowed(route, origin))
          const supplierResponse = await privateApi(context, origin, backendURL, workspace, '/finance/suppliers', 'POST', { name: 'Credit supplier' })
          assert.equal(supplierResponse.status, 201, supplierResponse.text)
          const supplierId = supplierResponse.json().id
          const categoryKey = encodeKey('transactions_category', categoryId)
          const createBill = async (amount, dueOn, key) => {
            const response = await privateApi(context, origin, backendURL, workspace, '/finance/payables', 'POST', { supplierId, categoryId: categoryKey, amount, currency: 'USD', effectiveOn: '2020-01-01', dueOn, reason: 'Historical bill', operationKey: key })
            assert.equal(response.status, 201, response.text)
            return response.json().id
          }
          const creditForm = () => page.locator('form:has(input[name="kind"][value="credit"])')
          const reviewCredit = () => creditForm().locator('button[type="submit"]').click()
          const openCredit = async (billId, reference, amount, effectiveOn, reason) => {
            await go(page, `${origin}/workspaces/${workspace}/finance/payables/${billId}`)
            await wait(page, `document.body.textContent.includes('Record supplier credit')`, 'credit action missing')
            await page.locator('form:has(input[name="kind"][value="credit"]) button[value="start"]').click()
            await wait(page, `document.body.textContent.includes('Enter the supplier credit details.')`, 'credit form missing')
            await page.locator('#credit-reference').fill(reference)
            await page.locator('#credit-amount').fill(amount)
            await page.locator('#credit-effectiveOn').fill(effectiveOn)
            await page.locator('#credit-reason').fill(reason)
            await page.locator('#credit-attested').check()
          }
          const countCredits = billId => get(db, `SELECT COUNT(*) AS count FROM finance_payable_credits WHERE workspace_id=? AND payable_id=?`, workspace, billId).count

          const partialBill = await createBill('100.00', '2020-01-02', 'bill-partial')
          await openCredit(partialBill, 'CR-partial', '30.00', '2020-01-02', 'Partial supplier credit')
          await reviewCredit()
          await wait(page, `document.body.textContent.includes('Review before confirming') && document.body.textContent.includes('Amount due if applied: 70.00 USD')`, 'partial credit review missing')
          await page.locator('button[value="confirm"]').click()
          await wait(page, `document.body.textContent.includes('Saved.') && document.body.textContent.includes('70.00 USD') && document.body.textContent.includes('CR-partial') && document.body.textContent.includes('Applied')`, 'partial credit was not applied')
          assert.equal(get(db, `SELECT COUNT(*) AS count FROM finance_payable_credits WHERE workspace_id=? AND payable_id=? AND status='applied'`, workspace, partialBill).count, 1, 'partial credit was not applied once')
          assert.match(await page.locator('main').innerText(), /Status\s+Overdue/, 'payable status was not localized')
          assert.doesNotMatch(await page.locator('main').innerText(), /\boverdue\b/, 'raw payable status leaked on bill detail')
          await go(page, `${origin}/workspaces/${workspace}/finance/payables`)
          await wait(page, `document.body.textContent.includes('Credit supplier') && document.body.textContent.includes('Overdue')`, 'payables list status missing')
          assert.doesNotMatch(await page.locator('main').innerText(), /\boverdue\b/, 'raw payable status leaked in payables list')

          const fullBill = await createBill('80.00', '2020-01-03', 'bill-full')
          await openCredit(fullBill, 'CR-full', '80.00', '2020-01-03', 'Full supplier credit')
          await reviewCredit()
          await wait(page, `document.body.textContent.includes('Review before confirming') && document.body.textContent.includes('Amount due if applied: 0.00 USD')`, 'full credit review missing')
          await page.locator('button[value="confirm"]').click()
          await wait(page, `document.body.textContent.includes('Saved.') && document.body.textContent.includes('0.00 USD') && document.body.textContent.includes('CR-full') && document.body.textContent.includes('Paid')`, 'full credit did not settle the bill')
          assert.equal(get(db, `SELECT COUNT(*) AS count FROM finance_payable_credits WHERE workspace_id=? AND payable_id=? AND status='applied'`, workspace, fullBill).count, 1, 'full credit was not applied once')
          assert.match(await page.locator('main').innerText(), /Status\s+Paid/, 'paid status was not localized')
          assert.doesNotMatch(await page.locator('main').innerText(), /\bpaid\b/, 'raw paid status leaked on bill detail')

          const duplicateBill = await createBill('50.00', '2020-01-04', 'bill-duplicate')
          await openCredit(duplicateBill, 'CR-partial', '5.00', '2020-01-04', 'Duplicate supplier credit')
          await reviewCredit()
          await wait(page, `document.body.textContent.includes('Review before confirming') && document.body.textContent.includes('Amount due if applied: 45.00 USD')`, 'duplicate credit review missing')
          await page.locator('button[value="confirm"]').click()
          await wait(page, `document.body.textContent.includes('already used') && document.querySelector('#credit-reference')?.value === 'CR-partial' && document.querySelector('#credit-amount')?.value === '5.00'`, 'duplicate reference did not preserve the draft')
          assert.equal(countCredits(duplicateBill), 0, 'duplicate reference created a credit')

          const staleBill = await createBill('60.00', '2020-01-05', 'bill-stale')
          await openCredit(staleBill, 'CR-stale', '20.00', '2020-01-05', 'Stale supplier credit')
          await reviewCredit()
          await wait(page, `document.body.textContent.includes('Review before confirming') && document.body.textContent.includes('Amount due if applied: 40.00 USD')`, 'stale credit review missing')
          const staleDetail = await privateApi(context, origin, backendURL, workspace, `/finance/payables/${staleBill}`, 'GET')
          assert.equal(staleDetail.status, 200, staleDetail.text)
          const staleState = staleDetail.json()
          const concurrent = await privateApi(context, origin, backendURL, workspace, `/finance/payables/${staleBill}/credits`, 'POST', { reference: 'CR-concurrent', amount: '10.00', currency: 'USD', effectiveOn: '2020-01-05', reason: 'Concurrent supplier credit', operationKey: 'concurrent-credit', expectedOutstandingMinor: staleState.payable.outstandingMinor, revision: staleState.payable.revision, attested: true })
          assert.equal(concurrent.status, 201, concurrent.text)
          await page.locator('button[value="confirm"]').click()
          await wait(page, `document.body.textContent.includes('already used') && document.querySelector('#credit-reference')?.value === 'CR-stale' && document.querySelector('#credit-amount')?.value === '20.00'`, 'stale confirm did not preserve the draft')
          await reviewCredit()
          await wait(page, `document.body.textContent.includes('The bill changed. Review the current values and your draft.') && document.querySelector('#credit-reference')?.value === 'CR-stale'`, 'stale recovery did not refresh current values')
          await reviewCredit()
          await wait(page, `document.body.textContent.includes('Review before confirming') && document.body.textContent.includes('Current amount due: 50.00 USD') && document.body.textContent.includes('Amount due if applied: 30.00 USD')`, 'stale review did not use the refreshed balance')
          await page.locator('button[value="confirm"]').click()
          await wait(page, `document.body.textContent.includes('Saved.') && document.body.textContent.includes('30.00 USD') && document.body.textContent.includes('CR-stale') && document.body.textContent.includes('CR-concurrent')`, 'stale credit was not applied after recovery')
          assert.equal(countCredits(staleBill), 2, 'stale recovery duplicated or dropped a credit')

          const retryBill = await createBill('40.00', '2020-01-06', 'bill-retry')
          await openCredit(retryBill, 'CR-retry', '15.00', '2020-01-06', 'Retried supplier credit')
          await reviewCredit()
          await wait(page, `document.body.textContent.includes('Review before confirming') && document.body.textContent.includes('Amount due if applied: 25.00 USD')`, 'retry credit review missing')
          dropCredit.value = true
          await page.locator('button[value="confirm"]').click()
          await wait(page, `document.body.textContent.includes('Result unknown') && document.body.textContent.includes('CR-retry') && document.body.textContent.includes('15.00')`, 'unknown result did not show the retry state')
          const unknownRoot = page.getByRole('heading', { name: 'Result unknown' }).locator('..')
          assert.equal(await unknownRoot.locator('input').count(), 0, 'unknown result offered an editable draft')
          assert.match(await unknownRoot.innerText(), /CR-retry/, 'unknown result lost reference')
          assert.equal(countCredits(retryBill), 1, 'unknown result did not reach the backend')
          assert.equal(await unknownRoot.locator('button[value="confirm"]').count(), 0, 'verification must not submit again')
          await unknownRoot.getByRole('button', { name: 'Check bill history' }).click()
          await wait(page, `document.body.textContent.includes('25.00 USD') && document.body.textContent.includes('CR-retry')`, 'unknown result retry did not finish')
          assert.equal(countCredits(retryBill), 1, 'unknown result retry duplicated the credit')

          if (app === 'root') {
            const entryId = get(db, `INSERT INTO catalog_entries(workspace_id,name) VALUES (?,'Stock item') RETURNING id`, workspace).id
            const entryKey = encodeKey('catalog_entry', entryId)
            const enabled = await privateApi(context, origin, backendURL, workspace, `/catalog/${entryKey}/stock/enable`, 'POST', { unit: 'pieces', quantity: 0, effectiveOn: '2020-01-01', operationKey: 'stock-enable' })
            assert.equal(enabled.status, 200, enabled.text)
            const purchase = await privateApi(context, origin, backendURL, workspace, `/catalog/${entryKey}/purchases`, 'POST', { supplierId, quantity: 2, unitCost: '25.00', currency: 'USD', effectiveOn: '2020-01-02', dueOn: '2020-02-01', reason: 'Inventory purchase', reference: 'INV-1', categoryId: categoryKey, expectedRevision: enabled.json().revision, operationKey: 'inventory-purchase' })
            assert.equal(purchase.status, 200, purchase.text)
            const inventoryBill = purchase.json().payableId
            assert.ok(inventoryBill, 'inventory purchase did not create a payable')
            await openCredit(inventoryBill, 'CR-inventory', '10.00', '2020-01-03', 'Inventory supplier credit')
            await reviewCredit()
            await wait(page, `document.body.textContent.includes('Review before confirming') && document.body.textContent.includes('Amount due after confirmation: 50.00 USD') && document.body.textContent.includes('inventory purchases are held for review')`, 'inventory credit review did not show the held outcome')
            assert.doesNotMatch(await page.locator('main').innerText(), /Amount due if applied: 40\.00/, 'inventory credit review showed a reduced due')
            await page.locator('button[value="confirm"]').click()
            await wait(page, `document.body.textContent.includes('Saved.') && document.body.textContent.includes('CR-inventory') && document.body.textContent.includes('Pending review') && document.body.textContent.includes('50.00 USD')`, 'inventory credit was not held')
            assert.equal(get(db, `SELECT status FROM finance_payable_credits WHERE workspace_id=? AND payable_id=? AND reference='CR-inventory'`, workspace, inventoryBill).status, 'pending_review', 'inventory credit was not pending review')
          }

          const deniedBill = await createBill('50.00', '2020-01-07', 'bill-denied')
          setGrants(db, workspace, [
            { Permission: 'workspace:read' },
            { Permission: 'payables:read' },
            { Permission: 'payables:create' },
            { Permission: 'finance_accounts:read' },
            { Permission: 'suppliers:read' },
            { Permission: 'currencies:read' },
            { Permission: 'expense_categories:read' },
          ])
          const [memberContext, memberPage] = await openPage(390, 844)
          try {
            await signIn(memberPage, origin, member)
            await memberPage.route('**/*', route => requestAllowed(route, origin))
            await go(memberPage, `${origin}/workspaces/${workspace}/finance/payables/${deniedBill}`)
            await wait(memberPage, `document.body.textContent.includes('Record supplier credit')`, 'member credit action missing')
            await memberPage.locator('form:has(input[name="kind"][value="credit"]) button[value="start"]').click()
            await wait(memberPage, `document.body.textContent.includes('Enter the supplier credit details.')`, 'member credit form missing')
            await memberPage.locator('#credit-reference').fill('CR-denied')
            await memberPage.locator('#credit-amount').fill('10.00')
            await memberPage.locator('#credit-effectiveOn').fill('2020-01-07')
            await memberPage.locator('#credit-reason').fill('Denied supplier credit')
            await memberPage.locator('#credit-attested').check()
            setGrants(db, workspace, [
              { Permission: 'workspace:read' },
              { Permission: 'payables:read' },
              { Permission: 'finance_accounts:read' },
              { Permission: 'suppliers:read' },
              { Permission: 'currencies:read' },
              { Permission: 'expense_categories:read' },
            ])
            await memberPage.locator('form:has(input[name="kind"][value="credit"]) button[type="submit"]').click()
            await wait(memberPage, `document.body.textContent.includes('You cannot perform this action.') && document.querySelector('#credit-reference')?.value === 'CR-denied'`, 'permission denial did not preserve the draft')
            assert.equal(await memberPage.locator('#credit-amount').inputValue(), '10.00', 'permission denial lost the amount')
            assert.equal(await memberPage.locator('#credit-reason').inputValue(), 'Denied supplier credit', 'permission denial lost the reason')
            assert.equal(await memberPage.locator('#credit-attested').isChecked(), true, 'permission denial lost the attestation')
            assert.equal(countCredits(deniedBill), 0, 'permission denial created a credit')
            await assertNoOverflow(memberPage, 'permission denial overflowed at 390px')
          } finally {
            await memberContext.close()
          }
        } finally {
          await context.close()
        }
      }, true, {
        wrapBackend(backend) {
          backendURL = backend
          proxy.setTarget(backend)
          return proxy.url
        },
      })
    } finally {
      await proxy.close()
    }
  })

  test(`SSR receivable journey ${app}`, { timeout: 900_000 }, async () => {
    const proxyPort = await port()
    const dropCorrection = { value: false }
    const proxy = receivableProxy(proxyPort, dropCorrection)
    await new Promise(resolve => proxy.server.listen(proxyPort, '127.0.0.1', resolve))
    try {
      await appFixture(app, false, async (origin, db) => {
        const workspace = workspaceId(db)
        const now = new Date().toISOString()
        const client = get(db, `INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, 'Receivable client', 1, ?, ?) RETURNING id`, workspace, now, now).id
        setGrants(db, workspace, [
          { Permission: 'workspace:read' },
          { Permission: 'finance_accounts:read' },
          { Permission: 'clients:read' },
          { Permission: 'engagements:read' },
          { Permission: 'currencies:read' },
        ])
        const [context, page] = await openPage(320, 800)
        const [readerContext, reader] = await openPage(320, 800)
        try {
          const stage = get(db, `INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Open', 'open', 1) RETURNING id`, workspace).id
          run(db, `INSERT INTO engagements (workspace_id, client_id, stage_id, name, notes) VALUES (?, ?, ?, 'Open work', '')`, workspace, client, stage)
          await signIn(page, origin)
          await page.setViewportSize({ width: 360, height: 800 })
          const listURL = `${origin}/workspaces/${workspace}/finance/receivables`
          await go(page, listURL)
          await page.getByText('Filter by client', { exact: true }).click()
          await page.locator('select[name="status"]').selectOption('open')
          dropCorrection.denyLookup = true
          await page.getByRole('searchbox', { name: 'Search by name' }).fill('Receivable')
          await page.getByText('Clients unavailable').waitFor()
          dropCorrection.denyLookup = false
          await page.getByRole('button', { name: 'Retry', exact: true }).click()
          await page.getByRole('button', { name: /Receivable client/ }).click()
          assert.equal(await page.locator('select[name="status"]').inputValue(), 'open')
          const chosen = await page.locator('input[name="clientId"]').inputValue()
          assert.ok(chosen)
          await page.locator('#engagement').selectOption({ index: 1 })
          const engagement = await page.locator('#engagement').inputValue()
          assert.ok(engagement)
          await page.getByRole('button', { name: 'Apply filters' }).click()
          await page.waitForURL(url => url.searchParams.get('clientId') === chosen)
          await page.getByRole('link', { name: 'Clear filters' }).click()
          await page.waitForURL(url => !url.searchParams.has('clientId'))
          await page.goBack()
          await page.waitForURL(url => url.searchParams.get('clientId') === chosen)
          await page.locator('#engagement option', { hasText: 'Open work' }).waitFor({ state: 'attached' })
          assert.equal(await page.locator('#engagement').inputValue(), engagement)
          await page.locator('#client').press('Enter')
          const search = page.getByRole('searchbox', { name: 'Search by name' })
          await search.waitFor()
          if (process.env.RECEIVABLE_EVIDENCE) await page.screenshot({ path: `${process.env.RECEIVABLE_EVIDENCE}/change-${app}.png`, fullPage: true })
          assert.ok(await search.isVisible(), 'changing client collapsed the picker')
          assert.ok(await search.evaluate(input => input === document.activeElement))
          assert.equal(await page.locator('input[name="engagementId"]').inputValue(), '')
          await page.getByRole('button', { name: /Receivable client/ }).press('Enter')
          await page.locator('#engagement').waitFor()
          assert.equal(await page.locator('input[name="clientId"]').inputValue(), chosen)
          await page.locator('#engagement').selectOption(engagement)
          await page.getByRole('link', { name: 'Create receivable' }).click()
          await waitVisible(page, '#amount')
          await page.locator('#engagement option', { hasText: 'Open work' }).waitFor({ state: 'attached' })
          assert.equal(await page.locator('#engagement').inputValue(), engagement)
          assert.equal(await page.locator('input[name="clientId"]').inputValue(), chosen)
          await assertNoOverflow(page, 'client choice overflows')
          if (process.env.RECEIVABLE_EVIDENCE) {
            for (const width of [360, 1280]) {
              await page.setViewportSize({ width, height: 800 })
              await page.screenshot({ path: `${process.env.RECEIVABLE_EVIDENCE}/after-${app}${width}.png`, fullPage: true })
            }
          }
          await page.locator('#client').click()
          assert.equal(await page.locator('input[name="engagementId"]').inputValue(), '')
          await page.setViewportSize({ width: 320, height: 800 })
          for (let i = 0; i < 101; i++) {
            run(db, 'INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, ?, 1, ?, ?)', workspace, `PagingSlow ${i}`, now, now)
          }
          run(db, 'UPDATE users SET locale = ? WHERE email = ?', 'es', owner)
          await go(page, `${listURL}/new`)
          const buscar = page.getByRole('searchbox', { name: 'Buscar por nombre' })
          await page.locator('#amount').fill('42.50')
          dropCorrection.denyLookup = true
          await buscar.fill('Paging')
          await page.getByText('Clientes no disponibles').waitFor({ timeout: 10000 })
          if (process.env.RECEIVABLE_EVIDENCE) await page.screenshot({ path: `${process.env.RECEIVABLE_EVIDENCE}/failed-${app}.png` })
          dropCorrection.denyLookup = false
          await page.getByRole('button', { name: 'Reintentar' }).click({ timeout: 3000 })
          await page.getByRole('button', { name: 'Siguiente' }).click()
          await page.getByRole('button', { name: 'Anterior' }).click()
          const delayed = Promise.withResolvers()
          const slowLookup = page.waitForRequest('**/*PagingSlow*')
          await page.route('**/*PagingSlow*', async route => {
            await delayed.promise
            await route.continue()
          }, { times: 1 })
          await buscar.fill('PagingSlow')
          const prior = await slowLookup
          await buscar.fill('Receivable')
          const choice = page.getByRole('button', { name: /Receivable client/ })
          await choice.waitFor()
          dropCorrection.denyLookup = true
          await choice.click()
          await page.getByText(/Nombre no disponible/).waitFor()
          dropCorrection.denyLookup = false
          const finished = page.waitForEvent('requestfinished', request => request === prior)
          delayed.resolve()
          await finished
          assert.equal(await page.locator('input[name="clientId"]').inputValue(), chosen)
          await page.getByRole('button', { name: 'Reintentar' }).click()
          await page.locator('#engagement option', { hasText: 'Open work' }).waitFor({ state: 'attached' })
          assert.equal(await page.locator('#amount').inputValue(), '42.50')
          await assertNoOverflow(page, 'Spanish client retry overflowed')
          run(db, 'UPDATE users SET locale = ? WHERE email = ?', 'en', owner)
          // Preserve numeric links alongside public-key links.
          await go(page, `${origin}/workspaces/${workspace}/finance/receivables/new?clientId=${client}`)
          await waitVisible(page, '#client', 'receivable client field missing')
          await page.locator('#client').focus()
          await page.keyboard.press('Tab')
          assert.equal(await page.evaluate(() => document.activeElement?.id === 'engagement'), true, 'Tab did not move from client to engagement')
          await page.keyboard.press('Tab')
          assert.equal(await page.evaluate(() => document.activeElement?.id === 'amount'), true, 'Tab did not move from engagement to amount')
          await page.locator('#amount').fill('12.34')
          await page.locator('#currency').fill('USD')
          await page.locator('#issue').fill('2026-01-01')
          await page.locator('#due').fill('2025-12-31')
          await page.locator('#reason').fill('Historical agreement')
          await page.locator('form:has(input[name="clientId"]) button[type="submit"]').click()
          await wait(page, `document.body.textContent.includes('Check the client') && document.querySelector('input[name="amount"]').value === '12.34'`, 'invalid draft was not retained')
          await page.locator('input[name="dueOn"]').fill('2026-01-02')
          const held = Promise.withResolvers()
          dropCorrection.holdCreate = held
          await page.locator('form:has(input[name="clientId"]) button[type="submit"]').click()
          await wait(page, 'document.querySelector("#amount:disabled")', 'draft still editable')
          for (const id of ['client','engagement','amount']) assert.ok(await page.locator('#'+id).isDisabled())
          const disconnect = await Promise.race([held.promise, new Promise((_, reject) =>
            setTimeout(() => reject(new Error('create did not commit')), 15000).unref())])
          disconnect()
          const retry = page.getByRole('button', { name: 'Retry save' })
          await retry.waitFor()
          const [lookup] = await Promise.all([
            page.waitForEvent('popup'),
            page.getByRole('link', { name: /Check this client’s receivables/ }).press('Enter'),
          ])
          await lookup.locator('strong:visible').filter({ hasText: '12.34' }).first().waitFor()
          assert.equal(await lookup.locator('input[name="clientId"]').inputValue(), String(client))
          assert.equal(new URL(lookup.url()).searchParams.get('asOf'), '2026-01-01')
          await lookup.close()
          assert.ok(await retry.isVisible())
          dropCorrection.denyCreate = true
          await retry.click()
          await wait(page, "document.querySelector('#receivable-error')?.textContent.includes('permission')", 'retry denial missing')
          assert.ok(await page.locator('#amount').isDisabled())
          assert.equal(await page.locator('#amount').inputValue(), '12.34')
          dropCorrection.denyCreate = false
          await retry.click()
          await wait(page, `document.body.textContent.includes('Receivable saved.') && document.body.textContent.includes('12.34')`, 'receivable was not created')
          assert.equal(get(db, 'SELECT count(*) AS n FROM finance_receivables WHERE workspace_id=? AND client_id=?', workspace, client).n, 1)
          const detailURL = page.url()
          const detailPath = await page.evaluate(() => location.pathname)
          if (app === 'generated-finance') {
            const [jsContext, jsPage] = await openPage(390, 844)
            try {
              await jsPage.emulateMedia({ colorScheme: 'dark' })
              await signIn(jsPage, origin)
              await go(jsPage, detailURL)
              await wait(jsPage, `getComputedStyle(document.documentElement).colorScheme === 'dark'`, 'generated JavaScript page was not styled')
              await jsPage.getByRole('link', { name: 'Back to receivables' }).click()
              await wait(jsPage, `document.body.textContent.includes('Receivables')`, 'generated JavaScript navigation failed')
            } finally {
              await jsContext.close()
            }
          }
          await page.setViewportSize({ width: 390, height: 844 })
          await page.emulateMedia({ colorScheme: 'dark' })
          await wait(page, `getComputedStyle(document.documentElement).colorScheme === 'dark'`, 'dark stylesheet did not load')
          await page.locator('#expectedOn').waitFor()
          const controls = await page.evaluate(() => {
            const input = document.querySelector('#expectedOn')
            const button = document.querySelector('form:has(input[name="collectionAction"]) button')
            const field = getComputedStyle(input)
            const action = getComputedStyle(button)
            return { scheme: getComputedStyle(document.documentElement).colorScheme, fieldBorder: parseFloat(field.borderTopWidth), borderColor: field.borderTopColor, fieldBackground: field.backgroundColor, buttonBackground: action.backgroundColor, fieldHeight: input.getBoundingClientRect().height, buttonHeight: button.getBoundingClientRect().height }
          })
          assert.equal(controls.scheme, 'dark', 'dark color scheme was not applied')
          assert.ok(controls.fieldBorder > 0 && controls.fieldBackground !== 'rgba(0, 0, 0, 0)' && controls.borderColor !== controls.fieldBackground, 'date input lacks visible control styling in dark mode')
          assert.notEqual(controls.buttonBackground, 'rgba(0, 0, 0, 0)', 'save button lacks visible control styling in dark mode')
          assert.ok(controls.fieldHeight >= 40 && controls.buttonHeight >= 40, 'collection controls are too small')
          await page.locator('#expectedOn').focus()
          for (let i = 0; i < 5 && !(await page.locator('form:has(input[name="collectionAction"]) button').evaluate(button => button === document.activeElement)); i++) {
            await page.keyboard.press('Tab')
          }
          assert.equal(await page.evaluate(() => document.activeElement?.textContent?.trim()), 'Save expected date', 'keyboard focus did not reach save')
          assert.ok(await page.evaluate(() => { const style = getComputedStyle(document.activeElement); return style.boxShadow !== 'none' || (style.outlineStyle !== 'none' && parseFloat(style.outlineWidth) > 0) }), 'save button lacks visible keyboard focus')
          await page.setViewportSize({ width: 320, height: 800 })
          await page.locator('#expectedOn').fill('2026-02-01')
          await signIn(reader, origin)
          await go(reader, detailURL)
          await reader.locator('#expectedOn').fill('2026-03-01')
          await reader.locator('form:has(input[name="collectionAction"]) button').click()
          await wait(reader, `document.body.textContent.includes('Expected collection date saved.')`, 'collection date was not saved')
          await page.locator('form:has(input[name="collectionAction"]) button').click()
          await wait(page, `document.body.textContent.includes('Latest expected date')`, 'stale collection date was not reported')
          assert.match(await page.locator('body').innerText(), /2026-03-01/)
          assert.equal(await page.locator('input[name="expectedOn"]').inputValue(), '2026-02-01', 'stale draft was lost')
          await wait(page, `document.activeElement?.id === 'expectedOn'`, 'stale recovery did not focus the draft')
          assert.equal(await page.locator('input[name="expectedOn"]').getAttribute('aria-describedby'), 'collection-error collection-latest')
          const recovery = await page.locator('input[name="expectedOn"]').evaluate(input => {
            const field = getComputedStyle(input)
            const button = getComputedStyle(document.querySelector('form button'))
            return { scheme: getComputedStyle(document.documentElement).colorScheme, border: parseFloat(field.borderTopWidth), background: field.backgroundColor, button: button.backgroundColor, height: input.getBoundingClientRect().height }
          })
          assert.equal(recovery.scheme, 'dark', 'recovery did not retain dark theme')
          assert.ok(recovery.border > 0 && recovery.background !== 'rgba(0, 0, 0, 0)' && recovery.height >= 40, 'recovery date is not a visible usable control')
          assert.notEqual(recovery.button, 'rgba(0, 0, 0, 0)', 'recovery save button is not visible')
          await assertNoOverflow(page, 'collection recovery overflows at 320px')
          if (process.env.DCS468_UX_EVIDENCE) await page.screenshot({ path: `${process.env.DCS468_UX_EVIDENCE}/dcs468-${app}-stale-dark.png`, fullPage: true })
          for (let i = 0; i < 5 && !(await page.locator('form:has(input[name="collectionAction"]) button').evaluate(button => button === document.activeElement)); i++) {
            await page.keyboard.press('Tab')
          }
          assert.equal(await page.evaluate(() => document.activeElement?.textContent?.trim()), 'Save expected date', 'keyboard did not reach the recovery action')
          await page.locator('form:has(input[name="collectionAction"]) button').click()
          await wait(page, `document.body.textContent.includes('Expected collection date saved.')`, 'collection draft was not saved after review')
          assert.match(await page.locator('section:has(h2:text("Expected collection"))').innerText(), /2026-03-01/)
          await assertNoOverflow(page, 'collection schedule overflows at 320px')
          const correction = page.locator('dl + details > summary')
          assert.equal(await correction.innerText(), 'Correct or cancel receivable')
          await correction.press('Enter')
          await page.keyboard.press('Tab')
          assert.ok(await page.getByRole('radio', { name: 'Correct amount or date' }).evaluate(input => input === document.activeElement))
          await assertNoOverflow(page, 'correction overflows at 320px')
          await page.locator('#amount').fill('90071992547409.93')
          await page.locator('#correctionOn').fill('2026-01-01')
          await page.locator('#reason').fill('Large correction')
          await page.locator('form:has(input[name="review"]) button[type="submit"]').click()
          await wait(page, `document.body.textContent.includes('Proposed correction')`, 'correction review missing')
          assert.equal(await page.locator('h4 + dl').last().locator('dd').first().innerText(), '90071992547409.93')
          await wait(page, `(() => {
            const heading = document.activeElement
            if (heading?.textContent !== 'Review correction') return false
            const { left, right, top, bottom } = heading.getBoundingClientRect()
            return top >= 0 && bottom <= innerHeight && document.elementFromPoint((left+right)/2, (top+bottom)/2) === heading
          })()`, 'review heading is not focused and visible')
          await assertNoOverflow(page, 'correction review overflows at 320px')
          if (process.env.DCS468_UX_EVIDENCE) await page.screenshot({ path: `${process.env.DCS468_UX_EVIDENCE}/review-${app}-en.png`, fullPage: true })
          const operationKey = await page.evaluate(() => document.querySelector('input[name="operationKey"]').value)
          dropCorrection.value = true
          await page.locator('form:has(input[name="review"]) button[type="submit"]').click()
          await wait(page, `document.body.textContent.includes('The result is unknown')`, 'lost response did not retain a retry')
          assert.equal(await page.evaluate(() => document.querySelector('input[name="operationKey"]').value), operationKey, 'retry changed the operation key')
          await page.locator('form:has(input[name="review"]) button[type="submit"]').click()
          await wait(page, `document.body.textContent.includes('9007199254740993') && document.body.textContent.includes('Receivable saved.')`, 'retry or exact revision amount missing')
          assert.equal(await page.evaluate(() => location.pathname), detailPath, 'retry returned a different receivable')
          assert.equal(await page.evaluate(() => Array.from(document.querySelectorAll('section ul li')).filter(item => item.textContent.includes('Large correction')).length), 1, 'correction retry created duplicate history')
          const revision = page.locator('section ul li').filter({ hasText: 'Large correction' })
          assert.equal((await revision.locator('dd').first().innerText()).replaceAll(',', ''), 'USD 90071992547409.93')
          await revision.locator('summary').press('Enter')
          assert.match(await revision.innerText(), /9007199254740993 minor units USD/)
          await assertNoOverflow(page, 'revision overflows at 320px')

          await go(page, `${origin}/workspaces/${workspace}/finance/receivables?asOf=2026-01-03&clientId=${client}`)
          await wait(page, `document.body.textContent.includes('Overdue') && document.body.textContent.includes('2026-01-03')`, 'overdue status or as-of date missing')
          await assertNoOverflow(page, 'receivable list overflows at 320px')

          await readerContext.clearCookies()
          await signIn(reader, origin, member)
          await go(reader, detailURL)
          await wait(reader, `document.body.textContent.includes('9007199254740993')`, 'reader could not view exact revision amount')
          assert.equal(await reader.evaluate(() => !!document.querySelector('form input[name="review"], form input[name="collectionAction"]')), false, 'reader can see a correction or collection form')
          assert.equal(await reader.locator('summary:has-text("Correct")').count(), 0)
          setGrants(db, workspace, [
            { Permission: 'workspace:read' },
            { Permission: 'finance_accounts:read' },
            { Permission: 'finance_accounts:update' },
            { Permission: 'clients:read' },
            { Permission: 'engagements:read' },
            { Permission: 'currencies:read' },
          ])
          await go(reader, detailURL)
          await reader.locator('#expectedOn').fill('2026-04-01')
          setGrants(db, workspace, [
            { Permission: 'workspace:read' },
            { Permission: 'finance_accounts:read' },
            { Permission: 'clients:read' },
            { Permission: 'engagements:read' },
            { Permission: 'currencies:read' },
          ])
          await reader.bringToFront()
          await reader.locator('form:has(input[name="collectionAction"]) button').click()
          await wait(reader, `document.body.textContent.includes('You cannot update this collection schedule.')`, 'revoked update was not denied')
          await wait(reader, `document.activeElement?.id === 'collection-error'`, 'denied recovery did not focus the error')
          assert.equal(await reader.locator('#collection-error').getAttribute('role'), 'alert')
          await reader.keyboard.press('Tab')
          assert.equal(await reader.evaluate(() => document.activeElement?.id), 'collection-return', 'keyboard did not reach the return action')
          assert.match(await reader.locator('body').innerText(), /2026-04-01/, 'denied recovery lost the draft')
          assert.equal(await reader.locator('form').count(), 0, 'denied recovery offered an edit')
          assert.equal((await reader.locator('body').innerText()).includes('Latest expected date'), false, 'denied recovery disclosed the latest date')
          if (process.env.DCS468_UX_EVIDENCE) await reader.screenshot({ path: `${process.env.DCS468_UX_EVIDENCE}/dcs468-${app}-denied.png`, fullPage: true })
          await go(reader, `${origin}/workspaces/${workspace}/finance/receivables/new`)
          await wait(reader, `document.body.textContent.includes('do not have permission to create')`, 'reader was not denied creation')
          assert.equal(await reader.evaluate(() => !!document.querySelector('input[name="amount"]')), false, 'reader can see the create form')
          setGrants(db, workspace, [
            { Permission: 'workspace:read' },
            { Permission: 'finance_accounts:create' },
          ])
          await go(reader, `${origin}/workspaces/${workspace}/finance/receivables/new`)
          await wait(reader, `document.body.textContent.includes('do not have permission to create')`, 'create-only member was offered creation')
          assert.equal(await reader.evaluate(() => !!document.querySelector('input[name="amount"], aside a[href$="/finance/receivables"]')), false, 'create-only member can see receivable creation or navigation')

          run(db, 'UPDATE users SET locale = ? WHERE email = ?', 'es', owner)
          await go(page, detailURL)
          assert.equal(await correction.innerText(), 'Corregir o cancelar cuenta por cobrar')
          await correction.press('Space')
          await page.keyboard.press('Tab')
          await page.keyboard.press('ArrowDown')
          assert.ok(await page.getByRole('radio', { name: 'Cancelar cuenta por cobrar' }).isChecked())
          await page.locator('#correctionOn').fill('2026-01-02')
          await page.locator('#reason').fill('Registro duplicado')
          await assertNoOverflow(page, 'Spanish cancellation overflows at 320px')
          if (process.env.DCS468_UX_EVIDENCE) await page.screenshot({ path: `${process.env.DCS468_UX_EVIDENCE}/cancel-${app}-es.png`, fullPage: true })
          await page.getByRole('button', { name: 'Revisar cancelación' }).click()
          await page.getByRole('button', { name: 'Confirmar cancelación' }).click()
          await page.getByText('Cancelada', { exact: true }).first().waitFor()
          assert.equal(await correction.count(), 0)
        } finally {
          await readerContext.close()
          await context.close()
        }
      }, true, {
        wrapBackend(backend) {
          proxy.setTarget(backend)
          return proxy.url
        },
      })
    } finally {
      await proxy.close()
    }
  })

  test(`SSR receivable receipt journey ${app}`, { timeout: 900_000 }, async () => {
    let backendURL
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      const now = new Date().toISOString()
      const client = get(db, `INSERT INTO clients(workspace_id,display_name,version,created_at,updated_at) VALUES(?,'Receipt client',1,?,?) RETURNING id`, workspace, now, now).id
      const [context, page] = await openPage(320, 800)
      try {
        await signIn(page, origin)
        await createAccount(page, origin, workspace, { name: 'Receipt till', amount: '100.00', date: '2020-01-01' })
        // Preserve numeric links alongside public-key links.
        await go(page, `${origin}/workspaces/${workspace}/finance/receivables/new?clientId=${client}`)
        await page.locator('#amount').fill('100.00')
        await page.locator('#currency').fill('USD')
        await page.locator('#issue').fill('2020-01-01')
        await page.locator('#reason').fill('Historical obligation')
        await page.locator('form:has(input[name="clientId"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Receivable saved.')`, 'receivable not created')

        if (app === 'root') await selectBalance(page, `${origin}/workspaces/${workspace}/finance`, 'Collect a payment', /Receipt client/)
        const record = (amount, reference) => action(page, 'record receivable receipt', async () => {
          await page.getByRole('link', { name: 'Record receipt', exact: true }).focus()
          await page.keyboard.press('Enter')
          await wait(page, `document.body.textContent.includes('Select a cash account')`, 'account selection did not load')
          await page.locator('a:has-text("Receipt till")').click()
          await wait(page, `location.search.includes('receipt=record') && !!document.querySelector('input[name="amount"]')`, 'receipt form did not load')
          await hydrated(page, 'form:has(input[name="receiptAction"]) input[name="amount"]')
          await page.locator('input[name="amount"]').fill(amount)
          await page.locator('input[name="effectiveOn"]').fill('2021-01-01')
          await page.locator('input[name="reference"]').fill(reference)
          await page.locator('input[name="reason"]').fill('Historical receipt')
          await page.locator('select[name="paymentMethod"]').selectOption({ value: 'cash' })
          await page.locator('form:has(input[name="receiptAction"]) button[type="submit"]').click()
          await wait(page, `document.body.textContent.includes('Outstanding after this action')`, 'receipt review missing')
          await page.locator('form:has(input[name="expectedRevision"]) button[type="submit"]').click()
          await wait(page, `document.body.textContent.includes('Receipt recorded.')`, 'receipt not recorded')
        })
        const checkQueue = async expected => {
          const queue = await context.newPage()
          try {
            await go(queue, `${origin}/workspaces/${workspace}/finance/receivables`)
            const row = queue.getByRole('table', { name: 'Receivables' }).getByRole('row').filter({ hasText: 'Receipt client' })
            assert.equal(await row.locator('strong').innerText(), expected)
            assert.match(await row.innerText(), /Original USD 100\.00/)
            await assertNoOverflow(queue, 'receivable queue overflow')
          } finally {
            await queue.close()
          }
        }
        await record('40.00', 'partial-1')
        await checkQueue('USD 60.00')
        await wait(page, `document.body.textContent.includes('60.00') && document.body.textContent.includes('Partially paid')`, 'partial balance missing')
        const correction = page.locator('dl + details > summary')
        assert.equal(await correction.innerText(), 'Correct receivable')
        await correction.press('Enter')
        assert.equal(await page.getByRole('radio', { name: 'Cancel receivable' }).count(), 0)
        await correction.press('Enter')
        await record('60.00', 'partial-2')
        await checkQueue('USD 0.00')
        await wait(page, `document.body.textContent.includes('Paid') && document.body.textContent.includes('0.00')`, 'paid balance missing')
        const paidDetail = page.url().split('?')[0]
        run(db, 'UPDATE users SET locale = ? WHERE email = ?', 'es', owner)
        await go(page, paidDetail)
        assert.equal(await correction.innerText(), 'Corregir cuenta por cobrar')
        await correction.press('Enter')
        assert.equal(await page.getByRole('radio', { name: 'Cancelar cuenta por cobrar' }).count(), 0)
        await page.locator('#correctionOn').fill('2022-01-01')
        await page.locator('#reason').fill('Ajuste de fecha')
        const panel = page.locator('dl + details')
        await panel.getByRole('button', { name: 'Revisar corrección' }).click()
        const confirm = panel.getByRole('button', { name: 'Confirmar corrección' })
        await confirm.waitFor()
        assert.equal(await panel.locator('dt:has-text("Estado") + dd').innerText(), 'Pagada')
        await context.setOffline(true)
        try {
          await confirm.click()
          await panel.getByRole('button', { name: 'Reintentar guardado' }).waitFor()
          assert.equal(await panel.getByText('Cancelar cuenta por cobrar', { exact: true }).count(), 0)
        } finally {
          await context.setOffline(false)
        }
        run(db, 'UPDATE users SET locale = ? WHERE email = ?', 'en', owner)
        await go(page, paidDetail)
        if (app === 'root') await page.locator('li:has-text("partial-1") summary').click()
        await page.locator('li:has-text("partial-1") input[name="effectiveOn"]').fill('2022-01-01')
        await page.locator('li:has-text("partial-1") input[name="reason"]').fill('Recorded twice')
        await page.locator('li:has-text("partial-1") form:has(input[name="receiptAction"][value="correct"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Review receipt correction')`, 'correction review missing')
        await page.locator('form:has(input[name="expectedRevision"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Receipt corrected.') && document.body.textContent.includes('40.00')`, 'correction did not reopen')
        await complete(page, 'receipt styles not ready')
        await assertNoOverflow(page, 'receipt journey overflows at 320px')

        const heldDetail = page.url().split('?')[0]
        const receivable = get(db, `SELECT id FROM finance_receivables WHERE workspace_id=? AND client_id=? ORDER BY id DESC LIMIT 1`, workspace, client).id
        const user = get(db, `SELECT id FROM users WHERE email=?`, owner).id
        const insertHold = () => run(db, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES(?,?,1000,'USD','2021-01-01','stripe','acct_test','test','payment_intent','pi_receipt_hold','Historical collection','receipt-hold','hash',?,'2021')`, workspace, receivable, user)
        insertHold()
        await checkQueue('Unavailable')
        const detailPage = await context.newPage()
        try {
          await go(detailPage, heldDetail)
          await wait(detailPage, `document.body.textContent.includes('Reconciliation is required before the outstanding balance')`, 'held receipt context did not explain reconciliation')
          assert.equal(await detailPage.getByRole('link', { name: 'Record receipt', exact: true }).count(), 0)
          assert.equal(await detailPage.getByRole('button', { name: 'Review correction' }).count(), 0)
          assert.equal(await detailPage.locator('dl + details > summary').count(), 0)
          await go(detailPage, `${heldDetail}?receipt=select`)
          await wait(detailPage, `document.body.textContent.includes('Reconciliation is required before receipts')`, 'direct receipt selection bypassed the hold')
        } finally {
          await detailPage.close()
        }
        run(db, `DELETE FROM finance_provider_collections WHERE workspace_id=? AND operation_key='receipt-hold'`, workspace)
        await go(page, heldDetail)
        await page.getByRole('link', { name: 'Record receipt', exact: true }).click()
        await waitVisible(page, page.getByRole('heading', { name: 'Select a cash account' }))
        await page.locator('a:has-text("Receipt till")').click()
        await page.locator('input[name="amount"]').fill('10.00')
        await page.locator('input[name="effectiveOn"]').fill('2022-01-02')
        await page.locator('input[name="reference"]').fill('Draft reference')
        await page.locator('input[name="reason"]').fill('Draft reason')
        await page.locator('select[name="paymentMethod"]').selectOption({ value: 'cash' })
        insertHold()
        await page.locator('form:has(input[name="receiptAction"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Reconciliation is required')`, 'held receipt review did not explain reconciliation')
        assert.equal(await page.locator('input[name="amount"]').inputValue(), '10.00')
        assert.equal(await page.locator('input[name="reference"]').inputValue(), 'Draft reference')
        assert.equal(await page.locator('input[name="reason"]').inputValue(), 'Draft reason')
        assert.equal(await page.getByRole('button', { name: 'Review receipt' }).count(), 0)
        await page.evaluate(() => {
          const button = [...document.querySelectorAll('button')].find(item => item.textContent.trim() === 'Check reconciliation')
          if (!button) throw new Error('Check reconciliation button missing')
          window.__heldCheck = { sawBusy: false, done: false }
          const observer = new MutationObserver(() => {
            if (button.disabled) window.__heldCheck.sawBusy = true
            else if (window.__heldCheck.sawBusy) { window.__heldCheck.done = true; observer.disconnect() }
          })
          observer.observe(button, { attributes: true, attributeFilter: ['disabled'] })
        })
        await page.getByRole('button', { name: 'Check reconciliation' }).click()
        await wait(page, `window.__heldCheck?.done === true && document.body.textContent.includes('Reconciliation is required')`, 'checking a held draft lost the hold', 15000)
        assert.equal(await page.locator('input[name="amount"]').inputValue(), '10.00')
        assert.equal(await page.locator('input[name="reference"]').inputValue(), 'Draft reference')
        assert.equal(await page.locator('input[name="reason"]').inputValue(), 'Draft reason')
        assert.equal(await page.getByRole('button', { name: 'Confirm receipt' }).count(), 0)
        const collection = get(db, `SELECT id FROM finance_provider_collections WHERE workspace_id=? AND operation_key='receipt-hold'`, workspace).id
        const attested = await privateApi(context, origin, backendURL, workspace, `/finance/provider-collections/${collection}/attestation`, 'POST', {
          amount: '10.00', currency: 'USD', evidenceReference: 'Synthetic statement', reason: 'Reviewed', attested: true, operationKey: 'receipt-hold-attestation',
        })
        assert.equal(attested.status, 200, `synthetic attestation failed: ${attested.text}`)
        await page.getByRole('button', { name: 'Check reconciliation' }).click()
        await wait(page, `document.body.textContent.includes('Outstanding after this action')`, 'draft could not resume after reconciliation')
        for (const value of ['10.00', 'Draft reference', 'Draft reason']) assert.ok((await page.locator('body').textContent()).includes(value), `review lost ${value}`)

        await go(page, `${origin}/workspaces/${workspace}/finance/receivables/new?clientId=${client}`)
        await page.locator('#amount').fill('90071992547409.93')
        await page.locator('#currency').fill('USD')
        await page.locator('#issue').fill('2020-01-01')
        await page.locator('#reason').fill('Large historical obligation')
        await page.locator('form:has(input[name="clientId"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Receivable saved.')`, 'large receivable not created')
        await record('90071992547409.93', 'large-exact')

        const transactionID = get(db, `SELECT d.transaction_id AS id FROM finance_direct_movements d WHERE d.workspace_id=? AND d.support_reference='large-exact'`, workspace).id
        assert.ok(transactionID > 0, 'large receipt has no transaction entry')
        const list = await privateApi(context, origin, backendURL, workspace, '/transactions?limit=100', 'GET')
        assert.equal(list.status, 200, `list transactions failed: ${list.text}`)
        const entryID = list.json().entries.find(item => item.amountMinorExact === '9007199254740993' && item.description === 'Receivable receipt')?.id
        assert.ok(entryID, 'large receipt transaction is missing from the list')
        await go(page, `${origin}/workspaces/${workspace}/transactions?details=${encodeURIComponent(entryID)}`)
        const exact = 'USD 90,071,992,547,409.93'
        await wait(page, `document.body.textContent.includes(${JSON.stringify(exact)})`, 'large transaction amount rounded or missing')
        if (app === 'root') {
          const summary = 'USD 90,071,992,547,469.93'
          await wait(page, `document.body.textContent.includes(${JSON.stringify(summary)})`, 'large summary rounded or missing')
        }

        const created = await privateApi(context, origin, backendURL, workspace, '/transactions', 'POST', {
          description: 'Large replacement source',
          direction: 'in',
          amount: '9007199254740993',
          amountMode: 'minor',
          currency: 'USD',
          paymentMethod: 'cash',
        })
        assert.equal(created.status, 201, `create transaction failed: ${created.text}`)
        const originalID = created.json().entry?.id
        assert.ok(originalID, 'created transaction has no id')
        const voided = await privateApi(context, origin, backendURL, workspace, `/transactions/${encodeURIComponent(originalID)}/void`, 'POST', {
          reason: 'Incorrect entry',
          kind: 'non_refund',
          confirm: true,
        })
        assert.equal(voided.status, 200, `void transaction failed: ${voided.text}`)

        await go(page, `${origin}/workspaces/${workspace}/transactions?details=${encodeURIComponent(originalID)}`)
        await page.getByRole('button', { name: 'Replace this entry', exact: true }).click()
        await wait(page, `document.querySelector('#create-amount')?.value === '${app === 'root' ? '90071992547409.93' : '9007199254740993'}' && document.querySelector('#create-description')?.value === 'Large replacement source' && document.querySelector('input[name="replacesEntryId"]')?.value === ${JSON.stringify(originalID)}`, 'replacement prefill rounded or incomplete')
      } finally {
        await context.close()
      }
    }, true, {
      wrapBackend(backend) {
        backendURL = backend
        return backend
      },
    })
  })
}

for (const app of ['root', 'generated-full']) {
  test(`SSR interrupted creation transaction draft during a client lookup ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = `${origin}/workspaces/${workspaceId(db)}`
      const ledger = workspace + '/transactions'
      const [context, page] = await openPage(360, 880)
      const prompt = page.getByRole('alertdialog', { name: 'Leave Transactions?' })
      const resume = page.getByRole('button', { name: 'Resume draft' })
      const description = page.locator('#create-description')
      async function visitClients() {
        await page.keyboard.press('Control+k')
        const palette = page.getByRole('dialog', { name: 'Command palette' })
        await palette.getByPlaceholder(app === 'root' ? 'Find a page, task or setting' : 'Go to…').fill('Clients')
        await palette.getByText('Clients', { exact: true }).first().click()
        await waitVisible(page, prompt)
      }
      try {
        await signIn(page, origin)
        await go(page, ledger + (app === 'root' ? '?create=out' : ''))
        if (app !== 'root') {
          await page.getByRole('button', { name: 'Record entry' }).click()
          await page.locator('#create-direction').click()
          await page.getByRole('option', { name: 'Money out' }).click()
        }
        await description.fill('Train to workshop')
        await page.locator('#create-amount').fill('42.35')
        const optional = page.getByRole('button', { name: /Advanced options.*Client.*Note/i })
        const note = page.locator('#create-note')
        await page.locator('#create-amount-mode').waitFor({ state: 'visible' })
        await optional.click()
        const limit = '🧾'.repeat(1000)
        await note.fill(limit)
        assert.equal(await note.evaluate(input => input.validity.valid), true)
        await note.fill(limit + 'x')
        await optional.click()
        await note.waitFor({ state: 'hidden' })
        assert.equal(await note.evaluate(input => new FormData(input.form).get('note')), limit + 'x')
        assert.equal(await note.evaluate(input => input.reportValidity()), false)
        await wait(page, "document.activeElement?.id === 'create-note'", 'Invalid note did not expand and receive focus')
        assert.equal(await note.inputValue(), limit + 'x')
        await note.fill('Receipt 812')
        assert.equal(await note.evaluate(input => input.validity.valid), true)
        await page.keyboard.press('Escape')
        await page.waitForURL(ledger)
        await waitVisible(page, resume)
        await visitClients()
        await wait(page, `document.activeElement?.textContent === 'Stay here'`, 'Stay here did not receive initial focus')
        await page.keyboard.press('Escape')
        await prompt.waitFor({ state: 'hidden' })
        await wait(page, `document.activeElement?.textContent === 'Resume draft'`, 'Resume draft did not regain focus')
        await visitClients()
        const [clients] = await Promise.all([
          page.waitForEvent('popup'),
          prompt.getByRole('link', { name: 'Open Clients in a new tab' }).click(),
        ])
        await clients.waitForURL(workspace + '/clients')
        await waitVisible(clients, clients.getByRole('heading', { name: 'Clients', exact: true }))
        await clients.close()
        assert.equal(page.url(), ledger)
        await resume.click()
        assert.equal(await description.inputValue(), 'Train to workshop')
        assert.equal(await page.locator('#create-amount').inputValue(), '42.35')
        assert.equal(await page.locator('#create-note').inputValue(), 'Receipt 812')
        assert.equal(await page.locator('#create-direction').innerText(), 'Money out')
        await page.keyboard.press('Escape')
        await description.waitFor({ state: 'hidden' })
        await visitClients()
        await prompt.getByRole('button', { name: 'Discard and leave' }).click()
        await page.waitForURL(workspace + '/clients')
        await waitVisible(page, page.getByRole('heading', { name: 'Clients', exact: true }))
        await page.goBack()
        await page.waitForURL(ledger)
        await waitVisible(page, page.getByRole('heading', { name: 'Transactions', exact: true }))
        assert.equal(await resume.count(), 0)
        assert.equal(get(db, "SELECT COUNT(*) AS n FROM transactions_entries WHERE description='Train to workshop'").n, 0)
      } finally {
        await context.close()
      }
    }, true)
  })
}

test('SSR payment method creation retains a submit during availability checks', { timeout: 180_000 }, async () => {
  await appFixture('root', false, async (origin, db) => {
    const workspace = workspaceId(db)
    const [context, page] = await openPage(360, 840)
    const release = Promise.withResolvers()
    try {
      await signIn(page, origin)
      const settings = `${origin}/workspaces/${workspace}/settings/transactions/payment-methods`
      await go(page, settings)
      const input = page.locator('#payment-method-new-name')
      await wait(page, `Object.keys(document.querySelector('#payment-method-new-name') ?? {}).some(key => key.startsWith('__reactProps'))`, 'method field did not hydrate', 30000)
      await page.route('**/*', async route => {
        if (route.request().method() === 'POST') await release.promise
        await route.continue()
      })
      const checking = page.waitForRequest(request => request.method() === 'POST')
      await input.fill('Workshop transfer')
      await checking
      await input.press('Enter')
      assert.equal(await input.getAttribute('readonly'), '')
      await input.evaluate(field => field.form.requestSubmit())
      release.resolve()
      await page.getByText('Payment method saved.', { exact: true }).waitFor()
      await page.locator('h3').filter({ hasText: 'Workshop transfer' }).waitFor()
      await input.fill('Workshop transfer')
      await input.press('Enter')
      await page.locator('#payment-method-new-name-error').waitFor()
      assert.equal(await input.inputValue(), 'Workshop transfer')
      assert.equal(get(db, 'SELECT count(*) AS n FROM transactions_payment_methods WHERE workspace_id=? AND display_name=?', workspace, 'Workshop transfer').n, 1)
      const grants = ['workspace:read', 'payment_methods:read'].map(Permission => ({ Permission }))
      setGrants(db, workspace, grants)
      await context.clearCookies()
      await signIn(page, origin, member)
      await go(page, settings)
      await page.locator('h3').filter({ hasText: 'Workshop transfer' }).waitFor()
      assert.equal(await input.count(), 0)
    } finally {
      release.resolve()
      await context.close()
    }
  }, true)
})

test('SSR transaction detail keeps drafts and locks interrupted writes', { timeout: 180_000 }, async () => {
  let backendURL
  await appFixture('root', false, async (origin, db) => {
    const workspace = workspaceId(db)
    const [context, page] = await openPage(360, 800)
    try {
      await signIn(page, origin)
      const created = await privateApi(context, origin, backendURL, workspace, '/transactions', 'POST', {
        description: 'Draft source', direction: 'in', amount: '100', amountMode: 'minor', currency: 'USD', paymentMethod: 'cash',
      })
      assert.equal(created.status, 201)
      const id = created.json().entry.id
      await go(page, `${origin}/workspaces/${workspace}/transactions?details=${encodeURIComponent(id)}`)
      const panel = page.locator('#transactions-entry-details')
      const edit = panel.locator('form:has(input[value="description"])')
      const description = edit.locator('input[name=value]')
      const reason = panel.locator('input[name=reason]')
      await panel.locator('summary').filter({ hasText: /^Correct$/ }).click()
      await description.fill('Attempted correction')
      await panel.locator('summary').filter({ hasText: /^Void entry$/ }).click()
      await reason.fill('Duplicate receipt')
      async function reopen() {
        await page.keyboard.press('Escape')
        await panel.waitFor({ state: 'hidden' })
        await page.getByRole('link', { name: /Draft source/ }).first().click()
        await panel.waitFor()
        assert.equal(await description.inputValue(), 'Attempted correction')
        assert.equal(await reason.inputValue(), 'Duplicate receipt')
      }
      await reopen()
      let writes = 0
      const gate = Promise.withResolvers()
      await page.route('**/*', async route => {
        if (route.request().method() !== 'POST') return route.continue()
        writes++
        await gate.promise
        await route.abort()
      })
      await edit.locator('button[type=submit]').click()
      await panel.locator('button:disabled').first().waitFor()
      await page.keyboard.press('Escape')
      assert.ok(await panel.isVisible())
      gate.resolve()
      await panel.getByRole('link', { name: 'Check entries in a new tab' }).waitFor()
      await reopen()
      assert.ok(await description.isDisabled())
      assert.ok(await reason.isDisabled())
      assert.equal(writes, 1)
      const revision = await edit.locator('input[name=version]').inputValue()
      run(db, "UPDATE transactions_entries SET revision = revision + 1 WHERE workspace_id=? AND description='Draft source'", workspace)
      await page.keyboard.press('Escape')
      await panel.waitFor({ state: 'hidden' })
      await page.getByRole('link', { name: /Draft source/ }).first().click()
      await panel.getByText('Draft from revision ' + revision, { exact: false }).waitFor()
      assert.ok((await panel.textContent()).includes('Attempted correction'))
      assert.ok((await panel.textContent()).includes('Duplicate receipt'))
      assert.ok(await description.isDisabled())
      assert.equal(writes, 1)
    } finally {
      await context.close()
    }
  }, true, { wrapBackend(backend) { backendURL = backend; return backend } })
})

test('SSR transaction amount format and lost response', { timeout: 180_000 }, async () => {
  await appFixture('root', false, async (origin, db) => {
    const ledger = `${origin}/workspaces/${workspaceId(db)}/transactions`
    const [context, page] = await openPage(360, 800)
    try {
      await signIn(page, origin)
      await go(page, ledger + '?create=in')
      await page.locator('#create-description').fill('Lost response')
      const amount = page.locator('#create-amount')
      await amount.fill('100')
      for (const name of [/Whole minor units/, /Currency amount/]) {
        await page.locator('#create-amount-mode').click()
        await page.getByRole('option', { name }).click()
        assert.equal(await amount.inputValue(), '')
        assert.equal(await amount.evaluate(input => input.validity.valueMissing), true)
        await amount.fill('100')
      }
      await page.locator('#create-method').click()
      await page.getByRole('option', { name: /cash/i }).click()
      let writes = 0
      await page.route('**/*', async route => {
        if (route.request().method() !== 'POST') return route.continue()
        writes++
        await route.fetch()
        await route.abort()
      })
      const submit = page.locator('form:has(#create-amount) button[type=submit]')
      await page.evaluate(() => { Object.defineProperty(navigator, 'locks', { configurable: true, value: undefined }) })
      await submit.click()
      await page.getByText(/supports Web Locks/).waitFor()
      assert.equal(writes, 0)
      await page.evaluate(() => delete navigator.locks)
      await page.evaluate(() => {
        const write = Storage.prototype.setItem
        Storage.prototype.setItem = function (key, value) {
          if (this === localStorage && key.startsWith('transaction-create:')) throw new DOMException('Full', 'QuotaExceededError')
          return write.call(this, key, value)
        }
      })
      await submit.click()
      await page.getByText(/Nothing was sent/).waitFor()
      await go(page, ledger + '?create=in')
      assert.equal(writes, 0)
      assert.equal(await page.evaluate(() => Object.keys(sessionStorage).some(key => key.startsWith('transaction-create:'))), false)
      await page.locator('#create-description').fill('Lost response')
      await amount.fill('100')
      await page.locator('#create-method').click()
      await page.getByRole('option', { name: /cash/i }).click()
      await submit.click()
      const check = page.getByRole('button', { name: 'Check status' })
      await check.waitFor()
      await page.getByText(/Result unknown/).first().waitFor()
      assert.equal(await amount.inputValue(), '100')
      assert.equal(await amount.isDisabled(), true)
      assert.equal(await submit.isDisabled(), true)
      assert.equal(writes, 1)
      const count = () => get(db, "SELECT COUNT(*) AS n FROM transactions_entries WHERE description='Lost response'").n
      assert.equal(count(), 1)
      assert.equal(await page.evaluate(() => JSON.stringify(localStorage).includes('Lost response')), false)
      await check.click()
      await page.getByText(/Could not check status/).waitFor()
      assert.equal(await submit.isDisabled(), true)
      await page.unrouteAll()
      await page.reload()
      await check.waitFor()
      assert.equal(await amount.inputValue(), '100')
      const other = await context.newPage()
      await go(other, ledger)
      const verify = other.getByRole('button', { name: 'Check status' })
      await verify.waitFor()
      assert.equal(await other.evaluate(() => JSON.stringify(sessionStorage).includes('Lost response')), false)
      await verify.click()
      await other.getByText('Entry recorded.', { exact: true }).waitFor()
      await page.reload()
      await check.waitFor({ timeout: 5000 })
      assert.equal(await amount.inputValue(), '100')
      assert.equal(await submit.isDisabled(), true)
      await check.click()
      await page.getByText('Entry recorded.', { exact: true }).waitFor()
      assert.equal(count(), 1)
      await go(page, ledger + '?create=in')
      await page.locator('#create-description').fill('Lost response')
      await amount.fill('100')
      await page.locator('#create-method').click()
      await page.getByRole('option', { name: /cash/i }).click()
      await page.route('**/*', route => route.request().method() === 'POST' ? route.abort() : route.continue())
      await submit.click()
      await page.getByText(/Result unknown/).first().waitFor()
      await page.unrouteAll()
      await check.click()
      await page.getByText(/No receipt yet/).waitFor()
      assert.equal(await submit.isDisabled(), true)
      assert.equal(count(), 1)
      await page.getByRole('button', { name: 'Retry same entry' }).click()
      await page.getByText('Entry recorded.', { exact: true }).waitFor()
      assert.equal(count(), 2)

      await go(page, ledger + '?create=in')
      await page.locator('#create-description').fill('Orphan draft')
      await amount.fill('100')
      await page.locator('#create-method').click()
      await page.getByRole('option', { name: /cash/i }).click()
      await page.route('**/*', route => route.request().method() === 'POST' ? route.abort() : route.continue())
      await submit.click()
      await page.getByText(/Result unknown/).first().waitFor()
      await page.unrouteAll()
      const newer = await page.evaluate(() => {
        const key = Object.keys(sessionStorage).find(key => key.startsWith('transaction-create:'))
        const id = crypto.randomUUID()
        localStorage.setItem(key, id)
        return { key, id }
      })
      await page.reload()
      await check.click()
      await page.getByText(/No receipt yet/).waitFor()
      assert.equal(await page.getByText('Retry same entry').count(), 0)
      await page.getByText('Stop pending request').click()
      await page.getByRole('button', { name: 'Confirm stop' }).click()
      await page.getByText(/Request stopped/).waitFor()
      assert.equal(await page.evaluate(key => localStorage.getItem(key), newer.key), newer.id)
      await page.evaluate(key => localStorage.removeItem(key), newer.key)

      await go(page, ledger + '?create=in')
      await page.locator('#create-description').fill('Private draft')
      await amount.fill('100')
      await page.locator('#create-method').click()
      await page.getByRole('option', { name: /cash/i }).click()
      let delayed
      await page.route('**/*', route => {
        if (route.request().method() !== 'POST') return route.continue()
        delayed = route.request()
        return route.abort()
      })
      await submit.click()
      await page.getByText(/Result unknown/).first().waitFor()
      await verify.click()
      await other.getByText(/No receipt yet/).waitFor()
      assert.equal(await other.evaluate(() => JSON.stringify([localStorage, sessionStorage]).includes('Private draft')), false)
      assert.equal(await other.getByText('Retry same entry').count(), 0)
      await other.getByText('Stop pending request').click()
      await other.getByText(/already recorded will stay recorded/).waitFor()
      await other.route('**/*', async route => {
        if (route.request().method() !== 'POST') return route.continue()
        await route.fetch()
        await route.abort()
      })
      await other.getByRole('button', { name: 'Confirm stop' }).click()
      await other.getByText(/Could not check status/).waitFor()
      await other.unrouteAll()
      await verify.click()
      await other.getByText(/Request stopped/).waitFor()
      await page.unrouteAll()
      await page.reload()
      await check.click()
      await page.getByText(/Request stopped/).waitFor()
      await page.addInitScript(() => {
        const read = Storage.prototype.getItem
        Storage.prototype.getItem = function (key) {
          if (key.startsWith('transaction-create:')) throw new Error('Storage disabled')
          return read.call(this, key)
        }
      })
      await go(page, ledger + '?create=in')
      await page.getByText(/Could not check pending requests/).waitFor()
      assert.equal(await submit.isDisabled(), true)
      assert.equal(await page.getByText(/Nothing was sent/).count(), 0)
      const late = await context.request.fetch(delayed)
      assert.equal(late.ok(), true)
      assert.ok((await late.text()).includes('idempotency_conflict'))
      assert.equal(get(db, "SELECT COUNT(*) AS n FROM transactions_entries WHERE description='Private draft'").n, 0)
      await go(other, ledger + '?create=in')
      assert.equal(await other.locator('#create-description').isEnabled(), true)
    } finally {
      await context.close()
    }
  }, true)
})

test('SSR starter theme generated-identity', { timeout: 900_000 }, async () => {
  await appFixture('generated-identity', false, async (origin, db) => {
    const workspace = workspaceId(db)
    const [context, page] = await openPage(375, 812)
    try {
      await signIn(page, origin)
      for (const [saved, expected] of [['system', 'brand'], ['light', 'brand-light'], ['dark', 'brand-dark']]) {
        run(db, `UPDATE users SET theme = ? WHERE email = ?`, saved, owner)
        await go(page, `${origin}/workspaces/${workspace}`)
        assert.equal(await page.locator('html').getAttribute('data-theme'), expected)
        assert.ok(await page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--shadcn-primary').trim()), `${expected} theme lacks tokens`)
      }
    } finally {
      await context.close()
    }
  }, true)
})

function requestAllowed(route, origin) {
  if (route.request().url().startsWith(`${origin}/`)) route.continue().catch(() => {})
  else route.abort().catch(() => {})
}

test('SSR supplier read only and denied generated-finance', { timeout: 900_000 }, async () => {
  await appFixture('generated-finance', false, async (origin, db) => {
    const workspace = workspaceId(db)
    const now = new Date().toISOString()
    setGrants(db, workspace, [
      { Permission: 'workspace:read' },
      { Permission: 'suppliers:read' },
    ])
    const supplier = get(db, `INSERT INTO suppliers (workspace_id, name, email) VALUES (?, 'Read-only supplier', 'supplier@example.com') RETURNING id`, workspace).id
    const denied = get(db, `INSERT INTO users (email, password_hash, email_verified_at, created_at) SELECT 'supplier-denied@example.com', password_hash, email_verified_at, ? FROM users WHERE email = ? RETURNING id`, now, owner).id
    run(db, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'member', ?)`, workspace, denied, now)
    run(db, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'supplier-denied', 1, 'Denied', '[]', '[{"Permission":"workspace:read"}]')`, workspace)
    run(db, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) SELECT workspace_id, id, 'supplier-denied' FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspace, denied)
    assert.ok(supplier > 0, 'supplier was not seeded')

    const listPath = `/workspaces/${workspace}/finance/suppliers`
    const [readOnlyContext, readOnlyPage] = await openPage(390, 844)
    const [deniedContext, deniedPage] = await openPage(1280, 900)
    try {
      await signIn(readOnlyPage, origin, member)
      await go(readOnlyPage, `${origin}${listPath}`)
      const detailLink = readOnlyPage.locator('a:has-text("Read-only supplier")')
      await detailLink.waitFor({ state: 'visible', timeout: 15000 })
      assert.equal(await readOnlyPage.locator('a:has-text("Create supplier")').count(), 0, 'create control visible')
      const detailPath = await detailLink.getAttribute('href')
      assert.match(detailPath, new RegExp(`^/workspaces/${workspace}/finance/suppliers/[0-9a-z]+$`), 'supplier detail link is malformed')
      await readOnlyPage.locator(`a[href="${detailPath}"]`).click()
      await wait(readOnlyPage, `location.pathname === ${JSON.stringify(detailPath)} && document.body.innerText.includes('supplier@example.com')`, 'detail not visible')
      assert.equal(await readOnlyPage.locator('form').count(), 0, 'mutation forms present')
      await go(readOnlyPage, `${origin}${listPath}/new`)
      await wait(readOnlyPage, `document.body.innerText.includes('do not have permission')`, 'creation not denied')
      await signIn(deniedPage, origin, 'supplier-denied@example.com')
      for (const path of [listPath, detailPath, `${listPath}/new`]) {
        await go(deniedPage, `${origin}${path}`)
        const text = await deniedPage.locator('body').innerText()
        assert.equal(text.includes('Read-only supplier'), false, 'denied page leaked supplier data')
        assert.equal(text.includes('supplier@example.com'), false, 'denied page leaked supplier data')
        assert.equal(await deniedPage.locator('form').count(), 0, 'denied page exposed a form')
      }
    } finally {
      await deniedContext.close()
      await readOnlyContext.close()
    }
  }, true)
})

for (const app of ['root', 'generated-finance']) {
  test(`cash closing preserves account and period ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      const [context, page] = await openPage(390, 844)
      try {
        await signIn(page, origin)
        await createAccount(page, origin, workspace, { name: 'Closing bank', amount: '9876543215230.00', date: '2020-01-01' })
        const accountId = new URL(page.url()).pathname.split('/').pop()
        const base = `${origin}/workspaces/${workspace}/finance`
        await go(page, `${base}/closing`)
        await page.locator('select[name="accountId"]').selectOption(accountId)
        await page.locator('select[name="period"]').selectOption('month')
        await page.locator('input[name="end"]').fill('2020-11-30')
        await page.getByRole('button', { name: 'Show closing' }).focus()
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('9876543215230.00') && location.search.includes('period=month')`, 'cash closing result missing')
        await go(page, page.url())
        await page.setViewportSize({ width: 360, height: 844 })
        await assertNoOverflow(page, 'closing overflows on narrow screens')
        if (process.env.REPORT_EVIDENCE) await page.screenshot({ path: `${process.env.REPORT_EVIDENCE}/${app}-closing-360.png`, fullPage: true })
        const end = page.locator('input[name="end"]')
        await end.fill('2020-12-01')
        assert.match(await page.locator('section').filter({ hasText: 'Closing bank' }).first().innerText(), /Closing bank.*2020-11-01.*2020-11-30.*Closing balance.*9876543215230\.00 USD/s)
        const account = await page.locator('#opening-sources a').first().getAttribute('href')
        assert.equal(new URL(account, origin).searchParams.get('closingEnd'), '2020-11-30')
        if (app === 'root') {
          const download = page.waitForEvent('download')
          await page.getByRole('button', { name: 'Export cash movements to Excel' }).click()
          assert.equal((await download).suggestedFilename(), 'cierre-2020-11-30.xlsx')
          const ledger = await page.getByRole('link', { name: 'View ledger for this period' }).getAttribute('href')
          await go(page, new URL(ledger, origin).href)
          await page.locator('#report-scope').waitFor()
          await page.getByText('Report filters', { exact: true }).press('Enter')
          assert.equal(await page.locator('input[name=to]').inputValue(), '2020-11-30')
          const reportAccount = page.locator('select[name=accountId]')
          await reportAccount.waitFor()
          assert.equal(await reportAccount.inputValue(), accountId)
          await page.locator('input[name=from]').fill('2020-11-15')
          await page.getByRole('button', { name: 'Apply report filters' }).click()
          await page.waitForURL(url => url.searchParams.get('from') === '2020-11-15')
          await page.locator('#report-scope').filter({ hasText: '2020-11-15' }).waitFor()
          const csv = new URL(await page.getByRole('link', { name: 'Download CSV' }).getAttribute('href'), origin)
          assert.equal(csv.searchParams.get('from'), '2020-11-15')
          assert.equal(csv.searchParams.has('closingAccount'), false)
          await page.getByRole('link', { name: 'Back to cash closing' }).click()
          await page.locator('#opening-sources').waitFor()
          assert.equal(await page.locator('select[name=accountId]').inputValue(), accountId)
          assert.equal(await page.locator('select[name=period]').inputValue(), 'month')
          assert.equal(await end.inputValue(), '2020-11-30')
        }
        await end.fill('2020-11-30')
        assert.equal(await page.locator('a[href="#receipts-sources"], #receipts-sources, a[href="#payments-sources"], #payments-sources, a[href="#transfers-sources"], #transfers-sources').count(), 0)
        assert.match(await page.locator('#opening-sources time[datetime]').first().innerText(), / UTC$/)
        const compare = page.getByRole('button', { name: 'Compare in table: Cash closing' })
        await compare.focus()
        await page.keyboard.press('Enter')
        for (const width of [360, 1440, 360]) {
          await page.setViewportSize({ width, height: 844 })
          if (width === 360) assert.equal(await compare.getAttribute('aria-pressed'), 'true')
          if (width === 1440 && process.env.REPORT_EVIDENCE) {
            await page.evaluate(() => window.scrollTo(0, 0))
            await page.screenshot({ path: `${process.env.REPORT_EVIDENCE}/${app}-closing-1440.png`, fullPage: true })
          }
          const amounts = page.getByRole('table', { name: 'Cash closing' }).locator('td.text-right')
          assert.equal(await amounts.last().innerText(), '9876543215230.00 USD')
          assert.equal(new Set(await amounts.evaluateAll(cells => cells.map(cell => cell.getBoundingClientRect().right))).size, 1)
        }
        await compare.click()
        if (app === 'root') {
          const closingURL = page.url()
          await page.setViewportSize({ width: 667, height: 320 })
          for (const locale of ['es', 'en']) {
            run(db, 'UPDATE users SET locale = ? WHERE email = ?', locale, owner)
            await go(page, closingURL)
            const sources = page.locator('#opening-sources')
            const heading = sources.getByRole('heading', { name: locale === 'es' ? 'Saldo inicial' : 'Opening balance' })
            await heading.waitFor()
            await page.evaluate(() => document.fonts.ready)
            await page.locator('a[href="#opening-sources"]').click()
            await page.waitForURL(closingURL + '#opening-sources')
            const bar = page.locator('nav.activity-navigation')
            const barBottom = await bar.evaluate(nav => nav.getBoundingClientRect().bottom)
            assert.ok((await heading.boundingBox()).y >= barBottom, `opening heading under navigation (${locale})`)
            await page.keyboard.press('Tab')
            const record = sources.getByRole('link').first()
            assert.ok(await record.evaluate(link => link === document.activeElement), `Tab missed opening record (${locale})`)
            const box = await record.boundingBox()
            assert.ok(box.y >= barBottom && box.y + box.height <= page.viewportSize().height, `opening record obscured (${locale})`)
          }
          await page.setViewportSize({ width: 390, height: 844 })
        }
        await page.locator('#opening-sources a').first().click()
        await wait(page, `document.body.textContent.includes('Movements')`, 'opening source did not open')
        await page.getByRole('link', { name: 'Back to cash closing' }).click()
        await wait(page, `location.pathname.endsWith('/finance/closing') && document.body.textContent.includes('Cash closing')`, 'back to closing missing')
        assert.equal(await page.locator('select[name="accountId"]').inputValue(), accountId)
        assert.equal(await page.locator('select[name="period"]').inputValue(), 'month')
        assert.equal(await page.locator('input[name="end"]').inputValue(), '2020-11-30')
        await page.locator('select[name="period"]').selectOption('custom')
        await page.locator('input[name="start"]').fill('2020-12-02')
        await page.locator('input[name="end"]').fill('2020-12-01')
        await page.getByRole('button', { name: 'Show closing' }).click()
        await wait(page, `document.querySelector('#closing-error')?.textContent.includes('start must not be after the end')`, 'invalid closing range missing')
        assert.match(await page.locator('[role="alert"]:not([data-ui-sdk-announcer])').innerText(), /start must not be after the end/)
        assert.equal(await page.locator('select[name="accountId"]').inputValue(), accountId)
        await createAccount(page, origin, workspace, { name: 'Safe cash', amount: '17.00', date: '2020-01-01' })
        const safeAccountId = new URL(page.url()).pathname.split('/').pop()
        const user = get(db, 'SELECT id FROM users WHERE email=?', owner).id
        const client = run(db, "INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES(?,?,'Closing safety client',1,'2020','2020')", workspace, user).lastInsertRowid
        await go(page, `${base}/receivables/new?clientId=${client}`)
        await page.locator('#amount').fill('100.00')
        await page.locator('#currency').fill('USD')
        await page.locator('#issue').fill('2020-01-01')
        await page.locator('#reason').fill('Historical')
        await page.locator('form:has(input[name="clientId"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Receivable saved.')`, 'receivable creation failed')
        const detail = page.url().split('?')[0]
        const fixture = new DatabaseSync(db)
        try {
          const account = fixture.prepare('SELECT id FROM finance_accounts WHERE workspace_id=? AND name=?').get(workspace, 'Closing bank').id
          const receivable = fixture.prepare('SELECT id FROM finance_receivables WHERE workspace_id=? AND client_id=?').get(workspace, client).id
          const settlement = fixture.prepare("INSERT INTO finance_provider_settlements(workspace_id,account_id,gross_minor,fee_minor,adjustment_minor,adjustment_reason,net_minor,currency,settled_on,reference,reason,operation_key,request_hash,created_by,created_at) VALUES(?,?,1000,0,0,'',1000,'USD','2020-01-02','Synthetic','Historical','closing-held-deposit','hash',?,'2020') RETURNING id").get(workspace, account, user).id
          fixture.prepare("INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,settlement_id,operation_key,request_hash,created_by,created_at) VALUES(?,?,1000,'USD','2020-01-01','stripe','acct_test','test','payment_intent','pi_closing','Historical',?,'closing-held-collection','hash',?,'2020')").run(workspace, receivable, settlement, user)
          const movement = fixture.prepare("INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES(?,?,1000,'2020-01-02','provider_settlement',?,?,'2020','closing-held-movement') RETURNING id").get(workspace, account, String(settlement), user).id
          fixture.prepare('UPDATE finance_provider_settlements SET movement_id=? WHERE workspace_id=? AND id=?').run(movement, workspace, settlement)
        } finally { fixture.close() }
        await go(page, `${base}/closing?accountId=${safeAccountId}&period=day&end=2020-11-30`)
        assert.match(await page.locator('body').innerText(), /17\.00/)
        assert.match(await page.locator('body').innerText(), /Historical obligations require reconciliation/)
        await page.locator('select[name="accountId"]').selectOption(accountId)
        await page.getByRole('button', { name: 'Show closing' }).focus()
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('Historical closing requires reconciliation')`, 'closing reconciliation state missing')
        assert.match(await page.locator('[role="alert"]:not([data-ui-sdk-announcer])').innerText(), /reconciliation/i)
        assert.doesNotMatch(await page.locator('body').innerText(), /5230\.00/)
        await assertNoOverflow(page)
        const [deniedContext, deniedPage] = await openPage(390, 844)
        try {
          await signIn(deniedPage, origin, member)
          await go(deniedPage, `${base}/closing?accountId=${safeAccountId}&period=day&end=2020-11-30`)
          assert.doesNotMatch(await deniedPage.locator('body').innerText(), /17\.00|Safe cash/)
        } finally { await deniedContext.close() }
        await go(page, detail)
        await page.getByText('Review evidence', { exact: true }).click()
        await page.getByLabel('Evidence amount (USD)').fill('10.00')
        await page.locator('input[name="evidenceReference"]').fill('Statement')
        await page.locator('input[name="reason"]').fill('Reviewed')
        await page.locator('input[name="attested"]').check()
        await page.getByRole('button', { name: 'Preview review' }).click()
        await page.getByRole('button', { name: 'Confirm evidence review' }).click()
        await wait(page, `document.body.textContent.includes('Collection evidence reviewed.')`, 'review confirmation missing')
        await go(page, `${base}/closing?accountId=${accountId}&period=day&end=2020-11-30`)
        assert.match(await page.locator('body').innerText(), /5240\.00/)
      } finally {
        await context.close()
      }
    }, true)
  })
}

for (const app of ['root', 'generated-finance']) {
  test(`SSR obligations cutoff report drill-through and states ${app}`, { timeout: 900_000 }, async () => {
    let backendURL
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      const [context, page] = await openPage(320, 800)
      const [memberContext, memberPage] = await openPage(360, 800)
      try {
        await signIn(page, origin)
        const base = `${origin}/workspaces/${workspace}/finance`

        await createAccount(page, origin, workspace, { name: 'Obligations bank', amount: '10000.00', date: '2024-11-01' })
        const accountId = new URL(page.url()).pathname.split('/').pop()

        await go(page, `${base}/suppliers/new`)
        await page.locator('#supplier-name').fill('Source supplier · Distribuidora internacional de suministros industriales del Caribe')
        await page.locator('form:has(#supplier-name) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Supplier saved.')`, 'supplier creation failed')
        const supplierId = new URL(page.url()).pathname.split('/').pop()

        const categoryName = 'Obligations supplies'
        run(db, `INSERT INTO transactions_expense_categories(workspace_id,name) VALUES (?,'${categoryName}')`, workspace)
        const categories = await privateApi(context, origin, backendURL, workspace, '/settings/transactions/categories', 'GET')
        assert.equal(categories.status, 200, `categories unavailable: ${categories.text}`)
        const categoryId = categories.json().categories.find(item => item.name === categoryName).id

        const card = await privateApi(context, origin, backendURL, workspace, '/finance/cards', 'POST', { name: 'Source card', currency: 'USD', amount: '2000.00', locale: 'en', openingOn: '2024-11-01', reference: 'Opening', reason: 'Existing liability', attested: true, operationKey: 'obligations-browser-card' })
        assert.equal(card.status, 201, `card creation failed: ${card.text}`)
        const cardId = card.json().id
        const statement = await privateApi(context, origin, backendURL, workspace, `/finance/cards/${cardId}/statements`, 'POST', { statementOn: '2024-11-25', issuerBalance: '2000.00', availableCredit: '5000.00', annualRate: '', minimumPayment: '150.00', dueOn: '2024-12-02', reference: 'November statement', adjustmentType: '', categoryId: '', classification: '', reason: '', operationKey: 'obligations-browser-statement', locale: 'en', revision: 1 })
        assert.equal(statement.status, 200, `statement confirmation failed: ${statement.text}`)

        const debt = await privateApi(context, origin, backendURL, workspace, '/finance/debts', 'POST', { counterparty: 'Source lender', direction: 'owe', principal: '1650.00', currency: 'USD', startOn: '2024-11-01', reason: 'Existing loan', operationKey: 'obligations-browser-debt' })
        assert.equal(debt.status, 201, `debt creation failed: ${debt.text}`)
        const debtId = String(debt.json().id)
        const firstInstallment = await privateApi(context, origin, backendURL, workspace, `/finance/debts/${debtId}/installments`, 'POST', { dueOn: '2024-12-04', principal: '50.00', revision: 1, operationKey: 'obligations-browser-installment-1' })
        assert.equal(firstInstallment.status, 200, `first installment failed: ${firstInstallment.text}`)
        const debtDetail = await privateApi(context, origin, backendURL, workspace, `/finance/debts/${debtId}`, 'GET')
        const debtRevision = debtDetail.json().debt.revision
        const secondInstallment = await privateApi(context, origin, backendURL, workspace, `/finance/debts/${debtId}/installments`, 'POST', { dueOn: '2024-12-09', principal: '30.00', revision: debtRevision, operationKey: 'obligations-browser-installment-2' })
        assert.equal(secondInstallment.status, 200, `second installment failed: ${secondInstallment.text}`)

        const bill1 = await privateApi(context, origin, backendURL, workspace, '/finance/payables', 'POST', { supplierId, amount: '100.00', currency: 'USD', effectiveOn: '2024-11-20', dueOn: '2024-12-01', reason: 'First source bill', categoryId, operationKey: 'obligations-browser-bill-1' })
        assert.equal(bill1.status, 201, `bill creation failed: ${bill1.text}`)
        const bill1Id = bill1.json().id
        const bill2 = await privateApi(context, origin, backendURL, workspace, '/finance/payables', 'POST', { supplierId, amount: '180.00', currency: 'USD', effectiveOn: '2024-11-21', dueOn: '2024-12-03', reason: 'Second source bill', categoryId, operationKey: 'obligations-browser-bill-2' })
        assert.equal(bill2.status, 201, `second bill creation failed: ${bill2.text}`)
        run(db, "INSERT OR IGNORE INTO workspace_currencies(workspace_id,code,decimals,is_default) VALUES (?, 'USD', 2, TRUE)", workspace)
        run(db, "INSERT INTO workspace_currencies(workspace_id,code,decimals,is_default) VALUES (?, 'EUR', 2, FALSE)", workspace)

        const euroLoan = await privateApi(context, origin, backendURL, workspace, '/finance/debts', 'POST', { counterparty: 'CooperativaDeFinanciamientoInternacionalDelMediterráneo', direction: 'owe', principal: '9876543.21', currency: 'EUR', startOn: '2024-11-01', reason: 'Existing loan', operationKey: 'obligations-browser-euro' })
        assert.equal(euroLoan.status, 201, euroLoan.text)
        const reportPath = `${base}/obligations`
        const bills = `${reportPath}?kind=payables`
        const pending = page.getByRole('link', { name: 'Back to pending', exact: true })
        async function keyboardReturn(target) {
          await hydrated(page, 'a[href$="/obligations?kind=payables"]')
          await pending.press('Enter')
          await page.waitForURL(bills)
          await page.waitForFunction(element => document.activeElement === element, await target.elementHandle(), { timeout: 5000 })
          assert.ok(await target.evaluate(element => {
            const rect = element.getBoundingClientRect()
            return rect.top >= document.querySelector('.activity-navigation').getBoundingClientRect().bottom && rect.bottom <= innerHeight
          }), 'Pending return target hidden under navigation or outside viewport')
        }
        if (app === 'root') {
          await go(page, bills)
          await page.locator(`a[href*="/payables/${bill1Id}"]`).first().click()
          await page.locator('#record-payment').waitFor()
          assert.equal(await pending.count(), 1)
          assert.equal(await page.getByRole('link', { name: 'Back to payables' }).count(), 0)
          await go(memberPage, page.url())
          await waitForSignIn(memberPage, 30000)
          await memberPage.locator('#email').fill(owner)
          await memberPage.locator('#password').fill(password)
          await memberPage.locator('form:has(#email) button[type="submit"]').click()
          await memberPage.getByRole('link', { name: 'Back to pending' }).click()
          await memberPage.waitForURL(bills)
          await memberContext.clearCookies()
          await keyboardReturn(page.locator(`a[href*="/payables/${bill1Id}"]`).first())
          for (const suffix of ['', '?obligationsKind=https%3A%2F%2Fexample.invalid']) {
            await go(page, `${base}/payables/${bill1Id}${suffix}`)
            assert.equal(await pending.count(), 0)
            assert.equal(await page.getByRole('link', { name: 'Back to payables' }).count(), 1)
          }
          for (const [kind, id] of [['cards', cardId], ['debts', debtId]]) {
            for (const queue of [reportPath, reportPath + '?kind=' + kind]) {
              await go(page, queue)
              await page.locator('a[href*="/' + kind + '/' + id + '"]').first().click()
              await pending.click()
              await page.waitForURL(queue)
            }
          }
        }
        await go(page, `${reportPath}?cutoff=2024-11-30`)
        await wait(page, `document.body.textContent.includes('Debt at cutoff by currency') && document.body.textContent.includes('3930.00') && document.body.textContent.includes('480.00')`, 'obligations report totals missing')
        const reportText = await page.locator('body').innerText()
        for (const heading of ['Supplier bills', 'Card debt', 'Loans', 'Upcoming amounts due']) assert.match(reportText, new RegExp(heading), `missing section ${heading}`)
        assert.match(reportText, /Source supplier/)
        assert.match(reportText, /Source card/)
        assert.match(reportText, /Source lender/)
        assert.match(reportText, /Scheduled payments are shown separately from full principal/)
        assert.match(reportText, /2024-11-30.*2024-12-07/)
        await assertNoOverflow(page, 'obligations report overflows at 320px')
        for (const locale of ['es', 'en']) {
          run(db, 'UPDATE users SET locale = ? WHERE email = ?', locale, owner)
          await page.reload()
          await page.getByRole('heading', { name: locale === 'es' ? 'Obligaciones a la fecha de corte' : 'Obligations at cutoff' }).waitFor()
          for (const width of [360, 1440]) {
            await page.setViewportSize({ width, height: 900 })
            await page.evaluate(() => document.fonts.ready)
            const tables = page.locator('main table')
            assert.equal(await tables.count(), 6)
            assert.deepEqual(await tables.evaluateAll(nodes => nodes.filter(table =>
              table.parentElement.scrollWidth > table.parentElement.clientWidth
            ).map(table => table.ariaLabel)), [], `sideways scrolling at ${width}px (${locale})`)
          }
        }
        await page.setViewportSize({ width: 320, height: 800 })
        const compare = page.getByRole('button', { name: 'Compare in table: Upcoming amounts due · USD' })
        await hydrated(page, 'button[aria-label="Compare in table: Upcoming amounts due · USD"]')
        await compare.focus()
        await page.keyboard.press('Enter')
        await page.locator('button[aria-pressed=true]').filter({ hasText: 'Compare in table' }).waitFor()
        await page.keyboard.press('Space')
        const upcoming = page.getByRole('table', { name: 'Upcoming amounts due · USD' })
        assert.match(await upcoming.locator('tfoot').innerText(), /480\.00 USD/)
        if (app === 'root') {
          await page.getByRole('button', { name: 'Columns: Upcoming amounts due' }).click()
          await page.getByRole('button', { name: 'Move up: Scheduled amount' }).click()
          await wait(page, `document.querySelector('main tfoot th')?.colSpan === 2`, 'scheduled total did not follow reordered column')
          await page.getByRole('checkbox', { name: 'Scheduled amount' }).click()
          await upcoming.getByRole('columnheader', { name: 'Scheduled amount' }).waitFor({ state: 'detached' })
          assert.match(await upcoming.locator('tfoot').innerText(), /480\.00 USD/)
          await page.keyboard.press('Escape')
        }

        const billLink = page.locator('section:has(h2:has-text("Supplier bills"))').getByRole('link', { name: /Source supplier/ }).first()
        const billURL = new URL(await billLink.getAttribute('href'), origin)
        assert.equal(billURL.pathname, new URL(`${base}/payables/${bill1Id}`, origin).pathname)
        assert.equal(billURL.searchParams.get('obligationsCutoff'), '2024-11-30')
        assert.equal(billURL.hash, '#record-payment')
        await billLink.click()
        await wait(page, `document.body.textContent.includes('Supplier bill') && document.body.textContent.includes('Record payment')`, 'bill payment page missing')
        assert.equal(await page.locator('#record-payment').count(), 1)
        const back = page.getByRole('link', { name: 'Back to obligations', exact: true })
        assert.equal(new URL(await back.getAttribute('href'), origin).searchParams.get('cutoff'), '2024-11-30')
        await back.click()
        await wait(page, `document.querySelector('input[name="cutoff"]')?.value === '2024-11-30' && document.body.textContent.includes('3930.00')`, 'returning to obligations lost the cutoff')

        const cardLink = page.locator('section:has(h2:has-text("Card debt"))').getByRole('link', { name: 'Source card', exact: true })
        assert.equal(new URL(await cardLink.getAttribute('href'), origin).hash, '#record-card-payment')
        await cardLink.click()
        await wait(page, `document.body.textContent.includes('Source card') && document.body.textContent.includes('${app === 'root' ? 'Record payment' : 'Record card payment'}')`, 'card payment page missing')
        assert.equal(await page.locator('#record-card-payment').count(), 1)
        await page.getByRole('link', { name: 'Back to obligations', exact: true }).click()
        await wait(page, `document.querySelector('input[name="cutoff"]')?.value === '2024-11-30'`, 'card return lost the cutoff')

        const loanLink = page.locator('section:has(h2:has-text("Loans"))').getByRole('link', { name: 'Source lender', exact: true })
        assert.equal(new URL(await loanLink.getAttribute('href'), origin).hash, '#record-principal-repayment')
        await loanLink.click()
        await wait(page, `document.body.textContent.includes('Record principal repayment')`, 'principal repayment page missing')
        assert.equal(await page.locator('#record-principal-repayment').count(), 1)
        if (app === 'root') {
          const movement = page.getByRole('link', { name: 'Record a principal movement first' })
          assert.equal(new URL(await movement.getAttribute('href'), origin).searchParams.get('obligationsCutoff'), '2024-11-30')
          await movement.click()
          await page.getByRole('link', { name: 'Back to debt', exact: true }).click()
          await movement.click()
          await page.locator('#accountId').selectOption(accountId)
          await page.locator('#amount').fill('1.00')
          await page.locator('#effectiveOn').fill('2024-12-04')
          await page.locator('#reference').fill('Loan proceeds')
          await page.locator('#reason').fill('Historical loan proceeds')
          await page.locator('button[value="review"]').click()
          await page.locator('button[value="save"]').click()
          await movement.waitFor()
          assert.equal(new URL(page.url()).searchParams.get('obligationsCutoff'), '2024-11-30')
        }
        await page.getByRole('link', { name: 'Back to obligations', exact: true }).click()
        await wait(page, `document.querySelector('input[name="cutoff"]')?.value === '2024-11-30'`, 'loan return lost the cutoff')

        // Keyboard submits the date filter form.
        await page.locator('input[name="cutoff"]').fill('2024-12-01')
        await page.locator('input[name="cutoff"]').focus()
        for (let index = 0; index < 6; index++) {
          await page.keyboard.press('Tab')
          if (await page.evaluate(() => document.activeElement?.getAttribute('type') === 'submit')) break
        }
        assert.equal(await page.evaluate(() => document.activeElement?.getAttribute('type') === 'submit'), true, 'keyboard did not reach the cutoff submit button')
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('2024-12-01 – 2024-12-08') && document.querySelector('input[name="cutoff"]')?.value === '2024-12-01'`, 'keyboard cutoff submission failed')

        await go(page, `${reportPath}?cutoff=2024-10-01`)
        await wait(page, `document.body.textContent.includes('No outstanding obligations or upcoming amounts for this cutoff.')`, 'empty obligations state missing')
        if (app === 'root') assert.equal(await page.getByRole('button', { name: /^Columns:/ }).count(), 0, 'empty obligations should not offer columns')
        await go(page, `${reportPath}?cutoff=2024-02-30`)
        await wait(page, `document.body.textContent.includes('Enter a valid cutoff date.')`, 'invalid cutoff state missing')

        // A later supplier payment on December 1 changes later cutoffs but not November 30.
        await go(page, `${reportPath}?cutoff=2024-11-30`)
        await page.locator('section:has(h2:has-text("Supplier bills"))').getByRole('link', { name: /Source supplier/ }).first().click()
        async function payBill(amount, date) {
          await wait(page, `document.body.textContent.includes('Record payment')`, 'bill detail missing payment form')
          await page.locator('#record-payment select[name="accountId"]').selectOption(accountId)
          await page.locator('#record-payment input[name="amount"]').fill(amount)
          await page.locator('#record-payment input[name="effectiveOn"]').fill(date)
          await page.locator('#record-payment select[name="methodId"]').selectOption('cash')
          await page.locator('#record-payment input[name="reason"]').fill('Historical supplier payment')
          await page.getByRole('button', { name: 'Review payment' }).click()
          await wait(page, `document.body.textContent.includes('Review before confirming')`, 'bill payment review missing')
          await page.getByRole('button', { name: 'Confirm', exact: true }).click()
          await wait(page, `document.body.textContent.includes('Saved.')`, 'bill payment not confirmed')
        }
        await payBill('100.00', '2024-12-01')
        assert.equal(new URL(page.url()).searchParams.get('obligationsCutoff'), '2024-11-30', 'payment dropped the return cutoff')
        await page.getByRole('link', { name: 'Back to obligations', exact: true }).click()
        await wait(page, `document.body.textContent.includes('Settled after cutoff') && document.body.textContent.includes('Later payment') && document.body.textContent.includes('3930.00') && document.body.textContent.includes('480.00')`, 'historical cutoff changed or later payment not labeled')
        assert.match(await page.locator('body').innerText(), /2024-12-01/)
        await go(page, `${reportPath}?cutoff=2024-12-01`)
        await wait(page, `document.body.textContent.includes('3830.00') && document.body.textContent.includes('380.00') && document.body.textContent.includes('2024-12-01 – 2024-12-08')`, 'later cutoff did not reflect the later payment')
        if (app === 'root') {
          await go(page, bills)
          const secondBill = page.locator('a[href*="/payables/' + bill2.json().id + '"]')
          await secondBill.first().click()
          await payBill('180.00', '2024-12-03')
          await keyboardReturn(page.getByRole('heading', { name: 'Pending', exact: true }))
          assert.equal(await secondBill.count(), 0)

          const cards = `${reportPath}?kind=cards`
          await go(page, cards)
          await page.locator(`a[href*="/cards/${cardId}"]`).first().click()
          await hydrated(page, '#record-card-payment')
          await page.locator('#record-card-payment').click()
          await page.getByLabel('Bank account').selectOption(accountId)
          await page.getByLabel('Payment amount').fill('10.00')
          await page.getByLabel('Payment date').fill('2024-12-04')
          await page.getByLabel('Payment reference').fill('Pending card')
          await page.getByLabel('Reason (if required)').fill('Historical payment')
          await page.getByRole('button', { name: 'Review', exact: true }).click()
          await page.getByRole('button', { name: 'Confirm', exact: true }).click()
          await page.getByRole('status').filter({ hasText: 'Payment recorded.' }).waitFor()
          await pending.click()
          await page.waitForURL(cards)

          const loans = `${reportPath}?kind=debts`
          await go(page, loans)
          await page.locator(`a[href*="/debts/${debtId}"]`).first().click()
          await page.getByRole('link', { name: 'Record a principal movement first' }).click()
          await page.locator('#accountId').selectOption(accountId)
          await page.locator('#direction').selectOption('out')
          await page.locator('#amount').fill('50.00')
          await page.locator('#effectiveOn').fill('2024-12-04')
          await page.locator('#reference').fill('Pending loan')
          await page.locator('#reason').fill('Historical repayment')
          await page.locator('button[value="review"]').click()
          await page.locator('button[value="save"]').click()
          assert.equal(new URL(await pending.getAttribute('href', { timeout: 5000 }), origin).href, loans)
          await page.locator('#movementId').selectOption({ index: 1 })
          await page.locator('#amount').fill('50.00')
          await page.getByRole('button', { name: 'Review repayment' }).click()
          await page.getByRole('button', { name: 'Confirm repayment' }).click()
          await page.getByText('Debt saved.', { exact: true }).waitFor()
          await pending.click()
          await page.waitForURL(loans)
        }

        setGrants(db, workspace, [{ Permission: 'workspace:read' }, { Permission: 'finance_accounts:read' }, { Permission: 'currencies:read' }])
        await signIn(memberPage, origin, member)
        await go(memberPage, `${reportPath}?cutoff=2024-11-30`)
        await wait(memberPage, `document.body.textContent.includes('Access limited')`, 'access-limited state missing')
        assert.doesNotMatch(await memberPage.locator('body').innerText(), /3830\.00|3930\.00|Source supplier|Source card|Source lender/)
        await assertNoOverflow(memberPage, 'restricted obligations overflows')
      } finally {
        await memberContext.close()
        await context.close()
      }
    }, true, {
      wrapBackend(backend) {
        backendURL = backend
        return backend
      },
    })
  })
}

function parseReportCSV(text) {
  const rows = []
  let row = []
  let field = ''
  let quoted = false
  for (let index = 0; index < text.length; index++) {
    const char = text[index]
    if (quoted) {
      if (char === '"') {
        if (text[index + 1] === '"') {
          field += '"'
          index++
        } else {
          quoted = false
        }
      } else {
        field += char
      }
    } else if (char === '"') {
      quoted = true
    } else if (char === ',') {
      row.push(field)
      field = ''
    } else if (char === '\n') {
      row.push(field)
      field = ''
      rows.push(row)
      row = []
    } else if (char !== '\r') {
      field += char
    }
  }
  if (field || row.length) {
    row.push(field)
    rows.push(row)
  }
  return rows
}

function expectedCSVCell(value, kind) {
  if (kind === 'number' || kind === 'date') return value
  const trimmed = value.replace(/^[ \t]+/, '')
  if (trimmed && ['=', '+', '-', '@', '\t', '\r'].includes(trimmed[0])) return `'${value}`
  return value
}

function expectedCSVRows(rows, kinds) {
  return rows.map(row => row.map((value, index) => expectedCSVCell(value, kinds[index])))
}

function seedInventoryItem(dbPath, workspace, ownerID, { name, quantity, unitCostMinor, price, effectiveOn, suffix }) {
  const entryID = get(dbPath, `INSERT INTO catalog_entries(workspace_id,name) VALUES (?,?) RETURNING id`, workspace, name).id
  run(dbPath, `INSERT INTO catalog_prices(entry_id,mode,amount,currency,variant,eligibility) VALUES (?,'fixed',?,'USD','Standard','')`, entryID, price)
  run(dbPath, `INSERT INTO inventory_stock(workspace_id,entry_id,unit,threshold,opening_on,revision) VALUES (?,?,'units',NULL,?,2)`, workspace, entryID, effectiveOn)
  const movementID = get(dbPath, `INSERT INTO inventory_movements(workspace_id,entry_id,quantity,effective_on,reason,kind,created_by,created_at,operation_key,expected_revision,result_quantity,result_revision) VALUES (?,?,?,?,'','opening',?,?,'browser-opening-${suffix}',0,?,1) RETURNING id`, workspace, entryID, quantity, effectiveOn, ownerID, `${effectiveOn}T00:00:00Z`, quantity).id
  const lotID = get(dbPath, `INSERT INTO inventory_cost_lots(workspace_id,entry_id,quantity,unit_cost_minor,currency,acquired_on,consumed_quantity,created_at,created_by) VALUES (?,?,?,?,'USD',?,0,?,?) RETURNING id`, workspace, entryID, quantity, unitCostMinor, effectiveOn, `${effectiveOn}T00:00:00Z`, ownerID).id
  run(dbPath, `INSERT INTO inventory_cost_lot_order(workspace_id,entry_id,source,source_id) VALUES (?,?,'explicit',?)`, workspace, entryID, lotID)
  run(dbPath, `INSERT INTO inventory_cost_lot_revisions(workspace_id,lot_id,revision,quantity,unit_cost_minor,currency,acquired_on,effective_on,reference,reason,evidence_file_id,attested,created_at,created_by,operation_key,request_hash,result_json) VALUES (?,?,1,?,?,'USD',?,?,'invoice','opening',NULL,1,?,?,'browser-cost-${suffix}','seed','{}')`, workspace, lotID, quantity, unitCostMinor, effectiveOn, effectiveOn, `${effectiveOn}T00:00:00Z`, ownerID)
  run(dbPath, `INSERT INTO inventory_cost_lot_sources(workspace_id,entry_id,lot_id,revision,movement_id,quantity) VALUES (?,?,?,1,?,?)`, workspace, entryID, lotID, movementID, quantity)
  return entryID
}

for (const fixture of [
  { app: 'root', options: {} },
  { app: 'generated-finance', options: {} },
  { app: 'generated-inventory', options: { capabilities: 'Core,Identity,Agent,Clients,Catalog,Transactions,Files,Finance,Inventory' } },
]) {
  test(`SSR finance and inventory reports CSV parity ${fixture.app}`, { timeout: 900_000 }, async () => {
    let backendURL
    await appFixture(fixture.app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      const ownerID = get(db, `SELECT id FROM users WHERE email=?`, owner).id
      const hasInventory = fixture.app !== 'generated-finance'
      if (hasInventory) {
        seedInventoryItem(db, workspace, ownerID, { name: '=Alpha stock', quantity: 4, unitCostMinor: 125, price: '3.00', effectiveOn: '2020-01-01', suffix: 'alpha' })
        seedInventoryItem(db, workspace, ownerID, { name: 'Zulu stock', quantity: 10, unitCostMinor: 200, price: '5.00', effectiveOn: '2020-01-01', suffix: 'zulu' })
      }
      const [context, page] = await openPage(1280, 900)
      try {
        await signIn(page, origin)
        const base = `${origin}/workspaces/${workspace}/finance/reports`

        await createAccount(page, origin, workspace, { name: 'Report bank', amount: '100.00', date: '2021-01-01' })
        const accountId = new URL(page.url()).pathname.split('/').pop()
        await go(page, `${base}?report=cash-closing&accountId=${accountId}&period=custom&start=2021-01-01&end=2021-01-02&from=1999-01-01&to=2099-12-31`)
        await wait(page, `document.body.textContent.includes('Authorized rows: 5') && document.body.textContent.includes('Cash closing')`, 'cash closing report filters missing', 20000)
        assert.equal(await page.locator('input[name="from"]').count(), 0, 'cash closing rendered ignored from filter')
        assert.equal(await page.locator('input[name="to"]').count(), 0, 'cash closing rendered ignored to filter')
        const closingScope = await page.locator('#report-scope').innerText()
        assert.match(closingScope, /2021-01-01 to 2021-01-02/)
        assert.ok(closingScope.includes(`Report bank (${accountId})`))
        assert.doesNotMatch(closingScope, /1999|2099/)
        const closingDownload = new URL(await page.getByRole('link', { name: 'Download CSV' }).getAttribute('href'), origin)
        assert.equal(closingDownload.searchParams.get('from'), null)
        assert.equal(closingDownload.searchParams.get('to'), null)
        assert.equal(closingDownload.searchParams.get('period'), 'custom')
        assert.equal(closingDownload.searchParams.get('start'), '2021-01-01')
        assert.equal(closingDownload.searchParams.get('end'), '2021-01-02')

        const supplier = await privateApi(context, origin, backendURL, workspace, '/finance/suppliers', 'POST', { name: 'Report supplier' })
        assert.equal(supplier.status, 201, supplier.text)
        const supplierId = supplier.json().id
        const categoryId = get(db, `INSERT INTO transactions_expense_categories(workspace_id,name) VALUES (?,'Report supplies') RETURNING id`, workspace).id
        const categoryKey = encodeKey('transactions_category', categoryId)
        const billIDs = []
        for (let index = 1; index <= 55; index++) {
          const day = String(((index - 1) % 28) + 1).padStart(2, '0')
          const bill = await privateApi(context, origin, backendURL, workspace, '/finance/payables', 'POST', {
            supplierId, categoryId: categoryKey, amount: `${index + 10}.25`, currency: 'USD',
            effectiveOn: `2021-01-${day}`, dueOn: `2021-02-${day}`, reason: `Report bill ${index}`, operationKey: `report-browser-bill-${index}`,
          })
          assert.equal(bill.status, 201, bill.text)
          billIDs.push(bill.json().id)
        }
        run(db, `UPDATE finance_payables SET classification='fixed',document_number='=SUM(A1)' WHERE workspace_id=? AND id=?`, workspace, billIDs[0])
        const debt = await privateApi(context, origin, backendURL, workspace, '/finance/debts', 'POST', { counterparty: 'Report lender', direction: 'owe', principal: '1650.00', currency: 'USD', startOn: '2021-01-01', reason: 'Report loan', operationKey: 'report-browser-debt' })
        assert.equal(debt.status, 201, debt.text)
        const debtId = debt.json().id
        const debtDetail = await privateApi(context, origin, backendURL, workspace, `/finance/debts/${debtId}`, 'GET')
        assert.equal(debtDetail.status, 200, debtDetail.text)
        const installment = await privateApi(context, origin, backendURL, workspace, `/finance/debts/${debtId}/installments`, 'POST', { dueOn: '2021-01-04', principal: '50.00', revision: debtDetail.json().debt.revision, operationKey: 'report-browser-installment' })
        assert.equal(installment.status, 200, installment.text)

        const debtReportURL = `${base}?report=upcoming-obligations&cutoff=2021-01-01`
        await go(page, debtReportURL)
        await wait(page, `document.body.textContent.includes('Report lender') && document.body.textContent.includes('Authorized rows: 1')`, 'upcoming debt installment report missing', 20000)
        const debtRow = page.locator('table tbody tr', { hasText: 'Report lender' })
        assert.equal(await debtRow.count(), 1)
        const debtLink = debtRow.locator('a').first()
        assert.equal(new URL(await debtLink.getAttribute('href'), origin).pathname, `/workspaces/${workspace}/finance/debts/${debtId}`)
        await debtLink.click()
        await wait(page, `document.body.textContent.includes('Back to report') && document.body.textContent.includes('Report lender')`, 'debt installment source navigation failed', 15000)
        await page.getByRole('link', { name: 'Back to report' }).first().click()
        await wait(page, `location.search.includes('report=upcoming-obligations') && document.body.textContent.includes('Report lender')`, 'debt installment report return failed', 15000)

        const supplierURL = `${base}?report=supplier-bills&from=2021-01-01&to=2021-12-31&order=effective_asc`
        await go(page, supplierURL)
        await wait(page, `document.body.textContent.includes('Authorized rows: 55') && document.body.textContent.includes('Page 1 of 2')`, 'supplier report did not show filtered rows', 20000)
        const supplierScope = await page.locator('#report-scope').innerText()
        assert.match(supplierScope, /from 2021-01-01 to 2021-12-31/)
        assert.match(supplierScope, /Order: Effective date ascending/)
        assert.doesNotMatch(supplierScope, /effective_asc/)
        assert.equal(await page.locator('input[name="from"]').inputValue(), '2021-01-01')
        assert.equal(await page.locator('input[name="to"]').inputValue(), '2021-12-31')
        const supplierHeaders = ['effectiveOn', 'dueOn', 'supplier', 'documentNumber', 'category', 'classification', 'support', 'currency', 'amount', 'outstanding', 'status', 'origin', 'sourceId', 'createdAt']
        assert.deepEqual((await page.locator('table thead th').allTextContents()).slice(0, 4), ['Effective date', 'Due date', 'Supplier', 'Document number'])
        const supplierKinds = ['date', 'date', 'text', 'text', 'text', 'text', 'text', 'text', 'number', 'number', 'text', 'text', 'identifier', 'date']
        const displayedRows = rows => rows.evaluateAll(nodes => nodes.map(row =>
          Array.from(row.cells, cell => cell.querySelector('time')?.dateTime ?? cell.querySelector('data')?.value ??
            (cell.querySelector('code') ?? cell.querySelector('div') ?? cell).textContent)))
        const pageOneRows = page.locator('table tbody tr')
        assert.equal(await pageOneRows.count(), 50)
        assert.match(await pageOneRows.first().innerText(), /Supplier bill/)
        assert.match(await pageOneRows.first().locator('time').innerText(), / UTC$/)
        const displayedFirst = await displayedRows(pageOneRows)
        const supplierDownload = await downloadFrom(page, page.getByRole('link', { name: 'Download CSV' }))
        assert.equal(supplierDownload.suggestedFilename(), 'supplier-bills.csv')
        const supplierCSVPath = await supplierDownload.path()
        assert.ok(supplierCSVPath, 'supplier CSV path missing')
        const supplierCSV = await readFile(supplierCSVPath, 'utf8')
        const supplierParsed = parseReportCSV(supplierCSV)
        assert.deepEqual(supplierParsed[0], supplierHeaders)
        assert.equal(supplierParsed.length, 56)
        assert.deepEqual(supplierParsed.slice(1, 51), expectedCSVRows(displayedFirst, supplierKinds))
        assert.equal(supplierParsed[1][3], "'=SUM(A1)")
        assert.equal(supplierParsed[1][8], '11.25')
        assert.match(supplierParsed[1][0], /^2021-01-01$/)
        assert.ok(!supplierCSV.includes("'2021-01-01"))

        await page.getByRole('link', { name: 'Next page' }).click()
        await wait(page, `location.search.includes('page=2') && document.body.textContent.includes('Page 2 of 2')`, 'second supplier report page missing', 15000)
        const pageTwoRows = page.locator('table tbody tr')
        assert.equal(await pageTwoRows.count(), 5)
        const displayedSecond = await displayedRows(pageTwoRows)
        const selectedBillID = displayedSecond[2][12]
        assert.deepEqual(supplierParsed.slice(51, 56), expectedCSVRows(displayedSecond, supplierKinds))

        await page.setViewportSize({ width: 360, height: 900 })
        for (const locale of ['es', 'en']) {
          run(db, 'UPDATE users SET locale = ? WHERE email = ?', locale, owner)
          await page.reload()
          const compare = page.getByRole('button', { name: locale === 'es' ? /^Comparar en tabla/ : /^Compare in table/ })
          await compare.waitFor()
          const localizedScope = await page.locator('#report-scope').innerText()
          assert.ok(localizedScope.includes(locale === 'es' ? 'Fecha efectiva ascendente' : 'Effective date ascending'))
          assert.doesNotMatch(localizedScope, /effective_asc/)
          const first = pageTwoRows.nth(2)
          const action = locale === 'es' ? 'Ver factura' : 'View bill'
          await first.getByRole('link', { name: `${action} #${selectedBillID}`, exact: true }).waitFor()
          await first.locator('summary').first().click()
          assert.equal(await first.locator('code').first().innerText(), selectedBillID)
          assert.ok(await page.locator('table').evaluate(table => table.parentElement.scrollWidth <= table.parentElement.clientWidth))
          await hydrated(page, '.responsive-table button')
          await compare.press('Enter')
          await page.locator('table[data-stack=false]').waitFor()
          await compare.press('Enter')
          await page.locator('table[data-stack=true]').waitFor()
        }
        const billLink = page.getByRole('link', { name: `View bill #${selectedBillID}`, exact: true })
        await billLink.click()
        await wait(page, `location.pathname.includes('/finance/payables/') && document.body.textContent.includes('Supplier bill')`, 'source bill navigation failed', 15000)
        assert.equal(new URL(page.url()).pathname, `/workspaces/${workspace}/finance/payables/${selectedBillID}`)
        const backToReport = page.getByRole('link', { name: 'Back to report' }).first()
        await backToReport.waitFor({ state: 'visible', timeout: 15000 })
        assert.equal(await backToReport.count(), 1)
        const backHref = new URL(await backToReport.getAttribute('href'), origin)
        assert.equal(backHref.pathname, `/workspaces/${workspace}/finance/reports`)
        assert.equal(backHref.searchParams.get('report'), 'supplier-bills')
        assert.equal(backHref.searchParams.get('from'), '2021-01-01')
        assert.equal(backHref.searchParams.get('to'), '2021-12-31')
        assert.equal(backHref.searchParams.get('order'), 'effective_asc')
        assert.equal(backHref.searchParams.get('page'), '2')
        await backToReport.press('Enter')
        await wait(page, `location.search.includes('page=2') && document.body.textContent.includes('Page 2 of 2') && document.querySelectorAll('table tbody tr').length === 5`, 'return to report lost filters or page', 15000)
        await billLink.waitFor()
        await page.locator('table a:focus').waitFor({ timeout: 5000 })
        assert.ok(await billLink.evaluate(link => document.activeElement === link))
        assert.equal(await page.locator('input[name="from"]').inputValue(), '2021-01-01')

        backHref.searchParams.set('source', 'missing')
        await go(page, backHref.href)
        await page.locator('#report-scope-heading:focus').waitFor({ timeout: 5000 })
        await go(page, `${base}?report=supplier-bills&from=2030-01-01&to=2030-12-31`)
        await wait(page, `document.body.textContent.includes('No authorized rows match the selected report and filters.')`, 'empty report state missing', 15000)
        assert.equal(await page.locator('table').count(), 0)
        assert.equal(await page.getByRole('button', { name: 'Columns' }).count(), 0)
        await page.setViewportSize({ width: 1280, height: 900 })
        const emptyDownload = await downloadFrom(page, page.getByRole('link', { name: 'Download CSV' }))
        const emptyCSV = await readFile(await emptyDownload.path(), 'utf8')
        const emptyParsed = parseReportCSV(emptyCSV)
        assert.equal(emptyParsed.length, 1)
        assert.deepEqual(emptyParsed[0], supplierHeaders)
        await go(page, `${base}?report=supplier-bills&from=not-a-date`)
        await wait(page, `document.body.textContent.includes('Check the dates, account and ordering filters.')`, 'invalid report filter state missing', 15000)
        assert.equal(await page.getByRole('link', { name: 'Download CSV' }).count(), 0)
        await go(page, `${base}?report=supplier-bills&exportError=unresolved`)
        await wait(page, `document.body.textContent.includes('until the report sources are resolved safely') && !document.body.textContent.includes('exceeds the 10,000-row or 10 MiB limit')`, 'unresolved export message missing or falsely limited', 15000)

        const [memberContext, memberPage] = await openPage(1280, 900)
        try {
          await signIn(memberPage, origin, member)
          await go(memberPage, `${base}?report=supplier-bills`)
          await wait(memberPage, `document.body.textContent.includes('Access limited.')`, 'denied report state missing', 15000)
          assert.equal(await memberPage.getByRole('link', { name: 'Download CSV' }).count(), 0)
          assert.doesNotMatch(await memberPage.locator('body').innerText(), /Report supplier|11\.25/)
          await assertNoOverflow(memberPage, 'denied report overflowed')
          assert.equal(await memberPage.getByRole('link', { name: 'Reports', exact: true }).count(), 0, 'restricted member saw Reports navigation')

          setGrants(db, workspace, [
            { Permission: 'workspace:read' },
            { Permission: 'payables:read' },
            { Permission: 'suppliers:read' },
            { Permission: 'currencies:read' },
            { Permission: 'expense_categories:read' },
          ])
          await go(memberPage, `${origin}/workspaces/${workspace}`)
          if (fixture.app === 'root') await memberPage.getByRole('link', { name: 'Money', exact: true }).click()
          const reportsLink = memberPage.getByRole('link', { name: 'Reports', exact: true })
          await reportsLink.waitFor({ state: 'visible', timeout: 15000 })
          assert.equal(await reportsLink.count(), 1, 'payables reader saw duplicate Reports navigation')
          await reportsLink.click()
          await wait(memberPage, `location.pathname.includes('/finance/reports') && document.body.textContent.includes('Supplier bills')`, 'payables reader could not navigate to reports', 15000)
          assert.equal(await memberPage.getByRole('link', { name: 'Payments', exact: true }).count(), 0, 'payables reader saw unauthorized Payments tab')
          await memberPage.getByRole('link', { name: 'Supplier bills', exact: true }).click()
          await wait(memberPage, `location.search.includes('report=supplier-bills') && document.body.textContent.includes('Authorized rows: 55') && document.body.textContent.includes('Report supplier')`, 'payables reader supplier bills missing', 15000)
          const payablesDownload = await downloadFrom(memberPage, memberPage.getByRole('link', { name: 'Download CSV' }))
          assert.equal(payablesDownload.suggestedFilename(), 'supplier-bills.csv')
          const payablesCSV = await readFile(await payablesDownload.path(), 'utf8')
          const payablesParsed = parseReportCSV(payablesCSV)
          assert.equal(payablesParsed.length, 56, 'payables reader CSV omitted authorized rows')
          assert.equal(payablesParsed[1][3], "'=SUM(A1)")
          assert.equal(payablesParsed[1][8], '11.25')
          await go(memberPage, `${base}?report=payments`)
          await wait(memberPage, `document.body.textContent.includes('Access limited.')`, 'payables reader payments report was not denied', 15000)
          assert.equal(await memberPage.getByRole('link', { name: 'Download CSV' }).count(), 0, 'payables reader saw payments CSV download')

          setGrants(db, workspace, [
            { Permission: 'workspace:read' },
            { Permission: 'finance_accounts:read' },
            { Permission: 'currencies:read' },
          ])
          await go(memberPage, `${origin}/workspaces/${workspace}`)
          if (fixture.app === 'root') await memberPage.getByRole('link', { name: 'Money', exact: true }).click()
          await memberPage.getByRole('link', { name: 'Reports', exact: true }).waitFor({ state: 'visible', timeout: 15000 })
          await go(memberPage, `${base}?report=supplier-bills`)
          await wait(memberPage, `document.body.textContent.includes('Access limited.')`, 'accounts reader supplier bills was not denied', 15000)
          assert.equal(await memberPage.getByRole('link', { name: 'Download CSV' }).count(), 0, 'accounts reader saw supplier bills CSV download')
          assert.equal(await memberPage.getByRole('link', { name: 'Supplier bills', exact: true }).count(), 0, 'accounts reader saw Supplier bills tab')
          assert.doesNotMatch(await memberPage.locator('body').innerText(), /Report supplier|11\.25/, 'accounts reader saw supplier bill data')
          await go(memberPage, `${origin}/workspaces/${workspace}/finance/reports/download?report=supplier-bills`)
          await wait(memberPage, `document.body.textContent.includes('The CSV export is unavailable because access changed')`, 'accounts reader export denial missing', 15000)
        } finally {
          await memberContext.close()
        }

        if (!hasInventory) {
          await go(page, base)
          await wait(page, `document.body.textContent.includes('Payments') && !document.body.textContent.includes('Current inventory')`, 'finance-only report exposed unavailable inventory tab', 15000)
          assert.equal(await page.getByRole('link', { name: 'Current inventory' }).count(), 0)
          await go(page, `${base}?report=current-inventory`)
          await wait(page, `document.body.textContent.includes('Payments') && !document.body.textContent.includes('Current inventory')`, 'finance-only inventory route was not omitted cleanly', 15000)
          assert.equal(await page.getByRole('link', { name: 'Current inventory' }).count(), 0)
          return
        }

        const inventoryURL = `${base}?report=current-inventory&order=name_asc`
        await go(page, inventoryURL)
        await wait(page, `document.body.textContent.includes('Current stock as of') && document.body.textContent.includes('not a historical date-filtered report') && document.body.textContent.includes('Authorized rows: 2')`, 'current inventory report missing current label or rows', 15000)
        assert.equal(await page.locator('input[name="from"]').count(), 0)
        assert.equal(await page.locator('input[name="to"]').count(), 0)
        const inventoryHeaders = ['entryId', 'name', 'unit', 'quantity', 'threshold', 'lowStock', 'currency', 'unitCost', 'totalCost', 'costStatus', 'price', 'priceMode', 'priceCurrency', 'priceVariant']
        const inventoryKinds = ['identifier', 'text', 'text', 'number', 'number', 'text', 'text', 'number', 'number', 'text', 'number', 'text', 'text', 'text']
        const inventoryRows = await displayedRows(page.locator('table tbody tr'))
        const inventoryDownload = await downloadFrom(page, page.getByRole('link', { name: 'Download CSV' }))
        assert.equal(inventoryDownload.suggestedFilename(), 'current-inventory.csv')
        const inventoryCSV = await readFile(await inventoryDownload.path(), 'utf8')
        const inventoryParsed = parseReportCSV(inventoryCSV)
        assert.deepEqual(inventoryParsed[0], inventoryHeaders)
        assert.deepEqual(inventoryParsed.slice(1), expectedCSVRows(inventoryRows, inventoryKinds))
        assert.equal(inventoryParsed.length, 3)
        assert.equal(inventoryParsed[1][1], "'=Alpha stock")
        assert.equal(inventoryParsed[1][7], '1.25')
        assert.equal(inventoryParsed[1][8], '5.00')
        assert.equal(inventoryParsed[1][10], '3.00')
        assert.equal(inventoryParsed[2][1], 'Zulu stock')
        assert.equal(inventoryParsed[2][8], '20.00')

        await page.locator('table tbody tr').first().locator('a').first().click()
        await wait(page, `document.body.textContent.includes('=Alpha stock')`, 'inventory source navigation failed', 15000)
        const inventoryBack = page.getByRole('link', { name: 'Back to report' }).first()
        assert.equal(new URL(await inventoryBack.getAttribute('href'), origin).searchParams.get('report'), 'current-inventory')
        await inventoryBack.click()
        await wait(page, `location.search.includes('report=current-inventory') && document.body.textContent.includes('Authorized rows: 2')`, 'inventory report return failed', 15000)
      } finally {
        await context.close()
      }
    }, true, {
      capabilities: fixture.options.capabilities,
      wrapBackend(backend) {
        backendURL = backend
        return backend
      },
    })
  })
}

for (const app of ['root', 'generated-finance']) {
  test(`SSR comparison recognized results, cash flow and return states ${app}`, { timeout: 900_000 }, async () => {
    let backendURL
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      const [context, page] = await openPage(390, 844)
      const [memberContext, memberPage] = await openPage(360, 844)
      try {
        await signIn(page, origin)
        const base = `${origin}/workspaces/${workspace}/finance`
        await createAccount(page, origin, workspace, { name: 'Comparison bank', amount: '5000.00', date: '2020-01-01' })
        const accountId = new URL(page.url()).pathname.split('/').pop()

        const categoryId = get(db, `INSERT INTO transactions_expense_categories(workspace_id,name) VALUES (?,'Comparison supplies') RETURNING id`, workspace).id
        const categoryKey = encodeKey('transactions_category', categoryId)
        const supplierResponse = await privateApi(context, origin, backendURL, workspace, '/finance/suppliers', 'POST', { name: 'Comparison supplier' })
        assert.equal(supplierResponse.status, 201, supplierResponse.text)
        const supplierId = supplierResponse.json().id
        const createBill = async (amount, effectiveOn, key, classification) => {
          const response = await privateApi(context, origin, backendURL, workspace, '/finance/payables', 'POST', { supplierId, categoryId: categoryKey, amount, currency: 'USD', effectiveOn, dueOn: '2020-01-31', reason: 'Historical bill', operationKey: key })
          assert.equal(response.status, 201, response.text)
          const billId = response.json().id
          run(db, `UPDATE finance_payables SET classification=? WHERE workspace_id=? AND id=?`, classification, workspace, Number(billId))
          return billId
        }
        const fixedBillId = await createBill('400.00', '2020-01-05', 'comparison-fixed-bill', 'fixed')
        await createBill('150.00', '2020-01-06', 'comparison-variable-bill', 'variable')
        const accountState = get(db, `SELECT a.id, a.revision, COALESCE((SELECT SUM(m.amount_minor) FROM finance_account_movements m WHERE m.workspace_id=a.workspace_id AND m.account_id=a.id),0) AS balance FROM finance_accounts a WHERE a.workspace_id=? AND a.name='Comparison bank'`, workspace)
        const payment = await privateApi(context, origin, backendURL, workspace, `/finance/payables/${fixedBillId}/payments`, 'POST', { accountId, amount: '100.00', currency: 'USD', effectiveOn: '2020-01-10', categoryId: categoryKey, methodId: 'cash', reason: 'Historical payment', operationKey: 'comparison-payment', expectedOutstandingMinor: '40000', expectedAccountBalanceMinor: String(accountState.balance), expectedAccountRevision: String(accountState.revision) })
        assert.equal(payment.status, 201, payment.text)

        await go(page, `${base}/closing?accountId=${accountId}&period=month&end=2020-01-31`)
        await wait(page, `document.body.textContent.includes('Cash closing') && document.body.textContent.includes('4900.00')`, 'closing page did not load')
        await page.getByRole('link', { name: 'Compare recognized results and cash flow' }).click()
        await wait(page, `document.body.textContent.includes('Recognized results and cash flow') && document.body.textContent.includes('Fixed expenses') && document.body.textContent.includes('400.00') && document.body.textContent.includes('150.00') && document.body.textContent.includes('550.00') && document.body.textContent.includes('100.00')`, 'comparison totals missing')
        const url = new URL(page.url())
        assert.equal(url.pathname, `/workspaces/${workspace}/finance/comparison`)
        assert.equal(url.searchParams.get('period'), 'month')
        assert.equal(url.searchParams.get('end'), '2020-01-31')
        assert.equal(url.searchParams.get('currency'), 'USD')
        assert.equal(url.searchParams.get('closingAccount'), accountId)
        const text = await page.locator('body').innerText()
        for (const label of ['Recognized results', 'Actual cash flow', 'Sales', 'Fixed expenses', 'Variable expenses', 'Other costs', 'Operating result', 'Receipts', 'Payments (outflows)', 'Net cash flow']) assert.ok(text.includes(label), `missing comparison label ${label}`)
        assert.match(text, /not a certified income statement/, 'basis disclaimer missing')
        assert.match(text, /2020-01-01.*2020-01-31/, 'inclusive period missing')
        assert.match(text, /-550\.00\s+USD/, 'operating result missing')
        assert.match(text, /-100\.00\s+USD/, 'cash outflow missing')
        assert.match(text, /-100\.00\s+USD/, 'net cash flow missing')

        for (const width of [1440, 360]) {
          await page.setViewportSize({ width, height: 844 })
          await assertNoOverflow(page, 'comparison overflows')
          if (process.env.REPORT_EVIDENCE) await page.screenshot({ path: `${process.env.REPORT_EVIDENCE}/${app}-comparison-${width}.png`, fullPage: true })
        }
        await page.locator('input[name="end"]').fill('2020-02-29')
        assert.match(await page.locator('dl').filter({ hasText: 'Operating result' }).innerText(), /Operating result.*-550\.00 USD.*Net cash flow.*-100\.00 USD/s)
        assert.match(await page.locator('p').filter({ hasText: 'Period: 2020-01-01' }).innerText(), /2020-01-31/)
        const source = page.locator('a[href="#recognized-USD-fixedExpenses-sources"]')
        await source.focus()
        await page.keyboard.press('Enter')
        await page.waitForSelector('#recognized-USD-fixedExpenses-sources:focus')
        await page.keyboard.press('Tab')
        assert.equal(await page.locator('#recognized-USD-fixedExpenses-sources a:focus').count(), 1)
        await page.locator('#recognized-USD-fixedExpenses-sources a').first().click()
        await wait(page, `document.body.textContent.includes('Supplier bill') && document.body.textContent.includes('Comparison supplier')`, 'bill source drill-down failed')
        await page.getByRole('link', { name: 'Back to comparison' }).click()
        await wait(page, `document.body.textContent.includes('Recognized results and cash flow') && document.body.textContent.includes('550.00')`, 'return to comparison from bill failed')
        assert.equal(new URL(page.url()).searchParams.get('period'), 'month')
        assert.equal(new URL(page.url()).searchParams.get('end'), '2020-01-31')
        assert.equal(new URL(page.url()).searchParams.get('currency'), 'USD')

        await page.locator('#cash-USD-payments-sources a').first().click()
        await wait(page, `document.body.textContent.includes('Comparison bank') && document.body.textContent.includes('Movements')`, 'account cash source drill-down failed')
        await page.getByRole('link', { name: 'Back to comparison' }).click()
        await wait(page, `document.body.textContent.includes('Recognized results and cash flow') && document.body.textContent.includes('100.00')`, 'return to comparison from account failed')
        assert.equal(new URL(page.url()).searchParams.get('period'), 'month')
        assert.equal(new URL(page.url()).searchParams.get('end'), '2020-01-31')
        assert.equal(new URL(page.url()).searchParams.get('currency'), 'USD')

        await page.getByRole('link', { name: 'Back to cash closing' }).click()
        await wait(page, `document.body.textContent.includes('Cash closing') && document.querySelector('select[name="period"]')?.value === 'month' && document.querySelector('input[name="end"]')?.value === '2020-01-31'`, 'return to closing lost the period')
        assert.equal(new URL(page.url()).searchParams.get('accountId'), accountId)

        await go(page, `${base}/comparison?period=month&end=2020-02-29&currency=USD`)
        await wait(page, `document.body.textContent.includes('No recognized results or cash movement for this period and currency.')`, 'empty comparison state missing')
        await go(page, `${base}/comparison?period=custom&start=2020-02-02&end=2020-02-01&currency=USD`)
        await wait(page, `document.body.textContent.includes('Check the period and dates.')`, 'invalid comparison range missing')
        await go(page, `${base}/comparison?period=month&end=2020-01-31&currency=USD`)
        await wait(page, `document.body.textContent.includes('550.00')`, 'comparison did not reload')
        await page.locator('input[name="end"]').fill('2020-01-31')
        await page.getByRole('button', { name: 'Show comparison' }).focus()
        await page.keyboard.press('Enter')
        await wait(page, `document.body.textContent.includes('550.00')`, 'keyboard comparison submission failed')
        await assertNoOverflow(page, 'comparison overflows at 390px')

        setGrants(db, workspace, [{ Permission: 'workspace:read' }, { Permission: 'finance_accounts:read' }, { Permission: 'currencies:read' }])
        await signIn(memberPage, origin, member)
        await go(memberPage, `${base}/comparison?period=month&end=2020-01-31&currency=USD`)
        await wait(memberPage, `document.body.textContent.includes('Access limited')`, 'restricted comparison state missing')
        const restrictedText = await memberPage.locator('body').innerText()
        assert.doesNotMatch(restrictedText, /550\.00|400\.00|150\.00|100\.00|Comparison supplier|Comparison bank/)
        await assertNoOverflow(memberPage, 'restricted comparison overflows')
      } finally {
        await memberContext.close()
        await context.close()
      }
    }, true, {
      wrapBackend(backend) {
        backendURL = backend
        return backend
      },
    })
  })
}

for (const app of ['root', 'generated-finance']) {
  test(`SSR overdue receivable reminder settings, status and read-only states ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = workspaceId(db)
      const now = new Date().toISOString().replace(/Z$/, '000000Z')
      const client = get(db, `INSERT INTO clients(workspace_id, created_by_user_id, display_name, email, version, created_at, updated_at) SELECT ?, id, 'Reminder client', 'reminder-client@example.com', 1, ?, ? FROM users WHERE email = ? RETURNING id`, workspace, now, now, owner).id
      run(db, `INSERT INTO client_email_verification_history(workspace_id, client_id, email, method, evidence, created_at) VALUES (?, ?, 'reminder-client@example.com', 'attestation', 'Checked identity in person', ?)`, workspace, client, now)
      run(db, `INSERT INTO client_communication_preference_events(workspace_id, client_id, purpose, channel, decision, source, policy_version, wording, address, created_at) VALUES (?, ?, 'operational', 'email', 'granted', 'Staff conversation', 'v1', 'Operational billing contact', 'reminder-client@example.com', ?)`, workspace, client, now)
      assert.ok(client > 0, 'reminder client was not seeded')
      const [context, page] = await openPage(390, 844)
      const [readerContext, readerPage] = await openPage(1280, 900)
      const [deniedContext, deniedPage] = await openPage(1280, 900)
      try {
        await signIn(page, origin)
        const newReceivablePath = `/workspaces/${workspace}/finance/receivables/new?clientId=${client}`
        await go(page, `${origin}${newReceivablePath}`)
        await page.locator('#amount').fill('25.00')
        await page.locator('#currency').fill('USD')
        await page.locator('#issue').fill('2099-01-01')
        await page.locator('#due').fill('2099-01-02')
        await page.locator('#reason').fill('Future reminder test receivable')
        await page.locator('form:has(input[name="clientId"]) button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('Receivable saved.')`, 'receivable creation failed')
        const receivablePath = new URL(page.url()).pathname

        const settingsPath = `/workspaces/${workspace}/settings/receivable-reminders`
        await go(page, `${origin}${settingsPath}`)
        await waitVisible(page, page.getByRole('heading', { name: 'Overdue receivable reminders' }))
        await assertNoOverflow(page, 'reminder settings overflow at 390px')
        await wait(page, `(() => { const b = document.querySelector('form button[type="submit"]'); return !!b && Object.keys(b).some(k => k.startsWith('__reactProps')); })()`, 'reminder settings did not hydrate', 15000)
        await page.locator('#reminder-lawful-basis').fill('Owner approved deployment lawful basis for billing operations')
        await page.locator('#reminder-body').fill('Missing required placeholders')
        await page.getByRole('button', { name: app === 'root' ? 'Review reminders' : 'Approve and enable reminders' }).click()
        assert.equal(await page.getByRole('dialog').count(), 0, 'invalid template reached review')
        const invalidAlert = page.getByRole('alert').filter({ hasText: 'Check the template placeholders' })
        await waitVisible(page, invalidAlert, 'invalid template error not shown')
        assert.ok((await invalidAlert.innerText()).includes('Check the template placeholders'), 'invalid template message missing')
        assert.equal(await page.evaluate(() => document.activeElement?.getAttribute('role')), 'alert', 'error alert was not focused')
        assert.equal(await page.locator('#reminder-body').inputValue(), 'Missing required placeholders', 'invalid draft was not preserved')
        assert.equal(await page.locator('#reminder-body').getAttribute('aria-invalid'), 'true')
        assert.equal(await page.locator('#reminder-body').getAttribute('aria-describedby'), 'reminder-body-error reminder-tokens-help')
        assert.ok(await page.locator('#reminder-body-error').isVisible())

        await page.locator('#reminder-subject').focus()
        await page.keyboard.press('Tab')
        assert.equal(await page.evaluate(() => document.activeElement?.id), 'reminder-body', 'keyboard focus did not move from subject to body')
        await page.locator('#reminder-subject').fill('Outstanding balance reminder')
        await page.locator('#reminder-body').fill('Hello {{clientName}}, outstanding {{amount}} ({{currency}}) was due {{dueDate}}.')
        if (app === 'root') {
          await page.getByRole('button', { name: 'Review reminders' }).click()
          const reminderReview = page.getByRole('dialog', { name: 'Review reminders' })
          assert.match(await reminderReview.innerText(), /09:00/)
          assert.match(await reminderReview.innerText(), /Hello {{clientName}}/)
          await page.keyboard.press('Escape')
          assert.match(await page.locator('#reminder-body').inputValue(), /Hello {{clientName}}/)
          await page.getByRole('button', { name: 'Review reminders' }).click()
          await reminderReview.getByRole('button', { name: 'Approve and enable reminders' }).click()
        } else await page.getByRole('button', { name: 'Approve and enable reminders' }).click()
        await wait(page, `document.body.textContent.includes('Approved. Automatic overdue receivable reminders are enabled.')`, 'reminder settings approval failed', 15000)
        const approvedText = await page.locator('body').innerText()
        assert.ok(approvedText.includes('Receivable reminder settings approved and eligible reminders scheduled.'), 'approval confirmation missing')
        assert.ok(approvedText.includes('Eligible receivables'), 'eligibility counts missing')
        await assertNoOverflow(page, 'approved reminder settings overflow at 390px')

        await go(page, `${origin}${receivablePath}`)
        await waitVisible(page, page.getByRole('heading', { name: 'Overdue reminder' }))
        const detailText = await page.locator('body').innerText()
        assert.ok(detailText.includes('Pending'), 'pending reminder status missing')
        await waitVisible(page, page.getByText(app === 'root' ? 'Document eligible' : 'Eligible', { exact: true }))
        await assertNoOverflow(page, 'receivable reminder detail overflow at 390px')

        const directory = 'q=Reminder&page=2'
        await go(page, `${origin}/workspaces/${workspace}/clients/${encodeKey('client', client)}?${new URLSearchParams({ list: directory })}`)
        await waitVisible(page, page.getByRole('heading', { name: 'Receivable reminders' }))
        assert.ok((await page.locator('body').innerText()).includes('Pending'), 'client context reminder status missing')
        await assertNoOverflow(page, 'client reminder context overflow at 390px')
        await page.locator('section[aria-labelledby="receivable-reminders-heading"] a').first().press('Enter')
        const clientLink = page.getByRole('link', { name: 'Reminder client', exact: true })
        await waitVisible(page, clientLink)
        if (app === 'root') {
          const review = page.getByRole('link', { name: /Review recipient and permission/ })
          assert.equal(await review.getAttribute('href'), await clientLink.getAttribute('href'))
        }
        await clientLink.press('Enter')
        await waitVisible(page, page.getByRole('heading', { name: 'Receivable reminders' }))
        assert.equal(new URL(page.url()).searchParams.get('list'), directory)

        const reader = get(db, `INSERT INTO users (email, password_hash, email_verified_at, created_at) SELECT 'reminder-reader@example.com', password_hash, email_verified_at, ? FROM users WHERE email = ? RETURNING id`, now, owner).id
        run(db, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'member', ?)`, workspace, reader, now)
        run(db, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'reminder-reader', 1, 'Reminder reader', '[]', ?)`, workspace, JSON.stringify([{ Permission: 'workspace:read' }, { Permission: 'finance_accounts:read' }, { Permission: 'clients:read' }, { Permission: 'transactions:read' }, { Permission: 'currencies:read' }]))
        run(db, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) SELECT workspace_id, id, 'reminder-reader' FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspace, reader)
        await signIn(readerPage, origin, 'reminder-reader@example.com')
        await go(readerPage, `${origin}${settingsPath}`)
        await wait(readerPage, `document.body.innerText.includes('Workspace not available')`, 'reader settings page was not denied')
        assert.equal(await readerPage.getByRole('button', { name: /^(Review reminders|Approve and enable reminders)$/ }).count(), 0, 'reader saw approval control')
        await go(readerPage, `${origin}${receivablePath}`)
        await waitVisible(readerPage, readerPage.getByRole('heading', { name: 'Overdue reminder' }))
        const readerText = await readerPage.locator('body').innerText()
        assert.ok(readerText.includes('Pending'), 'reader did not see reminder status')
        assert.equal(await readerPage.getByRole('button', { name: 'Record reconciliation' }).count(), 0, 'reader saw reconciliation control')
        assert.equal(await readerPage.locator('#reminder-reconcile-note').count(), 0, 'reader saw reconciliation form')

        const denied = get(db, `INSERT INTO users (email, password_hash, email_verified_at, created_at) SELECT 'reminder-denied@example.com', password_hash, email_verified_at, ? FROM users WHERE email = ? RETURNING id`, now, owner).id
        run(db, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'member', ?)`, workspace, denied, now)
        run(db, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'reminder-denied', 1, 'Reminder denied', '[]', ?)`, workspace, JSON.stringify([{ Permission: 'workspace:read' }]))
        run(db, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) SELECT workspace_id, id, 'reminder-denied' FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspace, denied)
        await signIn(deniedPage, origin, 'reminder-denied@example.com')
        await go(deniedPage, `${origin}${receivablePath}`)
        await wait(deniedPage, `document.body.innerText.includes('unavailable') || document.body.innerText.includes('not available') || document.body.innerText.includes('do not have permission')`, 'denied receivable page not concealed')
        assert.equal((await deniedPage.locator('body').innerText()).includes('Overdue reminder'), false, 'denied page leaked reminder content')

        const receivableID = receivablePath.split('/').pop()
        const dispatchID = get(db, `INSERT INTO client_email_dispatches(workspace_id,client_id,purpose,channel,template,source_type,source_id,source_version,request_key,recipient_address,grant_version,status,attempt_count,idempotency_key,request_hash,token_key_version,provider_message_id,last_error,created_at,updated_at,completed_at) VALUES(?,?,'operational','email','receivable-overdue-reminder','finance_receivable',?,'1',?,'reminder-client@example.com',1,'reconciliation',1,'client-email/reminder','hash',0,'','retry-window-expired',?,?,?) RETURNING id`, workspace, client, receivableID, `receivable-overdue-reminder:${receivableID}`, now, now, now).id
        run(db, `UPDATE finance_receivable_reminders SET dispatch_id=?, status='unknown', reason='reconciliation-required', attempt_count=1, updated_at=? WHERE workspace_id=? AND receivable_id=?`, dispatchID, now, workspace, receivableID)
        await go(page, `${origin}${receivablePath}`)
        await waitVisible(page, page.locator('#reminder-reconcile-note'), 'manual reconciliation form missing')
        const unknownText = await page.locator('body').innerText()
        assert.match(unknownText, /Unknown outcome/)
        assert.match(unknownText, /manual reconciliation/i)
        await page.getByRole('button', { name: 'Record reconciliation' }).click()
        const reconcileAlert = page.locator('[role="alert"][tabindex="-1"]').filter({ hasText: 'Confirm that you checked the provider' })
        await waitVisible(page, reconcileAlert)
        await page.locator('#reminder-reconcile-note').fill('Checked provider dashboard: not sent')
        await page.getByRole('button', { name: 'Record reconciliation' }).click()
        await waitVisible(page, reconcileAlert)
        assert.equal(await page.locator('#reminder-reconcile-note').inputValue(), 'Checked provider dashboard: not sent', 'reconciliation validation lost the note')
        await page.locator('#reminder-reconcile-confirm').check()
        await page.getByRole('button', { name: 'Record reconciliation' }).click()
        await waitVisible(page, page.getByText('Reconciliation recorded as not sent.'))
        await wait(page, `document.body.innerText.includes('Suppressed') && document.body.innerText.includes('Reconciled as not sent.')`, 'reconciled reminder state missing')
        const reconciled = get(db, `SELECT r.status, r.reason, r.reconciliation_note, d.status AS dispatch_status, d.last_error FROM finance_receivable_reminders r JOIN client_email_dispatches d ON d.workspace_id=r.workspace_id AND d.id=r.dispatch_id WHERE r.workspace_id=? AND r.receivable_id=?`, workspace, receivableID)
        assert.equal(reconciled.status, 'suppressed')
        assert.equal(reconciled.reason, 'reconciled-not-sent')
        assert.equal(reconciled.reconciliation_note, 'Checked provider dashboard: not sent')
        assert.equal(reconciled.dispatch_status, 'canceled')
        assert.equal(reconciled.last_error, 'reconciled-not-sent')
      } finally {
        await context.close()
        await readerContext.close()
        await deniedContext.close()
      }
    })
  })
}
