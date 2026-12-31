import { waitForSignIn } from './browser-smoke.mjs'
import assert from 'node:assert/strict'
import { createServer as createHTTPServer, request as httpRequest } from 'node:http'
import { createServer } from 'node:net'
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
  reservePort,
  run,
  seedBinary,
  setupHarness,
  signIn,
  teardownHarness,
  wait,
} from './ssr-regression-harness.mjs'
import { encodeKey } from './ssr-regression-ids.mjs'

before(setupHarness)
after(teardownHarness)

test('SSR keeps the reading position when scripts finish loading', async () => {
  await appFixture('root', false, async (origin, file) => {
    const workspace = run(seedBinary, [file, 'workspace']).trim()
    const db = new DatabaseSync(file)
    let engagement
    try {
      const now = new Date().toISOString()
      const client = db.prepare("INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) SELECT ?,id,'Ada',1,?,? FROM users WHERE email=? RETURNING id").get(workspace, now, now, owner)
      const stage = db.prepare("INSERT INTO engagement_stages(workspace_id,name,kind,position) VALUES(?,'Active','open',1) RETURNING id").get(workspace)
      engagement = db.prepare("INSERT INTO engagements(workspace_id,client_id,stage_id,name,notes) VALUES(?,?,?,'Contract','') RETURNING id").get(workspace, client.id, stage.id)
    } finally {
      db.close()
    }
    const [context, page] = await contextPage(360, 840)
    const scripts = Promise.withResolvers()
    try {
      await signIn(page, origin)
      await page.route('**/*', async route => {
        if (route.request().resourceType() === 'script') await scripts.promise
        await route.continue()
      })
      await page.goto(`${origin}/workspaces/${workspace}/engagements/${encodeKey('engagement', engagement.id)}`, { waitUntil: 'commit' })
      const edit = page.getByRole('button', { name: 'Edit agreement' })
      await edit.evaluate(button => button.scrollIntoView({ block: 'center' }))
      const position = await page.evaluate(() => window.scrollY)
      assert.ok(position > 0)
      scripts.resolve()
      await page.waitForLoadState('load')
      await waitForInteractiveShell(page)
      assert.equal(await page.evaluate(() => window.scrollY), position)
    } finally {
      scripts.resolve()
      await context.close()
    }
  })
})

test('SSR failed journeys close their own pages and release the next fixture', async () => {
  const [outer, retained] = await contextPage()
  try {
    let abandoned, previous
    await assert.rejects(appFixture('root', false, async (_, file) => {
      previous = file
      const [, page] = await contextPage()
      abandoned = page
      throw new Error('interrupted journey')
    }), /interrupted journey/)
    assert.equal(abandoned.isClosed(), true)
    assert.equal(retained.isClosed(), false)
    await appFixture('root', false, async (_, file) => {
      assert.notEqual(file, previous)
    })
  } finally {
    await outer.close()
  }
})

test('SSR generated file history returns to the filtered list after upload', async () => {
  await appFixture('generated', false, async (origin, file) => {
    const workspace = run(seedBinary, [file, 'workspace']).trim()
    const [context, page] = await contextPage()
    try {
      await signIn(page, origin, owner)
      const list = `${origin}/workspaces/${workspace}/files?q=report`
      await go(page, list)
      await page.locator('#file-upload').setInputFiles({
        name: 'report.txt', mimeType: 'text/plain', buffer: Buffer.from('Monthly report'),
      })
      await page.getByRole('button', { name: 'Upload file', exact: true }).click()
      const history = page.getByRole('link', { name: 'Version history: report.txt' })
      await history.press('Enter')
      await page.getByRole('link', { name: 'Version 1', exact: true }).waitFor()
      await page.getByRole('link', { name: 'Back to files', exact: true }).press('Enter')
      await page.waitForURL(list)
      await history.waitFor()
      assert(await history.evaluate(link => link === document.activeElement))
    } finally {
      await context.close()
    }
  })
})

test('SSR stage setup restores only the signed-in actor’s drafts after expiry', async () => {
  await appFixture(process.env.DCS435_APP || 'root', false, async (origin, file) => {
    const workspace = run(seedBinary, [file, 'workspace']).trim()
    const db = new DatabaseSync(file)
    try {
      const grants = ['workspace:read', 'clients:read', 'engagements:read', 'engagements:create', 'engagement_stages:read', 'engagement_stages:create']
      db.prepare("UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'")
        .run(JSON.stringify(grants.map(Permission => ({ Permission }))), workspace)
    } finally {
      db.close()
    }
    const path = `/workspaces/${workspace}/engagements/new`
    const [context, page] = await contextPage(1280, 800)
    try {
      await signIn(page, origin)
      await page.goto(origin + path)
      await waitForInteractiveShell(page)
      const first = page.locator('input[data-stage-name]').first()
      const initial = await first.inputValue()
      async function resumeAs(email) {
        await context.clearCookies({ name: 'session' })
        await page.getByRole('button', { name: 'Use these stages' }).click()
        await page.waitForURL(url => url.pathname === '/login' && url.searchParams.get('return_to') === path)
        await waitForSignIn(page, 60000)
        await page.locator('#email').fill(email)
        await page.locator('#password').fill(password)
        await page.locator('form:has(#email) button[type="submit"]').click()
        await page.waitForURL(origin + path)
        await waitForInteractiveShell(page)
      }
      await first.fill('Owner draft')
      await resumeAs(member)
      assert.equal(await first.inputValue(), initial)
      await first.fill('Member draft')
      await resumeAs(owner)
      assert.equal(await first.inputValue(), 'Owner draft')
    } finally {
      await context.close()
    }
  }, true)
})

test('SSR stage setup preserves independent drafts and opens creation in place', async () => {
  await appFixture(process.env.DCS435_APP || 'root', false, async (origin, file) => {
    const workspace = run(seedBinary, [file, 'workspace']).trim()
    const [context, page] = await contextPage(1280, 800)
    try {
      await signIn(page, origin)
      await page.goto(`${origin}/workspaces/${workspace}/engagements/new`)
      await waitForInteractiveShell(page)
      const first = page.locator('input[data-stage-name]').first()
      const flows = page.getByRole('button', { name: 'Use this flow' })
      const other = await context.newPage()
      await other.goto(`${origin}/workspaces/${workspace}/settings/engagement-stages`)
      const competingDraft = other.locator('input[data-stage-name]').first()
      await competingDraft.fill('Competing flow')
      page.setDefaultTimeout(10000)
      other.setDefaultTimeout(10000)
      await first.fill('First draft')
      await flows.nth(1).click()
      const longName = 'SecondDraftWithAnUnbrokenStageNameThatNeedsToWrapOnMobile'
      await first.fill(longName)
      await flows.first().click()
      assert.equal(await first.inputValue(), 'First draft')
      await flows.nth(1).click()
      assert.equal(await first.inputValue(), longName)
      let writes = 0
      let failRead = true
      await page.route('**/*', async (route) => {
        if (writes === 1 && failRead && route.request().method() === 'GET' && route.request().resourceType() === 'fetch') {
          failRead = false
          return route.abort()
        }
        if (route.request().method() !== 'POST' || !route.request().postData()?.includes('Second')) return route.continue()
        if (++writes === 2) await route.fetch()
        await route.abort()
      })
      const save = page.getByRole('button', { name: 'Use these stages' })
      await save.click()
      const check = page.getByRole('button', { name: 'Check saved stages' })
      await check.waitFor()
      assert.ok(await save.isDisabled())
      await check.click()
      await page.locator('#stage-setup-save-error').filter({ hasText: 'could not be saved' }).waitFor()
      assert.equal(await first.inputValue(), longName)
      assert.equal(writes, 1)
      await save.click()
      await page.locator('#stages-ready-title').waitFor()
      assert.equal(writes, 2)
      await page.setViewportSize({ width: 360, height: 800 })
      await assertStageFits(page.locator('section[aria-labelledby="stages-ready-title"]'), `New engagements will start in ${longName}.`)
      await assertNoOverflow(page, 'stages ready')
      if (process.env.STAGE_EVIDENCE_DIR) await page.screenshot({ path: `${process.env.STAGE_EVIDENCE_DIR}/eng-ready-en.png` })
      const staleSave = other.getByRole('button', { name: 'Use these stages' })
      await staleSave.click()
      await other.locator('#stage-setup-save-error').filter({ hasText: 'Different stages' }).waitFor()
      assert.equal(await competingDraft.inputValue(), 'Competing flow')
      assert.equal(await staleSave.isDisabled(), true)
      assert.equal(await other.getByRole('button', { name: 'Try again' }).count(), 0)
      await page.getByRole('button', { name: 'Create engagement', exact: true }).click()
      await page.locator('#engagement-stage').waitFor()
    } finally {
      await context.close()
    }
  }, true)
})

async function assertStageFits(dialog, name) {
  const label = dialog.getByText(name, { exact: true })
  await label.waitFor()
  assert.ok(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth), 'stage dialog scrolls horizontally')
  assert.ok(await label.evaluate(el => {
    const range = document.createRange()
    range.selectNodeContents(el)
    const box = el.getBoundingClientRect()
    return [...range.getClientRects()].every(rect => rect.left >= box.left - 1 && rect.right <= box.right + 1)
  }), 'stage name spills outside its label')
}

async function assertFocusedAction(page, dialog, label) {
  const action = dialog.getByRole('button', { name: label, exact: true })
  await action.and(page.locator(':focus')).waitFor()
  await dialog.evaluate(el => Promise.all(el.getAnimations({ subtree: true }).map(a => a.finished)))
  assert.ok(await action.evaluate(el => {
    const box = el.getBoundingClientRect()
    const frame = el.closest('[role=alertdialog]').getBoundingClientRect()
    return el === document.activeElement && box.height >= 44 &&
      box.left >= Math.max(0, frame.left) && box.right <= Math.min(innerWidth, frame.right) &&
      box.top >= Math.max(0, frame.top) && box.bottom <= Math.min(innerHeight, frame.bottom) &&
      el.scrollHeight <= el.clientHeight && el.scrollWidth <= el.clientWidth
  }), `${label} must be fully visible while focused`)
}

