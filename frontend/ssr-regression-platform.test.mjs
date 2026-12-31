import assert from 'node:assert/strict'
import { spawn, spawnSync } from 'node:child_process'
import { createCipheriv, createHash, createHmac, randomBytes } from 'node:crypto'
import { readFileSync, realpathSync, writeFileSync } from 'node:fs'
import { createServer, request as httpRequest } from 'node:http'
import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'
import { after, before, test } from 'node:test'
import { appFixture, assertNoOverflow, contextPage, go, member, owner, setupHarness, signIn, teardownHarness, wait, waitVisible } from './ssr-regression-harness.mjs'

before(setupHarness)
after(teardownHarness)

test('SSR account saves recover from partial notifications and a bodyless language error', { timeout: 900_000 }, async (t) => {
  let backendPort
  let notificationWrites = 0
  let rejectLanguage = true
  const proxy = createServer((request, response) => {
    const url = new URL(request.url, 'http://127.0.0.1')
    const partialFailure = request.method === 'PATCH' && url.pathname === '/_internal/ui/v1/account/notification-preferences' && ++notificationWrites === 2
    const languageFailure = request.method === 'PATCH' && url.pathname === '/_internal/ui/v1/account/locale' && rejectLanguage
    if (partialFailure || languageFailure) {
      request.resume()
      response.writeHead(503).end()
      return
    }
    const upstream = httpRequest({
      hostname: '127.0.0.1',
      port: backendPort,
      path: url.pathname + url.search,
      method: request.method,
      headers: request.headers,
    }, result => {
      response.writeHead(result.statusCode, result.headers)
      result.pipe(response)
    })
    upstream.on('error', () => response.destroy())
    request.pipe(upstream)
  })
  await new Promise(resolve => proxy.listen(0, '127.0.0.1', resolve))
  const evidence = process.env.ACCOUNT_SAVES_EVIDENCE_DIR
  try {
    await appFixture('root', false, async (origin, dbPath) => {
      const [context, page] = await contextPage(360, 880)
      const db = new DatabaseSync(dbPath)
      const capture = async name => {
        if (evidence) await page.screenshot({ path: join(evidence, `${name}.png`), fullPage: true })
      }
      try {
        const { id: user } = db.prepare('SELECT id FROM users WHERE email=?').get(owner)
        await signIn(page, origin)
        await t.test('reverting an already-saved notification writes the restored value', async () => {
          const savedSecurity = () => db.prepare("SELECT enabled FROM user_notification_preferences WHERE user_id=? AND notification_type='security'").get(user)?.enabled
          await go(page, `${origin}/account`)
          const notifications = page.getByRole('heading', { name: 'Notification preferences' }).locator('..')
          const security = notifications.getByRole('switch', { name: 'Security' })
          const workspace = notifications.getByRole('switch', { name: 'Workspace' })
          const save = notifications.getByRole('button', { name: 'Save', exact: true })
          await security.click()
          await workspace.click()
          await save.click()
          await notifications.getByRole('alert').and(page.locator(':focus')).waitFor()
          assert.equal(savedSecurity(), 0)
          await capture('notifications-partial-error-narrow')
          await security.click()
          await save.click()
          await notifications.getByRole('status').filter({ hasText: 'Account settings saved.' }).waitFor()
          assert.equal(savedSecurity(), 1, 'reverting Security must also restore its persisted preference')
          await assertNoOverflow(page, 'notification preferences')
          await capture('notifications-recovered-narrow')
        })
        await t.test('a bodyless 503 shows a focused error and permits retry', async () => {
          await page.setViewportSize({ width: 1280, height: 880 })
          await go(page, `${origin}/account/language`)
          await page.getByRole('radio', { name: 'Español' }).click()
          await page.getByRole('button', { name: 'Save language' }).click()
          await page.locator('form[aria-busy="false"]').waitFor()
          assert.equal(await page.getByRole('status').filter({ hasText: 'Language settings saved.' }).count(), 0, 'rejected language save must not claim success')
          await page.getByRole('alert').filter({ hasText: 'Unable to save language settings.' }).and(page.locator(':focus')).waitFor()
          assert.notEqual(db.prepare('SELECT locale FROM users WHERE id=?').get(user).locale, 'es')
          await capture('language-bodyless-error-desktop')
          rejectLanguage = false
          await page.getByRole('button', { name: 'Save language' }).click()
          await page.getByRole('status').filter({ hasText: 'Configuración de idioma guardada.' }).waitFor()
          assert.equal(db.prepare('SELECT locale FROM users WHERE id=?').get(user).locale, 'es')
          await capture('language-recovered-desktop')
        })
      } finally {
        db.close()
        await context.close()
      }
    }, false, { wrapBackend: target => {
      backendPort = Number(new URL(target).port)
      return `http://127.0.0.1:${proxy.address().port}`
    } })
  } finally {
    await new Promise(resolve => proxy.close(resolve))
  }
})

