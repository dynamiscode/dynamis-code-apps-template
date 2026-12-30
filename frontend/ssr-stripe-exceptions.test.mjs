import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'
import { DatabaseSync } from 'node:sqlite'
import { appFixture, assertNoOverflow, go, member, openPage, owner, setupHarness, signIn, teardownHarness, wait } from './ssr-regression-harness.mjs'

before(setupHarness)
after(teardownHarness)

async function waitForEnhancement(probe, ready, timeout = 15000) {
  const deadline = performance.now() + timeout
  do {
    await probe()
    try {
      await ready.waitFor({ state: 'visible', timeout: 250 })
      return
    } catch (error) {
      if (error.name !== 'TimeoutError' || performance.now() >= deadline) throw error
    }
  } while (true)
}

async function waitForInteractiveShell(page) {
  const shortcuts = page.getByRole('dialog', { name: 'Keyboard shortcuts' })
  await page.evaluate(() => { if (document.activeElement instanceof HTMLElement) document.activeElement.blur() })
  await waitForEnhancement(() => page.keyboard.press('?'), shortcuts, 60000)
  await page.keyboard.press('Escape')
  await shortcuts.waitFor({ state: 'hidden' })
}

for (const app of ['root', 'generated-finance']) test(`mobile exception defer and confirmed match ${app}`, { timeout: 900_000 }, async () => {
  await appFixture(app, false, async (origin, dbPath) => {
    const db = new DatabaseSync(dbPath)
    db.exec('PRAGMA busy_timeout = 5000')
    const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id=wm.user_id WHERE u.email=?`).get(owner).id
    const now = new Date().toISOString()
    const client = db.prepare(`INSERT INTO clients(workspace_id,display_name,version,created_at,updated_at) VALUES(?, 'Exception client', 1, ?, ?) RETURNING id`).get(workspace, now, now).id
    const user = db.prepare(`SELECT id FROM users WHERE email=?`).get(owner).id
    const seed = db.prepare(`INSERT INTO finance_receivables(workspace_id,client_id,amount_minor,currency,issue_on,created_by,created_at) VALUES(?,?,10000,'USD','2020-01-01',?,?) RETURNING id`)
    const revision = db.prepare(`INSERT INTO finance_receivable_revisions(workspace_id,receivable_id,revision,amount_minor,currency,issue_on,due_on,canceled,reason,operation_key,created_by,created_at) VALUES(?,?,1,10000,'USD','2020-01-01','',FALSE,'Historical',?,?,?)`)
    let heldReceivable
    for (let i = 0; i < 51; i++) {
      heldReceivable = seed.get(workspace, client, user, now).id
      revision.run(workspace, heldReceivable, `draft-seed-${i}`, user, now)
    }
    db.prepare(`INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES(?,?,1000,'USD','2021-01-01','stripe','acct_synthetic','test','payment_intent','pi_held','Historical','held-key','legacy',?,'2021')`).run(workspace, heldReceivable, user)
    const [context, page] = await openPage(390, 844)
    try {
      await signIn(page, origin)
      await go(page, `${origin}/workspaces/${workspace}/finance/receivables/new?clientId=${client}`)
      await page.locator('#amount').fill('100.00')
      await page.locator('#currency').fill('USD')
      await page.locator('#issue').fill('2020-01-01')
      await page.locator('#reason').fill('Historical')
      await page.locator('form:has(input[name="clientId"]) button[type="submit"]').click()
      await wait(page, `document.body.textContent.includes('Receivable saved.')`, 'receivable creation failed')
      const receivable = db.prepare(`SELECT id FROM finance_receivables WHERE workspace_id=? ORDER BY id DESC LIMIT 1`).get(workspace).id
      for (const [event, object, amount] of [['evt_missing', 'pi_missing', null], ['evt_pending', 'pi_pending', 1000], ['evt_held', 'pi_held', 1000]]) {
        db.prepare(`INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES(?,'acct_synthetic','test',?,'payment_intent.succeeded','payment_intent',?,'2021-01-01T00:00:00Z','2021',?,'usd','succeeded')`).run(workspace, event, object, amount)
        db.prepare(`INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,provider_status,reconciliation_status,original_event_id,latest_event_id,created_at,updated_at) VALUES(?,'acct_synthetic','test','payment_intent',?,1000,'usd','succeeded','unknown',?,?,'2021','2021')`).run(workspace, object, event, event)
      }
      db.prepare(`INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES(?,'acct_synthetic','test','evt_unresolved','charge.updated','charge','ch_unresolved_private','2021-01-01T00:00:00Z','2021',76543,'usd','succeeded')`).run(workspace)
      db.prepare(`INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,provider_status,reconciliation_status,original_event_id,latest_event_id,review_note,created_at,updated_at) VALUES(?,'acct_synthetic','test','event','evt_unresolved',76543,'usd','succeeded','unknown','evt_unresolved','evt_unresolved','private unresolved note','2021','2021')`).run(workspace)
      const queue = `${origin}/workspaces/${workspace}/settings/stripe`
      db.prepare(`UPDATE workspace_roles SET grants='[{"Permission":"workspace:read"},{"Permission":"finance_accounts:read"},{"Permission":"finance_accounts:update"},{"Permission":"clients:read","Conditions":["created_by_current_member"]}]' WHERE workspace_id=? AND id='browser-member'`).run(workspace)
      const [restrictedContext, restrictedPage] = await openPage(390, 844)
      try {
        await signIn(restrictedPage, origin, member)
        await go(restrictedPage, queue)
        const restricted = await restrictedPage.content()
        assert.doesNotMatch(restricted, /Some provider records could not be resolved|Provide evidence|ch_unresolved_private|evt_unresolved|private unresolved note|76543|pi_held/)
      } finally {
        await restrictedContext.close()
      }
      await go(page, queue)
      await waitForInteractiveShell(page)
      await assertNoOverflow(page, 'exception queue overflows mobile')
      const body = await page.locator('body').innerText()
      assert.match(body, /Some provider records could not be resolved\./)
      assert.doesNotMatch(await page.content(), /ch_unresolved_private|evt_unresolved|private unresolved note|76543/)
      assert.match(body, /pi_missing/, body)
      await page.locator('#evidence-account').fill('acct_synthetic')
      await page.locator('#evidence-environment').selectOption('test')
      await page.locator('#evidence-type').fill('charge')
      await page.locator('#evidence-object').fill('re_wrong')
      await page.locator('#evidence-event').fill('evt_wrong')
      await page.locator('#evidence-payment').fill('pi_wrong')
      await page.locator('#evidence-reference').fill('independent evidence')
      await page.locator('#evidence-reason').fill('operator verification')
      const evidenceOperationKey = await page.locator('form:has(#evidence-account) input[name="operationKey"]').inputValue()
      await page.getByRole('button', { name: 'Review evidence' }).click()
      await page.getByText('Review the evidence before confirming. This does not record a financial settlement.').waitFor()
      assert.doesNotMatch(page.url(), /re_wrong|evt_wrong|pi_wrong|independent/)
      await page.getByLabel('I attest that I independently verified this evidence.').check()
      await page.getByRole('button', { name: 'Confirm evidence' }).click()
      await page.getByText('The evidence could not be accepted.').waitFor()
      await page.getByRole('button', { name: 'Edit evidence' }).click()
      assert.equal(await page.locator('#evidence-objectId').inputValue(), 're_wrong')
      assert.equal(await page.locator('#evidence-evidenceReference').inputValue(), 'independent evidence')
      assert.equal(await page.locator('input[name="operationKey"]').inputValue(), evidenceOperationKey)
      await page.locator('#evidence-objectId').fill('ch_unresolved_private')
      await page.locator('#evidence-eventId').fill('evt_unresolved')
      await page.locator('#evidence-paymentIntentId').fill('pi_held')
      await page.getByRole('button', { name: 'Review evidence' }).click()
      await page.getByLabel('I attest that I independently verified this evidence.').check()
      await page.getByRole('button', { name: 'Confirm evidence' }).click()
      await page.getByText('Evidence recorded. This does not record a financial settlement.').waitFor()
      await go(page, queue)
      await waitForInteractiveShell(page)
      assert.equal(await page.getByText('Some provider records could not be resolved.').count(), 0)
      const missing = page.locator('li').filter({ hasText: 'pi_missing' })
      await missing.getByText('The received amount is unavailable; this record cannot be matched.').waitFor()
      assert.equal(await missing.getByRole('link', { name: 'Match to a receivable' }).count(), 0)
      const held = page.locator('li').filter({ hasText: 'pi_held' })
      await held.getByText(/already linked and needs reconciliation/i).waitFor()
      assert.equal(await held.getByRole('link', { name: 'View linked receivable' }).getAttribute('href'), `/workspaces/${workspace}/finance/receivables/${heldReceivable}`)
      assert.equal(await held.getByRole('link', { name: 'Match to a receivable' }).count(), 0)
      const pending = page.locator('li').filter({ hasText: 'pi_pending' })
      const match = pending.getByRole('link', { name: 'Match to a receivable' })
      await match.focus()
      await page.keyboard.press('Enter')
      await page.getByRole('link', { name: 'Defer and return to the queue' }).click()
      assert.equal(db.prepare(`SELECT COUNT(*) AS n FROM finance_provider_collections WHERE workspace_id=? AND provider_reference='pi_pending'`).get(workspace).n, 0)
      await page.locator('li').filter({ hasText: 'pi_pending' }).getByRole('link', { name: 'Match to a receivable' }).click()
      await wait(page, `!!document.querySelector('#match-receivable option[value="${receivable}"]')`, 'receivable match form did not load', 30000)
      await page.locator('#match-receivable').selectOption(String(receivable))
      await wait(page, `document.querySelector('#match-receivable')?.value === ${JSON.stringify('52')} || document.querySelector('#match-receivable')?.value === ${JSON.stringify(String(receivable))}`, 'receivable selection did not register')
      assert.equal(await page.locator('#match-receivable').inputValue(), String(receivable), 'receivable selection not retained before pagination')
      await page.locator('#match-amount').fill('0')
      assert.equal(await page.locator('#match-receivable').inputValue(), String(receivable), 'receivable selection lost after amount edit')
      await page.locator('#match-date').fill('2021-01-01')
      await page.locator('#match-reason').fill('Historical')
      const operationKey = await page.locator('input[name="operationKey"]').inputValue()
      await page.getByRole('button', { name: 'Next' }).focus()
      await page.keyboard.press('Enter')
      await page.getByText('Page 2', { exact: true }).waitFor({ state: 'visible' })
      assert.equal(await page.locator('#match-receivable').inputValue(), String(receivable))
      assert.equal(await page.locator('#match-amount').inputValue(), '0')
      assert.equal(await page.locator('#match-date').inputValue(), '2021-01-01')
      assert.equal(await page.locator('#match-reason').inputValue(), 'Historical')
      assert.equal(await page.locator('input[name="operationKey"]').inputValue(), operationKey)
      assert.doesNotMatch(page.url(), /Historical|operationKey|receivableId|amount=/)
      await page.getByRole('button', { name: 'Previous' }).click()
      await page.getByText('Page 1', { exact: true }).waitFor({ state: 'visible' })
      assert.equal(await page.locator('#match-receivable').inputValue(), String(receivable))
      await wait(page, `!document.querySelector('#match-amount')?.closest('form')?.querySelector('button[type="submit"]')?.disabled`, 'receivable page still loading')
      await page.locator('#match-amount').press('Enter')
      await page.getByRole('heading', { name: 'Received Stripe record' }).waitFor()
      assert.equal(db.prepare(`SELECT COUNT(*) AS n FROM finance_provider_collections WHERE workspace_id=? AND provider_reference='pi_pending'`).get(workspace).n, 0)
      await page.getByRole('button', { name: 'Confirm match' }).click()
      await page.getByText('The match was not accepted. Check the details and permissions, then review again.').waitFor({ state: 'visible' })
      await page.getByRole('button', { name: 'Back to review' }).focus()
      await page.keyboard.press('Enter')
      assert.equal(await page.locator('#match-receivable').inputValue(), String(receivable))
      assert.equal(await page.locator('#match-amount').inputValue(), '0')
      assert.equal(await page.locator('#match-date').inputValue(), '2021-01-01')
      assert.equal(await page.locator('#match-reason').inputValue(), 'Historical')
      assert.equal(await page.locator('input[name="operationKey"]').inputValue(), operationKey)
      await page.locator('#match-amount').fill('10.00')
      await page.getByRole('button', { name: 'Review match' }).click()
      await page.getByRole('button', { name: 'Confirm match' }).click()
      await wait(page, `!document.body.textContent.includes('pi_pending')`, 'resolved item remained in queue')
      const collection = db.prepare(`SELECT receivable_id,amount_minor FROM finance_provider_collections WHERE workspace_id=? AND provider_reference='pi_pending'`).get(workspace)
      assert.equal(collection.receivable_id, receivable)
      assert.equal(collection.amount_minor, 1000)
      assert.equal(db.prepare(`SELECT COUNT(*) AS n FROM finance_provider_collections WHERE workspace_id=? AND provider_reference='pi_missing'`).get(workspace).n, 0)
    } finally {
      await context.close()
      db.close()
    }
  }, true, { env: { ENCRYPTION_KEY: 'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=', STRIPE_INTAKE_ENABLED: '1' } })
})