for (const app of ['root', 'generated-full']) {
  test(`SSR short stage archive alert returns to its trigger (${app})`, async () => {
    await appFixture(app, false, async (origin, file) => {
      const workspace = run(seedBinary, [file, 'workspace']).trim()
      const db = new DatabaseSync(file)
      try {
        db.prepare("INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Delivery', 'open', 1), (?, 'Other', 'open', 2)").run(workspace, workspace)
      } finally {
        db.close()
      }
      const [context, page] = await contextPage(240, 180)
      try {
        await signIn(page, origin)
        await page.goto(`${origin}/workspaces/${workspace}/settings/engagement-stages`)
        await waitForInteractiveShell(page)
        const trigger = page.getByRole('button', { name: 'Stage actions for Delivery' })
        await trigger.press('Enter')
        await page.getByRole('menuitem', { name: 'Archive Delivery' }).press('Enter')
        const dialog = page.getByRole('alertdialog')
        await assertFocusedAction(page, dialog, 'Cancel')
        await dialog.getByRole('checkbox').press('Space')
        await page.keyboard.press('Tab')
        await assertFocusedAction(page, dialog, 'Cancel')
        await page.keyboard.press('Tab')
        await assertFocusedAction(page, dialog, 'Confirm archive')
        if (process.env.BOARD_EVIDENCE_DIR) await page.screenshot({ path: `${process.env.BOARD_EVIDENCE_DIR}/${app}-archive-short.png` })
        await page.keyboard.press('Shift+Tab')
        await assertFocusedAction(page, dialog, 'Cancel')
        if (process.env.BOARD_EVIDENCE_DIR) await page.screenshot({ path: `${process.env.BOARD_EVIDENCE_DIR}/${app}-archive-cancel-short.png` })
        await page.keyboard.press('Escape')
        await dialog.waitFor({ state: 'hidden' })
        await trigger.and(page.locator(':focus')).waitFor()
      } finally {
        await context.close()
      }
    }, true)
  })

  test(`SSR board moves from a scrolled card (${app})`, async () => {
    await appFixture(app, false, async (origin, file) => {
      const workspace = run(seedBinary, [file, 'workspace']).trim()
      const url = `${origin}/workspaces/${workspace}/engagements/board?kind=won`
      const db = new DatabaseSync(file)
      try {
        const client = db.prepare("INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) SELECT ?,id,'Ada',1,?,? FROM users WHERE email=? RETURNING id").get(workspace, new Date().toISOString(), new Date().toISOString(), owner).id
        const stage = db.prepare("INSERT INTO engagement_stages(workspace_id,name,kind,position) VALUES(?,?,'won',?) RETURNING id")
        const destination = 'ValidaciónDeRequisitosAdministrativosYDocumentaciónDelCliente'
        const target = stage.get(workspace, destination, 1).id
        const other = stage.get(workspace, 'Delivery', 2).id
        const source = stage.get(workspace, 'Signed', 3).id
        const insert = db.prepare("INSERT INTO engagements(workspace_id,client_id,stage_id,name,notes) VALUES(?,?,?,?,'')")
        for (let i = 1; i <= 10; i++) insert.run(workspace, client, source, `ContratoDeMantenimientoPreventivoDelEdificio ${i}`)
        for (const [locale, width] of [['es', 360], ['en', 1280]]) {
          db.prepare('UPDATE users SET locale=? WHERE email=?').run(locale, owner)
          const [context, page] = await contextPage(width, 800)
          try {
            await signIn(page, origin)
            await page.goto(url)
            await waitForInteractiveShell(page)
            page.setDefaultTimeout(5000)
            const card = page.getByRole('region', { name: 'Signed', exact: true }).locator('ul > li').last()
            const detail = card.getByRole('link', { name: locale === 'es' ? /nueva pestaña/ : /new tab/ })
            const name = await detail.locator('span').first().innerText()
            const picker = card.locator('[id^=move-target-]')
            const move = card.locator('button[type=submit]')
            assert.ok((await move.boundingBox()).y > 800)
            await picker.press('Enter')
            await page.getByRole('option', { name: destination }).waitFor()
            await page.keyboard.press('Home')
            await page.keyboard.press('Enter')
            const [inspection] = await Promise.all([page.waitForEvent('popup'), detail.press('Enter')])
            try {
              await inspection.getByText(name, { exact: true }).first().waitFor()
            } finally {
              await inspection.close()
            }
            assert.equal(page.url(), url)
            assert.equal(await picker.innerText(), destination)
            await move.focus()
            await assertStageFits(card, name)
            let writes = 0
            page.on('request', request => { if (request.method() === 'POST') writes++ })
            const dialog = page.getByRole('alertdialog')
            const es = locale === 'es'
            const screenshot = async state => {
              if (process.env.BOARD_EVIDENCE_DIR) await page.screenshot({ path: `${process.env.BOARD_EVIDENCE_DIR}/${app}-${locale}-${state}.png` })
            }
            for (const key of ['Escape', 'Enter']) {
              await page.keyboard.press('Enter')
              await dialog.waitFor()
              const bounds = await dialog.boundingBox()
              assert.ok(bounds.x >= 0 && bounds.x + bounds.width <= width && bounds.y >= 0 && bounds.y + bounds.height <= 800)
              await screenshot('confirm')
              await dialog.locator('button:focus').filter({ hasText: es ? 'Cancelar' : 'Cancel' }).waitFor()
              await assertStageFits(dialog, destination)
              await assertStageFits(dialog, name)
              if (es && key === 'Escape') {
                await page.setViewportSize({ width: 240, height: 180 })
                await page.waitForFunction(() => document.querySelector('[role=alertdialog]').clientHeight <= innerHeight)
                await page.keyboard.press('Tab')
                await assertFocusedAction(page, dialog, 'Confirmar movimiento')
                await screenshot('short')
                await assertStageFits(dialog, destination)
                assert.ok(await dialog.evaluate(el => el.clientHeight <= innerHeight && el.scrollHeight > el.clientHeight))
                await page.keyboard.press('Shift+Tab')
                await assertFocusedAction(page, dialog, 'Cancelar')
              }
              await page.keyboard.press(key)
              await move.and(page.locator(':focus')).waitFor()
              if (es && key === 'Escape') await page.setViewportSize({ width, height: 800 })
              const box = await move.boundingBox()
              assert.ok(box.x >= 0 && box.x + box.width <= width && box.y >= 0 && box.y + box.height <= 800)
              assert.equal(await picker.innerText(), destination)
              assert.equal(page.url(), url)
              assert.equal(writes, 0)
              await screenshot('returned')
            }
            async function confirm() {
              await move.press('Enter')
              await dialog.locator('button:focus').waitFor()
              await page.keyboard.press('Tab')
              await dialog.locator('button:focus').filter({ hasText: es ? 'Confirmar movimiento' : 'Confirm move' }).waitFor()
              await page.keyboard.press('Enter')
              await dialog.waitFor({ state: 'hidden' })
            }
            if (es) {
              db.prepare('UPDATE engagements SET stage_id=? WHERE name=?').run(other, name)
              await confirm()
              const alert = page.locator('#engagement-board-error')
              assert.match(await alert.innerText(), /ya se movió/)
              await alert.and(page.locator(':focus')).waitFor()
              await page.getByRole('region', { name: 'Delivery' }).getByText(name, { exact: true }).waitFor()
            } else {
              await confirm()
              await page.locator('[role=status]:focus').filter({ hasText: 'Engagement moved.' }).filter({ hasText: destination }).waitFor()
              const moved = page.getByRole('region', { name: destination }).getByRole('listitem').filter({ hasText: name })
              assert.equal(await moved.locator('[id^=move-target-]').innerText(), 'Move to stage')
              assert.equal(db.prepare('SELECT stage_id FROM engagements WHERE name=?').get(name).stage_id, target)
            }
            assert.equal(writes, 1)
            await screenshot('result')
            assert.equal(page.url(), url)
          } finally {
            await context.close()
          }
        }
        const grants = ['workspace:read', 'clients:read', 'engagements:read', 'engagement_stages:read']
        db.prepare("UPDATE workspace_roles SET grants=? WHERE workspace_id=? AND id='browser-member'")
          .run(JSON.stringify(grants.map(Permission => ({ Permission }))), workspace)
        const [context, page] = await contextPage()
        try {
          await signIn(page, origin, member)
          await page.goto(url)
          await waitForInteractiveShell(page)
          const column = page.getByRole('region', { name: 'Signed' })
          await column.getByRole('listitem').first().waitFor()
          assert.equal(await column.locator('form').count(), 0)
        } finally {
          await context.close()
        }
      } finally {
        db.close()
      }
    }, true)
  })
}

test('SSR stage moves return focus and archived history stays reachable during setup', async () => {
  await appFixture(process.env.DCS435_APP || 'root', false, async (origin, file) => {
    const workspace = run(seedBinary, [file, 'workspace']).trim()
    const url = `${origin}/workspaces/${workspace}/settings/engagement-stages`
    const db = new DatabaseSync(file)
    try {
      db.exec('PRAGMA busy_timeout = 5000')
      db.prepare("INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'First', 'open', 1), (?, 'Other', 'open', 2)").run(workspace, workspace)
      for (const [locale, width] of [['en', 1280], ['es', 360]]) {
        db.prepare('UPDATE users SET locale=? WHERE email=?').run(locale, owner)
        const es = locale === 'es'
        const name = es ? 'ValidaciónDeRequisitosAdministrativosYDocumentaciónDelCliente' : 'First'
        // Reset between locales only after the previous browser context has closed.
        db.prepare('UPDATE engagement_stages SET archived_at=NULL WHERE workspace_id=?').run(workspace)
        db.prepare("UPDATE engagement_stages SET name=?, kind='open' WHERE workspace_id=? AND name!='Other'").run(name, workspace)
        const [context, page] = await contextPage(width, 800)
        try {
          await signIn(page, origin)
          await page.goto(url)
          await waitForInteractiveShell(page)
        const title = es ? 'Etapas de gestión' : 'Engagement stages'
        assert.equal(await page.locator('nav ol span[aria-current="page"]').innerText(), title)
        if (es) {
          const menu = page.locator('main details').filter({ has: page.locator('summary', { hasText: 'Configuración / Etapas de gestión' }) })
          const summary = menu.locator('summary')
          await summary.press('Enter')
          const active = menu.locator('a[aria-current="page"]')
          assert.equal(await active.innerText(), title)
          await active.press('Escape')
          assert.ok(await summary.evaluate(el => el === document.activeElement && !el.parentElement.open))
        }
          const trigger = page.getByRole('button', { name: es ? `Acciones de la etapa ${name}` : `Stage actions for ${name}` })
          await assertNoOverflow(page, 'stage editor')
          await trigger.press('Enter')
          await page.getByRole('menuitem', { name: es ? 'Mover a Ganada' : 'Move to Won' }).press('Enter')
          const dialog = page.getByRole('dialog', { name: es ? 'Confirmar cambio de grupo de etapa' : 'Confirm stage group change' })
          await dialog.waitFor()
          await dialog.locator('button:focus').filter({ hasText: es ? 'Cancelar' : 'Cancel' }).waitFor()
          await assertNoOverflow(page, 'move confirmation')
          await assertStageFits(dialog, name)
          const status = page.locator('[data-stage-editor-mode="manage"] [role="status"]')
          assert.equal(await status.textContent(), '')
          if (process.env.STAGE_EVIDENCE_DIR) await page.screenshot({ path: `${process.env.STAGE_EVIDENCE_DIR}/eng-move-${locale}.png` })
          await page.keyboard.press('Escape')
          await trigger.and(page.locator(':focus')).waitFor()
          assert.equal(await status.textContent(), '')
          if (!es) {
            const handle = page.locator('[data-stage-handle]').first()
            await handle.dragTo(page.locator('[data-stage-group="won"]'))
            await dialog.getByRole('button', { name: 'Cancel', exact: true }).last().click()
            await handle.and(page.locator(':focus')).waitFor()
          }
          await trigger.press('Enter')
          await page.getByRole('menuitem', { name: es ? 'Mover a Ganada' : 'Move to Won' }).press('Enter')
          await dialog.getByRole('checkbox').check()
          await dialog.getByRole('button', { name: es ? 'Mover etapa' : 'Move stage' }).click()
          await page.getByRole('status').filter({ hasText: es ? 'Etapas de gestión guardadas.' : 'Engagement stages saved.' }).waitFor()
          assert.equal(db.prepare('SELECT kind FROM engagement_stages WHERE workspace_id=? AND name=?').get(workspace, name).kind, 'won')
          db.prepare('UPDATE engagement_stages SET archived_at=CURRENT_TIMESTAMP WHERE workspace_id=?').run(workspace)
          await page.goto(url)
          await waitForInteractiveShell(page)
          const history = page.getByRole('button', { name: es ? /Etapas archivadas/ : /Archived stages/ })
          const draft = page.locator('input[data-stage-name]').first()
          await draft.fill('New draft')
          await history.click()
          await assertStageFits(page.getByRole('dialog'), name)
          await assertNoOverflow(page, 'archived history')
          if (process.env.STAGE_EVIDENCE_DIR) await page.screenshot({ path: `${process.env.STAGE_EVIDENCE_DIR}/eng-history-${locale}.png` })
          await page.keyboard.press('Escape')
          await page.getByRole('dialog').waitFor({ state: 'hidden' })
          assert.equal(await draft.inputValue(), 'New draft')
        } finally {
          await context.close()
        }
      }
    } finally {
      db.close()
    }
  }, true)
})

test('SSR frontend port stays unavailable until released for Vite', async () => {
  const reservation = await reservePort()
  const address = reservation.address()
  const listener = createServer()
  const bind = () => new Promise((resolve, reject) => listener.once('error', reject).listen(address.port, address.address, resolve))
  try {
    await assert.rejects(bind(), { code: 'EADDRINUSE' })
    await reservation[Symbol.asyncDispose]()
    await bind()
  } finally {
    await reservation[Symbol.asyncDispose]()
    await listener[Symbol.asyncDispose]()
  }
})

async function waitForEnhancement(probe, ready, timeout = 15000) {
  // Retry only reversible readiness probes, never the action the journey tests.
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
  const shortcuts = page.getByRole('dialog', { name: /^(Keyboard shortcuts|Atajos de teclado)$/ })
  await page.evaluate(() => { if (document.activeElement instanceof HTMLElement) document.activeElement.blur() })
  await waitForEnhancement(() => page.keyboard.press('?'), shortcuts)
  await page.keyboard.press('Escape')
  await shortcuts.waitFor({ state: 'hidden' })
}

