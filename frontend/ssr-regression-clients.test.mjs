import { waitForSignIn } from './browser-smoke.mjs'
import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { mkdir } from 'node:fs/promises'
import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'
import { after, before, test } from 'node:test'
import {
  appFixture,
  assertNoOverflow,
  contextPage,
  go,
  member,
  owner,
  password,
  run,
  seedBinary,
  setupHarness,
  signIn,
  state,
  teardownHarness,
  wait,
  waitHydrated,
  waitVisible,
} from './ssr-regression-harness.mjs'
import { encodeKey } from './ssr-regression-ids.mjs'

function timestampWithNanoseconds(date) {
  return date.toISOString().replace(/\.(\d{3})Z$/, '.$1000000Z')
}

function withDb(path, action) {
  const db = new DatabaseSync(path)
  try {
    db.exec('PRAGMA busy_timeout = 5000')
    return action(db)
  } finally {
    db.close()
  }
}

function insertId(db, sql, ...params) {
  const row = db.prepare(sql).get(...params)
  assert.ok(row && typeof row.id === 'number', `insert did not return id: ${sql}`)
  return row.id
}

function runSql(db, sql, ...params) {
  db.prepare(sql).run(...params)
}

async function openTab(origin, email, options = {}) {
  const { width = 375, height = 812, restrictToOrigin = true } = options
  const [context, page] = await contextPage(width, height)
  try {
    if (restrictToOrigin) {
      await page.route('**/*', async route => {
        if (route.request().url().startsWith(`${origin}/`)) return route.continue()
        return route.abort()
      })
    }
    await signIn(page, origin, email)
    return [context, page]
  } catch (error) {
    await context.close()
    throw error
  }
}

async function bodyText(page) {
  return page.locator('body').innerText()
}

before(async () => {
  await setupHarness()
})

after(async () => {
  await teardownHarness()
})

test('engagement draft survives session expiry without replaying creation', { timeout: 900_000 }, async () => {
  const app = process.env.DCS435_APP || 'root'
  await appFixture(app, false, async (origin, dbPath) => {
    const workspace = run(seedBinary, [dbPath, 'workspace']).trim()
    const now = new Date().toISOString()
    withDb(dbPath, db => {
      const grants = ['workspace:read', 'clients:read', 'engagements:read', 'engagements:create', 'engagement_stages:read']
      runSql(db, "UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'", JSON.stringify(grants.map(Permission => ({ Permission }))), workspace)
      runSql(db, "INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Open', 'open', 1)", workspace)
      runSql(db, "INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at, created_by_user_id) VALUES (?, 'Known client', 1, ?, ?, (SELECT id FROM users WHERE email = ?))", workspace, now, now, owner)
    })
    const [context, page] = await openTab(origin, owner)
    try {
      const home = `${origin}/workspaces/${workspace}/engagements`
      const path = `/workspaces/${workspace}/engagements/new?q=Known&page=1`
      await go(page, origin + path + '&unknown=drop')
      const name = page.locator('#engagement-name')
      await name.fill('Recovered work')
      await page.getByText('Advanced', { exact: true }).click()
      await page.locator('#engagement-notes').fill('Private notes')
      const create = page.getByRole('button', { name: 'Create engagement' })
      async function resumeAs(email) {
        if (app !== 'root') {
          await page.locator('#engagement-stage').click()
          await page.getByRole('option', { name: 'Open', exact: true }).click()
        }
        await page.locator('#engagement-client').click()
        await page.getByRole('option', { name: 'Known client' }).click()
        await expireAndLogin(email, create)
      }
      async function expireAndLogin(email, submit) {
        await context.clearCookies({ name: 'session' })
        await submit.click()
        await page.waitForURL(url => url.pathname === '/login').catch(async error => {
          assert.fail(`${error.message} ${await page.getByRole('alert').allTextContents()}`)
        })
        assert.equal(new URL(page.url()).searchParams.get('return_to'), path)
        await waitForSignIn(page)
        await page.locator('#email').fill(email)
        await page.locator('#password').fill(password)
        await page.locator('form:has(#email) button[type="submit"]').click()
        await page.waitForURL(origin + path)
        await page.getByRole('button', { name: 'Cancel' }).first().waitFor()
      }
      await resumeAs(member)
      assert.equal(await name.inputValue(), '')
      await name.fill('Member work')
      await resumeAs(owner)
      await waitVisible(page, page.getByText(/Draft restored/))
      assert.equal(await name.inputValue(), 'Recovered work')
      assert.equal(await page.locator('#engagement-notes').inputValue(), 'Private notes')
      if (app === 'root') {
        await page.locator('#engagement-client').click()
        await waitVisible(page, page.getByRole('option', { name: 'Known client' }))
      }
      await page.getByRole('button', { name: 'New client' }).press('Enter')
      const child = page.locator(app === 'root' ? 'input[name="display_name"]' : '#engagement-quick-client')
      await child.fill('Replacement')
      const createClient = page.getByRole('button', { name: 'Create client', exact: true })
      await expireAndLogin(owner, createClient)
      await waitVisible(page, child)
      assert.equal(await child.inputValue(), 'Replacement')
      await createClient.click()
      await child.waitFor({ state: 'hidden' })
      await page.reload()
      await waitVisible(page, page.getByText(/Draft restored/))
      assert.equal(await child.isVisible(), false)
      assert.equal(await name.inputValue(), 'Recovered work')
      const count = () => withDb(dbPath, db => db.prepare("SELECT count(*) AS n FROM engagements WHERE workspace_id = ? AND name = 'Recovered work'").get(workspace).n)
      assert.equal(count(), 0)
      await create.click()
      await page.waitForURL(home)
      assert.equal(count(), 1)
      assert.equal(withDb(dbPath, db => db.prepare("SELECT c.display_name FROM engagements e JOIN clients c ON c.id = e.client_id WHERE e.workspace_id = ? AND e.name = 'Recovered work'").get(workspace)?.display_name), 'Replacement')
      await go(page, origin + path)
      assert.equal(await name.inputValue(), '')
      await name.fill('Another draft')
      await resumeAs(member)
      await waitVisible(page, page.getByText(/Draft restored/))
      assert.equal(await name.inputValue(), 'Member work')
      await page.getByRole('button', { name: 'Cancel' }).click()
      await page.getByText('Discard changes', { exact: true }).click()
      await page.waitForURL(home)
      await go(page, origin + path)
      assert.equal(await name.inputValue(), '')
      const actor = withDb(dbPath, db => db.prepare('SELECT id FROM users WHERE email = ?').get(member).id)
      const bareKey = `engagement-draft:${actor}:/workspaces/${workspace}/engagements/new`
      await page.evaluate(key => sessionStorage.setItem(key, JSON.stringify({ name: 'Bare draft', notes: '', clientId: '', stageId: '' })), bareKey)
      await go(page, `${home}/new?q=${encodeURIComponent('🌱'.repeat(175))}`)
      assert.equal(await name.inputValue(), '')
    } finally {
      await context.close()
    }
  }, true)
})

test('engagement draft works without client creation or engagement read access', { timeout: 900_000 }, async () => {
  const app = process.env.DCS435_APP || 'root'
  await appFixture(app, false, async (origin, dbPath) => {
    const workspace = withDb(dbPath, db => {
      const id = db.prepare('SELECT workspace_id FROM workspace_members JOIN users ON users.id = user_id WHERE email = ?').get(member).workspace_id
      runSql(db, `UPDATE workspace_roles SET grants = '[{"Permission":"workspace:read"},{"Permission":"clients:read"},{"Permission":"engagement_stages:read"},{"Permission":"engagements:create"}]' WHERE workspace_id = ? AND id = 'browser-member'`, id)
      runSql(db, "INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Open', 'open', 1)", id)
      return id
    })
    const [context, page] = await openTab(origin, member)
    try {
      const home = `${origin}/workspaces/${workspace}`
      const create = `${home}/engagements/new`
      const picker = page.locator('#engagement-client')
      await go(page, create)
      const breadcrumb = page.getByRole('navigation', { name: 'Breadcrumb' })
      await waitVisible(page, breadcrumb.getByText('Engagements', { exact: true }))
      assert.equal(await breadcrumb.getByRole('link', { name: 'Engagements' }).count(), 0)
      if (app === 'root') await picker.click()
      await waitVisible(page, page.getByText('No clients are available. Ask a workspace administrator to add a client.'))
      assert.equal(await page.getByText('New client', { exact: true }).count(), 0)
      await page.keyboard.press('Escape')
      await page.getByRole('button', { name: 'Cancel' }).click()
      await page.waitForURL(home)

      const now = new Date().toISOString()
      const client = withDb(dbPath, db => insertId(db, "INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at, created_by_user_id) VALUES (?, 'Existing client', 1, ?, ?, (SELECT id FROM users WHERE email = ?)) RETURNING id", workspace, now, now, owner))
      await go(page, create)
      await page.locator('#engagement-name').fill('Restricted work')
      await picker.click()
      await waitVisible(page, page.getByRole('option', { name: 'Existing client' }))
      assert.equal(await page.getByText('New client', { exact: true }).count(), 0)
      await page.getByRole('option', { name: 'Existing client' }).click()
      if (app !== 'root') {
        await page.locator('#engagement-stage').click()
        await page.getByRole('option', { name: 'Open', exact: true }).click()
      }
      await page.getByRole('button', { name: 'Create engagement' }).click()
      await page.waitForURL(home)
      assert.equal(withDb(dbPath, db => db.prepare("SELECT client_id FROM engagements WHERE workspace_id = ? AND name = 'Restricted work'").get(workspace)?.client_id), client)
    } finally {
      await context.close()
    }
  }, true)
})

function seedEngagementList(dbPath) {
  return withDb(dbPath, db => {
    const { id, user } = db.prepare('SELECT workspace_id AS id, wm.user_id AS user FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?').get(owner)
    const stage = insertId(db, "INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Open', 'open', 1) RETURNING id", id)
    const at = new Date().toISOString()
    const client = insertId(db, "INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Existing client', 1, ?, ?) RETURNING id", id, user, at, at)
    runSql(db, "INSERT INTO engagements (workspace_id, client_id, stage_id, name, notes) VALUES (?, ?, ?, 'Existing work', '')", id, client, stage)
    return id
  })
}

test('engagement draft returns to its filtered list panel once after login', { timeout: 900_000 }, async () => {
  const app = process.env.DCS435_APP || 'root'
  await appFixture(app, false, async (origin, dbPath) => {
    const workspace = seedEngagementList(dbPath)
    const [context, page] = await openTab(origin, owner, { width: 1280 })
    try {
      const path = `/workspaces/${workspace}/engagements?q=Existing&sort=name&direction=desc`
      await go(page, origin + path + '&unknown=drop')
      await waitHydrated(page)
      const name = page.locator('#engagement-name')
      async function expireAndReturn(action) {
        await context.clearCookies({ name: 'session' })
        await action.click()
        await signInAndReturn()
        await name.waitFor()
      }
      async function signInAndReturn() {
        await page.waitForURL(url => url.pathname === '/login')
        assert.equal(new URL(page.url()).searchParams.get('return_to'), path)
        await waitForSignIn(page)
        await page.locator('#email').fill(owner)
        await page.locator('#password').fill(password)
        await page.locator('form:has(#email) button[type="submit"]').click()
        await page.waitForURL(origin + path)
      }
      const open = page.getByRole('link', { name: 'Create engagement' }).first()
      await expireAndReturn(open)
      await name.fill('Panel draft')
      if (app === 'root') await page.locator('#engagement-client').click()
      await page.getByRole('button', { name: 'New client' }).press('Enter')
      const child = page.locator(app === 'root' ? 'input[name="display_name"]' : '#engagement-quick-client')
      await child.fill('Panel client')
      await expireAndReturn(page.getByRole('button', { name: 'Create client', exact: true }))
      await child.waitFor()
      assert.equal(await child.inputValue(), 'Panel client')
      assert.equal(await name.inputValue(), 'Panel draft')
      await page.reload()
      await waitHydrated(page)
      assert.equal(await name.count(), 0)
      await go(page, `${origin}/workspaces/${workspace}/engagements/new`)
      await waitHydrated(page)
      assert.equal(await name.inputValue(), '')
      await page.evaluate(path => sessionStorage.setItem('engagement-panel-return', `engagement-draft:999999:${path}`), path)
      await go(page, origin + path)
      await waitHydrated(page)
      await page.waitForFunction(() => !sessionStorage.getItem('engagement-panel-return'))
      assert.equal(await name.count(), 0)
      await open.click()
      await child.waitFor()
      assert.equal(await name.inputValue(), 'Panel draft')

      await page.reload()
      await waitHydrated(page)
      await page.evaluate(() => {
        const write = Storage.prototype.setItem
        Storage.prototype.setItem = function (key, value) {
          if (key === 'engagement-panel-return') throw new DOMException('Storage unavailable', 'QuotaExceededError')
          write.call(this, key, value)
        }
      })
      await context.clearCookies({ name: 'session' })
      await open.click()
      await page.getByRole('dialog').getByRole('link', { name: 'Sign in' }).click()
      await signInAndReturn()
      await waitHydrated(page)
      assert.equal(await page.getByRole('dialog').count(), 0)
      await open.click()
      await child.waitFor()
      assert.equal(await name.inputValue(), 'Panel draft')
      assert.equal(await child.inputValue(), 'Panel client')
    } finally {
      await context.close()
    }
  }, true)
})

test('engagement draft survives panel dismissal until discarded', { timeout: 900_000 }, async () => {
  const app = process.env.DCS435_APP || 'root'
  const inline = app !== 'root'
  await appFixture(app, false, async (origin, dbPath) => {
    const workspace = seedEngagementList(dbPath)
    const [context, page] = await openTab(origin, owner, { width: 1280 })
    try {
      await go(page, `${origin}/workspaces/${workspace}/engagements/new`)
      const parent = page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Engagements' })
      assert.equal(await parent.getAttribute('href'), `/workspaces/${workspace}/engagements`)
      await go(page, `${origin}/workspaces/${workspace}/engagements?q=Draft`)
      const list = page.url()
      await page.getByRole('link', { name: 'Clear filters' }).first().press('Enter')
      await page.waitForURL(url => !url.searchParams.has('q'))
      await waitHydrated(page)
      const existing = page.getByRole('link', { name: 'Existing work' })
      await waitVisible(page, existing)
      await page.getByRole('link', { name: 'Create engagement' }).first().click()
      const name = page.locator('#engagement-name')
      await name.fill('Draft')
      const client = page.locator(inline ? '#engagement-quick-client' : 'input[name="display_name"]')
      async function startClient() {
        if (!inline) await page.locator('#engagement-client').click()
        await page.getByRole('button', { name: 'New client' }).press('Enter')
        await client.fill('Draft client')
      }
      await startClient()
      const both = 'Discard the client and engagement drafts?'
      const engagementOnly = 'Discard the engagement draft?'
      const confirmation = title => page.getByRole('alertdialog', { name: title, exact: true })
      await page.evaluate(() => history.back())
      await page.locator('button:focus').filter({ hasText: 'Keep editing' }).waitFor({ timeout: 5000 })
      assert.ok(await confirmation(both).isVisible())
      await page.keyboard.press('Enter')
      await page.locator(inline ? '#engagement-name:focus' : 'input[name="display_name"]:focus').waitFor({ timeout: 4000 })
      assert.equal(await client.inputValue(), 'Draft client')
      if (!inline) {
        await page.keyboard.press('Escape')
        await confirmation('Discard the client draft?').getByText('Discard changes').click()
        await client.waitFor({ state: 'hidden' })
      }
      assert.equal(await name.inputValue(), 'Draft')
      assert.ok(await page.evaluate(() => !window.dispatchEvent(new Event('beforeunload', { cancelable: true }))))
      for (const dismiss of [
        () => page.getByRole('button', { name: 'Cancel' }).click(),
        () => page.keyboard.press('Escape'),
        () => page.getByRole('button', { name: 'Close', exact: true }).click(),
        () => page.mouse.click(10, 200),
      ]) {
        await dismiss()
        await confirmation(inline ? both : engagementOnly).getByText('Keep editing').click({ timeout: 4000 })
        assert.equal(await name.inputValue(), 'Draft')
        await page.locator('#engagement-name:focus').waitFor({ timeout: 4000 })
      }
      async function discardOnBack(title) {
        await page.evaluate(() => history.back())
        await confirmation(title).getByText('Discard changes').click()
        await name.waitFor({ state: 'hidden' })
        await page.waitForURL(list, { timeout: 5000 })
        await existing.waitFor({ state: 'hidden' })
      }
      await discardOnBack(inline ? both : engagementOnly)
      if (!inline) {
        await page.getByRole('link', { name: 'Clear filters' }).first().press('Enter')
        await waitVisible(page, existing)
        await page.getByRole('link', { name: 'Create engagement' }).first().press('Enter')
        await name.fill('Discard both drafts')
        await startClient()
        await discardOnBack(both)
        await client.waitFor({ state: 'hidden' })
      }
      await page.getByRole('link', { name: 'Create engagement' }).first().press('Enter')
      await name.fill('Draft saved')
      await startClient()
      const isClientSave = request => request.postData()?.includes('displayName')
      const release = Promise.withResolvers()
      const holdClient = async route => {
        if (!isClientSave(route.request())) return route.fallback()
        await release.promise
        await route.continue()
      }
      await page.route('**/*', holdClient)
      try {
        await Promise.all([
          page.waitForRequest(isClientSave, { timeout: 5000 }),
          page.getByRole('button', { name: 'Create client' }).press('Enter'),
        ])
        await page.keyboard.press('Escape')
        // Discard on Back left the unfiltered list one step ahead.
        await Promise.all([
          page.waitForURL(url => !url.searchParams.has('q'), { timeout: 5000 }),
          page.evaluate(() => history.forward()),
        ])
        await page.waitForURL(list, { timeout: 5000 })
        assert.ok(await client.isVisible())
        assert.ok(await client.isDisabled())
        assert.equal(await page.getByRole('alertdialog').count(), 0)
      } finally {
        release.resolve()
        await page.unroute('**/*', holdClient)
      }
      await client.waitFor({ state: 'hidden', timeout: 5000 })
      assert.equal(await name.inputValue(), 'Draft saved')
      if (inline) {
        await page.locator('#engagement-stage').click()
        await page.getByRole('option', { name: 'Open', exact: true }).click()
      }
      await page.getByRole('button', { name: 'Create engagement' }).press('Enter')
      await name.waitFor({ state: 'hidden', timeout: 5000 })
      await page.getByRole('link', { name: 'Draft saved' }).waitFor({ timeout: 5000 })
      assert.equal(await existing.count(), 0)
      assert.equal(page.url(), list)
    } finally {
      await context.close()
    }
  })
})

test('SSR client context journey', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, dbPath) => {
    const workspace = withDb(dbPath, db => db.prepare(`SELECT workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id)
    const { clientID, nextActionEngagement } = withDb(dbPath, db => {
      const ownerID = db.prepare(`SELECT id FROM users WHERE email = ?`).get(owner).id
      const clientID = insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Ada Lovelace', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') RETURNING id`, workspace, ownerID)
      const openStage = insertId(db, `INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Open', 'open', 1) RETURNING id`, workspace)
      const wonStage = insertId(db, `INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Won', 'won', 2) RETURNING id`, workspace)
      const nextActionEngagement = insertId(db, `INSERT INTO engagements (workspace_id, client_id, stage_id, name, notes) VALUES (?, ?, ?, 'Open work', '') RETURNING id`, workspace, clientID, openStage)
      insertId(db, `INSERT INTO engagements (workspace_id, client_id, stage_id, name, notes) VALUES (?, ?, ?, 'Open follow-up', '') RETURNING id`, workspace, clientID, openStage)
      insertId(db, `INSERT INTO engagements (workspace_id, client_id, stage_id, name, notes) VALUES (?, ?, ?, 'Closed work', '') RETURNING id`, workspace, clientID, wonStage)
      runSql(db, `INSERT INTO engagement_next_actions (workspace_id, engagement_id, action_text, due_date, owner_id, version) VALUES (?, ?, 'Call about renewal', '2030-01-02', ?, 1)`, workspace, nextActionEngagement, ownerID)
      const entryID = insertId(db, `INSERT INTO catalog_entries (workspace_id, name, duration_minutes) VALUES (?, 'Consultation', 60) RETURNING id`, workspace)
      insertId(db, `INSERT INTO catalog_entries (workspace_id, name, duration_minutes) VALUES (?, 'Training', 60) RETURNING id`, workspace)
      const resourceID = insertId(db, `INSERT INTO scheduling_resources (workspace_id, name) VALUES (?, 'Room A') RETURNING id`, workspace)
      const roomB = insertId(db, `INSERT INTO scheduling_resources (workspace_id, name) VALUES (?, 'Room B') RETURNING id`, workspace)
      runSql(db, `INSERT INTO scheduling_working_hours (resource_id, weekday, start_time, end_time) VALUES (?, 3, '09:00', '17:00')`, roomB)
      runSql(db, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status, engagement_id) VALUES (?, ?, ?, '2030-01-02T10:00:00.000000000Z', '2030-01-02T11:00:00.000000000Z', 'booked', ?)`, workspace, resourceID, entryID, nextActionEngagement)
      runSql(db, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status, engagement_id) VALUES (?, ?, ?, '2020-01-02T10:00:00.000000000Z', '2020-01-02T11:00:00.000000000Z', 'done', ?)`, workspace, resourceID, entryID, nextActionEngagement)
      return { clientID, nextActionEngagement }
    })
    const [context, page] = await openTab(origin, owner)
    try {
      await go(page, `${origin}/workspaces/${workspace}/clients?q=Ada`)
      await wait(page, `document.body.innerText.includes('Ada Lovelace')`, 'filtered client list unavailable')
      await page.locator(`a.min-w-0:has-text("Ada Lovelace")`).click()
      await wait(page, `location.pathname.includes('/clients/') && document.body.innerText.includes('Open work')`, 'client context unavailable')
      await page.getByRole('link', { name: 'Compose message' }).press('Enter')
      await page.getByRole('link', { name: 'Cancel', exact: true }).press('Enter')
      await wait(page, `new URLSearchParams(location.search).get('list') === 'q=Ada' && document.body.innerText.includes('Open work')`, 'canceling a message lost the client search')
      await wait(page, `document.body.innerText.includes('Room A') && document.body.innerText.includes('Consultation')`, 'client bookings unavailable')
      const text = await bodyText(page)
      for (const expected of ['Open work', 'Open follow-up', 'Closed work', 'Call about renewal', 'No next action set', '2030-01-02', owner, 'Room A', 'Consultation']) {
        assert.ok(text.includes(expected), `client context missing ${expected}`)
      }
      assert.ok(text.indexOf('Open work') <= text.indexOf('Closed work') && text.indexOf('Open follow-up') <= text.indexOf('Closed work'), 'open engagements were not shown before closed engagements')
      await assertNoOverflow(page, 'client context overflowed the narrow viewport')
      await page.locator('a[href*="booking="]').click()
      await wait(page, `location.pathname.endsWith('/scheduling') && location.search.includes('booking=')`, 'booking link did not open the schedule entry')
      await wait(page, `document.body.innerText.includes('Room A') && !document.body.innerText.includes('This booking is no longer available')`, 'schedule entry unavailable')
      await waitHydrated(page)
      const selectedBooking = page.locator('li[aria-current="true"][id^="booking-"]')
      assert.equal(await selectedBooking.getByRole('link', { name: /^Ada Lovelace — Open work/ }).getAttribute('href'),
        `/workspaces/${workspace}/engagements/${encodeKey('engagement', nextActionEngagement)}`)
      assert.equal(await selectedBooking.getByRole('link', { name: /^View client: .*Open work/ }).getAttribute('href'),
        `/workspaces/${workspace}/clients/${encodeKey('client', clientID)}`)
      const bookRoom = name => page.getByRole('listitem').filter({ has: page.getByRole('heading', { name, exact: true }) }).getByRole('button', { name: 'Book', exact: true })
      const dialog = page.getByRole('dialog')
      const start = dialog.locator('input[name="start"]')
      await bookRoom('Room A').click()
      const item = dialog.getByRole('combobox', { name: 'Item' })
      assert.match(await item.innerText(), /Consultation/)
      await item.click()
      await page.getByRole('option', { name: 'Training' }).click()
      await dialog.getByText('Advanced', { exact: true }).click()
      const engagement = dialog.getByRole('combobox', { name: 'Engagement' })
      await engagement.fill('Open')
      const option = page.getByRole('option').filter({ hasText: 'Open' }).first()
      const selected = await option.innerText()
      await option.click()
      await start.fill('2030-01-02T10:00')
      await page.keyboard.press('Escape')
      await dialog.waitFor({ state: 'hidden' })
      await bookRoom('Room B').click()
      assert.equal(await start.inputValue(), '')
      await start.fill('2030-01-02T11:00')
      await dialog.getByRole('button', { name: 'Book', exact: true }).click()
      await dialog.waitFor({ state: 'hidden' })
      await bookRoom('Room B').click()
      assert.equal(await start.inputValue(), '')
      await page.keyboard.press('Escape')
      const resume = page.getByRole('button', { name: 'Resume booking' })
      await page.setViewportSize({ width: 1280, height: 800 })
      await resume.click()
      await start.waitFor()
      await page.mouse.click(10, 200)
      await dialog.waitFor({ state: 'hidden' })
      await resume.click()
      assert.match(await item.innerText(), /Training/)
      assert.equal(await engagement.inputValue(), selected)
      assert.equal(await start.inputValue(), '2030-01-02T10:00')
      await dialog.getByRole('button', { name: 'Book', exact: true }).click()
      await dialog.getByRole('alert').waitFor()
      await dialog.getByText('Cancel', { exact: true }).click()
      await resume.click()
      assert.equal(await start.inputValue(), '2030-01-02T10:00')
      await dialog.getByRole('button', { name: 'Discard draft' }).click()
      await bookRoom('Room A').click()
      assert.equal(await start.inputValue(), '')
      await page.keyboard.press('Escape')
      await page.getByRole('link', { name: 'Back to client bookings', exact: true }).click()
      await wait(page, `location.pathname.includes('/clients/') && location.search.includes('bookings=all') && document.body.innerText.includes('Client bookings')`, 'booking back link lost client context')
      await page.getByRole('link', { name: 'Back to clients', exact: true }).click()
      await wait(page, `location.pathname.endsWith('/clients') && location.search.includes('q=Ada')`, 'return to client list lost filters')
      await go(page, `${origin}/workspaces/${workspace}/clients/${encodeKey('client', clientID)}`)
      await wait(page, `document.body.innerText.includes('Open work')`, 'direct client entry unavailable')
      await page.getByRole('link', { name: 'Back to clients', exact: true }).click()
      await wait(page, `location.pathname.endsWith('/clients') && !location.search.includes('q=Ada')`, 'direct client entry returned stale list context')
    } finally {
      await context.close()
    }
  }, true)
})