test('SSR settings recover from rejected transport and retry', { timeout: 900_000 }, () => appFixture('root', false, async (origin, dbPath) => {
  const db = new DatabaseSync(dbPath)
  const [context, page] = await contextPage(360, 880)
  const evidence = process.env.SETTINGS_RECOVERY_EVIDENCE_DIR
  const capture = async name => {
    if (evidence) await page.screenshot({ path: join(evidence, `${name}.png`), fullPage: true })
  }
  try {
    const { workspace_id } = db.prepare("SELECT workspace_id FROM workspace_members WHERE role='owner'").get()
    const stamp = new Date().toISOString()
    const { id: target } = db.prepare('INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id').get('Managed browser fixture', stamp)
    db.prepare('INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)')
      .run(target, workspace_id, stamp, JSON.stringify({ features: { exercise: true, delegate: false } }))
    await signIn(page, origin)
    const settings = `${origin}/workspaces/${workspace_id}/settings`
    const exportPath = `${settings}/export/download`
    let downloadRequests = 0
    const heldDownloads = []
    await page.route(exportPath, route => {
      downloadRequests++
      heldDownloads.push(route)
    })
    await go(page, `${settings}/export`)
    await wait(page, `Object.keys(document.querySelector('[data-webmcp-tool="workspace-export-v1"]') ?? {}).some(key => key.startsWith('__reactProps'))`, 'export link did not hydrate', 30000)
    const download = page.getByRole('link', { name: 'Download JSON' })
    await download.press('Enter', { noWaitAfter: true })
    const preparing = page.getByText('Preparing download…')
    await preparing.waitFor()
    assert.equal(await preparing.getAttribute('aria-disabled'), 'true')
    await capture('export-pending-narrow')
    await preparing.press('Enter')
    await preparing.click({ force: true })
    const [first] = heldDownloads
    await first.abort()
    await page.getByRole('alert').filter({ hasText: 'The export could not be downloaded.' }).and(page.locator(':focus')).waitFor()
    assert.equal(downloadRequests, 1)
    await capture('export-error-narrow')
    await page.unroute(exportPath)
    const downloaded = page.waitForEvent('download')
    await download.press('Enter')
    assert.equal((await downloaded).suggestedFilename(), 'workspace-export.json')
    await assertNoOverflow(page, 'export settings')
    await page.setViewportSize({ width: 1280, height: 880 })
    await capture('export-recovered-desktop')

    await go(page, `${settings}/managed-workspaces/${target}/features`)
    const restrict = page.getByRole('button', { name: /^Restrict / }).first()
    await waitVisible(page, restrict, 'manager could not open feature restrictions')
    let rejected = false
    const failMutation = async route => {
      if (route.request().method() !== 'POST') return route.fallback()
      rejected = true
      await route.abort()
    }
    await page.route('**/_serverFn/**', failMutation)
    await restrict.press('Enter')
    await page.getByRole('alert').filter({ hasText: 'The restriction could not be changed.' }).and(page.locator(':focus')).waitFor()
    assert.equal(rejected, true)
    assert.equal(await restrict.isEnabled(), true)
    assert.equal(await restrict.getAttribute('aria-busy'), 'false')
    await capture('features-error-desktop')
    await page.unroute('**/_serverFn/**', failMutation)
    await restrict.press('Enter')
    await page.getByRole('status').filter({ hasText: 'Feature restriction updated.' }).waitFor()
    await page.getByRole('button', { name: /^Remove restriction on / }).waitFor()
    await page.setViewportSize({ width: 360, height: 880 })
    await assertNoOverflow(page, 'managed feature restrictions')
    await capture('features-saved-narrow')
  } finally {
    db.close()
    await context.close()
  }
}))