test('SSR Help names the security destination and opens shortcuts in both languages', async () => {
  await appFixture('root', false, async (origin, file) => {
    const db = new DatabaseSync(file)
    try {
      for (const [user, locale, width] of [[owner, 'en', 1280], [member, 'es', 390]]) {
        db.prepare('UPDATE users SET locale=? WHERE email=?').run(locale, user)
        const [context, page] = await contextPage(width, 844)
        try {
          await signIn(page, origin, user)
          await waitForInteractiveShell(page)
          const help = page.getByRole('button', { name: locale === 'es' ? 'Ayuda' : 'Help', exact: true })
          const shortcuts = locale === 'es' ? 'Atajos de teclado' : 'Keyboard shortcuts'
          await help.press('Enter')
          const menu = page.getByRole('menu')
          await menu.getByText(shortcuts, { exact: true }).click()
          const dialog = page.getByRole('dialog', { name: shortcuts })
          await dialog.waitFor()
          await page.keyboard.press('Escape')
          await dialog.waitFor({ state: 'hidden' })
          await help.click()
          const security = menu.getByText(locale === 'es' ? 'Seguridad de la cuenta' : 'Account security', { exact: true })
          await security.waitFor()
          await assertNoOverflow(page, 'Help fits the viewport')
          await security.click()
          await page.waitForURL(`${origin}/account/security`)
        } finally {
          await context.close()
        }
      }
    } finally {
      db.close()
    }
  }, true)
})

for (const app of ['root', 'generated']) {
  test(`SSR closing a conversation restores its filtered history and title focus (${app})`, async () => {
    await appFixture(app, false, async (origin, file) => {
      const workspace = run(seedBinary, [file, 'workspace']).trim()
      const db = new DatabaseSync(file)
      try {
        const stamp = new Date().toISOString()
        db.prepare(`INSERT INTO ai_conversations(workspace_id, author_user_id, title, mode, model, reasoning_level, created_at, updated_at, last_activity_at)
          SELECT ?, id, 'Orchid plan', 'require_approval', '', '', ?, ?, ? FROM users WHERE email = ?`).run(workspace, stamp, stamp, stamp, owner)
      } finally {
        db.close()
      }
      const [context, page] = await contextPage(360, 840)
      try {
        await signIn(page, origin)
        const history = `${origin}/workspaces/${workspace}/conversations?q=Orchid`
        await page.goto(history)
        await waitForInteractiveShell(page)
        const title = page.getByRole('link', { name: 'Orchid plan', exact: true })
        await title.press('Enter')
        await page.getByRole('button', { name: 'Close assistant' }).press('Escape')
        await page.waitForURL(history)
        await page.waitForFunction(() => document.activeElement?.matches('th, td') && document.activeElement.textContent.includes('Orchid plan'))
        await page.keyboard.press('Tab')
        assert.equal(await title.evaluate(link => link === document.activeElement), true)
      } finally {
        await context.close()
      }
    }, false, { capabilities: 'Core,Identity,AI' })
  })
}

test('SSR Home offers the next engagement only to creators', async () => {
  await appFixture('root', false, async (origin, file) => {
    const workspace = run(seedBinary, [file, 'workspace']).trim()
    const db = new DatabaseSync(file)
    try {
      db.prepare("UPDATE users SET locale='es' WHERE email=?").run(owner)
    } finally {
      db.close()
    }
    for (const user of [owner, member]) {
      const [context, page] = await contextPage(390, 844)
      try {
        await signIn(page, origin, user)
        await page.goto(`${origin}/workspaces/${workspace}`)
        await waitForInteractiveShell(page)
        await page.locator('#home-glance').waitFor()
        const next = page.locator('section[aria-labelledby="home-next-up"]')
        if (user === member) {
          assert.equal(await next.count(), 0)
          continue
        }
        const link = next.getByRole('link', { name: 'Crear compromiso', exact: true })
        await link.waitFor()
        await assertNoOverflow(page, 'Next engagement fits on a narrow screen')
        await link.press('Enter')
        await page.waitForURL(`${origin}/workspaces/${workspace}/engagements/new`)
        await page.locator('#stage-setup-title, #engagement-name').first().waitFor()
      } finally {
        await context.close()
      }
    }
  }, true)
})

async function waitForPasswordToggle(page, id = 'password') {
  const toggle = async () => {
    try {
      await page.evaluate(id => { document.querySelector(`button[aria-controls="${id}"]`)?.click() }, id)
    } catch (error) {
      if (!String(error.message).includes('Execution context was destroyed')) throw error
    }
  }
  await waitForEnhancement(toggle, page.locator(`#${id}[type="text"]`), 60000)
  await toggle()
  await wait(page, `document.querySelector('#${id}')?.type === 'password'`, 'password field did not hide')
}

async function openSavedViews(page, trigger, ready = '#list-view-panel', timeout = 15000) {
  const deadline = performance.now() + timeout
  while (true) {
    await page.locator(trigger).click()
    try {
      await page.locator(ready).waitFor({ state: 'visible', timeout: 250 })
      return
    } catch (error) {
      if (error.name !== 'TimeoutError' || performance.now() >= deadline) throw error
    }
  }
}