test('staff reservation review focuses its heading and supports keyboard confirmation', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, dbPath) => {
    const { workspace, booking } = withDb(dbPath, db => {
      const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id
      const ownerID = db.prepare(`SELECT id FROM users WHERE email = ?`).get(owner).id
      const resource = insertId(db, `INSERT INTO scheduling_resources (workspace_id, name) VALUES (?, 'Focus Room') RETURNING id`, workspace)
      const entry = insertId(db, `INSERT INTO catalog_entries (workspace_id, name, duration_minutes) VALUES (?, 'Focus Session', 60) RETURNING id`, workspace)
      const now = new Date()
      const start = new Date(now.getTime() + 7 * 86_400_000)
      const end = new Date(start.getTime() + 3_600_000)
      const booking = insertId(db, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status) VALUES (?, ?, ?, ?, ?, 'group') RETURNING id`, workspace, resource, entry, timestampWithNanoseconds(start), timestampWithNanoseconds(end))
      runSql(db, `INSERT INTO scheduling_group_sessions (booking_id, workspace_id, capacity) VALUES (?, ?, 2)`, booking, workspace)
      const at = timestampWithNanoseconds(now)
      insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Focus Client', 1, ?, ?) RETURNING id`, workspace, ownerID, at, at)
      return { workspace, booking }
    })
    const [context, page] = await openTab(origin, owner, { width: 390, height: 844, javaScript: true })
    try {
      await go(page, `${origin}/workspaces/${workspace}/scheduling?groupSession=${encodeKey('scheduling_booking', booking)}`)
      await waitVisible(page, '#group-client-search')
      for (let i = 0; i < 80 && !(await page.locator('#group-client-search').evaluate(el => el === document.activeElement)); i++) await page.keyboard.press('Tab')
      assert.equal(await page.locator('#group-client-search').evaluate(el => el === document.activeElement), true, 'keyboard did not reach client search')
      await page.keyboard.type('Focus Client')
      await page.keyboard.press('Enter')
      await waitVisible(page, 'select[name="client_id"]')
      await waitHydrated(page)
      for (let i = 0; i < 80 && !(await page.locator('select[name="client_id"]').evaluate(el => el === document.activeElement)); i++) await page.keyboard.press('Tab')
      assert.equal(await page.locator('select[name="client_id"]').evaluate(el => el === document.activeElement), true, 'keyboard did not reach client selector')
      await page.locator('select[name="client_id"]').selectOption({ label: 'Focus Client' })
      await page.keyboard.press('Tab')
      await page.keyboard.press('Tab')
      assert.equal(await page.getByRole('button', { name: 'Review reservation' }).evaluate(el => el === document.activeElement), true, 'keyboard did not reach review')
      await page.keyboard.press('Enter')
      await page.locator('#group-review-heading').waitFor()
      await wait(page, `document.activeElement?.id === 'group-review-heading'`, 'review heading did not receive focus')
      const review = page.getByRole('alertdialog', { name: 'Review reservation' })
      const summary = await review.innerText()
      for (const name of ['Focus Client', 'Focus Session']) {
        await page.keyboard.press('Tab')
        const lookup = review.getByRole('link', { name: name + ' (new tab)', exact: true })
        assert.equal(await lookup.evaluate(el => el === document.activeElement), true)
        const [detail] = await Promise.all([page.waitForEvent('popup'), page.keyboard.press('Enter')])
        await waitVisible(detail, detail.getByRole('heading', { name, level: 1, exact: true }))
        await detail.close()
        assert.equal(await review.innerText(), summary)
        assert.equal(await lookup.evaluate(el => el === document.activeElement), true)
      }
      await page.keyboard.press('Tab')
      assert.equal(await page.getByRole('button', { name: 'Confirm' }).evaluate(el => el === document.activeElement), true, 'confirmation was not next')
      await page.keyboard.press('Enter')
      await wait(page, `document.body.innerText.includes('Focus Client') && document.body.innerText.includes('confirmed')`, 'reservation was not confirmed')
    } finally {
      await context.close()
    }
  }, true)
})

test('SSR customer invitation and booking discovery', { timeout: 900_000 }, async () => {
  const app = process.env.DCS435_APP || 'root'
  const grantsOnly = app !== 'root'
  await appFixture(app, false, async (origin, dbPath) => {
    for (const [locale, width, drop] of [['en', 360, false], ['es', 1280, false], ['en', 360, true], ['es', 1280, true]]) {
      const email = `customer-${locale}-${drop}@example.com`
      const code = Buffer.from(crypto.getRandomValues(new Uint8Array(32))).toString('base64url')
      const workspace = withDb(dbPath, db => {
        const { id, workspace } = db.prepare('SELECT u.id, wm.workspace_id AS workspace FROM users u JOIN workspace_members wm ON wm.user_id = u.id WHERE u.email = ?').get(owner)
        const now = timestampWithNanoseconds(new Date())
        const expires = timestampWithNanoseconds(new Date(Date.now() + 86_400_000))
        runSql(db, 'INSERT INTO users (email, password_hash, email_verified_at, created_at, locale) SELECT ?, password_hash, ?, ?, ? FROM users WHERE email = ?', email, now, now, locale, owner)
        const client = insertId(db, "INSERT INTO clients (workspace_id, created_by_user_id, display_name, email, version, created_at, updated_at) VALUES (?, ?, 'Invited client', ?, 1, ?, ?) RETURNING id", workspace, id, email, now, now)
        runSql(db, "INSERT INTO customer_grants (token_hash, workspace_id, client_id, email, attested_by, evidence, created_at, expires_at) VALUES (?, ?, ?, ?, ?, 'In person', ?, ?)", createHash('sha256').update(code).digest('hex'), workspace, client, email, id, now, expires)
        if (!grantsOnly) {
          const resource = insertId(db, "INSERT INTO scheduling_resources (workspace_id, name) VALUES (?, 'Room') RETURNING id", workspace)
          const entry = insertId(db, "INSERT INTO catalog_entries (workspace_id, name, duration_minutes) VALUES (?, 'Customer class', 60) RETURNING id", workspace)
          const booking = insertId(db, "INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status) VALUES (?, ?, ?, ?, ?, 'group') RETURNING id", workspace, resource, entry, expires, timestampWithNanoseconds(new Date(Date.now() + 90_000_000)))
          runSql(db, 'INSERT INTO scheduling_group_sessions (booking_id, workspace_id, capacity) VALUES (?, ?, 2)', booking, workspace)
          runSql(db, "INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status) VALUES (?, ?, ?, 'confirmed')", workspace, booking, client)
        }
        return workspace
      })
      const [context, page] = await openTab(origin, email, { width })
      try {
        let leaked = false
        page.on('request', request => { if (request.url().includes(code)) leaked = true })
        const bookings = page.locator('a[href="/my-bookings"]')
        await waitVisible(page, '#workspace-empty-heading')
        assert.equal(await bookings.count(), grantsOnly ? 0 : 1)
        await page.getByRole('link', { name: locale === 'es' ? 'Introducir código de invitación' : 'Enter invitation code' }).click()
        const input = page.locator('#invitation-code')
        await input.waitFor({ timeout: 60000 })
        await waitHydrated(page)
        await input.fill('invalid')
        await input.press('Enter')
        await waitVisible(page, '[role="alert"]:focus')
        for (const cancel of [true, false]) {
          await input.fill(code)
          await input.press('Enter')
          await waitVisible(page, '#customer-grant-review-heading:focus')
          assert.ok(!(await bodyText(page)).includes(code))
          await assertNoOverflow(page, 'customer review overflow')
          if (cancel) {
            await page.getByRole('button', { name: /^Cancel(ar)?$/ }).click()
            await waitVisible(page, '#invitation-code:focus')
            assert.ok(!(await input.inputValue()))
          }
        }
        if (drop) {
          await page.route('**/*', async route => {
            if (route.request().method() !== 'POST' || !route.request().postData()?.includes(code)) return route.continue()
            assert.ok((await route.fetch()).ok())
            await route.abort()
          })
        }
        await page.getByRole('button', { name: /Accept customer access|Aceptar acceso de cliente/ }).click()
        if (drop) {
          await page.getByRole('heading', { name: locale === 'es' ? 'No pudimos confirmar el acceso' : 'We couldn’t confirm access' }).waitFor({ timeout: 10000 })
          assert.ok(!(await bodyText(page)).includes(code))
          await assertNoOverflow(page, 'customer access recovery overflow')
        }
        await waitVisible(page, '[role="status"] h2:focus')
        assert.equal(await bookings.count(), grantsOnly ? 0 : 1)
        if (!grantsOnly) {
          await bookings.click()
          await page.getByRole('listitem').filter({ hasText: 'Customer class' }).filter({ hasText: locale === 'es' ? 'Confirmada' : 'Confirmed' }).waitFor({ timeout: 60000 })
        }
        assert.ok(!leaked)
        const staff = await page.goto(`${origin}/workspaces/${workspace}/clients`)
        if (grantsOnly) {
          await page.getByRole('heading', { name: /Clients are not available|Los clientes no están disponibles/ }).waitFor()
        } else {
          assert.equal(staff.status(), 404)
        }
        assert.ok(!(await bodyText(page)).includes('Invited client'))
      } finally {
        await context.close()
      }
    }
  }, false, { capabilities: 'Core,Identity,Agent,Clients,CustomerGrants' })
})

test('SSR group courtesy journey', { timeout: 900_000 }, async () => {
  await appFixture(process.env.DCS435_APP || 'root', false, async (origin, dbPath) => {
    const { workspace, clientID, bookingA, bookingB, bookingC, customerEmail } = withDb(dbPath, db => {
      const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id
      const ownerID = db.prepare(`SELECT id FROM users WHERE email = ?`).get(owner).id
      const now = new Date()
      const resourceID = insertId(db, `INSERT INTO scheduling_resources (workspace_id, name) VALUES (?, 'Room') RETURNING id`, workspace)
      runSql(db, `INSERT INTO scheduling_working_hours (resource_id, weekday, start_time, end_time) VALUES (?, 1, '09:00', '17:00')`, resourceID)
      const entryID = insertId(db, `INSERT INTO catalog_entries (workspace_id, name, duration_minutes) VALUES (?, 'Synthetic session', 60) RETURNING id`, workspace)
      let daysUntilMonday = (8 - now.getUTCDay()) % 7
      if (daysUntilMonday === 0) daysUntilMonday = 7
      const startA = Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate() + daysUntilMonday, 9, 0, 0)
      let bookingA, bookingB, bookingC
      for (const start of [startA, startA + 3_600_000, startA + 7_200_000]) {
        const booking = insertId(db, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status) VALUES (?, ?, ?, ?, ?, 'group') RETURNING id`, workspace, resourceID, entryID, timestampWithNanoseconds(new Date(start)), timestampWithNanoseconds(new Date(start + 3_600_000)))
        runSql(db, `INSERT INTO scheduling_group_sessions (booking_id, workspace_id, capacity) VALUES (?, ?, 2)`, booking, workspace)
        if (bookingA === undefined) bookingA = booking
        else if (bookingB === undefined) bookingB = booking
        else {
          bookingC = booking
          const other = insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, email, version, created_at, updated_at) VALUES (?, ?, 'Other customer', 'other@example.com', 1, ?, ?) RETURNING id`, workspace, ownerID, timestampWithNanoseconds(now), timestampWithNanoseconds(now))
          runSql(db, 'UPDATE scheduling_group_sessions SET capacity = 1 WHERE booking_id = ?', booking)
          runSql(db, `INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status) VALUES (?, ?, ?, 'confirmed')`, workspace, booking, other)
        }
      }
      const customerEmail = 'courtesy-browser@example.com'
      const nowStamp = timestampWithNanoseconds(now)
      runSql(db, `UPDATE workspace_roles SET grants = '[{"Permission":"workspace:read"},{"Permission":"clients:read"},{"Permission":"bookings:read"},{"Permission":"scheduling_resources:read"},{"Permission":"catalog_entries:read"}]' WHERE workspace_id = ? AND id = 'browser-member'`, workspace)
      const clientID = insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, email, version, created_at, updated_at) VALUES (?, ?, 'Courtesy Client', ?, 1, ?, ?) RETURNING id`, workspace, ownerID, customerEmail, nowStamp, nowStamp)
      const customerID = insertId(db, `INSERT INTO users (email, password_hash, email_verified_at, created_at) SELECT ?, password_hash, ?, ? FROM users WHERE email = ? RETURNING id`, customerEmail, nowStamp, nowStamp, owner)
      runSql(db, `INSERT INTO customer_grants (token_hash, workspace_id, client_id, email, attested_by, evidence, created_at, expires_at, accepted_at, user_id) VALUES ('browser-seed-token-hash', ?, ?, ?, ?, 'Identity checked in person', ?, ?, ?, ?)`, workspace, clientID, customerEmail, ownerID, nowStamp, timestampWithNanoseconds(new Date(now.getTime() + 86_400_000)), nowStamp, customerID)
      return { workspace, clientID, bookingA, bookingB, bookingC, customerEmail }
    })
    const [ownerContext, ownerPage] = await openTab(origin, owner, { width: 390, height: 844, javaScript: true })
    const [customerContext, customerPage] = await openTab(origin, customerEmail, { width: 390, height: 844, javaScript: true })
    const [readerContext, readerPage] = await openTab(origin, member, { width: 1280, height: 900, javaScript: true })
    const [secondContext, secondPage] = await openTab(origin, owner, { width: 1280, height: 900, javaScript: true })
    try {
      const clientPath = `${origin}/workspaces/${workspace}/clients/${encodeKey('client', clientID)}`
      const sessionPath = booking => `${origin}/workspaces/${workspace}/scheduling?groupSession=${encodeKey('scheduling_booking', booking)}`
      const bookingsURL = `${origin}/my-bookings`
      await go(ownerPage, clientPath)
      await waitVisible(ownerPage, '#courtesy-heading')
      await wait(ownerPage, `document.body.innerText.includes('Available')`, 'staff eligibility available missing')
      await go(customerPage, bookingsURL)
      await wait(customerPage, `document.body.innerText.includes('Synthetic session') && document.body.innerText.includes('Available')`, 'customer eligible booking missing')
      await customerPage.locator(`#session-${encodeKey('scheduling_booking', bookingA)} input[name="courtesy"]`).click()
      await customerPage.locator(`#session-${encodeKey('scheduling_booking', bookingA)} button:has-text("Reserve a place")`).click()
      await customerPage.getByRole('heading', { name: 'Review reservation', exact: true }).waitFor()
      await waitHydrated(customerPage)
      const reservationReview = await customerPage.getByRole('region', { name: 'Review reservation' }).innerText()
      assert.match(reservationReview, /Synthetic session/)
      assert.match(reservationReview, /Complimentary session: Yes/)
      assert.match(await customerPage.locator('#courtesy-heading + p').innerText(), /Available/)
      await customerPage.getByRole('link', { name: 'Back to sessions' }).click()
      const firstSession = customerPage.locator(`#session-${encodeKey('scheduling_booking', bookingA)}`)
      await waitVisible(customerPage, `#session-${encodeKey('scheduling_booking', bookingA)}:focus`)
      assert.equal(await firstSession.getByRole('checkbox').isChecked(), true)
      assert.equal(await customerPage.getByRole('checkbox', { checked: true }).count(), 1)
      await firstSession.getByRole('button', { name: 'Reserve a place' }).click()
      await waitHydrated(customerPage)
      const confirmReserve = customerPage.getByRole('button', { name: 'Confirm reservation', exact: true })
      const reservationCount = () => withDb(dbPath, db => db.prepare('SELECT COUNT(*) AS count FROM scheduling_group_reservations WHERE client_id = ? AND booking_id = ?').get(clientID, bookingA).count)
      async function interruptReservation(afterWrite) {
        let interrupted
        const intercept = async route => {
          const request = route.request()
          if (request.method() !== 'POST' || !request.postData()?.includes('idempotencyKey')) return route.continue()
          interrupted = request
          if (afterWrite) assert.ok((await route.fetch()).ok())
          await route.abort()
        }
        await customerPage.route('**/*', intercept)
        await confirmReserve.click()
        await customerPage.getByRole('alert').filter({ hasText: 'Check your reservations' }).waitFor({ timeout: 10000 })
        await customerPage.unroute('**/*', intercept)
        const key = new URL(customerPage.url()).searchParams.get('idempotencyKey')
        assert.ok(key && interrupted.postData().includes(key))
        return key
      }
      await interruptReservation(true)
      assert.equal(reservationCount(), 1)
      assert.equal(await confirmReserve.count(), 0)
      await wait(customerPage, `document.body.innerText.includes('Reserved') && document.body.innerText.includes('View source session')`, 'customer reservation missing')
      await assertNoOverflow(customerPage, 'customer bookings overflowed at 390px')
      await customerPage.setViewportSize({ width: 320, height: 800 })
      const reserved = customerPage.getByRole('region', { name: 'Your reservations' })
      const upcoming = customerPage.getByRole('region', { name: 'Available sessions' })
      assert.match(await reserved.innerText(), /Status: Confirmed/)
      await reserved.locator('summary').press('Enter')
      assert.equal(await reserved.getByRole('radio').count(), 1)
      assert.equal(await upcoming.getByRole('button').count(), 1)
      await upcoming.getByText('Full', { exact: true }).waitFor({ timeout: 5000 })
      await reserved.getByRole('button', { name: 'Show check-in code' }).click()
      await waitVisible(customerPage, 'textarea[readonly]')
      await assertNoOverflow(customerPage, 'check-in overflowed at 320px')
      assert.doesNotMatch(await reserved.innerText(), /\d{4}-\d\d-\d\dT/)
      await reserved.getByRole('radio').press('Space')
      await reserved.getByRole('button', { name: 'Review change' }).press('Enter')
      await waitVisible(customerPage, '#review-heading')
      await waitHydrated(customerPage)
      const review = customerPage.getByRole('region', { name: 'Review session change' })
      assert.match(await review.innerText(), /9:00:00 AM[\s\S]*11:00:00 AM/)
      assert.equal(await review.getByRole('button', { name: 'Confirm session change', exact: true }).count(), 1)
      await wait(customerPage, "document.activeElement.matches('[aria-labelledby=review-heading]')", 'review did not receive focus')
      await review.getByRole('link', { name: 'Back to sessions' }).press('Enter')
      await wait(customerPage, `document.activeElement.id === 'session-${encodeKey('scheduling_booking', bookingA)}'`, 'session did not regain focus')
      const selected = reserved.getByRole('radio', { checked: true })
      assert.equal(await selected.inputValue({ timeout: 3000 }), encodeKey('scheduling_booking', bookingB))
      const full = await upcoming.getByRole('listitem').filter({ hasText: 'Full' }).getAttribute('id')
      const move = new URL(customerPage.url()).searchParams
      move.set('operation', 'move')
      move.set('targetBookingId', full.slice('session-'.length))
      const reserve = new URLSearchParams({ workspace: move.get('workspace'), operation: 'reserve', booking: move.get('targetBookingId') })
      for (const params of [move, reserve]) {
        for (const suffix of ['', `&error=unknown&idempotencyKey=${crypto.randomUUID()}`]) {
          await go(customerPage, `${bookingsURL}?${params}${suffix}`)
          const unavailable = customerPage.locator('[aria-labelledby="review-heading"]')
          assert.match(await unavailable.innerText(), /selection is no longer available/)
          assert.equal(await unavailable.getByRole('button').count(), 0)
        }
      }
      await customerPage.setViewportSize({ width: 390, height: 844 })
      await go(ownerPage, clientPath)
      await waitVisible(ownerPage, '#courtesy-heading')
      await wait(ownerPage, `document.body.innerText.includes('Reserved') && !!document.querySelector('a[href*="groupSession="]')`, 'staff reserved state or source link missing')
      await go(customerPage, bookingsURL)
      await customerPage.locator(`button:has-text("Cancel reservation")`).click()
      await customerPage.getByRole('heading', { name: 'Review cancellation', exact: true }).waitFor()
      await waitHydrated(customerPage)
      assert.match(await customerPage.getByRole('region', { name: 'Review cancellation' }).innerText(), /Synthetic session/)
      await customerPage.getByRole('button', { name: 'Confirm cancellation', exact: true }).click()
      await wait(customerPage, `document.body.innerText.includes('Available') && document.querySelector('[role="status"]')?.innerText.includes('Status: Cancelled')`, 'cancellation did not release courtesy')
      await customerPage.locator(`#session-${encodeKey('scheduling_booking', bookingA)} input[name="courtesy"]`).click()
      await customerPage.locator(`#session-${encodeKey('scheduling_booking', bookingA)} button:has-text("Reserve a place")`).click()
      await customerPage.getByRole('heading', { name: 'Review reservation', exact: true }).waitFor()
      await waitHydrated(customerPage)
      const retryKey = await interruptReservation(false)
      assert.equal(reservationCount(), 1)
      await Promise.all([
        customerPage.waitForRequest(request => request.method() === 'POST' && request.postData()?.includes(retryKey), { timeout: 10000 }),
        confirmReserve.click(),
      ])
      await wait(customerPage, `document.body.innerText.includes('Reserved')`, 'second reservation missing')
      await go(ownerPage, sessionPath(bookingA))
      await wait(ownerPage, `document.body.innerText.includes('Courtesy Client') && document.body.innerText.includes('Reserved')`, 'roster reservation state missing')
      const reviewAbsence = ownerPage.getByRole('button', { name: 'Review absence' })
      for (let i = 0; i < 100 && !(await reviewAbsence.evaluate(el => el === document.activeElement)); i++) await ownerPage.keyboard.press('Tab')
      assert.equal(await reviewAbsence.evaluate(el => el === document.activeElement), true, 'keyboard did not reach absence review')
      await ownerPage.keyboard.press('Enter')
      await ownerPage.getByRole('heading', { name: 'Confirm absence' }).waitFor()
      assert.match(await ownerPage.locator('main').innerText(), /complimentary session will be released/i)
      await ownerPage.getByRole('button', { name: 'Confirm', exact: true }).click()
      await wait(ownerPage, `document.body.innerText.includes('Attendance: Absent') && document.body.innerText.includes('Complimentary session: Released')`, 'absence did not release courtesy')
      await go(readerPage, sessionPath(bookingA))
      await wait(readerPage, `document.body.innerText.includes('Attendance: Absent')`, 'reader cannot see attendance')
      assert.equal(await readerPage.getByRole('button', { name: 'Review correction' }).count(), 0, 'reader can correct attendance')
      assert.equal(await readerPage.getByRole('button', { name: 'Review absence' }).count(), 0, 'reader can mark attendance')
      await go(readerPage, clientPath)
      await wait(readerPage, `document.body.innerText.includes('Recorded: Absent')`, 'reader cannot see client attendance history')
      await go(ownerPage, clientPath)
      await wait(ownerPage, `document.body.innerText.includes('Available')`, 'staff available after absence missing')
      const absentHistory = await ownerPage.getByRole('region', { name: 'Attendance history' }).innerText()
      assert.match(absentHistory, /Recorded: Absent/)
      assert.match(absentHistory, /Recorded: Absent[^\n]*\d{1,2}:\d{2}[^\n]*User \S+/)
      await go(ownerPage, sessionPath(bookingA))
      await wait(ownerPage, `!!document.querySelector('textarea[name="reason"]')`, 'correction form missing')
      await ownerPage.locator(`textarea[name="reason"]`).fill('Arrived late')
      await ownerPage.getByRole('button', { name: 'Review correction' }).click()
      await ownerPage.getByRole('heading', { name: 'Review attendance correction' }).waitFor()
      assert.match(await ownerPage.locator('main').innerText(), /complimentary session will be marked used/i)
      await ownerPage.getByRole('button', { name: 'Confirm', exact: true }).click()
      await wait(ownerPage, `document.body.innerText.includes('Complimentary session: Used') && document.body.innerText.includes('Attendance: Attended') && document.body.innerText.includes('Arrived late')`, 'correction did not consume courtesy or retain reason')
      await go(ownerPage, clientPath)
      await wait(ownerPage, `document.body.innerText.includes('Used')`, 'staff used state missing')
      const correctedHistory = await ownerPage.getByRole('region', { name: 'Attendance history' }).innerText()
      assert.match(correctedHistory, /Recorded: Absent[^\n]*\d{1,2}:\d{2}[^\n]*User \S+/)
      assert.match(correctedHistory, /Correction: Attended[^\n]*\d{1,2}:\d{2}[^\n]*User \S+[^\n]*Arrived late/)
      await go(ownerPage, sessionPath(bookingA))
      await wait(ownerPage, `document.body.innerText.includes('Attendance: Attended')`, 'attended state missing')
      await ownerPage.locator(`textarea[name="reason"]`).fill('Corrected attendance')
      await ownerPage.getByRole('button', { name: 'Review correction' }).click()
      await ownerPage.getByRole('heading', { name: 'Review attendance correction' }).waitFor()
      await ownerPage.getByRole('button', { name: 'Confirm', exact: true }).click()
      await wait(ownerPage, `document.body.innerText.includes('Complimentary session: Released') && document.body.innerText.includes('Attendance: Absent') && document.body.innerText.includes('Corrected attendance')`, 'second correction did not release courtesy')
      await go(customerPage, bookingsURL)
      await wait(customerPage, `document.body.innerText.includes('Available')`, 'customer available after correction missing')
      await customerPage.locator(`#session-${encodeKey('scheduling_booking', bookingB)} input[name="courtesy"]`).click()
      await customerPage.locator(`#session-${encodeKey('scheduling_booking', bookingB)} button:has-text("Reserve a place")`).click()
      await customerPage.getByRole('heading', { name: 'Review reservation', exact: true }).waitFor()
      const retry = new URL(customerPage.url())
      const key = crypto.randomUUID()
      retry.searchParams.set('error', 'unknown')
      retry.searchParams.set('idempotencyKey', key)
      await go(customerPage, retry.href)
      await Promise.all([
        customerPage.waitForRequest(request => request.method() === 'POST' && request.postData()?.includes(key), { timeout: 10000 }),
        confirmReserve.click(),
      ])
      await wait(customerPage, `document.body.innerText.includes('Reserved')`, 'second session reservation missing')
      withDb(dbPath, db => runSql(db, 'UPDATE scheduling_group_sessions SET capacity = 2 WHERE booking_id = ?', bookingC))
      await go(customerPage, bookingsURL)
      const second = reserved.locator(`#session-${encodeKey('scheduling_booking', bookingB)}`)
      await second.locator('summary').click()
      await second.getByRole('radio').check()
      await second.getByRole('button', { name: 'Review change' }).click()
      await review.getByRole('link', { name: 'Back to sessions' }).click()
      assert.equal(await second.getByRole('radio', { checked: true }).inputValue(), encodeKey('scheduling_booking', bookingC))
      assert.equal(await reserved.locator('details[open]').count(), 1)
      assert.equal(await reserved.locator('input:checked').count(), 1)
      await go(ownerPage, sessionPath(bookingB))
      await wait(ownerPage, `document.body.innerText.includes('Courtesy Client') && [...document.querySelectorAll('button')].some((button) => button.textContent?.trim() === 'Attended')`, 'session B roster missing')
      await ownerPage.getByRole('button', { name: 'Review absence' }).click()
      await ownerPage.getByRole('heading', { name: 'Confirm absence' }).waitFor()
      await go(secondPage, sessionPath(bookingB))
      await secondPage.getByRole('button', { name: 'Attended', exact: true }).click()
      await wait(secondPage, `document.body.innerText.includes('Attendance: Attended') && document.body.innerText.includes('Complimentary session: Used')`, 'attendance did not consume courtesy')
      await ownerPage.getByRole('button', { name: 'Confirm', exact: true }).click()
      await wait(ownerPage, `document.body.innerText.includes('Your update was not applied') && document.body.innerText.includes('Attended') && document.body.innerText.includes('Recorded by user ID:')`, 'conflict did not show the saved outcome and actor')
      await ownerPage.getByRole('button', { name: 'Cancel', exact: true }).click()
      await wait(ownerPage, `document.body.innerText.includes('Attendance: Attended')`, 'conflict did not preserve roster context')
      await assertNoOverflow(ownerPage, 'session detail overflowed at 390px')
      await go(customerPage, bookingsURL)
      await wait(customerPage, `document.body.innerText.includes('Used')`, 'customer used state missing')
      withDb(dbPath, db => runSql(db, 'UPDATE scheduling_bookings SET starts_at = ?, ends_at = ? WHERE id = ?', timestampWithNanoseconds(new Date(Date.now() - 7_200_000)), timestampWithNanoseconds(new Date(Date.now() - 3_600_000)), bookingC))
      await go(customerPage, `${bookingsURL}?${reserve}&error=unknown&idempotencyKey=${crypto.randomUUID()}`)
      const staleReview = customerPage.getByRole('region', { name: 'Review reservation' })
      assert.equal(await staleReview.getByRole('button').count(), 0)
      await staleReview.getByRole('link', { name: 'Back to sessions' }).click()
      await waitVisible(customerPage, '#sessions-heading:focus')
    } finally {
      await ownerContext.close()
      await customerContext.close()
      await readerContext.close()
      await secondContext.close()
    }
  }, true, { capabilities: 'Core,Identity,Agent,Clients,CustomerGrants,Catalog,GroupSessions,Files' })
})