for (const app of ['root', 'generated-full']) {
  test(`SSR category creation keeps the first submit in ${app}`, async () => appFixture(app, false, async (origin, dbPath) => {
    const db = new DatabaseSync(dbPath)
    const [context, page] = await contextPage(360, 840)
    const release = Promise.withResolvers()
    try {
      const { workspace_id } = db.prepare("SELECT workspace_id FROM workspace_members WHERE role='owner'").get()
      const count = db.prepare("SELECT count(*) AS n FROM transactions_expense_categories WHERE workspace_id=? AND name='Materials'")
      await signIn(page, origin)
      const categories = `${origin}/workspaces/${workspace_id}/settings/transactions/categories`
      await go(page, categories)
      await wait(page, `Object.keys(document.querySelector('#transactions-new-category') ?? {}).some(key => key.startsWith('__reactProps'))`, 'category field did not hydrate', 30000)
      const input = page.locator('#transactions-new-category')
      const submit = page.getByRole('button', { name: 'Create category', exact: true })
      await page.route('**/*', async route => {
        if (route.request().method() === 'POST') await release.promise
        await route.continue()
      })
      // Only the application checks name availability before submitting.
      const checking = app === 'root' ? page.waitForRequest(request => request.method() === 'POST') : null
      await input.fill('Materials')
      await checking
      await submit.click()
      assert.ok(await page.locator('form:has(#transactions-new-category) button[type="submit"]').isDisabled())
      if (app === 'root') await input.evaluate(field => field.form.requestSubmit())
      else await input.press('Enter')
      release.resolve()
      await page.getByText('Expense category saved.').waitFor()
      assert.equal(count.get(workspace_id).n, 1)
      await page.getByRole('button', { name: 'Materials', exact: true }).waitFor()
      await submit.waitFor()
      await input.fill('Materials')
      await input.press('Enter')
      if (app === 'root') await page.getByText('An active expense category with this name already exists.').first().waitFor()
      else await page.locator('#transactions-category-error[role="alert"]').waitFor()
      assert.equal(await input.inputValue(), 'Materials')
      assert.equal(count.get(workspace_id).n, 1)
      if (app === 'root') {
        const duplicatePosition = await submit.boundingBox()
        await input.fill('Supplies')
        await input.blur()
        await page.locator('#transactions-new-category-error').waitFor({ state: 'hidden' })
        assert.equal((await submit.boundingBox()).y, duplicatePosition.y)
        await submit.click()
        await page.getByRole('button', { name: 'Supplies', exact: true }).waitFor()
      }
      const grants = ['workspace:read', 'expense_categories:read'].map(Permission => ({ Permission }))
      db.prepare("UPDATE workspace_roles SET grants=? WHERE workspace_id=? AND id='browser-member'").run(JSON.stringify(grants), workspace_id)
      await context.clearCookies()
      await signIn(page, origin, member)
      await go(page, categories)
      await page.getByText('Materials', { exact: true }).first().waitFor()
      assert.equal(await input.count(), 0)
    } finally {
      release.resolve()
      db.close()
      await context.close()
    }
  }, true))
}