for (const app of ['root', 'generated-full']) {
  test(`SSR intake notification returns to the opened row ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, file) => {
      const db = new DatabaseSync(file)
      const [context, page] = await contextPage(360, 880)
      try {
        const { workspace_id: workspace, user_id: user } = db.prepare("SELECT workspace_id, user_id FROM workspace_members WHERE role='owner'").get()
        const now = new Date().toISOString()
        const client = db.prepare("INSERT INTO clients(workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Ada River', 1, ?, ?)").run(workspace, user, now, now).lastInsertRowid
        const body = `/workspaces/${encodeKey('workspace', workspace)}/clients/${encodeKey('client', client)}`
        const insert = db.prepare("INSERT INTO notifications(user_id, workspace_id, notification_type, title, body, created_at) VALUES (?, ?, 'public_intake', ?, ?, ?)")
        for (let i = 1; i <= 40; i++) insert.run(user, workspace, `Intake ${i}`, body, new Date(Date.now() - i * 1000).toISOString())
        await signIn(page, origin)
        const inbox = origin + '/notifications?filter=unread&page=2'
        await page.goto(inbox)
        await waitForInteractiveShell(page)
        const row = page.getByRole('listitem').filter({ hasText: 'Intake 33' })
        const link = row.getByRole('link', { name: 'View client' })
        await page.evaluate(() => {
          // Simulate leaving before the router collects the inbox scroll event.
          window.addEventListener('scroll', event => event.stopImmediatePropagation(), { capture: true, once: true })
        })
        await link.evaluate(element => element.scrollIntoView({ block: 'center' }))
        await link.press('Enter')
        await page.getByRole('heading', { name: 'Ada River', exact: true }).first().waitFor()
        await page.goBack()
        await link.and(page.locator(':focus')).waitFor()
        assert.equal(page.url(), inbox)
        await page.waitForFunction(() => {
          const rect = document.activeElement.getBoundingClientRect()
          return rect.top >= 0 && rect.bottom <= innerHeight
        })
        await page.keyboard.press('Tab')
        await row.locator('button:focus').waitFor()
        assert.equal(db.prepare('SELECT count(*) AS n FROM notifications WHERE user_id=? AND body=? AND read_at IS NULL').get(user, body).n, 40)
      } finally {
        db.close()
        await context.close()
      }
    }, true)
  })

  test(`SSR remaining migrated interactions ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = run(seedBinary, [db, 'workspace']).trim()
      const data = JSON.parse(run(seedBinary, [db, 'remaining']))
      const ws = `/workspaces/${workspace}`
      const [context, page] = await contextPage()
      try {
        await signIn(page, origin)
        const bodyHas = text => `document.body.innerText.includes(${JSON.stringify(text)})`
        const stageHas = name => `Array.from(document.querySelectorAll('input')).some(el => el.value === ${JSON.stringify(name)})`
        const stageBefore = (first, second) => [
          ([first, second]) => {
            const v = Array.from(document.querySelectorAll('input')).map(el => el.value)
            const a = v.indexOf(first), b = v.indexOf(second)
            return a >= 0 && b >= 0 && a < b
          },
          [first, second],
        ]
        const stages = `${origin}${ws}/settings/engagement-stages`
        const createStage = async (name, expected = true) => {
          await page.goto(stages)
          await waitForInteractiveShell(page)
          await page.locator('[data-stage-add="open"]').click()
          const input = page.locator('[data-stage-name="__new_stage__"]')
          await input.waitFor({ state: 'visible', timeout: 15000 })
          await input.fill(name)
          await input.press('Enter')
          if (!expected) return
          const dialog = page.locator('[role="dialog"]')
          await dialog.waitFor({ state: 'visible', timeout: 15000 })
          await dialog.locator('button[type="submit"]').click()
          await dialog.waitFor({ state: 'detached', timeout: 15000 })
        }
        await createStage('Browser stage')
        await wait(page, stageHas('Browser stage'), 'stage create failed')
        await page.goto(stages)
        await waitForInteractiveShell(page)
        await page.locator('[data-stage-add="open"]').click()
        const invalidStage = page.locator('[data-stage-name="__new_stage__"]')
        await invalidStage.waitFor({ state: 'visible', timeout: 15000 })
        await invalidStage.fill('   ')
        await invalidStage.press('Enter')
        await page.locator('[data-stage-invalid="true"]').waitFor({ state: 'visible', timeout: 15000 })
        assert.equal(await invalidStage.inputValue(), '   ', 'invalid stage draft not preserved')
        await createStage('Archive Me')
        await wait(page, stageHas('Archive Me'), 'archive-me create failed')
        const [enhancedContext, enhanced] = await contextPage()
        try {
          await signIn(enhanced, origin)
          await enhanced.goto(stages)
          await enhanced.locator('input[data-stage-name]').first().waitFor({ state: 'visible', timeout: 15000 })
          await waitForInteractiveShell(enhanced)
          const stageAction = async (name, action) => {
            await enhanced.locator(`button[aria-label="Stage actions for ${name}"]`).click()
            await enhanced.locator('[role="menuitem"]').first().waitFor({ state: 'visible', timeout: 15000 })
            await enhanced.locator(`//*[@role="menuitem" and normalize-space()="${action}"]`).click()
          }
          await stageAction('Archive Me', 'Move up')
          await wait(enhanced, stageBefore('Archive Me', 'Browser stage'), 'reorder up failed')
          await createStage('Stale Maker')
          await wait(page, stageHas('Stale Maker'), 'stale-maker create failed')
          await stageAction('Browser stage', 'Move up')
          await enhanced.locator('[role="alert"]:not([data-ui-sdk-announcer])').first().waitFor({ state: 'visible', timeout: 15000 })
          await wait(enhanced, stageHas('Stale Maker'), 'stale retry did not carry a fresh snapshot')
          await stageAction('Browser stage', 'Move up')
          await wait(enhanced, stageBefore('Browser stage', 'Archive Me'), 'stale retry did not succeed with fresh snapshot')
          await enhanced.goto(stages)
          await enhanced.locator('input[data-stage-name]').first().waitFor({ state: 'visible', timeout: 15000 })
          await waitForInteractiveShell(enhanced)
          await stageAction('First', 'Move to Won')
          const moveDialog = enhanced.getByRole('dialog', { name: 'Confirm stage group change' })
          await moveDialog.getByRole('checkbox').click({ timeout: 15000 })
          await moveDialog.locator('button[type="submit"]').click()
          await wait(enhanced, `(() => { const v = Array.from(document.querySelectorAll('input')).map(el => el.value); return v.indexOf('Browser stage') >= 0 && v.indexOf('First') > v.indexOf('Browser stage') })()`, 'group move confirm failed')
          await stageAction('Archive Me', 'Archive Archive Me')
          await enhanced.locator('[role="alertdialog"]').waitFor({ state: 'visible', timeout: 15000 })
          await wait(enhanced, `!!document.querySelector('[role="alertdialog"] button[role="checkbox"]')`, 'archive confirm checkbox missing')
          await enhanced.locator('[role="alertdialog"] button[role="checkbox"]').click()
          await enhanced.locator('//button[normalize-space()="Confirm archive"]').click()
          await wait(enhanced, `!${stageHas('Archive Me')}`, 'archive failed')
          await page.goto(`${origin}${ws}/settings/deletion`)
          await wait(page, `!!document.querySelector('form:has(#deletion-date) [role="checkbox"]')`, 'deletion form did not hydrate', 15000)
          const deletionForm = page.locator('form:has(#deletion-date)')
          await deletionForm.locator('[role="checkbox"]').click()
          await page.locator('#deletion-date').fill('2099-01-02T10:30')
          await deletionForm.locator('button[name="operation"][value="schedule"]').click()
          await wait(page, bodyHas('Scheduled deletion'), 'schedule failed')
          await page.getByRole('button', { name: 'Cancel scheduled deletion', exact: true }).click()
          await wait(page, `!${bodyHas('Scheduled deletion')}`, 'cancel-scheduled failed')
          await page.goto(`${origin}/workspaces/${data.disposable}/settings/deletion`)
          await wait(page, `!!document.querySelector('form:has(#deletion-date) [role="checkbox"]')`, 'disposable deletion form did not hydrate', 15000)
          const disposableForm = page.locator('form:has(#deletion-date)')
          await disposableForm.locator('[role="checkbox"]').click()
          await disposableForm.locator('button[name="operation"][value="delete"]').click()
          const workspaceHref = JSON.stringify(ws)
          const workspaceLink = JSON.stringify(`[role="listbox"] a[href="${ws}"]`)
          await wait(page, `location.pathname === ${workspaceHref} || (location.pathname === '/' && !!document.querySelector(${workspaceLink}))`, 'delete-now did not land on the workspace picker or fixture workspace', 15000)
          const clientPath = `${origin}${ws}/clients/${encodeKey('client', data.client)}`
          await enhanced.goto(clientPath)
          await enhanced.locator('#timeline-text').waitFor({ state: 'visible', timeout: 15000 })
          await waitForInteractiveShell(enhanced)
          await enhanced.locator('//dt[normalize-space()="Display name"]/following-sibling::dd[1]//button[normalize-space()="Edit"]').click()
          await enhanced.locator('#inline-display_name').waitFor({ state: 'visible', timeout: 15000 })
          await enhanced.locator('#inline-display_name').fill('Ada Browser')
          await enhanced.locator('form:has(#inline-display_name) button[type="submit"]').click()
          await enhanced.goto(clientPath)
          await enhanced.locator('#timeline-text').waitFor({ state: 'visible', timeout: 15000 })
          await wait(enhanced, bodyHas('Ada Browser'), 'client field save failed')
          await page.goto(clientPath)
          await page.locator('#timeline-text').waitFor({ state: 'visible', timeout: 15000 })
          await waitForInteractiveShell(page)
          await page.locator('#timeline-text').fill('Browser timeline note')
          await page.locator('form:has(#timeline-text) button[type="submit"]').click()
          await wait(page, bodyHas('Browser timeline note'), 'timeline add failed')
          await page.locator('#timeline-text').fill('   ')
          await page.locator('form:has(#timeline-text) button[type="submit"]').click()
          await page.locator('[role="alert"]:not([data-ui-sdk-announcer])').first().waitFor({ state: 'visible', timeout: 15000 })
          await enhanced.goto(clientPath)
          await enhanced.locator('#timeline-text').waitFor({ state: 'visible', timeout: 15000 })
          await waitForInteractiveShell(enhanced)
          await enhanced.locator('//button[normalize-space()="Archive"]').click()
          await enhanced.locator('[role="alertdialog"]').waitFor({ state: 'visible', timeout: 15000 })
          await wait(enhanced, `!!document.querySelector('[role="alertdialog"] button[role="checkbox"]')`, 'client archive confirm checkbox missing')
          await enhanced.locator('[role="alertdialog"] button[role="checkbox"]').click()
          await enhanced.locator('form:has(input[name="operation"][value="archive"]) button[type="submit"]').click()
          await enhanced.goto(clientPath)
          await enhanced.locator('#timeline-text').waitFor({ state: 'visible', timeout: 15000 })
          await wait(enhanced, bodyHas('This client is archived'), 'client archive failed')
          await waitForInteractiveShell(enhanced)
          await enhanced.getByRole('button', { name: 'Unarchive', exact: true }).click()
          await wait(enhanced, `!${bodyHas('This client is archived')}`, 'client unarchive failed')
        } finally { await enhancedContext.close() }
        run(seedBinary, [db, 'mfa'])
        await page.goto(`${origin}/admin/workspace-allowances`)
        await wait(page, `document.querySelector('#attest-confirmed')?.getAttribute('role') === 'checkbox'`, 'allowances did not hydrate', 15000)
        await page.locator('#attest-workspace-id').fill(String(data.manager))
        await page.locator('#attest-user-id').fill(String(data.owner))
        await page.locator('#attest-reference').fill('browser-evidence-1')
        await page.locator('#attest-confirmed').click()
        await page.locator('form:has(#attest-workspace-id) button[type="submit"]').click()
        await wait(page, `document.body.innerText.includes('Creator evidence recorded.')`, 'attestation was not recorded', 15000)
        const limitInput = page.locator(`#allowance-${data.member}`)
        await limitInput.fill('abc')
        await page.locator(`form:has(#allowance-${data.member}) button[type="submit"]`).click()
        await page.locator('[role="alert"]:not([data-ui-sdk-announcer])').first().waitFor({ state: 'visible', timeout: 15000 })
        await wait(page, `document.querySelector('#allowance-${data.member}')?.value === 'abc'`, 'allowance draft not preserved')
        await page.goto(`${origin}/intake/${data.intake}`)
        await page.locator('input[name="name"]').waitFor({ state: 'visible', timeout: 15000 })
        await wait(page, `document.querySelector('#consent')?.getAttribute('role') === 'checkbox'`, 'intake did not hydrate', 15000)
        await page.locator('input[name="name"]').fill('Browser Visitor')
        await page.locator('input[name="email"]').fill('visitor@example.com')
        await page.locator('textarea[name="notes"]').fill('Browser hello')
        await page.locator('#consent').click()
        await page.locator('form:has(input[name="name"]) button[type="submit"]').click()
        await wait(page, bodyHas('Thank you'), 'intake submit failed')
        await page.goto(`${origin}/intake/${data.intake}`)
        await page.locator('input[name="name"]').waitFor({ state: 'visible', timeout: 15000 })
        await wait(page, `document.querySelector('#consent')?.getAttribute('role') === 'checkbox'`, 'intake did not hydrate', 15000)
        await page.locator('input[name="name"]').fill('Draft Person')
        await page.locator('input[name="email"]').fill('not-an-email')
        await page.locator('#consent').click()
        await page.locator('form:has(input[name="name"]) button[type="submit"]').click()
        await page.locator('[role="alert"]:not([data-ui-sdk-announcer])').first().waitFor({ state: 'visible', timeout: 15000 })
        await wait(page, `document.querySelector('input[name="name"]')?.value === 'Draft Person'`, 'intake draft not preserved')

        const [memberContext, member] = await contextPage()
        try {
          await signIn(member, origin, 'playwright-member@example.com')
          await member.goto(`${origin}/`)
          await member.locator('#workspace-name').waitFor({ state: 'visible', timeout: 15000 })
          await waitForInteractiveShell(member)
          await member.locator('#workspace-name').fill('   ')
          await member.locator('form:has(#workspace-name) button[type="submit"]').click()
          await member.locator('[role="alert"]:not([data-ui-sdk-announcer])').first().waitFor({ state: 'visible', timeout: 15000 })
          await member.goto(`${origin}/`)
          await member.locator('#workspace-name').waitFor({ state: 'visible', timeout: 15000 })
          await waitForInteractiveShell(member)
          await member.locator('#workspace-name').fill('Browser Created Workspace')
          await member.locator('form:has(#workspace-name) button[type="submit"]').click()
          await wait(member, `location.pathname.startsWith('/workspaces/') && location.pathname !== ${JSON.stringify(ws)}`, 'workspace create failed', 15000)
        } finally { await memberContext.close() }
      } finally { await context.close() }
    }, true)
  })
}

test('SSR allowance search preserves drafts and review', { timeout: 300_000 }, async () => {
  await appFixture('root', false, async (origin, db) => {
    const data = JSON.parse(run(seedBinary, [db, 'remaining']))
    const [context, page] = await contextPage()
    page.setDefaultTimeout(15000)
    try {
      await signIn(page, origin)
      run(seedBinary, [db, 'mfa'])
      await page.goto(`${origin}/admin/workspace-allowances`)
      await waitForInteractiveShell(page)
      const search = page.getByRole('searchbox', { name: 'Search by email or user ID' })
      const memberLimit = page.locator(`#allowance-${data.member}`)
      await memberLimit.fill('17')
      await search.fill(`#${data.owner}`)
      await memberLimit.waitFor({ state: 'detached' })
      await page.locator(`#allowance-${data.owner}`).fill('0')
      await page.getByRole('button', { name: `Save: ${owner}` }).click()
      await page.locator('#allowance-review-confirm').waitFor()
      await search.fill('missing@example.invalid')
      await page.getByText(/No matching accounts/).waitFor()
      await page.getByRole('alert').getByText(`${owner} #${data.owner}`).waitFor()
      await search.fill(' MEMBER@ ')
      assert.equal(await memberLimit.inputValue(), '17')
      await page.getByRole('button', { name: 'Clear account search' }).click()
      assert.equal(await search.inputValue(), '')
      assert.equal(await page.locator(`#allowance-${data.owner}`).inputValue(), '0')
    } finally { await context.close() }
  }, true)
})

for (const app of ['root', 'generated-identity']) {
  test(`SSR notification read retries the same row after a bodyless failure ${app}`, { timeout: 900_000 }, async () => {
    let backendPort
    let attempts = 0
    const proxy = createHTTPServer((request, response) => {
      const url = new URL(request.url, 'http://127.0.0.1')
      const markRead = request.method === 'POST' && /^\/_internal\/ui\/v1\/notifications\/[^/]+\/read$/.test(url.pathname)
      if (markRead && ++attempts === 1) {
        request.resume()
        response.writeHead(503).end()
        return
      }
      const upstream = httpRequest({
        hostname: '127.0.0.1', port: backendPort, path: url.pathname + url.search,
        method: request.method, headers: request.headers,
      }, result => {
        response.writeHead(result.statusCode, result.headers)
        result.pipe(response)
        response.on('close', () => result.destroy())
      })
      upstream.on('error', () => response.destroy())
      request.pipe(upstream)
    })
    await new Promise(resolve => proxy.listen(0, '127.0.0.1', resolve))
    try {
      await appFixture(app, false, async (origin, file) => {
        const db = new DatabaseSync(file)
        const [context, page] = await contextPage(360, 880)
        try {
          const { user_id } = db.prepare("SELECT user_id FROM workspace_members WHERE role='owner'").get()
          const insert = db.prepare("INSERT INTO notifications (user_id, notification_type, title, body, created_at) VALUES (?, 'workspace', ?, 'Room changed', ?)")
          const target = insert.run(user_id, 'Workshop North', new Date().toISOString()).lastInsertRowid
          const other = insert.run(user_id, 'Workshop South', new Date().toISOString()).lastInsertRowid
          const removed = insert.run(user_id, 'Workshop West', new Date().toISOString()).lastInsertRowid
          const read = db.prepare('SELECT read_at FROM notifications WHERE id = ?')
          await signIn(page, origin)
          const mark = page.getByRole('button', { name: 'Mark as read: Workshop North' })
          await page.addInitScript(() => {
            const observer = new MutationObserver(() => {
              const button = document.querySelector('button[aria-label="Mark as read: Workshop North"]')
              if (!button) return
              window.initialReadButton = { button, disabled: button.disabled }
              observer.disconnect()
            })
            observer.observe(document, { childList: true, subtree: true })
          })
          await page.goto(origin + '/notifications?filter=unread&page=1')
          await waitForInteractiveShell(page)
          await mark.and(page.locator(':enabled')).waitFor()
          assert.ok(await page.evaluate(() => window.initialReadButton.disabled), 'SSR must not offer an inert read action')
          assert.ok(await mark.evaluate(button => button === window.initialReadButton.button), 'hydration must preserve the row')
          await mark.press('Enter')
          const alert = page.getByRole('alert').filter({ hasText: /try again/i })
          await alert.and(page.locator(':focus')).waitFor()
          assert.equal(await page.getByText('Notification marked as read.').count(), 0)
          assert.equal(read.get(target).read_at, null)
          assert.equal(attempts, 1)
          await page.setViewportSize({ width: 1024, height: 800 })
          const largeText = await page.addStyleTag({ content: 'html { font-size: 200% !important }' })
          assert.ok(await alert.evaluate(node => node.scrollWidth <= node.clientWidth), 'alert text must fit its own border')
          await largeText.evaluate(node => node.remove())
          await page.setViewportSize({ width: 360, height: 880 })
          await page.keyboard.press('Tab')
          await mark.and(page.locator(':focus')).waitFor()
          await page.keyboard.press('Enter')
          await page.getByText('Notification marked as read.').waitFor()
          await mark.waitFor({ state: 'detached' })
          assert.notEqual(read.get(target).read_at, null)
          assert.equal(read.get(other).read_at, null)
          assert.equal(attempts, 2)
          const lost = page.getByRole('button', { name: 'Mark as read: Workshop South' })
          const dropReply = async route => {
            if (route.request().method() !== 'POST') return route.fallback()
            assert.ok((await route.fetch()).ok())
            await route.abort()
          }
          await page.route('**/_serverFn/**', dropReply)
          await lost.press('Enter')
          await page.getByRole('alert').filter({ hasText: 'Check the Read list.' }).and(page.locator(':focus')).waitFor()
          await page.unroute('**/_serverFn/**', dropReply)
          await lost.waitFor({ state: 'detached' })
          assert.notEqual(read.get(other).read_at, null)
          assert.equal(attempts, 3)
          const stale = page.getByRole('button', { name: 'Mark as read: Workshop West' })
          db.prepare('DELETE FROM notifications WHERE id = ?').run(removed)
          await stale.press('Enter')
          await page.getByText('This notification is no longer available.').waitFor()
          await stale.waitFor({ state: 'detached' })
          await page.getByRole('link', { name: 'Read', exact: true }).click()
          await page.getByRole('heading', { name: 'Workshop South' }).waitFor()
          await page.locator('main [role="alert"]').waitFor({ state: 'detached' })
          assert.equal(attempts, 4)
        } finally {
          db.close()
          await context.close()
        }
      }, false, { wrapBackend(backend) {
        backendPort = Number(new URL(backend).port)
        return `http://127.0.0.1:${proxy.address().port}`
      } })
    } finally {
      proxy.closeAllConnections()
      proxy.close()
    }
  })
}