test('SSR inventory native journey', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, dbPath) => {
    const { workspace, entryKey } = withDb(dbPath, db => {
      const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id
      const entryID = insertId(db, `INSERT INTO catalog_entries(workspace_id,name) VALUES (?,'Synthetic stock') RETURNING id`, workspace)
      runSql(db, `UPDATE workspace_roles SET grants='[{"Permission":"workspace:read"},{"Permission":"catalog_entries:read"},{"Permission":"inventory:read"}]' WHERE workspace_id=? AND id='browser-member'`, workspace)
      return { workspace, entryKey: encodeKey('catalog_entry', entryID) }
    })
    const detailURL = `${origin}/workspaces/${workspace}/catalog?entry=${entryKey}`
    const [ownerContext, ownerPage] = await openTab(origin, owner, { width: 390, height: 844 })
    const [readerContext, readerPage] = await openTab(origin, member, { width: 390, height: 844 })
    try {
      await go(ownerPage, detailURL)
      await wait(ownerPage, `document.body.innerText.includes('Not tracked')`, 'untracked inventory state missing')
      const writes = []
      let failRead = false
      const lockedFields = []
      await ownerPage.route(`${origin}/**`, async route => {
        const request = route.request()
        if (request.headers()['x-tsr-serverfn']) {
          if (request.method() === 'POST' && request.postData()?.includes('effectiveOn')) {
            lockedFields.push(await ownerPage.locator('section[aria-labelledby="catalog-stock-title"] form :disabled:not(button)').count())
          }
          if (request.method() === 'POST' && request.postData()?.includes('operationKey')) {
            const body = request.postData()
            writes.push(createHash('sha256').update(body).digest('hex'))
            if (writes.length % 3 === 1) {
              const response = await route.fetch()
              assert.ok(response.ok())
              return route.abort()
            }
            failRead = writes.length % 3 === 0
          } else if (request.method() === 'GET' && failRead) {
            failRead = false
            return route.abort()
          }
        }
        return route.fallback()
      })
      async function recoverWrite() {
        const stock = ownerPage.locator('section[aria-labelledby="catalog-stock-title"]')
        const retry = stock.getByRole('button', { name: 'Retry same request' })
        await retry.waitFor()
        await stock.locator('summary').click()
        await stock.locator('summary').click()
        const role = value => withDb(dbPath, db => runSql(db, 'UPDATE workspace_members SET role=? WHERE workspace_id=? AND user_id=(SELECT id FROM users WHERE email=?)', value, workspace, owner))
        role('member')
        await retry.click()
        await stock.getByText('Permission denied. The original result is still unknown.').waitFor()
        role('owner')
        assert.equal(await stock.locator('input:enabled, button:enabled:has-text("Cancel")').count(), 0)
        await retry.click()
        await wait(ownerPage, `document.body.innerText.includes('Stock saved.') && document.body.innerText.includes('may be out of date')`, 'missing saved status or stale count warning')
        await ownerPage.getByRole('button', { name: 'Refresh stock' }).click()
      }
      await ownerPage.locator(`section:has(#catalog-stock-title) summary`).focus()
      await ownerPage.keyboard.press('Enter')
      await ownerPage.locator(`input[name="unit"]`).fill('pieces')
      await ownerPage.locator(`input[name="quantity"]`).fill('5')
      await ownerPage.locator(`input[name="threshold"]`).fill('2')
      await ownerPage.locator(`input[name="effectiveOn"]`).fill('2026-01-02')
      await ownerPage.locator(`button:has-text("Enable tracking")`).focus()
      await ownerPage.keyboard.press('Enter')
      await recoverWrite()
      await wait(ownerPage, `document.body.innerText.includes('Stock saved.') && document.body.innerText.includes('Available quantity: 5 pieces')`, 'opening stock was not saved')
      await ownerPage.locator(`section:has(#catalog-stock-title) summary`).focus()
      await ownerPage.keyboard.press('Enter')
      await ownerPage.locator(`section:has(#catalog-stock-title) input[name="quantity"]`).fill('-10')
      await ownerPage.locator(`section:has(#catalog-stock-title) input[name="effectiveOn"]`).fill('2026-01-03')
      await ownerPage.locator(`section:has(#catalog-stock-title) textarea[name="reason"]`).fill('Damaged stock')
      await ownerPage.locator(`button:has-text("Review adjustment")`).focus()
      await ownerPage.keyboard.press('Enter')
      await wait(ownerPage, `document.body.innerText.includes('Stock cannot be negative') && document.querySelector('input[name="quantity"]')?.value === '-10'`, 'invalid adjustment did not preserve draft')
      await ownerPage.locator(`input[name="quantity"]`).fill('-3')
      assert.equal(await ownerPage.locator('input[name="effectiveOn"]').inputValue(), '2026-01-03')
      assert.equal(await ownerPage.locator('textarea[name="reason"]').inputValue(), 'Damaged stock')
      await ownerPage.locator(`textarea[name="reason"]`).fill('Damaged stock')
      await ownerPage.locator(`button:has-text("Review again")`).click()
      await wait(ownerPage, `document.body.innerText.includes('Resulting stock') && document.body.innerText.includes('2 pieces') && document.body.innerText.includes('Damaged stock')`, 'adjustment review did not show result')
      await ownerPage.locator(`button:has-text("Confirm adjustment")`).click()
      await recoverWrite()
      await wait(ownerPage, `document.body.innerText.includes('Available quantity: 2 pieces') && document.body.innerText.includes('Low stock') && document.body.innerText.includes('Damaged stock')`, 'confirmed inventory adjustment missing')
      await assertNoOverflow(ownerPage, 'inventory detail overflowed at 390px')
      assert.deepEqual(writes, [writes[0], writes[0], writes[0], writes[3], writes[3], writes[3]])
      assert.deepEqual(lockedFields, [4, 4, 4, 3, 3, 0, 0, 0])
      assert.deepEqual(withDb(dbPath, db => db.prepare('SELECT quantity FROM inventory_movements WHERE workspace_id=? ORDER BY id').all(workspace).map(row => row.quantity)), [5, -3])
      await go(readerPage, detailURL)
      await wait(readerPage, `document.body.innerText.includes('2 pieces') && document.body.innerText.includes('Damaged stock')`, 'read-only user cannot see stock history')
      const readerText = await bodyText(readerPage)
      assert.ok(!readerText.includes('Adjust stock') && !readerText.includes('Enable tracking'), 'read-only user saw inventory mutation controls')
    } finally {
      await ownerContext.close()
      await readerContext.close()
    }
  }, true)
})

async function inventorySaleReceiptJourney(app, options = {}) {
  await appFixture(app, false, async (origin, dbPath) => {
    const { workspace, entryID, entryKey, today, accountID } = withDb(dbPath, db => {
      const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id
      const ownerID = db.prepare(`SELECT id FROM users WHERE email = ?`).get(owner).id
      const entryID = insertId(db, `INSERT INTO catalog_entries(workspace_id,name) VALUES (?,'Synthetic sale') RETURNING id`, workspace)
      insertId(db, `INSERT INTO catalog_prices(entry_id,mode,amount,currency,variant,eligibility) VALUES (?,'fixed','5.00','USD','Default','') RETURNING id`, entryID)
      runSql(db, `INSERT INTO inventory_stock(workspace_id,entry_id,unit,threshold,opening_on,revision) VALUES (?,?,'units',NULL,'2020-01-01',2)`, workspace, entryID)
      const movementID = insertId(db, `INSERT INTO inventory_movements(workspace_id,entry_id,quantity,effective_on,reason,kind,created_by,created_at,operation_key,expected_revision,result_quantity,result_revision) VALUES (?,?,10,'2020-01-01','','opening',?,'2020-01-01T00:00:00Z','browser-opening',0,10,1) RETURNING id`, workspace, entryID, ownerID)
      const lotID = insertId(db, `INSERT INTO inventory_cost_lots(workspace_id,entry_id,quantity,unit_cost_minor,currency,acquired_on,consumed_quantity,created_at,created_by) VALUES (?,?,10,200,'USD','2020-01-01',0,'2020-01-01T00:00:00Z',?) RETURNING id`, workspace, entryID, ownerID)
      runSql(db, `INSERT INTO inventory_cost_lot_order(workspace_id,entry_id,source,source_id) VALUES (?,?,'explicit',?)`, workspace, entryID, lotID)
      runSql(db, `INSERT INTO inventory_cost_lot_revisions(workspace_id,lot_id,revision,quantity,unit_cost_minor,currency,acquired_on,effective_on,reference,reason,evidence_file_id,attested,created_at,created_by,operation_key,request_hash,result_json) VALUES (?,?,1,10,200,'USD','2020-01-01','2020-01-01','invoice','opening',NULL,1,'2020-01-01T00:00:00Z',?,'browser-cost','seed','{}')`, workspace, lotID, ownerID)
      runSql(db, `INSERT INTO inventory_cost_lot_sources(workspace_id,entry_id,lot_id,revision,movement_id,quantity) VALUES (?,?,?,1,?,10)`, workspace, entryID, lotID, movementID)
      const accountID = insertId(db, `INSERT INTO finance_accounts(workspace_id,name,currency,opening_amount_minor,opening_on,opening_reference,created_by,created_at,archived,revision,operation_key) VALUES (?,'Cash','USD',1000,'2020-01-01','Opening',?,'2020-01-01T00:00:00Z',FALSE,1,'browser-account') RETURNING id`, workspace, ownerID)
      runSql(db, `INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES (?,?,1000,'2020-01-01','opening','',?,'2020-01-01T00:00:00Z','browser-account')`, workspace, accountID, ownerID)
      runSql(db, `INSERT INTO finance_account_revisions(workspace_id,account_id,revision,name,archived,operation_key,created_by,created_at) VALUES (?,?,1,'Cash',FALSE,'browser-account',?,'2020-01-01T00:00:00Z')`, workspace, accountID, ownerID)
      runSql(db, `UPDATE workspace_roles SET grants='[{"Permission":"workspace:read"},{"Permission":"catalog_entries:read"},{"Permission":"inventory:read"}]' WHERE workspace_id=? AND id='browser-member'`, workspace)
      return { workspace, entryID, entryKey: encodeKey('catalog_entry', entryID), today: db.prepare(`SELECT date('now') AS value`).get().value, accountID }
    })
    const detailURL = `${origin}/workspaces/${workspace}/catalog?entry=${entryKey}`
    const [ownerContext, page] = await openTab(origin, owner, { width: 390, height: 844 })
    const [readerContext, readerPage] = await openTab(origin, member, { width: 390, height: 844 })
    try {
      await go(page, detailURL)
      await wait(page, `document.body.innerText.includes('Available quantity: 10 units') && !!document.querySelector('button[value="sale-start"]')`, 'sale entry unavailable')
      await page.locator('button[value="sale-start"]').click()
      const salePanel = page.locator('section[aria-label="Record sale"]')
      await waitVisible(page, salePanel.locator('input[name="quantity"]'), 'sale form unavailable')
      assert.equal(await salePanel.locator('[name="supportReference"]').count(), 0)
      await salePanel.locator('input[name="quantity"]').fill('1')
      await salePanel.locator('input[name="agreedPrice"]').fill('5.00')
      await salePanel.locator('input[name="effectiveOn"]').fill(today)
      await salePanel.locator('input[name="reason"]').fill('Browser sale')
      const paid = salePanel.locator('input[name="recordReceipt"][value="1"]')
      const unpaid = salePanel.locator('input[name="recordReceipt"][value="0"]')
      const amount = salePanel.locator('[name="agreedPrice"]')
      const variant = salePanel.locator('[name="priceId"]')
      const original = await variant.inputValue()
      assert.match(await variant.locator('option:checked').innerText(), /^Fixed /)
      const manualOption = { label: `Manual price EUR — ${'Custom'.repeat(14)}` }
      const refresh = salePanel.getByRole('button', { name: 'Refresh options' })
      withDb(dbPath, db => runSql(db, `INSERT INTO catalog_prices(entry_id,mode,amount,currency,variant,eligibility) VALUES (?,'manual',NULL,'EUR',?,'')`, entryID, 'Custom'.repeat(14)))
      await refresh.click()
      await variant.selectOption(manualOption)
      assert.equal(await amount.inputValue(), '')
      await amount.fill('12')
      await paid.check()
      await waitVisible(page, salePanel.getByText('No active accounts in this currency.', { exact: false }), 'missing account recovery')
      await assertNoOverflow(page, 'long sale variant overflowed')
      await refresh.click()
      await waitVisible(page, amount, 'sale refresh failed')
      assert.equal(await amount.inputValue(), '12')
      await variant.selectOption(original)
      assert.equal(await amount.inputValue(), '5.00')
      await salePanel.locator('select[name="accountId"]').selectOption({ label: 'Cash (USD)' })
      await salePanel.locator('select[name="paymentMethod"]').selectOption({ label: 'cash' })
      await salePanel.locator('input[name="supportReference"]').fill('POS-1')
      await amount.fill('0.00')
      assert.equal(await salePanel.locator('[name="supportReference"]').count(), 0)
      await amount.fill('5.00')
      await unpaid.check()
      await salePanel.locator('button[value="sale-review"]').click()
      await waitVisible(page, page.locator('button[value="sale-edit"]'), 'unpaid review unavailable')
      assert.doesNotMatch(await bodyText(page), /POS-1|Support reference/)
      await page.locator('button[value="sale-edit"]').click()
      await variant.selectOption(manualOption)
      assert.equal(await amount.inputValue(), '')
      withDb(dbPath, db => runSql(db, `DELETE FROM catalog_prices WHERE entry_id=? AND mode='manual'`, entryID))
      await refresh.click()
      await waitVisible(page, variant, 'missing price recovery unavailable')
      assert.equal(await amount.isDisabled(), true)
      await variant.selectOption(original)
      await paid.check()
      await page.locator('button[value="sale-start"]').click()
      assert.equal(await salePanel.locator('input[name="supportReference"]').inputValue(), 'POS-1')
      await salePanel.locator('button[value="sale-review"]').click()
      await wait(page, `document.body.innerText.includes('Review sale') && document.body.innerText.includes('FIFO inventory cost') && document.body.innerText.includes('Gross margin') && document.body.innerText.includes('Resulting stock')`, 'sale review unavailable')
      const review = await bodyText(page)
      for (const expected of ['5.00 USD', '2.00 USD', '3.00 USD', '9 units', 'Cash (USD)', 'POS-1', 'not proof of bank settlement']) assert.ok(review.includes(expected), `sale review missing ${expected}`)
      const delaySale = async route => {
        if (!route.request().postData()?.includes('operationKey')) return route.fallback()
        const response = await route.fetch()
        await page.locator('section[aria-label="Review sale"]').getByRole('button', { name: 'Close' }).click()
        await route.fulfill({ response })
      }
      await page.route('**/*', delaySale)
      await page.locator('button[value="sale-confirm"]').click()
      await wait(page, `document.body.innerText.includes('Available quantity: 9 units')`, 'hidden sale did not refresh stock')
      await page.unroute('**/*', delaySale)
      const saleLauncher = page.locator('button[value="sale-start"]')
      assert.match(await saleLauncher.innerText(), /View result/)
      await saleLauncher.click()
      await wait(page, `document.body.innerText.includes('Sale recorded') && document.body.innerText.includes('Sale and immediate receipt recorded')`, 'sale receipt was not recorded')
      const success = await bodyText(page)
      for (const expected of ['View account receipt', 'not bank settlement evidence', 'View stock movement']) assert.ok(success.includes(expected), `sale success missing ${expected}`)
      await page.locator('section[aria-label="Sale recorded"]').getByRole('button', { name: 'Close' }).click()
      assert.equal(await saleLauncher.innerText(), 'Record sale')
      await go(page, detailURL)
      await wait(page, `document.body.innerText.includes('Available quantity: 9 units') && document.body.innerText.includes('Receipt: 5.00 USD') && document.body.innerText.includes('Gross margin: 3.00 USD')`, 'sale receipt history missing')
      assert.ok((await bodyText(page)).includes('View account movement'), 'sale history did not link the account movement')

      await page.locator('button[value="sale-start"]').click()
      await waitVisible(page, salePanel.locator('input[name="quantity"]'), 'second sale form unavailable')
      await salePanel.locator('input[name="quantity"]').fill('1')
      await salePanel.locator('input[name="agreedPrice"]').fill('5.00')
      await salePanel.locator('input[name="effectiveOn"]').fill(today)
      await salePanel.locator('input[name="reason"]').fill('Second sale')
      await salePanel.locator('button[value="sale-review"]').click()
      await wait(page, `document.body.innerText.includes('Review sale') && document.body.innerText.includes('Unpaid sale (no receipt)')`, 'second sale review unavailable')
      withDb(dbPath, db => runSql(db, `UPDATE inventory_stock SET revision=revision+1 WHERE workspace_id=? AND entry_id=?`, workspace, entryID))
      await page.locator('button[value="sale-confirm"]').click()
      await wait(page, `document.body.innerText.includes('Stock, the listed price or related receipt records changed') && document.querySelector('section[aria-label="Record sale"] input[name="quantity"]')?.value === '1'`, 'stale sale did not preserve draft')
      await salePanel.locator('input[name="quantity"]').fill('10')
      await salePanel.locator('button[value="sale-review"]').click()
      await wait(page, `document.body.innerText.includes('Enter a quantity available in stock') && document.querySelector('section[aria-label="Record sale"] input[name="quantity"]')?.value === '10'`, 'insufficient stock did not preserve draft')
      assert.equal(withDb(dbPath, db => db.prepare(`SELECT COUNT(*) AS count FROM inventory_sales WHERE workspace_id=?`).get(workspace).count), 1, 'failed sale attempts recorded a sale')
      assert.equal(withDb(dbPath, db => db.prepare(`SELECT COUNT(*) AS count FROM finance_account_movements WHERE workspace_id=? AND account_id=?`).get(workspace, accountID).count), 2, 'failed sale attempts moved money')

      await go(page, detailURL)
      await wait(page, `document.body.innerText.includes('Available quantity: 9 units') && !!document.querySelector('button[value="sale-correction-start"]')`, 'sale history correction action missing')
      await page.locator('button[value="sale-correction-start"]').focus()
      await page.keyboard.press('Enter')
      const cancelPanel = page.locator('section[aria-label="Cancel sale"]')
      await waitVisible(page, cancelPanel.locator('#reason'), 'sale cancellation form unavailable')
      await cancelPanel.locator('#effectiveOn').fill(today)
      await cancelPanel.locator('#reason').fill('Customer return')
      await cancelPanel.locator('button[value="sale-correction-review"]').click()
      await wait(page, `document.body.innerText.includes('Review cancellation') && document.body.innerText.includes('Compensating reversal recorded') && document.body.innerText.includes('Resulting stock')`, 'sale cancellation review missing')
      const cancellationReview = await bodyText(page)
      for (const expected of ['Customer return', 'Receipt reversal', 'Compensating reversal recorded', '10 units', '5.00 USD', '3.00 USD']) assert.ok(cancellationReview.includes(expected), `sale cancellation review missing ${expected}`)
      await page.locator('button[value="sale-correction-confirm"]').click()
      await wait(page, `document.body.innerText.includes('Sale canceled with a compensating stock and cost movement')`, 'sale cancellation was not recorded')
      const cancellationSuccess = await bodyText(page)
      for (const expected of ['View sale', 'View stock movement', 'View account reversal']) assert.ok(cancellationSuccess.includes(expected), `sale cancellation success missing ${expected}`)
      await go(page, detailURL)
      await wait(page, `document.body.innerText.includes('Available quantity: 10 units') && document.body.innerText.includes('Canceled') && document.body.innerText.includes('Compensating cancellation') && document.body.innerText.includes('Receipt reversal')`, 'sale cancellation history missing')
      await page.locator('li', { hasText: 'Receipt reversal' }).getByRole('link', { name: 'View account movement' }).click()
      await wait(page, `document.body.innerText.includes('Current balance') && document.body.innerText.includes('10.00')`, 'sale receipt reversal did not restore account balance')

      await go(readerPage, detailURL)
      await wait(readerPage, `document.body.innerText.includes('Available quantity: 10 units')`, 'reader cannot see stock')
      const readerText = await bodyText(readerPage)
      assert.ok(!readerText.includes('Record sale') && !readerText.includes('Record immediate receipt'), 'reader saw sale controls')
      assert.ok(!readerText.includes('Cancel sale'), 'reader saw sale correction controls')
      await assertNoOverflow(page, 'sale journey overflowed at 390px')
    } finally {
      await ownerContext.close()
      await readerContext.close()
    }
  }, true, options)
}

test('SSR inventory sale receipt journey', { timeout: 900_000 }, async () => {
  await inventorySaleReceiptJourney('root')
})

test('SSR inventory sale receipt journey generated Finance+Inventory', { timeout: 900_000 }, async () => {
  await inventorySaleReceiptJourney('generated-finance', { capabilities: 'Core,Identity,Agent,Clients,Catalog,Transactions,Files,Finance,Inventory' })
})

async function verifyInterruptedReview(page, panel, flow, quantity, today) {
  const disabled = panel.locator('#quantity:disabled, #effectiveOn:disabled')
  let locked
  const interrupt = async route => {
    if (!route.request().postData()?.includes('effectiveOn')) return route.fallback()
    locked = await disabled.count()
    await route.abort()
  }
  await page.route('**/*', interrupt)
  try {
    await panel.locator(`button[value="${flow}-review"]`).click()
    await waitVisible(page, panel.getByRole('alert'), 'interrupted review did not restore editing')
    assert.equal(locked, 2)
    assert.equal(await disabled.count(), 0)
    assert.equal(await panel.locator('#quantity').inputValue(), quantity)
    assert.equal(await panel.locator('#effectiveOn').inputValue(), today)
  } finally {
    await page.unroute('**/*', interrupt)
  }
}

async function verifyLostStockConfirmation(page, dbPath, workspace, flow) {
  const requests = []
  const intercept = async route => {
    const body = route.request().postData()
    if (!body?.includes('operationKey')) return route.fallback()
    requests.push(createHash('sha256').update(body).digest('hex'))
    if (requests.length > 1) return route.continue()
    await route.fetch()
    await route.abort()
  }
  const role = value => withDb(dbPath, db => runSql(db, 'UPDATE workspace_members SET role=? WHERE workspace_id=? AND user_id=(SELECT id FROM users WHERE email=?)', value, workspace, owner))
  const effects = () => withDb(dbPath, db => flow === 'purchase'
    ? db.prepare('SELECT COUNT(*) AS count FROM finance_payables WHERE workspace_id=?').get(workspace).count
    : db.prepare('SELECT SUM(amount_minor) AS amount FROM inventory_consumption_amounts WHERE workspace_id=?').get(workspace).amount)
  const expected = flow === 'purchase' ? 1 : 1000
  await page.route('**/*', intercept)
  try {
    await page.locator(`button[value="${flow}-confirm"]`).click()
    const retry = page.getByRole('button', { name: 'Retry same request' })
    await waitVisible(page, retry, 'lost confirmation must allow retry')
    assert.equal(effects(), expected)
    const panel = page.locator('section[aria-label]').filter({ has: retry }).last()
    await panel.getByRole('button', { name: 'Close' }).click()
    await page.getByRole('button', { name: `Resume ${flow}` }).click()
    role('member')
    await retry.click()
    await waitVisible(page, panel.getByRole('alert').filter({ hasText: 'permission' }), 'permission loss must keep verification pending')
    role('owner')
    await retry.click()
    await retry.waitFor({ state: 'hidden' })
    assert.equal(requests.length, 3)
    assert.equal(new Set(requests).size, 1)
    assert.equal(effects(), expected)
  } finally {
    role('owner')
    await page.unroute('**/*', intercept)
  }
}

