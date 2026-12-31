import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import react from '@vitejs/plugin-react'
import { launchBrowser, VIEWPORT } from '../../../scripts/browser-utils.mjs'

const frontend = fileURLToPath(new URL('../../', import.meta.url))
const component = fileURLToPath(new URL('../../../internal/scaffold/starter/base/frontend/src/components/ListViewSwitcher.tsx', import.meta.url))

// Mount the actual starter component, replacing only its server transport.
test('starter applies filters without changing sorting or search and Escape restores focus', async () => {
  const server = await createServer({
    configFile: false,
    root: frontend,
    server: { host: '127.0.0.1', port: 0, fs: { allow: [fileURLToPath(new URL('../../../', import.meta.url))] } },
    plugins: [react({ fastRefresh: false }), {
      name: 'starter-list-view-fixture',
      enforce: 'pre',
      async resolveId(id, importer) {
        if (id === '../server/list-views' && importer === component) return '\0list-view-transport'
        if (importer?.includes('/internal/scaffold/starter/') && !id.startsWith('.') && !id.startsWith('/')) {
          return this.resolve(id, `${frontend}index.html`, { skipSelf: true })
        }
      },
      load(id) {
        if (id === '\0list-view-transport') return `export function savedFilterQuery(query) { const params = new URLSearchParams(query); for (const key of ['sort', 'order', 'q', 'page', 'limit', 'all', '_defaultView']) params.delete(key); return params.toString() }
export async function mutateWorkspaceListView() { return { status: 'applied', applied: { query: 'mime=image%2Fpng&sort=name&order=asc', visible: { name: false, id: true, removed: true }, order: ['id', 'removed', 'name'] } } }`
      },
      configureServer(vite) {
        vite.middlewares.use('/starter-test', (_req, res) => {
          res.setHeader('Content-Type', 'text/html')
          res.end(`<!doctype html><div id="root"></div><script type="module">import RefreshRuntime from '/@react-refresh'; RefreshRuntime.injectIntoGlobalHook(window); window.$RefreshReg$ = () => {}; window.$RefreshSig$ = () => type => type; window.__vite_plugin_react_preamble_installed__ = true;</script><script type="module" src="/starter-test-entry.jsx"></script>`)
        })
      },
    }, {
      name: 'starter-test-entry',
      enforce: 'pre',
      resolveId(id) { if (id === '/starter-test-entry.jsx') return '\0starter-test-entry.jsx' },
      load(id) {
        if (id !== '\0starter-test-entry.jsx') return
        return `import React, { useState } from 'react'
import { createRoot } from 'react-dom/client'
import { ListViewSwitcher } from ${JSON.stringify(`/@fs${component}`)}
const initialViews = { views: [{ id: 1, name: 'Saved', query: 'mime=image%2Fpng&sort=name&order=asc' }], visible: { name: true, id: false }, order: ['name', 'id'], canShare: false }
function App() {
  const [query, setQuery] = useState('')
  return React.createElement(React.Fragment, null,
    React.createElement(ListViewSwitcher, { workspaceId: 1, listKey: 'files', csrf: 'test', initialViews, currentQuery: 'mime=text%2Fplain&sort=date&order=desc', currentQ: 'receipt', onApplied: setQuery }),
    React.createElement('output', { id: 'query' }, query))
}
createRoot(document.getElementById('root')).render(React.createElement(App))`
      },
    }],
  })
  let browser
  try {
    await server.listen()
    browser = await launchBrowser()
    const page = await browser.newPage({ viewport: VIEWPORT })
    await page.addInitScript(`window.fixtureErrors = []; window.addEventListener('error', event => window.fixtureErrors.push(event.message)); window.addEventListener('unhandledrejection', event => window.fixtureErrors.push(String(event.reason)))`)
    await page.goto(`http://127.0.0.1:${server.httpServer.address().port}/starter-test`)
    try {
      await page.locator('.saved-views-enhanced > button').waitFor({ state: 'attached', timeout: 4000 })
    } catch (error) {
      throw new Error(`${error.message}: ${JSON.stringify(await page.evaluate('window.fixtureErrors'))}`)
    }
    await page.setViewportSize({ width: 800, height: 520 })
    await page.addStyleTag({ content: `
      .saved-views-enhanced { position: relative; display: inline-block; margin-top: 380px }
      #list-view-panel { position: absolute; width: 320px; height: 600px; overflow: auto }
    ` })
    await page.evaluate(`document.querySelector('.saved-views-enhanced > button').click()`)
    const panel = await page.locator('#list-view-panel').boundingBox()
    const trigger = await page.locator('.saved-views-enhanced > button').boundingBox()
    assert.ok(panel.x >= 0 && panel.x + panel.width <= 800)
    assert.ok(panel.y >= 0 && panel.y + panel.height <= trigger.y)
    for (const [top, right] of [[16, 12], [408, 12], [16, 640], [408, 640]]) {
      await page.locator('.saved-views-enhanced').evaluate((root, [top, right]) => {
        Object.assign(root.style, { position: 'fixed', margin: '0', top: top + 'px', right: right + 'px' })
        window.dispatchEvent(new Event('resize'))
      }, [top, right])
      const box = await page.locator('#list-view-panel').boundingBox()
      assert.ok(box.x >= 0 && box.x + box.width <= 800)
      assert.ok(box.y >= 0 && box.y + box.height <= 520)
    }
    await page.evaluate(`Array.from(document.querySelectorAll('.saved-views-enhanced button')).find(button => button.textContent.trim() === 'Saved').click()`)
    await page.waitForFunction(`document.querySelector('#query').textContent === 'mime=image%2Fpng&sort=date&order=desc&q=receipt'`)
    assert.equal(await page.evaluate(`document.querySelectorAll('#list-view-columns, .saved-views-enhanced button[aria-controls="list-view-columns"]').length`), 0)
    await page.evaluate(`Array.from(document.querySelectorAll('.saved-views-enhanced button')).find(button => button.textContent.trim().startsWith('All')).click()`)
    await page.waitForFunction(`document.querySelector('#query').textContent === 'sort=date&order=desc&q=receipt&all=1'`)
    await page.evaluate(`document.querySelector('#list-view-new-name').focus()`)
    await page.keyboard.press('Escape')
    assert.equal(await page.evaluate(`(() => { const trigger = document.querySelector('.saved-views-enhanced > button'); return document.querySelector('#list-view-panel') === null && trigger.getAttribute('aria-expanded') === 'false' && document.activeElement === trigger })()`), true)

  } finally {
    await browser?.close()
    await server.close()
  }
})