test('SSR settings delivery and invitation expiry', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, db) => {
    const workspace = run(seedBinary, [db, 'workspace']).trim()
    const base = `${origin}/workspaces/${workspace}/settings`
    const [context, page] = await contextPage()
    page.on('dialog', dialog => dialog.accept())
    const choose = async (id, name) => {
      await page.locator(id).click()
      await page.getByRole('option', { name, exact: true }).click()
    }
    try {
      await signIn(page, origin)
      await page.goto(`${base}/general`)
      await waitForInteractiveShell(page)
      await choose('#workspace-notification-enabled', 'disabled')
      await page.locator('form:has(#workspace-notification-type) button[type=submit]').click()
      await page.locator('section[aria-labelledby="workspace-notifications-title"] li').filter({ hasText: 'Security' }).getByText('disabled').waitFor()
      await page.reload()
      await waitForInteractiveShell(page)
      const delivery = page.locator('#workspace-notification-enabled')
      assert.equal(await delivery.innerText(), 'disabled')
      await choose('#workspace-notification-type', 'Workspace')
      assert.equal(await delivery.innerText(), 'enabled')
      await page.goto(`${base}/invitations`)
      await waitForInteractiveShell(page)
      assert.equal(await page.getByRole('combobox', { name: 'Access level' }).innerText(), 'Member')
      assert.equal(await page.locator('#invite-expiry').innerText(), '7 days')
      await choose('#invite-expiry', 'Custom duration (minutes)')
      const minutes = page.locator('#invite-life')
      for (const value of ['1', '43200']) {
        await minutes.fill(value)
        await page.waitForFunction(expected => Object.keys(sessionStorage).some(key =>
          key.startsWith('invitation-draft:') && JSON.parse(sessionStorage[key]).lifetime === expected), value)
        await page.reload()
        await page.waitForFunction(expected => document.querySelector('#invite-life')?.value === expected, value)
      }
      await minutes.fill('43201')
      await minutes.blur()
      await page.locator('#invite-life-error').waitFor()
      await minutes.clear()
      await page.locator('#invite-life-error').waitFor({ state: 'hidden' })
    } finally {
      await context.close()
    }
  })
})

test('SSR member invitation retains submit during email validation', async () => {
  await appFixture('root', false, async (origin, db) => {
    const workspace = run(seedBinary, [db, 'workspace']).trim()
    const [context, page] = await contextPage(360, 840)
    const release = Promise.withResolvers()
    const database = new DatabaseSync(db)
    try {
      await signIn(page, origin)
      await page.goto(`${origin}/workspaces/${workspace}/settings/invitations`)
      await waitForInteractiveShell(page)
      const form = page.locator('form:has(#invite-email)')
      const email = form.locator('#invite-email')
      const target = 'workshop@example.invalid'
      const count = database.prepare('SELECT count(*) AS n FROM invitations WHERE workspace_id=? AND email=?')
      await form.getByRole('checkbox').first().click()
      await page.route('**/*', async route => {
        if (route.request().method() === 'POST') await release.promise
        await route.continue()
      })
      const checking = page.waitForRequest(request => request.method() === 'POST')
      await email.fill(target)
      await checking
      await form.locator('button[type="submit"]').click()
      assert.ok(await email.isDisabled())
      assert.equal(count.get(workspace, target).n, 0)
      await form.evaluate(element => element.requestSubmit())
      release.resolve()
      await wait(page, `document.querySelector('#invite-email')?.value === ''`, 'invitation did not clear after confirmation', 15000)
      assert.equal(count.get(workspace, target).n, 1)
      await form.getByRole('checkbox').first().click()
      await email.fill(target)
      await email.press('Enter')
      await page.locator('#invite-email-error').waitFor()
      assert.equal(await email.inputValue(), target)
      assert.equal(count.get(workspace, target).n, 1)
    } finally {
      release.resolve()
      database.close()
      await context.close()
    }
  }, true)
})

test('SSR invitation denial preserves workspace access', async () => {
  await appFixture('root', false, async (origin, db) => {
    const workspace = run(seedBinary, [db, 'workspace']).trim()
    const home = `${origin}/workspaces/${workspace}`
    const database = new DatabaseSync(db)
    try {
      database.prepare("UPDATE users SET locale = 'es' WHERE email = ?").run(member)
    } finally {
      database.close()
    }
    const [context, page] = await contextPage(375, 812)
    try {
      await signIn(page, origin, member)
      await page.goto(`${home}/settings/invitations`)
      await page.getByRole('heading', { name: 'Invitaciones no disponibles' }).waitFor()
      assert.equal(await page.locator('#invite-email').count(), 0)
      const back = page.getByRole('link', { name: 'Volver al espacio de trabajo' })
      await back.click()
      await page.waitForURL(home)
      await page.goto(`${origin}/workspaces/999999/settings/invitations`)
      assert.equal(await back.count(), 0)
    } finally {
      await context.close()
    }
  }, true)
})

test('SSR settings identity', { timeout: 900_000 }, async () => {
  await appFixture('generated-identity', false, async (origin, db) => {
    const workspace = run(seedBinary, [db, 'workspace']).trim()
    const [context, page] = await contextPage()
    try {
      const addresses = []
      page.on('request', request => addresses.push(request.url()))
      await signIn(page, origin)
      const invitations = `${origin}/workspaces/${workspace}/settings/invitations`
      await page.goto(invitations)
      await page.locator('#invite-email').waitFor({ state: 'visible', timeout: 15000 })
      await waitForInteractiveShell(page)
      await page.locator('#invite-email').fill('retry-invitation@example.com')
      assert.equal(await page.locator('nav a[href$="/settings/engagement-stages"]').count(), 0)
      await page.locator('form:has(#invite-email) button[type="submit"]').click()
      await page.locator('[role="alert"]:not([data-ui-sdk-announcer])').first().waitFor({ state: 'visible', timeout: 15000 })
      assert.equal(await page.locator('#invite-email').inputValue(), 'retry-invitation@example.com')
      await page.locator('#invite-role').click()
      await wait(page, `Array.from(document.querySelectorAll('[role="option"]')).some(o => o.textContent.trim() === 'Admin')`, 'role option did not appear')
      await page.locator('//*[@role="option" and normalize-space()="Admin"]').click()
      await page.locator('form:has(#invite-email) button[type="submit"]').click()
      await wait(page, `document.body.textContent.includes('Copy this invitation link')`, 'invitation retry did not succeed', 15000)
      const invitationLink = await page.locator('input[readonly]').inputValue()
      const invitationURL = new URL(invitationLink)
      assert.ok(invitationURL.pathname, 'invitation link missing or invalid')
      const invitationSecret = invitationURL.pathname.split('/').at(-1)
      assert.ok(invitationSecret, 'invitation secret missing')
      const tokens = `${origin}/workspaces/${workspace}/settings/tokens`
      await page.goto(tokens)
      await page.locator('#token-name').waitFor({ state: 'visible', timeout: 15000 })
      await waitForInteractiveShell(page)
      await page.locator('#token-name').fill('retry-token')
      await page.locator('form:has(#token-name) button[type="submit"]').click()
      await page.locator('[role="alert"]:not([data-ui-sdk-announcer])').first().waitFor({ state: 'visible', timeout: 15000 })
      assert.equal(await page.locator('#token-name').inputValue(), 'retry-token')
      await page.getByRole('checkbox', { name: /Workspace read/ }).first().click()
      await page.locator('form:has(#token-name) button[type="submit"]').click()
      await wait(page, `document.body.textContent.includes('Copy this token now')`, 'token retry did not succeed', 15000)
      const secret = await page.locator('#token-secret').inputValue()
      assert.ok(secret, 'token secret missing')
      await page.goto(tokens)
      await wait(page, `document.body.textContent.includes('retry-token')`, 'created token missing from list', 15000)
      assert.equal(await page.evaluate(secret => document.documentElement.outerHTML.includes(secret), secret), false, 'token secret appeared in token list')
      for (const address of addresses) {
        assert.ok(!address.includes(secret), 'token secret appeared in request URL')
        assert.ok(!address.includes(invitationSecret), 'invitation secret appeared in request URL')
      }
    } finally { await context.close() }
  })
})