async function inventoryPurchaseConsumptionJourney(app, options = {}) {
  await appFixture(app, false, async (origin, dbPath) => {
    const { workspace, entryKey, today } = withDb(dbPath, db => {
      const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id
      const entryID = insertId(db, `INSERT INTO catalog_entries(workspace_id,name) VALUES (?,'Synthetic supplies') RETURNING id`, workspace)
      const ownerID = db.prepare(`SELECT id FROM users WHERE email = ?`).get(owner).id
      const accountID = insertId(db, `INSERT INTO finance_accounts(workspace_id,name,currency,opening_amount_minor,opening_on,opening_reference,created_by,created_at,archived,revision,operation_key) VALUES (?,'Cash','USD',1000,'2020-01-01','Opening',?,'2020-01-01T00:00:00Z',FALSE,1,'browser-account') RETURNING id`, workspace, ownerID)
      runSql(db, `INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES (?,?,1000,'2020-01-01','opening','',?,'2020-01-01T00:00:00Z','browser-account')`, workspace, accountID, ownerID)
      runSql(db, `INSERT INTO finance_account_revisions(workspace_id,account_id,revision,name,archived,operation_key,created_by,created_at) VALUES (?,?,1,'Cash',FALSE,'browser-account',?,'2020-01-01T00:00:00Z')`, workspace, accountID, ownerID)
      runSql(db, `INSERT INTO catalog_prices(entry_id,mode,amount,currency,variant,eligibility) VALUES (?,'fixed','5.00','USD','Default','')`, entryID)
      runSql(db, `INSERT INTO transactions_expense_categories(workspace_id,name) VALUES (?,'Supplies')`, workspace)
      runSql(db, `UPDATE workspace_roles SET grants='[{"Permission":"workspace:read"},{"Permission":"catalog_entries:read"},{"Permission":"inventory:read"}]' WHERE workspace_id=? AND id='browser-member'`, workspace)
      return { workspace, entryKey: encodeKey('catalog_entry', entryID), today: db.prepare(`SELECT date('now') AS value`).get().value }
    })
    const detailURL = `${origin}/workspaces/${workspace}/catalog?entry=${entryKey}`
    const [context, page] = await openTab(origin, owner, { width: 390, height: 844, javaScript: true })
    const [readerContext, readerPage] = await openTab(origin, member, { width: 390, height: 844, javaScript: true })
    try {
      await go(page, detailURL)
      await wait(page, `document.body.innerText.includes('Not tracked')`, 'untracked inventory state missing')
      await page.locator(`section:has(#catalog-stock-title) summary`).focus()
      await page.keyboard.press('Enter')
      await page.locator(`section:has(#catalog-stock-title) input[name="unit"]`).fill('units')
      await page.locator(`section:has(#catalog-stock-title) input[name="quantity"]`).fill('0')
      await page.locator(`section:has(#catalog-stock-title) input[name="effectiveOn"]`).fill('2020-01-01')
      await page.locator(`section:has(#catalog-stock-title) button:has-text("Enable tracking")`).focus()
      await page.keyboard.press('Enter')
      await wait(page, `document.body.innerText.includes('Stock saved.') && document.body.innerText.includes('Available quantity: 0 units')`, 'opening stock was not saved')

      await go(page, `${origin}/workspaces/${workspace}/finance/suppliers/new`)
      await page.locator('#supplier-name').fill('Stock supplier')
      await page.locator('form:has(#supplier-name) button[type="submit"]').click()
      await wait(page, `document.body.innerText.includes('Supplier saved.')`, 'supplier creation failed')
      await go(page, detailURL)
      await wait(page, `!!document.querySelector('button[value="purchase-start"]')`, 'purchase action missing')
      await page.locator('button[value="purchase-start"]').focus()
      await page.keyboard.press('Enter')
      const purchasePanel = page.locator('section[aria-label="Record purchase"]')
      await waitVisible(page, purchasePanel.locator('#quantity'), 'purchase form unavailable')
      await purchasePanel.locator('#supplierId').selectOption({ label: 'Stock supplier' })
      await purchasePanel.locator('#quantity').fill('3')
      await purchasePanel.locator('#unitCost').fill('5.00')
      await purchasePanel.locator('#currency').selectOption('USD')
      await purchasePanel.locator('#effectiveOn').fill(today)
      await purchasePanel.locator('#reference').fill('PO-1')
      await purchasePanel.locator('#categoryId').selectOption({ label: 'Supplies' })
      await purchasePanel.locator('#dueOn').fill(today)
      assert.ok(await purchasePanel.getByRole('radio', { name: 'Pay later' }).isChecked())
      assert.equal(await purchasePanel.locator('#accountId, #paymentMethod').count(), 0)
      assert.equal(await purchasePanel.locator('#purchase-precision').innerText(), 'Maximum decimal places: 2')
      await purchasePanel.getByRole('radio', { name: 'Pay now' }).check()
      assert.equal(await purchasePanel.locator('#dueOn').count(), 0)
      await purchasePanel.locator('#accountId').selectOption({ label: 'Cash (USD)' })
      await purchasePanel.locator('#paymentMethod').selectOption({ label: 'cash' })
      await purchasePanel.getByRole('radio', { name: 'Pay later' }).check()
      assert.equal(await purchasePanel.locator('#dueOn').inputValue(), today)
      await page.locator('button[value="purchase-start"]').click()
      await waitVisible(page, purchasePanel.locator('#quantity'), 'purchase form disappeared')
      assert.equal(await purchasePanel.locator('#reference').inputValue(), 'PO-1')
      await page.locator('button[value="consumption-start"]').click()
      await page.locator('section[aria-label="Record or correct consumption"] #reason').fill('Test')
      await page.getByRole('button', { name: 'Discard draft' }).click()
      assert.equal(await page.locator('button[value="consumption-start"]').innerText(), 'Record or correct consumption')
      await page.getByRole('button', { name: 'Resume purchase' }).click()
      assert.equal(await purchasePanel.locator('#quantity').inputValue(), '3')
      await verifyInterruptedReview(page, purchasePanel, 'purchase', '3', today)
      await purchasePanel.locator('button[value="purchase-review"]').click()
      await wait(page, `document.body.innerText.includes('Review purchase') && document.body.innerText.includes('This creates a supplier bill and adds a FIFO stock lot.') && document.body.innerText.includes('3 units') && document.body.innerText.includes('15.00 USD')`, 'purchase review missing')
      await page.getByRole('region', { name: 'Review purchase' }).getByRole('button', { name: 'Close' }).click()
      await page.getByRole('button', { name: 'Resume purchase' }).click()
      await verifyLostStockConfirmation(page, dbPath, workspace, 'purchase')
      await wait(page, `document.body.innerText.includes('Purchase recorded') && document.body.innerText.includes('The purchase and stock lot were recorded.')`, 'purchase was not recorded')
      await page.getByRole('region', { name: 'Purchase recorded' }).getByRole('link', { name: 'View supplier bill' }).click()
      await wait(page, `document.body.innerText.includes('Supplier bill') && document.body.innerText.includes('15.00 USD') && document.body.innerText.includes('Record payment')`, 'purchase supplier bill missing')
      await go(page, detailURL)
      await wait(page, `document.body.innerText.includes('Available quantity: 3 units') && document.body.innerText.includes('Purchases') && document.body.innerText.includes('Stock supplier') && document.body.innerText.includes('PO-1') && document.body.innerText.includes('5.00 USD')`, 'purchase history missing')

      await page.locator('button[value="consumption-start"]').focus()
      await page.keyboard.press('Enter')
      const consumptionPanel = page.locator('section[aria-label="Record or correct consumption"]')
      await waitVisible(page, consumptionPanel.locator('#quantity'), 'consumption form unavailable')
      await consumptionPanel.locator('#quantity').fill('2')
      await consumptionPanel.getByRole('button', { name: 'Close' }).click()
      await page.getByRole('button', { name: 'Resume consumption' }).click()
      assert.equal(await consumptionPanel.locator('#quantity').inputValue(), '2')
      await consumptionPanel.locator('#effectiveOn').fill(today)
      await consumptionPanel.locator('#reason').fill('Job use')
      await consumptionPanel.locator('#categoryId').selectOption({ label: 'Supplies' })
      await consumptionPanel.locator('select[name="classification"]').selectOption('variable')
      await verifyInterruptedReview(page, consumptionPanel, 'consumption', '2', today)
      await consumptionPanel.locator('button[value="consumption-review"]').click()
      await wait(page, `document.body.innerText.includes('Review consumption') && document.body.innerText.includes('FIFO expense') && document.body.innerText.includes('10.00 USD') && document.body.innerText.includes('1 units')`, 'consumption review missing')
      await verifyLostStockConfirmation(page, dbPath, workspace, 'consumption')
      await wait(page, `document.body.innerText.includes('Stock consumption recorded') && document.body.innerText.includes('The consumption and classified expense were recorded.')`, 'consumption was not recorded')
      await go(page, detailURL)
      await wait(page, `document.body.innerText.includes('Available quantity: 1 units') && document.body.innerText.includes('Consumption history') && document.body.innerText.includes('Job use') && document.body.innerText.includes('Variable') && document.body.innerText.includes('10.00 USD')`, 'consumption history missing')

      await page.locator('button[value="consumption-start"]').focus()
      await page.keyboard.press('Enter')
      const correctionPanel = page.locator('section[aria-label="Record or correct consumption"]')
      await waitVisible(page, correctionPanel.locator('#quantity'), 'consumption correction form unavailable')
      const originalOption = await correctionPanel.locator('select[name="consumptionId"] option:not([value=""])').first().getAttribute('value')
      assert.ok(originalOption, 'consumption original missing')
      const action = correctionPanel.locator('select[name="consumptionId"]')
      const classification = correctionPanel.locator('select[name="classification"]')
      await correctionPanel.locator('#quantity').fill('1')
      await correctionPanel.locator('#categoryId').selectOption({ label: 'Supplies' })
      await classification.selectOption('fixed')
      await correctionPanel.locator('#effectiveOn').fill('2024-01-01')
      await correctionPanel.locator('#reason').fill('Another use')
      await action.selectOption(originalOption)
      assert.equal(await correctionPanel.locator('#quantity, #categoryId, [name="classification"]').count(), 0)
      assert.match(await correctionPanel.innerText(), /Original consumption[\s\S]*Job use[\s\S]*returns 2 units to stock and reverses the original expense/)
      assert.equal(await correctionPanel.locator('#effectiveOn').inputValue(), '')
      assert.equal(await correctionPanel.locator('#reason').inputValue(), '')
      await correctionPanel.locator('#effectiveOn').fill(today)
      await correctionPanel.locator('#reason').fill('Corrected use')
      await action.selectOption('')
      assert.equal(await correctionPanel.locator('#quantity').inputValue(), '1')
      assert.equal(await correctionPanel.locator('#categoryId option:checked').innerText(), 'Supplies')
      assert.equal(await classification.inputValue(), 'fixed')
      assert.equal(await correctionPanel.locator('#effectiveOn').inputValue(), '2024-01-01')
      assert.equal(await correctionPanel.locator('#reason').inputValue(), 'Another use')
      await action.selectOption(originalOption)
      assert.equal(await correctionPanel.locator('#effectiveOn').inputValue(), today)
      assert.equal(await correctionPanel.locator('#reason').inputValue(), 'Corrected use')
      await correctionPanel.locator('button[value="consumption-review"]').click()
      await wait(page, `document.body.innerText.includes('Review consumption') && document.body.innerText.includes('Original consumption') && document.body.innerText.includes('Original expense to reverse') && document.body.innerText.includes('10.00 USD')`, 'consumption correction review missing')
      await page.locator('button[value="consumption-confirm"]').click()
      await wait(page, `document.body.innerText.includes('Stock consumption recorded') && document.body.innerText.includes('The consumption was corrected.')`, 'consumption correction was not recorded')
      await go(page, detailURL)
      await wait(page, `document.body.innerText.includes('Available quantity: 3 units') && document.body.innerText.includes('Corrected consumption') && document.body.innerText.includes('Compensating correction') && document.body.innerText.includes('Corrected use') && document.body.innerText.includes('10.00 USD')`, 'consumption correction history missing')

      await go(readerPage, detailURL)
      await wait(readerPage, `document.body.innerText.includes('Available quantity: 3 units') && document.body.innerText.includes('Corrected use')`, 'reader cannot see stock history')
      const readerText = await bodyText(readerPage)
      assert.ok(!readerText.includes('Record purchase') && !readerText.includes('Record or correct consumption') && !readerText.includes('Record sale'), 'reader saw inventory mutation controls')
      await assertNoOverflow(readerPage, 'read-only inventory view overflowed at 390px')
      await assertNoOverflow(page, 'inventory purchase and consumption journey overflowed at 390px')

      // Same-day consumption locks earlier FIFO costs, so buy a different item.
      const secondItem = withDb(dbPath, db => {
        const id = insertId(db, `INSERT INTO catalog_entries(workspace_id,name) VALUES (?,'Replacement supplies') RETURNING id`, workspace)
        runSql(db, `INSERT INTO inventory_stock(workspace_id,entry_id,unit,threshold,opening_on,revision) VALUES (?,?,'units',NULL,'2020-01-01',1)`, workspace, id)
        return encodeKey('catalog_entry', id)
      })
      await go(page, `${origin}/workspaces/${workspace}/catalog?entry=${secondItem}`)
      await page.locator('button[value="purchase-start"]').click()
      await purchasePanel.locator('#supplierId').selectOption({ label: 'Stock supplier' })
      await purchasePanel.locator('#quantity').fill('3')
      await purchasePanel.locator('#unitCost').fill('1.23')
      await purchasePanel.locator('#currency').selectOption('USD')
      await purchasePanel.locator('#effectiveOn').fill(today)
      await purchasePanel.locator('#categoryId').selectOption({ label: 'Supplies' })
      await purchasePanel.locator('#dueOn').fill(today)
      await purchasePanel.locator('button[value="purchase-review"]').click()
      const preview = page.getByRole('region', { name: 'Review purchase' })
      await waitVisible(page, preview.getByText('Due date', { exact: true }), 'credit review missing')
      assert.equal(await preview.getByText('Account', { exact: true }).count(), 0)
      await preview.getByRole('button', { name: 'Edit draft' }).click()
      await purchasePanel.getByRole('radio', { name: 'Pay now' }).check()
      await purchasePanel.locator('#accountId').selectOption({ label: 'Cash (USD)' })
      await purchasePanel.locator('#paymentMethod').selectOption({ label: 'cash' })
      await purchasePanel.getByRole('radio', { name: 'Pay later' }).check()
      await purchasePanel.getByRole('radio', { name: 'Pay now' }).check()
      await purchasePanel.locator('button[value="purchase-review"]').click()
      await waitVisible(page, preview.getByText('Account', { exact: true }), 'immediate review missing')
      assert.equal(await preview.getByText('Due date', { exact: true }).count(), 0)
      assert.ok((await preview.innerText()).includes('3.69 USD'))
      await preview.getByRole('button', { name: 'Confirm purchase' }).click()
      await page.getByRole('region', { name: 'Purchase recorded' }).getByRole('link', { name: 'View account movement' }).click()
      await wait(page, `location.hash.startsWith('#movement-') && document.getElementById(location.hash.slice(1))?.innerText.includes('3.69')`, 'purchase link did not open the 3.69 debit')
      assert.equal(withDb(dbPath, db => db.prepare('SELECT SUM(amount_minor) AS balance FROM finance_account_movements WHERE workspace_id=?').get(workspace).balance), 631)
      assert.equal(withDb(dbPath, db => db.prepare('SELECT SUM(amount_minor) AS count FROM finance_payable_payments WHERE workspace_id=?').get(workspace).count), 369)
    } finally {
      await context.close()
      await readerContext.close()
    }
  }, true, options)
}

test('SSR inventory purchase consumption and correction journey', { timeout: 900_000 }, async () => {
  await inventoryPurchaseConsumptionJourney('root')
})

test('SSR inventory purchase consumption and correction journey generated Finance+Inventory', { timeout: 900_000 }, async () => {
  await inventoryPurchaseConsumptionJourney('generated-finance', { capabilities: 'Core,Identity,Agent,Clients,Catalog,Transactions,Files,Finance,Inventory' })
})

test('SSR onboarding scoped access', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, dbPath) => {
    const { workspace, own, other, foreignWorkspace, foreign } = withDb(dbPath, db => {
      const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id
      const now = new Date().toISOString()
      const own = insertId(db, `INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at, created_by_user_id) VALUES (?, 'Owned onboarding client', 1, ?, ?, (SELECT id FROM users WHERE email = ?)) RETURNING id`, workspace, now, now, member)
      const other = insertId(db, `INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at, created_by_user_id) VALUES (?, 'Hidden onboarding client', 1, ?, ?, (SELECT id FROM users WHERE email = ?)) RETURNING id`, workspace, now, now, owner)
      const foreignWorkspace = insertId(db, `INSERT INTO workspaces (name, created_at) VALUES ('Other workspace', ?) RETURNING id`, now)
      const foreign = insertId(db, `INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at, created_by_user_id) VALUES (?, 'Foreign onboarding client', 1, ?, ?, (SELECT id FROM users WHERE email = ?)) RETURNING id`, foreignWorkspace, now, now, member)
      runSql(db, `UPDATE workspace_roles SET grants = '[{"Permission":"workspace:read"},{"Permission":"clients:read","Conditions":["created_by_current_member"]},{"Permission":"onboarding:read","Conditions":["created_by_current_member"]},{"Permission":"onboarding:update","Conditions":["created_by_current_member"]}]' WHERE workspace_id = ? AND id = 'browser-member'`, workspace)
      return { workspace, own, other, foreignWorkspace, foreign }
    })
    const [context, page] = await openTab(origin, member, { width: 320, height: 800 })
    try {
      const path = (workspaceID, client) => `/workspaces/${workspaceID}/clients/${encodeKey('client', client)}`
      await go(page, origin + path(workspace, own))
      await waitVisible(page, '#onboarding-heading')
      await wait(page, `document.documentElement.scrollWidth <= innerWidth`, 'owned client overflows at 320px')
      await page.locator(`details:has(#onboarding-agreement-external) > summary`).focus()
      await page.keyboard.press('Enter')
      await page.locator('#onboarding-agreement-external').fill('scoped agreement reference')
      await page.locator(`form:has(#onboarding-agreement-external) button`).click()
      await wait(page, `document.body.textContent.includes('scoped agreement reference')`, 'owned agreement was not visible after save')
      await go(page, origin + path(workspace, other))
      assert.equal(await page.evaluate(() => document.body.textContent.includes('Hidden onboarding client') || !!document.querySelector('#onboarding-heading')), false, "another member's client is visible")
      await go(page, origin + path(foreignWorkspace, foreign))
      assert.equal(await page.evaluate(() => document.body.textContent.includes('Foreign onboarding client') || !!document.querySelector('#onboarding-heading')), false, 'foreign workspace client is visible')
      await go(page, origin + path(workspace, own))
      await waitVisible(page, '#onboarding-heading')
      await page.setViewportSize({ width: 1440, height: 900 })
      await page.locator(`details:has(#onboarding-payment-external) > summary`).click()
      await page.locator('#onboarding-payment-external').fill('should not save after revocation')
      withDb(dbPath, db => {
        runSql(db, `UPDATE workspace_roles SET grants = '[{"Permission":"workspace:read"},{"Permission":"clients:read","Conditions":["created_by_current_member"]},{"Permission":"onboarding:read","Conditions":["created_by_current_member"]}]' WHERE workspace_id = ? AND id = 'browser-member'`, workspace)
      })
      await page.locator(`form:has(#onboarding-payment-external) button`).click()
      await waitVisible(page, page.locator('[role="alert"]:not([data-ui-sdk-announcer])').first())
      await go(page, origin + path(workspace, own))
      await waitVisible(page, '#onboarding-heading')
      assert.equal(await page.evaluate(() => document.body.textContent.includes('should not save after revocation') || !!document.querySelector('form input[name="operation"][value="onboarding"]')), false, 'revoked mutation saved or controls remained available')
    } finally {
      await context.close()
    }
  }, true)
})

test('SSR onboarding journey', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, dbPath) => {
    const { workspace, client } = withDb(dbPath, db => {
      const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id
      const now = new Date().toISOString()
      const client = insertId(db, `INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, 'Onboarding fixture', 1, ?, ?) RETURNING id`, workspace, now, now)
      runSql(db, `UPDATE workspace_roles SET grants = '[{"Permission":"workspace:read"},{"Permission":"clients:read"},{"Permission":"onboarding:read"}]' WHERE workspace_id = ? AND id = 'browser-member'`, workspace)
      return { workspace, client }
    })
    const clientPath = `/workspaces/${workspace}/clients/${encodeKey('client', client)}`
    const [context, page] = await openTab(origin, owner, { width: 390, height: 844, javaScript: true })
    const [wideContext, wide] = await openTab(origin, member, { width: 1440, height: 900, javaScript: true })
    try {
      await go(page, origin + clientPath, { timeout: 60000 })
      await waitVisible(page, '#onboarding-heading')
      assert.ok((await page.evaluate(() => document.body.textContent)).includes('Record both agreement and payment'), 'missing blocked reason')
      await page.locator(`details:has(#onboarding-agreement-external) > summary`).focus()
      await page.keyboard.press('Enter')
      await page.locator('#onboarding-agreement-external').fill('signed agreement reference')
      await page.locator(`form:has(#onboarding-agreement-external) button`).click()
      await wait(page, `document.body.textContent.includes('signed agreement reference')`, 'agreement attestation was not saved')
      assert.ok((await page.evaluate(() => document.body.textContent)).includes('Record both agreement and payment'), 'partial state missing blocked reason')
      await page.locator(`details:has(#onboarding-payment-external) > summary`).click()
      await page.locator('#onboarding-transaction').fill('invalid-reference')
      await page.locator(`form:has(#onboarding-transaction) button`).click()
      await waitVisible(page, page.locator('[role="alert"]:not([data-ui-sdk-announcer])').first())
      assert.equal(await page.evaluate(() => document.querySelector('#onboarding-transaction')?.value), 'invalid-reference', 'error lost the evidence draft')
      await go(page, origin + clientPath)
      await page.locator(`details:has(#onboarding-payment-external) > summary`).click()
      await page.locator('#onboarding-payment-external').fill('receipt reference')
      await page.locator(`form:has(#onboarding-payment-external) button`).click()
      await waitVisible(page, `input[name="confirm"]`)
      assert.ok((await page.evaluate(() => document.body.textContent)).includes('Ready to activate'), 'ready state missing')
      await page.locator(`input[name="confirm"]`).click()
      await page.locator(`form:has(input[name="confirm"]) button`).click()
      await waitVisible(page, page.locator('li', { hasText: 'Welcome materials' }).getByRole('button', { name: 'Record as reviewed' }))
      await page.locator('li', { hasText: 'Welcome materials' }).getByRole('button', { name: 'Record as reviewed' }).click()
      await page.locator('li', { hasText: 'Orientation' }).getByRole('button', { name: 'Record as reviewed' }).click()
      await wait(page, `document.body.textContent.includes('Completed')`, 'completed state missing')
      await page.locator('li', { hasText: 'Agreement evidence' }).getByRole('button', { name: 'Revoke attestation' }).click()
      await wait(page, `document.body.textContent.includes('Needs review')`, 'revocation state missing')
      await page.setViewportSize({ width: 320, height: 800 })
      await wait(page, `innerWidth === 320 && document.documentElement.scrollWidth <= innerWidth`, 'review state overflows at 320px')
      await assertNoOverflow(page, 'mobile overflow')
      await go(wide, origin + clientPath)
      await waitVisible(wide, '#onboarding-heading')
      assert.equal(await wide.getByRole('button', { name: 'Record attestation' }).count(), 0, 'reader has onboarding mutation form')
    } finally {
      await context.close()
      await wideContext.close()
    }
  }, true)
})

test('SSR reply sources native journey', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, dbPath) => {
    const { workspace, entryID } = withDb(dbPath, db => {
      const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id
      const adminID = insertId(db, `INSERT INTO users(email,password_hash,email_verified_at,created_at) SELECT 'reply-admin@example.invalid',password_hash,email_verified_at,'2026-01-01' FROM users WHERE email=? RETURNING id`, owner)
      runSql(db, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES(?,?,'admin','2026-01-01')`, workspace, adminID)
      const entryID = insertId(db, `INSERT INTO catalog_entries(workspace_id,name,duration_minutes,archived_at) VALUES(?,?,NULL,NULL) RETURNING id`, workspace, 'Initial consultation')
      runSql(db, `INSERT INTO catalog_prices(entry_id,mode,amount,currency,variant,eligibility) VALUES(?,'manual',NULL,'USD','Standard','')`, entryID)
      return { workspace, entryID }
    })
    const path = `/workspaces/${workspace}/settings/reply-sources`
    const [ownerContext, ownerPage] = await openTab(origin, owner, { javaScript: true })
    const [adminContext, adminPage] = await openTab(origin, 'reply-admin@example.invalid', { javaScript: true })
    const [enhancedContext, enhancedPage] = await openTab(origin, owner, { javaScript: true })
    const [restrictedContext, restrictedPage] = await openTab(origin, member)
    try {
      await go(ownerPage, origin + path)
      await waitVisible(ownerPage, '#new-question')
      await ownerPage.locator('#new-question').focus()
      await ownerPage.keyboard.press('Tab')
      assert.equal(await ownerPage.evaluate(() => document.activeElement?.id), 'new-answer-text', 'keyboard focus did not advance from question to answer')
      await ownerPage.locator('#new-question').fill('Opening hours?')
      await ownerPage.locator('#new-answer-text').fill('Open weekdays.')
      await ownerPage.locator(`button:has-text("Save draft")`).click()
      await wait(ownerPage, `document.body.innerText.includes('Opening hours?') && document.body.innerText.includes('Draft') && document.body.innerText.includes('Open weekdays.')`, 'draft preview unavailable')
      await ownerPage.locator(`button:has-text("Approve this version")`).click()
      await wait(ownerPage, `document.body.innerText.includes('Approved')`, 'owner approval missing')

      await go(adminPage, origin + path)
      await wait(adminPage, `document.body.innerText.includes('Opening hours?') && document.body.innerText.includes('Approved')`, 'admin cannot view approved source')
      await adminPage.locator(`article textarea[name=answer]`).fill('Open Monday.')
      await adminPage.locator(`article button:has-text("Save draft")`).click()
      await wait(adminPage, `document.body.innerText.includes('Stale') && document.body.innerText.includes('Open Monday.')`, 'edited content did not become stale')
      await adminPage.locator(`button:has-text("Approve this version")`).click()
      await wait(adminPage, `document.body.innerText.includes('Approved')`, 'admin reapproval failed')
      await adminPage.locator(`button:has-text("Archive")`).click()
      await wait(adminPage, `document.body.innerText.includes('Archived')`, 'archive failed')

      await go(enhancedPage, origin + path)
      await waitVisible(enhancedPage, '#fact')
      await enhancedPage.locator('#fact').selectOption({ label: 'Initial consultation — Standard' })
      await enhancedPage.locator(`button:has-text("Add fact")`).click()
      await wait(enhancedPage, `document.body.innerText.includes('Draft') && document.body.innerText.includes('Initial consultation') && document.body.innerText.includes('Standard')`, 'catalog fact draft unavailable')
      await enhancedPage.locator(`button:has-text("Approve this version")`).click()
      await wait(enhancedPage, `document.body.innerText.includes('Approved')`, 'catalog fact approval failed')
      withDb(dbPath, db => runSql(db, `UPDATE catalog_prices SET variant='Changed' WHERE entry_id=?`, entryID))
      await go(enhancedPage, origin + path)
      await wait(enhancedPage, `document.body.innerText.includes('Stale') && document.body.innerText.includes('Content changed or is no longer available')`, 'catalog change did not stale approval')
      await enhancedPage.locator(`button:has-text("Approve this version")`).click()
      await wait(enhancedPage, `document.body.innerText.includes('Approved') && document.body.innerText.includes('Changed')`, 'catalog fact reapproval failed')

      await go(restrictedPage, origin + path)
      await wait(restrictedPage, `document.body.innerText.includes('You cannot access reply sources.')`, 'restricted user not denied')
      assert.equal(await restrictedPage.evaluate(() => document.body.innerText.includes('Opening hours?') || !!document.querySelector('input[name=question]')), false, 'restricted user saw source or controls')
      await assertNoOverflow(adminPage, 'reply sources overflowed at 375px')
    } finally {
      await ownerContext.close()
      await adminContext.close()
      await enhancedContext.close()
      await restrictedContext.close()
    }
  }, true)
})

test('SSR review cases conditional client scope', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, dbPath) => {
    const { workspace, ownClient, hiddenCase, ownCase, otherWorkspace } = withDb(dbPath, db => {
      const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id
      runSql(db, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, `[{"Permission":"workspace:read"},{"Permission":"clients:read","Conditions":["created_by_current_member"]},{"Permission":"review_cases:read","Conditions":["assigned_to_current_member"]}]`, workspace)
      const memberID = db.prepare(`SELECT id FROM users WHERE email = ?`).get(member).id
      const ownerID = db.prepare(`SELECT id FROM users WHERE email = ?`).get(owner).id
      const ownClient = insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Own client', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') RETURNING id`, workspace, memberID)
      const hiddenClient = insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Hidden client', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') RETURNING id`, workspace, ownerID)
      const ownCase = insertId(db, `INSERT INTO review_cases (workspace_id, client_id, assignee_id, created_by_user_id, reason, next_action, request_key, created_at) VALUES (?, ?, ?, ?, 'Own case', 'Call', 'own', '2026-01-01T00:00:00Z') RETURNING id`, workspace, ownClient, memberID, ownerID)
      const hiddenCase = insertId(db, `INSERT INTO review_cases (workspace_id, client_id, assignee_id, created_by_user_id, reason, next_action, request_key, created_at) VALUES (?, ?, ?, ?, 'Hidden case', 'Call', 'hidden', '2026-01-01T00:00:00Z') RETURNING id`, workspace, hiddenClient, memberID, ownerID)
      const otherWorkspace = insertId(db, `INSERT INTO workspaces (name, created_at) VALUES ('Other workspace', '2026-01-01T00:00:00Z') RETURNING id`)
      return { workspace, ownClient, hiddenCase, ownCase, otherWorkspace }
    })
    const root = `${origin}/workspaces/${workspace}`
    const [context, page] = await openTab(origin, member)
    try {
      await go(page, `${root}/clients/${encodeKey('client', ownClient)}`)
      await wait(page, `document.body.innerText.includes('Own client') && document.body.innerText.includes('Own case')`, 'own client and case unavailable')
      await go(page, `${root}/review-cases`)
      assert.equal(await page.evaluate(() => document.body.innerText.includes('Own case · Own client') && !document.body.innerText.includes('Hidden client') && !document.body.innerText.includes('Hidden case')), true, 'conditional case list leaked another client')
      await go(page, `${root}/review-cases/${encodeKey('review_case', hiddenCase)}`)
      await wait(page, `document.body.innerText.includes('Case unavailable')`, 'other client case was not denied')
      await go(page, `${origin}/workspaces/${otherWorkspace}/review-cases/${encodeKey('review_case', ownCase)}`)
      assert.equal(await page.evaluate(() => document.body.innerText.includes('Own case') || document.body.innerText.includes('Hidden case')), false, 'other workspace leaked case data')
      withDb(dbPath, db => runSql(db, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, `[{"Permission":"workspace:read"},{"Permission":"clients:read","Conditions":["created_by_current_member"]}]`, workspace))
      await go(page, `${root}/review-cases/${encodeKey('review_case', ownCase)}`)
      await wait(page, `document.body.innerText.includes('Case unavailable')`, 'revoked case access was not denied')
      assert.equal(await page.evaluate(() => document.body.innerText.includes('Own case')), false, 'revoked access leaked case')
    } finally {
      await context.close()
    }
  }, true)
})

test('SSR review case wide keyboard and denied', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, dbPath) => {
    const { workspace, client, caseID } = withDb(dbPath, db => {
      const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id
      const client = insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) SELECT ?, id, 'Case fixture', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z' FROM users WHERE email = ? RETURNING id`, workspace, owner)
      const caseID = insertId(db, `INSERT INTO review_cases (workspace_id, client_id, assignee_id, created_by_user_id, reason, next_action, request_key, created_at) SELECT ?, ?, id, id, 'Wide case', 'Call', 'fixture', '2026-01-01T00:00:00Z' FROM users WHERE email = ? RETURNING id`, workspace, client, owner)
      return { workspace, client, caseID }
    })
    const root = `${origin}/workspaces/${workspace}`
    const casePath = `${root}/review-cases/${encodeKey('review_case', caseID)}`
    const [wideContext, wide] = await openTab(origin, owner, { width: 1440, height: 900 })
    const [conflictContext, conflict] = await openTab(origin, owner, { width: 1440, height: 900 })
    const [deniedContext, denied] = await openTab(origin, member, { width: 1440, height: 900 })
    try {
      await go(wide, `${root}/review-cases`)
      let focused = false
      for (let i = 0; i < 80; i++) {
        await wide.keyboard.press('Tab')
        if (await wide.evaluate(() => document.activeElement?.tagName === 'A' && document.activeElement.textContent.trim() === 'Wide case · Case fixture')) {
          focused = await wide.evaluate(() => document.activeElement.matches(':focus-visible'))
          break
        }
      }
      assert.equal(focused, true, 'case link did not receive visible keyboard focus')
      await wide.keyboard.press('Enter')
      await waitVisible(wide, wide.getByRole('dialog', { name: 'Review case' }))
      await wait(wide, `document.body.innerText.includes('Wide case')`, 'keyboard case navigation failed')
      await assertNoOverflow(wide, 'wide page overflow')
      await go(conflict, casePath + '/resolve')
      await conflict.locator(`textarea[name="note"]`).fill('Second draft')
      await wide.locator(`a:has-text("Resolve case")`).click()
      await wide.locator(`textarea[name="note"]`).fill('First resolution')
      await wide.getByRole('button', { name: 'Review resolution' }).click()
      await wide.getByRole('button', { name: 'Edit resolution' }).click()
      assert.equal(await wide.locator('[name=note]').inputValue(), 'First resolution')
      await wide.getByRole('button', { name: 'Review resolution' }).click()
      await wide.locator(`button:has-text("Resolve case")`).click()
      await wait(wide, `document.body.innerText.includes('First resolution')`, 'first resolution missing')
      await conflict.getByRole('button', { name: 'Review resolution' }).click()
      await conflict.locator(`button:has-text("Resolve case")`).click()
      await waitVisible(conflict, conflict.locator('[role="alert"]:not([data-ui-sdk-announcer])').first())
      assert.equal(await conflict.evaluate(() => document.querySelector('[name=note]').value), 'Second draft', 'conflict did not preserve draft')
      await wait(conflict, `document.body.innerText.includes('First resolution')`, 'conflict did not show current resolution')
      assert.equal(await conflict.evaluate(() => !!document.querySelector('button[type=submit]')), false, 'resolved case offered an impossible retry')
      await go(denied, casePath)
      await wait(denied, `document.body.innerText.includes('Case unavailable')`, 'permission denied state missing')
      assert.equal(await denied.evaluate(() => document.body.innerText.includes('Wide case')), false, 'denied case leaked content')
      let spanishCase
      withDb(dbPath, db => {
        runSql(db, `UPDATE users SET locale = 'es' WHERE email = ?`, owner)
        spanishCase = insertId(db, `INSERT INTO review_cases (workspace_id, client_id, assignee_id, created_by_user_id, reason, next_action, request_key, created_at) SELECT ?, ?, id, id, 'Consulta', 'Llamar', 'spanish', '2026-01-01T00:00:00Z' FROM users WHERE email = ? RETURNING id`, workspace, client, owner)
      })
      const [spanishContext, spanish] = await openTab(origin, owner, { width: 375, height: 812 })
      try {
        await go(spanish, `${root}/review-cases/${encodeKey('review_case', spanishCase)}/resolve`)
        await wait(spanish, `document.body.innerText.includes('Resolver caso')`, 'Spanish resolution form missing')
        await spanish.locator(`textarea[name="note"]`).fill(' ')
        await spanish.locator(`button:has-text("Revisar resolución")`).click()
        await waitVisible(spanish, spanish.locator('[role="alert"]:not([data-ui-sdk-announcer])').first())
        assert.equal(await spanish.evaluate(() => document.documentElement.lang === 'es' && document.body.innerText.includes('Revisa los datos') && document.querySelector('[name=note]').value === ' '), true, 'Spanish validation did not preserve the draft')
      } finally {
        await spanishContext.close()
      }
    } finally {
      await wideContext.close()
      await conflictContext.close()
      await deniedContext.close()
    }
  }, true)
})

