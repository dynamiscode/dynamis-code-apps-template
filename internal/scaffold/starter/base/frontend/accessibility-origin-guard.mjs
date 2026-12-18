const guardedContexts = new WeakMap()
const closedContexts = new WeakSet()

export async function guardOrigin(context, page, origin) {
  let pages = guardedContexts.get(context)
  if (!pages) {
    pages = new WeakSet()
    guardedContexts.set(context, pages)
    context.on('close', () => closedContexts.add(context))
    await context.route('**/*', async (route) => {
      let allowed = false
      try {
        allowed = new URL(route.request().url()).origin === origin && pages.has(route.request().frame().page())
      } catch {
        // Popup navigations can start before their frame exists.
      }
      if (allowed) await route.fallback()
      else await route.abort('blockedbyclient')
    })
    const socketOrigin = new URL(origin)
    socketOrigin.protocol = socketOrigin.protocol === 'https:' ? 'wss:' : 'ws:'
    await context.routeWebSocket((url) => url.origin !== socketOrigin.origin, (socket) => socket.close())
  }
  pages.add(page)
  const session = await context.newCDPSession(page)
  await session.send('Network.enable')
  await session.send('Network.setBypassServiceWorker', { bypass: true })
  session.on('Fetch.requestPaused', ({ requestId, request }) => {
    const method = new URL(request.url).origin === origin ? 'Fetch.continueRequest' : 'Fetch.failRequest'
    const params = method === 'Fetch.failRequest' ? { requestId, errorReason: 'BlockedByClient' } : { requestId }
    session.send(method, params).catch(async (error) => {
      const message = error.message.replace(/^cdpSession\.send: /, '')
      if (message === 'Target page, context or browser has been closed' &&
          (page.isClosed() || closedContexts.has(context))) return
      if (message === `Protocol error (${method}): Invalid InterceptionId` ||
          message === `Protocol error (${method}): Invalid InterceptionId.`) return
      console.error('accessibility origin guard failed:', error.message)
      await page.close()
    })
  })
  await session.send('Fetch.enable', { patterns: [{ urlPattern: '*', requestStage: 'Request' }] })
}