for (const app of ['root', 'generated']) {
  test(`SSR invitation revocation ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = run(seedBinary, [db, 'workspace']).trim()
      const url = `${origin}/workspaces/${workspace}/settings/invitations`
      const target = 'river.lee@example.com'
      const other = 'river.lea@example.com'
      for (const email of [target, other]) run(seedBinary, [db, 'proof', 'workspace', email])
      const database = new DatabaseSync(db)
      try {
        database.exec("UPDATE users SET locale = 'es'")
      } finally {
        database.close()
      }
      const tool = '[data-webmcp-tool="invitation-revoke-v1"]'
      const [context, page] = await contextPage(360, 800)
      try {
        await signIn(page, origin)
        await page.goto(url)
        await wait(page, `Object.keys(document.querySelector('${tool}') ?? {}).some(key => key.startsWith('__reactProps'))`, 'revoke did not hydrate', 60000)
        const row = page.getByRole('row').filter({ hasText: target })
        const trigger = row.getByRole('button', { name: 'Revocar: ' + target })
        const consent = row.getByRole('checkbox')
        assert.equal(await page.locator('table input[name="confirm"]').count(), 0)
        await trigger.press('Enter')
        await consent.waitFor()
        assert.ok((await row.locator('label').innerText()).includes('Browser fixture'))
        await assertNoOverflow(page, 'invitation confirmation overflow')
        await consent.press('Space')
        await page.keyboard.press('Escape')
        await consent.waitFor({ state: 'hidden' })
        assert.ok(await trigger.evaluate(el => el === document.activeElement))
        await trigger.click()
        assert.equal(await consent.isChecked(), false)
        await row.getByRole('button', { name: 'Cancelar' }).click()
        assert.ok(await trigger.evaluate(el => el === document.activeElement))
        await page.setViewportSize({ width: 1440, height: 900 })
        await trigger.click()
        await consent.check()
        await row.getByRole('button', { name: 'Confirmar revocación' }).click()
        await row.getByText('revocada').waitFor({ timeout: 15000 })
        assert.equal(await row.locator(tool).count(), 0)
        const remaining = page.getByRole('row').filter({ hasText: other })
        assert.equal(await remaining.locator(tool).count(), 1)
        assert.ok(await remaining.getByRole('button', { name: 'Reenviar: ' + other }).isEnabled())
      } finally {
        await context.close()
      }
      const [restricted, reader] = await contextPage()
      try {
        await signIn(reader, origin, member)
        await reader.goto(url)
        await reader.getByRole('heading', { name: /Invitaciones no disponibles|Espacio de trabajo no disponible/ }).waitFor()
        assert.equal(await reader.locator(tool).count(), 0)
      } finally {
        await restricted.close()
      }
    }, true)
  })

  test(`SSR invitation draft recovery ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = run(seedBinary, [db, 'workspace']).trim()
      const second = run(seedBinary, [db, 'draft']).trim()
      const [context, page] = await contextPage()
      let release = () => {}
      try {
        await page.addInitScript(() => {
          for (const method of ['setItem', 'removeItem']) {
            const original = Storage.prototype[method]
            Storage.prototype[method] = function (key, ...args) {
              const result = original.call(this, key, ...args)
              if (this === sessionStorage && key.startsWith('invitation-draft:')) window.invitationDraftSettled = true
              return result
            }
          }
        })
        page.on('dialog', dialog => dialog.accept())
        const login = async email => {
          await page.goto(`${origin}/login`)
          await page.locator('#email').waitFor({ state: 'visible', timeout: 15000 })
          await wait(page, `document.activeElement?.id === 'email'`, 'sign-in email did not receive autofocus', 60000)
          await waitForSignIn(page, 60000)
          await page.locator('#email').fill(email)
          await page.locator('#password').fill(password)
          await page.locator('form:has(#email) button[type="submit"]').click({ noWaitAfter: true })
          await wait(page, `location.pathname !== '/login'`, 'sign-in failed', 60000)
        }
        const discard = '//section[@aria-labelledby="invitation-create-title"]//form//button[@type="button" and normalize-space(.)="Discard changes"]'
        const editable = async (message = 'invitation draft did not settle') => {
          await page.locator('#invite-email').waitFor({ state: 'visible', timeout: 15000 })
          await wait(page, `window.invitationDraftSettled === true`, message)
        }
        const draft = async value => {
          await wait(page, [(expected) => document.querySelector('#invite-email')?.value === expected, value], 'typed invitation email was not retained')
          await wait(page, `document.evaluate(${JSON.stringify(discard)}, document, null, 9, null).singleNodeValue !== null`, 'invitation form did not become dirty')
          await wait(page, [(expected) => Array.from({length: sessionStorage.length}, (_, i) => sessionStorage.getItem(sessionStorage.key(i))).some(v => v && v.includes(expected)), value], 'draft was not saved')
        }
        const first = `/workspaces/${workspace}/settings/invitations`
        const other = `/workspaces/${second}/settings/invitations`
        await login(owner)
        let paused
        const scriptPaused = new Promise(resolve => { paused = resolve })
        const released = new Promise(resolve => { release = resolve })
        await page.route(`${origin}/**`, async route => {
          if (route.request().resourceType() === 'script') {
            paused()
            await released
          }
          await route.continue()
        })
        await page.goto(origin + first, { waitUntil: 'commit' })
        await page.locator('#invite-email').waitFor({ state: 'visible', timeout: 15000 })
        await Promise.race([scriptPaused, new Promise((_, reject) => setTimeout(() => reject(new Error('frontend script did not pause')), 5000))])
        await page.locator('#invite-email').fill('before-hydration@example.com')
        assert.equal(await page.locator('#invite-email').inputValue(), 'before-hydration@example.com')
        assert.equal(await page.locator(discard).count(), 0, 'discard became available before scripts were released')
        assert.equal(await page.evaluate(() => Boolean(window.invitationDraftSettled)), false, 'draft storage changed before scripts were released')
        release()
        await draft('before-hydration@example.com')
        await page.unroute(`${origin}/**`)
        await page.reload()
        await wait(page, `document.querySelector('#invite-email')?.value === 'before-hydration@example.com'`, 'pre-hydration draft was not restored')
        await page.locator(discard).click()
        await wait(page, `document.querySelector('#invite-email')?.value === ''`, 'discard did not clear pre-hydration draft')
        await editable()
        await page.locator('#invite-email').fill('owner-draft@example.com')
        await draft('owner-draft@example.com')
        await page.reload()
        await wait(page, `document.querySelector('#invite-email')?.value === 'owner-draft@example.com'`, 'draft was not restored')
        await page.goto(origin + other)
        await editable()
        await wait(page, `window.invitationDraftSettled === true`, 'another workspace draft did not settle')
        assert.equal(await page.locator('#invite-email').inputValue(), '', 'another workspace received draft')
        await context.clearCookies()
        await login('playwright-member@example.com')
        await page.goto(origin + first)
        await editable()
        await wait(page, `window.invitationDraftSettled === true`, 'another user draft did not settle')
        assert.equal(await page.locator('#invite-email').inputValue(), '', 'another authorized user received draft')
        await page.locator('#invite-email').fill('member-draft@example.com')
        await draft('member-draft@example.com')
        await page.reload()
        await wait(page, `document.querySelector('#invite-email')?.value === 'member-draft@example.com'`, 'member draft was not restored')
        run(seedBinary, [db, 'role', 'member'])
        await page.reload()
        await waitForInteractiveShell(page)
        assert.equal(await page.locator('#invite-email').count(), 0, 'draft form remained visible after permission loss')
        assert.equal(await page.evaluate(() => document.body.textContent.includes('member-draft@example.com')), false, 'draft exposed after permission loss')
        run(seedBinary, [db, 'role', 'admin'])
        await page.reload()
        await wait(page, `document.querySelector('#invite-email')?.value === 'member-draft@example.com'`, 'draft was lost after permission was restored')
        await page.locator(discard).click()
        await wait(page, `document.querySelector('#invite-email')?.value === ''`, 'discard did not clear the draft')
        await page.reload()
        await editable()
        await wait(page, `window.invitationDraftSettled === true`, 'discarded draft did not settle')
        assert.equal(await page.locator('#invite-email').inputValue(), '', 'discarded draft returned')
        await context.clearCookies()
        await login(owner)
        await page.goto(origin + first)
        await wait(page, `document.querySelector('#invite-email')?.value === 'owner-draft@example.com'`, 'owner draft was lost after account change')
      } finally {
        release()
        await context.close()
      }
    }, true)
  })
}

for (const app of ['root', 'generated']) {
  test(`SSR invitation proof ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app === 'generated' ? 'generated-identity' : app, false, async (origin, db) => {
      for (const managed of [false, true]) {
        const email = `recipient-${managed}@example.com`
        const token = run(seedBinary, [db, 'proof', managed ? 'managed' : 'ordinary', email]).trim()
        const path = managed ? `/managed-invitations/verify/${token}` : `/invitations/${token}/verify`
        const [context, page] = await contextPage()
        try {
          const addresses = [], referrers = []
          page.on('request', request => {
            addresses.push(request.url())
            const referrer = request.headers().referer
            if (referrer) referrers.push(referrer)
          })
          await page.goto(origin + path)
          await page.locator('input[name="password"]').waitFor({ state: 'visible', timeout: 15000 })
          await waitForPasswordToggle(page)
          await page.locator('input[name="password"]').fill('é'.repeat(600))
          await page.locator('form button[type="submit"]').click()
          await page.locator('[role="alert"]:not([data-ui-sdk-announcer])').first().waitFor({ state: 'visible', timeout: 15000 })
          await page.locator('input[name="password"]').waitFor({ state: 'visible', timeout: 15000 })
          await page.locator('input[name="password"]').fill('valid-recipient-password-123')
          await page.locator('form button[type="submit"]').click()
          await wait(page, `!document.querySelector('input[name="password"]')`, 'successful registration did not leave proof form')
          assert.ok((await context.cookies(page.url())).some(cookie => cookie.name === 'session' && cookie.value && cookie.httpOnly && !cookie.secure && cookie.sameSite === 'Lax'), 'session cookie missing')
          for (const address of addresses) {
            let decoded = address
            try { decoded = decodeURIComponent(address.replaceAll('+', ' ')) } catch {}
            for (const secret of ['é'.repeat(600), 'valid-recipient-password-123']) assert.ok(!decoded.includes(secret), 'password leaked into request URL')
          }
          for (const referrer of referrers) assert.ok(!referrer.includes(token), 'proof leaked in request referrer')
        } finally { await context.close() }
      }
    })
  })
}

for (const app of ['root', 'generated']) {
    test(`SSR workspace settings ${app}`, { timeout: 900_000 }, async () => {
      await appFixture(app, false, async (origin, db, smtpPort) => {
        const workspace = run(seedBinary, [db, 'workspace']).trim()
        const base = `${origin}/workspaces/${workspace}/settings/`
        const addresses = []
        const [context, page] = await contextPage()
        try {
          page.on('request', request => addresses.push(request.url()))
          await signIn(page, origin)
          await page.goto(`${base}email`)
          await page.locator('#email-sender-address').waitFor({ state: 'visible', timeout: 15000 })
          await wait(page, `!!document.querySelector('#email-host') && !document.querySelector('#email-api-key') && !document.querySelector('#email-server-token')`, 'email form did not hydrate', 15000)
          assert.equal(await page.evaluate(() => !!document.querySelector('form form') || document.querySelector('#email-sender-address')?.closest('form')?.action === document.querySelector('nav[aria-label="Account navigation"] form')?.action), false, 'email and account navigation forms must be separate')
          await page.locator('#email-sender-address').fill('sender@example.com')
          await page.locator('#email-host').fill('')
          await page.locator('#email-password').fill('smtp-secret-unique-987')
          await page.locator('form:has(#email-sender-address) button[type="submit"]').click()
          await page.locator('[role="alert"]:not([data-ui-sdk-announcer])').first().waitFor({ state: 'visible', timeout: 15000 })
          await page.locator('#email-sender-address').fill('sender@example.com')
          await page.locator('#email-host').fill('127.0.0.1')
          await page.locator('#email-port').fill(String(smtpPort))
          assert.equal(await page.locator('form:has(#email-sender-address)').evaluate(form => new FormData(form).get('port')), String(smtpPort), 'SMTP port not submitted')
          await page.locator('form:has(#email-sender-address) button[type="submit"]').click()
          await wait(page, `!!document.querySelector('[role="status"]')`, 'SMTP setup did not save', 15000)
          await page.goto(`${base}ownership`)
          await page.locator('#ownership-password').waitFor({ state: 'visible', timeout: 15000 })
          await waitForInteractiveShell(page)
          await page.locator('#ownership-password').fill('wrong-ownership-password-unique')
          await page.locator('#confirm-ownership-propose').click()
          await page.locator('form:has(#confirm-ownership-propose) button[type="submit"]').click()
          await page.locator('[role="alert"]:not([data-ui-sdk-announcer])').first().waitFor({ state: 'visible', timeout: 15000 })
          await page.locator('#ownership-password').fill(password)
          await page.locator('#confirm-ownership-propose').click()
          await page.locator('form:has(#confirm-ownership-propose) button[type="submit"]').click()
          await page.locator('#confirm-cancel-transfer').waitFor({ state: 'visible', timeout: 15000 })
          await page.locator('#confirm-cancel-transfer').click()
          await page.locator('form:has(#confirm-cancel-transfer) button[type="submit"]').click()
          await page.locator('#ownership-password').waitFor({ state: 'visible', timeout: 15000 })
          await waitForInteractiveShell(page)
          await page.locator('#ownership-password').fill(password)
          await page.locator('#confirm-ownership-propose').click()
          await page.locator('form:has(#confirm-ownership-propose) button[type="submit"]').click()
          await page.locator('#confirm-cancel-transfer').waitFor({ state: 'visible', timeout: 15000 })
          const [targetContext, target] = await contextPage()
          try {
            target.on('request', request => addresses.push(request.url()))
            await signIn(target, origin, 'playwright-member@example.com')
            await target.goto(`${base}ownership`)
            await target.locator('#ownership-password').waitFor({ state: 'visible', timeout: 15000 })
            await waitForInteractiveShell(target)
            await target.locator('#ownership-password').fill('wrong-ownership-password-unique')
            await target.locator('#confirm-ownership-accept').click()
            await target.locator('form:has(#confirm-ownership-accept) button[type="submit"]').click()
            await target.locator('[role="alert"]:not([data-ui-sdk-announcer])').first().waitFor({ state: 'visible', timeout: 15000 })
            await target.locator('#ownership-password').fill(password)
            await target.locator('#confirm-ownership-accept').click()
            await target.locator('form:has(#confirm-ownership-accept) button[type="submit"]').click()
            await wait(target, `!location.pathname.endsWith('/settings/ownership')`, 'ownership acceptance did not finish')
            await target.goto(`${base}ownership`)
            await target.locator('#confirm-ownership-propose').waitFor({ state: 'visible', timeout: 15000 })
          } finally { await targetContext.close() }
          for (const address of addresses) {
            let decoded = address
            try { decoded = decodeURIComponent(address.replaceAll('+', ' ')) } catch {}
            for (const secret of [owner, password, 'smtp-secret-unique-987', 'wrong-ownership-password-unique']) assert.ok(!address.includes(secret) && !decoded.includes(secret), 'secret appeared in browser URL')
          }
        } finally { await context.close() }
      }, true)
    })
}

for (const app of ['root', 'generated']) {
  test(`SSR email provider validation ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db, smtpPort) => {
      const workspace = run(seedBinary, [db, 'workspace']).trim()
      const path = `${origin}/workspaces/${workspace}/settings/email`
      const [interactiveContext, interactive] = await contextPage()
      try {
        await signIn(interactive, origin)
        await interactive.goto(path)
        await wait(interactive, `document.querySelector('#email-host') && !document.querySelector('#email-api-key') && !document.querySelector('#email-server-token')`, 'SMTP disclosure did not hydrate')
        await interactive.locator('#email-port').fill('65536')
        const pick = async label => {
          await interactive.locator('#email-provider').click()
          await wait(interactive, `Array.from(document.querySelectorAll('[role="option"]')).some(o => o.textContent.trim() === ${JSON.stringify(label)})`, `provider option did not appear: ${label}`)
          await interactive.locator(`//*[@role="option" and normalize-space(.)="${label}"]`).click()
        }
        await pick('Resend')
        await wait(interactive, `document.querySelector('#email-api-key') && !document.querySelector('#email-host') && !document.querySelector('#email-server-token')`, 'Resend disclosure did not replace SMTP')
        await wait(interactive, `document.body.innerText.includes('Webhook URL')`, 'Resend webhook settings did not render')
        await wait(interactive, `!document.querySelector('#email-resend-webhook-secret')`, 'Resend webhook secret appeared before a webhook URL existed')
        await interactive.locator('#email-sender-address').fill('sender@example.com')
        await interactive.locator('form:has(#email-sender-address) button[type="submit"]').click()
        await wait(interactive, `!!document.querySelector('[role="alert"]:not([data-ui-sdk-announcer])')`, 'unselected SMTP port blocked Resend submission')
        await pick('SMTP')
        await wait(interactive, `document.querySelector('#email-host') && !document.querySelector('#email-api-key')`, 'SMTP disclosure did not return')
        await wait(interactive, `document.querySelector('#email-port')?.value.replaceAll(',', '') === '65535'`, 'selected SMTP port value was lost')
        await interactive.locator('form:has(#email-port) button[type="submit"]').click()
        await wait(interactive, `!!document.querySelector('[role="alert"]:not([data-ui-sdk-announcer])') && !document.querySelector('[role="alert"]:not([data-ui-sdk-announcer])').textContent.includes('API key')`, 'invalid selected SMTP port was not rejected')
      } finally { await interactiveContext.close() }
    }, true)
  })
}