test('SSR review cases JavaScript', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, dbPath) => {
    const { workspace, client, entry } = withDb(dbPath, db => {
      const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id
      const client = insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) SELECT ?, id, 'Case fixture', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z' FROM users WHERE email = ? RETURNING id`, workspace, owner)
      const entry = insertId(db, `INSERT INTO client_timeline_entries (workspace_id, client_id, author_id, entry_type, text, created_at) SELECT ?, ?, id, 'note', 'Synthetic question', '2026-01-01T00:00:00Z' FROM users WHERE email = ? RETURNING id`, workspace, client, owner)
      return { workspace, client, entry }
    })
    const root = `${origin}/workspaces/${workspace}`
    const [context, page] = await openTab(origin, owner, { javaScript: true })
    try {
      await go(page, `${root}/review-cases`)
      await wait(page, `document.body.innerText.includes('No cases match these filters.')`, 'empty queue missing')
      await go(page, `${root}/clients/${encodeKey('client', client)}`)
      const createFromEntry = page.getByRole('link', { name: 'Create case from this entry' })
      const destination = await createFromEntry.getAttribute('href')
      await context.clearCookies({ name: 'session' })
      await createFromEntry.click()
      await page.waitForURL(url => url.pathname === '/login')
      assert.equal(new URL(page.url()).searchParams.get('return_to'), destination)
      await waitForSignIn(page)
      await page.locator('#email').fill(owner)
      await page.locator('#password').fill(password)
      await page.locator('form:has(#email) button[type="submit"]').click()
      await waitVisible(page, page.getByText('Source: linked client timeline entry'))
      await page.locator(`textarea[name="reason"]`).fill('Needs staff review')
      await page.locator(`textarea[name="nextAction"]`).fill('Call client')
      await page.locator(`button:has-text("Create case")`).click()
      await wait(page, `document.body.innerText.includes('Needs staff review')`, 'created case missing')
      await page.locator(`a:has-text("Needs staff review")`).click()
      await wait(page, `document.body.innerText.includes('View source entry')`, 'source link missing')
      const queue = `/workspaces/${workspace}/engagements/actions?category=reviewCases&page=2`
      const detail = new URL(page.url())
      detail.searchParams.set('returnTo', queue)
      await go(page, detail.href)
      await context.clearCookies({ name: 'session' })
      await page.locator(`a:has-text("Resolve case")`).click()
      await page.waitForURL(url => url.pathname === '/login')
      await waitForSignIn(page)
      await page.locator('#email').fill(owner)
      await page.locator('#password').fill(password)
      await page.locator('form:has(#email) button[type="submit"]').click()
      const cancel = page.getByRole('link', { name: 'Back to case', exact: true })
      assert.equal(new URL(await cancel.getAttribute('href'), origin).searchParams.get('returnTo'), queue)
      await page.locator(`textarea[name="note"]`).fill(' ')
      await page.getByRole('button', { name: 'Review resolution' }).click()
      await waitVisible(page, page.locator('[role="alert"]:not([data-ui-sdk-announcer])').first())
      assert.ok((await page.evaluate(() => document.querySelector('[name=note]').value)).includes(' '), 'invalid note draft was lost')
      await page.locator(`textarea[name="note"]`).fill('Called client')
      await page.getByRole('button', { name: 'Review resolution' }).click()
      assert.ok((await page.getByRole('dialog').innerText()).includes('Case fixture'))
      await page.locator(`button:has-text("Resolve case")`).click()
      await waitVisible(page, page.getByRole('heading', { name: 'Review case', exact: true }))
      await wait(page, `document.body.innerText.includes('Called client')`, 'resolution missing')
      assert.equal(await page.getByRole('link', { name: 'Back to action queue' }).getAttribute('href'), queue)
      await page.locator(`a:has-text("View source entry")`).click()
      await waitVisible(page, `#timeline-${encodeKey('client_timeline_entry', entry)}`)
      await assertNoOverflow(page, 'mobile overflow')
    } finally {
      await context.close()
    }
  }, true)
})

test('generated action recovery respects system, light, and dark themes', { timeout: 900_000 }, async () => {
  await appFixture('generated-full', false, async (origin, dbPath) => {
    const { workspace, engagement } = withDb(dbPath, db => {
      const user = db.prepare('SELECT id FROM users WHERE email = ?').get(owner).id
      const workspace = db.prepare('SELECT workspace_id AS id FROM workspace_members WHERE user_id = ?').get(user).id
      const client = insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Recovery client', 1, '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z') RETURNING id`, workspace, user)
      const stage = insertId(db, `INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Open', 'open', 1) RETURNING id`, workspace)
      const engagement = insertId(db, `INSERT INTO engagements (workspace_id, client_id, stage_id, name, notes) VALUES (?, ?, ?, 'Recovery work', '') RETURNING id`, workspace, client, stage)
      runSql(db, `INSERT INTO engagement_next_actions (workspace_id, engagement_id, action_text, due_date, owner_id, version) VALUES (?, ?, 'Review action', '2020-01-01', ?, 1)`, workspace, engagement, user)
      return { workspace, engagement }
    })
    const [context, page] = await openTab(origin, owner, { javaScript: true })
    try {
      for (const [saved, expected] of [['system', 'brand'], ['light', 'brand-light'], ['dark', 'brand-dark']]) {
        withDb(dbPath, db => runSql(db, 'UPDATE users SET theme = ? WHERE email = ?', saved, owner))
        await go(page, `${origin}/workspaces/${workspace}/engagements/actions`)
        await page.getByRole('button', { name: 'Reschedule', exact: true }).waitFor({ state: 'visible' })
        withDb(dbPath, db => runSql(db, 'UPDATE engagement_next_actions SET version = version + 1 WHERE workspace_id = ? AND engagement_id = ?', workspace, engagement))
        await page.getByRole('button', { name: 'Reschedule', exact: true }).click()
        await waitVisible(page, page.locator('[role="alert"]:not([data-ui-sdk-announcer])').filter({ hasText: 'This action changed or is no longer available.' }).first())
        assert.equal(await page.locator('html').getAttribute('data-theme'), expected)
        assert.ok(await page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--shadcn-primary').trim()), `${saved} recovery lacks theme colors`)
      }
      const unavailable = `${origin}/workspaces/${workspace}/engagements/${encodeKey('engagement', 999999)}`
      const queueReturn = `/workspaces/${workspace}/engagements/actions?filter=today&owner=unassigned&category=actions&page=2`
      await go(page, `${unavailable}?returnTo=${encodeURIComponent(queueReturn)}`)
      await wait(page, `document.body.innerText.includes('Engagement unavailable')`, 'generated denied detail unavailable')
      const deniedBack = page.getByRole('link', { name: 'Back to action queue', exact: true })
      await waitVisible(page, deniedBack)
      assert.equal(await deniedBack.getAttribute('href'), queueReturn, 'generated denied detail lost queue return')
      await go(page, `${unavailable}?returnTo=${encodeURIComponent('//evil.example/')}`)
      await wait(page, `document.body.innerText.includes('Engagement unavailable')`, 'generated denied detail unavailable')
      assert.equal(await page.getByRole('link', { name: 'Back to action queue', exact: true }).count(), 0, 'generated denied detail accepted external returnTo')
    } finally {
      await context.close()
    }
  }, true)
})

async function enterShiftTime(field, value) {
  const [hour, minute] = value.split(':')
  const period = field.locator('[data-type="dayPeriod"]')
  const twelve = await period.count()
  const displayHour = twelve ? String(Number(hour) % 12 || 12).padStart(2, '0') : hour
  await field.locator('[data-type=hour]').pressSequentially(displayHour)
  await field.locator('[data-type=minute]').pressSequentially(minute)
  if (twelve) await period.press(Number(hour) < 12 ? 'a' : 'p')
  await field.page().keyboard.press('Tab')
}

for (const app of ['root', 'generated-full']) {
  test(`SSR weekly working hours publish split shifts once in ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, dbPath) => {
      const workspace = withDb(dbPath, db => db.prepare("SELECT workspace_id AS id FROM workspace_members WHERE role='owner'").get().id)
      const home = `${origin}/workspaces/${workspace}`
      const read = id => withDb(dbPath, db => db.prepare('SELECT weekday, start_time, end_time FROM scheduling_working_hours WHERE resource_id=? ORDER BY weekday, start_time').all(id)
        .map(row => [row.weekday, row.start_time, row.end_time]))
      const expected = [1, 2, 3, 4, 5].flatMap(day => [[day, '09:00', '12:00'], [day, '13:00', '17:00']])
      expected.push([6, '10:00', '14:00'])
      for (const width of [1280, 360]) {
        const [a, b] = withDb(dbPath, db => ['A', 'B'].map(letter => {
          const id = insertId(db, 'INSERT INTO scheduling_resources (workspace_id, name) VALUES (?, ?) RETURNING id', workspace, `Studio ${letter} ${width}`)
          runSql(db, "INSERT INTO scheduling_working_hours (resource_id, weekday, start_time, end_time) VALUES (?, 6, ?, '14:00')", id, letter === 'A' ? '10:00' : '11:00')
          return id
        }))
        const context = await state.browser.newContext({ viewport: { width, height: 844 }, reducedMotion: 'reduce', hasTouch: width === 360 })
        const page = await context.newPage()
        page.setDefaultTimeout(15_000)
        const press = target => width === 360 ? target.tap() : target.press('Enter')
        const studio = page.locator('li').filter({ has: page.getByRole('heading', { name: `Studio A ${width}`, exact: true }) })
        const button = name => studio.getByRole('button', { name, exact: typeof name === 'string' })
        const capture = async step => {
          const dir = process.env.SCHEDULE_UX_EVIDENCE_DIR
          if (dir) await page.screenshot({ path: join(dir, `${app}-${step}-${width}.png`), fullPage: true })
        }
        try {
          await signIn(page, origin)
          await go(page, home)
          const schedule = page.locator('a[href$="/scheduling"]:visible').first()
          if (!await schedule.count()) await press(page.getByRole('button', { name: 'Menu', exact: true }))
          await press(schedule)
          const edit = button(/^Edit working hours/)
          await edit.waitFor()
          await waitHydrated(page)
          await press(edit)
          for (const [start, end] of [['09:00', '12:00'], ['13:00', '17:00']]) {
            await press(button('Add shift'))
            const shift = studio.locator('fieldset').last()
            await enterShiftTime(shift.locator('[data-slot=time-input]').nth(0), start)
            await enterShiftTime(shift.locator('[data-slot=time-input]').nth(1), end)
            await press(shift.getByRole('button', { name: 'Select Monday–Friday' }))
          }
          await capture('draft')
          await assertNoOverflow(page, 'shift draft overflow')
          await press(button('Review week'))
          await button('Save week').waitFor()
          await capture('review')
          assert.deepEqual(read(a), [[6, '10:00', '14:00']])
          // The next keyboard action must not race a delayed focus reset.
          await studio.evaluate(resource => {
            const observer = new MutationObserver(() => {
              if (!resource.textContent.includes('Week saved')) return
              const edit = [...resource.querySelectorAll('button:enabled')].find(el => el.textContent.startsWith('Edit working hours'))
              if (!edit) return
              window.weekSavedFocus = document.activeElement
              observer.disconnect()
            })
            observer.observe(resource, { childList: true, subtree: true, attributeFilter: ['disabled'] })
          })
          const [save] = await Promise.all([
            page.waitForRequest(request => request.postData()?.includes('replaceHidden')),
            press(button('Save week')),
          ])
          assert.equal(save.method(), 'POST')
          assert.ok(save.postData()?.includes('csrf'), 'send CSRF with the weekly hours mutation')
          await studio.getByText(/Week saved/).waitFor()
          await edit.and(page.locator(':enabled')).waitFor()
          assert.ok(await edit.evaluate(el => window.weekSavedFocus === el), 'restore focus when the saved week appears')
          assert.deepEqual(read(a), expected)
          assert.deepEqual(read(b), [[6, '11:00', '14:00']])
          await page.goto(home)
          await page.goto(home + '/scheduling')
          await edit.waitFor()
          assert.equal(await studio.getByRole('region', { name: 'Weekly working hours' }).locator('li').count(), 11)
          await capture('returned')
          await assertNoOverflow(page, 'saved week overflow')
          await waitHydrated(page)
          await press(edit)
          await press(button('Remove shift 1'))
          await press(button('Review week'))
          await button('Save week').waitFor()
          withDb(dbPath, db => runSql(db, "UPDATE scheduling_working_hours SET start_time='10:15' WHERE resource_id=? AND weekday=6", a))
          await press(button('Save week'))
          await studio.getByRole('heading', { name: /^Read-only draft/ }).waitFor()
          assert.equal(await button('Back to editing').count(), 0)
          assert.equal(await button('Save week').count(), 0)
          await press(button('Check current hours'))
          await studio.getByText('Saturday: 10:15–14:00', { exact: true }).waitFor()
          await capture('conflict')
          await press(button('Discard draft'))
          await edit.waitFor()
          assert.deepEqual(read(a), [...expected.slice(0, -1), [6, '10:15', '14:00']])
          const other = page.locator('li').filter({ has: page.getByRole('heading', { name: `Studio B ${width}`, exact: true }) })
          await press(other.getByRole('button', { name: /^Edit working hours/ }))
          await press(other.getByRole('button', { name: 'Remove shift 1', exact: true }))
          await press(other.getByRole('button', { name: 'Review week', exact: true }))
          await other.getByRole('button', { name: 'Close all days' }).waitFor()
          await press(other.getByRole('button', { name: 'Discard draft' }))
          assert.deepEqual(read(b), [[6, '11:00', '14:00']])
        } catch (error) {
          await capture('failure')
          throw error
        } finally {
          await context.close()
        }
      }
    }, true)
  })
}

test('Home opens the selected booking on the schedule', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, dbPath) => {
    const firstStart = new Date(Date.now() + 48 * 3_600_000)
    const workspace = withDb(dbPath, db => {
      const user = db.prepare('SELECT id FROM users WHERE email = ?').get(owner).id
      const workspace = db.prepare('SELECT workspace_id AS id FROM workspace_members WHERE user_id = ?').get(user).id
      const resource = insertId(db, `INSERT INTO scheduling_resources (workspace_id, name) VALUES (?, 'Studio') RETURNING id`, workspace)
      const entry = insertId(db, `INSERT INTO catalog_entries (workspace_id, name, duration_minutes) VALUES (?, 'Home appointment', 60) RETURNING id`, workspace)
      runSql(db, "UPDATE workspaces SET time_zone = 'UTC' WHERE id = ?", workspace)
      const now = firstStart.getTime()
      for (const hour of [0, 2]) {
        runSql(db, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status) VALUES (?, ?, ?, ?, ?, 'booked')`, workspace, resource, entry, timestampWithNanoseconds(new Date(now + hour * 3_600_000)), timestampWithNanoseconds(new Date(now + (hour + 1) * 3_600_000)))
      }
      return workspace
    })
    const [context, page] = await openTab(origin, owner, { width: 390, height: 844, javaScript: true })
    try {
      await go(page, `${origin}/workspaces/${workspace}`)
      const next = page.locator('section[aria-labelledby="home-next-up"] a[href*="booking="]')
      await waitVisible(page, next)
      const home = page.url()
      const target = new URL(await next.getAttribute('href'), origin)
      await next.press('Enter')
      await page.waitForURL(target.href)
      const selected = page.locator('li[aria-current="true"][id^="booking-"]')
      await waitVisible(page, selected)
      assert.equal(await selected.getAttribute('id'), `booking-${target.searchParams.get('booking')}`)
      assert.match(await selected.innerText(), /Studio/)
      assert.ok((await selected.innerText()).includes(firstStart.toISOString().slice(0, 16).replace('T', ' ')))
      await assertNoOverflow(page, 'selected booking overflowed on mobile')
      await page.goBack()
      await page.waitForURL(home)
      await waitVisible(page, next)
      target.searchParams.set('booking', '00000000-0000-4000-8000-000000000001')
      await go(page, target.href)
      await waitVisible(page, page.getByText('This booking is no longer available on the schedule.', { exact: true }))
      assert.equal(await selected.count(), 0)
    } finally {
      await context.close()
    }
  }, true)
})

async function resumeQueueItem(page, link) {
  const target = new URL(await link.getAttribute('href'), page.url())
  await page.context().clearCookies({ name: 'session' })
  await link.press('Enter')
  await page.waitForURL(url => url.pathname === '/login')
  const destination = new URL(new URL(page.url()).searchParams.get('return_to'), page.url())
  assert.equal(destination.pathname, target.pathname)
  assert.equal(destination.searchParams.get('booking'), target.searchParams.get('booking'))
  await waitForSignIn(page)
  await page.locator('#email').fill(owner)
  await page.locator('#password').fill(password)
  await page.locator('form:has(#email) button[type="submit"]').click()
  await page.waitForURL(url => url.pathname === target.pathname)
}

test('action queue shows mixed work and returns from a booking with keyboard navigation', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, dbPath) => {
    const workspace = withDb(dbPath, db => {
      const user = db.prepare('SELECT id FROM users WHERE email = ?').get(owner).id
      const workspace = db.prepare('SELECT workspace_id AS id FROM workspace_members WHERE user_id = ?').get(user).id
      const now = new Date()
      const offset = 12 - now.getUTCHours()
      const zone = offset === 0 ? 'UTC' : `Etc/GMT${offset > 0 ? '-' : '+'}${Math.abs(offset)}`
      runSql(db, 'UPDATE workspaces SET time_zone = ? WHERE id = ?', zone, workspace)
      const client = insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Mixed queue client', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') RETURNING id`, workspace, user)
      runSql(db, `INSERT INTO review_cases (workspace_id, client_id, assignee_id, created_by_user_id, reason, next_action, request_key, created_at) VALUES (?, ?, ?, ?, 'Mixed queue review', 'Call', 'mixed-queue-case', '2026-01-01T00:00:00Z')`, workspace, client, user, user)
      const resource = insertId(db, `INSERT INTO scheduling_resources (workspace_id, name) VALUES (?, 'Queue room') RETURNING id`, workspace)
      const entry = insertId(db, `INSERT INTO catalog_entries (workspace_id, name, duration_minutes) VALUES (?, 'Queue appointment', 60) RETURNING id`, workspace)
      const start = new Date(now.getTime() + 2 * 3_600_000)
      const end = new Date(start.getTime() + 3_600_000)
      runSql(db, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status) VALUES (?, ?, ?, ?, ?, 'booked')`, workspace, resource, entry, timestampWithNanoseconds(start), timestampWithNanoseconds(end))
      return workspace
    })
    const [context, page] = await openTab(origin, owner, { width: 390, height: 844, javaScript: true })
    const evidenceDir = process.env.QUEUE_UX_EVIDENCE_DIR
    async function capture(name) {
      if (!evidenceDir) return
      await mkdir(evidenceDir, { recursive: true })
      await page.screenshot({ path: join(evidenceDir, name), fullPage: true })
    }
    try {
      const root = `${origin}/workspaces/${workspace}`
      await go(page, `${root}/engagements/actions?filter=today&owner=unassigned&page=2`)
      await waitVisible(page, page.getByRole('link', { name: 'Mixed queue review' }))
      await waitVisible(page, page.getByRole('link', { name: 'Queue appointment' }))
      assert.equal(await page.getByRole('heading', { name: 'Due actions', exact: true }).count(), 1)
      assert.ok((await bodyText(page)).includes('No due actions match these filters.'))
      await assertNoOverflow(page, 'mixed action queue mobile overflow')
      await capture('queue-mixed-mobile.png')

      const filters = page.getByRole('button', { name: /Filters/ })
      await page.waitForFunction(
        (button) => Object.keys(button).some((key) => key.startsWith('__reactProps')),
        await filters.elementHandle(),
        { timeout: 15000 },
      )
      await filters.focus()
      await page.keyboard.press('Enter')
      const filterForm = page.getByRole('form', { name: 'Action queue filters' })
      await waitVisible(page, filterForm)
      await page.keyboard.press('Escape')
      await filterForm.waitFor({ state: 'hidden' })
      assert.equal(await filters.evaluate((button) => document.activeElement === button), true, 'closing filters did not restore focus')

      const category = page.getByRole('combobox', { name: 'Category', exact: true })
      await category.focus()
      assert.equal(await category.evaluate((select) => document.activeElement === select), true, 'category did not receive focus after filters closed')
      await page.keyboard.type('b')
      assert.equal(await category.inputValue(), 'bookings', 'Keyboard typeahead did not select the bookings category')
      await page.keyboard.press('Tab')
      assert.equal(await page.getByRole('button', { name: 'Apply filters', exact: true }).evaluate((button) => document.activeElement === button), true, 'Tab did not reach the category submit button')
      await Promise.all([page.waitForNavigation({ waitUntil: 'load' }), page.keyboard.press('Enter')])
      await page.waitForURL((url) => url.searchParams.get('category') === 'bookings')
      assert.equal(new URL(page.url()).searchParams.get('category'), 'bookings')
      await page.getByRole('link', { name: 'Mixed queue review' }).waitFor({ state: 'hidden', timeout: 15000 }).catch(async (error) => {
        await capture('queue-bookings-filter-mobile.png')
        throw new Error(`Review still visible. Selected category: ${await page.getByRole('combobox', { name: 'Category', exact: true }).inputValue()}\nRendered page:\n${await bodyText(page)}`, { cause: error })
      })
      await capture('queue-bookings-filter-mobile.png')
      assert.equal(await page.getByRole('link', { name: 'Mixed queue review' }).count(), 0,
        `Review should be filtered out. Selected category: ${await page.getByRole('combobox', { name: 'Category', exact: true }).inputValue()}\nRendered page:\n${await bodyText(page)}`)
      const booking = page.getByRole('link', { name: 'Queue appointment' })
      await waitVisible(page, booking)
      await resumeQueueItem(page, booking)
      await page.waitForURL((url) => url.pathname.endsWith('/scheduling') && url.searchParams.has('booking'))
      assert.ok(new URL(page.url()).searchParams.get('booking'), 'booking destination lost its record')
      assert.ok(!(await bodyText(page)).includes('This booking is no longer available on the schedule.'))
      const back = page.getByRole('link', { name: 'Back to action queue' })
      await waitVisible(page, back)
      await capture('queue-booking-destination-mobile.png')
      const returned = new URL(await back.getAttribute('href'), origin)
      assert.equal(returned.searchParams.get('filter'), 'today')
      assert.equal(returned.searchParams.get('owner'), 'unassigned')
      assert.equal(returned.searchParams.get('page'), '2')
      assert.equal(returned.searchParams.get('category'), 'bookings')
      await back.focus()
      await Promise.all([page.waitForNavigation({ waitUntil: 'load' }), page.keyboard.press('Enter')])
      await waitVisible(page, page.getByRole('link', { name: 'Queue appointment' }))
      await capture('queue-booking-return-mobile.png')
    } finally {
      await context.close()
    }
  }, true)
})

