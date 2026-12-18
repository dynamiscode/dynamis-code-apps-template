import assert from 'node:assert/strict'
import { createServer } from 'node:http'
import { createHash } from 'node:crypto'
import { EventEmitter, once } from 'node:events'
import { test } from 'node:test'
import { launch } from './browser-smoke.mjs'
import { guardOrigin as guardRoot } from './accessibility-origin-guard.mjs'
import { guardOrigin as guardGenerated } from '../internal/scaffold/starter/base/frontend/accessibility-origin-guard.mjs'

for (const [name, guardOrigin] of [['root', guardRoot], ['generated', guardGenerated]]) {
  test(`${name} tolerates cancelled interceptions but closes on other failures`, async () => {
    const session = new EventEmitter()
    let failure
    session.send = async (method) => {
      if (method === 'Fetch.continueRequest' || method === 'Fetch.failRequest') throw failure
    }
    let closed = false
    const page = { close: async () => { closed = true }, isClosed: () => closed }
    const context = {
      on: () => {},
      route: async () => {},
      routeWebSocket: async () => {},
      newCDPSession: async () => session,
    }
    const origin = 'http://127.0.0.1:12345'
    await guardOrigin(context, page, origin)
    for (const url of [origin, 'http://127.0.0.1:54321']) {
      const method = url === origin ? 'Fetch.continueRequest' : 'Fetch.failRequest'
      for (const prefix of ['', 'cdpSession.send: ']) {
        for (const suffix of ['', '.']) {
          failure = new Error(`${prefix}Protocol error (${method}): Invalid InterceptionId${suffix}`)
          session.emit('Fetch.requestPaused', { requestId: 'cancelled', request: { url } })
          await new Promise((resolve) => setImmediate(resolve))
          assert.equal(closed, false)
        }
      }
    }
    const previousError = console.error
    try {
      console.error = () => {}
      for (const message of [
        'cdpSession.send: Protocol error (Fetch.failRequest): Internal error',
        'cdpSession.send: Protocol error (Fetch.continueRequest): Invalid InterceptionId.',
        'cdpSession.send: Protocol error (Fetch.failRequest): Invalid InterceptionId. unexpected',
      ]) {
        closed = false
        failure = new Error(message)
        session.emit('Fetch.requestPaused', { requestId: 'fault', request: { url: 'http://127.0.0.1:54321' } })
        await new Promise((resolve) => setImmediate(resolve))
        assert.equal(closed, true)
      }
    } finally {
      console.error = previousError
    }
  })

  test(`${name} ignores closed-target errors only during teardown`, async () => {
    const session = new EventEmitter()
    let rejectRequest
    session.send = (method) => method.startsWith('Fetch.') && method !== 'Fetch.enable'
      ? new Promise((resolve, reject) => { rejectRequest = reject })
      : Promise.resolve()
    let closed = false
    let closeCalls = 0
    const page = { isClosed: () => closed, close: async () => { closeCalls++; closed = true } }
    const context = Object.assign(new EventEmitter(), {
      route: async () => {},
      routeWebSocket: async () => {},
      newCDPSession: async () => session,
    })
    await guardOrigin(context, page, 'http://127.0.0.1:12345')
    const errors = []
    const previousError = console.error
    console.error = (...args) => errors.push(args)
    try {
      const fail = async (message) => {
        session.emit('Fetch.requestPaused', { requestId: 'request', request: { url: 'http://127.0.0.1:12345' } })
        rejectRequest(new Error(message))
        await new Promise((resolve) => setImmediate(resolve))
      }
      closed = true
      await fail('cdpSession.send: Target page, context or browser has been closed')
      assert.equal(errors.length, 0)
      assert.equal(closeCalls, 0)

      closed = false
      await fail('cdpSession.send: Target page, context or browser has been closed')
      assert.equal(errors.length, 1)
      assert.equal(closeCalls, 1)

      errors.length = 0
      await fail('cdpSession.send: Protocol error (Fetch.continueRequest): Internal error')
      assert.equal(errors.length, 1)

      errors.length = 0
      closed = false
      context.emit('close')
      await fail('cdpSession.send: Target page, context or browser has been closed')
      assert.equal(errors.length, 0)
      assert.equal(closeCalls, 2)
    } finally {
      console.error = previousError
    }
  })

  test(`${name} blocks cross-origin redirects and credential submissions`, async () => {
    const received = []
    const attacker = createServer((req, res) => {
      received.push(req.url)
      res.end('<form><input id="email"><input id="password"></form>')
    })
    attacker.on('upgrade', (req, socket) => {
      received.push(req.url)
      socket.destroy()
    })
    attacker.listen(0, '127.0.0.1')
    await once(attacker, 'listening')
    const evil = `http://127.0.0.1:${attacker.address().port}`
    const submissions = []
    const popupRequests = []
    const server = createServer(async (req, res) => {
      res.setHeader('content-type', 'text/html; charset=utf-8')
      if (req.url.startsWith('/popup-hop')) {
        popupRequests.push(req.url)
        return res.writeHead(307, { location: `${evil}/stolen${new URL(req.url, origin).search}` }).end()
      }
      if (req.url === '/before') return res.writeHead(302, { location: '/before-hop' }).end()
      if (req.url === '/before-hop') return res.writeHead(302, { location: `${evil}/fake-login` }).end()
      if (req.url === '/login-hop') return res.writeHead(302, { location: '/login' }).end()
      if (req.url === '/login') return res.end('<form method="post" action="/submit"><input id="email" name="email"><input id="password" name="password"><button>Sign in</button></form>')
      if (req.url === '/submit' || req.url === '/post307' || req.url === '/post308') {
        let body = ''
        for await (const chunk of req) body += chunk
        submissions.push(body)
        const location = req.url === '/submit' ? '/workspace-hop' : `${evil}/stolen`
        return res.writeHead(req.url === '/post307' ? 307 : req.url === '/post308' ? 308 : 303, { location }).end()
      }
      if (req.url === '/workspace-hop') return res.writeHead(302, { location: '/workspace' }).end()
      if (req.url === '/after') return res.writeHead(302, { location: '/after-hop' }).end()
      if (req.url === '/after-hop') return res.writeHead(302, { location: `${evil}/after-login` }).end()
      res.end('<h1>Workspace</h1>')
    })
    const socketMessages = []
    server.on('upgrade', (req, socket) => {
      const accept = createHash('sha1').update(`${req.headers['sec-websocket-key']}258EAFA5-E914-47DA-95CA-C5AB0DC85B11`).digest('base64')
      socket.write(`HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: ${accept}\r\n\r\n`)
      socket.once('data', (data) => {
        socketMessages.push(data)
        socket.destroy()
      })
    })
    server.listen(0, '127.0.0.1')
    await once(server, 'listening')
    const origin = `http://127.0.0.1:${server.address().port}`
    let browser
    try {
      const launched = await launch()
      browser = launched.browser
      const { context } = launched
      let page = launched.page
      const replacePage = async () => {
        await page.close()
        page = await context.newPage()
        await guardOrigin(context, page, origin)
      }
      await guardOrigin(context, page, origin)
      await page.goto('data:text/html,<p>setup</p>')
      await assert.rejects(page.goto(`${origin}/before`))
      assert.deepEqual(received, [])
      await replacePage()
      await page.goto(`${origin}/login-hop`)
      assert.equal(page.url(), `${origin}/login`)
      await Promise.all(Array.from({ length: 12 }, (_, i) =>
        page.goto(`${origin}/navigation-${i}`).catch(() => {})))
      await page.goto(`${origin}/login`)
      assert.equal(page.isClosed(), false)
      await assert.rejects(page.goto(`${origin}/before`))
      assert.deepEqual(received, [])
      await replacePage()
      await page.goto(`${origin}/login`)
      await page.fill('#email', 'fixture@example.test')
      await page.fill('#password', 'fixture-password')
      const popupPromise = context.waitForEvent('page')
      await page.evaluate((url) => window.open(`${url}/popup?password=${document.querySelector('#password').value}`), evil)
      const popup = await popupPromise
      await popup.waitForLoadState()
      await popup.close()
      const redirectPopupPromise = context.waitForEvent('page')
      await page.evaluate((url) => window.open(`${url}/popup-hop?password=${document.querySelector('#password').value}`), origin)
      const redirectPopup = await redirectPopupPromise
      await redirectPopup.waitForLoadState()
      await redirectPopup.close()
      const socketResult = await page.evaluate(async ({ evil, origin }) => {
        const password = document.querySelector('#password').value
        const blocked = new WebSocket(`${evil.replace('http:', 'ws:')}/stolen?password=${password}`)
        const blockedClosed = new Promise((resolve) => {
          blocked.onopen = () => blocked.send(password)
          blocked.onclose = () => resolve(true)
        })
        const allowed = new WebSocket(`${origin.replace('http:', 'ws:')}/socket`)
        const allowedOpened = new Promise((resolve, reject) => {
          allowed.onopen = () => { allowed.send('same-origin'); resolve(true) }
          allowed.onerror = reject
        })
        return Promise.all([blockedClosed, allowedOpened])
      }, { evil, origin })
      assert.deepEqual(socketResult, [true, true])
      await Promise.all([page.waitForURL(`${origin}/workspace`), page.click('button')])
      assert.match(submissions[0], /email=fixture%40example.test/)
      assert.match(submissions[0], /password=fixture-password/)
      await assert.rejects(page.goto(`${origin}/after`))
      await replacePage()
      for (const code of [307, 308]) {
        await page.goto(`${origin}/login`)
        await page.fill('#email', 'fixture@example.test')
        await page.fill('#password', 'fixture-password')
        await page.evaluate((action) => { document.querySelector('form').action = action }, `/post${code}`)
        await Promise.all([page.waitForNavigation().catch(() => {}), page.click('button')])
        await replacePage()
      }
      await page.goto(`${origin}/login`)
      await page.fill('#email', 'fixture@example.test')
      await page.fill('#password', 'fixture-password')
      await page.evaluate((action) => { document.querySelector('form').action = action }, `${evil}/direct`)
      await Promise.all([page.waitForNavigation().catch(() => {}), page.click('button')])
      assert.equal(submissions.length, 3)
      assert.equal(socketMessages.length, 1)
      assert.deepEqual(popupRequests, [])
      assert.deepEqual(received, [])
    } finally {
      if (browser) await browser.close()
      await Promise.all([new Promise((resolve) => server.close(resolve)), new Promise((resolve) => attacker.close(resolve))])
    }
  })
}