for (const app of ['root', 'generated-full']) {
  test(`SSR client custom field at narrow width ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = run(seedBinary, [db, 'workspace']).trim()
      run(seedBinary, [db, 'client-select'])
      const [context, page] = await contextPage(390, 844)
      try {
        await signIn(page, origin)
        await page.goto(`${origin}/workspaces/${workspace}/clients`)
        await page.locator('a:visible:has-text("Select fixture")').click()
        const edit = page.locator('//dt[normalize-space()="Approved"]/following-sibling::dd[1]//button[normalize-space()="Edit"]')
        await edit.waitFor()
        await waitForInteractiveShell(page)
        await edit.click()
        await page.locator('form:has(input[name="fieldId"]) [role="combobox"]').click()
        await wait(page, `Array.from(document.querySelectorAll('[role="option"]')).some(o => o.textContent.trim() === 'No')`, 'No option did not appear')
        await page.locator('//*[@role="option" and normalize-space(.)="No"]').click()
        await wait(page, `document.querySelector('form:has(input[name="fieldId"]) [role="combobox"]')?.textContent.trim() === 'No'`, 'selected value did not update')
        await wait(page, `new FormData(document.querySelector('form:has(input[name="fieldId"])')).get('value') === 'false'`, 'selected value was not reflected in the form')
        await page.locator('form:has(input[name="fieldId"]) button[type="submit"]').click()
        await wait(page, `(() => { const dd = document.evaluate('//dt[normalize-space()="Approved"]/following-sibling::dd[1]', document, null, XPathResult.FIRST_ORDERED_NODE_TYPE, null).singleNodeValue; return !!dd && /^No(?:\\s|Edit|$)/.test(dd.textContent.trim()) && !dd.querySelector('form'); })()`, 'field value did not save')
        await page.reload()
        await wait(page, `(() => { const dd = document.evaluate('//dt[normalize-space()="Approved"]/following-sibling::dd[1]', document, null, XPathResult.FIRST_ORDERED_NODE_TYPE, null).singleNodeValue; return !!dd && /^No(?:\\s|Edit|$)/.test(dd.textContent.trim()); })()`, 'saved field value did not persist')
      } finally { await context.close() }
    }, true)
  })
}

test('SSR generated client identity stays fixed while optional columns persist', { timeout: 900_000 }, async () => {
  await appFixture('generated-full', false, async (origin, db) => {
    const workspace = run(seedBinary, [db, 'workspace']).trim()
    run(seedBinary, [db, 'client-hidden'])
    const [context, page] = await contextPage(320, 800)
    try {
      await signIn(page, origin)
      await page.goto(`${origin}/workspaces/${workspace}/clients`, { timeout: 60000 })
      const trigger = 'button[aria-label="Columns"]'
      await wait(page, `!!document.querySelector(${JSON.stringify(trigger)}) && !document.querySelector(${JSON.stringify(trigger)}).disabled`, 'columns did not hydrate', 15000)
      await page.locator(trigger).click()
      const rows = '#clients-columns li'
      assert.equal(await page.locator(rows).evaluateAll(nodes => nodes.some(node => node.textContent.includes('Display name'))), false, 'fixed identifier must not be selectable')
      const emailIndex = await page.locator(rows).evaluateAll(nodes => nodes.findIndex(row => row.querySelector('label')?.textContent.trim() === 'Email'))
      assert.notEqual(emailIndex, -1, 'email column missing')
      const emailCheckbox = `${rows}:nth-child(${emailIndex + 1}) button[role="checkbox"]`
      const emailField = 'table[aria-label="Clients"] th:has(a[aria-label="Sort by Email"])'
      assert.equal(await page.locator(emailField).count(), 1, 'email field missing before hiding it')
      await page.locator(emailCheckbox).click()
      await wait(page, `document.querySelector(${JSON.stringify(emailCheckbox)}).getAttribute('aria-checked') === 'false'`, 'email preference did not change')
      await page.locator(emailField).waitFor({ state: 'detached' })
      await wait(page, `document.querySelector('tbody a')?.textContent.trim() === 'Recognizable client' && document.querySelector('tbody a')?.getAttribute('href').includes('/clients/')`, 'rendering lost the client link')
      await page.reload()
      await wait(page, `!!document.querySelector(${JSON.stringify(trigger)}) && !document.querySelector(${JSON.stringify(trigger)}).disabled`, 'columns did not hydrate', 15000)
      await page.locator(trigger).click()
      await wait(page, `document.querySelector(${JSON.stringify(emailCheckbox)}).getAttribute('aria-checked') === 'false'`, 'email preference was not saved')
      await page.keyboard.press('Escape')
      await assertNoOverflow(page, 'client page overflows at 320px')
      const link = page.locator('a:visible:text-is("Recognizable client")')
      await link.waitFor({ state: 'visible' })
      assert.match(await link.getAttribute('href'), new RegExp(`^/workspaces/${workspace}/clients/[^/]+$`), 'client link points to the wrong page')
      assert.equal(await page.locator(emailField).count(), 0, 'SSR did not honor hidden email preference')
    } finally { await context.close() }
  }, true)
})

for (const app of ['root', 'generated-full']) {
  test(`SSR saved views fit narrow viewport ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = run(seedBinary, [db, 'workspace']).trim()
      run(seedBinary, [db, 'clients'])
      const [context, page] = await contextPage(320, 800)
      let release = () => {}
      try {
        await signIn(page, origin)
        const clientURL = `${origin}/workspaces/${workspace}/clients`
        if (app === 'root') {
          let paused
          const scriptPaused = new Promise(resolve => { paused = resolve })
          const released = new Promise(resolve => { release = resolve })
          await page.route(`${origin}/**`, async route => {
            if (route.request().resourceType() === 'script') {
              paused()
              await released
            }
            await route.continue()
          })
          await page.goto(clientURL, { waitUntil: 'commit' })
          await wait(page, `(() => { const button = document.querySelector('.saved-views-enhanced > button'); return !!button && button.getClientRects().length > 0 && getComputedStyle(button).visibility !== 'hidden'; })()`, 'saved views trigger not visible', 15000)
          await Promise.race([scriptPaused, new Promise((_, reject) => setTimeout(() => reject(new Error('frontend script did not pause')), 5000))])
          assert.equal(await page.locator('.saved-views-enhanced > button').isDisabled(), true, 'saved views is available before hydration')
          release()
          await wait(page, `!document.querySelector('.saved-views-enhanced > button').disabled`, 'saved views did not become available', 15000)
          await page.unroute(`${origin}/**`)
        } else {
          await page.goto(clientURL, { timeout: 60000 })
        }
        const trigger = '.saved-views-enhanced > button'
        const panel = '#list-view-panel'
        const columns = 'button[aria-label="Columns"]'
        const rows = '#clients-columns li'
        await page.locator(trigger).waitFor({ state: 'visible', timeout: 15000 })
        await wait(page, `document.querySelector(${JSON.stringify(trigger)}).getAttribute('aria-label') === 'Saved filters'`, 'saved views trigger not ready')
        await page.locator(trigger).evaluate(node => node.scrollIntoView({ block: 'center' }))
        await wait(page, `!document.querySelector(${JSON.stringify(trigger)}).disabled`, 'saved views did not become available', 15000)
        await openSavedViews(page, trigger, panel)
        assert.ok(await page.locator(panel).evaluate(node => { const r = node.getBoundingClientRect(); return r.left >= 0 && r.right <= innerWidth && r.top >= 0 && r.bottom <= innerHeight }), 'saved views panel extends outside the 320px viewport')
        assert.equal(await page.locator('button[aria-controls="list-view-columns"]').count(), 0, 'columns must not live inside saved filters')
        await page.locator(panel).getByRole('button', { name: 'Close', exact: true }).click()
        assert.equal(await page.locator(panel).count(), 0, 'close button did not dismiss saved views')
        assert.equal(await page.locator(trigger).evaluate(node => document.activeElement === node), true, 'close button did not restore focus')
        await wait(page, `!!document.querySelector(${JSON.stringify(columns)}) && !document.querySelector(${JSON.stringify(columns)}).disabled`, 'columns did not become available', 15000)
        await page.locator(columns).click()
        await page.locator(rows).first().waitFor({ state: 'visible', timeout: 15000 })
        const index = await page.locator(rows).evaluateAll(nodes => nodes.findIndex(row => row.querySelector('[role="checkbox"]')?.getAttribute('aria-checked') === 'true'))
        assert.notEqual(index, -1, 'no columns initially visible')
        const checkbox = `${rows}:nth-child(${index + 1}) [role="checkbox"]`
        assert.ok(await page.locator(checkbox).evaluate(input => { input.scrollIntoView({ block: 'nearest' }); const r = input.getBoundingClientRect(); const hit = document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2); return r.left >= 0 && r.right <= innerWidth && r.top >= 0 && r.bottom <= innerHeight && (hit === input || input.contains(hit)) }), 'column checkbox is outside the viewport or obscured')
        await page.locator(checkbox).click()
        await wait(page, `document.querySelector(${JSON.stringify(checkbox)}).getAttribute('aria-checked') === 'false'`, 'column visibility did not change')
        await page.reload()
        await page.waitForFunction(`!!document.querySelector(${JSON.stringify(columns)}) && !document.querySelector(${JSON.stringify(columns)}).disabled`, null, { timeout: 15000 })
        await page.locator(columns).click()
        await page.locator(checkbox).waitFor({ state: 'visible', timeout: 15000 })
        await wait(page, `document.querySelector(${JSON.stringify(checkbox)}).getAttribute('aria-checked') === 'false'`, 'column visibility did not persist')
      } finally {
        release()
        await context.close()
      }
    }, true)
  })
}