test('action queue categories retain filters and safe return navigation', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, dbPath) => {
    const workspace = withDb(dbPath, db => {
      const user = db.prepare('SELECT id FROM users WHERE email = ?').get(owner).id
      const workspace = db.prepare('SELECT workspace_id AS id FROM workspace_members WHERE user_id = ?').get(user).id
      const client = insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Queue client', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') RETURNING id`, workspace, user)
      runSql(db, `INSERT INTO review_cases (workspace_id, client_id, assignee_id, created_by_user_id, reason, next_action, request_key, created_at) VALUES (?, ?, ?, ?, 'Queue review', 'Call', 'queue-case', '2026-01-01T00:00:00Z')`, workspace, client, user, user)
      return workspace
    })
    const [context, page] = await openTab(origin, owner)
    try {
      const root = `${origin}/workspaces/${workspace}`
      await go(page, `${root}/engagements/actions?filter=today&owner=unassigned&page=2`)
      await page.locator('#queue-category').selectOption('reviewCases')
      await page.locator('#queue-category').locator('..').locator('..').getByRole('button', { name: 'Apply filters' }).click()
      await page.waitForURL(url => url.searchParams.get('category') === 'reviewCases')
      assert.equal(new URL(page.url()).searchParams.get('filter'), 'today')
      assert.equal(new URL(page.url()).searchParams.get('owner'), 'unassigned')
      assert.equal(new URL(page.url()).searchParams.get('category'), 'reviewCases')
      assert.equal(new URL(page.url()).searchParams.get('page'), '2')
      const review = page.getByRole('link', { name: /Queue review/ })
      await review.and(page.locator('a[href*="reviewCases"]')).waitFor()
      assert.equal(await review.count(), 1, `Review link missing. Rendered page:\n${await bodyText(page)}`)
      await resumeQueueItem(page, review)
      const back = page.getByRole('link', { name: 'Back to action queue' })
      assert.equal(new URL(await back.getAttribute('href'), origin).searchParams.get('category'), 'reviewCases')
      assert.equal(new URL(await back.getAttribute('href'), origin).searchParams.get('page'), '2')
      await back.click()
      assert.equal(new URL(page.url()).searchParams.get('filter'), 'today')
      await assertNoOverflow(page, 'action queue mobile overflow')
      const queueReturn = `/workspaces/${workspace}/engagements/actions?filter=today&owner=unassigned&category=bookings&page=2`
      await go(page, `${root}/scheduling?booking=missing&returnTo=${encodeURIComponent(queueReturn)}`)
      assert.equal(await page.getByRole('link', { name: 'Back to action queue' }).getAttribute('href'), queueReturn)
      assert.ok((await bodyText(page)).includes('This booking is no longer available on the schedule.'))
      await go(page, `${root}/scheduling?returnTo=${encodeURIComponent('//evil.example/')}`)
      assert.equal(await page.getByRole('link', { name: 'Back to action queue' }).count(), 0)
    } finally {
      await context.close()
    }
  }, true)
})

test('due action returns to the filtered action queue and rejects external return targets', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, dbPath) => {
    const { workspace, ownerID } = withDb(dbPath, db => {
      const user = db.prepare('SELECT id FROM users WHERE email = ?').get(owner).id
      const workspace = db.prepare('SELECT workspace_id AS id FROM workspace_members WHERE user_id = ?').get(user).id
      runSql(db, 'UPDATE workspaces SET time_zone = ? WHERE id = ?', 'UTC', workspace)
      const stage = db.prepare(`SELECT id FROM engagement_stages WHERE workspace_id = ? AND kind = 'open' ORDER BY position LIMIT 1`).get(workspace)?.id
        ?? insertId(db, `INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Open', 'open', 1) RETURNING id`, workspace)
      const client = insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Queue action client', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') RETURNING id`, workspace, user)
      const today = new Date().toISOString().slice(0, 10)
      for (let index = 1; index <= 21; index += 1) {
        const engagement = insertId(db, `INSERT INTO engagements (workspace_id, client_id, stage_id, name, notes) VALUES (?, ?, ?, ?, '') RETURNING id`, workspace, client, stage, `Queue engagement ${index}`)
        runSql(db, `INSERT INTO engagement_next_actions (workspace_id, engagement_id, action_text, due_date, owner_id, version) VALUES (?, ?, ?, ?, ?, 1)`, workspace, engagement, `Queue due action ${index}`, today, user)
        if (index !== 21) continue
        for (let call = 1; call <= 51; call++) {
          runSql(db, `INSERT INTO engagement_action_history (workspace_id, engagement_id, action_text, due_date, owner_id, outcome, actor_user_id, created_at) VALUES (?, ?, ?, ?, ?, 'completed', ?, ?)`, workspace, engagement, `Prior call ${call}`, today, user, user, new Date(Date.now() - call * 60000).toISOString())
        }
      }
      return { workspace, ownerID: user }
    })
    const [context, page] = await openTab(origin, owner)
    try {
      const queuePath = `/workspaces/${workspace}/engagements/actions?filter=today&owner=${encodeKey('user', ownerID)}&category=actions&page=2`
      await go(page, `${origin}${queuePath}`)
      const action = page.getByRole('link', { name: 'Queue due action 21', exact: true })
      await waitVisible(page, action)
      const detailHref = await action.getAttribute('href')
      assert.ok(detailHref, 'due action detail link missing')
      const detailUrl = new URL(detailHref, origin)
      assert.equal(detailUrl.searchParams.get('returnTo'), queuePath)
      await action.click()
      await wait(page, `location.pathname === ${JSON.stringify(detailUrl.pathname)} && document.body.innerText.includes('Queue engagement 21')`, 'due action detail did not open')
      const back = page.getByRole('link', { name: 'Back to action queue', exact: true })
      await waitVisible(page, back)
      assert.equal(await back.getAttribute('href'), queuePath)
      await page.locator('a[href*="activity_page=2"]').click()
      await waitVisible(page, page.getByText(/Prior call 51/))
      assert.equal(await back.getAttribute('href'), queuePath)
      await back.click()
      await wait(page, `location.pathname + location.search === ${JSON.stringify(queuePath)}`, 'queue return did not preserve filters and page')
      await waitVisible(page, page.getByRole('link', { name: 'Queue due action 21', exact: true }))
      await go(page, `${origin}${detailUrl.pathname}?returnTo=${encodeURIComponent('//evil.example/workspaces/1/engagements/actions')}`)
      await wait(page, `document.body.innerText.includes('Queue engagement 21')`, 'engagement detail unavailable')
      assert.equal(await page.getByRole('link', { name: 'Back to action queue', exact: true }).count(), 0, 'unsafe external returnTo was accepted')
      const missing = `/workspaces/${workspace}/engagements/${encodeKey('engagement', 999999)}`
      await go(page, `${origin}${missing}?returnTo=${encodeURIComponent(queuePath)}`)
      await wait(page, `document.body.innerText.includes('Engagement not found.')`, 'denied engagement detail unavailable')
      const deniedBack = page.getByRole('link', { name: 'Back to action queue', exact: true })
      await waitVisible(page, deniedBack)
      assert.equal(await deniedBack.getAttribute('href'), queuePath, 'denied engagement detail lost queue return')
      await go(page, `${origin}${missing}?returnTo=${encodeURIComponent('//evil.example/workspaces/1/engagements/actions')}`)
      await wait(page, `document.body.innerText.includes('Engagement not found.')`, 'denied engagement detail unavailable')
      assert.equal(await page.getByRole('link', { name: 'Back to action queue', exact: true }).count(), 0, 'unsafe external returnTo was accepted on denied detail')
      await assertNoOverflow(page, 'due action queue return overflowed narrow viewport')
    } finally {
      await context.close()
    }
  }, true)
})

for (const app of ['root', 'generated-full']) {
test(`SSR promotional withdrawal capability links ${app}`, { timeout: 900_000 }, async () => {
  await appFixture(app, false, async (origin, dbPath) => {
    const fixture = withDb(dbPath, db => {
      const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id
      const ownerID = db.prepare(`SELECT id FROM users WHERE email = ?`).get(owner).id
      const stamp = '2026-01-01T00:00:00.000000000Z'
      const addClient = (name, email) => insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, email, version, created_at, updated_at) VALUES (?, ?, ?, ?, 1, ?, ?) RETURNING id`, workspace, ownerID, name, email, stamp, stamp)
      const addGrant = (clientID, email) => insertId(db, `INSERT INTO client_communication_preference_events (workspace_id, client_id, actor_id, purpose, channel, decision, source, policy_version, wording, address, created_at) VALUES (?, ?, ?, 'promotional', 'email', 'granted', 'Staff', 'v1', 'Promotional email', ?, ?) RETURNING id`, workspace, clientID, ownerID, email, stamp)
      const addToken = (clientID, email, grantID, token) => runSql(db, `INSERT INTO client_promotional_withdrawal_tokens (token_hash, workspace_id, client_id, address, grant_version, created_at) VALUES (?, ?, ?, ?, ?, ?)`, createHash('sha256').update(token).digest('hex'), workspace, clientID, email, grantID, stamp)
      const tokenA = 'a'.repeat(43)
      const clientA = addClient('Withdrawal Client', 'withdraw@example.com')
      addToken(clientA, 'withdraw@example.com', addGrant(clientA, 'withdraw@example.com'), tokenA)
      const tokenStale = 'b'.repeat(43)
      const clientB = addClient('Stale Client', 'stale@example.com')
      const staleGrant = addGrant(clientB, 'stale@example.com')
      addToken(clientB, 'stale@example.com', staleGrant, tokenStale)
      addGrant(clientB, 'stale@example.com')
      const tokenChanged = 'c'.repeat(43)
      const clientC = addClient('Changed Client', 'before@example.com')
      addToken(clientC, 'before@example.com', addGrant(clientC, 'before@example.com'), tokenChanged)
      runSql(db, `UPDATE clients SET email = ?, updated_at = ? WHERE id = ?`, 'after@example.com', '2026-02-01T00:00:00.000000000Z', clientC)
      runSql(db, `INSERT INTO client_email_verification_history (workspace_id, client_id, email, method, created_at) VALUES (?, ?, ?, 'address_changed', ?)`, workspace, clientC, 'after@example.com', '2026-02-01T00:00:00.000000000Z')
      return { workspace, clientA, clientB, clientC, tokenA, tokenStale, tokenChanged }
    })
    const [context, page] = await openTab(origin, owner, { width: 390, height: 844, javaScript: true })
    try {
      const requests = []
      page.on('request', request => requests.push({ url: request.url(), method: request.method(), postData: request.postData() }))
      const response = await go(page, `${origin}/unsubscribe#${fixture.tokenA}`)
      assert.equal(response.headers()['referrer-policy'], 'no-referrer')
      await waitVisible(page, page.getByRole('button', { name: 'Withdraw promotional email permission' }))
      const initialText = await bodyText(page)
      assert.match(initialText, /promotional email/i)
      assert.match(initialText, /withdraw permission/i)
      assert.ok(!requests.some(request => request.url.includes(fixture.tokenA)), 'fragment token reached a request URL')
      assert.ok(requests.every(request => request.url.startsWith(origin)), 'external asset request on capability page')
      assert.equal(withDb(dbPath, db => db.prepare(`SELECT COUNT(*) AS count FROM client_communication_preference_events WHERE client_id = ? AND decision = 'withdrawn'`).get(fixture.clientA).count), 0, 'GET withdrew permission')
      const confirm = page.getByRole('button', { name: 'Withdraw promotional email permission' })
      await confirm.focus()
      await page.keyboard.press('Enter')
      await waitVisible(page, page.locator('[role="status"]').filter({ hasText: /If this link was still valid/ }))
      await wait(page, `document.activeElement?.getAttribute('role') === 'status' && document.activeElement?.textContent.includes('If this link was still valid')`, 'withdrawal status did not receive focus')
      assert.match(await page.locator('[role="status"]').filter({ hasText: /If this link was still valid/ }).innerText(), /If this link was still valid, promotional email permission has been withdrawn/)
      const post = requests.find(request => request.method === 'POST' && request.url === `${origin}/unsubscribe`)
      assert.ok(post && post.postData?.includes(fixture.tokenA), 'token was not submitted in the explicit POST body')
      const afterWithdrawal = withDb(dbPath, db => ({
        events: db.prepare(`SELECT decision, source, created_at FROM client_communication_preference_events WHERE client_id = ? AND purpose = 'promotional' ORDER BY id`).all(fixture.clientA),
        token: db.prepare(`SELECT token_hash, consumed_at FROM client_promotional_withdrawal_tokens WHERE client_id = ?`).get(fixture.clientA),
      }))
      assert.equal(afterWithdrawal.events.length, 2)
      assert.equal(afterWithdrawal.events[1].decision, 'withdrawn')
      assert.equal(afterWithdrawal.events[1].source, 'Recipient unsubscribe link')
      assert.ok(afterWithdrawal.events[1].created_at)
      assert.ok(afterWithdrawal.token.consumed_at)
      assert.notEqual(afterWithdrawal.token.token_hash, fixture.tokenA)

      for (const [caseName, token, clientID, expectedDecision, expectedWithdrawals] of [
        ['repeat', fixture.tokenA, fixture.clientA, 'withdrawn', 1],
        ['stale', fixture.tokenStale, fixture.clientB, 'granted', 0],
        ['changed', fixture.tokenChanged, fixture.clientC, 'granted', 0],
      ]) {
        await go(page, `${origin}/unsubscribe?case=${caseName}#${token}`)
        await waitVisible(page, page.getByRole('button', { name: 'Withdraw promotional email permission' }))
        await page.getByRole('button', { name: 'Withdraw promotional email permission' }).click()
        await waitVisible(page, page.locator('[role="status"]').filter({ hasText: /If this link was still valid/ }))
        assert.match(await page.locator('[role="status"]').filter({ hasText: /If this link was still valid/ }).innerText(), /If this link was still valid, promotional email permission has been withdrawn/)
        const state = withDb(dbPath, db => ({
          latest: db.prepare(`SELECT decision FROM client_communication_preference_events WHERE client_id = ? AND purpose = 'promotional' ORDER BY id DESC LIMIT 1`).get(clientID),
          withdrawals: db.prepare(`SELECT COUNT(*) AS count FROM client_communication_preference_events WHERE client_id = ? AND decision = 'withdrawn'`).get(clientID).count,
        }))
        assert.equal(state.latest.decision, expectedDecision, `${caseName} link changed the wrong grant`)
        assert.equal(state.withdrawals, expectedWithdrawals, `${caseName} link recorded the wrong withdrawal count`)
      }
      await assertNoOverflow(page, 'withdrawal capability page overflowed the narrow viewport')
    } finally {
      await context.close()
    }
  }, true)
})
}

test('SSR public offering intake journey', { timeout: 900_000 }, async () => {
  for (const app of ['root', 'generated-full']) {
    await appFixture(app, false, async (origin, dbPath) => {
      const fixture = JSON.parse(run(seedBinary, [dbPath, 'offering']))
      const [visitorContext, visitor] = await contextPage(390, 844)
      const custom = 'Custom Program ' + 'Extended'.repeat(12)
      withDb(dbPath, db => runSql(db, "UPDATE catalog_entries SET name = ? WHERE name = 'Custom Program'", custom))
      const [context, page] = await openTab(origin, owner, { width: 390, height: 844, javaScript: true })
      try {
        await visitor.route('**/*', async route => {
          if (route.request().url().startsWith(`${origin}/`)) return route.continue()
          return route.abort()
        })
        const requests = []
        visitor.on('request', request => requests.push({ url: request.url(), method: request.method(), postData: request.postData() }))
        await go(page, `${origin}/workspaces/${fixture.workspace}/settings/intake`)
        await waitVisible(page, page.getByRole('heading', { name: 'Public offerings' }))
        assert.equal(await page.locator('#intake-link').inputValue(), `${origin}/intake#${fixture.intake}`)
        const settingsText = await bodyText(page)
        for (const expected of ['Initial Consultation', '125.00 USD', 'Custom Program', 'Price on request', 'New clients', 'Assessment required']) {
          assert.ok(settingsText.includes(expected), `owner settings missing ${expected}`)
        }
        await go(visitor, `${origin}/intake#${fixture.intake}`)
        await waitVisible(visitor, visitor.getByRole('heading', { name: 'Ask about an offering' }))
        const listText = await bodyText(visitor)
        for (const expected of ['Initial Consultation', '125.00 USD', 'New clients', 'Custom Program', 'Price on request', 'Assessment required', 'not a purchase']) {
          assert.ok(listText.includes(expected), `offering list missing ${expected}`)
        }
        assert.ok(requests.every(request => !request.url.includes(fixture.intake)), 'fragment token reached a request URL')
        assert.ok(requests.every(request => request.url.startsWith(origin)), 'external asset request on capability page')
        await assertNoOverflow(visitor, 'offering list overflowed narrow viewport')
        const evidence = process.env.INTAKE_EVIDENCE
        if (evidence) await visitor.screenshot({ path: join(evidence, `${app}-choices.png`), fullPage: true })

        await waitVisible(visitor, visitor.getByRole('link', { name: 'Ask about Initial Consultation — Standard' }))
        const ask = visitor.getByRole('link', { name: `Ask about ${custom} — Flexible` })
        await ask.focus()
        await visitor.keyboard.press('Enter')
        await waitVisible(visitor, visitor.locator('#name'))
        await waitVisible(visitor, visitor.locator('#name'))
        const selectionText = await bodyText(visitor)
        if (evidence) await visitor.screenshot({ path: join(evidence, `${app}-form.png`), fullPage: true })
        for (const expected of [custom, 'Flexible: Price on request', 'Assessment required', 'This request is not a purchase.']) {
          assert.ok(selectionText.includes(expected), `selected offering missing ${expected}`)
        }
        await visitor.locator('#name').fill('Browser Visitor')
        await visitor.locator('#email').fill('not-an-email')
        await visitor.locator('#notes').fill('Keep this draft')
        await visitor.locator('#consent').click()
        await visitor.getByText('Change offering', { exact: true }).click()
        await assertNoOverflow(visitor, 'offering picker overflowed narrow viewport')
        if (evidence) await visitor.locator('details').screenshot({ path: join(evidence, `${app}-picker.png`) })
        const standard = visitor.getByRole('radio', { name: /Initial Consultation.*Standard/ })
        await standard.focus()
        await visitor.keyboard.press('Space')
        await waitVisible(visitor, visitor.getByRole('heading', { name: 'Initial Consultation' }))
        assert.equal(await visitor.locator('#consent').getAttribute('aria-checked'), 'false')
        assert.equal(await visitor.locator('#email').inputValue(), 'not-an-email')
        await visitor.locator('#consent').click()
        await visitor.locator('form button[type="submit"]').click()
        await waitVisible(visitor, visitor.locator('[role="alert"]:not([data-ui-sdk-announcer])').first())
        await wait(visitor, `document.querySelector('#name')?.value === 'Browser Visitor' && document.querySelector('#notes')?.value === 'Keep this draft'`, 'intake draft not preserved')
        await waitVisible(visitor, visitor.getByRole('heading', { name: 'Initial Consultation' }))
        await visitor.locator('#email').fill('visitor@example.test')
        await visitor.locator('#phone').fill('+12025550123')
        const revised = 'I agree to be contacted about this consultation by phone or email.'
        await waitVisible(visitor, visitor.getByText(fixture.consent, { exact: true }))
        withDb(dbPath, db => runSql(db, 'UPDATE public_intake_links SET consent_text = ? WHERE consent_text = ?', revised, fixture.consent))
        await visitor.locator('form button[type="submit"]').click()
        await waitVisible(visitor, visitor.getByText('The consent statement changed. Review it and agree again.'))
        const consent = visitor.getByRole('checkbox', { name: revised })
        await waitVisible(visitor, consent)
        assert.equal(await consent.isChecked(), false)
        assert.equal(await visitor.locator('#name').inputValue(), 'Browser Visitor')
        assert.equal(await visitor.locator('#phone').inputValue(), '+12025550123')
        assert.equal(await visitor.locator('#email').inputValue(), 'visitor@example.test')
        assert.equal(await visitor.locator('#notes').inputValue(), 'Keep this draft')
        assert.equal(withDb(dbPath, db => db.prepare('SELECT COUNT(*) AS count FROM clients').get().count), 0)
        await assertNoOverflow(visitor, 'revised consent overflowed narrow viewport')
        if (evidence) await visitor.screenshot({ path: join(evidence, `${app}-consent.png`), fullPage: true })
        await consent.press('Space')
        const loseResponse = async route => {
          assert.ok((await route.fetch()).ok())
          await route.abort()
        }
        await visitor.route('**/*', loseResponse, { times: 1 })
        await visitor.locator('form button[type="submit"]').click()
        await waitVisible(visitor, visitor.getByText(/We couldn't confirm/))
        assert.equal(withDb(dbPath, db => db.prepare('SELECT COUNT(*) AS count FROM clients').get().count), 1)
        assert.equal(await visitor.getByText('Change offering', { exact: true }).count(), 0)
        assert.equal(await visitor.locator('#email').isEditable(), false)
        assert.equal(await consent.isDisabled(), true)
        if (evidence) await visitor.screenshot({ path: join(evidence, `${app}-retry.png`), fullPage: true })
        await visitor.getByRole('button', { name: 'Retry same request' }).click()
        await wait(visitor, `document.body.innerText.includes('Thank you')`, 'intake submit failed')
        const successText = await bodyText(visitor)
        for (const hidden of ['Initial Consultation', '125.00', 'visitor@example.test', owner]) {
          assert.ok(!successText.includes(hidden), `confirmation disclosed ${hidden}`)
        }
        const created = withDb(dbPath, db => ({
          client: db.prepare(`SELECT display_name, email, possible_duplicate, intake_consented_at, intake_consent_text, intake_consent_version FROM clients WHERE email = ?`).get('visitor@example.test'),
          clients: db.prepare('SELECT COUNT(*) AS count FROM clients').get().count,
          snapshots: db.prepare('SELECT COUNT(*) AS count FROM intake_offering_requests').get().count,
          request: db.prepare(`SELECT offering_name, price_amount, price_currency, price_variant, price_eligibility, recorded_at FROM intake_offering_requests`).get(),
        }))
        assert.equal(created.client.display_name, 'Browser Visitor')
        assert.equal(created.snapshots, 1)
        assert.equal(created.client.possible_duplicate, 0)
        assert.ok(created.client.intake_consented_at)
        assert.equal(created.clients, 1)
        assert.equal(created.client.intake_consent_text, revised)
        assert.equal(created.client.intake_consent_version, createHash('sha256').update(revised).digest('hex'))
        assert.equal(created.request.offering_name, 'Initial Consultation')
        assert.equal(created.request.price_amount, '125.00')
        assert.equal(created.request.price_currency, 'USD')
        assert.equal(created.request.price_variant, 'Standard')
        assert.equal(created.request.price_eligibility, 'New clients')
        assert.ok(created.request.recorded_at)

        await go(visitor, `${origin}/intake?entry=${fixture.fixedEntry}&price=${fixture.fixedPrice}#${fixture.intake}`)
        await waitVisible(visitor, visitor.locator('#name'))
        await visitor.locator('#name').fill('Duplicate Visitor')
        await visitor.locator('#email').fill('visitor@example.test')
        await visitor.locator('#consent').click()
        await visitor.locator('form button[type="submit"]').click()
        await wait(visitor, `document.body.innerText.includes('Thank you')`, 'duplicate submit failed')
        const duplicate = withDb(dbPath, db => ({
          flag: db.prepare(`SELECT possible_duplicate FROM clients WHERE email = ? AND display_name = 'Duplicate Visitor'`).get('visitor@example.test').possible_duplicate,
          clients: db.prepare(`SELECT COUNT(*) AS count FROM clients`).get().count,
          snapshots: db.prepare(`SELECT COUNT(*) AS count FROM intake_offering_requests`).get().count,
        }))
        assert.equal(duplicate.flag, 1)
        assert.equal(duplicate.clients, 2)
        assert.equal(duplicate.snapshots, 2)
        assert.ok(requests.every(request => !request.url.includes(fixture.intake)), 'fragment token reached a request URL')

        await go(visitor, `${origin}/intake/${fixture.intake}?entry=general`)
        await waitVisible(visitor, visitor.locator('#name'))
        await waitHydrated(visitor)
        await visitor.locator('#name').fill('General draft')
        await visitor.getByText('Choose an offering', { exact: true }).click()
        await visitor.getByRole('radio', { name: /Initial Consultation.*Standard/ }).click()
        await waitVisible(visitor, visitor.getByRole('heading', { name: 'Initial Consultation' }))
        await visitor.getByRole('radio', { name: 'No offering' }).click()
        await waitVisible(visitor, visitor.getByText('Choose an offering', { exact: true }))
        assert.equal(await visitor.locator('#name').inputValue(), 'General draft')
        await visitor.locator('#email').fill('general@example.test')
        await visitor.locator('#consent').click()
        await visitor.route('**/*', loseResponse, { times: 1 })
        await visitor.locator('form button[type="submit"]').click()
        await waitVisible(visitor, visitor.getByText(/Contact the organization before sending again/))
        assert.equal(await visitor.locator('form button[type="submit"], details').count(), 0)
        assert.equal(await visitor.locator('#name').isEditable(), false)
        assert.equal(withDb(dbPath, db => db.prepare('SELECT COUNT(*) AS count FROM clients').get().count), 3)
        await go(visitor, `${origin}/intake?entry=${fixture.draftEntry}&price=${fixture.draftPrice}#${fixture.intake}`)
        await waitVisible(visitor, visitor.getByRole('heading', { name: 'Offering unavailable' }))
        await go(visitor, `${origin}/intake?entry=${fixture.archivedEntry}&price=${fixture.archivedPrice}#${fixture.intake}`)
        await waitVisible(visitor, visitor.getByRole('heading', { name: 'Offering unavailable' }))
        assert.equal(withDb(dbPath, db => db.prepare(`SELECT COUNT(*) AS count FROM clients`).get().count), 3)

        await go(page, `${origin}/workspaces/${fixture.workspace}/settings/intake`)
        await waitVisible(page, page.getByRole('heading', { name: 'Public offerings' }))
        await wait(page, `Array.from(document.querySelectorAll('button')).some(button => button.textContent?.trim() === 'Unpublish' && Object.keys(button).some(key => key.startsWith('__reactProps')))`, 'intake settings did not hydrate', 30000)
        await go(visitor, `${origin}/intake?entry=${fixture.manualEntry}&price=${fixture.manualPrice}#${fixture.intake}`)
        await waitVisible(visitor, visitor.locator('#name'))
        await visitor.locator('#name').fill('Draft Custom')
        await visitor.locator('#email').fill('custom@example.test')
        await visitor.locator('#notes').fill('Keep custom draft')
        await visitor.locator('#consent').click()
        const unpublish = async (name) => {
          const row = page.locator('li').filter({ hasText: name })
          const button = row.getByRole('button', { name: 'Unpublish' })
          await button.focus()
          await page.keyboard.press('Enter')
          await wait(page, `Array.from(document.querySelectorAll('li')).find(li => li.innerText.includes(${JSON.stringify(name)}))?.innerText.includes('Not published')`, 'unpublish failed', 15000)
        }
        await unpublish('Custom Program')
        await visitor.locator('form button[type="submit"]').click()
        await waitVisible(visitor, visitor.getByText('This offering or form is no longer available. Copy your draft and contact the organization.', { exact: false }))
        await wait(visitor, `document.querySelector('#name')?.value === 'Draft Custom' && document.querySelector('#notes')?.value === 'Keep custom draft'`, 'unavailable draft not preserved')
        assert.equal(await visitor.locator('form button[type="submit"]').count(), 0)
        assert.equal(withDb(dbPath, db => db.prepare(`SELECT COUNT(*) AS count FROM clients`).get().count), 3)
        await unpublish('Initial Consultation')
        await go(visitor, `${origin}/intake#${fixture.intake}`)
        await waitVisible(visitor, visitor.locator('#name'))
        await go(page, `${origin}/workspaces/${fixture.workspace}/settings/intake`)
        await waitVisible(page, page.getByRole('heading', { name: 'Public offerings' }))
        await wait(page, `Array.from(document.querySelectorAll('button')).some(button => button.textContent?.trim() === 'Disable link' && Object.keys(button).some(key => key.startsWith('__reactProps')))`, 'intake settings did not hydrate', 30000)
        await page.getByRole('button', { name: 'Disable link' }).click()
        await page.getByRole('button', { name: 'Confirm disable' }).click()
        await wait(page, `document.body.innerText.includes('Link disabled')`, 'disable failed')
        await visitor.reload()
        await waitVisible(visitor, visitor.getByRole('heading', { name: 'Form unavailable' }))
        await assertNoOverflow(visitor, 'intake capability page overflowed narrow viewport')
      } finally {
        await context.close()
        await visitorContext.close()
      }
      const [memberContext, memberPage] = await contextPage(390, 844)
      try {
        await signIn(memberPage, origin, member)
        await go(memberPage, `${origin}/workspaces/${fixture.workspace}/settings/intake`)
        await waitVisible(memberPage, memberPage.getByRole('heading', { name: /not available|no disponible/i }))
        await assertNoOverflow(memberPage, 'denied owner settings overflowed narrow viewport')
      } finally {
        await memberContext.close()
      }
    }, true)
  }
})

for (const app of ['root', 'generated-full']) {
test(`SSR public ingress capability headers, legacy links and keyed limits ${app}`, { timeout: 900_000 }, async () => {
  await appFixture(app, false, async (origin, dbPath) => {
    const fixture = JSON.parse(run(seedBinary, [dbPath, 'offering']))
    const [visitorContext, visitor] = await contextPage(390, 844)
    try {
      await visitor.route('**/*', async route => {
        if (route.request().url().startsWith(`${origin}/`)) return route.continue()
        return route.abort()
      })
      const requests = []
      visitor.on('request', request => requests.push({ url: request.url(), method: request.method() }))
      const fragment = await visitor.goto(`${origin}/intake#${fixture.intake}`)
      assert.equal(fragment.status(), 200)
      assert.equal(fragment.headers()['referrer-policy'], 'no-referrer')
      assert.equal(fragment.headers()['cache-control'], 'private, no-store')
      await waitVisible(visitor, visitor.getByRole('heading', { name: 'Ask about an offering' }), 'intake offering heading did not render', 60000)
      assert.ok(requests.every(request => !request.url.includes(fixture.intake)), 'fragment token reached a request URL')
      assert.ok(requests.every(request => request.url.startsWith(origin)), 'external asset request on capability page')

      const legacy = await visitor.goto(`${origin}/intake/${fixture.intake}`)
      assert.equal(legacy.status(), 200, 'legacy intake page was throttled or unavailable')
      assert.equal(legacy.headers()['referrer-policy'], 'no-referrer')
      assert.equal(legacy.headers()['cache-control'], 'private, no-store')
      await waitVisible(visitor, visitor.getByRole('heading', { name: 'Ask about an offering' }), 'legacy intake form unavailable after a single page load')

      const otherTarget = await visitor.goto(`${origin}/intake/other-token`)
      assert.equal(otherTarget.status(), 200, 'per-target limit blocked a different token')
      await waitVisible(visitor, visitor.getByRole('heading', { name: 'Form unavailable' }))

      const legacyUnsubscribe = await visitor.goto(`${origin}/unsubscribe/${'d'.repeat(43)}`)
      assert.equal(legacyUnsubscribe.status(), 200)
      assert.equal(legacyUnsubscribe.headers()['referrer-policy'], 'no-referrer')
      assert.equal(legacyUnsubscribe.headers()['cache-control'], 'private, no-store')
      await waitVisible(visitor, visitor.getByRole('button', { name: 'Withdraw promotional email permission' }))

      let throttled = null
      for (let attempt = 0; attempt < 8 && !throttled; attempt++) {
        const response = await visitor.goto(`${origin}/unsubscribe/${'e'.repeat(43)}${attempt ? `?attempt=${attempt}` : ''}`)
        if (response.status() === 429) { throttled = response; break }
        assert.equal(response.status(), 200, 'per-target limit throttled before reaching the ceiling')
        assert.equal(response.headers()['referrer-policy'], 'no-referrer')
        assert.equal(response.headers()['cache-control'], 'private, no-store')
      }
      assert.ok(throttled, 'per-target limit never throttled repeated capability requests')
      assert.equal(await throttled.text(), 'Too many requests.')
      assert.equal(throttled.headers()['referrer-policy'], 'no-referrer')
      assert.equal(throttled.headers()['cache-control'], 'no-store')

      const proxiedLogin = await fetch(`${origin}/api/v1/auth/login`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Origin: origin, 'X-Forwarded-For': '198.51.100.20' },
        body: JSON.stringify({ email: 'nobody@example.test', password: 'wrong-password-123' }),
      })
      assert.ok([400, 401, 403, 422].includes(proxiedLogin.status), `public API route was not proxied: ${proxiedLogin.status}`)
      const proxiedLoginBody = await proxiedLogin.text()
      assert.ok(!proxiedLoginBody.includes('<!DOCTYPE') && !proxiedLoginBody.includes('Invalid Host'), 'public API proxy returned an HTML page or host guard error')
      await assertNoOverflow(visitor, 'public capability page overflowed narrow viewport')
    } finally {
      await visitorContext.close()
    }
  }, true, { frontendEnv: { PUBLIC_LIMIT_PER_TARGET_PER_MINUTE: '2', PUBLIC_LIMIT_PER_SOURCE_PER_MINUTE: '20', PUBLIC_LIMIT_GLOBAL_PER_MINUTE: '50' } })
})
}