for (const app of ['root', 'generated-identity']) {
  test(`SSR managed invitations in ${app}`, { timeout: 900_000 }, () => appFixture(app, false, async (origin, dbPath) => {
    const db = new DatabaseSync(dbPath)
    const [context, page] = await contextPage(360, 880)
    try {
      const { workspace_id, user_id } = db.prepare("SELECT workspace_id, user_id FROM workspace_members WHERE role='owner'").get()
      db.prepare("UPDATE users SET locale='es' WHERE id=?").run(user_id)
      const stamp = new Date().toISOString()
      const name = 'AdministraciónRegional'.repeat(4)
      const { id } = db.prepare('INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id').get(name, stamp)
      db.prepare('INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)').run(id, workspace_id, stamp)
      const email = 'operaciones'.repeat(5) + '@administracion.example.org'
      db.prepare(`INSERT INTO managed_workspace_invitations (managing_workspace_id, invited_by_user_id, email, created_at, expires_at)
        VALUES (?, ?, ?, ?, ?)`).run(workspace_id, user_id, email, stamp, new Date(Date.now() + 86400000).toISOString())
      await signIn(page, origin)
      const url = `${origin}/workspaces/${workspace_id}/settings/managed-workspaces`
      for (const width of [360, 1280]) {
        await page.setViewportSize({ width, height: 880 })
        await page.goto(url)
        await page.getByRole('rowheader', { name: email }).waitFor()
        await page.getByRole('heading', { name: 'Administración directa' }).waitFor()
        await page.getByRole('link', { name }).waitFor()
        assert.equal(await page.getByRole('link', { name: 'Aplicar un preajuste' }).count(), 1)
        await assertNoOverflow(page, 'managed invitations')
        const invite = page.getByRole('link', { name: 'Crear una invitación con un preajuste' })
        const presets = page.getByRole('link', { name: 'Preajustes de administración', exact: true }).last()
        await invite.focus()
        await page.keyboard.press('Tab')
        assert.ok(await presets.evaluate(link => link.matches(':focus')))
        await page.keyboard.press('Shift+Tab')
        assert.ok(await invite.evaluate(link => link.matches(':focus')))
        for (const link of [invite, presets]) assert.ok((await link.boundingBox()).height >= 44)
        await page.keyboard.press('Enter')
        await page.waitForURL('**/presets/invitations/new')
        await page.locator('h1:focus').waitFor()
        const back = page.getByRole('link', { name: 'Volver a espacios administrados' })
        assert.match(await back.getAttribute('href'), /#managed-invite$/)
        await back.press('Enter')
        await page.waitForURL('**#managed-invite')
        await page.locator('#managed-invite:focus').waitFor()
      }
    } finally {
      db.close()
      await context.close()
    }
  }))
}


const stripeEvent = `{"id":"evt_synthetic","object":"event","type":"refund.updated","account":null,"livemode":false,"created":1700000000,"api_version":"2026-10-28.endive","data":{"object":{"id":"re_synthetic","object":"refund","status":"pending","amount":123,"currency":"usd","payment_intent":"pi_synthetic","charge":"ch_synthetic"}}}`

const seal = (plain, version = 2, key = Buffer.alloc(32)) => {
  const nonce = randomBytes(12)
  const cipher = createCipheriv('aes-256-gcm', key, nonce)
  const sealed = Buffer.concat([cipher.update(plain, 'utf8'), cipher.final(), cipher.getAuthTag()])
  return [Buffer.concat([nonce, sealed]).toString('base64').replace(/=+$/, ''), version]
}

const startProvider = () => new Promise((resolve, reject) => {
  const server = createServer((request, response) => {
    const expectedAuthorization = `Basic ${Buffer.from('rk_test_synthetic:').toString('base64')}`
    if (request.headers.authorization !== expectedAuthorization || request.method !== 'GET' || request.headers['stripe-version'] !== '2026-10-28.endive') {
      response.writeHead(400, { 'Content-Type': 'text/plain' })
      response.end('invalid synthetic request')
      return
    }
    if (request.url === '/v1/account') {
      response.writeHead(200, { 'Content-Type': 'application/json' })
      response.end('{"id":"acct_synthetic","object":"account"}')
      return
    }
    if (request.url === '/v1/events/evt_synthetic') {
      response.writeHead(200, { 'Content-Type': 'application/json' })
      response.end(stripeEvent)
      return
    }
    response.writeHead(503, { 'Content-Type': 'text/plain' })
    response.end('synthetic outage')
  })
  server.once('error', reject)
  server.listen(0, '127.0.0.1', () => {
    const address = server.address()
    resolve({ server, url: `http://127.0.0.1:${address.port}` })
  })
})

// stripeFixtureGuard replaces only the generated fixture's provider transport.
const stripeFixtureGuard = providerURL => {
  let checkGuard
  return {
    overlay: appDir => {
      const canonical = realpathSync(appDir)
      const providerPath = join(canonical, 'internal/finance/stripe_provider.go')
      let source = readFileSync(providerPath, 'utf8')
      for (const [from, to] of [
        ['"net/http"', '"net/http"\n\t"net"'],
        ['https://api.stripe.com', providerURL],
        ['&http.Client{Timeout: 10 * time.Second}', '&http.Client{Timeout: 10 * time.Second, Transport: fixtureTransport{}, CheckRedirect: fixtureNoRedirect}'],
      ]) {
        assert.equal(source.split(from).length - 1, 1, 'unexpected generated Stripe provider layout')
        source = source.replace(from, to)
      }
      const address = providerURL.replace(/^http:\/\//, '')
      source += `
var fixtureTCP = &http.Transport{Proxy:nil, DialContext:func(ctx context.Context, network, address string)(net.Conn,error){if network!="tcp" || address!=${JSON.stringify(address)} {return nil,errors.New("fixture blocked external dial")}; return (&net.Dialer{}).DialContext(ctx,"tcp",address)}}
type fixtureTransport struct{}
func (fixtureTransport) RoundTrip(r *http.Request)(*http.Response,error){if r.URL.Scheme!="http" || r.URL.Host!=${JSON.stringify(address)} {return nil,errors.New("fixture blocked external URL")}; return fixtureTCP.RoundTrip(r)}
func fixtureNoRedirect(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
func FixtureStripeGuard(){r,e:=http.NewRequest("GET","https://api.stripe.com/v1/account",nil);if e!=nil{panic(e)};if _,e=(fixtureTransport{}).RoundTrip(r);e==nil{panic("fixture egress guard failed")}}
`
      const overlay = join(canonical, 'fixture-stripe-provider.go')
      writeFileSync(overlay, source, { mode: 0o600 })
      writeFileSync(join(canonical, 'cmd/server/fixture_stripe_guard.go'), `package main
import "example.com/browser/fixture/internal/finance"
func init(){finance.FixtureStripeGuard()}
`, { mode: 0o600 })
      const unguarded = spawnSync('go', ['build', '-o', join(canonical, '.fixture-unguarded'), './cmd/server'], { cwd: canonical, encoding: 'utf8' })
      const unguardedOutput = `${unguarded.stdout || ''}${unguarded.stderr || ''}`
      if (unguarded.error || unguarded.status === 0 || !unguardedOutput.includes('undefined: finance.FixtureStripeGuard')) {
        throw new Error(`unguarded fixture build did not fail closed: ${unguarded.error || unguarded.status}\n${unguardedOutput}`)
      }
      const guardTest = `package finance
import("context";"net/http";"testing")
func TestFixtureTransportGuard(t *testing.T){FixtureStripeGuard();if fixtureTCP.Proxy!=nil{t.Fatal("proxy enabled")};if _,e:=fixtureTCP.DialContext(context.Background(),"tcp","api.stripe.com:443");e==nil{t.Fatal("external dial allowed")};if fixtureNoRedirect(nil,nil)!=http.ErrUseLastResponse{t.Fatal("redirect allowed")};r,e:=http.NewRequest("GET",${JSON.stringify(providerURL)}+"/v1/account",nil);if e!=nil{t.Fatal(e)};r.SetBasicAuth("rk_test_synthetic","");r.Header.Set("Stripe-Version",stripeAPIVersion);p,e:=(fixtureTransport{}).RoundTrip(r);if e!=nil{t.Fatal(e)};defer p.Body.Close();if p.StatusCode!=200{t.Fatal(p.StatusCode)}}
`
      writeFileSync(join(canonical, 'internal/finance/fixture_transport_guard_test.go'), guardTest, { mode: 0o600 })
      const overlayFile = join(canonical, 'fixture-overlay.json')
      writeFileSync(overlayFile, JSON.stringify({ Replace: { [providerPath]: overlay } }), { mode: 0o600 })
      checkGuard = async () => {
        const check = await new Promise(resolve => {
          const child = spawn('go', ['test', `-overlay=${overlayFile}`, './internal/finance', '-run', '^TestFixtureTransportGuard$', '-count=1'], { cwd: canonical, stdio: ['ignore', 'pipe', 'pipe'] })
          let output = ''
          child.stdout.on('data', chunk => { output += chunk })
          child.stderr.on('data', chunk => { output += chunk })
          child.once('error', error => resolve({ error, status: null, output }))
          child.once('close', status => resolve({ status, output }))
        })
        if (check.error || check.status !== 0) {
          throw new Error(`fixture guard: ${check.error || check.status}\n${check.output}`)
        }
      }
      return { [providerPath]: overlay, [join(appDir, 'internal/finance/stripe_provider.go')]: overlay }
    },
    verify: () => checkGuard(),
  }
}

test('SSR generated Stripe webhook ingress', { timeout: 900_000 }, async t => {
  const provider = await startProvider()
  try {
    for (const enabled of [false, true]) {
      await t.test(`enabled=${enabled}`, async () => {
        const stripeGuard = stripeFixtureGuard(provider.url)
        await appFixture('generated-finance', false, async (origin, dbPath) => {
          await stripeGuard.verify()
          const db = new DatabaseSync(dbPath)
          try {
            const workspace = Number(db.prepare('SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id=wm.user_id WHERE u.email = ?').get(owner).id)
            const token = 'a'.repeat(43)
            const tokenHash = createHash('sha256').update(token).digest('hex')
            const [api, apiVersion] = seal('rk_test_synthetic')
            const [secret, secretVersion] = seal('whsec_synthetic')
            db.prepare(`INSERT INTO finance_stripe_connections (workspace_id,stripe_account_id,environment,active,endpoint_token_hash,encrypted_api_key,api_key_version,encrypted_webhook_secret,webhook_secret_key_version,created_at,updated_at) VALUES (?,'acct_synthetic','test',TRUE,?,?,?,?,?,'2026-01-01','2026-01-01')`).run(workspace, tokenHash, api, apiVersion, secret, secretVersion)
            const stamp = Math.floor(Date.now() / 1000)
            const signature = createHmac('sha256', 'whsec_synthetic').update(`${stamp}.${stripeEvent}`).digest('hex')
            const valid = `t=${stamp},v1=${signature}`
            const bad = `t=${stamp},v1=${'0'.repeat(64)}`
            const wantInvalid = enabled ? 400 : 404
            const wantValid = enabled ? 204 : 404
            for (const [name, body, header, want] of [
              ['invalid signature', stripeEvent, bad, wantInvalid],
              ['verified event', stripeEvent, valid, wantValid],
              ['replay', stripeEvent, valid, wantValid],
              ['oversized body', 'x'.repeat((1 << 20) + 1), bad, 413],
            ]) {
              const response = await fetch(`${origin}/webhooks/stripe/${token}`, { method: 'POST', headers: { 'Stripe-Signature': header }, body })
              await response.arrayBuffer()
              assert.equal(response.status, want, `${name} status`)
            }
            const { count } = db.prepare('SELECT COUNT(*) AS count FROM finance_stripe_object_reviews WHERE workspace_id = ?').get(workspace)
            assert.equal(Number(count), enabled ? 1 : 0, 'reviews')
          } finally {
            db.close()
          }
        }, true, {
          env: { STRIPE_INTAKE_ENABLED: enabled ? '1' : '0' },
          overlay: stripeGuard.overlay,
        })
      })
    }
  } finally {
    await new Promise(resolve => provider.server.close(resolve))
  }
})

for (const app of ['root', 'generated']) {
  test(`SSR direct role assignment from both settings lists in ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, dbPath) => {
      const db = new DatabaseSync(dbPath)
      const [context, page] = await contextPage(360, 844)
      try {
        const { ws, id } = db.prepare(`SELECT m.workspace_id AS ws, m.id FROM workspace_members m
          JOIN users u ON u.id=m.user_id WHERE u.email=? AND m.role='member'`).get(member)
        db.prepare("UPDATE workspace_roles SET name='Support', grants=? WHERE workspace_id=? AND id='browser-member'")
          .run(JSON.stringify([{ Permission: 'workspace:read' }]), ws)
        db.prepare(`INSERT INTO workspace_roles(workspace_id,id,version,name,parents,grants)
          VALUES (?, 'directory-reader', 1, 'Directory reader', '[]', ?)`).run(ws, JSON.stringify([{ Permission: 'members:read' }]))
        const roles = () => db.prepare('SELECT role_id FROM workspace_role_assignments WHERE workspace_id=? AND member_id=? ORDER BY role_id')
          .all(ws, id).map(row => row.role_id)
        assert.deepEqual(roles(), ['browser-member'])
        await signIn(page, origin)
        const settings = `${origin}/workspaces/${ws}/settings`
        await go(page, settings + '/members')
        const row = page.locator('tbody tr').filter({ hasText: member })
        const panel = page.getByRole('dialog', { name: 'Role access' })
        const button = name => panel.getByRole('button', { name, exact: true })
        await row.getByRole('button', { name: /Review roles/ }).click()
        await panel.getByText(`Browser fixture (#${ws})`, { exact: true }).waitFor()
        await button('Add role · Directory reader').click()
        await panel.getByText('Keeps · Support').waitFor()
        await panel.getByText('Gains · View members').waitFor()
        await button('Cancel').click()
        assert.deepEqual(roles(), ['browser-member'])
        await button('Add role · Directory reader').click()
        await button('Confirm addition').click()
        await panel.getByRole('status').filter({ hasText: 'Role added' }).waitFor()
        await assertNoOverflow(page, 'member role review')
        await page.keyboard.press('Escape')
        await row.getByRole('button', { name: /Directory reader/ }).waitFor()
        assert.deepEqual(roles(), ['browser-member', 'directory-reader'])
        await go(page, settings + '/roles')
        await page.getByRole('button', { name: 'Members: 1 · Directory reader' }).press('Enter')
        await button('Remove role · ' + member).press('Enter')
        await panel.getByText('Loses · View members').waitFor()
        await button('Confirm removal').press('Enter')
        await panel.getByText('Direct assignments · 0').waitFor()
        await page.keyboard.press('Escape')
        await page.getByRole('button', { name: 'Members: 0 · Directory reader' }).waitFor()
        assert.deepEqual(roles(), ['browser-member'])
        if (app === 'root') {
          const name = 'Client records for the regional support and customer follow-up team'
          db.prepare(`INSERT INTO workspace_roles(workspace_id,id,version,name,parents,grants)
            VALUES (?, 'limited-reader', 1, ?, '[]', ?)`).run(ws, name, JSON.stringify([
            { Permission: 'clients:read', Conditions: ['created_by_current_member'] },
          ]))
          await go(page, settings + '/members')
          await row.getByRole('button', { name: /Review roles/ }).click()
          await button('Add role · ' + name).click()
          await panel.getByText('Current access', { exact: true }).waitFor()
          await panel.getByText('After this change', { exact: true }).waitFor()
          await panel.getByText('View clients · records they created', { exact: true }).waitFor()
          assert.ok(await panel.evaluate(element => element.scrollWidth <= element.clientWidth))
          await button('Cancel').click()
          assert.deepEqual(roles(), ['browser-member'])
        }
      } finally {
        await context.close()
        db.close()
      }
    }, true)
  })

  test(`SSR members keep sorting and actions visible in ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, dbPath) => {
      const db = new DatabaseSync(dbPath)
      const email = 'long.team.member.with.an.extremely.long.email.address@example.com'
      const admin = 'admin@example.com'
      let workspace
      try {
        workspace = db.prepare('SELECT workspace_id FROM workspace_members WHERE role = ?').get('owner').workspace_id
        db.prepare("UPDATE users SET email = ? WHERE email <> ?").run(email, owner)
        const user = db.prepare('INSERT INTO users(email,password_hash,email_verified_at,created_at) SELECT ?,password_hash,email_verified_at,created_at FROM users WHERE email=? RETURNING id').get(admin, owner)
        db.prepare("INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES(?,?,'admin','2026-01-01T00:00:00Z')").run(workspace, user.id)
      } finally {
        db.close()
      }
      const url = `${origin}/workspaces/${workspace}/settings/members`
      const [context, page] = await contextPage(360, 812)
      try {
        await page.addInitScript(() => {
          const tools = new Map()
          Object.defineProperty(document, 'modelContext', { value: {
            tools,
            registerTool(tool, { signal }) {
              tools.set(tool.name, tool)
              signal.addEventListener('abort', () => tools.delete(tool.name))
            },
          } })
        })
        await signIn(page, origin)
        await page.goto(url)
        const row = address => page.locator('tbody tr').filter({ hasText: address })
        const remove = row(email).locator('[data-webmcp-tool="member-remove-v1"]')
        const manage = row(email).locator('summary')
        const registered = () => page.evaluate(() => [...document.modelContext.tools.keys()].sort())
        assert.equal(await row(owner).locator('summary').count(), 0)
        await manage.press('Enter')
        await remove.waitFor()
        assert.equal(await remove.count(), 1)
        assert.equal(await remove.locator('input[name="confirm_remove"]').count(), 1)
        await assertNoOverflow(page, 'members overflow at 360px')
        assert.ok(await remove.evaluate(form => form.getBoundingClientRect().right <= innerWidth))
        const names = ['member-remove-v1', 'member-role-update-v1', 'ownership-transfer-v1']
        await page.waitForFunction(() => document.modelContext.tools.size > 0)
        assert.deepEqual(await registered(), names)
        const oldId = await remove.getAttribute('data-webmcp-id')
        await manage.press('Enter')
        assert.deepEqual(await registered(), [])
        await row(admin).locator('summary').press('Enter')
        assert.deepEqual(await registered(), names)
        const memberId = await row(admin).locator('[data-webmcp-tool="member-remove-v1"]').getAttribute('data-webmcp-id')
        for (const name of names) {
          const execute = id => page.evaluate(({ name, id }) => document.modelContext.tools.get(name).execute(
            name === 'member-role-update-v1' ? { memberId: id, role: 'member' } : { memberId: id },
          ), { name, id })
          assert.equal((await execute(oldId)).status, 'resource-not-found')
          assert.equal((await execute(memberId)).status, 'ready-for-user-submission')
          assert.ok(await row(admin).locator(`[data-webmcp-tool="${name}"]`).evaluate(el => el.contains(document.activeElement)))
        }
        await row(admin).locator('summary').press('Enter')
        assert.deepEqual(await registered(), [])
        const emailSort = page.locator('th[aria-sort="ascending"] a')
        assert.ok((await emailSort.boundingBox()).height >= 44)
        await emailSort.click()
        await page.locator('th[aria-sort="descending"]').waitFor()
        await page.getByRole('button', { name: 'Columns', exact: true }).click()
        const toggle = name => page.locator('#members-columns li').filter({ hasText: name }).getByRole('checkbox').click()
        await toggle('Joined')
        await page.locator('thead th').filter({ hasText: 'Joined' }).waitFor()
        await toggle('Role')
        await page.locator('thead th').filter({ hasText: 'Role' }).waitFor({ state: 'detached' })
        await page.keyboard.press('Escape')
        const headers = await page.locator('thead th:not(:last-child)').allTextContents()
        const labels = row(email).locator('td > span[aria-hidden="true"]:first-child:visible')
        assert.deepEqual(await labels.allTextContents(), headers.map(text => text.replace(/[↑↓↕]/g, '').trim() + ': '))
        const table = page.locator('table')
        await table.locator('thead a').first().evaluate(link => link.prepend('Dirección de correo electrónico de la persona invitada al espacio de trabajo '))
        assert.ok(await table.evaluate(el => el.scrollWidth <= el.clientWidth))
        await page.setViewportSize({ width: 1440, height: 900 })
        await page.reload()
        await row(email).waitFor()
        assert.equal(await labels.count(), 0)
        if (app === 'root') {
          const waitForPadding = px => page.waitForFunction(expected =>
            getComputedStyle(document.querySelector('tbody td')).paddingTop === expected, px)
          await waitForPadding('12px')
          await page.evaluate(() => localStorage.setItem('dyco-density', 'compact'))
          await page.reload()
          await row(email).waitFor()
          await waitForPadding('8px')
        }
        await page.goto(url + '?q=no-such-address')
        assert.equal(await page.getByRole('button', { name: 'Columns' }).count(), 0)
        await page.getByRole('link', { name: 'Clear filters' }).click()
        await manage.waitFor()
        assert.equal(await remove.isVisible(), false)
        await context.clearCookies()
        await signIn(page, origin, admin)
        await page.goto(url)
        await manage.press('Enter')
        await page.waitForFunction(() => document.modelContext.tools.size > 0)
        assert.deepEqual(await registered(), ['member-remove-v1'])
        assert.equal(await page.locator('tbody summary').count(), 1)
      } finally {
        await context.close()
      }
    }, true)
  })
}

for (const app of ['generated-full', 'root']) {
  test(`SSR audit and delivery history in ${app}`, { timeout: 900_000 }, () => appFixture(app, false, async (origin, dbPath) => {
    const db = new DatabaseSync(dbPath)
    try {
      const { workspace } = db.prepare("SELECT workspace_id AS workspace FROM workspace_members WHERE role='owner'").get()
      const settings = `${origin}/workspaces/${workspace}/settings`
      const stamp = new Date().toISOString()
      const hook = db.prepare(`INSERT INTO webhooks (workspace_id,name,url,secret_ciphertext,events,created_at)
        VALUES (?,'Local history','https://history.invalid','private-marker','["client.created"]',?) RETURNING id`).get(workspace, stamp)
      for (const code of ['workspace.member.roles_changed', 'invitation.resent', 'custom.unknown']) {
        db.prepare(`INSERT INTO audit_events (event_type,auth_method,workspace_id,target_type,action,outcome,metadata,created_at)
          VALUES (?,'test',?,'workspace',?,'success','{"private-marker":true}',?)`).run(code, workspace, code, stamp)
      }
      for (const code of ['client.created', 'custom.unknown']) {
        const event = db.prepare('INSERT INTO webhook_events (workspace_id,event_type,created_at) VALUES (?,?,?) RETURNING id').get(workspace, code, stamp)
        db.prepare(`INSERT INTO webhook_deliveries (webhook_id,event_id,event_type,payload,attempt_count,status,created_at,delivered_at)
          VALUES (?,?,?,'{"private-marker":true}',1,'delivered',?,?)`).run(hook.id, event.id, code, stamp, stamp)
      }
      let deliveries
      for (const [email, locale, width] of [[owner, 'en', 1440], [owner, 'es', 360], [member, 'en', 360]]) {
        db.prepare('UPDATE users SET locale=? WHERE email=?').run(locale, email)
        const [context, page] = await contextPage(width, 880)
        try {
          await signIn(page, origin, email)
          await page.goto(`${settings}/audit`)
          if (email === member) {
            for (const history of ['Audit', 'Delivery']) {
              if (history === 'Delivery') await page.goto(deliveries)
              await page.getByText(`${history} history is not available with your current permissions.`).waitFor()
              assert.equal(await page.locator('tbody tr').count(), 0)
            }
            continue
          }
          const es = locale === 'es'
          const table = page.locator('table')
          await table.getByText(es ? 'Reenviar invitación' : 'Resend invitation').waitFor()
          await table.getByText(es ? 'Cambiar roles del miembro' : 'Change member roles').waitFor()
          if (app === 'root' && !es) {
            await page.locator('button[aria-label="Columns"]').click()
            await page.locator('#audit-columns li').filter({ hasText: 'Action' }).getByRole('checkbox').click()
            await table.locator('th').filter({ hasText: 'Action' }).waitFor({ state: 'detached' })
            await page.keyboard.press('Escape')
          }
          await table.locator('code').filter({ hasText: 'invitation.resent' }).waitFor()
          assert.match(await table.innerText(), /custom\.unknown/)
          assert.doesNotMatch(await page.content(), /private-marker/)
          await assertNoOverflow(page, 'audit history')
          await page.goto(`${settings}/webhooks`)
          const link = page.locator('a[id^="delivery-"]')
          await link.press('Enter')
          await page.waitForURL('**/deliveries')
          await table.getByText(es ? 'Crear cliente' : 'Create client').waitFor()
          deliveries = page.url()
          assert.match(await table.innerText(), /custom\.unknown/)
          assert.doesNotMatch(await page.content(), /private-marker/)
          await assertNoOverflow(page, 'delivery history')
          await page.getByText(es ? 'Volver a webhooks' : 'Back to webhooks', { exact: true }).first().press('Enter')
          await page.waitForFunction(() => document.activeElement.id.startsWith('delivery-'))
        } finally {
          await context.close()
        }
      }
    } finally {
      db.close()
    }
  }, true))
}

test('SSR workspace export limit', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, dbPath) => {
    const db = new DatabaseSync(dbPath)
    let workspace
    try {
      workspace = Number(db.prepare('SELECT wm.workspace_id AS id FROM workspace_members wm JOIN users u ON u.id=wm.user_id WHERE u.email = ?').get(owner).id)
      db.prepare(`WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM n WHERE x<1001)
        INSERT INTO audit_events (event_type, auth_method, workspace_id, target_type, action, outcome, metadata, created_at)
        SELECT 'fixture.limit', 'test', ?, 'workspace', 'fixture', 'success', '{}', '2026-01-01T00:00:00Z' FROM n`).run(workspace)
    } finally {
      db.close()
    }
    const path = `/workspaces/${workspace}/settings/export`
    const [context, page] = await contextPage(375, 812)
    try {
      await signIn(page, origin)
      await page.goto(`${origin}${path}`)
      await page.locator('a[data-webmcp-tool="workspace-export-v1"]').click()
      const alert = page.locator('[role="alert"]:not([data-ui-sdk-announcer])').first()
      await alert.waitFor({ state: 'visible', timeout: 15000 })
      const message = await alert.textContent()
      assert.ok(message.includes('exceeds the export limit'), `export recovery message = ${JSON.stringify(message)}`)
      assert.ok(message.includes('Contact your administrator for a separate backup'), `export recovery message = ${JSON.stringify(message)}`)
      assert.ok(page.url().startsWith(`${origin}${path}?`), `export recovery URL = ${page.url()}`)
      await page.locator('a[data-webmcp-tool="workspace-export-v1"]').waitFor({ state: 'visible', timeout: 15000 })
      await assertNoOverflow(page, 'export recovery overflows the narrow viewport')
      const session = (await context.cookies()).find(cookie => cookie.name === 'session')
      assert.ok(session, 'missing session cookie')
      const response = await fetch(`${origin}${path}/download`, { method: 'GET', headers: { Cookie: `session=${session.value}` }, redirect: 'manual' })
      const problem = await response.json()
      assert.equal(response.status, 409, `programmatic export = ${response.status} ${JSON.stringify(problem)}`)
      assert.equal(problem.code, 'export-limit', `programmatic export = ${response.status} ${JSON.stringify(problem)}`)
      assert.equal(problem.transactions, undefined, `programmatic export = ${response.status} ${JSON.stringify(problem)}`)
      assert.equal(problem.workspace, undefined, `programmatic export = ${response.status} ${JSON.stringify(problem)}`)
    } finally {
      await context.close()
    }
  }, true)
})