test('SSR saved views above sticky header', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, db) => {
    const workspace = run(seedBinary, [db, 'workspace']).trim()
    run(seedBinary, [db, 'clients'])
    const [context, page] = await contextPage(1280, 800)
    try {
      await signIn(page, origin)
      const path = `/workspaces/${workspace}/clients`
      const params = new URLSearchParams({ sort: 'displayName', order: 'asc', filter: '["displayName:contains:Page"]' })
      await page.goto(`${origin}${path}?${params}`, { timeout: 45000 })
      const trigger = 'button[aria-label="Saved filters"]'
      await wait(page, `!!document.querySelector('button[aria-label="Saved filters"]')`, 'saved views trigger missing', 15000)
      await wait(page, `!document.querySelector('button[aria-label="Saved filters"]').disabled`, 'saved views did not become available', 15000)
      await openSavedViews(page, trigger, '#list-view-panel input[name="view_name"]')
      for (const name of ['First view', 'Filtered view']) {
        await page.locator('#list-view-panel input[name="view_name"]').fill(name)
        await page.locator('#list-view-panel form:has(input[name="view_name"]) button[type="submit"]').click()
        await wait(page, `Array.from(document.querySelectorAll('#list-view-panel button')).some(b => b.textContent.includes(${JSON.stringify(name)}))`, 'view was not saved')
      }
      await page.goto(`${origin}${path}?all=1&sort=email&order=desc`)
      await wait(page, `!!document.querySelector('button[aria-label="Saved filters"]')`, 'saved views trigger missing', 15000)
      await wait(page, `!document.querySelector('button[aria-label="Saved filters"]').disabled`, 'saved views did not become available', 15000)
      await openSavedViews(page, trigger)
      await wait(page, `Array.from(document.querySelectorAll('#list-view-panel button')).some(b => b.textContent.trim() === 'Filtered view')`, 'saved view not shown')
      const point = await page.evaluate(() => { const button = Array.from(document.querySelectorAll('#list-view-panel button')).find(b => b.textContent.trim() === 'Filtered view'); button.scrollIntoView({ block: 'nearest' }); const r = button.getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 } })
      assert.ok(await page.evaluate(({ x, y }) => { const el = document.elementFromPoint(x, y); return !!el?.closest('button') && el.closest('button').textContent.trim() === 'Filtered view' }, point), 'saved view button is obscured')
      await page.mouse.click(point.x, point.y)
      await wait(page, `(() => { const p = new URLSearchParams(location.search); return p.get('sort') === 'email' && p.get('order') === 'desc' && p.get('filter') === '["displayName:contains:Page"]'; })()`, 'saved filter was not restored with current sort')
      await wait(page, `document.body.textContent.includes('Page one') && !document.body.textContent.includes('Other')`, 'saved filter did not restore matching results')
    } finally { await context.close() }
  }, true)
})

for (const app of ['root', 'generated']) {
  test(`SSR sign-in ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async origin => {
      const [context, page] = await contextPage()
      try {
        const requests = []
        page.on('request', request => {
          requests.push(request.url())
        })
        await page.goto(`${origin}/login`)
        await page.locator('#email').waitFor({ state: 'visible', timeout: 15000 })
        await wait(page, `document.activeElement?.id === 'email'`, 'sign-in email did not receive autofocus', 30000)
        await waitForSignIn(page, 60000)
        await page.locator('#email').fill(owner)
        await page.locator('#password').fill('incorrect-password-unique-123')
        await page.locator('form button[type="submit"]').click()
        await page.locator('[role="alert"]:not([data-ui-sdk-announcer])').first().waitFor({ state: 'visible', timeout: 15000 })
        assert.match(await page.locator('[role="alert"]:not([data-ui-sdk-announcer])').textContent(), /invalid/)
        const scripts = Promise.withResolvers()
        const delayScripts = async route => {
          if (route.request().resourceType() === 'script') await scripts.promise
          await route.continue()
        }
        await page.route('**/*', delayScripts)
        try {
          await page.goto(`${origin}/login?return_to=%2Faccount`, { waitUntil: 'commit' })
          assert.equal(await page.locator('form:has(#password)').evaluate(form => form.method), 'post')
          assert.ok(await page.locator('form button[type="submit"]').isDisabled())
          await page.locator('#email').fill(owner)
          await page.locator('#password').fill(password)
          await page.locator('#password').press('Enter')
        } finally {
          scripts.resolve()
        }
        await page.waitForLoadState('load')
        await page.unroute('**/*', delayScripts)
        await waitForSignIn(page)
        assert.ok(await page.locator('#email').inputValue() === owner, 'hydration lost email')
        assert.ok(await page.locator('#password').inputValue() === password, 'hydration lost password')
        await page.locator('form button[type="submit"]').click()
        await page.waitForFunction(() => location.pathname.startsWith('/account'))
        assert.ok((await context.cookies()).some(cookie => cookie.name === 'session' && cookie.value && cookie.httpOnly && !cookie.secure && cookie.sameSite === 'Lax'), 'successful sign-in did not set an HttpOnly SameSite=Lax session cookie')
        await wait(page, `location.pathname.startsWith('/account') && document.body.textContent.includes('Profile and preferences')`, 'session did not open the protected account page')
        for (const address of requests) {
          let decoded = address
          try { decoded = decodeURIComponent(address.replaceAll('+', ' ')) } catch {}
          for (const secret of [owner, password, 'incorrect-password-unique-123']) assert.ok(!address.includes(secret) && !decoded.includes(secret), 'credential appeared in a browser request URL')
        }
      } finally { await context.close() }
    })
  })

  test(`SSR password reset ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const token = 'reset-fixture-interactive'
      run(seedBinary, [db, 'reset', 'interactive', token])
      const [context, page] = await contextPage()
      try {
        const requests = []
        page.on('request', request => requests.push(request.url()))
        await page.goto(`${origin}/password-reset/${token}?state=`)
        await page.locator('#password').waitFor({ state: 'visible', timeout: 15000 })
        await waitForPasswordToggle(page)
        const enter = async (selector, value) => {
          const field = page.locator(selector)
          await field.focus()
          await field.selectText()
          await page.keyboard.type(value)
          assert.equal(await field.inputValue(), value, `entry into ${selector} did not hold entered value`)
        }
        await enter('#password', 'reset-password-fixture-123')
        await enter('#password-confirmation', 'reset-mismatch-fixture-456')
        await page.locator('form button[type="submit"]').click()
        await wait(page, `document.body.textContent.includes('The passwords do not match.')`, 'reset mismatch did not show recovery')
        await enter('#password', 'reset-password-fixture-123')
        await enter('#password-confirmation', 'reset-password-fixture-123')
        assert.equal(await page.locator('#password').inputValue(), 'reset-password-fixture-123')
        assert.equal(await page.locator('#password-confirmation').inputValue(), 'reset-password-fixture-123')
        await page.locator('form button[type="submit"]').click()
        await wait(page, `location.pathname === '/login'`, 'valid reset did not return to sign-in')
        await page.waitForLoadState('load', { timeout: 60000 })
        await page.locator('#email').waitFor({ state: 'visible', timeout: 15000 })
        await wait(page, `document.activeElement === document.querySelector('#email')`, 'sign-in email did not receive autofocus', 30000)
        await waitForSignIn(page, 60000)
        await enter('#email', owner)
        await enter('#password', 'reset-password-fixture-123')
        assert.equal(await page.locator('#email').inputValue(), owner)
        assert.equal(await page.locator('#password').inputValue(), 'reset-password-fixture-123')
        await page.locator('form button[type="submit"]').click()
        await wait(page, `location.pathname !== '/login'`, 'new password did not sign in')
        for (const address of requests) {
          let decoded = address
          try { decoded = decodeURIComponent(address.replaceAll('+', ' ')) } catch {}
          for (const secret of ['reset-password-fixture-123', 'reset-mismatch-fixture-456']) assert.ok(!address.includes(secret) && !decoded.includes(secret), 'password appeared in a request URL')
        }
      } finally { await context.close() }
    })
  })

  test(`SSR setup ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, true, async origin => {
      const [context, page] = await contextPage()
      try {
        await page.goto(`${origin}/setup`)
        await page.locator('#setup-token').waitFor({ state: 'visible', timeout: 15000 })
        await wait(page, `document.querySelector('form').noValidate === true`, 'setup form did not hydrate', 120000)
        await wait(page, `document.querySelector('#workspace-name').closest('fieldset').hidden`, 'workspace step was not hidden', 15000)
        await page.locator('form button[type="submit"]').click()
        await wait(page, `document.activeElement.id === 'setup-token' && document.activeElement.getAttribute('aria-invalid') === 'true'`, 'empty account did not focus invalid setup token')
        await page.locator('#setup-token').fill('setup-test-token')
        await page.locator('#email').fill('owner@example.com')
        await page.locator('#password').fill('short')
        await page.locator('#password-confirmation').fill('short')
        await page.locator('form button[type="submit"]').click()
        await wait(page, `document.activeElement.id === 'password' && document.activeElement.getAttribute('aria-invalid') === 'true' && document.querySelector('#workspace-name').closest('fieldset').hidden`, 'short password did not focus invalid field')
        await page.locator('#password').fill('éééééé')
        await page.locator('#password-confirmation').fill('different-password')
        await page.locator('form button[type="submit"]').click()
        await wait(page, `document.activeElement.id === 'password-confirmation' && document.activeElement.getAttribute('aria-invalid') === 'true'`, 'mismatched passwords did not focus confirmation')
        const confirmation = page.locator('#password-confirmation')
        await confirmation.fill('éééééé')
        await confirmation.press('Enter')
        await wait(page, `!document.querySelector('#workspace-name').closest('fieldset').hidden && document.activeElement.tagName === 'LEGEND'`, 'Enter did not advance and focus workspace')
        await page.locator('//button[@type="button" and normalize-space()="Back"]').click()
        await wait(page, `!document.querySelector('#email').closest('fieldset').hidden && document.querySelector('#email').value === 'owner@example.com'`, 'Back lost account values')
        await page.locator('form button[type="submit"]').click()
        await page.locator('#workspace-name').waitFor({ state: 'visible', timeout: 15000 })
        await page.locator('#workspace-name').fill('Test workspace')
        await page.evaluate(() => { const el = document.querySelector('#email'); Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(el, ''); el.dispatchEvent(new Event('input', { bubbles: true })) })
        await page.locator('form button[type="submit"]').click()
        await wait(page, `!document.querySelector('#email').closest('fieldset').hidden && document.querySelector('#email').getAttribute('aria-invalid') === 'true'`, 'submit did not return to invalid account')
        await page.locator('#email').fill('owner@example.com')
        await page.locator('form button[type="submit"]').click()
        await page.locator('#workspace-name').waitFor({ state: 'visible', timeout: 15000 })
        await page.locator('#workspace-name').fill('Test workspace')
        await page.locator('form button[type="submit"]').click()
        await wait(page, `location.pathname !== '/setup'`, 'setup did not complete', 15000)
      } finally { await context.close() }
    })
  })
}