for (const app of ['root', 'generated-full']) {
test(`SSR client email dispatch history, access and preference draft retention ${app}`, { timeout: 900_000 }, async () => {
  await appFixture(app, false, async (origin, dbPath) => {
    const fixture = withDb(dbPath, db => {
      const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id
      const ownerID = db.prepare(`SELECT id FROM users WHERE email = ?`).get(owner).id
      const stamp = '2026-01-01T00:00:00.000000000Z'
      const clientID = insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, email, version, created_at, updated_at) VALUES (?, ?, 'Dispatch Client', 'dispatch@example.com', 1, ?, ?) RETURNING id`, workspace, ownerID, stamp, stamp)
      const addDispatch = (purpose, status, lastError, messageID, requestKey, completed) => insertId(db, `INSERT INTO client_email_dispatches (workspace_id, client_id, purpose, channel, template, source_type, source_id, source_version, request_key, recipient_address, grant_version, status, attempt_count, idempotency_key, request_hash, token_key_version, provider_message_id, last_error, created_at, updated_at, completed_at) VALUES (?, ?, ?, 'email', 'client-message', 'test', 1, 'v1', ?, 'dispatch@example.com', 1, ?, 1, '', '', 0, ?, ?, ?, ?, ?) RETURNING id`, workspace, clientID, purpose, requestKey, status, messageID, lastError, stamp, stamp, completed)
      addDispatch('operational', 'queued', '', '', 'browser-queued', null)
      addDispatch('operational', 'accepted', '', 'msg-accepted', 'browser-accepted', null)
      addDispatch('operational', 'delivered', '', 'msg-delivered', 'browser-delivered', stamp)
      addDispatch('operational', 'failed', 'provider-rejected', '', 'browser-failed', null)
      addDispatch('operational', 'unknown', 'provider-outcome-unknown', '', 'browser-unknown', null)
      addDispatch('promotional', 'reconciliation', 'retry-window-expired', '', 'browser-reconciliation', stamp)
      addDispatch('promotional', 'suppressed', 'withdrawn', '', 'browser-suppressed', stamp)
      runSql(db, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, `[{"Permission":"workspace:read"},{"Permission":"clients:read"},{"Permission":"communication_preferences:read"}]`, workspace)
      return { workspace, clientID, actorID: ownerID }
    })
    const clientPath = `${origin}/workspaces/${fixture.workspace}/clients/${encodeKey('client', fixture.clientID)}`
    const preferencePath = `${clientPath}/communication-preferences`
    const [ownerContext, ownerPage] = await openTab(origin, owner, { width: 390, height: 844, javaScript: true })
    const [readerContext, readerPage] = await openTab(origin, member, { width: 390, height: 844, javaScript: true })
    try {
      const list = 'q=Dispatch&sort=name'
      await go(ownerPage, `${clientPath}?${new URLSearchParams({ list })}`)
      await waitVisible(ownerPage, ownerPage.getByRole('link', { name: 'View email delivery history' }))
      if (app === 'generated-full') {
        const attest = ownerPage.getByRole('button', { name: 'Record staff attestation' })
        await attest.click()
        await waitVisible(ownerPage, ownerPage.getByRole('alert').filter({ hasText: 'Verification could not be completed' }))
        await ownerPage.locator('#email-attestation-evidence').fill('Checked identity in person')
        await attest.click()
        await wait(ownerPage, `document.body.innerText.includes('Email verified by staff attestation.')`, 'attestation retry failed')
        await go(readerPage, clientPath)
        await waitVisible(readerPage, readerPage.getByText('Email verified by staff attestation.'))
        assert.equal(await readerPage.locator('#email-attestation-evidence').count(), 0)
      }
      const historyLink = ownerPage.getByRole('link', { name: 'View email delivery history' })
      await historyLink.focus()
      await ownerPage.keyboard.press('Enter')
      await wait(ownerPage, `location.pathname.endsWith('/communication-preferences') && location.search.includes('view=dispatches') && document.body.innerText.includes('Email delivery history')`, 'delivery history did not open')
      const historyText = await bodyText(ownerPage)
      for (const expected of ['Queued', 'Provider accepted', 'Delivered to mail server', 'Failed', 'Outcome unknown', 'Needs reconciliation', 'Suppressed', 'Provider acceptance does not confirm reading.', 'The provider rejected the message.', 'manual reconciliation is required.', 'Permission was withdrawn before sending.']) {
        assert.ok(historyText.includes(expected), `delivery history missing ${expected}`)
      }
      await assertNoOverflow(ownerPage, 'delivery history overflowed at 390px')
      await ownerPage.getByRole('link', { name: 'Back to Dispatch Client' }).click()
      await waitVisible(ownerPage, historyLink)
      assert.equal(new URL(ownerPage.url()).searchParams.get('list'), list)

      await go(readerPage, preferencePath)
      await waitVisible(readerPage, readerPage.getByRole('heading', { name: 'Communication preferences' }))
      assert.equal(await readerPage.getByRole('link', { name: 'Record permission' }).count(), 0, 'read-only member can open permission controls')
      assert.equal(await readerPage.getByRole('link', { name: 'Record withdrawal' }).count(), 0, 'read-only member can open withdrawal controls')
      await go(readerPage, `${preferencePath}?view=dispatches`)
      await waitVisible(readerPage, readerPage.getByRole('heading', { name: 'Email delivery history' }))
      await assertNoOverflow(readerPage, 'read-only delivery history overflowed at 390px')

      await go(ownerPage, `${preferencePath}?purpose=promotional&decision=granted`)
      await waitVisible(ownerPage, '#preference-source')
      await ownerPage.locator('#preference-source').fill('Draft source kept')
      await ownerPage.locator('#preference-policy').fill('Policy v2')
      await ownerPage.locator('#preference-wording').fill('Draft wording kept')
      withDb(dbPath, db => runSql(db, `INSERT INTO client_communication_preference_events (workspace_id, client_id, actor_id, purpose, channel, decision, source, policy_version, wording, address, created_at) VALUES (?, ?, ?, 'promotional', 'email', 'granted', 'Concurrent staff', 'v1', 'Concurrent wording', 'dispatch@example.com', ?)`, fixture.workspace, fixture.clientID, fixture.actorID, timestampWithNanoseconds(new Date())))
      await ownerPage.getByRole('button', { name: 'Record permission' }).click()
      await waitVisible(ownerPage, ownerPage.locator('[role="alert"]:not([data-ui-sdk-announcer])'))
      assert.match(await ownerPage.locator('[role="alert"]:not([data-ui-sdk-announcer])').innerText(), /The preference changed\./)
      assert.equal(await ownerPage.locator('input[name="source"]').inputValue(), 'Draft source kept', 'preference conflict did not preserve the draft source')
      assert.equal(await ownerPage.locator('input[name="policyVersion"]').inputValue(), 'Policy v2', 'preference conflict did not preserve the draft policy')
      assert.equal(await ownerPage.locator('textarea[name="wording"]').inputValue(), 'Draft wording kept', 'preference conflict did not preserve the draft wording')

      if (app === 'root') {
        await go(ownerPage, `${preferencePath}?purpose=promotional&decision=withdrawn`)
        await ownerPage.locator('#preference-source').fill('Staff')
        await ownerPage.locator('#preference-policy').fill('Policy v2')
        await ownerPage.locator('#preference-wording').fill('Withdrawal draft')
        await ownerPage.getByRole('button', { name: 'Record withdrawal' }).click()
        const review = ownerPage.getByRole('dialog', { name: 'Confirm withdrawal' })
        assert.match(await review.innerText(), /Withdrawal draft/)
        await review.getByRole('button', { name: 'Cancel', exact: true }).last().click()
        assert.equal(await ownerPage.locator('#preference-wording').inputValue(), 'Withdrawal draft')
      }

      withDb(dbPath, db => runSql(db, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, `[{"Permission":"workspace:read"},{"Permission":"clients:read"}]`, fixture.workspace))
      await go(readerPage, `${preferencePath}?view=dispatches`)
      await readerPage.waitForLoadState('networkidle')
      const deniedText = await bodyText(readerPage)
      assert.ok(!deniedText.includes('Email delivery history') && !deniedText.includes('Provider accepted'), 'member without consent read permission saw delivery history')
    } finally {
      await ownerContext.close()
      await readerContext.close()
    }
  }, true)
})
}

test('JavaScript session move review, draft retention, confirmation and read-only access', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, dbPath) => {
    const fixture = withDb(dbPath, db => {
      const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id
      const ownerID = db.prepare(`SELECT id FROM users WHERE email = ?`).get(owner).id
      const stamp = '2026-01-01T00:00:00.000000000Z'
      const resource = insertId(db, `INSERT INTO scheduling_resources (workspace_id, name) VALUES (?, 'Move Room') RETURNING id`, workspace)
      for (let weekday = 0; weekday < 7; weekday += 1) runSql(db, `INSERT INTO scheduling_working_hours (resource_id, weekday, start_time, end_time) VALUES (?, ?, '00:00', '23:59')`, resource, weekday)
      const entry = insertId(db, `INSERT INTO catalog_entries (workspace_id, name, duration_minutes) VALUES (?, 'Move Session', 60) RETURNING id`, workspace)
      const session = insertId(db, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status) VALUES (?, ?, ?, '2030-01-07T10:00:00.000000000Z', '2030-01-07T11:00:00.000000000Z', 'group') RETURNING id`, workspace, resource, entry)
      runSql(db, `INSERT INTO scheduling_group_sessions (booking_id, workspace_id, capacity) VALUES (?, ?, 3)`, session, workspace)
      runSql(db, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status) VALUES (?, ?, ?, '2030-01-07T12:00:00.000000000Z', '2030-01-07T13:00:00.000000000Z', 'booked')`, workspace, resource, entry)
      const client = insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Move Client', 1, ?, ?) RETURNING id`, workspace, ownerID, stamp, stamp)
      const reservation = insertId(db, `INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status) VALUES (?, ?, ?, 'confirmed') RETURNING id`, workspace, session, client)
      runSql(db, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, `[{"Permission":"workspace:read"},{"Permission":"scheduling_resources:read"},{"Permission":"bookings:read"},{"Permission":"working_hours:read"}]`, workspace)
      for (let day = 1; day <= 21; day++) {
        const date = '2020-01-' + String(day).padStart(2, '0')
        const past = insertId(db, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status) VALUES (?, ?, ?, ?, ?, 'group') RETURNING id`, workspace, resource, entry, date + 'T10:00:00.000000000Z', date + 'T11:00:00.000000000Z')
        runSql(db, `INSERT INTO scheduling_group_sessions (booking_id, workspace_id, capacity) VALUES (?, ?, 3)`, past, workspace)
        runSql(db, `INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status) VALUES (?, ?, ?, 'confirmed')`, workspace, past, client)
      }
      return { workspace, resource, session, reservation, client }
    })
    const sessionURL = `${origin}/workspaces/${fixture.workspace}/scheduling?groupSession=${encodeKey('scheduling_booking', fixture.session)}`
    const [ownerContext, page] = await openTab(origin, owner, { width: 390, height: 844, javaScript: true })
    const [readerContext, readerPage] = await openTab(origin, member, { width: 390, height: 844, javaScript: true })
    try {
      const clientURL = `${origin}/workspaces/${fixture.workspace}/clients/${encodeKey('client', fixture.client)}?bookings=all&list=q%3DMove%26page%3D2&period=past&booking_page=2`
      await go(page, clientURL)
      await page.locator('a[href*="groupSession="]').filter({ hasText: 'Move Room' }).click({ timeout: 15000 })
      assert.equal(new URL(page.url()).searchParams.get('client'), encodeKey('client', fixture.client))
      await page.reload()
      await page.locator('#group-client-search').fill('Move')
      await page.locator('#group-client-search').press('Enter')
      await page.waitForURL(/groupClientSearch=Move/)
      const back = page.getByRole('link', { name: 'Back to client bookings' })
      assert.equal(new URL(await back.getAttribute('href'), origin).href, clientURL)
      await back.click()
      const returned = new URL(page.url())
      assert.equal(returned.pathname, new URL(clientURL).pathname)
      for (const [name, value] of new URL(clientURL).searchParams) assert.equal(returned.searchParams.get(name), value)
      const missing = new URL(sessionURL)
      missing.searchParams.set('groupSession', 'missing')
      missing.searchParams.set('client', encodeKey('client', fixture.client))
      await go(page, missing.href)
      await waitVisible(page, back)
      assert.equal(await page.locator('#group-client-search').count(), 0)
      missing.searchParams.set('client', '..')
      await go(page, missing.href)
      assert.equal(await back.count(), 0)
      missing.searchParams.set('client', encodeKey('client', fixture.client + 1))
      await go(page, missing.href)
      assert.equal(await back.count(), 0)
      await go(page, sessionURL)
      await waitVisible(page, page.getByRole('link', { name: 'Back to schedule' }))
      await waitVisible(page, page.locator('#group-session-move-title'))
      await waitVisible(page, page.getByRole('button', { name: 'Review session move' }))
      await wait(page, `(() => { const b = document.querySelector('#group-session-move-title')?.parentElement?.querySelector('button[type="submit"]'); return !!b && Object.keys(b).some(k => k.startsWith('__reactProps')); })()`, 'session move form did not hydrate', 15000)
      const startInput = page.getByLabel(/New start/)
      await startInput.fill('2030-01-07T12:00')
      await page.getByRole('button', { name: 'Review session move' }).click()
      const conflictAlert = page.getByRole('alert').filter({ hasText: /overlaps another booking/ })
      await waitVisible(page, conflictAlert)
      assert.match(await conflictAlert.innerText(), /overlaps another booking/)
      assert.equal(await startInput.inputValue(), '2030-01-07T12:00', 'conflict did not retain the draft time')
      assert.equal(withDb(dbPath, db => db.prepare(`SELECT starts_at FROM scheduling_bookings WHERE id = ?`).get(fixture.session).starts_at), '2030-01-07T10:00:00.000000000Z', 'failed review changed the session')
      assert.equal(withDb(dbPath, db => db.prepare(`SELECT COUNT(*) AS count FROM scheduling_group_session_moves WHERE booking_id = ?`).get(fixture.session).count), 0, 'failed review recorded a move')

      await startInput.fill('2030-01-07T14:00')
      await startInput.focus()
      const reviewButton = page.getByRole('button', { name: 'Review session move' })
      for (let i = 0; i < 80 && !(await reviewButton.evaluate(el => el === document.activeElement)); i++) await page.keyboard.press('Tab')
      assert.equal(await reviewButton.evaluate(el => el === document.activeElement), true, 'keyboard did not reach the review button')
      await page.keyboard.press('Enter')
      await waitVisible(page, page.getByRole('button', { name: 'Confirm move' }))
      const reviewText = await bodyText(page)
      assert.ok(reviewText.includes('Original session') && reviewText.includes('Proposed session') && reviewText.includes('Active reservations preserved: 1'), 'review did not show the proposed change and preserved reservations')
      assert.ok(reviewText.includes('No automatic change notice is sent.'), 'review did not instruct staff to notify clients separately')
      assert.equal(withDb(dbPath, db => db.prepare(`SELECT starts_at FROM scheduling_bookings WHERE id = ?`).get(fixture.session).starts_at), '2030-01-07T10:00:00.000000000Z', 'review silently moved the session')
      await page.getByRole('button', { name: 'Confirm move' }).click()
      await waitVisible(page, page.getByRole('status').filter({ hasText: 'Session moved.' }))
      const saved = withDb(dbPath, db => ({
        booking: db.prepare(`SELECT starts_at, ends_at, resource_id FROM scheduling_bookings WHERE id = ?`).get(fixture.session),
        reservation: db.prepare(`SELECT booking_id, status FROM scheduling_group_reservations WHERE id = ?`).get(fixture.reservation),
        moves: db.prepare(`SELECT old_start, new_start, old_resource_id, new_resource_id FROM scheduling_group_session_moves WHERE booking_id = ?`).all(fixture.session),
      }))
      assert.equal(saved.booking.starts_at, '2030-01-07T14:00:00.000000000Z')
      assert.equal(saved.booking.ends_at, '2030-01-07T15:00:00.000000000Z')
      assert.equal(saved.reservation.booking_id, fixture.session)
      assert.equal(saved.reservation.status, 'confirmed')
      assert.equal(saved.moves.length, 1)
      assert.equal(saved.moves[0].old_start, '2030-01-07T10:00:00.000000000Z')
      assert.equal(saved.moves[0].new_start, '2030-01-07T14:00:00.000000000Z')
      await wait(page, `document.body.innerText.includes('14:00')`, 'saved session time was not shown')
      await assertNoOverflow(page, 'session move detail overflowed the narrow viewport')

      await go(readerPage, sessionURL + '&client=' + encodeKey('client', fixture.client))
      await wait(readerPage, `document.body.innerText.includes('Move Room')`, 'read-only session detail unavailable')
      assert.equal(await readerPage.getByRole('link', { name: 'Back to client bookings' }).count(), 0)
      assert.doesNotMatch(await bodyText(readerPage), /Move Client/)
      assert.equal(await readerPage.locator('#group-session-move-title').count(), 0, 'read-only member saw move controls')
      assert.equal(await readerPage.getByRole('button', { name: 'Review session move' }).count(), 0, 'read-only member saw move review')
      await assertNoOverflow(readerPage, 'read-only session overflowed the narrow viewport')

      withDb(dbPath, db => runSql(db, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, `[{"Permission":"workspace:read"}]`, fixture.workspace))
      await go(readerPage, sessionURL)
      await readerPage.waitForLoadState('networkidle')
      const deniedText = await bodyText(readerPage)
      assert.ok(!deniedText.includes('Move session') && !deniedText.includes('Move Session'), 'denied member saw session detail')
    } finally {
      await ownerContext.close()
      await readerContext.close()
    }
  }, true)
})
test('SSR client outbound message compose review cancel confirm and history', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, dbPath) => {
    const fixture = withDb(dbPath, db => {
      const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id
      const ownerID = db.prepare(`SELECT id FROM users WHERE email = ?`).get(owner).id
      const stamp = timestampWithNanoseconds(new Date())
      const addClient = (name, email) => insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, email, version, created_at, updated_at) VALUES (?, ?, ?, ?, 1, ?, ?) RETURNING id`, workspace, ownerID, name, email, stamp, stamp)
      const verify = (clientID, email) => runSql(db, `INSERT INTO client_email_verification_history (workspace_id, client_id, email, method, actor_user_id, evidence, created_at) VALUES (?, ?, ?, 'attestation', ?, 'Checked identity in person', ?)`, workspace, clientID, email, ownerID, stamp)
      const grant = (clientID, email, purpose) => runSql(db, `INSERT INTO client_communication_preference_events (workspace_id, client_id, actor_id, purpose, channel, decision, source, policy_version, wording, address, created_at) VALUES (?, ?, ?, ?, 'email', 'granted', 'Staff conversation', 'v1', 'May we email you?', ?, ?)`, workspace, clientID, ownerID, purpose, email, stamp)
      const messageClient = addClient('Message Client', 'message@example.com')
      verify(messageClient, 'message@example.com')
      grant(messageClient, 'message@example.com', 'promotional')
      runSql(db, `INSERT INTO workspace_email_operational_approvals (workspace_id, status, lawful_basis, policy_version, categories, revision, approved_by_user_id, approved_at, updated_at) VALUES (?, 'approved', 'Client follow-up requested by the customer', 'dcs-427-operational-email-v1', ?, 1, ?, ?, ?)`, workspace, JSON.stringify(['booking-reminder', 'group-reservation-reminder', 'client-outbound-message-operational']), ownerID, stamp, stamp)
      const blockedClient = addClient('Blocked Client', 'blocked@example.com')
      verify(blockedClient, 'blocked@example.com')
      const historyClient = addClient('History Client', 'history@example.com')
      verify(historyClient, 'history@example.com')
      const addHistory = (purpose, status, lastError, providerID, requestKey, completed) => {
        const dispatchID = insertId(db, `INSERT INTO client_email_dispatches (workspace_id, client_id, purpose, channel, template, source_type, source_id, source_version, request_key, recipient_address, grant_version, status, attempt_count, idempotency_key, request_hash, token_key_version, provider_message_id, last_error, created_at, updated_at, completed_at) VALUES (?, ?, ?, 'email', ?, 'client_outbound_message', 1, '1', ?, 'history@example.com', 1, ?, 1, ?, ?, 0, ?, ?, ?, ?, ?) RETURNING id`, workspace, historyClient, purpose, `client-outbound-message-${purpose}`, `client-message:${requestKey}`, status, `client-email/secret-${requestKey}`, 'hash-secret', providerID, lastError, stamp, stamp, completed)
        runSql(db, `INSERT INTO client_outbound_messages (workspace_id, client_id, purpose, channel, recipient_address, subject, body, request_key, grant_version, dispatch_id, created_at, updated_at) VALUES (?, ?, ?, 'email', 'history@example.com', ?, ?, ?, 1, ?, ?, ?)`, workspace, historyClient, purpose, `History ${status}`, `Body for ${status}`, requestKey, dispatchID, stamp, stamp)
      }
      addHistory('operational', 'queued', '', '', 'secret-history-request-queued', null)
      addHistory('operational', 'accepted', '', 'msg-accepted', 'secret-history-request-accepted', null)
      addHistory('operational', 'delivered', '', 'msg-delivered', 'secret-history-request-delivered', stamp)
      addHistory('operational', 'failed', 'provider-rejected', '', 'secret-history-request-failed', null)
      addHistory('operational', 'unknown', 'provider-outcome-unknown', '', 'secret-history-request-unknown', null)
      addHistory('promotional', 'suppressed', 'withdrawn', '', 'secret-history-request-suppressed', stamp)
      addHistory('promotional', 'reconciliation', 'retry-window-expired', '', 'secret-history-request-reconciliation', stamp)
      return { workspace, ownerID, messageClient, blockedClient, historyClient }
    })
    const messagePath = `${origin}/workspaces/${fixture.workspace}/clients/${encodeKey('client', fixture.messageClient)}`
    const blockedPath = `${origin}/workspaces/${fixture.workspace}/clients/${encodeKey('client', fixture.blockedClient)}`
    const historyPath = `${origin}/workspaces/${fixture.workspace}/clients/${encodeKey('client', fixture.historyClient)}`
    const [context, page] = await openTab(origin, owner, { width: 390, height: 844, javaScript: true })
    const [memberContext, memberPage] = await openTab(origin, member, { width: 390, height: 844, javaScript: true })
    try {
      await go(page, messagePath)
      await waitVisible(page, page.getByRole('link', { name: 'Compose message' }))
      await page.getByRole('link', { name: 'Compose message' }).focus()
      await page.keyboard.press('Enter')
      await wait(page, `location.pathname.endsWith('/messages/new') && document.body.innerText.includes('Recipient and channel')`, 'compose page did not open')
      await wait(page, `document.activeElement?.tagName === 'H1'`, 'compose heading did not receive focus')
      await assertNoOverflow(page, 'compose page overflowed narrow viewport')

      await page.getByRole('button', { name: 'Review message' }).click()
      await waitVisible(page, page.locator('[role="alert"][tabindex="-1"]'))
      await wait(page, `document.activeElement?.getAttribute('role') === 'alert'`, 'validation error did not receive focus')
      assert.match(await page.locator('[role="alert"][tabindex="-1"]').innerText(), /Choose the purpose\./)

      await page.locator('input[name="message-purpose"][value="operational"]').check()
      await page.locator('#message-subject').fill('Reviewed subject')
      await page.locator('#message-body').fill('Exact reviewed body.\nSecond line.')
      await page.getByRole('button', { name: 'Review message' }).click()
      await wait(page, `document.activeElement?.tagName === 'H2' && document.activeElement.textContent === 'Review message'`, 'review heading did not receive focus')
      const reviewText = await bodyText(page)
      for (const expected of ['Recipient', 'message@example.com', 'Email', 'Operational email', 'Workspace-approved operational lawful basis', 'Authorization', 'exact message', 'Exact subject', 'Reviewed subject', 'Exact reviewed body.', 'Second line.', 'Provider acceptance does not confirm delivery', 'withdrawal link']) {
        assert.ok(reviewText.includes(expected), `review missing ${expected}`)
      }
      assert.equal(withDb(dbPath, db => db.prepare(`SELECT COUNT(*) AS count FROM client_outbound_messages WHERE client_id = ?`).get(fixture.messageClient).count), 0, 'review created a message before confirmation')
      await page.locator('#message-confirm').check()
      await page.getByRole('button', { name: 'Cancel', exact: true }).click()
      await wait(page, `document.body.innerText.includes('Recipient and channel') && document.querySelector('#message-subject')?.value === 'Reviewed subject' && document.querySelector('#message-body')?.value.includes('Second line.')`, 'cancel review did not preserve the draft')
      assert.equal(withDb(dbPath, db => db.prepare(`SELECT COUNT(*) AS count FROM client_outbound_messages WHERE client_id = ?`).get(fixture.messageClient).count), 0, 'cancel review created a message')

      await page.getByRole('button', { name: 'Review message' }).click()
      await wait(page, `document.activeElement?.tagName === 'H2'`, 'second review heading did not receive focus')
      assert.equal(await page.locator('#message-confirm').isChecked(), false)
      await page.locator('#message-confirm').check()
      await page.getByRole('button', { name: 'Confirm and send' }).click()
      await wait(page, `document.body.innerText.includes('Message queued') && document.body.innerText.includes('Queued — not sent yet')`, 'queued result did not appear')
      const queuedText = await bodyText(page)
      assert.ok(!queuedText.includes('Delivered to mail server'), 'queued result claimed delivered')
      const rows = withDb(dbPath, db => ({
        messages: db.prepare(`SELECT subject, body, request_key, dispatch_id FROM client_outbound_messages WHERE client_id = ?`).all(fixture.messageClient),
        dispatches: db.prepare(`SELECT COUNT(*) AS count FROM client_email_dispatches WHERE client_id = ?`).get(fixture.messageClient).count,
        jobs: db.prepare(`SELECT COUNT(*) AS count FROM background_jobs WHERE kind = 'client-email-dispatch'`).get().count,
      }))
      assert.equal(rows.messages.length, 1)
      assert.equal(rows.messages[0].subject, 'Reviewed subject')
      assert.equal(rows.messages[0].body, 'Exact reviewed body.\nSecond line.')
      assert.ok(rows.messages[0].dispatch_id)
      assert.equal(rows.dispatches, 1)
      assert.equal(rows.jobs, 1)
      await go(page, messagePath)
      await waitVisible(page, page.getByRole('heading', { name: 'Outbound messages' }))
      await wait(page, `document.body.innerText.includes('Reviewed subject') && document.body.innerText.includes('Failed') && document.body.innerText.includes('The workspace Resend configuration is unavailable.')`, 'failed provider outcome did not appear in client history', 15000)
      const clientHistoryText = await bodyText(page)
      assert.ok(!clientHistoryText.includes('Delivered to mail server'), 'unaccepted message claimed delivered')
      await assertNoOverflow(page, 'client message history overflowed narrow viewport')

      await go(page, blockedPath)
      await waitVisible(page, page.getByRole('link', { name: 'Compose message' }))
      await page.getByRole('link', { name: 'Compose message' }).click()
      await wait(page, `location.pathname.endsWith('/messages/new') && document.activeElement?.tagName === 'H1'`, 'blocked client compose did not open')
      await page.locator('input[name="message-purpose"][value="operational"]').check()
      await page.locator('#message-subject').fill('Draft kept after permission change')
      await page.locator('#message-body').fill('Body kept after permission change')
      await page.getByRole('button', { name: 'Review message' }).click()
      await wait(page, `document.activeElement?.tagName === 'H2'`, 'blocked review did not open')
      withDb(dbPath, db => runSql(db, `INSERT INTO client_communication_preference_events (workspace_id, client_id, actor_id, purpose, channel, decision, source, policy_version, wording, address, created_at) VALUES (?, ?, ?, 'operational', 'email', 'withdrawn', 'Staff', 'v1', 'Withdrawn before send', 'blocked@example.com', ?)`, fixture.workspace, fixture.blockedClient, fixture.ownerID, timestampWithNanoseconds(new Date())))
      await page.locator('#message-confirm').check()
      await page.getByRole('button', { name: 'Confirm and send' }).click()
      await waitVisible(page, page.locator('[role="alert"][tabindex="-1"]'))
      assert.match(await page.locator('[role="alert"][tabindex="-1"]').innerText(), /Not queued: the permission was withdrawn/)
      await wait(page, `document.activeElement?.getAttribute('role') === 'alert'`, 'blocked send alert did not receive focus')
      assert.equal(withDb(dbPath, db => db.prepare(`SELECT COUNT(*) AS count FROM client_outbound_messages WHERE client_id = ?`).get(fixture.blockedClient).count), 0, 'blocked send created a message')
      await page.getByRole('button', { name: 'Cancel', exact: true }).click()
      await wait(page, `document.querySelector('#message-subject')?.value === 'Draft kept after permission change' && document.querySelector('#message-body')?.value === 'Body kept after permission change'`, 'blocked send discarded the draft')

      await go(page, historyPath)
      await waitVisible(page, page.getByRole('heading', { name: 'Outbound messages' }))
      const historyText = await bodyText(page)
      for (const expected of ['Queued — not sent yet', 'Provider accepted — not yet delivered', 'Delivered to mail server — does not confirm reading', 'Failed', 'Outcome unknown', 'Not sent — suppressed', 'Needs reconciliation', 'The provider rejected the message.', 'The provider outcome is unknown. Retry is limited to 24 hours.', 'Permission was withdrawn before sending.', 'manual reconciliation is required.', 'Manual reconciliation is required before a new message.']) {
        assert.ok(historyText.includes(expected), `seeded message history missing ${expected}`)
      }
      for (const secret of ['secret-history-request', 'client-message:secret', 'client-email/secret', 'hash-secret']) {
        assert.ok(!historyText.includes(secret), `message history leaked ${secret}`)
      }
      await assertNoOverflow(page, 'seeded message history overflowed narrow viewport')

      withDb(dbPath, db => runSql(db, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, `[{"Permission":"workspace:read"},{"Permission":"clients:read"},{"Permission":"communication_preferences:read"}]`, fixture.workspace))
      await go(memberPage, `${messagePath}/messages/new`)
      await waitVisible(memberPage, memberPage.getByText('Read-only access:'))
      assert.equal(await memberPage.getByRole('button', { name: 'Review message' }).count(), 0, 'read-only member can send messages')
      await assertNoOverflow(memberPage, 'read-only compose overflowed narrow viewport')
      withDb(dbPath, db => runSql(db, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, `[{"Permission":"workspace:read"},{"Permission":"clients:read"}]`, fixture.workspace))
      await go(memberPage, `${messagePath}/messages/new`)
      await memberPage.waitForLoadState('networkidle')
      assert.equal(await memberPage.locator('#message-subject').count(), 0, 'member without preference read saw the compose form')
      assert.equal(await memberPage.getByRole('button', { name: 'Confirm and send' }).count(), 0, 'member without preference read saw confirm controls')
    } finally {
      await context.close()
      await memberContext.close()
    }
  }, true)
})
for (const profile of [
  { app: 'root', options: {} },
  { app: 'generated-followups', options: { capabilities: 'Core,Identity,Agent,Clients,Catalog,Transactions,Files,GroupSessions' } },
]) {
test(`JavaScript session follow-up setup, review, confirm, cancel, read-only and denied access ${profile.app}`, { timeout: 900_000 }, async () => {
  await appFixture(profile.app, false, async (origin, dbPath) => {
    const fixture = withDb(dbPath, db => {
      const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id
      const ownerID = db.prepare(`SELECT id FROM users WHERE email = ?`).get(owner).id
      const stamp = timestampWithNanoseconds(new Date())
      const client = insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, email, version, created_at, updated_at) VALUES (?, ?, 'Follow Client', 'follow@example.com', 1, ?, ?) RETURNING id`, workspace, ownerID, stamp, stamp)
      runSql(db, `INSERT INTO client_email_verification_history (workspace_id, client_id, email, method, actor_user_id, evidence, created_at) VALUES (?, ?, 'follow@example.com', 'attestation', ?, 'Checked identity in person', ?)`, workspace, client, ownerID, stamp)
      runSql(db, `INSERT INTO client_communication_preference_events (workspace_id, client_id, actor_id, purpose, channel, decision, source, policy_version, wording, address, created_at) VALUES (?, ?, ?, 'promotional', 'email', 'granted', 'Staff conversation', 'v1', 'May we follow up?', 'follow@example.com', ?)`, workspace, client, ownerID, stamp)
      const resource = insertId(db, `INSERT INTO scheduling_resources (workspace_id, name) VALUES (?, 'Follow Room') RETURNING id`, workspace)
      const entry = insertId(db, `INSERT INTO catalog_entries (workspace_id, name, duration_minutes) VALUES (?, 'Follow Session', 60) RETURNING id`, workspace)
      const booking = insertId(db, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status) VALUES (?, ?, ?, '2030-01-02T10:00:00.000000000Z', '2030-01-02T11:00:00.000000000Z', 'group') RETURNING id`, workspace, resource, entry)
      runSql(db, `INSERT INTO scheduling_group_sessions (booking_id, workspace_id, capacity) VALUES (?, ?, 2)`, booking, workspace)
      const reservation = insertId(db, `INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status, courtesy_state, attendance) VALUES (?, ?, ?, 'confirmed', 'used', 'attended') RETURNING id`, workspace, booking, client)
      runSql(db, `INSERT INTO scheduling_attendance_events (workspace_id, reservation_id, status, reason, actor_user_id, request_key, created_at) VALUES (?, ?, 'attended', '', ?, 'browser-follow-attendance', ?)`, workspace, reservation, ownerID, stamp)
      return { workspace, client, booking, reservation }
    })
    const clientPath = `${origin}/workspaces/${fixture.workspace}/clients/${encodeKey('client', fixture.client)}`
    const followPath = `${clientPath}/follow-ups`
    const [context, page] = await openTab(origin, owner, { width: 390, height: 844, javaScript: true })
    const [memberContext, memberPage] = await openTab(origin, member, { width: 390, height: 844, javaScript: true })
    try {
      await go(page, `${origin}/workspaces/${fixture.workspace}/settings/client-followups`)
      await waitVisible(page, page.getByRole('heading', { name: 'Complimentary follow-up' }))
      await page.locator('#followup-settings-enabled').check()
      await page.locator('#followup-settings-subject').fill('Thank you, {client_name}')
      await page.locator('#followup-settings-body').fill('We hope to see you again at {session_name}.')
      await page.getByRole('button', { name: 'Save follow-up settings' }).click()
      await waitVisible(page, page.getByRole('status').filter({ hasText: 'Follow-up settings saved.' }))
      await assertNoOverflow(page, 'follow-up settings overflowed narrow viewport')

      await go(page, clientPath)
      const link = page.getByRole('link', { name: 'Review and schedule follow-up' })
      await waitVisible(page, link)
      await link.focus()
      await page.keyboard.press('Enter')
      await wait(page, `location.pathname.endsWith('/follow-ups') && document.activeElement?.tagName === 'H1'`, 'follow-up review entry did not focus its heading')
      await assertNoOverflow(page, 'follow-up selection overflowed narrow viewport')
      const radio = page.locator('input[name="followup-event"]')
      await waitVisible(page, radio)
      await radio.check()
      await page.getByRole('button', { name: 'Review follow-up' }).click()
      await wait(page, `document.activeElement?.tagName === 'H1' && document.activeElement.textContent === 'Review follow-up'`, 'follow-up review heading did not focus')
      const reviewText = await bodyText(page)
      for (const expected of ['Follow Client', 'follow@example.com', 'Current permission', 'Permission recorded', 'Approved promotional email', '24 hours after attendance is recorded', 'Exact approved subject', 'Thank you, Follow Client', 'Exact approved message', 'We hope to see you again at Follow Session.', 'Provider acceptance does not confirm delivery', 'unsubscribe link in the URL fragment']) {
        assert.ok(reviewText.includes(expected), `follow-up review missing ${expected}`)
      }
      await page.getByRole('button', { name: 'Confirm follow-up' }).click()
      await waitVisible(page, page.locator('[role="alert"][tabindex="-1"]'))
      assert.match(await page.locator('[role="alert"][tabindex="-1"]').innerText(), /Confirm the follow-up explicitly\./)
      await page.getByRole('button', { name: 'Cancel' }).click()
      await wait(page, `document.querySelector('input[name="followup-event"]')?.checked === true`, 'cancel review did not preserve the selected event')
      await page.getByRole('button', { name: 'Review follow-up' }).click()
      await wait(page, `document.activeElement?.textContent === 'Review follow-up'`, 'second review did not open')
      await page.locator('#followup-confirm').check()
      await page.getByRole('button', { name: 'Confirm follow-up' }).click()
      await wait(page, `document.activeElement?.textContent === 'Follow-up scheduled' && document.body.innerText.includes('Pending — scheduled, not sent yet')`, 'scheduled follow-up state did not appear')
      let saved = withDb(dbPath, db => ({
        followUps: db.prepare(`SELECT status FROM client_follow_ups WHERE client_id = ?`).all(fixture.client),
        dispatches: db.prepare(`SELECT status FROM client_email_dispatches WHERE client_id = ?`).all(fixture.client),
        jobs: db.prepare(`SELECT COUNT(*) AS count FROM background_jobs WHERE kind = 'client-email-dispatch'`).get().count,
      }))
      assert.equal(saved.followUps.length, 1)
      assert.equal(saved.followUps[0].status, 'pending')
      assert.equal(saved.dispatches.length, 1)
      assert.equal(saved.dispatches[0].status, 'queued')
      assert.equal(saved.jobs, 1)
      await page.getByRole('button', { name: 'Cancel follow-up' }).click()
      await wait(page, `document.activeElement?.textContent === 'Confirm cancellation'`, 'cancel follow-up confirmation did not receive focus')
      await page.getByRole('button', { name: 'Confirm cancellation' }).click()
      await waitVisible(page, page.getByText('Current state: Canceled — not sent — An authorized staff member canceled this follow-up.'))
      saved = withDb(dbPath, db => ({
        followUps: db.prepare(`SELECT status FROM client_follow_ups WHERE client_id = ?`).all(fixture.client),
        dispatches: db.prepare(`SELECT status FROM client_email_dispatches WHERE client_id = ?`).all(fixture.client),
      }))
      assert.equal(saved.followUps[0].status, 'canceled')
      assert.equal(saved.dispatches[0].status, 'canceled')
      await assertNoOverflow(page, 'scheduled and canceled follow-up overflowed narrow viewport')

      withDb(dbPath, db => runSql(db, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, `[{"Permission":"workspace:read"},{"Permission":"clients:read"},{"Permission":"communication_preferences:read"},{"Permission":"client_followups:read"}]`, fixture.workspace))
      await go(memberPage, followPath)
      await waitVisible(memberPage, memberPage.getByRole('heading', { name: 'Complimentary follow-up' }))
      await waitVisible(memberPage, memberPage.getByText('Read-only access:'))
      assert.equal(await memberPage.getByRole('button', { name: 'Review follow-up' }).isDisabled(), true, 'read-only member can review a follow-up')
      assert.equal(await memberPage.getByRole('button', { name: 'Cancel follow-up' }).count(), 0, 'read-only member can cancel a follow-up')
      await assertNoOverflow(memberPage, 'read-only follow-up overflowed narrow viewport')
      withDb(dbPath, db => runSql(db, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, `[{"Permission":"workspace:read"},{"Permission":"clients:read"}]`, fixture.workspace))
      await go(memberPage, followPath)
      await waitVisible(memberPage, memberPage.getByText('Follow-up unavailable'))
      assert.ok(!(await bodyText(memberPage)).includes('Complimentary follow-up'), 'denied member saw follow-up details')
    } finally {
      await context.close()
      await memberContext.close()
    }
  }, true, profile.options)
})
}

