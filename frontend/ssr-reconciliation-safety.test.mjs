import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'
import { DatabaseSync } from 'node:sqlite'
import { appFixture, assertNoOverflow, go, member, openPage, owner, setupHarness, signIn, teardownHarness, wait, waitVisible } from './ssr-regression-harness.mjs'

before(setupHarness)
after(teardownHarness)

test('Stripe legacy evidence review', { timeout: 180_000 }, async () => {
  await appFixture('root', false, async (origin, dbPath) => {
    const db = new DatabaseSync(dbPath)
    let workspace, user, client
    try {
      workspace = db.prepare('SELECT workspace_id FROM workspace_members wm JOIN users u ON u.id=wm.user_id WHERE u.email=?').get(owner).workspace_id
      user = db.prepare('SELECT id FROM users WHERE email=?').get(owner).id
      client = db.prepare("INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES(?,?,'Safety client',1,'2020','2020') RETURNING id").get(workspace, user).id
    } finally { db.close() }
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
      const detail = page.url().split('?')[0]
      const recordReceipt = page.getByRole('link', { name: 'Record receipt', exact: true })
      await waitVisible(page, recordReceipt, 'receipt action unavailable')
      assert.equal(await recordReceipt.count(), 1)
      const fixture = new DatabaseSync(dbPath)
      try {
        const receivable = fixture.prepare('SELECT id FROM finance_receivables WHERE workspace_id=? ORDER BY id DESC LIMIT 1').get(workspace).id
        fixture.prepare("INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES(?,?,1000,'USD','2021-01-01','stripe','acct_synthetic','test','payment_intent','pi_safety','Historical','legacy-safety','hash',?,'2021')").run(workspace, receivable, user)
      } finally { fixture.close() }
      await go(page, detail)
      assert.match(await page.locator('body').innerText(), /Reconciliation required/)
      assert.match(await page.locator('body').innerText(), /Reconciliation is required before the outstanding balance/)
      assert.equal(await page.getByRole('link', { name: 'Record receipt', exact: true }).count(), 0)
      assert.equal(await page.getByRole('button', { name: 'Review correction' }).count(), 0)
      await go(page, `${detail}?receipt=select`)
      assert.match(await page.locator('body').innerText(), /Reconciliation is required before receipts/)
      await go(page, detail)
      const [deniedContext, deniedPage] = await openPage(390, 844)
      try {
        await signIn(deniedPage, origin, member)
        await go(deniedPage, detail)
        assert.equal(await deniedPage.getByText('pi_safety').count(), 0)
        assert.equal(await deniedPage.getByText('Review evidence').count(), 0)
      } finally { await deniedContext.close() }
      const review = page.getByText('Review evidence', { exact: true })
      await review.focus()
      await review.press('Enter')
      await assertNoOverflow(page, 'held review overflows at 390px')
      await page.setViewportSize({ width: 1280, height: 900 })
      await assertNoOverflow(page, 'held review overflows at 1280px')
      await page.setViewportSize({ width: 390, height: 844 })
      await page.getByLabel('Evidence amount (USD)').fill('9.99')
      await page.locator('input[name="evidenceReference"]').fill('Statement')
      await page.locator('input[name="reason"]').fill('Reviewed')
      await page.locator('input[name="attested"]').check()
      await page.getByRole('button', { name: 'Preview review' }).focus()
      await page.getByRole('button', { name: 'Preview review' }).press('Enter')
      await wait(page, `document.body.innerText.includes('Original collection')`, 'evidence preview missing')
      await page.getByRole('button', { name: 'Confirm evidence review' }).click()
      await wait(page, `/hold remains/i.test(document.body.innerText)`, 'hold remains message missing')
      assert.equal(await page.locator('input[name="amount"]').inputValue(), '9.99')
      await page.locator('input[name="amount"]').fill('10.00')
      await page.getByRole('button', { name: 'Preview review' }).click()
      await page.getByRole('button', { name: 'Confirm evidence review' }).click()
      await wait(page, `document.body.textContent.includes('Collection evidence reviewed.')`, 'review confirmation missing')
      assert.doesNotMatch(await page.locator('body').innerText(), /Reconciliation required/)
      assert.equal(await page.getByRole('link', { name: 'Record receipt', exact: true }).count(), 1)
    } finally { await context.close() }
  }, true)
})