for (const profile of [
  { app: 'root', options: {} },
  { app: 'generated-followups', options: { capabilities: 'Core,Identity,Agent,Clients,Catalog,Transactions,Files,GroupSessions' } },
]) {
test(`JavaScript session and booking follow-up context, state, suppression, read-only and denied access ${profile.app}`, { timeout: 900_000 }, async () => {
  await appFixture(profile.app, false, async (origin, dbPath) => {
    const fixture = withDb(dbPath, db => {
      const workspace = db.prepare(`SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id = wm.user_id WHERE u.email = ?`).get(owner).id
      const ownerID = db.prepare(`SELECT id FROM users WHERE email = ?`).get(owner).id
      const stamp = timestampWithNanoseconds(new Date())
      const addClient = (name, email) => {
        const client = insertId(db, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, email, version, created_at, updated_at) VALUES (?, ?, ?, ?, 1, ?, ?) RETURNING id`, workspace, ownerID, name, email, stamp, stamp)
        runSql(db, `INSERT INTO client_email_verification_history (workspace_id, client_id, email, method, actor_user_id, evidence, created_at) VALUES (?, ?, ?, 'attestation', ?, 'Checked identity in person', ?)`, workspace, client, email, ownerID, stamp)
        runSql(db, `INSERT INTO client_communication_preference_events (workspace_id, client_id, actor_id, purpose, channel, decision, source, policy_version, wording, address, created_at) VALUES (?, ?, ?, 'promotional', 'email', 'granted', 'Staff conversation', 'v1', 'May we follow up?', ?, ?)`, workspace, client, ownerID, email, stamp)
        return client
      }
      const activeClient = addClient('Context Client', 'context@example.com')
      const suppressClient = addClient('Suppress Client', 'suppress@example.com')
      const resource = insertId(db, `INSERT INTO scheduling_resources (workspace_id, name) VALUES (?, 'Follow Room') RETURNING id`, workspace)
      const entry = insertId(db, `INSERT INTO catalog_entries (workspace_id, name, duration_minutes) VALUES (?, 'Follow Session', 60) RETURNING id`, workspace)
      const booking = insertId(db, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status) VALUES (?, ?, ?, '2030-01-02T10:00:00.000000000Z', '2030-01-02T11:00:00.000000000Z', 'group') RETURNING id`, workspace, resource, entry)
      runSql(db, `INSERT INTO scheduling_group_sessions (booking_id, workspace_id, capacity) VALUES (?, ?, 2)`, booking, workspace)
      const activeReservation = insertId(db, `INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status, courtesy_state, attendance) VALUES (?, ?, ?, 'confirmed', 'used', 'attended') RETURNING id`, workspace, booking, activeClient)
      runSql(db, `INSERT INTO scheduling_attendance_events (workspace_id, reservation_id, status, reason, actor_user_id, request_key, created_at) VALUES (?, ?, 'attended', '', ?, 'browser-context-attendance-1', ?)`, workspace, activeReservation, ownerID, stamp)
      const suppressReservation = insertId(db, `INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status, courtesy_state, attendance) VALUES (?, ?, ?, 'confirmed', 'used', 'attended') RETURNING id`, workspace, booking, suppressClient)
      runSql(db, `INSERT INTO scheduling_attendance_events (workspace_id, reservation_id, status, reason, actor_user_id, request_key, created_at) VALUES (?, ?, 'attended', '', ?, 'browser-context-attendance-2', ?)`, workspace, suppressReservation, ownerID, stamp)
      return { workspace, booking, activeClient, suppressClient }
    })
    const clientBase = id => `${origin}/workspaces/${fixture.workspace}/clients/${encodeKey('client', id)}`
    const sessionPath = `${origin}/workspaces/${fixture.workspace}/scheduling?groupSession=${encodeKey('scheduling_booking', fixture.booking)}`
    const [context, page] = await openTab(origin, owner, { width: 390, height: 844, javaScript: true })
    const [memberContext, memberPage] = await openTab(origin, member, { width: 390, height: 844, javaScript: true })
    try {
      await go(page, `${origin}/workspaces/${fixture.workspace}/settings/client-followups`)
      await waitVisible(page, page.getByRole('heading', { name: 'Complimentary follow-up' }))
      await page.locator('#followup-settings-enabled').check()
      await page.locator('#followup-settings-subject').fill('Thank you, {client_name}')
      await page.locator('#followup-settings-body').fill('We hope to see you again at {session_name}.')
      await page.getByRole('button', { name: 'Save follow-up settings' }).click()
      await waitVisible(page, page.getByRole('status').filter({ hasText: 'Follow-up settings saved.' }))

      await go(page, sessionPath)
      const activeCard = page.locator('li').filter({ hasText: 'Context Client' }).first()
      const suppressCard = page.locator('li').filter({ hasText: 'Suppress Client' }).first()
      const activeReview = activeCard.getByRole('button', { name: 'Review follow-up' })
      await waitVisible(page, activeReview)
      await activeReview.click()
      await wait(page, `document.activeElement?.textContent === 'Review follow-up'`, 'session review heading did not focus')
      const reviewText = await activeCard.innerText()
      for (const expected of ['Context Client', 'context@example.com', 'Current permission', 'Permission recorded', 'Approved promotional email', '24 hours after attendance is recorded', 'Exact approved subject', 'Thank you, Context Client', 'Exact approved message', 'We hope to see you again at Follow Session.', 'Provider acceptance does not confirm delivery', 'unsubscribe link in the URL fragment']) {
        assert.ok(reviewText.includes(expected), `session follow-up review missing ${expected}`)
      }
      await activeCard.getByRole('button', { name: 'Confirm follow-up' }).click()
      await waitVisible(page, activeCard.locator('[role="alert"][tabindex="-1"]'))
      assert.match(await activeCard.locator('[role="alert"][tabindex="-1"]').innerText(), /Confirm the follow-up explicitly\./)
      await activeCard.locator('input[type="checkbox"]').check()
      await activeCard.getByRole('button', { name: 'Confirm follow-up' }).click()
      await waitVisible(page, activeCard.getByText('Pending — scheduled, not sent yet'))
      await assertNoOverflow(page, 'session follow-up context overflowed narrow viewport')
      let saved = withDb(dbPath, db => ({
        followUps: db.prepare(`SELECT status FROM client_follow_ups WHERE client_id = ?`).all(fixture.activeClient),
        dispatches: db.prepare(`SELECT status FROM client_email_dispatches WHERE client_id = ?`).all(fixture.activeClient),
        jobs: db.prepare(`SELECT COUNT(*) AS count FROM background_jobs WHERE kind = 'client-email-dispatch'`).get().count,
      }))
      assert.equal(saved.followUps.length, 1)
      assert.equal(saved.followUps[0].status, 'pending')
      assert.equal(saved.dispatches.length, 1)
      assert.equal(saved.dispatches[0].status, 'queued')
      assert.equal(saved.jobs, 1)

      await go(page, clientBase(fixture.activeClient))
      const activeBookings = page.locator('section[aria-labelledby="bookings-heading"]')
      await waitVisible(page, activeBookings.getByText('Pending — scheduled, not sent yet'))
      const activeBookingText = await activeBookings.innerText()
      for (const expected of ['Pending — scheduled, not sent yet', 'Purpose: Promotional', 'Channel: Email', 'Scheduled:']) {
        assert.ok(activeBookingText.includes(expected), `client booking follow-up context missing ${expected}`)
      }
      await assertNoOverflow(page, 'client booking follow-up context overflowed narrow viewport')
      await activeBookings.getByRole('button', { name: 'Cancel follow-up' }).click()
      await wait(page, `document.activeElement?.textContent === 'Confirm cancellation'`, 'client booking cancel confirmation did not receive focus')
      await activeBookings.getByRole('button', { name: 'Confirm cancellation' }).click()
      await waitVisible(page, activeBookings.getByText('Canceled — not sent — An authorized staff member canceled this follow-up.'))
      await assertNoOverflow(page, 'canceled client booking follow-up overflowed narrow viewport')
      saved = withDb(dbPath, db => ({
        followUps: db.prepare(`SELECT status FROM client_follow_ups WHERE client_id = ?`).all(fixture.activeClient),
        dispatches: db.prepare(`SELECT status FROM client_email_dispatches WHERE client_id = ?`).all(fixture.activeClient),
      }))
      assert.equal(saved.followUps[0].status, 'canceled')
      assert.equal(saved.dispatches[0].status, 'canceled')

      await go(page, sessionPath)
      const canceledCard = page.locator('li').filter({ hasText: 'Context Client' }).first()
      await waitVisible(page, canceledCard.getByText('Canceled — not sent — An authorized staff member canceled this follow-up.'))
      assert.equal(await canceledCard.getByRole('button', { name: 'Review follow-up' }).count(), 0, 'canceled follow-up could be scheduled again')

      const suppressReview = page.locator('li').filter({ hasText: 'Suppress Client' }).first().getByRole('button', { name: 'Review follow-up' })
      await suppressReview.click()
      await wait(page, `document.activeElement?.textContent === 'Review follow-up'`, 'suppress follow-up review did not open')
      const suppressCard2 = page.locator('li').filter({ hasText: 'Suppress Client' }).first()
      await suppressCard2.locator('input[type="checkbox"]').check()
      await suppressCard2.getByRole('button', { name: 'Confirm follow-up' }).click()
      await waitVisible(page, suppressCard2.getByText('Pending — scheduled, not sent yet'))

      await go(page, `${origin}/workspaces/${fixture.workspace}/settings/client-followups`)
      await wait(page, `document.querySelector('#followup-settings-enabled')?.checked === true`, 'follow-up settings did not load for suppression')
      await waitHydrated(page)
      await page.locator('#followup-settings-enabled').uncheck()
      await page.getByRole('button', { name: 'Save follow-up settings' }).click()
      await waitVisible(page, page.getByRole('status').filter({ hasText: 'Follow-up settings saved.' }))

      await go(page, clientBase(fixture.suppressClient))
      const suppressBookings = page.locator('section[aria-labelledby="bookings-heading"]')
      await waitVisible(page, suppressBookings.getByText('Suppressed — not sent — Follow-up delivery was disabled.'))
      assert.equal(await suppressBookings.getByRole('button', { name: 'Cancel follow-up' }).count(), 0, 'suppressed follow-up can be canceled')
      await assertNoOverflow(page, 'suppressed client booking follow-up overflowed narrow viewport')
      saved = withDb(dbPath, db => ({
        followUps: db.prepare(`SELECT status, suppression_reason FROM client_follow_ups WHERE client_id = ?`).all(fixture.suppressClient),
        dispatches: db.prepare(`SELECT status FROM client_email_dispatches WHERE client_id = ?`).all(fixture.suppressClient),
      }))
      assert.equal(saved.followUps.length, 1)
      assert.equal(saved.followUps[0].status, 'suppressed')
      assert.equal(saved.followUps[0].suppression_reason, 'follow-ups-disabled')
      assert.equal(saved.dispatches[0].status, 'suppressed')

      const readOnlyGrants = JSON.stringify([
        { Permission: 'workspace:read' }, { Permission: 'clients:read' }, { Permission: 'bookings:read' },
        { Permission: 'scheduling_resources:read' }, { Permission: 'catalog_entries:read' },
        { Permission: 'engagements:read' },
        { Permission: 'communication_preferences:read' }, { Permission: 'client_followups:read' },
      ])
      withDb(dbPath, db => runSql(db, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, readOnlyGrants, fixture.workspace))
      await go(memberPage, sessionPath)
      const memberSuppressCard = memberPage.locator('li').filter({ hasText: 'Suppress Client' }).first()
      await waitVisible(memberPage, memberSuppressCard.getByText('Suppressed — not sent — Follow-up delivery was disabled.'))
      assert.equal(await memberPage.getByRole('button', { name: 'Review follow-up' }).count(), 0, 'read-only member can review a follow-up in session context')
      assert.equal(await memberPage.getByRole('button', { name: 'Cancel follow-up' }).count(), 0, 'read-only member can cancel a follow-up in session context')
      await go(memberPage, clientBase(fixture.activeClient))
      const memberActiveBookings = memberPage.locator('section[aria-labelledby="bookings-heading"]')
      await waitVisible(memberPage, memberActiveBookings.getByText('Canceled — not sent — An authorized staff member canceled this follow-up.'))
      assert.equal(await memberActiveBookings.getByRole('button', { name: 'Review follow-up' }).count(), 0, 'read-only member can review a follow-up in booking context')
      assert.equal(await memberActiveBookings.getByRole('button', { name: 'Cancel follow-up' }).count(), 0, 'read-only member can cancel a follow-up in booking context')
      await assertNoOverflow(memberPage, 'read-only booking follow-up context overflowed narrow viewport')

      const deniedGrants = JSON.stringify([
        { Permission: 'workspace:read' }, { Permission: 'clients:read' }, { Permission: 'bookings:read' },
        { Permission: 'scheduling_resources:read' }, { Permission: 'catalog_entries:read' },
        { Permission: 'engagements:read' },
      ])
      withDb(dbPath, db => runSql(db, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, deniedGrants, fixture.workspace))
      await go(memberPage, sessionPath)
      await waitVisible(memberPage, memberPage.getByText('Complimentary follow-up is unavailable or you do not have permission to view it.').first())
      const deniedSessionText = await bodyText(memberPage)
      assert.ok(!deniedSessionText.includes('Suppressed — not sent') && !deniedSessionText.includes('Canceled — not sent'), 'denied member saw follow-up state in session context')
      assert.equal(await memberPage.getByRole('button', { name: 'Review follow-up' }).count(), 0, 'denied member can review a follow-up in session context')
      await go(memberPage, clientBase(fixture.suppressClient))
      await waitVisible(memberPage, memberPage.getByText('Complimentary follow-up is unavailable or you do not have permission to view it.').first())
      const deniedClientText = await bodyText(memberPage)
      assert.ok(!deniedClientText.includes('Suppressed — not sent'), 'denied member saw follow-up state in booking context')
    } finally {
      await context.close()
      await memberContext.close()
    }
  }, true, profile.options)
})
}
